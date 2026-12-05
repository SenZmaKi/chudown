package history

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTouchSaveLoad(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "state", "history.json")
	s := Load(path)
	s.Touch(a, dir, 3)
	s.Touch(b, dir, 0)
	s.Touch(a, dir, 7)
	s.SetLine(b, 12)
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s = Load(path)
	if r := s.Recent(10); len(r) != 2 || r[0].Path != a || r[0].Line != 7 {
		t.Fatalf("recent = %+v", r)
	}
	if e, _ := s.Get(b); e.Line != 12 {
		t.Errorf("b line = %d", e.Line)
	}
	if e, ok := s.LastIn(dir); !ok || e.Path != a {
		t.Errorf("LastIn = %+v %v", e, ok)
	}
	os.Remove(a)
	if r := s.Recent(10); len(r) != 1 || r[0].Path != b {
		t.Errorf("deleted file still listed: %+v", r)
	}
}
