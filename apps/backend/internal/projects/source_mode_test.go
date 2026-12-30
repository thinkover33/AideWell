package projects

import (
	"context"
	"os"
	"path/filepath"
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
	scratch, _, err := f.newService().LocalSourceMode(ctx, project.WorkspaceID, project.ID)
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
	scratch, _, err := f.service.LocalSourceMode(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.False(t, scratch)
}

func TestProjectFolderSourcePersistsAndRejectsTaskSourceOverrides(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	source := filepath.Join(t.TempDir(), "科研 notes")
	require.NoError(t, os.MkdirAll(source, 0o700))
	source, err := filepath.EvalSymlinks(source)
	require.NoError(t, err)
	req := f.createRequest("advisory")
	req.SourceMode, req.FolderPath = ProjectSourceFolder, source
	req.RepositoryIDs, req.PrimaryRepositoryID = nil, ""
	project, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, ProjectSourceFolder, project.SourceMode)
	require.Equal(t, source, project.FolderPath)
	require.Empty(t, project.RepositoryIDs)
	local, folder, err := f.newService().LocalSourceMode(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.True(t, local)
	require.Equal(t, source, folder)
	coordinatorReq := f.tasks.createRequests[project.MainTaskID]
	require.True(t, validLocalProjectTaskSources(&project.Project, &coordinatorReq))
	require.Len(t, *coordinatorReq.WorkspaceSources, 1)
	require.Equal(t, taskservice.WorkspaceSourceFolder, (*coordinatorReq.WorkspaceSources)[0].Kind)
	require.Equal(t, source, (*coordinatorReq.WorkspaceSources)[0].LocalPath)

	retry, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	require.Equal(t, project.MainTaskID, retry.MainTaskID)
	changed := req
	changed.FolderPath = t.TempDir()
	_, err = f.service.Create(ctx, changed)
	require.ErrorIs(t, err, ErrRevisionConflict)

	workerReq := CreateWorkerRequest{Tier: models.AgentProjectTierEconomy, Title: "Read notes", Prompt: "Summarize"}
	worker, err := f.service.CreateWorker(ctx, project.MainTaskID, workerReq)
	require.NoError(t, err)
	workerTask := f.tasks.createRequests[worker.WorkerTaskID]
	require.True(t, validLocalProjectTaskSources(&project.Project, &workerTask))
	forgedSources := []taskservice.WorkspaceSourceInput{{Kind: taskservice.WorkspaceSourceFolder, DisplayName: "source", LocalPath: t.TempDir()}}
	workerTask.WorkspaceSources = &forgedSources
	require.ErrorIs(t, f.service.AuthorizeTaskCreation(ctx, &workerTask), taskservice.ErrAgentProjectTaskForbidden)
	workerReq.AutoArchive = true
	_, err = f.service.CreateWorker(ctx, project.MainTaskID, workerReq)
	require.ErrorIs(t, err, ErrInvalidWorkerRequest)
	workerReq.AutoArchive = false
	require.NoError(t, os.Rename(source, source+"-moved"))
	_, err = f.service.CreateWorker(ctx, project.MainTaskID, workerReq)
	require.ErrorIs(t, err, ErrInvalidProject)
	// The path is retained for recovery rather than replaced by an empty folder.
	recovered, err := f.service.Get(ctx, project.WorkspaceID, project.ID)
	require.NoError(t, err)
	require.Equal(t, source, recovered.FolderPath)
}

func TestProjectFolderSourceRequiresExplicitExternalDirectory(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	ctx := context.Background()
	req := f.createRequest("advisory")
	req.RepositoryIDs, req.PrimaryRepositoryID = nil, ""
	req.SourceMode = ProjectSourceFolder
	for _, invalid := range []string{"", "relative", f.contextRoot, filepath.Dir(f.contextRoot)} {
		req.FolderPath = invalid
		_, err := f.service.Create(ctx, req)
		require.ErrorIs(t, err, ErrInvalidProject)
	}
	req.SourceMode, req.FolderPath = ProjectSourceScratch, t.TempDir()
	_, err := f.service.Create(ctx, req)
	require.ErrorIs(t, err, ErrInvalidProject)
}

func validScratchProjectTaskSources(req *taskservice.CreateTaskRequest) bool {
	return validLocalProjectTaskSources(&Project{SourceMode: ProjectSourceScratch}, req)
}
