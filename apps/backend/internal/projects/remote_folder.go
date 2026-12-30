package projects

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/projectsource"
	"github.com/kandev/kandev/internal/task/models"
)

// RemoteFolderProbe is an internal, authenticated read-only source admission
// capability. It receives only catalog-resolved route and configured root.
type RemoteFolderProbe func(ctx context.Context, executorID, connectionID, stamp, folder, root string) (projectsource.RemoteFolderIdentity, string, error)

func (s *Service) SetRemoteFolderProbe(probe RemoteFolderProbe) { s.remoteFolderProbe = probe }

func normalizeRemoteFolderRequest(req *CreateRequest) error {
	if req.SourceMode != ProjectSourceRemoteFolder {
		if req.RemoteFolderPath != "" || req.RemoteFolderExecutorProfileID != "" {
			return fmt.Errorf("%w: remote folder selection requires remote_folder source mode", ErrInvalidProject)
		}
		return nil
	}
	req.RemoteFolderExecutorProfileID = strings.TrimSpace(req.RemoteFolderExecutorProfileID)
	if req.RemoteFolderPath == "" || req.RemoteFolderExecutorProfileID == "" || req.FolderPath != "" {
		return fmt.Errorf("%w: remote folder path and SSH executor profile are required", ErrInvalidProject)
	}
	if ids := normalizePlacementIDs(req.WorkerExecutorProfileIDs); len(ids) != 0 && !slices.Equal(ids, []string{req.RemoteFolderExecutorProfileID}) {
		return fmt.Errorf("%w: remote folder workers must use the selected SSH executor profile", ErrInvalidProject)
	}
	req.WorkerExecutorProfileIDs = []string{req.RemoteFolderExecutorProfileID}
	return nil
}

func (s *Service) observeRemoteFolder(ctx context.Context, req CreateRequest) (*projectsource.RemoteFolderBinding, error) {
	if req.SourceMode != ProjectSourceRemoteFolder {
		return nil, nil
	}
	if s.remoteFolderProbe == nil {
		return nil, fmt.Errorf("%w: remote folder probe unavailable", ErrExecutorIncompatible)
	}
	profile, executor, binding, err := s.resolvePlacementProfile(ctx, req.RemoteFolderExecutorProfileID, true)
	if err != nil {
		return nil, err
	}
	if executor.Type != models.ExecutorTypeSSH || binding.ConnectionID == "" || binding.RouteStamp == "" {
		return nil, ErrExecutorIncompatible
	}
	// The runtime treats profile ssh_workdir_root as authoritative, including
	// its empty default. No caller-provided managed root or endpoint is accepted.
	identity, root, err := s.remoteFolderProbe(ctx, executor.ID, binding.ConnectionID, binding.RouteStamp, req.RemoteFolderPath, profile.Config["ssh_workdir_root"])
	if err != nil {
		return nil, fmt.Errorf("%w: remote folder probe failed: %v", ErrInvalidProject, err)
	}
	source := &projectsource.RemoteFolderBinding{ExecutorProfileID: profile.ID, ConnectionID: binding.ConnectionID, RouteStamp: binding.RouteStamp, ManagedRoot: root, Identity: identity}
	if !source.Valid() || source.Identity.Path != req.RemoteFolderPath {
		return nil, fmt.Errorf("%w: remote folder observation is invalid", ErrInvalidProject)
	}
	return source, nil
}

func sameRemoteFolderRequest(source *projectsource.RemoteFolderBinding, req CreateRequest) bool {
	if source == nil {
		return req.RemoteFolderPath == "" && req.RemoteFolderExecutorProfileID == ""
	}
	return source.Identity.Path == req.RemoteFolderPath && source.ExecutorProfileID == req.RemoteFolderExecutorProfileID
}

func remoteFolderPlacementMatches(source *projectsource.RemoteFolderBinding, profile string, binding models.ProjectSSHBinding) bool {
	return source.Valid() && source.ExecutorProfileID == profile && source.ConnectionID == binding.ConnectionID && source.RouteStamp == binding.RouteStamp
}

// RemoteFolderForProject is an immutable server-owned source resolver used by
// the launch and resume pipeline. The caller has already authorized the task.
func (s *Service) RemoteFolderForProject(ctx context.Context, workspaceID, projectID string) (*projectsource.RemoteFolderBinding, error) {
	project, err := s.store.Get(ctx, workspaceID, projectID)
	if err != nil {
		return nil, err
	}
	return project.RemoteFolder, nil
}
