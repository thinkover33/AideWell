package projectsource

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRemoteFolderProbeValidatesLinuxIdentityWithoutMutation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux destination fixture")
	}
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "managed")
	// Quotes, Unicode and shell metacharacters are literal path components.
	folder := filepath.Join(parent, "科研 ' $(not_a_command)")
	if err = os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	probe := func(p string) (RemoteFolderIdentity, error) {
		command, err := RemoteFolderProbeCommand(p, root)
		if err != nil {
			return RemoteFolderIdentity{}, err
		}
		out, err := exec.Command("sh", "-c", command).Output()
		if err != nil {
			return RemoteFolderIdentity{}, err
		}
		return ParseRemoteFolderIdentity(p, string(out))
	}
	first, err := probe(folder)
	if err != nil {
		t.Fatal(err)
	}
	second, err := probe(folder)
	if err != nil || VerifyRemoteFolderIdentity(first, second) != nil {
		t.Fatalf("stable probe: %v, %v", second, err)
	}
	if _, err = os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("probe created managed root: %v", err)
	}
	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) != 0 {
		t.Fatalf("probe changed source: %v, %v", entries, err)
	}
	for _, p := range []string{"relative", "/", "C:\\data", folder + "/../managed", root, parent, root + "/task", folder + "\n"} {
		if _, err = probe(p); err == nil {
			t.Fatalf("accepted invalid path %q", p)
		}
	}
	moved := folder + "-moved"
	if err = os.Rename(folder, moved); err != nil {
		t.Fatal(err)
	}
	if _, err = probe(folder); err == nil {
		t.Fatal("accepted missing source")
	}
	if err = os.Symlink(moved, folder); err != nil {
		t.Fatal(err)
	}
	if _, err = probe(folder); err == nil {
		t.Fatal("accepted redirected source")
	}
	if err = os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	replacement, err := probe(folder)
	if err != nil {
		t.Fatal(err)
	}
	if VerifyRemoteFolderIdentity(first, replacement) == nil {
		t.Fatal("accepted replacement directory")
	}
}

func TestRemoteFolderIdentityResponseIsStrict(t *testing.T) {
	for _, s := range []string{"", "1:0", "01:8", "1:+8", "1:8\n\n", "banner\n1:8\n", "1:8:9", "18446744073709551616:8", "1: 8"} {
		if _, err := ParseRemoteFolderIdentity("/data/project", s); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	id, err := ParseRemoteFolderIdentity("/data/project", "0:42\n")
	if err != nil || id.Inode != 42 || id.Device != 0 {
		t.Fatalf("valid identity: %v, %v", id, err)
	}
}
