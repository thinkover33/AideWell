package projects

import (
	"context"
	"fmt"
	"strings"

	taskservice "github.com/kandev/kandev/internal/task/service"
)

func normalizedProjectSourceMode(mode string) string {
	if mode == "" {
		return ProjectSourceRepository
	}
	return mode
}

func validateProjectSourceShape(mode string, ids []string, primaryID string) error {
	switch mode {
	case ProjectSourceRepository:
		return validateRepositorySelectionShape(ids, primaryID)
	case ProjectSourceScratch:
		if len(ids) != 0 || primaryID != "" {
			return fmt.Errorf("%w: scratch project cannot select repositories", ErrInvalidProject)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported project source mode", ErrInvalidProject)
	}
}

func (s *Service) validateProjectSources(ctx context.Context, workspaceID, mode string, ids []string, primaryID string) ([]string, error) {
	if err := validateProjectSourceShape(mode, ids, primaryID); err != nil {
		return nil, err
	}
	if mode == ProjectSourceScratch {
		return []string{}, nil
	}
	return s.validateRepositories(ctx, workspaceID, ids, primaryID)
}

func applyProjectTaskSources(project *Project, req *taskservice.CreateTaskRequest) {
	if project.SourceMode == ProjectSourceScratch {
		// Explicitly empty, rather than absent: prevent inherited repositories
		// or a stale project-selection default from entering the task.
		sources := []taskservice.WorkspaceSourceInput{}
		req.Repositories = nil
		req.WorkspaceSources = &sources
	}
}

func validScratchProjectTaskSources(req *taskservice.CreateTaskRequest) bool {
	return req.WorkspaceSources != nil && len(*req.WorkspaceSources) == 0 &&
		req.Repositories == nil && strings.TrimSpace(req.WorkspacePath) == "" &&
		(req.WorkspacePolicy == nil || req.WorkspacePolicy.Mode == "new_workspace")
}
