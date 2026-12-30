package projects

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

func TestWorkerPlacementAllowlistAndPinnedResume(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	req := f.createRequest("advisory")
	req.WorkerExecutorProfileIDs = []string{"second-profile", "second-profile"}
	project, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, []string{"second-profile"}, project.WorkerExecutorProfileIDs)
	// Persisted project policy survives service reconstruction.
	reloaded := f.newService()
	stored, err := reloaded.Get(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.Equal(t, []string{"second-profile"}, stored.WorkerExecutorProfileIDs)
	_, err = reloaded.CreateWorker(ctx, project.MainTaskID, CreateWorkerRequest{
		Tier: "economy", Title: "Unknown executor", Prompt: "Work", ExecutorProfileID: "not-approved-profile",
	})
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{ExecutorProfileID: "second-profile"})
	require.Equal(t, "second-profile", worker.ExecutorProfileID)
	require.Equal(t, "second-profile", f.starter.placements[worker.WorkerTaskID])
	task, err := f.tasks.GetTask(ctx, worker.WorkerTaskID)
	require.NoError(t, err)
	require.Equal(t, "second-profile", workerPlacement(task))

	// An operator may revoke admission for future workers without moving
	// this existing worker or permitting a different requested executor.
	empty := []string{}
	_, err = f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{
		Revision: project.Revision, WorkerExecutorProfileIDs: &empty,
	})
	require.NoError(t, err)
	_, _, actual, err := reloaded.ResolveTaskLaunch(ctx, task, nil, "", "", "")
	require.NoError(t, err)
	require.Equal(t, "second-profile", actual)
	_, _, _, err = reloaded.ResolveTaskLaunch(ctx, task, nil, "", "", "executor-profile")
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
	wrongSession := &models.TaskSession{ID: "wrong", TaskID: task.ID,
		AgentProfileID: task.AgentProjectProfileID, ExecutorProfileID: "executor-profile"}
	_, _, _, err = reloaded.ResolveTaskLaunch(ctx, task, wrongSession, "", "", "")
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
	_, err = reloaded.CreateWorker(ctx, project.MainTaskID, CreateWorkerRequest{
		Tier: "economy", Title: "Revoked executor", Prompt: "Work", ExecutorProfileID: "second-profile",
	})
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
}

func TestQueuePinsProjectWorkerPlacement(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	req := f.createRequest("advisory")
	req.WorkerExecutorProfileIDs = []string{"second-profile"}
	project, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	prerequisite := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	queued, err := f.service.ManageLaunchIntents(ctx, project.MainTaskID, LaunchManagementRequest{
		Action: "queue", RequestID: "placement", Worker: &CreateWorkerRequest{
			Tier: "frontier", Title: "Follow up", Prompt: "Use evidence", ExecutorProfileID: "second-profile",
		}, Dependencies: []LaunchDependency{{WorkerTaskID: prerequisite.WorkerTaskID}},
	})
	require.NoError(t, err)
	require.Equal(t, "second-profile", queued.Intent.Request.ExecutorProfileID)
	reloaded := f.newService()
	got, err := reloaded.store.GetLaunchIntent(ctx, project.ID, "placement")
	require.NoError(t, err)
	require.Equal(t, "second-profile", got.Request.ExecutorProfileID)
	empty := []string{}
	_, err = f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{
		Revision: project.Revision, WorkerExecutorProfileIDs: &empty,
	})
	require.NoError(t, err)
	_, err = reloaded.ManageLaunchIntents(ctx, project.MainTaskID, LaunchManagementRequest{
		Action: "dispatch", RequestID: "placement",
	})
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
	got, err = reloaded.store.GetLaunchIntent(ctx, project.ID, "placement")
	require.NoError(t, err)
	require.Equal(t, LaunchIntentQueued, got.State)
	require.Empty(t, got.WorkerTaskID)
}

func TestSSHWorkerScratchPlacementPinsVerifiedRoute(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	req := f.createRequest("advisory")
	req.SourceMode = ProjectSourceScratch
	req.RepositoryIDs, req.PrimaryRepositoryID = nil, ""
	req.WorkerExecutorProfileIDs = []string{"ssh-executor-profile"}
	project, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{ExecutorProfileID: "ssh-executor-profile"})
	task, err := f.tasks.GetTask(ctx, worker.WorkerTaskID)
	require.NoError(t, err)
	require.Equal(t, models.ProjectSSHBinding{ConnectionID: "connection-1", RouteStamp: "route-1"}, taskSSHBinding(task))
	_, executorID, profileID, err := f.service.ResolveTaskLaunch(ctx, task, nil, "", "", "")
	require.NoError(t, err)
	require.Equal(t, "ssh-executor", executorID)
	require.Equal(t, "ssh-executor-profile", profileID)
	_, err = f.service.CreateWorker(ctx, project.MainTaskID, CreateWorkerRequest{
		Tier: "economy", Title: "forged", Prompt: "work", ExecutorProfileID: "ssh-executor-profile",
		SSHConnectionID: "other", SSHRouteStamp: "forged",
	})
	require.ErrorIs(t, err, ErrInvalidWorkerRequest)
	f.tasks.sshRouteStamp = "route-2"
	_, _, _, err = f.service.ResolveTaskLaunch(ctx, task, nil, "", "", "")
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
	// Git-backed sources have not yet been projected into a remote workspace.
	git := f.createRequest("advisory")
	git.WorkerExecutorProfileIDs = []string{"ssh-executor-profile"}
	_, err = f.service.Create(ctx, git)
	require.ErrorIs(t, err, ErrExecutorIncompatible)
}
