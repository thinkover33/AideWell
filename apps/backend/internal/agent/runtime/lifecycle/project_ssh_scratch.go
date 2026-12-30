package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/kandev/kandev/internal/projectsource"
	"golang.org/x/crypto/ssh"
)

// prepareProjectSSHScratch binds the remote task directory to this project's
// owned task identity. It never adopts an existing unmarked directory or
// follows a task-root symlink. No user source directory is opened here.
func prepareProjectSSHScratch(ctx context.Context, client *ssh.Client, workdir string, req *ExecutorCreateRequest, platform SSHRemotePlatform, reuseOnly bool) (string, error) {
	if platform.GOOS != "linux" || req.ProjectSSHBinding == nil || len(req.RepositoryIDs) != 0 {
		return "", fmt.Errorf("SSH project scratch currently requires a Linux executor with no attached repository")
	}
	if _, err := uuid.Parse(req.TaskID); err != nil {
		return "", fmt.Errorf("SSH project scratch task identity is not a UUID")
	}
	if strings.TrimSpace(req.WorkspaceID) == "" || len(req.WorkspaceID) > 128 {
		return "", fmt.Errorf("SSH project scratch workspace identity is unavailable")
	}
	root, err := expandRemoteHome(ctx, client, workdir)
	if err != nil {
		return "", err
	}
	if !path.IsAbs(root) || path.Clean(root) != root {
		return "", fmt.Errorf("SSH project scratch workdir must be canonical and absolute")
	}
	parent := path.Join(root, "tasks")
	taskDir := path.Join(parent, "aidewell-project-"+req.TaskID)
	if reuseOnly && getMetadataString(req.Metadata, MetadataKeySSHRemoteTaskDir) != taskDir {
		return "", fmt.Errorf("SSH project scratch retained directory identity changed")
	}
	owner, err := json.Marshal(struct {
		TaskID      string `json:"task_id"`
		WorkspaceID string `json:"workspace_id"`
	}{req.TaskID, req.WorkspaceID})
	if err != nil {
		return "", err
	}
	// Use exact canonical paths and exclusive mkdir. A crash after mkdir but
	// before marker creation intentionally leaves an unowned directory that
	// later attempts refuse to adopt; a missing retained directory is not recreated.
	createParent := "mkdir -- \"$parent\""
	if reuseOnly {
		createParent = "exit 1"
	}
	script := "set -eu\numask 077\n" +
		"root=" + shellQuote(root) + "\nparent=" + shellQuote(parent) + "\ntask=" + shellQuote(taskDir) + "\nowner=" + shellQuote(string(owner)) + "\n" +
		"marker=\"$task/.aidewell-project-owner\"\n" +
		"[ -d \"$root\" ] && [ ! -L \"$root\" ]\n" +
		"[ \"$(cd -- \"$root\" && pwd -P)\" = \"$root\" ]\n" +
		"if [ ! -e \"$parent\" ] && [ ! -L \"$parent\" ]; then " + createParent + "; fi\n" +
		"[ -d \"$parent\" ] && [ ! -L \"$parent\" ]\n" +
		"[ \"$(cd -- \"$parent\" && pwd -P)\" = \"$parent\" ]\n" +
		"if [ ! -e \"$task\" ] && [ ! -L \"$task\" ]; then\n"
	if reuseOnly {
		script += "  exit 1\n"
	} else {
		script += "  mkdir -- \"$task\"\n  printf '%s' \"$owner\" > \"$marker\"\n"
	}
	script += "fi\n[ -d \"$task\" ] && [ ! -L \"$task\" ]\n" +
		"[ \"$(cd -- \"$task\" && pwd -P)\" = \"$task\" ]\n" +
		"[ -f \"$marker\" ] && [ ! -L \"$marker\" ]\n" +
		"[ \"$(cat -- \"$marker\")\" = \"$owner\" ]\n"
	_, stderr, err := runSSHCommand(ctx, client, script)
	if err != nil {
		return "", fmt.Errorf("SSH project scratch ownership verification failed: %s", strings.TrimSpace(stderr))
	}
	return taskDir, nil
}

// verifyProjectSSHFolder runs before preparing helper binaries or task roots,
// and again on retained-controller recovery. A remote path must never be used
// as a controller-local path or silently follow a replaced directory.
func verifyProjectSSHFolder(ctx context.Context, client *ssh.Client, workdir string, req *ExecutorCreateRequest) error {
	source := req.ProjectSSHRemoteFolder
	if source == nil {
		return nil
	}
	binding := req.ProjectSSHBinding
	if binding == nil || !source.Valid() || source.ConnectionID != binding.ConnectionID || source.RouteStamp != binding.RouteStamp || len(req.RepositoryIDs) != 0 {
		return fmt.Errorf("invalid remote project folder binding")
	}
	observed, root, err := projectsource.ProbeRemoteFolder(ctx, client, source.Identity.Path, workdir)
	if err != nil {
		return err
	}
	if root != source.ManagedRoot {
		return fmt.Errorf("remote project managed root changed")
	}
	return projectsource.VerifyRemoteFolderIdentity(source.Identity, observed)
}

// prepareProjectSSHSourceLink exposes only the explicitly bound live source
// within an already verified task-owned directory. Never overwrite an existing
// directory or foreign link. A retained missing link is a failure, not repair.
func prepareProjectSSHSourceLink(ctx context.Context, client *ssh.Client, workdir, taskDir string, req *ExecutorCreateRequest, reuseOnly bool) error {
	if req.ProjectSSHRemoteFolder == nil {
		return nil
	}
	if err := verifyProjectSSHFolder(ctx, client, workdir, req); err != nil {
		return err
	}
	source := req.ProjectSSHRemoteFolder.Identity.Path
	link := path.Join(taskDir, projectsource.FolderAlias)
	script := "set -eu\nlink=" + shellQuote(link) + "\nsource=" + shellQuote(source) + "\n"
	if !reuseOnly {
		script += "if [ ! -e \"$link\" ] && [ ! -L \"$link\" ]; then ln -s -- \"$source\" \"$link\"; fi\n"
	}
	script += "[ -L \"$link\" ] && [ -d \"$link\" ]\n[ \"$(readlink -- \"$link\")\" = \"$source\" ]\n"
	_, _, overflow, err := runSSHCommandStdinBounded(ctx, client, script, nil, 512)
	if err != nil || overflow {
		return fmt.Errorf("remote project source link verification failed")
	}
	return verifyProjectSSHFolder(ctx, client, workdir, req)
}
