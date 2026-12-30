package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestCodexACPRuntimeNoLongerBindMountsHostHome(t *testing.T) {
	a := NewCodexACP()
	rt := a.Runtime()

	for _, m := range rt.Mounts {
		if strings.Contains(m.Source, "{home}") {
			t.Fatalf("codex Mounts unexpectedly references {home}: %+v", m)
		}
	}
}

func TestCodexACP_PermissionSettings_NoBridgeCLIFlags(t *testing.T) {
	settings := NewCodexACP().PermissionSettings()
	if len(settings) != 0 {
		t.Fatalf("PermissionSettings() = %#v, want no Codex ACP bridge CLI flags", settings)
	}
}

func TestCodexACP_BuildCommand_NoCodexCLIFlags(t *testing.T) {
	agent := NewCodexACP()
	want := agent.ManagedNPMRuntime().CachedACPCommand().Args()
	cmd := agent.BuildCommand(CommandOptions{
		PermissionValues: map[string]bool{PermissionKeyAutoApprove: true},
	})
	if !slices.Equal(cmd.Args(), want) {
		t.Fatalf("BuildCommand = %#v, want %#v", cmd.Args(), want)
	}
}

func TestCodexACP_UsesAgentClientProtocolBridge(t *testing.T) {
	a := NewCodexACP()
	want := a.ManagedNPMRuntime().CachedACPCommand().Args()

	if got := a.BuildCommand(CommandOptions{}).Args(); !slices.Equal(got, want) {
		t.Fatalf("BuildCommand = %#v, want %#v", got, want)
	}
	if got := a.Runtime().Cmd.Args(); !slices.Equal(got, want) {
		t.Fatalf("Runtime Cmd = %#v, want %#v", got, want)
	}
	if got := a.InferenceConfig().Command.Args(); !slices.Equal(got, want) {
		t.Fatalf("Inference Command = %#v, want %#v", got, want)
	}
	wantInstall := "npm install -g @openai/codex @agentclientprotocol/codex-acp"
	if got := a.InstallScript(); got != wantInstall {
		t.Fatalf("InstallScript = %q, want %q", got, wantInstall)
	}
}

func TestCodexACPSessionDirTemplate(t *testing.T) {
	a := NewCodexACP()
	cfg := a.Runtime().SessionConfig

	if cfg.SessionDirTemplate != "{home}/.codex" {
		t.Fatalf("SessionDirTemplate = %q, want %q", cfg.SessionDirTemplate, "{home}/.codex")
	}
	if cfg.SessionDirTarget != "/root/.codex" {
		t.Fatalf("SessionDirTarget = %q, want %q", cfg.SessionDirTarget, "/root/.codex")
	}
}

func TestCodexACPLocalBridgeSelection(t *testing.T) {
	a := NewCodexACP()
	t.Setenv("PATH", t.TempDir())
	if got := a.HostUtilityInferenceConfig().Command.Args(); !slices.Equal(got, a.ManagedNPMRuntime().ACPCommand("").Args()) {
		t.Fatalf("host without bridge = %v", got)
	}
	dir := t.TempDir()
	name := "codex-acp"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	want := []string{"codex-acp"}
	if got := a.HostUtilityInferenceConfig().Command.Args(); !slices.Equal(got, want) {
		t.Fatalf("host probe = %v, want %v", got, want)
	}
	if got := a.BuildCommand(CommandOptions{PreferNativeBinary: true}).Args(); !slices.Equal(got, want) {
		t.Fatalf("local session = %v, want %v", got, want)
	}
	if got := a.InferenceConfig().Command.Args(); !slices.Equal(got, a.Runtime().Cmd.Args()) {
		t.Fatalf("executor inference changed to local bridge: %v", got)
	}
	if got := a.BuildCommand(CommandOptions{ManagedRuntimeVersion: "2.16.1"}).Args(); !slices.Equal(got, a.ManagedNPMRuntime().ACPCommand("2.16.1").Args()) {
		t.Fatalf("managed session = %v", got)
	}
}
