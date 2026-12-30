package projectsource

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode"
)

// RemoteFolderIdentity is an observed Linux directory identity, independent of
// a controller OS or filesystem. Persist it with the tested SSH route binding;
// neither the path nor inode alone identifies a folder on a particular host.
// Changing mounts or replacing a directory requires explicit re-approval.
type RemoteFolderIdentity struct {
	Path   string `json:"path"`
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
}

func validRemotePath(value string) bool {
	return value != "/" && path.IsAbs(value) && path.Clean(value) == value &&
		len(value) <= 4096 && strings.IndexFunc(value, unicode.IsControl) == -1
}

func remoteContains(root, candidate string) bool {
	return root == candidate || strings.HasPrefix(candidate, root+"/")
}

// RemoteFolderProbeCommand produces a strictly read-only Linux shell command.
// Inputs are already canonical POSIX paths, not Windows/controller paths. The
// returned command must run only on the verified, operator-selected SSH route.
// It refuses symlinks (including ancestor aliases), app-home overlap, missing
// directories, and unsupported hosts. It does not create or repair anything.
func RemoteFolderProbeCommand(folder, managedRoot string) (string, error) {
	if !validRemotePath(folder) || !validRemotePath(managedRoot) ||
		remoteContains(folder, managedRoot) || remoteContains(managedRoot, folder) {
		return "", fmt.Errorf("remote project folder must be a canonical absolute directory outside the managed application root")
	}
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
	return "set -eu\n" +
		"folder=" + quote(folder) + "\nroot=" + quote(managedRoot) + "\n" +
		"[ \"$(uname -s)\" = Linux ]\n" +
		"[ \"$(realpath -m -- \"$root\")\" = \"$root\" ]\n" +
		"[ -d \"$folder\" ] && [ ! -L \"$folder\" ]\n" +
		"cd -- \"$folder\"\n[ \"$(pwd -P)\" = \"$folder\" ]\n" +
		"LC_ALL=C stat -Lc '%d:%i' -- .\n", nil
}

// ParseRemoteFolderIdentity accepts only the bounded, exact stat response for
// the requested path. A noisy login shell or incomplete response fails closed.
func ParseRemoteFolderIdentity(folder, output string) (RemoteFolderIdentity, error) {
	if !validRemotePath(folder) || len(output) > 48 {
		return RemoteFolderIdentity{}, fmt.Errorf("invalid remote folder identity response")
	}
	a, b, ok := strings.Cut(strings.TrimSuffix(output, "\n"), ":")
	device, devErr := strconv.ParseUint(a, 10, 64)
	inode, inodeErr := strconv.ParseUint(b, 10, 64)
	if !ok || devErr != nil || inodeErr != nil || inode == 0 ||
		strconv.FormatUint(device, 10) != a || strconv.FormatUint(inode, 10) != b {
		return RemoteFolderIdentity{}, fmt.Errorf("invalid remote folder identity response")
	}
	return RemoteFolderIdentity{Path: folder, Device: device, Inode: inode}, nil
}

// VerifyRemoteFolderIdentity checks the previously observed identity, after a
// fresh probe on the same authenticated route. This is an identity check, not
// a sandbox against code running as the same remote Unix user.
func VerifyRemoteFolderIdentity(expected, observed RemoteFolderIdentity) error {
	if !validRemotePath(expected.Path) || expected.Inode == 0 || expected != observed {
		return fmt.Errorf("remote project folder identity changed; explicit relinking is required")
	}
	return nil
}

// RemoteFolderBinding combines read-only observations with the server-selected
// route and executor profile. The source belongs to this host, not the client.
type RemoteFolderBinding struct {
	ExecutorProfileID string               `json:"executor_profile_id"`
	ConnectionID      string               `json:"connection_id"`
	RouteStamp        string               `json:"route_stamp"`
	ManagedRoot       string               `json:"managed_root"`
	Identity          RemoteFolderIdentity `json:"identity"`
}

func (b RemoteFolderBinding) Valid() bool {
	if b.ExecutorProfileID == "" || b.ConnectionID == "" || b.RouteStamp == "" || b.Identity.Inode == 0 {
		return false
	}
	_, err := RemoteFolderProbeCommand(b.Identity.Path, b.ManagedRoot)
	return err == nil
}
