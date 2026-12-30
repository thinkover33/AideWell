package projects

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestProjectLaunchIntentClaimsCurrentAcceptedEvidenceOnce(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	p := f.createProject(t, DelegationModeAdvisory)
	a := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{Title: "A"})
	b := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{Title: "B"})
	aSession := f.addWorkerSession(a.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	bSession := f.addWorkerSession(b.WorkerTaskID, models.TaskSessionStateWaitingForInput)

	store := f.service.store
	req := CreateWorkerRequest{Tier: models.AgentProjectTierEconomy, Title: "Synthesis", Prompt: "Read both accepted handoffs"}
	deps := []LaunchDependency{{WorkerTaskID: a.WorkerTaskID, RequiredPaths: []string{"result.txt"}}, {WorkerTaskID: b.WorkerTaskID}}
	queued, err := store.QueueLaunchIntent(ctx, p.ID, "synthesis", req, deps)
	require.NoError(t, err)
	require.Equal(t, LaunchIntentQueued, queued.State)
	replay, err := store.QueueLaunchIntent(ctx, p.ID, "synthesis", req, []LaunchDependency{deps[1], deps[0]})
	require.NoError(t, err)
	require.Equal(t, queued, replay)
	changed := req
	changed.Prompt = "different work"
	_, err = store.QueueLaunchIntent(ctx, p.ID, "synthesis", changed, deps)
	require.ErrorIs(t, err, ErrLaunchRequestConflict)
	_, err = store.ClaimLaunchIntent(ctx, p.ID, "synthesis")
	require.ErrorIs(t, err, ErrLaunchDependenciesBlocked)

	a1 := f.submitAndReadyReport(t, a.WorkerTaskID, aSession.ID, "a1", "a1", "old", []string{"result.txt"})
	// A submitted report is not an accepted handoff.
	_, err = store.ClaimLaunchIntent(ctx, p.ID, "synthesis")
	require.ErrorIs(t, err, ErrLaunchDependenciesBlocked)
	accept := func(result *WorkerReportResult, workerID, artifactID, content string) {
		t.Helper()
		report, err := store.GetReport(ctx, result.ReportID)
		require.NoError(t, err)
		review, err := store.GetReview(ctx, workerID)
		require.NoError(t, err)
		review.State = WorkerStateArchivePending
		var files []artifactSnapshot
		if artifactID != "" {
			data := []byte(content)
			files = append(files, artifactSnapshot{PreservedArtifact: PreservedArtifact{
				ID: artifactID, ReportID: report.ID, Name: "result.txt", SourcePath: "result.txt", Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data)),
			}, Data: data})
		}
		// Simulate a crash immediately after the atomic acceptance transaction,
		// before an action receipt or project-change notification can be sent.
		require.NoError(t, store.AcceptReport(ctx, review, report, WorkerStateArchivePending, files...))
	}
	accept(a1, a.WorkerTaskID, "artifact-old", "version one")
	_, err = store.ClaimLaunchIntent(ctx, p.ID, "synthesis")
	require.ErrorIs(t, err, ErrLaunchDependenciesBlocked)

	// Advance the first prerequisite while the other one is still pending.
	_, err = store.AdvanceWorkerGeneration(ctx, a.WorkerTaskID, false)
	require.NoError(t, err)
	b1 := f.submitAndReadyReport(t, b.WorkerTaskID, bSession.ID, "b1", "b1", "second", nil)
	accept(b1, b.WorkerTaskID, "", "")
	_, err = store.ClaimLaunchIntent(ctx, p.ID, "synthesis")
	require.ErrorIs(t, err, ErrLaunchDependenciesBlocked)

	a2 := f.submitAndReadyReport(t, a.WorkerTaskID, aSession.ID, "a2", "a2", "new but unpreserved", []string{"result.txt"})
	accept(a2, a.WorkerTaskID, "", "")
	_, err = store.ClaimLaunchIntent(ctx, p.ID, "synthesis")
	require.ErrorIs(t, err, ErrLaunchDependenciesBlocked, "old artifact cannot satisfy a newer generation")
	_, err = store.AdvanceWorkerGeneration(ctx, a.WorkerTaskID, false)
	require.NoError(t, err)
	a3 := f.submitAndReadyReport(t, a.WorkerTaskID, aSession.ID, "a3", "a3", "new preserved", []string{"result.txt"})
	accept(a3, a.WorkerTaskID, "artifact-new", "version three")

	// Open a separate database handle to model recovery with no event or
	// receipt from the old process. The claim is derived from durable state.
	var dbPath string
	require.NoError(t, f.db.Get(&dbPath, "SELECT file FROM pragma_database_list WHERE name='main'"))
	recoveredDB, err := sqlx.Open("sqlite3", dbPath)
	require.NoError(t, err)
	defer recoveredDB.Close()
	recovered := NewStore(recoveredDB)
	stillQueued, err := recovered.GetLaunchIntent(ctx, p.ID, "synthesis")
	require.NoError(t, err)
	require.Equal(t, LaunchIntentQueued, stillQueued.State)
	require.Empty(t, stillQueued.Manifest)
	// Duplicate wakeups from separate connections must not both claim.
	type outcome struct {
		intent *LaunchIntent
		err    error
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, 2)
	for _, candidate := range []*Store{store, recovered} {
		go func(s *Store) {
			<-start
			intent, err := s.ClaimLaunchIntent(ctx, p.ID, "synthesis")
			outcomes <- outcome{intent, err}
		}(candidate)
	}
	close(start)
	var claimed *LaunchIntent
	for range 2 {
		out := <-outcomes
		if out.err != nil {
			require.ErrorIs(t, out.err, ErrLaunchAlreadyClaimed)
		} else {
			require.Nil(t, claimed, "only one claimant may win")
			claimed = out.intent
		}
	}
	require.NotNil(t, claimed)
	require.Equal(t, LaunchIntentClaimed, claimed.State)
	require.Len(t, claimed.Manifest, 2)
	for _, ev := range claimed.Manifest {
		if ev.WorkerTaskID == a.WorkerTaskID {
			require.Equal(t, a3.ReportID, ev.ReportID)
			require.Equal(t, a3.Generation, ev.Generation)
			require.Len(t, ev.Artifacts, 1)
			require.Equal(t, "artifact-new", ev.Artifacts[0].ID)
		} else {
			require.Equal(t, b1.ReportID, ev.ReportID)
			require.Empty(t, ev.Artifacts)
		}
	}
	_, err = store.ClaimLaunchIntent(ctx, p.ID, "synthesis")
	require.ErrorIs(t, err, ErrLaunchAlreadyClaimed)
	_, err = store.AdvanceWorkerGeneration(ctx, a.WorkerTaskID, false)
	require.NoError(t, err)
	immutable, err := store.GetLaunchIntent(ctx, p.ID, "synthesis")
	require.NoError(t, err)
	require.Equal(t, claimed, immutable)
	// No side-effecting launcher is wired to the store primitive.
	require.Len(t, f.starter.started, 2)
}

func TestProjectLaunchIntentRejectsForeignDependenciesAndRequestScope(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	p := f.createProject(t, DelegationModeAdvisory)
	other := f.createProject(t, DelegationModeAdvisory)
	w := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{})
	foreign := f.createWorker(t, other.MainTaskID, CreateWorkerRequest{})
	store := f.service.store
	req := CreateWorkerRequest{Tier: models.AgentProjectTierEconomy, Title: "Child", Prompt: "Work"}
	for _, id := range []string{foreign.WorkerTaskID, p.MainTaskID, "missing"} {
		_, err := store.QueueLaunchIntent(ctx, p.ID, "invalid", req, []LaunchDependency{{WorkerTaskID: id}})
		require.ErrorIs(t, err, ErrWorkerNotFound)
		_, err = store.GetLaunchIntent(ctx, p.ID, "invalid")
		require.ErrorIs(t, err, ErrNotFound)
	}
	_, err := store.QueueLaunchIntent(ctx, p.ID, "valid", req, []LaunchDependency{{WorkerTaskID: w.WorkerTaskID}})
	require.NoError(t, err)
	_, err = store.GetLaunchIntent(ctx, other.ID, "valid")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = store.ClaimLaunchIntent(ctx, other.ID, "valid")
	require.ErrorIs(t, err, ErrNotFound)
}
