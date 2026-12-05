package ui

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/SenZmaKi/chudown/internal/open"
	"github.com/SenZmaKi/chudown/internal/project"
	"github.com/SenZmaKi/chudown/internal/render"
)

// layout

func (m *Model) treeWidth() int {
	if !m.showTree || m.tree == nil || len(m.tree.flat) == 0 {
		return 0
	}
	if m.w < 80 {
		if m.focus == focusTree {
			return m.w
		}
		return 0
	}
	return min(m.cfg.TreeWidth, m.w/2)
}

func (m *Model) viewerX() int {
	tw := m.treeWidth()
	if tw == 0 || tw >= m.w {
		return tw
	}
	return tw + 1
}

func (m *Model) viewerW() int { return max(m.w-m.viewerX(), 0) }
func (m *Model) bodyH() int   { return max(m.h-1, 1) }

func (m *Model) contentW() int {
	vw := m.viewerW()
	if vw < 24 {
		return max(vw-2, 10)
	}
	return min(m.cfg.MaxWidth, vw-4)
}

func (m *Model) leftPad() int { return max((m.viewerW()-m.contentW())/2, 0) }

func (m *Model) relayout() {
	if m.focus == focusTree && m.treeWidth() == 0 {
		m.focus = focusViewer
	}
	m.rerender(false)
}

// rerender re-renders the document if the width or theme changed, keeping the
// same source line at the top.
func (m *Model) rerender(force bool) {
	if m.src == nil || m.w == 0 {
		return
	}
	w := m.contentW()
	if !force && m.doc != nil && m.doc.Width == w {
		return
	}
	src := -1
	if m.doc != nil {
		src = m.doc.SrcAt(m.off)
	}
	m.doc = render.Render(m.src, w, m.th)
	if src >= 0 {
		m.off = m.doc.LineForSrc(src)
	}
	if m.initialAnchor != "" {
		m.gotoAnchor(m.initialAnchor, false)
	} else if m.initialSrc > 0 {
		m.off = m.doc.LineForSrc(m.initialSrc)
	}
	m.initialSrc, m.initialAnchor = 0, ""
	m.clamp()
	m.research()
}

// documents

func (m *Model) welcome() {
	m.path = ""
	m.src = []byte(welcomeText)
	m.doc = nil
	m.off = 0
	m.rerender(true)
}

// openFile loads path. anchor (a heading slug) or src (a source line, -1 for
// "where I left off") pick the initial position. record pushes the current
// position onto the jumplist.
func (m *Model) openFile(path, anchor string, src int, record bool) tea.Cmd {
	b, err := os.ReadFile(path)
	if err != nil {
		m.flash(err.Error(), true)
		return nil
	}
	if record && m.path != "" {
		m.pushJump()
	}
	if m.path != "" && m.doc != nil {
		m.hist.SetLine(m.path, m.doc.SrcAt(m.off))
	}
	var cmd tea.Cmd
	if !m.recentsMode && m.root != "" && !project.Within(m.root, path) {
		m.setProject(filepath.Dir(path))
		cmd = m.discover()
	}
	if info, err := os.Stat(path); err == nil {
		m.mtime = info.ModTime()
	}
	m.path, m.src, m.doc, m.off, m.sel = path, b, nil, 0, -1
	if src < 0 && anchor == "" {
		if e, ok := m.hist.Get(path); ok {
			src = e.Line
		}
	}
	m.rerender(true)
	if m.doc != nil {
		if anchor != "" {
			m.gotoAnchor(anchor, false)
		} else if src > 0 {
			m.off = m.doc.LineForSrc(src)
			m.clamp()
		}
	} else if src > 0 || anchor != "" {
		m.pendingPos(src, anchor)
	}
	root := m.root
	if m.recentsMode {
		root = ""
		if r, ok := project.FindRoot(filepath.Dir(path)); ok {
			root = r
		}
	}
	m.hist.Touch(path, root, max(src, 0))
	if m.watcher != nil {
		m.watcher.Add(filepath.Dir(path))
	}
	m.tree.reveal(path)
	return cmd
}

// pendingPos stashes a position to apply once the first render happens (the
// window size isn't known before the first WindowSizeMsg).
func (m *Model) pendingPos(src int, anchor string) {
	m.initialSrc, m.initialAnchor = src, anchor
}

func (m *Model) reload(force bool) {
	if m.path == "" {
		return
	}
	b, err := os.ReadFile(m.path)
	if err != nil {
		return
	}
	if !force && bytes.Equal(b, m.src) {
		return
	}
	if info, err := os.Stat(m.path); err == nil {
		m.mtime = info.ModTime()
	}
	m.src = b
	m.rerender(true)
}

// scrolling

func (m *Model) maxOff() int {
	if m.doc == nil {
		return 0
	}
	return max(len(m.doc.Lines)-m.bodyH(), 0)
}

func (m *Model) clamp() { m.off = min(max(m.off, 0), m.maxOff()) }

func (m *Model) scroll(n int) {
	m.off += n
	m.clamp()
}

// show scrolls so line is visible, placing it a third of the way down when it
// was off-screen.
func (m *Model) show(line int) {
	if line >= m.off && line < m.off+m.bodyH() {
		return
	}
	m.off = line - m.bodyH()/3
	m.clamp()
}

// jumplist

func (m *Model) here() pos {
	p := pos{path: m.path}
	if m.doc != nil {
		p.src = m.doc.SrcAt(m.off)
	}
	return p
}

func (m *Model) pushJump() {
	m.back = append(m.back, m.here())
	if len(m.back) > 200 {
		m.back = m.back[1:]
	}
	m.fwd = nil
}

func (m *Model) jump(from, to *[]pos) tea.Cmd {
	if len(*from) == 0 {
		m.flash("jumplist is empty", false)
		return nil
	}
	p := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, m.here())
	if p.path == m.path || p.path == "" {
		m.off = m.doc.LineForSrc(p.src)
		m.clamp()
		return nil
	}
	return m.openFile(p.path, "", p.src, false)
}

// anchors & links

func (m *Model) gotoAnchor(anchor string, record bool) bool {
	if m.doc == nil {
		return false
	}
	anchor = strings.TrimPrefix(anchor, "#")
	if dec, err := url.PathUnescape(anchor); err == nil {
		anchor = dec
	}
	line, ok := m.doc.Anchors[anchor]
	if !ok {
		line, ok = m.doc.Anchors[render.Slug(anchor)]
	}
	if !ok {
		m.flash("no heading #"+anchor, true)
		return false
	}
	if record {
		m.pushJump()
	}
	m.off = line
	m.clamp()
	return true
}

func (m *Model) follow(i int) tea.Cmd {
	if m.doc == nil || i < 0 || i >= len(m.doc.Links) {
		m.flash("no link selected (Tab to select)", false)
		return nil
	}
	dest := strings.TrimSpace(m.doc.Links[i].Dest)
	switch {
	case dest == "":
		return nil
	case strings.HasPrefix(dest, "#"):
		m.gotoAnchor(dest, true)
		return nil
	case strings.HasPrefix(dest, "wiki:"):
		return m.followWiki(strings.TrimPrefix(dest, "wiki:"))
	case render.IsURL(dest) || strings.Contains(dest, "://"):
		if err := open.External(dest); err != nil {
			m.flash(err.Error(), true)
		} else {
			m.flash("opened "+dest, false)
		}
		return nil
	}
	target, frag, _ := strings.Cut(dest, "#")
	if dec, err := url.PathUnescape(target); err == nil {
		target = dec
	}
	return m.openPath(m.resolve(target), frag)
}

// resolve maps a link target to an absolute path: absolute links are
// relative to the project root (as on GitHub) when that exists.
func (m *Model) resolve(target string) string {
	target = filepath.FromSlash(target)
	if filepath.IsAbs(target) {
		if m.root != "" {
			if p := filepath.Join(m.root, target); exists(p) {
				return p
			}
		}
		return target
	}
	base := m.root
	if m.path != "" {
		base = filepath.Dir(m.path)
	}
	return filepath.Join(base, target)
}

func (m *Model) openPath(p, frag string) tea.Cmd {
	info, err := os.Stat(p)
	if err != nil && !project.IsMarkdown(p) && exists(p+".md") {
		p += ".md"
		info, err = os.Stat(p)
	}
	if err != nil {
		m.flash("not found: "+tildify(p), true)
		return nil
	}
	if info.IsDir() {
		if r, ok := project.FindReadme(p); ok {
			return m.openFile(r, frag, -1, true)
		}
		if err := open.External(p); err != nil {
			m.flash(err.Error(), true)
		}
		return nil
	}
	if project.IsMarkdown(p) {
		if p == m.path {
			if frag != "" {
				m.gotoAnchor(frag, true)
			}
			return nil
		}
		return m.openFile(p, frag, -1, true)
	}
	if err := open.External(p); err != nil {
		m.flash(err.Error(), true)
	} else {
		m.flash("opened "+tildify(p), false)
	}
	return nil
}

func (m *Model) followWiki(target string) tea.Cmd {
	page, frag, _ := strings.Cut(target, "#")
	if page == "" {
		m.gotoAnchor(frag, true)
		return nil
	}
	want := strings.ToLower(page)
	candidates := m.files
	for _, f := range candidates {
		rel := strings.ToLower(f)
		noExt := strings.TrimSuffix(rel, filepath.Ext(rel))
		if strings.TrimSuffix(strings.ToLower(filepath.Base(f)), filepath.Ext(rel)) == want ||
			strings.HasSuffix(noExt, "/"+want) || strings.ToLower(filepath.Base(f)) == want {
			return m.openFile(f, frag, -1, true)
		}
	}
	if m.path != "" {
		for _, ext := range []string{"", ".md"} {
			p := filepath.Join(filepath.Dir(m.path), page+ext)
			if exists(p) {
				return m.openPath(p, frag)
			}
		}
	}
	m.flash("no page named "+page, true)
	return nil
}

func (m *Model) linkVisible(i int) bool {
	l := m.doc.Links[i]
	return l.Line >= m.off && l.Line < m.off+m.bodyH()
}

func (m *Model) nextLink(d int) {
	if m.doc == nil || len(m.doc.Links) == 0 {
		m.flash("no links", false)
		return
	}
	links := m.doc.Links
	n := len(links)
	start := m.sel
	if start < 0 || !m.linkVisible(start) {
		// start from the viewport edge
		start = -1
		if d > 0 {
			for i, l := range links {
				if l.Line >= m.off && l.Line >= 0 {
					start = i - 1
					break
				}
			}
			if start == -1 && links[n-1].Line < m.off {
				start = n - 1
			}
		} else {
			start = n
			for i := n - 1; i >= 0; i-- {
				if links[i].Line >= 0 && links[i].Line < m.off+m.bodyH() {
					start = i + 1
					break
				}
			}
		}
	}
	for k := 1; k <= n; k++ {
		i := ((start+d*k)%n + n) % n
		if links[i].Line >= 0 {
			m.sel = i
			m.show(links[i].Line)
			return
		}
	}
}

// search

func (m *Model) research() {
	m.matches = m.matches[:0]
	if m.query == "" || m.doc == nil {
		return
	}
	q := m.query
	fold := !hasUpper(q)
	if fold {
		q = strings.ToLower(q)
	}
	for i, l := range m.doc.Lines {
		s := l.Plain
		if fold {
			s = strings.ToLower(s)
		}
		for off := 0; ; {
			j := strings.Index(s[off:], q)
			if j < 0 {
				break
			}
			m.matches = append(m.matches, match{line: i, start: off + j, end: off + j + len(q)})
			off += j + max(len(q), 1)
		}
	}
	m.mi = min(m.mi, max(len(m.matches)-1, 0))
}

func hasUpper(s string) bool {
	for _, r := range s {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// seekMatch moves to the first match at/after line (forward) or before it.
func (m *Model) seekMatch(line int, forward bool) bool {
	if len(m.matches) == 0 {
		return false
	}
	if forward {
		i := sort.Search(len(m.matches), func(k int) bool { return m.matches[k].line >= line })
		m.mi = i % len(m.matches)
	} else {
		i := sort.Search(len(m.matches), func(k int) bool { return m.matches[k].line >= line }) - 1
		m.mi = (i + len(m.matches)) % len(m.matches)
	}
	m.show(m.matches[m.mi].line)
	return true
}

func (m *Model) stepMatch(d int) {
	if m.query == "" {
		return
	}
	if len(m.matches) == 0 {
		m.flash("pattern not found: "+m.query, true)
		return
	}
	m.mi = (m.mi + d + len(m.matches)) % len(m.matches)
	m.show(m.matches[m.mi].line)
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
