package projects

import (
	"context"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSSHCoordinatorPlacementIndependentFromWorker(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	req := f.createRequest("advisory")
	req.SourceMode = ProjectSourceScratch
	req.RepositoryIDs = nil
	req.PrimaryRepositoryID = ""
	req.CoordinatorExecutorProfileID = "ssh-executor-profile"
	project, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, "executor-profile", project.ExecutorProfileID)
	require.Equal(t, "ssh-executor-profile", project.CoordinatorPlacement.ExecutorProfileID)
	coordinator, err := f.tasks.GetTask(ctx, project.MainTaskID)
	require.NoError(t, err)
	require.Equal(t, models.ProjectSSHBinding{ConnectionID: "connection-1", RouteStamp: "route-1"}, taskSSHBinding(coordinator))
	require.Equal(t, "ssh-executor-profile", workerPlacement(coordinator))
	_, executor, profile, err := f.service.ResolveTaskLaunch(ctx, coordinator, nil, "", "", "")
	require.NoError(t, err)
	require.Equal(t, "ssh-executor", executor)
	require.Equal(t, "ssh-executor-profile", profile)
	stored, err := f.newService().Get(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.Equal(t, project.CoordinatorPlacement, stored.CoordinatorPlacement)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	require.Equal(t, "executor-profile", worker.ExecutorProfileID)
	_, _, _, err = f.service.ResolveTaskLaunch(ctx, coordinator, nil, "", "", "executor-profile")
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
	f.tasks.sshRouteStamp = "route-2"
	_, _, _, err = f.service.ResolveTaskLaunch(ctx, coordinator, nil, "", "", "")
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
	req.CoordinatorExecutorProfileID = ""
	_, err = f.service.Create(ctx, req)
	require.ErrorIs(t, err, ErrRevisionConflict)
	git := f.createRequest("advisory")
	git.CoordinatorExecutorProfileID = "ssh-executor-profile"
	_, err = f.service.Create(ctx, git)
	require.ErrorIs(t, err, ErrExecutorIncompatible)
}
