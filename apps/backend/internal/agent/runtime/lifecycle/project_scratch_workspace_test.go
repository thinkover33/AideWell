package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
	"github.com/stretchr/testify/require"
)

func TestProjectScratchWorkspaceIsOwnedAndResumes(t *testing.T) {
	home := canonicalTempDir(t)
	m := &Manager{dataDir: home}
	contextPath := filepath.Join(home, "agent-projects", "project", "context")
	require.NoError(t, os.MkdirAll(contextPath, 0o700))
	req := &LaunchRequest{
		TaskID: "coordinator", WorkspaceID: "ws", ExecutorType: string(models.ExecutorTypeWorktree),
		ProjectWorkspace: &ProjectWorkspaceAccess{ContextPath: contextPath, Tier: "coordinator", Scratch: true},
	}
	root, err := m.prepareProjectScratchLaunch(req)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "tasks", "ws", "coordinator"), root)
	require.Equal(t, req.TaskID, req.TaskDirName)
	require.Equal(t, root, req.WorkspacePath)
	require.NoError(t, os.WriteFile(filepath.Join(root, "科研 记录.md"), []byte("coordinator"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "context", "notes.md"), []byte("shared"), 0o600))
	roots, err := projectWritableRoots(req.ProjectWorkspace)
	require.NoError(t, err)
	require.Equal(t, []string{contextPath, root}, roots)
	require.Equal(t, roots, workspaceSourceRoots(nil, nil, req.ProjectWorkspace))
	require.NoError(t, applyAgentProjectInstructions(req, root))
	require.Contains(t, req.TaskDescription, "./context")
	require.Contains(t, req.TaskDescription, "No project Git repository")
	require.NotContains(t, req.TaskDescription, "primary repository worktree")

	worker := &LaunchRequest{
		TaskID: "worker", WorkspaceID: "ws", ExecutorType: string(models.ExecutorTypeWorktree),
		ProjectWorkspace: &ProjectWorkspaceAccess{ContextPath: contextPath, Tier: "economy", Scratch: true},
	}
	workerRoot, err := m.prepareProjectScratchLaunch(worker)
	require.NoError(t, err)
	require.NotEqual(t, root, workerRoot)
	_, err = os.Stat(filepath.Join(workerRoot, "科研 记录.md"))
	require.True(t, os.IsNotExist(err))
	shared, err := os.ReadFile(filepath.Join(workerRoot, "context", "notes.md"))
	require.NoError(t, err)
	require.Equal(t, "shared", string(shared))

	// Reconstruct runtime state as after a process restart. No Git checkout
	// or stored in-memory scratch path is needed to resolve the owned root.
	restarted := &Manager{dataDir: home}
	info := &WorkspaceInfo{
		WorkspaceID: "ws", TaskID: req.TaskID, ExecutorType: req.ExecutorType,
		ProjectWorkspace: &ProjectWorkspaceAccess{ContextPath: contextPath, Scratch: true},
	}
	require.NoError(t, restarted.reconcileExecutionWorkspace(context.Background(), req.TaskID, info))
	require.Equal(t, root, info.WorkspacePath)
	content, err := os.ReadFile(filepath.Join(info.WorkspacePath, "科研 记录.md"))
	require.NoError(t, err)
	require.Equal(t, "coordinator", string(content))
}

func TestProjectScratchWorkspaceRefusesUnownedAndMissingRoots(t *testing.T) {
	home := canonicalTempDir(t)
	m := &Manager{dataDir: home}
	projectContext := filepath.Join(home, "agent-projects", "project", "context")
	require.NoError(t, os.MkdirAll(projectContext, 0o700))
	newAccess := func() *ProjectWorkspaceAccess {
		return &ProjectWorkspaceAccess{Scratch: true, ContextPath: projectContext}
	}
	root := filepath.Join(home, "tasks", "ws", "task")
	_, err := m.prepareProjectScratchRoot(newAccess(), "task", "ws", "", false)
	require.Error(t, err)
	_, err = os.Stat(root)
	require.True(t, os.IsNotExist(err), "recovery must not create a missing root")

	require.NoError(t, os.MkdirAll(root, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, "keep.txt"), []byte("external"), 0o600))
	_, err = m.prepareProjectScratchRoot(newAccess(), "task", "ws", "", true)
	require.ErrorContains(t, err, "ownership")
	_, err = os.Lstat(filepath.Join(root, "context"))
	require.True(t, os.IsNotExist(err))
	contents, err := os.ReadFile(filepath.Join(root, "keep.txt"))
	require.NoError(t, err)
	require.Equal(t, "external", string(contents))

	_, err = m.prepareProjectScratchRoot(newAccess(), "other", "ws", root, true)
	require.ErrorContains(t, err, "not the configured task root")
	_, err = m.prepareProjectScratchRoot(newAccess(), "../outside", "ws", "", true)
	require.Error(t, err)
	invalid := newAccess()
	invalid.PrimaryRepositoryID = "repo"
	_, err = m.prepareProjectScratchRoot(invalid, "other", "ws", "", true)
	require.Error(t, err)
	_, err = projectWritableRoots(newAccess())
	require.Error(t, err, "missing validated scratch path must fail closed")
}

func TestProjectScratchWorkspaceNeverRepointsContextOrAdmitsFolders(t *testing.T) {
	home := canonicalTempDir(t)
	m := &Manager{dataDir: home}
	first := filepath.Join(home, "agent-projects", "first", "context")
	second := filepath.Join(home, "agent-projects", "second", "context")
	require.NoError(t, os.MkdirAll(first, 0o700))
	require.NoError(t, os.MkdirAll(second, 0o700))
	access := &ProjectWorkspaceAccess{Scratch: true, ContextPath: first}
	root, err := m.prepareProjectScratchRoot(access, "task", "ws", "", true)
	require.NoError(t, err)
	_, err = m.prepareProjectScratchRoot(&ProjectWorkspaceAccess{Scratch: true, ContextPath: second}, "task", "ws", root, false)
	require.ErrorContains(t, err, "unexpected directory")
	target, err := filepath.EvalSymlinks(filepath.Join(root, "context"))
	require.NoError(t, err)
	require.Equal(t, first, target)

	req := &LaunchRequest{
		TaskID: "another", WorkspaceID: "ws", ExecutorType: string(models.ExecutorTypeWorktree),
		ProjectWorkspace: &ProjectWorkspaceAccess{Scratch: true, ContextPath: first},
		WorkspaceFolders: []WorkspaceFolderSpec{{Name: "source", LocalPath: second}},
	}
	_, err = m.prepareProjectScratchLaunch(req)
	require.Error(t, err)
	_, err = os.Stat(filepath.Join(home, "tasks", "ws", "another"))
	require.True(t, os.IsNotExist(err))
}

func TestProjectFolderWorkspaceKeepsOwnedRootsAndLiveSource(t *testing.T) {
	base := canonicalTempDir(t)
	home := filepath.Join(base, "app")
	source := filepath.Join(base, "科研 notes")
	contextPath := filepath.Join(home, "agent-projects", "project", "context")
	require.NoError(t, os.MkdirAll(contextPath, 0o700))
	require.NoError(t, os.MkdirAll(source, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(source, "original.txt"), []byte("original"), 0o600))
	m := &Manager{dataDir: home}
	newReq := func(task string) *LaunchRequest {
		return &LaunchRequest{TaskID: task, WorkspaceID: "ws", ExecutorType: string(models.ExecutorTypeWorktree),
			ProjectWorkspace: &ProjectWorkspaceAccess{Scratch: true, ContextPath: contextPath, FolderPath: source, Tier: "coordinator"},
			WorkspaceFolders: []WorkspaceFolderSpec{{Name: "source", LocalPath: source}}}
	}
	first := newReq("first")
	before := &WorkspaceInfo{TaskID: first.TaskID, WorkspaceID: first.WorkspaceID, ExecutorType: first.ExecutorType, WorkspaceFolders: first.WorkspaceFolders,
		ProjectWorkspace: &ProjectWorkspaceAccess{Scratch: true, ContextPath: contextPath, FolderPath: source}}
	m.resolveWorkspaceInfoPath(context.Background(), before)
	require.Empty(t, before.WorkspacePath, "unlaunched folder project must not select the external folder as CWD")
	root, err := m.prepareProjectScratchLaunch(first)
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "tasks", "ws", "first"), root)
	m.resolveWorkspaceInfoPath(context.Background(), before)
	require.Equal(t, root, before.WorkspacePath)
	require.NoError(t, os.WriteFile(filepath.Join(root, "source", "shared.txt"), []byte("shared"), 0o600))
	second := newReq("second")
	workerRoot, err := m.prepareProjectScratchLaunch(second)
	require.NoError(t, err)
	require.NotEqual(t, root, workerRoot)
	require.NoError(t, os.WriteFile(filepath.Join(root, "private.txt"), []byte("private"), 0o600))
	_, err = os.Stat(filepath.Join(workerRoot, "private.txt"))
	require.True(t, os.IsNotExist(err))
	got, err := os.ReadFile(filepath.Join(workerRoot, "source", "shared.txt"))
	require.NoError(t, err)
	require.Equal(t, "shared", string(got))
	roots, err := projectWritableRoots(first.ProjectWorkspace)
	require.NoError(t, err)
	require.Equal(t, []string{contextPath, root, source}, roots)
	require.NoError(t, applyAgentProjectInstructions(first, root))
	require.Contains(t, first.TaskDescription, "Changes there affect the original files")
	// Recreate a missing link to the same source on recovery, not the target.
	require.NoError(t, os.Remove(filepath.Join(root, "source")))
	info := &WorkspaceInfo{WorkspaceID: "ws", ExecutorType: first.ExecutorType, WorkspaceFolders: first.WorkspaceFolders,
		ProjectWorkspace: &ProjectWorkspaceAccess{Scratch: true, ContextPath: contextPath, FolderPath: source}}
	require.NoError(t, m.recoverProjectScratchWorkspace(first.TaskID, info))
	require.Equal(t, root, info.WorkspacePath)
	got, err = os.ReadFile(filepath.Join(root, "source", "original.txt"))
	require.NoError(t, err)
	require.Equal(t, "original", string(got))

	// Reject arbitrary source placement and a missing external root.
	forged := newReq("forged")
	forged.WorkspaceFolders[0].LocalPath = contextPath
	_, err = m.prepareProjectScratchLaunch(forged)
	require.Error(t, err)
	require.NoError(t, os.Rename(source, source+"-moved"))
	require.Error(t, m.recoverProjectScratchWorkspace(first.TaskID, info))
	_, err = os.Stat(source)
	require.True(t, os.IsNotExist(err))
	require.NoError(t, os.Rename(source+"-moved", source))
	require.NoError(t, m.recoverProjectScratchWorkspace(first.TaskID, info))
	// An existing link pointing somewhere else is not repointed or deleted.
	require.NoError(t, os.Remove(filepath.Join(root, "source")))
	require.NoError(t, worktree.CreateDirectoryLinks([]worktree.DirectoryLink{{Root: root, Name: "source", Target: contextPath}}))
	require.Error(t, m.recoverProjectScratchWorkspace(first.TaskID, info))
	target, err := filepath.EvalSymlinks(filepath.Join(root, "source"))
	require.NoError(t, err)
	require.Equal(t, contextPath, target)
	require.NoError(t, os.Remove(filepath.Join(root, "source")))
	require.NoError(t, m.recoverProjectScratchWorkspace(first.TaskID, info))

	// The external directory remains when an owned task root is removed.
	require.NoError(t, os.RemoveAll(root))
	got, err = os.ReadFile(filepath.Join(source, "original.txt"))
	require.NoError(t, err)
	require.Equal(t, "original", string(got))
	require.Equal(t, "shared", string(mustReadProjectFolderTest(t, filepath.Join(workerRoot, "source", "shared.txt"))))
}

func mustReadProjectFolderTest(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(p)
	require.NoError(t, err)
	return data
}
