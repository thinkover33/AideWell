package projects

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestProjectPreservedArtifactsVersionsAndScope(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	req := f.createRequest(DelegationModeAdvisory)
	req.SourceMode = ProjectSourceScratch
	req.RepositoryIDs, req.PrimaryRepositoryID = nil, ""
	p, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	w := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(w.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	root := filepath.Join(filepath.Dir(f.contextRoot), "tasks", p.WorkspaceID, w.WorkerTaskID)
	require.NoError(t, os.MkdirAll(root, 0700))
	require.NoError(t, workspaces.WriteOwnershipMarker(root, workspaces.OwnershipMarker{TaskID: w.WorkerTaskID, WorkspaceID: p.WorkspaceID, TaskDirName: w.WorkerTaskID, LayoutVersion: workspaces.LayoutVersionScratch}))
	name := "夹爪 结果.txt"
	path := filepath.Join(root, name)
	require.NoError(t, os.WriteFile(path, []byte("version one"), 0600))
	r1 := f.submitAndReadyReport(t, w.WorkerTaskID, session.ID, "turn-1", "sub-1", "one", []string{name, "https://example.com/reference"})
	accept1 := WorkerActionRequest{WorkerTaskID: w.WorkerTaskID, ReportID: r1.ReportID, Generation: r1.Generation, RequestID: "accept-1", PreserveLocalArtifacts: true}
	_, err = f.service.AcceptWorkerByCoordinator(ctx, p.MainTaskID, accept1)
	require.NoError(t, err)
	_, err = f.service.AcceptWorkerByCoordinator(ctx, p.MainTaskID, accept1)
	require.NoError(t, err)
	_, err = f.service.RequestChangesByCoordinator(ctx, p.MainTaskID, WorkerActionRequest{WorkerTaskID: w.WorkerTaskID, ReportID: r1.ReportID, Generation: r1.Generation, RequestID: "revise", Message: "update output"})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte("version two"), 0600))
	r2 := f.submitAndReadyReport(t, w.WorkerTaskID, session.ID, "turn-2", "sub-2", "two", []string{name})
	accept2 := WorkerActionRequest{WorkerTaskID: w.WorkerTaskID, ReportID: r2.ReportID, Generation: r2.Generation, RequestID: "accept-2", PreserveLocalArtifacts: true}
	_, err = f.service.AcceptWorkerByCoordinator(ctx, p.MainTaskID, accept2)
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(root))
	reopened := f.newService()
	items, _, err := reopened.WorkerHistory(ctx, p.WorkspaceID, p.ID, "", 50)
	require.NoError(t, err)
	require.Len(t, items, 2)
	byReport := map[string]PreservedArtifact{}
	for _, item := range items {
		require.Len(t, item.PreservedArtifacts, 1)
		byReport[item.ReportID] = item.PreservedArtifacts[0]
	}
	a, b := byReport[r1.ReportID], byReport[r2.ReportID]
	require.Equal(t, name, a.Name)
	require.Equal(t, name, b.Name)
	require.NotEqual(t, a.ID, b.ID)
	require.NotEqual(t, a.SHA256, b.SHA256)
	for _, pair := range []struct {
		artifact PreservedArtifact
		content  string
	}{{a, "version one"}, {b, "version two"}} {
		got, err := reopened.DownloadPreservedArtifact(ctx, p.WorkspaceID, p.ID, pair.artifact.ID)
		require.NoError(t, err)
		require.Equal(t, pair.content, string(got.Data))
	}
	other := f.createProject(t, DelegationModeAdvisory)
	_, err = reopened.DownloadPreservedArtifact(ctx, other.WorkspaceID, other.ID, a.ID)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = reopened.DownloadPreservedArtifact(ctx, "foreign-workspace", p.ID, a.ID)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = f.db.Exec("UPDATE project_preserved_artifacts SET content=? WHERE id=?", []byte("corruption!"), a.ID)
	require.NoError(t, err)
	_, err = reopened.DownloadPreservedArtifact(ctx, p.WorkspaceID, p.ID, a.ID)
	require.ErrorIs(t, err, ErrArtifactPreservation)
}

func TestProjectArtifactFailureLeavesReportReviewable(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	req := f.createRequest(DelegationModeAdvisory)
	req.SourceMode = ProjectSourceScratch
	req.RepositoryIDs, req.PrimaryRepositoryID = nil, ""
	p, err := f.service.Create(ctx, req)
	require.NoError(t, err)
	w := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(w.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	root := filepath.Join(filepath.Dir(f.contextRoot), "tasks", p.WorkspaceID, w.WorkerTaskID)
	require.NoError(t, os.MkdirAll(root, 0700))
	require.NoError(t, workspaces.WriteOwnershipMarker(root, workspaces.OwnershipMarker{TaskID: w.WorkerTaskID, WorkspaceID: p.WorkspaceID, TaskDirName: w.WorkerTaskID, LayoutVersion: workspaces.LayoutVersionScratch}))
	require.NoError(t, os.WriteFile(filepath.Join(root, "ok.txt"), []byte("ok"), 0600))
	report := f.submitAndReadyReport(t, w.WorkerTaskID, session.ID, "turn-1", "sub-1", "missing", []string{"ok.txt", "missing.txt"})
	_, err = f.service.AcceptWorkerByCoordinator(ctx, p.MainTaskID, WorkerActionRequest{WorkerTaskID: w.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation, RequestID: "accept-failed", PreserveLocalArtifacts: true})
	require.ErrorIs(t, err, ErrArtifactPreservation)
	view, err := f.service.GetWorker(ctx, p.MainTaskID, w.WorkerTaskID)
	require.NoError(t, err)
	require.Equal(t, WorkerStateReviewable, view.ReviewState)
	_, err = f.service.store.GetHandoffByReport(ctx, report.ReportID)
	require.ErrorIs(t, err, ErrNotFound)
	var count int
	require.NoError(t, f.db.Get(&count, "SELECT count(*) FROM project_preserved_artifacts"))
	require.Zero(t, count)
	project, err := f.service.store.Get(ctx, p.WorkspaceID, p.ID)
	require.NoError(t, err)
	task, err := f.tasks.GetTask(ctx, w.WorkerTaskID)
	require.NoError(t, err)
	for _, path := range []string{"../outside.txt", "context/notes.md", "source/original.txt", "x:stream", "./ok.txt", ".git/config"} {
		_, err = f.service.captureReportArtifacts(ctx, project, task, &WorkerReport{ID: report.ReportID, Artifacts: []string{path}})
		require.ErrorIs(t, err, ErrArtifactPreservation, path)
	}
	// A directory link under an otherwise valid task root must never be
	// followed to a different project / original folder.
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret fixture"), 0600))
	if err := os.Symlink(outside, filepath.Join(root, "alias")); err == nil {
		_, err = f.service.captureReportArtifacts(ctx, project, task, &WorkerReport{ID: report.ReportID, Artifacts: []string{"alias/secret.txt"}})
		require.ErrorIs(t, err, ErrArtifactPreservation)
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "large.bin"), make([]byte, maxPreservedArtifactBytes+1), 0600))
	_, err = f.service.captureReportArtifacts(ctx, project, task, &WorkerReport{ID: report.ReportID, Artifacts: []string{"large.bin"}})
	require.ErrorIs(t, err, ErrArtifactPreservation)
}
