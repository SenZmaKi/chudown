// Package project finds a project root and the Markdown files inside it.
package project

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// MaxWalkFiles caps discovery outside git repos.
const MaxWalkFiles = 10000

// IsMarkdown reports whether name has a Markdown extension.
func IsMarkdown(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown", ".mdx", ".mdown", ".mkd":
		return true
	}
	return false
}

// FindRoot walks up from dir looking for a .git entry (directory, or file for
// worktrees/submodules) and returns the containing directory.
func FindRoot(dir string) (string, bool) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// Branch returns the checked-out branch of the repo at root, or "".
func Branch(root string) string {
	gitDir := filepath.Join(root, ".git")
	if b, err := os.ReadFile(gitDir); err == nil {
		// Worktree: "gitdir: <path>"
		if p, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: "); ok {
			if !filepath.IsAbs(p) {
				p = filepath.Join(root, p)
			}
			gitDir = p
		}
	}
	head, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return ""
	}
	s := strings.TrimSpace(string(head))
	if ref, ok := strings.CutPrefix(s, "ref: refs/heads/"); ok {
		return ref
	}
	if len(s) >= 7 {
		return s[:7]
	}
	return ""
}

// Discover returns Markdown files under root as sorted slash-separated
// relative paths. Inside a git repo it honours .gitignore.
func Discover(root string, isRepo bool) ([]string, error) {
	if isRepo {
		if files, err := gitFiles(root); err == nil {
			return files, nil
		}
	}
	return walk(root)
}

func gitFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard",
		"--", "*.md", "*.MD", "*.markdown", "*.mdx")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var files []string
	for _, p := range bytes.Split(out, []byte{0}) {
		rel := string(p)
		if rel == "" || seen[rel] {
			continue
		}
		seen[rel] = true
		// Tracked files deleted from the working tree still show up as cached.
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			continue
		}
		files = append(files, rel)
	}
	sort.Strings(files)
	return files, nil
}

var skipDirs = map[string]bool{
	"node_modules": true, "vendor": true, "dist": true, "build": true, "target": true,
	"venv": true, "__pycache__": true, "Library": true, "Applications": true,
}

func walk(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (strings.HasPrefix(name, ".") || skipDirs[name]) {
				return filepath.SkipDir
			}
			if strings.Count(strings.TrimPrefix(p, root), string(filepath.Separator)) > 12 {
				return filepath.SkipDir
			}
			return nil
		}
		if IsMarkdown(name) {
			rel, _ := filepath.Rel(root, p)
			files = append(files, filepath.ToSlash(rel))
			if len(files) >= MaxWalkFiles {
				return fs.SkipAll
			}
		}
		return nil
	})
	sort.Strings(files)
	return files, err
}

// FindReadme returns the README in dir, if any.
func FindReadme(dir string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		n := strings.ToLower(e.Name())
		if !e.IsDir() && strings.HasPrefix(n, "readme") && IsMarkdown(n) {
			return filepath.Join(dir, e.Name()), true
		}
	}
	return "", false
}

// Within reports whether path is inside dir.
func Within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
