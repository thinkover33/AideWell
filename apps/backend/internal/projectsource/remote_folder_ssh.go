package projectsource

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const DefaultRemoteManagedRoot = "~/.kandev"

// ProbeRemoteFolder performs a bounded read-only probe on an already authenticated
// SSH transport. The caller owns the connection; cancellation closes it to
// guarantee that a stalled channel open or remote command cannot hang admission.
func ProbeRemoteFolder(ctx context.Context, client *ssh.Client, folder, rawRoot string) (RemoteFolderIdentity, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if client == nil || !validRemotePath(folder) {
		return RemoteFolderIdentity{}, "", fmt.Errorf("invalid remote project folder probe")
	}
	root := rawRoot
	if root == "" {
		root = DefaultRemoteManagedRoot
	}
	if strings.HasPrefix(root, "~/") {
		home, err := remoteProbeOutput(ctx, client, `printf '%s' "$HOME"`, 4096)
		if err != nil || !validRemotePath(home) || path.Clean(root) != root {
			return RemoteFolderIdentity{}, "", fmt.Errorf("remote project managed root cannot be resolved")
		}
		root = path.Join(home, strings.TrimPrefix(root, "~/"))
	}
	command, err := RemoteFolderProbeCommand(folder, root)
	if err != nil {
		return RemoteFolderIdentity{}, "", err
	}
	output, err := remoteProbeOutput(ctx, client, command, 48)
	if err != nil {
		return RemoteFolderIdentity{}, "", fmt.Errorf("remote project folder is unavailable or not canonical: %w", err)
	}
	identity, err := ParseRemoteFolderIdentity(folder, output)
	return identity, root, err
}

// cappedProbeWriter retains only bounded bytes. It drains further output but
// marks overflow, so no untrusted remote output is returned to the caller.
type cappedProbeWriter struct {
	bytes.Buffer
	limit    int
	overflow bool
}

func (w *cappedProbeWriter) Write(p []byte) (int, error) {
	n := len(p)
	remaining := w.limit - w.Len()
	if remaining < n {
		w.overflow = true
		p = p[:remaining]
	}
	_, _ = w.Buffer.Write(p)
	return n, nil
}

func remoteProbeOutput(ctx context.Context, client *ssh.Client, command string, limit int) (string, error) {
	type result struct {
		output string
		err    error
	}
	ch := make(chan result, 1)
	go func() {
		session, err := client.NewSession()
		if err != nil {
			ch <- result{err: err}
			return
		}
		defer session.Close()
		out, stderr := &cappedProbeWriter{limit: limit}, &cappedProbeWriter{limit: 512}
		session.Stdout, session.Stderr = out, stderr
		err = session.Run(command)
		if out.overflow || stderr.overflow {
			err = fmt.Errorf("remote probe exceeded output limit")
		}
		if err != nil {
			ch <- result{err: err}
			return
		}
		ch <- result{output: out.String()}
	}()
	select {
	case r := <-ch:
		return r.output, r.err
	case <-ctx.Done():
		_ = client.Close()
		return "", ctx.Err()
	}
}
