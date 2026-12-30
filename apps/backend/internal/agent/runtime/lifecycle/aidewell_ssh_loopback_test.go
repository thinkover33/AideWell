//go:build linux

package lifecycle

import (
	"context"
	"fmt"
	"github.com/kandev/kandev/internal/projectsource"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

// TestAideWellSSHLoopbackController is opt-in because it requires a built Linux
// agentctl and OpenSSH server. The loopback-only sshd, keys, HOME and task
// directory are disposable. The route fixture replaces catalogue lookup only:
// upload, remote shell, handshake, instance API, forwarding and recovery use
// the actual SSH protocol and actual agentctl binary.
func TestAideWellSSHLoopbackController(t *testing.T) {
	runAideWellSSHLoopbackController(t, false, false)
}

func TestAideWellSSHLoopbackProjectScratch(t *testing.T) {
	runAideWellSSHLoopbackController(t, true, false)
}

func TestAideWellSSHLoopbackProjectFolder(t *testing.T) {
	runAideWellSSHLoopbackController(t, true, true)
}

func runAideWellSSHLoopbackController(t *testing.T, projectScratch, projectFolder bool) {
	t.Helper()
	helper := os.Getenv("AIDEWELL_TEST_SSH_HELPER")
	if helper == "" {
		t.Skip("set AIDEWELL_TEST_SSH_HELPER to the same-source Linux agentctl")
	}
	helper, err := filepath.Abs(helper)
	require.NoError(t, err)
	require.FileExists(t, helper)
	sshd, err := exec.LookPath("sshd")
	require.NoError(t, err)
	keygen, err := exec.LookPath("ssh-keygen")
	require.NoError(t, err)
	account, err := user.Current()
	require.NoError(t, err)

	root := t.TempDir()
	home := filepath.Join(root, "remote-home")
	require.NoError(t, os.Mkdir(home, 0700))
	hostKey, identity := filepath.Join(root, "host-key"), filepath.Join(root, "client-key")
	for _, path := range []string{hostKey, identity} {
		output, err := exec.Command(keygen, "-q", "-t", "ed25519", "-N", "", "-f", path).CombinedOutput()
		require.NoError(t, err, "%s", output)
	}
	pem, err := os.ReadFile(hostKey + ".pub")
	require.NoError(t, err)
	public, _, _, _, err := ssh.ParseAuthorizedKey(pem)
	require.NoError(t, err)

	socket, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := socket.Addr().(*net.TCPAddr).Port
	require.NoError(t, socket.Close())
	conf := filepath.Join(root, "sshd_config")
	require.NoError(t, os.WriteFile(conf, []byte(fmt.Sprintf(`Port %d
ListenAddress 127.0.0.1
HostKey %s
PidFile %s
AuthorizedKeysFile %s
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
PubkeyAuthentication yes
AllowUsers %s
AllowTcpForwarding yes
GatewayPorts no
PermitUserEnvironment no
StrictModes no
UsePAM no
Subsystem sftp internal-sftp
SetEnv HOME=%s
`, port, hostKey, filepath.Join(root, "sshd.pid"), identity+".pub", account.Username, home)), 0600))
	log, err := os.Create(filepath.Join(root, "sshd.log"))
	require.NoError(t, err)
	server := exec.Command(sshd, "-D", "-e", "-f", conf)
	server.Stdout, server.Stderr = log, log
	require.NoError(t, server.Start())
	t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
		_ = log.Close()
		if t.Failed() {
			b, _ := os.ReadFile(log.Name())
			t.Logf("fixture sshd: %s", b)
		}
	})
	require.Eventually(t, func() bool {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}, 5*time.Second, 100*time.Millisecond)

	// Force the exact built fixture helper, never fetch another release.
	t.Setenv("KANDEV_AGENTCTL_LINUX_AMD64_BINARY", "")
	t.Setenv("KANDEV_AGENTCTL_LINUX_ARM64_BINARY", "")
	t.Setenv("KANDEV_AGENTCTL_LINUX_BINARY", "")
	t.Setenv("KANDEV_AGENTCTL_LINUX_"+strings.ToUpper(runtime.GOARCH)+"_BINARY", helper)
	metadata := map[string]interface{}{
		MetadataKeySSHHost:            "127.0.0.1",
		MetadataKeySSHPort:            strconv.Itoa(port),
		MetadataKeySSHUser:            account.Username,
		MetadataKeySSHHostFingerprint: ssh.FingerprintSHA256(public),
		MetadataKeySSHIdentitySource:  string(SSHIdentitySourceFile),
		MetadataKeySSHIdentityFile:    identity,
		MetadataKeySSHWorkdirRoot:     filepath.Join(home, ".kandev"),
		MetadataKeySetupScript:        "cd {{workspace.path}}; printf aidewell-ssh-fixture > sentinel.txt",
	}
	newExecutor := func() *SSHExecutor {
		e := NewSSHExecutor(nil, nil, NewAgentctlResolver(newTestLogger()), newTestLogger())
		wireSavedSSHLaunch(e, metadata)
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req := &ExecutorCreateRequest{
		InstanceID: "aidewell-ssh-instance", TaskID: "aidewell-ssh-task",
		SessionID: "aidewell-ssh-session", Protocol: "acp", Metadata: metadata,
	}
	if projectScratch {
		req.TaskID, req.WorkspaceID = uuid.NewString(), uuid.NewString()
		req.ProjectSSHBinding = &models.ProjectSSHBinding{ConnectionID: "fixture-connection", RouteStamp: "fixture-route"}
	}
	var liveFolder string
	if projectFolder {
		liveFolder = filepath.Join(home, "科研 project")
		require.NoError(t, os.Mkdir(liveFolder, 0700))
		info, err := os.Stat(liveFolder)
		require.NoError(t, err)
		stat := info.Sys().(*syscall.Stat_t)
		req.ProjectSSHRemoteFolder = &projectsource.RemoteFolderBinding{ExecutorProfileID: "fixture-profile", ConnectionID: "fixture-connection", RouteStamp: "fixture-route", ManagedRoot: filepath.Join(home, ".kandev"), Identity: projectsource.RemoteFolderIdentity{Path: liveFolder, Device: uint64(stat.Dev), Inode: stat.Ino}}
		metadata[MetadataKeySetupScript] = "cd {{workspace.path}}; printf aidewell-ssh-fixture > sentinel.txt; printf linked > source/result.txt"
	}
	executor := newExecutor()
	instance, err := executor.CreateInstance(ctx, req)
	require.NoError(t, err)
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = executor.StopInstance(stopCtx, instance, true)
		_ = executor.Close()
	})
	require.True(t, strings.HasPrefix(instance.WorkspacePath, home+"/"))
	if projectScratch {
		require.Equal(t, filepath.Join(home, ".kandev", "tasks", "aidewell-project-"+req.TaskID), instance.WorkspacePath)
		content, err := os.ReadFile(filepath.Join(instance.WorkspacePath, ".aidewell-project-owner"))
		require.NoError(t, err)
		require.Contains(t, string(content), req.TaskID)
		require.NoFileExists(t, filepath.Join(instance.WorkspacePath, "context"))
		if projectFolder {
			linked, err := os.Readlink(filepath.Join(instance.WorkspacePath, "source"))
			require.NoError(t, err)
			require.Equal(t, liveFolder, linked)
			output, err := os.ReadFile(filepath.Join(liveFolder, "result.txt"))
			require.NoError(t, err)
			require.Equal(t, "linked", string(output))
		} else {
			require.NoFileExists(t, filepath.Join(instance.WorkspacePath, "source"))
		}
		// Existing unmarked and linked directories must never become owned task
		// roots. Use only fixture paths, not real user files.
		executor.mu.Lock()
		state := executor.sessions[instance.InstanceID]
		executor.mu.Unlock()
		require.NotNil(t, state)
		for _, link := range []bool{false, true} {
			foreign := *req
			foreign.TaskID = uuid.NewString()
			foreignPath := filepath.Join(home, ".kandev", "tasks", "aidewell-project-"+foreign.TaskID)
			if link {
				require.NoError(t, os.Symlink(instance.WorkspacePath, foreignPath))
			} else {
				require.NoError(t, os.Mkdir(foreignPath, 0700))
			}
			_, err := prepareProjectSSHScratch(ctx, state.client, filepath.Join(home, ".kandev"), &foreign, state.platform, false)
			require.Error(t, err)
			if !link {
				require.NoFileExists(t, filepath.Join(foreignPath, ".aidewell-project-owner"))
			}
		}
	}
	require.NoError(t, instance.Client.Health(ctx))
	content, err := instance.Client.RequestFileContent(ctx, "sentinel.txt", "")
	require.NoError(t, err)
	require.Equal(t, "aidewell-ssh-fixture", content.Content)
	pid := getMetadataString(instance.Metadata, MetadataKeySSHRemoteAgentctlPID)
	require.NotEmpty(t, pid)
	taskDir := instance.WorkspacePath
	mock := os.Getenv("AIDEWELL_TEST_SSH_MOCK_AGENT")
	if mock != "" {
		// Simulate a separately installed remote CLI, rather than interpreting
		// the controller's executable path as usable on every SSH destination.
		bytes, err := os.ReadFile(mock)
		require.NoError(t, err)
		remoteMock := filepath.Join(home, "mock-agent")
		require.NoError(t, os.WriteFile(remoteMock, bytes, 0700))
		require.NoError(t, instance.Client.ConfigureAgent(ctx, remoteMock, nil, nil, "", nil))
		_, err = instance.Client.Start(ctx)
		require.NoError(t, err)
		events := make(chan agentctl.AgentEvent, 128)
		require.NoError(t, instance.Client.StreamUpdates(ctx, func(event agentctl.AgentEvent) { events <- event }, nil, nil))
		_, err = instance.Client.Initialize(ctx, "aidewell-ssh-fixture", "0.1")
		require.NoError(t, err)
		nativeID, err := instance.Client.NewSession(ctx, taskDir, nil)
		require.NoError(t, err)
		require.NotEmpty(t, nativeID)
		assertSSHMockMessage(t, ctx, instance.Client, events, "aidewell-remote-turn-one", 1)
		instance.Client.CloseUpdatesStream()
	}
	metadata = mergeSSHMetadata(metadata, instance.Metadata)
	req.Metadata, req.AuthToken = metadata, instance.AuthToken

	// Discard ONLY the transport, preserving the independent remote controller.
	require.NoError(t, executor.Close())
	executor = newExecutor()
	if projectFolder {
		require.NoError(t, os.Rename(liveFolder, liveFolder+"-original"))
		require.NoError(t, os.Mkdir(liveFolder, 0700))
		require.Error(t, executor.ResumeRemoteInstance(ctx, req))
		require.NoError(t, os.Remove(liveFolder))
		require.NoError(t, os.Rename(liveFolder+"-original", liveFolder))
	}
	require.NoError(t, executor.ResumeRemoteInstance(ctx, req))
	recovered, err := executor.CreateInstance(ctx, req)
	require.NoError(t, err)
	instance = recovered
	require.Equal(t, pid, getMetadataString(recovered.Metadata, MetadataKeySSHRemoteAgentctlPID))
	require.Equal(t, taskDir, recovered.WorkspacePath)
	require.NoError(t, recovered.Client.Health(ctx))
	content, err = recovered.Client.RequestFileContent(ctx, "sentinel.txt", "")
	require.NoError(t, err)
	require.Equal(t, "aidewell-ssh-fixture", content.Content)
	if mock != "" {
		require.Equal(t, true, recovered.Metadata[MetadataKeyReuseExistingProcess])
		events := make(chan agentctl.AgentEvent, 128)
		require.NoError(t, recovered.Client.StreamUpdates(ctx, func(event agentctl.AgentEvent) { events <- event }, nil, nil))
		assertSSHMockMessage(t, ctx, recovered.Client, events, "aidewell-remote-turn-two", 2)
		recovered.Client.CloseUpdatesStream()
	}
	require.NoError(t, executor.StopInstance(ctx, recovered, true))
	if projectFolder {
		require.FileExists(t, filepath.Join(liveFolder, "result.txt"))
	}
}

func assertSSHMockMessage(t *testing.T, ctx context.Context, client *agentctl.Client, events <-chan agentctl.AgentEvent, marker string, generation uint64) {
	t.Helper()
	require.NoError(t, client.Prompt(ctx, fmt.Sprintf("e2e:message(%q)", marker), nil, generation))
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	var text strings.Builder
	for {
		select {
		case event := <-events:
			if event.Type == "message_chunk" {
				text.WriteString(event.Text)
			}
			if event.Type == "complete" && strings.Contains(text.String(), marker) {
				return
			}
		case <-timer.C:
			t.Fatalf("mock session failed to complete %s: %q", marker, text.String())
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
