package projects

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

const maxWorkerExecutorProfiles = 16

func normalizePlacementIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// validateProjectPlacementProfile goes through the authenticated task service,
// including profile/parent executor ownership. A remote profile is not admitted
// until the corresponding context/source/runtime implementation is enabled.
// resolvePlacementProfile returns the authorized catalogue identity. The SSH
// connection ID and route stamp are saved by the verified SSH configuration
// flow; both are required for an explicitly remote project worker.
func (s *Service) resolvePlacementProfile(ctx context.Context, id string, allowSSH bool) (*models.ExecutorProfile, *models.Executor, models.ProjectSSHBinding, error) {
	var binding models.ProjectSSHBinding
	profile, err := s.tasks.GetExecutorProfile(ctx, id)
	if err != nil || profile == nil || profile.ID != id {
		return nil, nil, binding, fmt.Errorf("%w: executor profile %s", ErrDependenciesMissing, id)
	}
	executor, err := s.tasks.GetExecutor(ctx, profile.ExecutorID)
	if err != nil || executor == nil || executor.DeletedAt != nil || executor.Status != models.ExecutorStatusActive {
		return nil, nil, binding, ErrExecutorIncompatible
	}
	if executor.Type == models.ExecutorTypeWorktree {
		return profile, executor, binding, nil
	}
	if !allowSSH || executor.Type != models.ExecutorTypeSSH {
		return nil, nil, binding, ErrExecutorIncompatible
	}
	binding = models.ProjectSSHBinding{ConnectionID: executor.Config["ssh_connection_id"], RouteStamp: executor.Config["ssh_connection_stamp"]}
	if binding.ConnectionID == "" || binding.RouteStamp == "" {
		return nil, nil, binding, fmt.Errorf("%w: SSH profile requires a tested managed connection", ErrExecutorIncompatible)
	}
	return profile, executor, binding, nil
}

func (s *Service) validateProjectPlacementProfile(ctx context.Context, id string) (string, string, error) {
	profile, executor, _, err := s.resolvePlacementProfile(ctx, id, false)
	if err != nil {
		return "", "", err
	}
	return executor.ID, profile.ID, nil
}

func (s *Service) validateWorkerPlacementPolicy(ctx context.Context, sourceMode string, ids []string) ([]string, error) {
	if len(ids) > maxWorkerExecutorProfiles {
		return nil, fmt.Errorf("%w: at most %d worker executor profiles", ErrInvalidProject, maxWorkerExecutorProfiles)
	}
	normalized := normalizePlacementIDs(ids)
	for _, id := range normalized {
		if _, _, _, err := s.resolvePlacementProfile(ctx, id, (sourceMode == ProjectSourceScratch || sourceMode == ProjectSourceRemoteFolder)); err != nil {
			return nil, err
		}
	}
	return normalized, nil
}

func (s *Service) resolveNewWorkerPlacement(ctx context.Context, project *Project, requested string) (string, models.ProjectSSHBinding, error) {
	id := strings.TrimSpace(requested)
	if id == "" {
		id = project.ExecutorProfileID
		if project.RemoteFolder != nil {
			id = project.RemoteFolder.ExecutorProfileID
		}
	}
	if id != project.ExecutorProfileID && !slices.Contains(project.WorkerExecutorProfileIDs, id) {
		return "", models.ProjectSSHBinding{}, fmt.Errorf("%w: %w: executor profile is not approved for this project", ErrInvalidWorkerRequest, taskservice.ErrAgentProjectTaskForbidden)
	}
	profile, _, binding, err := s.resolvePlacementProfile(ctx, id, (project.SourceMode == ProjectSourceScratch || project.SourceMode == ProjectSourceRemoteFolder))
	if err != nil {
		return "", models.ProjectSSHBinding{}, err
	}
	if project.RemoteFolder != nil && !remoteFolderPlacementMatches(project.RemoteFolder, profile.ID, binding) {
		return "", models.ProjectSSHBinding{}, taskservice.ErrAgentProjectTaskForbidden
	}
	return profile.ID, binding, nil
}

func requestSSHBinding(req CreateWorkerRequest) models.ProjectSSHBinding {
	return models.ProjectSSHBinding{ConnectionID: req.SSHConnectionID, RouteStamp: req.SSHRouteStamp}
}

func taskSSHBinding(task *models.Task) models.ProjectSSHBinding {
	if task == nil {
		return models.ProjectSSHBinding{}
	}
	binding, _ := models.ProjectSSHBindingFromMetadata(task.Metadata)
	return binding
}

func workerPlacement(task *models.Task) string {
	if task == nil {
		return ""
	}
	id, _ := task.Metadata[models.MetaKeyAgentProjectExecutorProfile].(string)
	return id
}

// A previously admitted worker retains its placement even when project defaults
// or the new-worker allowlist change. Never use caller-selected metadata hints.
func projectTaskPlacement(task *models.Task, project *Project, existing *models.TaskSession) (string, error) {
	id := project.ExecutorProfileID
	if task.AgentProjectTier == models.AgentProjectTierCoordinator && project.CoordinatorPlacement != nil {
		id = project.CoordinatorPlacement.ExecutorProfileID
	} else if task.AgentProjectTier != models.AgentProjectTierCoordinator {
		if pinned := workerPlacement(task); pinned != "" {
			id = pinned
		} else if existing != nil && existing.ExecutorProfileID != "" {
			// Pre-placement legacy workers were local-only. Their retained
			// session still identifies the originally admitted executor.
			id = existing.ExecutorProfileID
		}
	}
	if existing != nil && existing.ExecutorProfileID != "" && existing.ExecutorProfileID != id {
		return "", taskservice.ErrAgentProjectTaskForbidden
	}
	return id, nil
}
