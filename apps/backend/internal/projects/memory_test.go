package projects

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestProjectMemoryAcceptedScopeAndRevisions(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	p := f.createProject(t, DelegationModeAdvisory)
	other := f.createProject(t, DelegationModeAdvisory)
	w := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(w.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	draft := f.submitAndReadyReport(t, w.WorkerTaskID, session.ID, "turn-1", "sub-1", "夹爪 draft sentinel", nil)
	r, err := f.service.SearchCoordinatorMemory(ctx, p.MainTaskID, MemoryQuery{Query: "夹爪"})
	require.NoError(t, err)
	require.Empty(t, r.AcceptedReports)
	zero := int64(0)
	input := MemoryWrite{Key: "gripper", ExpectedRevision: &zero, Kind: "fact", Title: "夹爪 π₀.₅", Content: "old assertion 100%", SourceReportID: draft.ReportID}
	_, err = f.service.WriteCoordinatorMemory(ctx, p.MainTaskID, input)
	require.ErrorIs(t, err, ErrInvalidProject)
	_, err = f.service.AcceptWorkerByCoordinator(ctx, p.MainTaskID, WorkerActionRequest{WorkerTaskID: w.WorkerTaskID, ReportID: draft.ReportID, Generation: draft.Generation, RequestID: "accept-1"})
	require.NoError(t, err)
	_, err = f.service.WriteCoordinatorMemory(ctx, other.MainTaskID, input)
	require.ErrorIs(t, err, ErrInvalidProject)
	_, err = f.service.WriteCoordinatorMemory(ctx, w.WorkerTaskID, input)
	require.ErrorIs(t, err, ErrCoordinatorRequired)
	record, err := f.service.WriteCoordinatorMemory(ctx, p.MainTaskID, input)
	require.NoError(t, err)
	require.EqualValues(t, 1, record.Revision)
	require.Equal(t, draft.ReportID, record.SourceReportID)
	_, err = f.service.WriteCoordinatorMemory(ctx, p.MainTaskID, input)
	require.ErrorIs(t, err, ErrRevisionConflict)
	one := int64(1)
	input.ExpectedRevision = &one
	input.Content = "new assertion 50_µm"
	input.Kind = "decision"
	record, err = f.service.WriteCoordinatorMemory(ctx, p.MainTaskID, input)
	require.NoError(t, err)
	require.EqualValues(t, 2, record.Revision)
	// Reload a fresh service over the same SQLite DB.
	reopened := f.newService()
	for _, q := range []string{"夹爪", "π₀.₅", "50_µm"} {
		got, err := reopened.SearchCoordinatorMemory(ctx, p.MainTaskID, MemoryQuery{Query: q})
		require.NoError(t, err)
		require.Len(t, got.Records, 1)
		require.EqualValues(t, 2, got.Records[0].Revision)
	}
	for _, q := range []string{"old assertion", "%", "50Xµm"} {
		got, err := reopened.SearchCoordinatorMemory(ctx, p.MainTaskID, MemoryQuery{Query: q})
		require.NoError(t, err)
		require.Empty(t, got.Records)
	}
	got, err := reopened.SearchCoordinatorMemory(ctx, p.MainTaskID, MemoryQuery{Query: "夹爪"})
	require.NoError(t, err)
	require.Len(t, got.AcceptedReports, 1)
	require.Equal(t, draft.ReportID, got.AcceptedReports[0].ReportID)
	got, err = reopened.SearchCoordinatorMemory(ctx, other.MainTaskID, MemoryQuery{})
	require.NoError(t, err)
	require.Empty(t, got.Records)
	require.Empty(t, got.AcceptedReports)
	got, err = reopened.SearchMemory(ctx, "wrong-workspace", p.ID, MemoryQuery{})
	require.ErrorIs(t, err, ErrNotFound)
	require.Nil(t, got)
	got, err = reopened.SearchCoordinatorMemory(ctx, p.MainTaskID, MemoryQuery{Key: "gripper"})
	require.NoError(t, err)
	require.Len(t, got.Records, 2)
	require.EqualValues(t, 1, got.Records[1].Revision)
	two := int64(2)
	input.ExpectedRevision = &two
	input.Kind = "withdrawn"
	input.Content = "superseded experiment"
	_, err = reopened.WriteCoordinatorMemory(ctx, p.MainTaskID, input)
	require.NoError(t, err)
	got, err = reopened.SearchCoordinatorMemory(ctx, p.MainTaskID, MemoryQuery{Query: "夹爪"})
	require.NoError(t, err)
	require.Empty(t, got.Records)
	require.Len(t, got.AcceptedReports, 1)
	got, err = reopened.SearchCoordinatorMemory(ctx, p.MainTaskID, MemoryQuery{Key: "gripper", BeforeRevision: 3})
	require.NoError(t, err)
	require.Len(t, got.Records, 2)
	require.EqualValues(t, 2, got.Records[0].Revision)
}
