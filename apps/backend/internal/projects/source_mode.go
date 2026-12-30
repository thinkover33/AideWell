package projects

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/kandev/kandev/internal/projectsource"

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
	case ProjectSourceScratch, ProjectSourceFolder, ProjectSourceRemoteFolder:
		if len(ids) != 0 || primaryID != "" {
			return fmt.Errorf("%w: local project cannot select repositories", ErrInvalidProject)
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
	if isLocalProjectSource(mode) {
		return []string{}, nil
	}
	return s.validateRepositories(ctx, workspaceID, ids, primaryID)
}

func isLocalProjectSource(mode string) bool {
	return mode == ProjectSourceScratch || mode == ProjectSourceFolder || mode == ProjectSourceRemoteFolder
}

func validateProjectFolderShape(mode, path string) error {
	if (mode == ProjectSourceFolder) != (path != "") {
		return fmt.Errorf("%w: folder mode requires a folder path and other modes must not specify one", ErrInvalidProject)
	}
	return nil
}

func (s *Service) normalizeProjectFolder(req *CreateRequest) error {
	if err := validateProjectFolderShape(req.SourceMode, req.FolderPath); err != nil {
		return err
	}
	if req.SourceMode != ProjectSourceFolder {
		return nil
	}
	if s.context == nil {
		return ErrContextUnavailable
	}
	path, err := projectsource.CanonicalFolder(req.FolderPath, filepath.Dir(s.context.root))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidProject, err)
	}
	req.FolderPath = path
	return nil
}

func (s *Service) verifyProjectFolder(project *Project) error {
	if project.SourceMode != ProjectSourceFolder {
		return nil
	}
	if s.context == nil {
		return ErrContextUnavailable
	}
	if _, err := projectsource.VerifyFolder(project.FolderPath, filepath.Dir(s.context.root)); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidProject, err)
	}
	return nil
}

func localProjectSources(project *Project) []taskservice.WorkspaceSourceInput {
	sources := []taskservice.WorkspaceSourceInput{}
	if project.SourceMode == ProjectSourceFolder {
		sources = append(sources, taskservice.WorkspaceSourceInput{
			Kind: taskservice.WorkspaceSourceFolder, LocalPath: project.FolderPath, DisplayName: projectsource.FolderAlias,
		})
	}
	return sources
}

func applyProjectTaskSources(project *Project, req *taskservice.CreateTaskRequest) {
	if isLocalProjectSource(project.SourceMode) {
		// Explicitly owned sources, not implicit parent inheritance.
		sources := localProjectSources(project)
		req.Repositories = nil
		req.WorkspaceSources = &sources
	}
}

func validLocalProjectTaskSources(project *Project, req *taskservice.CreateTaskRequest) bool {
	return req.WorkspaceSources != nil && reflect.DeepEqual(*req.WorkspaceSources, localProjectSources(project)) &&
		req.Repositories == nil && strings.TrimSpace(req.WorkspacePath) == "" &&
		(req.WorkspacePolicy == nil || req.WorkspacePolicy.Mode == "new_workspace")
}
