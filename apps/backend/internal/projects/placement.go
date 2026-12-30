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
func (s *Service) validateProjectPlacementProfile(ctx context.Context, id string) (string, string, error) {
	profile, err := s.tasks.GetExecutorProfile(ctx, id)
	if err != nil || profile == nil || profile.ID != id {
		return "", "", fmt.Errorf("%w: executor profile %s", ErrDependenciesMissing, id)
	}
	executor, err := s.tasks.GetExecutor(ctx, profile.ExecutorID)
	if err != nil || executor == nil || executor.DeletedAt != nil || executor.Status != models.ExecutorStatusActive ||
		executor.Type != models.ExecutorTypeWorktree {
		return "", "", ErrExecutorIncompatible
	}
	return executor.ID, profile.ID, nil
}

func (s *Service) validateWorkerPlacementPolicy(ctx context.Context, ids []string) ([]string, error) {
	if len(ids) > maxWorkerExecutorProfiles {
		return nil, fmt.Errorf("%w: at most %d worker executor profiles", ErrInvalidProject, maxWorkerExecutorProfiles)
	}
	normalized := normalizePlacementIDs(ids)
	for _, id := range normalized {
		if _, _, err := s.validateProjectPlacementProfile(ctx, id); err != nil {
			return nil, err
		}
	}
	return normalized, nil
}

func (s *Service) resolveNewWorkerPlacement(ctx context.Context, project *Project, requested string) (string, error) {
	id := strings.TrimSpace(requested)
	if id == "" {
		id = project.ExecutorProfileID
	}
	if id != project.ExecutorProfileID && !slices.Contains(project.WorkerExecutorProfileIDs, id) {
		return "", fmt.Errorf("%w: %w: executor profile is not approved for this project", ErrInvalidWorkerRequest, taskservice.ErrAgentProjectTaskForbidden)
	}
	_, profileID, err := s.validateProjectPlacementProfile(ctx, id)
	return profileID, err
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
	if task.AgentProjectTier != models.AgentProjectTierCoordinator {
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
