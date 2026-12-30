package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/authz"
)

// MemoryRecord is an explicitly curated project assertion, not a worker draft.
// Every replacement creates an immutable revision. SourceReportID, if set,
// references an accepted handoff in the same project, not artifact bytes.
type MemoryRecord struct {
	Key            string `json:"key" db:"memory_key"`
	Revision       int64  `json:"revision" db:"revision"`
	Kind           string `json:"kind" db:"kind"`
	Title          string `json:"title" db:"title"`
	Content        string `json:"content" db:"content"`
	SourceReportID string `json:"source_report_id,omitempty" db:"source_report_id"`
	Author         string `json:"author" db:"author"`
	CreatedAt      int64  `json:"created_at" db:"created_at"`
}

type MemoryWrite struct {
	Key              string `json:"key"`
	ExpectedRevision *int64 `json:"expected_revision"`
	Kind             string `json:"kind"`
	Title            string `json:"title"`
	Content          string `json:"content"`
	SourceReportID   string `json:"source_report_id,omitempty"`
}

type MemoryQuery struct {
	Query          string `json:"query"`
	Key            string `json:"key,omitempty"`
	BeforeRevision int64  `json:"before_revision,omitempty"`
}

type MemoryResult struct {
	Records         []MemoryRecord `json:"records"`
	AcceptedReports []HistoryItem  `json:"accepted_reports"`
	MoreRecords     bool           `json:"more_records"`
	MoreReports     bool           `json:"more_reports"`
}

const memoryLimit = 10

var memoryKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,79}$`)

func validateMemoryWrite(req MemoryWrite) error {
	if !memoryKeyPattern.MatchString(req.Key) || req.ExpectedRevision == nil || *req.ExpectedRevision < 0 || *req.ExpectedRevision >= 1<<62 {
		return fmt.Errorf("%w: memory requires a stable lowercase key and nonnegative expected_revision (0 creates)", ErrInvalidProject)
	}
	switch req.Kind {
	case "fact", "decision", "goal", "open_question", "lesson", "withdrawn":
	default:
		return fmt.Errorf("%w: invalid memory kind", ErrInvalidProject)
	}
	if strings.TrimSpace(req.Title) == "" || len(req.Title) > 512 || strings.TrimSpace(req.Content) == "" || len(req.Content) > 8192 || !utf8.ValidString(req.Title) || !utf8.ValidString(req.Content) ||
		strings.ContainsRune(req.Title, 0) || strings.ContainsRune(req.Content, 0) || len(req.SourceReportID) > 128 {
		return fmt.Errorf("%w: memory title/content must be nonempty UTF-8 within 512/8192 bytes", ErrInvalidProject)
	}
	return nil
}

func (s *Store) writeMemory(ctx context.Context, projectID, author string, req MemoryWrite) (*MemoryRecord, error) {
	if err := validateMemoryWrite(req); err != nil {
		return nil, err
	}
	record := &MemoryRecord{Key: req.Key, Revision: *req.ExpectedRevision + 1, Kind: req.Kind, Title: strings.TrimSpace(req.Title), Content: strings.TrimSpace(req.Content), SourceReportID: req.SourceReportID, Author: author, CreatedAt: nowMillis()}
	// One atomic statement fences revision, project lifecycle and provenance.
	// The unique key prevents concurrent writers from publishing the same revision.
	result, err := s.db.ExecContext(ctx, s.db.Rebind(`
		INSERT INTO project_memory_revisions (project_id, memory_key, revision, kind, title, content, source_report_id, author, created_at)
		SELECT p.id, ?, ?, ?, ?, ?, ?, ?, ? FROM agent_projects p
		WHERE p.id = ? AND p.archived_at IS NULL
		AND COALESCE((SELECT MAX(m.revision) FROM project_memory_revisions m WHERE m.project_id=p.id AND m.memory_key=?),0)=?
		AND (?='' OR EXISTS (SELECT 1 FROM project_worker_handoffs h WHERE h.project_id=p.id AND h.report_id=?))
		ON CONFLICT (project_id, memory_key, revision) DO NOTHING
	`), record.Key, record.Revision, record.Kind, record.Title, record.Content, record.SourceReportID, record.Author, record.CreatedAt, projectID, record.Key, *req.ExpectedRevision, req.SourceReportID, req.SourceReportID)
	if err != nil {
		return nil, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		if req.SourceReportID != "" {
			var found int
			err := s.db.GetContext(ctx, &found, s.db.Rebind(`SELECT 1 FROM project_worker_handoffs WHERE project_id=? AND report_id=?`), projectID, req.SourceReportID)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("%w: source must be an accepted report in this project", ErrInvalidProject)
			}
			if err != nil {
				return nil, err
			}
		}
		return nil, ErrRevisionConflict
	}
	return record, nil
}

// Literal LIKE escaping works for even one CJK character and mathematical
// notation; % and _ are data, not wildcards. ASCII case folding follows LIKE.
func memoryPattern(query string) string {
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(query) + "%"
}

func (s *Store) searchMemory(ctx context.Context, projectID string, req MemoryQuery) (*MemoryResult, error) {
	req.Query = strings.TrimSpace(req.Query)
	if len(req.Query) > 256 || !utf8.ValidString(req.Query) || strings.ContainsRune(req.Query, 0) || req.BeforeRevision < 0 ||
		(req.Key != "" && (!memoryKeyPattern.MatchString(req.Key) || req.Query != "")) || (req.Key == "" && req.BeforeRevision != 0) {
		return nil, fmt.Errorf("%w: invalid memory query; use key alone for revision history", ErrInvalidProject)
	}
	out := &MemoryResult{Records: []MemoryRecord{}, AcceptedReports: []HistoryItem{}}
	query := `SELECT m.memory_key,m.revision,m.kind,m.title,m.content,m.source_report_id,m.author,m.created_at FROM project_memory_revisions m WHERE m.project_id=?`
	args := []any{projectID}
	if req.Key != "" {
		query += ` AND m.memory_key=?`
		args = append(args, req.Key)
		if req.BeforeRevision > 0 {
			query += ` AND m.revision<?`
			args = append(args, req.BeforeRevision)
		}
		query += ` ORDER BY m.revision DESC`
	} else {
		pattern := memoryPattern(req.Query)
		query += ` AND m.kind<>'withdrawn' AND NOT EXISTS (SELECT 1 FROM project_memory_revisions n WHERE n.project_id=m.project_id AND n.memory_key=m.memory_key AND n.revision>m.revision)
		AND (LOWER(m.title) LIKE LOWER(?) ESCAPE '!' OR LOWER(m.content) LIKE LOWER(?) ESCAPE '!' OR LOWER(m.memory_key) LIKE LOWER(?) ESCAPE '!')
		ORDER BY m.created_at DESC,m.memory_key ASC`
		args = append(args, pattern, pattern, pattern)
	}
	query += ` LIMIT ?`
	args = append(args, memoryLimit+1)
	if err := s.db.SelectContext(ctx, &out.Records, s.db.Rebind(query), args...); err != nil {
		return nil, err
	}
	if len(out.Records) > memoryLimit {
		out.MoreRecords = true
		out.Records = out.Records[:memoryLimit]
	}
	if req.Key != "" {
		return out, nil
	}
	// Accepted handoffs are evidence/history, not synthesized current facts.
	// Read the original transactional acceptance table; never query drafts.
	reports, more, err := s.searchAcceptedHandoffs(ctx, projectID, memoryPattern(req.Query), memoryLimit)
	if err != nil {
		return nil, err
	}
	out.AcceptedReports = reports
	out.MoreReports = more
	return out, nil
}

func (s *Service) SearchMemory(ctx context.Context, workspaceID, projectID string, req MemoryQuery) (*MemoryResult, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	if _, err := s.store.Get(ctx, workspaceID, projectID); err != nil {
		return nil, err
	}
	return s.store.searchMemory(ctx, projectID, req)
}
func (s *Service) WriteMemory(ctx context.Context, workspaceID, projectID string, req MemoryWrite) (*MemoryRecord, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	if _, err := s.store.Get(ctx, workspaceID, projectID); err != nil {
		return nil, err
	}
	return s.store.writeMemory(ctx, projectID, "operator", req)
}
func (s *Service) SearchCoordinatorMemory(ctx context.Context, taskID string, req MemoryQuery) (*MemoryResult, error) {
	_, project, err := s.resolveCoordinator(ctx, taskID)
	if err != nil {
		return nil, err
	}
	return s.store.searchMemory(ctx, project.ID, req)
}
func (s *Service) WriteCoordinatorMemory(ctx context.Context, taskID string, req MemoryWrite) (*MemoryRecord, error) {
	_, project, err := s.resolveCoordinator(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, project.WorkspaceID, authz.ScopeTaskWrite); err != nil {
		return nil, err
	}
	return s.store.writeMemory(ctx, project.ID, "coordinator:"+taskID, req)
}
