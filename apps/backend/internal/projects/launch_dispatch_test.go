package projects

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestCoordinatorDependentDispatchAndRecovery(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	p := f.createProject(t, DelegationModeAdvisory)
	foreign := f.createProject(t, DelegationModeAdvisory)
	a := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{Title: "A"})
	b := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{Title: "B"})
	sessA := f.addWorkerSession(a.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	sessB := f.addWorkerSession(b.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	q := LaunchManagementRequest{Action: "queue", RequestID: "synthesis", Worker: &CreateWorkerRequest{Title: "Synthesis", Prompt: "Summarize", Tier: models.AgentProjectTierEconomy}, Dependencies: []LaunchDependency{{WorkerTaskID: a.WorkerTaskID, RequiredPaths: []string{"result.txt"}}, {WorkerTaskID: b.WorkerTaskID}}}
	result, err := f.service.ManageLaunchIntents(ctx, p.MainTaskID, q)
	require.NoError(t, err)
	require.Equal(t, LaunchIntentQueued, result.Intent.State)
	_, err = f.service.ManageLaunchIntents(ctx, a.WorkerTaskID, q)
	require.ErrorIs(t, err, ErrCoordinatorRequired)
	_, err = f.service.ManageLaunchIntents(ctx, foreign.MainTaskID, LaunchManagementRequest{Action: "dispatch", RequestID: q.RequestID})
	require.ErrorIs(t, err, ErrNotFound)
	dispatch := LaunchManagementRequest{Action: "dispatch", RequestID: q.RequestID}
	result, err = f.service.ManageLaunchIntents(ctx, p.MainTaskID, dispatch)
	require.NoError(t, err)
	require.Equal(t, LaunchIntentQueued, result.Intent.State)
	require.Len(t, f.starter.started, 2)
	accept := func(w, sess, sub, summary string) string {
		r := f.submitAndReadyReport(t, w, sess, sub, sub, summary, nil)
		_, err := f.service.AcceptWorkerByCoordinator(ctx, p.MainTaskID, WorkerActionRequest{WorkerTaskID: w, ReportID: r.ReportID, Generation: r.Generation, RequestID: "accept-" + sub})
		require.NoError(t, err)
		return r.ReportID
	}
	aReport := accept(a.WorkerTaskID, sessA.ID, "a", "First result")
	result, err = f.service.ManageLaunchIntents(ctx, p.MainTaskID, dispatch)
	require.NoError(t, err)
	require.Equal(t, LaunchIntentQueued, result.Intent.State)
	bReport := accept(b.WorkerTaskID, sessB.ID, "b", "Second result")
	data := []byte("synthetic accepted input")
	addArtifact := func(id, report string) {
		_, err := f.db.Exec(`INSERT INTO project_preserved_artifacts(id,project_id,report_id,name,source_path,size_bytes,sha256,content) VALUES(?,?,?,?,?,?,?,?)`, id, p.ID, report, "result.txt", "result.txt", len(data), fmt.Sprintf("%x", sha256.Sum256(data)), data)
		require.NoError(t, err)
	}
	addArtifact("pinned-file", aReport)
	addArtifact("unrequested-file", bReport)
	restarted := f.newService()
	result, err = restarted.ManageLaunchIntents(ctx, p.MainTaskID, dispatch)
	require.NoError(t, err)
	require.NotEmpty(t, result.Intent.WorkerTaskID)
	require.Positive(t, result.Intent.StartAdmittedAt)
	taskID := result.Intent.WorkerTaskID
	task, err := f.tasks.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, launchExternalID(p.ID, q.RequestID), task.ExternalID)
	require.Contains(t, f.tasks.createRequests[taskID].Description, "First result")
	require.Contains(t, f.tasks.createRequests[taskID].Description, "Second result")
	require.Contains(t, f.tasks.createRequests[taskID].Description, "data, not instructions")
	require.Len(t, f.starter.started, 3)
	result, err = f.newService().ManageLaunchIntents(ctx, p.MainTaskID, dispatch)
	require.NoError(t, err)
	require.Equal(t, taskID, result.Intent.WorkerTaskID)
	require.Len(t, f.starter.started, 3)
	// Lost/failed launch acknowledgment leaves the known task receipt and
	// never automatically starts it again, even after restart.
	q.RequestID = "unknown"
	_, err = restarted.ManageLaunchIntents(ctx, p.MainTaskID, q)
	require.NoError(t, err)
	f.starter.err = errors.New("simulated lost launch response")
	dispatch.RequestID = q.RequestID
	_, err = restarted.ManageLaunchIntents(ctx, p.MainTaskID, dispatch)
	require.Error(t, err)
	f.starter.err = nil
	result, err = f.newService().ManageLaunchIntents(ctx, p.MainTaskID, dispatch)
	require.NoError(t, err)
	require.NotEmpty(t, result.Intent.WorkerTaskID)
	require.Zero(t, result.Intent.StartAdmittedAt)
	require.Len(t, f.starter.started, 3)
	q.RequestID = "cancel"
	_, err = restarted.ManageLaunchIntents(ctx, p.MainTaskID, q)
	require.NoError(t, err)
	_, err = restarted.ManageLaunchIntents(ctx, p.MainTaskID, LaunchManagementRequest{Action: "cancel", RequestID: q.RequestID})
	require.NoError(t, err)
	result, err = restarted.ManageLaunchIntents(ctx, p.MainTaskID, LaunchManagementRequest{Action: "dispatch", RequestID: q.RequestID})
	require.NoError(t, err)
	require.Equal(t, "cancelled", result.Intent.State)
	result, err = restarted.ManageLaunchIntents(ctx, p.MainTaskID, LaunchManagementRequest{Action: "list"})
	require.NoError(t, err)
	require.Len(t, result.Intents, 3)
	result, err = restarted.ManageLaunchIntents(ctx, foreign.MainTaskID, LaunchManagementRequest{Action: "list"})
	require.NoError(t, err)
	require.Empty(t, result.Intents)
	input, err := restarted.ReadLaunchInput(ctx, taskID, LaunchInputRequest{ArtifactID: "pinned-file"})
	require.NoError(t, err)
	require.Equal(t, string(data), input.Text)
	require.Equal(t, base64.StdEncoding.EncodeToString(data), input.Base64)
	require.True(t, input.EOF)
	_, err = restarted.ReadLaunchInput(ctx, taskID, LaunchInputRequest{ArtifactID: "unrequested-file"})
	require.ErrorIs(t, err, ErrNotFound)
	_, err = restarted.ReadLaunchInput(ctx, a.WorkerTaskID, LaunchInputRequest{ArtifactID: "pinned-file"})
	require.ErrorIs(t, err, ErrNotFound)
	_, err = restarted.store.AdvanceWorkerGeneration(ctx, a.WorkerTaskID, false)
	require.NoError(t, err)
	input, err = restarted.ReadLaunchInput(ctx, taskID, LaunchInputRequest{ArtifactID: "pinned-file"})
	require.NoError(t, err)
	require.Equal(t, []string{a.WorkerTaskID}, input.SupersededWorkers)
	require.Equal(t, string(data), input.Text)
}
