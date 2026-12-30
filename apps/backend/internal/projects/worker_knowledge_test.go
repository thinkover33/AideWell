package projects

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWorkerKnowledgeReadOnlyAndProjectScoped(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	p := f.createProject(t, DelegationModeAdvisory)
	q := f.createProject(t, DelegationModeAdvisory)
	w := f.createWorker(t, p.MainTaskID, CreateWorkerRequest{})
	other := f.createWorker(t, q.MainTaskID, CreateWorkerRequest{})
	for _, item := range []struct {
		project     *ProjectView
		note, value string
	}{{p, "P-specific notes", "P-specific 夹爪"}, {q, "Q-specific notes", "Q-specific 夹爪"}} {
		_, rev, err := f.service.ReadNotes(ctx, item.project.MainTaskID)
		require.NoError(t, err)
		_, err = f.service.WriteNotes(ctx, item.project.MainTaskID, item.note, rev)
		require.NoError(t, err)
		zero := int64(0)
		_, err = f.service.WriteCoordinatorMemory(ctx, item.project.MainTaskID, MemoryWrite{
			Key: "decision", Kind: "decision", Title: "实验", Content: item.value, ExpectedRevision: &zero,
		})
		require.NoError(t, err)
	}
	reloaded := f.newService()
	content, rev, err := reloaded.ReadWorkerNotes(ctx, w.WorkerTaskID)
	require.NoError(t, err)
	require.Equal(t, "P-specific notes", content)
	require.NotEmpty(t, rev)
	r, err := reloaded.SearchWorkerMemory(ctx, w.WorkerTaskID, MemoryQuery{Query: "夹爪"})
	require.NoError(t, err)
	require.Len(t, r.Records, 1)
	require.Equal(t, "P-specific 夹爪", r.Records[0].Content)
	r, err = reloaded.SearchWorkerMemory(ctx, other.WorkerTaskID, MemoryQuery{Query: "夹爪"})
	require.NoError(t, err)
	require.Len(t, r.Records, 1)
	require.Equal(t, "Q-specific 夹爪", r.Records[0].Content)
	_, err = reloaded.SearchWorkerMemory(ctx, p.MainTaskID, MemoryQuery{})
	require.ErrorIs(t, err, ErrInvalidProject)
	_, err = reloaded.WriteNotes(ctx, w.WorkerTaskID, "overwrite", rev)
	require.ErrorIs(t, err, ErrCoordinatorRequired)

	now := time.Now()
	f.tasks.mu.Lock()
	f.tasks.tasks[w.WorkerTaskID].ArchivedAt = &now
	f.tasks.mu.Unlock()
	_, _, err = reloaded.ReadWorkerNotes(ctx, w.WorkerTaskID)
	require.ErrorIs(t, err, ErrInvalidProject)
}
