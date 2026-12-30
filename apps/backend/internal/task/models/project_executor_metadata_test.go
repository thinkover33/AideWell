package models

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProjectExecutorPlacementProtectedAgainstMetadataEdits(t *testing.T) {
	existing := map[string]interface{}{MetaKeyAgentProjectExecutorProfile: "approved"}
	for _, requested := range []map[string]interface{}{
		nil, {}, {MetaKeyAgentProjectExecutorProfile: "wrong"},
	} {
		require.Equal(t, "approved", ProtectedTaskMetadataUpdate(existing, requested)[MetaKeyAgentProjectExecutorProfile])
	}
	_, forged := ProtectedTaskMetadataUpdate(nil, map[string]interface{}{MetaKeyAgentProjectExecutorProfile: "wrong"})[MetaKeyAgentProjectExecutorProfile]
	require.False(t, forged)
}
