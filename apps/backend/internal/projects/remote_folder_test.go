package projects

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/projectsource"
	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

func TestRemoteFolderProjectPinsSourceAndWorkerPlacement(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	req := f.createRequest("advisory")
	req.SourceMode = ProjectSourceRemoteFolder
	req.RepositoryIDs, req.PrimaryRepositoryID = nil, ""
	req.RemoteFolderPath = "/research/项目"
	req.RemoteFolderExecutorProfileID = "ssh-executor-profile"
	_, err := f.service.Create(ctx, req)
	require.ErrorIs(t, err, ErrExecutorIncompatible)
	calls := 0
	f.service.SetRemoteFolderProbe(func(_ context.Context, executorID, connectionID, stamp, folder, root string) (projectsource.RemoteFolderIdentity, string, error) {
		calls++
		require.Equal(t, "ssh-executor", executorID)
		require.Equal(t, "connection-1", connectionID)
		require.Equal(t, "route-1", stamp)
		require.Equal(t, req.RemoteFolderPath, folder)
		require.Empty(t, root)
		return projectsource.RemoteFolderIdentity{Path: folder, Device: 1, Inode: 42}, "/home/research/.kandev", nil
	})
	project, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.Equal(t, "executor-profile", project.ExecutorProfileID)
	require.Empty(t, project.FolderPath)
	require.Equal(t, []string{"ssh-executor-profile"}, project.WorkerExecutorProfileIDs)
	require.Equal(t, req.RemoteFolderPath, project.RemoteFolder.Identity.Path)
	require.Equal(t, uint64(42), project.RemoteFolder.Identity.Inode)
	coordinator, err := f.tasks.GetTask(ctx, project.MainTaskID)
	require.NoError(t, err)
	require.Equal(t, models.ProjectSSHBinding{}, taskSSHBinding(coordinator))
	expected := *project.RemoteFolder
	reloaded := f.newService()
	stored, err := reloaded.Get(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.Equal(t, &expected, stored.RemoteFolder)
	scratch, localPath, err := reloaded.LocalSourceMode(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.True(t, scratch)
	require.Empty(t, localPath)
	same, err := reloaded.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, project.ID, same.ID)
	req.RemoteFolderPath += "/other"
	_, err = reloaded.Create(ctx, req)
	require.ErrorIs(t, err, ErrRevisionConflict)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	require.Equal(t, "ssh-executor-profile", worker.ExecutorProfileID)
	task, err := f.tasks.GetTask(ctx, worker.WorkerTaskID)
	require.NoError(t, err)
	require.Equal(t, models.ProjectSSHBinding{ConnectionID: "connection-1", RouteStamp: "route-1"}, taskSSHBinding(task))
	require.Empty(t, *f.tasks.createRequests[worker.WorkerTaskID].WorkspaceSources)
	_, err = f.service.CreateWorker(ctx, project.MainTaskID, CreateWorkerRequest{Tier: "economy", Title: "wrong host", Prompt: "work", ExecutorProfileID: "executor-profile"})
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
	empty := []string{}
	_, err = f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{Revision: project.Revision, WorkerExecutorProfileIDs: &empty})
	require.ErrorIs(t, err, ErrInvalidProject)
	f.tasks.sshRouteStamp = "route-2"
	_, _, _, err = f.service.ResolveTaskLaunch(ctx, task, nil, "", "", "")
	require.ErrorIs(t, err, taskservice.ErrAgentProjectTaskForbidden)
}
