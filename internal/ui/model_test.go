package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/SenZmaKi/chudown/internal/config"
	"github.com/SenZmaKi/chudown/internal/history"
)

func setup(t *testing.T) (*Model, string) {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"README.md":        "# Home\n\nGo to [guide](docs/guide.md#install) or [[Notes]].\n\n## Local\n\ntext\n",
		"docs/guide.md":    "# Guide\n\n" + strings.Repeat("filler\n\n", 40) + "## Install\n\nneedle here\n",
		"notes/Notes.md":   "# Notes\n\nBack [home](../README.md).\n",
		".git/placeholder": "",
	}
	for p, s := range files {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Default()
	cfg.Theme = "dark"
	m := New(Options{Path: dir, Config: cfg, History: history.Load(filepath.Join(dir, "h.json"))})
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})
	// Run discovery synchronously (git ls-files fails on the fake .git, so it walks).
	m.Update(m.discover()())
	return m, dir
}

func press(m *Model, keys ...string) {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		default:
			r := []rune(k)[0]
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		m.Update(msg)
	}
}

func TestStartOpensReadme(t *testing.T) {
	m, dir := setup(t)
	if m.path != filepath.Join(dir, "README.md") {
		t.Fatalf("opened %q", m.path)
	}
	if len(m.files) != 3 {
		t.Errorf("files = %v", m.files)
	}
}

func TestFollowLinkAnchorAndBack(t *testing.T) {
	m, dir := setup(t)
	press(m, "tab", "enter")
	if m.path != filepath.Join(dir, "docs", "guide.md") {
		t.Fatalf("after follow: %q", m.path)
	}
	if l := m.doc.Anchors["install"]; l < m.off || l >= m.off+m.bodyH() {
		t.Errorf("#install (line %d) not visible: off=%d", l, m.off)
	}
	press(m, "H")
	if m.path != filepath.Join(dir, "README.md") {
		t.Errorf("back went to %q", m.path)
	}
	press(m, "L")
	if m.path != filepath.Join(dir, "docs", "guide.md") {
		t.Errorf("forward went to %q", m.path)
	}
}

func TestWikilink(t *testing.T) {
	m, dir := setup(t)
	press(m, "tab", "tab", "enter")
	if m.path != filepath.Join(dir, "notes", "Notes.md") {
		t.Fatalf("wikilink opened %q (%s)", m.path, m.msg)
	}
}

func TestSearch(t *testing.T) {
	m, dir := setup(t)
	m.openFile(filepath.Join(dir, "docs", "guide.md"), "", 0, false)
	press(m, "/", "n", "e", "e", "d", "l", "e", "enter")
	if len(m.matches) != 1 {
		t.Fatalf("matches = %v", m.matches)
	}
	if l := m.matches[0].line; l < m.off || l >= m.off+m.bodyH() {
		t.Errorf("match line %d not visible (off %d)", l, m.off)
	}
	press(m, "esc")
	if m.query != "" {
		t.Errorf("esc kept query")
	}
}

func TestCountsAndHeadings(t *testing.T) {
	m, dir := setup(t)
	m.openFile(filepath.Join(dir, "docs", "guide.md"), "", 0, false)
	press(m, "5", "j")
	if m.off != 5 {
		t.Errorf("5j → off %d", m.off)
	}
	press(m, "g", "g", "]", "]")
	if l := m.doc.Anchors["install"]; l < m.off || l >= m.off+m.bodyH() {
		t.Errorf("]] didn't bring Install (line %d) into view: off=%d", l, m.off)
	}
}

func TestViewRenders(t *testing.T) {
	m, _ := setup(t)
	out := m.render()
	if got := strings.Count(out, "\n") + 1; got != 20 {
		t.Errorf("rows = %d", got)
	}
	if !strings.Contains(out, "Home") || !strings.Contains(out, "README.md") {
		t.Errorf("view missing content:\n%s", out)
	}
}
