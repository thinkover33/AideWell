package mcpmode

import "testing"

func TestInstanceModes(t *testing.T) {
	for _, mode := range InstanceModes() {
		if !IsInstanceMode(mode) {
			t.Errorf("IsInstanceMode(%q) = false, want true", mode)
		}
	}

	if IsInstanceMode(External) {
		t.Errorf("IsInstanceMode(%q) = true, want false", External)
	}
}

// TestCoordinator_IsAnInstanceMode proves the coordinator MCP mode value is
// accepted by the agentctl instance API, wired in by task 03.
func TestCoordinator_IsAnInstanceMode(t *testing.T) {
	if Coordinator != "coordinator" {
		t.Errorf("Coordinator = %q, want %q", Coordinator, "coordinator")
	}
	if !IsInstanceMode(Coordinator) {
		t.Errorf("IsInstanceMode(%q) = false, want true", Coordinator)
	}
}

func TestProjectModeForWorkspaceRecovery(t *testing.T) {
	for _, tc := range []struct {
		id, tier, want string
		valid          bool
	}{
		{"", "", "", true},
		{"p", "coordinator", ProjectCoordinator, true},
		{"p", "economy", ProjectWorker, true},
		{"p", "frontier", ProjectWorker, true},
		{"p", "", "", false},
		{"p", "unknown", "", false},
		{"", "coordinator", "", false},
	} {
		got, valid := ProjectMode(tc.id, tc.tier)
		if got != tc.want || valid != tc.valid {
			t.Errorf("ProjectMode(%q,%q) = %q/%v; want %q/%v", tc.id, tc.tier, got, valid, tc.want, tc.valid)
		}
	}
}
