// Package projectsource validates a user-selected project folder before an
// owned task workspace can expose it as a writable live source.
package projectsource

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const FolderAlias = "source"

// CanonicalFolder accepts only absolute, existing directories outside the
// managed application home. Persist the returned path, not the input alias.
func CanonicalFolder(path, home string) (string, error) {
	if !filepath.IsAbs(path) || home == "" {
		return "", fmt.Errorf("project folder must be an absolute local directory")
	}
	target, err := filepath.EvalSymlinks(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("project folder is unavailable: %w", err)
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("project folder is not an available directory")
	}
	home, err = filepath.Abs(home)
	if err != nil {
		return "", err
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return "", fmt.Errorf("project application home is unavailable: %w", err)
	}
	if contains(home, target) || contains(target, home) {
		return "", fmt.Errorf("project folder must not overlap the application home")
	}
	return target, nil
}

// VerifyFolder rejects a changed symlink destination rather than silently
// switching source folders. A missing directory stays missing until restored.
func VerifyFolder(path, home string) (string, error) {
	target, err := CanonicalFolder(path, home)
	if err != nil {
		return "", err
	}
	if target != path {
		return "", fmt.Errorf("project folder no longer resolves to its configured path")
	}
	return target, nil
}

func contains(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
