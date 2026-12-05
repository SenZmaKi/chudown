package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindRoot(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "repo", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "repo", "a", "b", "x.md"), "")
	write(t, filepath.Join(dir, "wt", ".git"), "gitdir: /elsewhere\n") // worktree
	if root, ok := FindRoot(filepath.Join(dir, "repo", "a", "b")); !ok || root != filepath.Join(dir, "repo") {
		t.Errorf("FindRoot = %q, %v", root, ok)
	}
	if root, ok := FindRoot(filepath.Join(dir, "wt")); !ok || root != filepath.Join(dir, "wt") {
		t.Errorf("worktree FindRoot = %q, %v", root, ok)
	}
}

func TestDiscoverWalk(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"README.md", "docs/a.markdown", "node_modules/x.md", ".hidden/y.md", "notes.txt"} {
		write(t, filepath.Join(dir, p), "")
	}
	got, err := Discover(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"README.md", "docs/a.markdown"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestDiscoverGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	if err := exec.Command("git", "-C", dir, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"README.md", "docs/a.md", "build/out.md", "ignored/z.md"} {
		write(t, filepath.Join(dir, p), "")
	}
	write(t, filepath.Join(dir, ".gitignore"), "ignored/\n")
	got, err := Discover(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	// build/ is only skipped by the walker; git decides by .gitignore alone.
	if want := []string{"README.md", "build/out.md", "docs/a.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
