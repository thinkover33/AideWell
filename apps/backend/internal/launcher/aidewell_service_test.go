package launcher

import "testing"

func TestAideWellBlocksLegacyNativeServiceCommands(t *testing.T) {
	original := executeServiceCommand
	defer func() { executeServiceCommand = original }()
	executeServiceCommand = func(string, ...string) error {
		t.Error("unexpected native service manager invocation")
		return nil
	}
	// Even if an upstream service is running, no public launcher command
	// may send commands to its OS service manager.
	for _, args := range [][]string{
		{"install"}, {"uninstall"}, {"start"}, {"stop"}, {"restart"}, {"logs"}, {"status"}, {"config"},
		{"self-update", "--intent", "never-read.json"},
	} {
		if code := runService(args, BuildInfo{}); code == 0 {
			t.Fatalf("legacy service command succeeded: %v", args)
		}
	}
}
