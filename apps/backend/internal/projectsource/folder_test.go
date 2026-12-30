package projectsource

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCanonicalFolderRejectsOverlappingHomeAndMissingSource(t *testing.T) {
	parent := t.TempDir()
	parent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(parent, "home")
	folder := filepath.Join(parent, "科研 notes")
	for _, dir := range []string{home, folder, filepath.Join(home, "tasks")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"relative", parent, home, filepath.Join(home, "tasks"), filepath.Join(parent, "missing")} {
		if _, err := CanonicalFolder(path, home); err == nil {
			t.Fatalf("accepted %q", path)
		}
	}
	got, err := VerifyFolder(folder, home)
	if err != nil || got != folder {
		t.Fatalf("VerifyFolder = %q, %v", got, err)
	}
	if err := os.Rename(folder, folder+"-moved"); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyFolder(folder, home); err == nil {
		t.Fatal("missing source was accepted")
	}
	if err := os.Symlink(folder+"-moved", folder); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := VerifyFolder(folder, home); err == nil {
		t.Fatal("changed path was accepted")
	}
}
