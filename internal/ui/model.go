// Package ui holds chudown's Bubble Tea models.
package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/SenZmaKi/chudown/internal/config"
	"github.com/SenZmaKi/chudown/internal/history"
	"github.com/SenZmaKi/chudown/internal/project"
	"github.com/SenZmaKi/chudown/internal/render"
	"github.com/SenZmaKi/chudown/internal/theme"
	"github.com/SenZmaKi/chudown/internal/watch"
)

// Options configure a Model.
type Options struct {
	Path     string // file or directory to start in
	Explicit bool   // Path came from the command line
	Recents  bool   // start in the recent-files picker
	Config   config.Config
	History  *history.Store
}

type focus int

const (
	focusViewer focus = iota
	focusTree
)

type pos struct {
	path string
	src  int
}

type match struct{ line, start, end int }

// Model is the root UI model.
type Model struct {
	cfg     config.Config
	th      *theme.Theme
	hist    *history.Store
	watcher *watch.Watcher

	// project
	root        string
	isRepo      bool
	branch      string
	recentsMode bool
	files       []string // absolute paths
	tree        *tree
	openFirst   bool // open the first discovered file when discovery lands
	startPicker bool

	// document
	path  string
	src   []byte
	mtime time.Time
	doc   *render.Document
	off   int
	sel   int

	back, fwd []pos

	// search
	searching    bool
	input        string
	query        string
	matches      []match
	mi           int
	searchOrigin int

	picker *picker
	help   bool

	focus    focus
	showTree bool
	w, h     int
	count    int
	pending  string
	msg      string
	msgErr   bool

	initialSrc    int
	initialAnchor string
}

type (
	discoveredMsg struct {
		root  string
		files []string
		err   error
	}
	watchMsg      map[string]bool
	editorDoneMsg struct{ err error }
)

// New builds the model and opens the initial document.
func New(o Options) *Model {
	m := &Model{
		cfg:         o.Config,
		th:          theme.ForName(o.Config.Theme),
		hist:        o.History,
		sel:         -1,
		showTree:    o.Config.ShowTree,
		startPicker: o.Recents,
	}
	m.applyNoColor()
	if w, err := watch.New(); err == nil {
		m.watcher = w
	}
	m.start(o)
	return m
}

func (m *Model) start(o Options) {
	abs, err := filepath.Abs(o.Path)
	if err != nil {
		abs = o.Path
	}
	info, err := os.Stat(abs)
	if err != nil {
		m.flash("cannot open "+o.Path+": "+err.Error(), true)
		m.welcome()
		return
	}
	if !info.IsDir() {
		m.setProject(filepath.Dir(abs))
		m.openFile(abs, "", -1, false)
		return
	}
	if root, ok := project.FindRoot(abs); ok {
		m.setProject(root)
		if e, ok := m.hist.LastIn(root); ok {
			m.openFile(e.Path, "", e.Line, false)
		} else if r, ok := project.FindReadme(root); ok {
			m.openFile(r, "", -1, false)
		} else {
			m.openFirst = true
		}
		return
	}
	home, _ := os.UserHomeDir()
	broad := abs == home || abs == "/"
	recent := m.hist.Recent(100)
	if o.Explicit && !broad || len(recent) == 0 && !broad {
		m.setProject(abs)
		if r, ok := project.FindReadme(abs); ok {
			m.openFile(r, "", -1, false)
		} else {
			m.openFirst = true
		}
		return
	}
	m.recentsMode = true
	m.tree = recentTree("Recent", recent)
	if len(recent) > 0 {
		m.openFile(recent[0].Path, "", recent[0].Line, false)
	} else {
		m.welcome()
	}
}

// setProject points the browser at the repo containing dir, or dir itself.
func (m *Model) setProject(dir string) {
	root, ok := project.FindRoot(dir)
	if !ok {
		root = dir
	}
	m.root, m.isRepo, m.recentsMode = root, ok, false
	m.branch = ""
	if ok {
		m.branch = project.Branch(root)
	}
	m.tree = nil
	m.files = nil
}

func (m *Model) discover() tea.Cmd {
	if m.recentsMode || m.root == "" {
		return nil
	}
	root, isRepo := m.root, m.isRepo
	return func() tea.Msg {
		files, err := project.Discover(root, isRepo)
		return discoveredMsg{root: root, files: files, err: err}
	}
}

func (m *Model) waitWatch() tea.Cmd {
	if m.watcher == nil {
		return nil
	}
	c := m.watcher.C
	return func() tea.Msg { return watchMsg(<-c) }
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.discover(), m.waitWatch()}
	if m.cfg.Theme == "auto" || m.cfg.Theme == "" {
		cmds = append(cmds, tea.RequestBackgroundColor)
	}
	return tea.Batch(cmds...)
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.relayout()
		if m.startPicker {
			m.startPicker = false
			m.openRecentPicker()
		}
		return m, nil
	case tea.BackgroundColorMsg:
		dark := msg.IsDark()
		if dark != m.th.Dark {
			m.th = theme.ForName(map[bool]string{true: "dark", false: "light"}[dark])
			m.applyNoColor()
			m.rerender(true)
		}
		return m, nil
	case discoveredMsg:
		return m, m.onDiscovered(msg)
	case watchMsg:
		return m, tea.Batch(m.onWatch(msg), m.waitWatch())
	case editorDoneMsg:
		if msg.err != nil {
			m.flash("editor: "+msg.err.Error(), true)
		}
		m.reload(true)
		return m, nil
	case tea.KeyPressMsg:
		return m, m.onKey(msg)
	case tea.MouseWheelMsg:
		m.onWheel(msg.Mouse())
		return m, nil
	case tea.MouseClickMsg:
		return m, m.onClick(msg.Mouse())
	}
	return m, nil
}

func (m *Model) applyNoColor() {
	_, m.th.NoColor = os.LookupEnv("NO_COLOR")
}

func (m *Model) onDiscovered(msg discoveredMsg) tea.Cmd {
	if msg.root != m.root || m.recentsMode {
		return nil
	}
	if msg.err != nil {
		m.flash("discovery: "+msg.err.Error(), true)
	}
	m.files = m.files[:0]
	for _, rel := range msg.files {
		m.files = append(m.files, filepath.Join(m.root, filepath.FromSlash(rel)))
	}
	title := tildify(m.root)
	if m.isRepo {
		title = filepath.Base(m.root)
	}
	old := m.tree
	m.tree = newTree(title, m.root, msg.files, len(msg.files) <= 300)
	if old != nil {
		keepOpen(old.root, m.tree)
	}
	if m.path != "" {
		m.tree.reveal(m.path)
	}
	if m.watcher != nil {
		m.watcher.Add(m.root)
		for _, f := range m.files {
			m.watcher.Add(filepath.Dir(f))
		}
	}
	m.relayout()
	if m.openFirst && len(m.files) > 0 {
		m.openFirst = false
		m.openFile(m.files[0], "", -1, false)
	} else if m.openFirst {
		m.openFirst = false
		m.welcome()
	}
	return nil
}

// keepOpen re-applies expanded directories from an old tree.
func keepOpen(old *node, t *tree) {
	open := map[string]bool{}
	var walk func(n *node)
	walk = func(n *node) {
		for _, c := range n.children {
			if c.dir {
				open[c.path] = c.open
				walk(c)
			}
		}
	}
	walk(old)
	var apply func(n *node)
	apply = func(n *node) {
		for _, c := range n.children {
			if c.dir {
				if v, ok := open[c.path]; ok {
					c.open = v
				}
				apply(c)
			}
		}
	}
	apply(t.root)
	t.flatten()
}

func (m *Model) onWatch(paths map[string]bool) tea.Cmd {
	if paths[m.path] {
		m.reload(false)
	}
	if m.recentsMode {
		return nil
	}
	known := make(map[string]bool, len(m.files))
	for _, f := range m.files {
		known[f] = true
	}
	for p := range paths {
		if !project.IsMarkdown(p) {
			continue
		}
		_, err := os.Stat(p)
		if (err == nil) != known[p] {
			return m.discover()
		}
	}
	return nil
}

func (m *Model) flash(s string, isErr bool) {
	m.msg, m.msgErr = s, isErr
}

func (m *Model) persist() {
	if m.path != "" && m.doc != nil {
		m.hist.SetLine(m.path, m.doc.SrcAt(m.off))
	}
	_ = m.hist.Save()
	if m.watcher != nil {
		m.watcher.Close()
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func tildify(p string) string {
	home, err := os.UserHomeDir()
	if err == nil && project.Within(home, p) {
		rel, _ := filepath.Rel(home, p)
		if rel == "." {
			return "~"
		}
		return filepath.Join("~", rel)
	}
	return p
}
