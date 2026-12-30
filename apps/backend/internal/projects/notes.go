package projects

import (
	"context"
	"strings"

	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
)

const projectNotesPath = "notes.md"

// ReadNotes returns canonical notes.md content and its revision hash through
// the session-bound coordinator boundary.
func (s *Service) ReadNotes(ctx context.Context, coordinatorTaskID string) (string, string, error) {
	if _, project, err := s.resolveCoordinator(ctx, coordinatorTaskID); err != nil {
		return "", "", err
	} else {
		if s.context == nil {
			return "", "", ErrContextUnavailable
		}
		if _, err := s.store.Get(ctx, project.WorkspaceID, project.ID); err != nil {
			return "", "", err
		}
		return s.context.ReadFile(project.ID, projectNotesPath)
	}
}

// WriteNotes writes canonical notes.md with expected revision fencing.
func (s *Service) WriteNotes(ctx context.Context, coordinatorTaskID, content, expectedRevision string) (string, error) {
	_, project, err := s.resolveCoordinator(ctx, coordinatorTaskID)
	if err != nil {
		return "", err
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, project.WorkspaceID, authz.ScopeTaskWrite); err != nil {
		return "", err
	}
	if s.context == nil {
		return "", ErrContextUnavailable
	}
	if strings.TrimSpace(expectedRevision) == "" {
		return "", ErrContextConflict
	}
	return s.context.WriteFile(project.ID, projectNotesPath, expectedRevision, []byte(content))
}

// resolveWorkerKnowledgeProject derives the project solely from the authenticated
// worker's task. No project ID or filesystem path is accepted from the worker.
func (s *Service) resolveWorkerKnowledgeProject(ctx context.Context, workerTaskID string) (*Project, error) {
	if err := s.requireEnabled(); err != nil {
		return nil, err
	}
	task, err := s.tasks.GetTask(ctx, workerTaskID)
	if err != nil || task == nil || task.AgentProjectID == "" || task.ParentID == "" ||
		task.ArchivedAt != nil || (task.AgentProjectTier != models.AgentProjectTierEconomy && task.AgentProjectTier != models.AgentProjectTierFrontier) {
		return nil, ErrInvalidProject
	}
	project, err := s.store.Get(ctx, task.WorkspaceID, task.AgentProjectID)
	if err != nil || project.ArchivedAt != nil || project.MainTaskID != task.ParentID {
		return nil, ErrInvalidProject
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, project.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil, err
	}
	return project, nil
}

// ReadWorkerNotes is the read-only, machine-independent alternative to a
// host-local context symlink. Workers cannot overwrite canonical shared notes.
func (s *Service) ReadWorkerNotes(ctx context.Context, workerTaskID string) (string, string, error) {
	project, err := s.resolveWorkerKnowledgeProject(ctx, workerTaskID)
	if err != nil {
		return "", "", err
	}
	if s.context == nil {
		return "", "", ErrContextUnavailable
	}
	return s.context.ReadFile(project.ID, projectNotesPath)
}

// SearchWorkerMemory reads accepted project evidence within the worker's
// own task-derived project; curation stays coordinator/operator-only.
func (s *Service) SearchWorkerMemory(ctx context.Context, workerTaskID string, req MemoryQuery) (*MemoryResult, error) {
	project, err := s.resolveWorkerKnowledgeProject(ctx, workerTaskID)
	if err != nil {
		return nil, err
	}
	return s.store.searchMemory(ctx, project.ID, req)
}
