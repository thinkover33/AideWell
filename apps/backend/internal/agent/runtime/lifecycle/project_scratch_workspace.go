package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"

	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

// prepareProjectScratchRoot is the repository-free alternative to preparing a
// Git worktree. Its input paths are the server's task identities, not paths
// provided by a worker. A missing retained directory is not silently replaced.
func (m *Manager) prepareProjectScratchRoot(access *ProjectWorkspaceAccess, taskID, workspaceID, requestedPath string, allowCreate bool) (string, error) {
	if access == nil || !access.Scratch || access.PrimaryRepositoryID != "" || len(access.RepositoryWorktreePaths) != 0 {
		return "", fmt.Errorf("invalid project scratch workspace mode")
	}
	if taskID == "" || workspaceID == "" || invalidScratchPathID(taskID) || invalidScratchPathID(workspaceID) || m.dataDir == "" {
		return "", fmt.Errorf("project scratch workspace identity is incomplete")
	}
	// Resolve the configured home once; every descendant must be a real
	// directory rather than a symlink or Windows directory junction.
	home, err := filepath.Abs(m.dataDir)
	if err != nil {
		return "", err
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return "", err
	}
	root := filepath.Join(home, "tasks", workspaceID, taskID)
	if requestedPath != "" && filepath.Clean(requestedPath) != root {
		return "", fmt.Errorf("project scratch workspace is not the configured task root")
	}
	if access.ScratchPath != "" && filepath.Clean(access.ScratchPath) != root {
		return "", fmt.Errorf("project scratch workspace changed")
	}
	// Validate the context before creating any task directories.
	if _, _, err := canonicalProjectContext(access.ContextPath); err != nil {
		return "", err
	}
	parent := home
	for _, name := range []string{"tasks", workspaceID, taskID} {
		parent = filepath.Join(parent, name)
		created, err := ensureProjectScratchDirectory(parent, allowCreate)
		if err != nil {
			return "", err
		}
		if parent == root && created {
			if err := storageworkspaces.WriteOwnershipMarker(root, storageworkspaces.OwnershipMarker{
				TaskID: taskID, WorkspaceID: workspaceID, TaskDirName: taskID,
				LayoutVersion: storageworkspaces.LayoutVersionScratch,
			}); err != nil {
				return "", err
			}
		}
	}
	marker, found, err := storageworkspaces.ReadOwnershipMarker(root)
	if err != nil || !found || marker.TaskID != taskID || marker.WorkspaceID != workspaceID ||
		marker.TaskDirName != taskID || marker.LayoutVersion != storageworkspaces.LayoutVersionScratch {
		return "", fmt.Errorf("project scratch workspace ownership could not be verified")
	}
	if _, err := linkProjectContext(root, access.ContextPath, taskID, taskID); err != nil {
		return "", err
	}
	access.ScratchPath = root
	return root, nil
}

func ensureProjectScratchDirectory(path string, allowCreate bool) (bool, error) {
	created := false
	info, err := os.Lstat(path)
	if os.IsNotExist(err) && allowCreate {
		if err = os.Mkdir(path, 0o700); err != nil {
			return false, err
		}
		created = true
		info, err = os.Lstat(path)
	}
	if err != nil || !info.IsDir() || worktree.IsDirectoryLink(path) {
		return false, fmt.Errorf("project scratch workspace directory unavailable or unsafe: %q", path)
	}
	return created, nil
}

func (m *Manager) prepareProjectScratchLaunch(req *LaunchRequest) (string, error) {
	if req.IsEphemeral || req.Owner.Kind == ExecutionOwnerRun || req.ExecutorType != string(models.ExecutorTypeWorktree) ||
		len(req.RepoSpecs()) != 0 || len(req.WorkspaceFolders) != 0 {
		return "", fmt.Errorf("project scratch launch requires a local, repository-free, task-owned workspace")
	}
	allowCreate := req.WorkspacePath == "" && req.ACPSessionID == "" && req.PreviousExecutionID == ""
	root, err := m.prepareProjectScratchRoot(req.ProjectWorkspace, req.TaskID, req.WorkspaceID, req.WorkspacePath, allowCreate)
	if err != nil {
		return "", err
	}
	req.TaskDirName = req.TaskID
	req.WorkspacePath = root
	return root, nil
}

func (m *Manager) recoverProjectScratchWorkspace(taskID string, info *WorkspaceInfo) error {
	if info.ExecutorType != string(models.ExecutorTypeWorktree) || len(info.WorkspaceRepositories) != 0 ||
		len(info.WorkspaceFolders) != 0 {
		return fmt.Errorf("project scratch recovery received incompatible sources")
	}
	path, err := m.prepareProjectScratchRoot(info.ProjectWorkspace, taskID, info.WorkspaceID, info.WorkspacePath, false)
	if err != nil {
		return err
	}
	info.WorkspacePath = path
	info.TaskDirName = taskID
	return nil
}
