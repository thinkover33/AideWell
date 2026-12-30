package projects

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
)

const launchInputChunkBytes = 32 << 10

type LaunchInputRequest struct {
	ArtifactID string `json:"artifact_id,omitempty"`
	Offset     int64  `json:"offset,omitempty"`
}

type LaunchInputResult struct {
	Manifest          []LaunchEvidence   `json:"manifest"`
	SupersededWorkers []string           `json:"superseded_workers"`
	Artifact          *PreservedArtifact `json:"artifact,omitempty"`
	Offset            int64              `json:"offset,omitempty"`
	NextOffset        int64              `json:"next_offset,omitempty"`
	EOF               bool               `json:"eof,omitempty"`
	Base64            string             `json:"base64,omitempty"`
	Text              string             `json:"text,omitempty"`
}

// ReadLaunchInput is bound to the receiving worker's recorded task identity.
// It cannot browse arbitrary project files or read an unrelated artifact ID.
func (s *Service) ReadLaunchInput(ctx context.Context, workerID string, req LaunchInputRequest) (*LaunchInputResult, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	if req.Offset < 0 || (req.ArtifactID == "" && req.Offset != 0) {
		return nil, ErrInvalidWorkerRequest
	}
	task, err := s.tasks.GetTask(ctx, workerID)
	if err != nil || task == nil || task.ArchivedAt != nil || (task.AgentProjectTier != models.AgentProjectTierEconomy && task.AgentProjectTier != models.AgentProjectTierFrontier) {
		return nil, ErrInvalidProject
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, task.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	project, err := s.store.Get(ctx, task.WorkspaceID, task.AgentProjectID)
	if err != nil || project.ArchivedAt != nil || project.MainTaskID != task.ParentID {
		return nil, ErrInvalidProject
	}
	var row launchIntentRow
	err = s.store.db.GetContext(ctx, &row, s.store.db.Rebind(launchIntentSelect+` WHERE project_id=? AND worker_task_id=? AND state=?`), project.ID, workerID, LaunchIntentClaimed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if task.ExternalID != launchExternalID(project.ID, row.RequestID) {
		return nil, ErrNotFound
	}
	intent, err := decodeLaunchIntent(row)
	if err != nil {
		return nil, err
	}
	result := &LaunchInputResult{Manifest: intent.Manifest, SupersededWorkers: []string{}}
	var pinned *PreservedArtifact
	for _, evidence := range intent.Manifest {
		current, err := s.store.GetReview(ctx, evidence.WorkerTaskID)
		if err != nil && !errors.Is(err, ErrWorkerNotFound) {
			return nil, err
		}
		if current == nil || current.ProjectID != project.ID || current.Generation != evidence.Generation || current.LatestReportID != evidence.ReportID {
			result.SupersededWorkers = append(result.SupersededWorkers, evidence.WorkerTaskID)
		}
		for _, artifact := range evidence.Artifacts {
			if req.ArtifactID != "" && artifact.ID == req.ArtifactID {
				a := artifact
				pinned = &a
			}
		}
	}
	if req.ArtifactID == "" {
		return result, nil
	}
	if pinned == nil {
		return nil, ErrNotFound
	}
	snapshot, err := s.store.readPreservedArtifact(ctx, project.ID, pinned.ID)
	if err != nil {
		return nil, err
	}
	if snapshot.ReportID != pinned.ReportID || snapshot.SHA256 != pinned.SHA256 || snapshot.Size != pinned.Size {
		return nil, ErrArtifactPreservation
	}
	if req.Offset > snapshot.Size {
		return nil, ErrInvalidWorkerRequest
	}
	end := min(req.Offset+launchInputChunkBytes, snapshot.Size)
	data := snapshot.Data[req.Offset:end]
	result.Artifact = pinned
	result.Offset = req.Offset
	result.NextOffset = end
	result.EOF = end == snapshot.Size
	result.Base64 = base64.StdEncoding.EncodeToString(data)
	// Convenience for small complete UTF-8 files; base64 remains the exact
	// byte channel for binary data or chunked retrieval.
	if req.Offset == 0 && result.EOF && utf8.Valid(data) {
		result.Text = string(data)
	}
	return result, nil
}
