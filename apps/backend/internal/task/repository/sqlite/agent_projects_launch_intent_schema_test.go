package sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProjectLaunchIntentSchemaReplay(t *testing.T) {
	repo := newRepoForEntityTests(t)
	for range 2 {
		require.NoError(t, repo.initSchema())
	}
	var n int
	require.NoError(t, repo.db.Get(&n, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='project_launch_intents'`))
	require.Equal(t, 1, n)
	require.NoError(t, repo.db.Get(&n, `SELECT COUNT(*) FROM pragma_table_info('project_launch_intents') WHERE name IN ('project_id','request_id','manifest_json','state','claimed_at')`))
	require.Equal(t, 5, n)
}
