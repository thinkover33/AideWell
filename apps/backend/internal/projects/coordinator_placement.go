package projects

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// CoordinatorPlacement is independent of the local default Worker profile and
// the optional live remote source. Nil preserves the legacy local Coordinator.
// The explicit SSH route is immutable for the life of the project.
type CoordinatorPlacement struct {
	ExecutorProfileID string `json:"executor_profile_id"`
	ConnectionID      string `json:"connection_id"`
	RouteStamp        string `json:"route_stamp"`
}

func (p CoordinatorPlacement) valid() bool {
	return p.ExecutorProfileID != "" && p.ConnectionID != "" && p.RouteStamp != ""
}
func (p CoordinatorPlacement) binding() models.ProjectSSHBinding {
	return models.ProjectSSHBinding{ConnectionID: p.ConnectionID, RouteStamp: p.RouteStamp}
}
func remoteCoordinatorSourceSupported(mode string) bool {
	return mode == ProjectSourceScratch || mode == ProjectSourceRemoteFolder
}

func (s *Service) resolveCoordinatorPlacement(ctx context.Context, mode, id string) (*CoordinatorPlacement, error) {
	if id == "" {
		return nil, nil
	}
	if !remoteCoordinatorSourceSupported(mode) {
		return nil, fmt.Errorf("%w: remote coordinator requires a repository-free project without local folder sources", ErrExecutorIncompatible)
	}
	profile, executor, binding, err := s.resolvePlacementProfile(ctx, id, true)
	if err != nil {
		return nil, err
	}
	if executor.Type != models.ExecutorTypeSSH {
		return nil, ErrExecutorIncompatible
	}
	p := &CoordinatorPlacement{ExecutorProfileID: profile.ID, ConnectionID: binding.ConnectionID, RouteStamp: binding.RouteStamp}
	if !p.valid() {
		return nil, ErrExecutorIncompatible
	}
	return p, nil
}
func sameCoordinatorPlacementRequest(p *CoordinatorPlacement, id string) bool {
	if p == nil {
		return id == ""
	}
	return p.ExecutorProfileID == id
}
func validCoordinatorPlacementRequest(project *Project, req *taskservice.CreateTaskRequest) bool {
	p := project.CoordinatorPlacement
	if p == nil {
		return req.AgentProjectExecutorProfileID == "" && req.AgentProjectSSHBinding == (models.ProjectSSHBinding{})
	}
	return p.valid() && req.AgentProjectExecutorProfileID == p.ExecutorProfileID && req.AgentProjectSSHBinding == p.binding()
}
func validCoordinatorTaskPlacement(project *Project, task *models.Task, profile string, binding models.ProjectSSHBinding) bool {
	p := project.CoordinatorPlacement
	if p == nil {
		return binding == (models.ProjectSSHBinding{}) && taskSSHBinding(task) == (models.ProjectSSHBinding{})
	}
	return p.valid() && profile == p.ExecutorProfileID && workerPlacement(task) == profile && binding == p.binding() && taskSSHBinding(task) == binding
}
