package projects

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	maxPreservedArtifactBytes = 5 << 20
	maxPreservedReportBytes   = 20 << 20
	maxPreservedArtifacts     = 20
)

var ErrArtifactPreservation = errors.New("worker artifact preservation failed")

// PreservedArtifact describes the exact accepted bytes. Names are display
// metadata, not storage paths. The opaque ID is the only download identity.
type PreservedArtifact struct {
	ID         string `json:"id" db:"id"`
	ReportID   string `json:"report_id" db:"report_id"`
	Name       string `json:"name" db:"name"`
	SourcePath string `json:"source_path" db:"source_path"`
	Size       int64  `json:"size" db:"size_bytes"`
	SHA256     string `json:"sha256" db:"sha256"`
}

type artifactSnapshot struct {
	PreservedArtifact
	Data []byte `db:"content"`
}

// Explicit preservation is bounded to regular files inside an owned worker
// root. External source and context links are not artifact-copy roots.
func (s *Service) captureReportArtifacts(ctx context.Context, project *Project, task *models.Task, report *WorkerReport) ([]artifactSnapshot, error) {
	paths := make([]string, 0, len(report.Artifacts))
	seen := map[string]bool{}
	for _, raw := range report.Artifacts {
		if isRetrievableArtifactReference(strings.TrimSpace(raw)) {
			continue
		}
		// Require lexical relative portable paths, not an absolute path,
		// traversal, ADS/device path or a link to shared project storage.
		path := strings.TrimSpace(raw)
		if path == "" || !filepath.IsLocal(path) || filepath.IsAbs(path) ||
			strings.ContainsAny(path, "\\:\x00") || filepath.ToSlash(filepath.Clean(path)) != path || path == "." {
			return nil, fmt.Errorf("%w: use a relative worker file path: %q", ErrArtifactPreservation, path)
		}
		for _, part := range strings.Split(path, "/") {
			if part == "" || part == "." || part == ".." || strings.EqualFold(part, workspaces.OwnershipMarkerFilename) ||
				strings.EqualFold(part, ".git") || strings.EqualFold(part, ".kandev") {
				return nil, fmt.Errorf("%w: unsafe artifact path %q", ErrArtifactPreservation, path)
			}
		}
		first := strings.Split(path, "/")[0]
		if (isLocalProjectSource(project.SourceMode) && strings.EqualFold(first, "source")) || strings.EqualFold(first, "context") {
			return nil, fmt.Errorf("%w: shared source/context is a reference, not an owned artifact: %q", ErrArtifactPreservation, path)
		}
		if !seen[path] {
			paths = append(paths, path)
			seen[path] = true
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	if len(paths) > maxPreservedArtifacts {
		return nil, fmt.Errorf("%w: at most %d files", ErrArtifactPreservation, maxPreservedArtifacts)
	}
	handle, err := s.openArtifactWorkerRoot(ctx, project, task)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrArtifactPreservation, err)
	}
	defer handle.Close()
	result := make([]artifactSnapshot, 0, len(paths))
	var total int64
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, err := readPinnedArtifact(handle, path)
		if err != nil {
			return nil, fmt.Errorf("%w: %q: %v", ErrArtifactPreservation, path, err)
		}
		total += int64(len(data))
		if total > maxPreservedReportBytes {
			return nil, fmt.Errorf("%w: report exceeds %d bytes", ErrArtifactPreservation, maxPreservedReportBytes)
		}
		digest := sha256.Sum256(data)
		result = append(result, artifactSnapshot{PreservedArtifact: PreservedArtifact{ID: uuid.NewString(), ReportID: report.ID, Name: filepath.Base(path), SourcePath: path, Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:])}, Data: data})
	}
	return result, nil
}

func (s *Service) openArtifactWorkerRoot(ctx context.Context, project *Project, task *models.Task) (workspaces.DirectoryHandle, error) {
	if taskSSHBinding(task) != (models.ProjectSSHBinding{}) {
		return nil, errors.New("remote Worker file preservation requires an authenticated remote artifact reader")
	}
	if isLocalProjectSource(project.SourceMode) {
		if s.context == nil || !filepath.IsLocal(task.ID) || filepath.Base(task.ID) != task.ID || !filepath.IsLocal(task.WorkspaceID) || filepath.Base(task.WorkspaceID) != task.WorkspaceID {
			return nil, errors.New("worker root identity unavailable")
		}
		home, err := filepath.Abs(filepath.Dir(s.context.root))
		if err != nil {
			return nil, err
		}
		home, err = filepath.EvalSymlinks(home)
		if err != nil {
			return nil, err
		}
		root := filepath.Join(home, "tasks", task.WorkspaceID, task.ID)
		h, err := workspaces.OpenDirectoryNoFollow(home, root)
		if err != nil {
			return nil, err
		}
		data, err := h.ReadFileLimit(workspaces.OwnershipMarkerFilename, 8192)
		var marker workspaces.OwnershipMarker
		if err != nil || json.Unmarshal(data, &marker) != nil || marker.TaskID != task.ID || marker.WorkspaceID != task.WorkspaceID || marker.TaskDirName != task.ID || marker.LayoutVersion != workspaces.LayoutVersionScratch {
			h.Close()
			return nil, errors.New("worker scratch ownership could not be verified")
		}
		return h, nil
	}
	// Relative paths have unambiguous meaning only with a single checkout.
	inventory, ok := s.tasks.(projectWorkspaceInventory)
	if !ok {
		return nil, errors.New("worker checkout inventory unavailable")
	}
	items, err := inventory.ProjectWorkerArchiveWorkspaces(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	if len(items) != 1 || !items[0].Owned || items[0].CheckoutPath == "" || items[0].SourcePath == "" {
		return nil, errors.New("preservation requires one verified owned repository checkout")
	}
	w := items[0]
	same, err := sameCleanPath(w.SourcePath, w.CheckoutPath)
	if err != nil || same {
		return nil, errors.New("worker checkout is not independent from source")
	}
	root := filepath.Clean(w.CheckoutPath)
	if !filepath.IsAbs(root) {
		return nil, errors.New("worker checkout path is not absolute")
	}
	return workspaces.OpenDirectoryNoFollow(filepath.Dir(root), root)
}

func readPinnedArtifact(root workspaces.DirectoryHandle, path string) ([]byte, error) {
	parts := strings.Split(path, "/")
	h := root
	var opened []workspaces.DirectoryHandle
	defer func() {
		for i := len(opened) - 1; i >= 0; i-- {
			opened[i].Close()
		}
	}()
	for _, part := range parts[:len(parts)-1] {
		next, err := h.OpenSubdirectory(part)
		if err != nil {
			return nil, err
		}
		opened = append(opened, next)
		h = next
	}
	name := parts[len(parts)-1]
	mode, err := h.LstatEntry(name)
	if err != nil {
		return nil, err
	}
	if !mode.IsRegular() {
		return nil, errors.New("artifact must be a regular file")
	}
	return h.ReadFileLimit(name, maxPreservedArtifactBytes)
}

func (s *Store) insertPreservedArtifacts(ctx context.Context, tx *sqlx.Tx, report *WorkerReport, snapshots []artifactSnapshot) error {
	for _, a := range snapshots {
		if _, err := tx.ExecContext(ctx, s.db.Rebind(`INSERT INTO project_preserved_artifacts(id,project_id,report_id,name,source_path,size_bytes,sha256,content)
		VALUES(?,?,?,?,?,?,?,?)`), a.ID, report.ProjectID, report.ID, a.Name, a.SourcePath, a.Size, a.SHA256, a.Data); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) listPreservedArtifacts(ctx context.Context, projectID, reportID string) ([]PreservedArtifact, error) {
	items := []PreservedArtifact{}
	err := s.db.SelectContext(ctx, &items, s.db.Rebind(`SELECT id,report_id,name,source_path,size_bytes,sha256 FROM project_preserved_artifacts
	WHERE project_id=? AND report_id=? ORDER BY source_path,id`), projectID, reportID)
	return items, err
}
func (s *Store) readPreservedArtifact(ctx context.Context, projectID, id string) (*artifactSnapshot, error) {
	var item artifactSnapshot
	err := s.db.GetContext(ctx, &item, s.db.Rebind(`SELECT id,report_id,name,source_path,size_bytes,sha256,content
	FROM project_preserved_artifacts WHERE project_id=? AND id=?`), projectID, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(item.Data)
	if int64(len(item.Data)) != item.Size || hex.EncodeToString(sum[:]) != item.SHA256 {
		return nil, fmt.Errorf("%w: stored artifact integrity mismatch", ErrArtifactPreservation)
	}
	return &item, nil
}
func (s *Service) DownloadPreservedArtifact(ctx context.Context, workspaceID, projectID, id string) (*artifactSnapshot, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	if _, err := s.store.Get(ctx, workspaceID, projectID); err != nil {
		return nil, err
	}
	return s.store.readPreservedArtifact(ctx, projectID, id)
}
