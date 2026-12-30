package projects

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

func TestProjectScratchSourceModePersistsAndRoutesExplicitEmptySources(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	req := f.createRequest("advisory")
	req.RepositoryIDs, req.PrimaryRepositoryID = nil, ""
	_, err := f.service.Create(ctx, req)
	require.ErrorIs(t, err, ErrInvalidProject, "omitting repositories must not implicitly opt into scratch mode")
	req.SourceMode = ProjectSourceScratch
	project, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, ProjectSourceScratch, project.SourceMode)
	require.Empty(t, project.RepositoryIDs)
	require.Empty(t, project.PrimaryRepositoryID)
	require.True(t, validScratchProjectTaskSources(ptrCreateRequest(f.tasks.createRequests[project.MainTaskID])))
	retried, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, project.MainTaskID, retried.MainTaskID)
	scratch, err := f.newService().ScratchSourceMode(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.True(t, scratch)

	editName := "Research notes"
	updated, err := f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{Revision: project.Revision, Name: &editName})
	require.NoError(t, err)
	require.Equal(t, ProjectSourceScratch, updated.SourceMode)
	repo := "repo-1"
	_, err = f.service.Update(ctx, project.WorkspaceID, project.ID, UpdateRequest{Revision: updated.Revision, RepositoryIDs: []string{repo}, PrimaryRepositoryID: &repo})
	require.ErrorIs(t, err, ErrInvalidProject)

	workerReq := CreateWorkerRequest{Tier: models.AgentProjectTierEconomy, Title: "Collect evidence", Prompt: "Summarize the supplied notes"}
	worker := f.createWorker(t, project.MainTaskID, workerReq)
	require.True(t, validScratchProjectTaskSources(ptrCreateRequest(f.tasks.createRequests[worker.WorkerTaskID])))
	require.Empty(t, worker.Repositories)
	workerReq.Repositories = []WorkerRepositoryInput{{RepositoryID: repo}}
	_, err = f.service.CreateWorker(ctx, project.MainTaskID, workerReq)
	require.ErrorIs(t, err, ErrInvalidWorkerRequest)
	workerReq.Repositories, workerReq.AutoArchive = nil, true
	_, err = f.service.CreateWorker(ctx, project.MainTaskID, workerReq)
	require.ErrorIs(t, err, ErrInvalidWorkerRequest)

	forged := f.tasks.createRequests[worker.WorkerTaskID]
	forged.WorkspacePath = t.TempDir()
	require.ErrorIs(t, f.service.AuthorizeTaskCreation(ctx, &forged), taskservice.ErrAgentProjectTaskForbidden)
	forged.WorkspacePath, forged.WorkspaceSources = "", nil
	require.ErrorIs(t, f.service.AuthorizeTaskCreation(ctx, &forged), taskservice.ErrAgentProjectTaskForbidden)
}

func ptrCreateRequest(req taskservice.CreateTaskRequest) *taskservice.CreateTaskRequest { return &req }

func TestProjectScratchSourceModeRejectsMixedOrUnknownSelection(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	req := f.createRequest("advisory")
	req.SourceMode = ProjectSourceScratch
	_, err := f.service.Create(ctx, req)
	require.ErrorIs(t, err, ErrInvalidProject)
	req.SourceMode, req.RepositoryIDs, req.PrimaryRepositoryID = "unknown", nil, ""
	_, err = f.service.Create(ctx, req)
	require.ErrorIs(t, err, ErrInvalidProject)
	project := f.createProject(t, "advisory")
	require.Equal(t, ProjectSourceRepository, project.SourceMode)
	scratch, err := f.service.ScratchSourceMode(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.False(t, scratch)
}
