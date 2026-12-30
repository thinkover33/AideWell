package process

import (
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/config"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/kandev/kandev/pkg/agent"
	"github.com/stretchr/testify/require"
)

func TestBuildAdapterConfigBindsProjectNativeRoleToMCPProfile(t *testing.T) {
	for _, tc := range []struct {
		name    string
		surface p.Surface
		want    string
	}{
		{name: "coordinator", surface: p.SurfaceProjectCoordinator, want: "primary contact for the user"},
		{name: "worker", surface: p.SurfaceProjectWorker, want: "project Worker, not the project Coordinator"},
		{name: "ordinary", surface: p.SurfaceKanbanTask},
		{name: "other coordinator", surface: p.SurfaceCoordinator},
		{name: "legacy no profile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.InstanceConfig{
				AgentArgs: []string{"cat"}, WorkDir: t.TempDir(), AgentEnv: []string{"PATH=/usr/bin"},
				Protocol: agent.ProtocolACP,
			}
			if tc.surface != "" {
				profile := p.New(tc.surface, nil, nil)
				cfg.McpProfile = &profile
			}
			m := &Manager{cfg: cfg, logger: newTestLogger(t)}
			require.NoError(t, m.buildAdapterConfig())
			t.Cleanup(func() { _ = m.adapter.Close() })
			actual := m.adapterCfg.ToSharedConfig().ProjectRoleInstructions
			if tc.want == "" {
				require.Empty(t, actual)
			} else {
				require.Contains(t, actual, tc.want)
			}
		})
	}
}
