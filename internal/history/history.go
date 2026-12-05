// Package history persists recently opened files and reading positions.
package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

const maxEntries = 500

// Entry is one remembered file.
type Entry struct {
	Path   string `json:"path"`
	Root   string `json:"root,omitempty"`
	Opened int64  `json:"opened"`
	Line   int    `json:"line"` // source line at the top of the viewport
}

// Store holds entries, most recent first.
type Store struct {
	path    string
	Entries []Entry `json:"entries"`
}

// DefaultPath returns $XDG_STATE_HOME/chudown/history.json.
func DefaultPath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "chudown", "history.json")
}

// Load reads the store at path; a missing or corrupt file yields an empty store.
func Load(path string) *Store {
	s := &Store{path: path}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, s)
	}
	return s
}

// Touch moves path to the front, recording its root and line.
func (s *Store) Touch(path, root string, line int) {
	e := Entry{Path: path, Root: root, Opened: time.Now().Unix(), Line: line}
	s.remove(path)
	s.Entries = append([]Entry{e}, s.Entries...)
	if len(s.Entries) > maxEntries {
		s.Entries = s.Entries[:maxEntries]
	}
}

// SetLine updates the remembered line without reordering.
func (s *Store) SetLine(path string, line int) {
	for i := range s.Entries {
		if s.Entries[i].Path == path {
			s.Entries[i].Line = line
			return
		}
	}
}

func (s *Store) remove(path string) {
	for i, e := range s.Entries {
		if e.Path == path {
			s.Entries = append(s.Entries[:i], s.Entries[i+1:]...)
			return
		}
	}
}

// Get returns the entry for path.
func (s *Store) Get(path string) (Entry, bool) {
	for _, e := range s.Entries {
		if e.Path == path {
			return e, true
		}
	}
	return Entry{}, false
}

// LastIn returns the most recent existing file under root.
func (s *Store) LastIn(root string) (Entry, bool) {
	for _, e := range s.Entries {
		if e.Root == root && exists(e.Path) {
			return e, true
		}
	}
	return Entry{}, false
}

// Recent returns up to n entries whose files still exist.
func (s *Store) Recent(n int) []Entry {
	var out []Entry
	for _, e := range s.Entries {
		if len(out) == n {
			break
		}
		if exists(e.Path) {
			out = append(out, e)
		}
	}
	return out
}

// Save writes the store atomically.
func (s *Store) Save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
