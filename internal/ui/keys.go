package ui

import (
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/SenZmaKi/chudown/internal/open"
)

func (m *Model) onKey(k tea.KeyPressMsg) tea.Cmd {
	key := k.String()
	m.msg = ""
	switch {
	case m.help:
		m.help = false
		return nil
	case m.picker != nil:
		return m.pickerKey(key, k.Text)
	case m.searching:
		m.searchKey(key, k.Text)
		return nil
	}
	if key == "ctrl+c" {
		m.persist()
		return tea.Quit
	}

	// counts and multi-key sequences
	if m.pending == "" && len(key) == 1 && key[0] >= '0' && key[0] <= '9' && (key != "0" || m.count > 0) {
		m.count = m.count*10 + int(key[0]-'0')
		return nil
	}
	n := max(m.count, 1)
	hadCount := m.count > 0
	if m.pending != "" {
		seq := m.pending + key
		m.pending = ""
		m.count = 0
		return m.sequence(seq, n, hadCount)
	}
	switch key {
	case "g", "]", "[", "z", "ctrl+w":
		m.pending = key
		return nil
	}
	m.count = 0

	// global keys
	switch key {
	case "q":
		m.persist()
		return tea.Quit
	case "?":
		m.help = true
		return nil
	case "f", "ctrl+p":
		m.openFilePicker()
		return nil
	case "R", "ctrl+r":
		m.openRecentPicker()
		return nil
	case "ctrl+n", "\\":
		m.showTree = !m.showTree
		if !m.showTree {
			m.focus = focusViewer
		}
		m.relayout()
		return nil
	case "t", "ctrl+h":
		m.focusTree()
		return nil
	}
	if m.focus == focusTree {
		return m.treeKey(key, n)
	}
	return m.viewerKey(key, n, hadCount)
}

func (m *Model) focusTree() {
	if m.tree == nil {
		m.flash("no file tree yet", false)
		return
	}
	m.showTree = true
	m.focus = focusTree
	if m.path != "" {
		m.tree.reveal(m.path)
	}
	m.relayout()
}

func (m *Model) focusViewer() {
	m.focus = focusViewer
	m.relayout()
}

func (m *Model) sequence(seq string, n int, hadCount bool) tea.Cmd {
	switch seq {
	case "gg":
		if m.focus == focusTree {
			m.tree.cursor = 0
			return nil
		}
		if hadCount && m.doc != nil {
			m.pushJump()
			m.off = m.doc.LineForSrc(n - 1)
		} else {
			m.off = 0
		}
		m.clamp()
	case "gO":
		m.openOutline()
	case "]]", "[[":
		m.headingJump(map[bool]int{true: 1, false: -1}[seq == "]]"], n)
	case "zz":
		m.scroll(0)
	case "za":
		if m.focus == focusTree {
			if c := m.tree.current(); c != nil && c.dir {
				m.tree.toggle(c)
			}
		}
	case "ctrl+wh", "ctrl+wctrl+h":
		m.focusTree()
	case "ctrl+wl", "ctrl+wctrl+l":
		m.focusViewer()
	case "ctrl+ww", "ctrl+wctrl+w":
		if m.focus == focusTree {
			m.focusViewer()
		} else {
			m.focusTree()
		}
	}
	return nil
}

func (m *Model) headingJump(d, n int) {
	if m.doc == nil || len(m.doc.Headings) == 0 {
		return
	}
	hs := m.doc.Headings
	for ; n > 0; n-- {
		target := -1
		if d > 0 {
			for i, h := range hs {
				if h.Line > m.off {
					target = i
					break
				}
			}
		} else {
			for i := len(hs) - 1; i >= 0; i-- {
				if hs[i].Line < m.off {
					target = i
					break
				}
			}
		}
		if target < 0 {
			break
		}
		m.off = hs[target].Line
		if m.off > m.maxOff() {
			m.off = m.maxOff()
			break
		}
	}
	m.clamp()
}

func (m *Model) viewerKey(key string, n int, hadCount bool) tea.Cmd {
	half := max(m.bodyH()/2, 1)
	page := max(m.bodyH()-2, 1)
	switch key {
	case "j", "down", "ctrl+e":
		m.scroll(n)
	case "k", "up", "ctrl+y":
		m.scroll(-n)
	case "ctrl+d":
		m.scroll(half * n)
	case "ctrl+u":
		m.scroll(-half * n)
	case "ctrl+f", "pgdown", "space":
		m.scroll(page * n)
	case "ctrl+b", "pgup":
		m.scroll(-page * n)
	case "G", "end":
		if hadCount && m.doc != nil {
			m.pushJump()
			m.off = m.doc.LineForSrc(n - 1)
			m.clamp()
		} else {
			m.off = m.maxOff()
		}
	case "home":
		m.off = 0
	case "tab":
		for range n {
			m.nextLink(1)
		}
		m.describeSel()
	case "shift+tab":
		for range n {
			m.nextLink(-1)
		}
		m.describeSel()
	case "enter":
		if m.sel < 0 {
			m.nextLink(1)
			m.describeSel()
			return nil
		}
		return m.follow(m.sel)
	case "ctrl+o", "H":
		return m.jump(&m.back, &m.fwd)
	case "ctrl+i", "L":
		return m.jump(&m.fwd, &m.back)
	case "/":
		m.searching = true
		m.input = ""
		m.searchOrigin = m.off
	case "n":
		m.stepMatch(n)
	case "N":
		m.stepMatch(-n)
	case "o":
		m.openOutline()
	case "e":
		return m.edit()
	case "E":
		m.editSplit()
	case "y":
		return m.yank()
	case "r":
		m.reload(true)
		m.flash("reloaded", false)
		return m.discover()
	case "esc":
		m.sel = -1
		m.query = ""
		m.matches = nil
	case "ctrl+l":
		m.focusViewer()
	}
	return nil
}

func (m *Model) describeSel() {
	if m.doc != nil && m.sel >= 0 {
		l := m.doc.Links[m.sel]
		m.flash("→ "+strings.TrimPrefix(l.Dest, "wiki:"), false)
	}
}

func (m *Model) treeKey(key string, n int) tea.Cmd {
	t := m.tree
	switch key {
	case "j", "down":
		t.move(n)
	case "k", "up":
		t.move(-n)
	case "ctrl+d":
		t.move(m.bodyH() / 2)
	case "ctrl+u":
		t.move(-m.bodyH() / 2)
	case "G", "end":
		t.cursor = len(t.flat) - 1
	case "h", "left":
		t.collapse()
	case "l", "right", "enter", "space", "o":
		c := t.current()
		if c == nil {
			return nil
		}
		if c.dir {
			if key == "l" && c.open {
				t.move(1)
			} else {
				t.toggle(c)
			}
			return nil
		}
		cmd := m.openFile(c.path, "", -1, true)
		if key != "space" {
			m.focusViewer()
		}
		return cmd
	case "esc", "ctrl+l", "tab":
		m.focusViewer()
	case "e":
		if c := t.current(); c != nil && !c.dir {
			return m.editPath(c.path, 1)
		}
	}
	return nil
}

func (m *Model) searchKey(key, text string) {
	switch key {
	case "esc", "ctrl+c":
		m.searching = false
		m.off = m.searchOrigin
		m.query = ""
		m.research()
		return
	case "enter":
		m.searching = false
		if m.query == "" {
			return
		}
		if len(m.matches) == 0 {
			m.flash("pattern not found: "+m.query, true)
		}
		return
	case "backspace", "ctrl+h":
		if m.input == "" {
			m.searching = false
			m.off = m.searchOrigin
			return
		}
		r := []rune(m.input)
		m.input = string(r[:len(r)-1])
	case "ctrl+u":
		m.input = ""
	default:
		if text == "" {
			return
		}
		m.input += text
	}
	m.query = m.input
	m.research()
	m.off = m.searchOrigin
	if !m.seekMatch(m.searchOrigin, true) {
		m.off = m.searchOrigin
	}
}

func (m *Model) pickerKey(key, text string) tea.Cmd {
	p := m.picker
	rows := m.pickerRows()
	switch key {
	case "esc", "ctrl+c":
		m.picker = nil
		return nil
	case "down", "ctrl+n", "ctrl+j", "tab":
		p.move(1, rows)
		return nil
	case "up", "ctrl+p", "ctrl+k", "shift+tab":
		p.move(-1, rows)
		return nil
	case "enter":
		it, ok := p.selected()
		m.picker = nil
		if !ok {
			return nil
		}
		if p.kind == pickOutline {
			m.pushJump()
			m.off = it.line
			m.clamp()
			return nil
		}
		return m.openFile(it.path, "", -1, true)
	}
	p.edit(key, text)
	return nil
}

func (m *Model) pickerRows() int { return max(min(m.h-8, 20), 3) }

func (m *Model) openFilePicker() {
	if m.recentsMode || len(m.files) == 0 {
		m.openRecentPicker()
		return
	}
	items := make([]pickItem, 0, len(m.files))
	cur := 0
	for i, f := range m.files {
		rel, _ := filepath.Rel(m.root, f)
		items = append(items, pickItem{match: filepath.ToSlash(rel), path: f})
		if f == m.path {
			cur = i
		}
	}
	m.picker = newPicker(pickFiles, "Files", items, cur)
	m.picker.move(0, m.pickerRows())
}

func (m *Model) openRecentPicker() {
	var items []pickItem
	for _, e := range m.hist.Recent(200) {
		if e.Path == m.path {
			continue
		}
		dir := e.Root
		if dir == "" {
			dir = filepath.Dir(e.Path)
		}
		items = append(items, pickItem{match: shortPath(m.hist, e.Path), hint: tildify(dir), path: e.Path})
	}
	if len(items) == 0 {
		m.flash("no recent files", false)
		return
	}
	m.picker = newPicker(pickRecent, "Recent", items, 0)
}

func (m *Model) openOutline() {
	if m.doc == nil || len(m.doc.Headings) == 0 {
		m.flash("no headings", false)
		return
	}
	minLvl := 6
	for _, h := range m.doc.Headings {
		minLvl = min(minLvl, h.Level)
	}
	items := make([]pickItem, len(m.doc.Headings))
	cur := 0
	for i, h := range m.doc.Headings {
		items[i] = pickItem{match: h.Text, indent: h.Level - minLvl, line: h.Line}
		if h.Line <= m.off {
			cur = i
		}
	}
	m.picker = newPicker(pickOutline, "Outline", items, cur)
	m.picker.move(0, m.pickerRows())
}

// editing

func (m *Model) editLine() int {
	if m.doc == nil {
		return 1
	}
	line := m.off
	if m.sel >= 0 && m.linkVisible(m.sel) {
		line = m.doc.Links[m.sel].Line
	}
	return m.doc.SrcAt(line) + 1
}

func (m *Model) edit() tea.Cmd {
	if m.path == "" {
		m.flash("no file open", false)
		return nil
	}
	return m.editPath(m.path, m.editLine())
}

func (m *Model) editPath(path string, line int) tea.Cmd {
	cmd := open.EditorCmd(open.Editor(m.cfg.Editor), path, line)
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return editorDoneMsg{err} })
}

func (m *Model) editSplit() {
	if m.path == "" {
		m.flash("no file open", false)
		return
	}
	if err := open.TmuxSplit(open.Editor(m.cfg.Editor), m.path, m.editLine()); err != nil {
		m.flash("split: "+err.Error(), true)
	}
}

func (m *Model) yank() tea.Cmd {
	s := m.path
	if m.doc != nil && m.sel >= 0 {
		dest := m.doc.Links[m.sel].Dest
		s = strings.TrimPrefix(dest, "wiki:")
	}
	if s == "" {
		return nil
	}
	m.flash("copied "+s, false)
	return tea.SetClipboard(s)
}

// mouse

func (m *Model) onWheel(ms tea.Mouse) {
	d := 0
	switch ms.Button {
	case tea.MouseWheelUp:
		d = -3
	case tea.MouseWheelDown:
		d = 3
	default:
		return
	}
	if ms.X < m.treeWidth() && m.tree != nil {
		m.tree.scroll = min(max(m.tree.scroll+d, 0), max(len(m.tree.flat)-(m.bodyH()-1), 0))
		return
	}
	m.scroll(d)
}

func (m *Model) onClick(ms tea.Mouse) tea.Cmd {
	if ms.Button != tea.MouseLeft || m.picker != nil || m.help || ms.Y >= m.bodyH() {
		return nil
	}
	if ms.X < m.treeWidth() && m.tree != nil {
		i := m.tree.scroll + ms.Y - 1
		if ms.Y == 0 || i >= len(m.tree.flat) {
			return nil
		}
		m.tree.cursor = i
		m.focus = focusTree
		c := m.tree.flat[i]
		if c.dir {
			m.tree.toggle(c)
			return nil
		}
		cmd := m.openFile(c.path, "", -1, true)
		m.focusViewer()
		return cmd
	}
	m.focus = focusViewer
	if m.doc == nil {
		return nil
	}
	link := m.doc.LinkAt(m.off+ms.Y, ms.X-m.viewerX()-m.leftPad())
	if link < 0 {
		return nil
	}
	m.sel = link
	return m.follow(link)
}
