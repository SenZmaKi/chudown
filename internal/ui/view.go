package ui

import (
	"path/filepath"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/SenZmaKi/chudown/internal/history"
	"github.com/SenZmaKi/chudown/internal/render"
	"github.com/SenZmaKi/chudown/internal/theme"
)

// View implements tea.Model.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	if m.cfg.Mouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	title := "chudown"
	if m.path != "" {
		title = filepath.Base(m.path) + " — chudown"
	}
	v.WindowTitle = title
	return v
}

func (m *Model) render() string {
	if m.w == 0 || m.h == 0 {
		return ""
	}
	bodyH := m.bodyH()
	tw := m.treeWidth()
	vx, vw := m.viewerX(), m.viewerW()
	rows := make([]string, 0, m.h)
	var treeRows []string
	if tw > 0 {
		treeRows = m.renderTree(tw, bodyH)
	}
	sep := m.th.Paint(m.th.PaneBorder, "│")
	pad := strings.Repeat(" ", m.leftPad())
	for y := range bodyH {
		var b strings.Builder
		if tw > 0 {
			b.WriteString(treeRows[y])
			if vx > tw {
				b.WriteString(sep)
			}
		}
		if vw > 0 && m.doc != nil {
			i := m.off + y
			if i < len(m.doc.Lines) {
				line := m.doc.ANSI(i, m.sel, m.highlights(i))
				b.WriteString(ansi.Truncate(pad+line, vw, ""))
			} else if i == len(m.doc.Lines) && len(m.doc.Lines) > bodyH {
				b.WriteString(pad + m.th.Paint(m.th.Faint, "~"))
			}
		}
		rows = append(rows, b.String())
	}
	rows = append(rows, m.statusBar())

	switch {
	case m.picker != nil:
		bw := min(m.w-4, 90)
		box := m.picker.render(m.th, bw, m.pickerRows())
		overlay(rows, box, (m.w-bw)/2, 1)
	case m.help:
		box := m.helpBox()
		overlay(rows, box, max((m.w-ansi.StringWidth(box[0]))/2, 0), 1)
	}
	return strings.Join(rows, "\n")
}

// overlay draws box over rows at column x, row y.
func overlay(rows, box []string, x, y int) {
	for i, line := range box {
		r := y + i
		if r >= len(rows)-1 {
			return
		}
		bg := rows[r]
		w := ansi.StringWidth(line)
		left := ansi.Truncate(bg, x, "")
		left += strings.Repeat(" ", max(x-ansi.StringWidth(left), 0))
		rows[r] = left + theme.Reset + line + theme.Reset + ansi.TruncateLeft(bg, x+w, "")
	}
}

func (m *Model) highlights(i int) []render.Highlight {
	if len(m.matches) == 0 {
		return nil
	}
	k := sort.Search(len(m.matches), func(k int) bool { return m.matches[k].line >= i })
	var hls []render.Highlight
	for ; k < len(m.matches) && m.matches[k].line == i; k++ {
		st := m.th.Search
		if k == m.mi {
			st = m.th.SearchCur
		}
		hls = append(hls, render.Highlight{Start: m.matches[k].start, End: m.matches[k].end, Style: st})
	}
	return hls
}

func (m *Model) renderTree(w, h int) []string {
	t := m.tree
	out := make([]string, 0, h)
	header := " " + t.title
	if m.recentsMode {
		header = " ◷ Recent"
	} else if m.branch != "" {
		header += m.th.Paint(m.th.Faint, "  "+m.branch)
	}
	out = append(out, fit(m.th.Paint(m.th.TreeHeader, header), w))
	rows := h - 1
	if m.focus == focusTree {
		t.clampScroll(rows)
	}
	for i := t.scroll; i < t.scroll+rows; i++ {
		if i >= len(t.flat) {
			out = append(out, strings.Repeat(" ", w))
			continue
		}
		n := t.flat[i]
		base := theme.Style{}
		if i == t.cursor && m.focus == focusTree {
			base = m.th.TreeCursor
		}
		indent := strings.Repeat("  ", n.depth)
		var icon string
		st := base
		switch {
		case n.dir && n.open:
			icon, st = "▾ ", base.Over(m.th.TreeDir)
		case n.dir:
			icon, st = "▸ ", base.Over(m.th.TreeDir)
		case n.path == m.path:
			icon, st = "● ", base.Over(m.th.TreeCurrent)
		default:
			icon = "  "
		}
		name := ansi.Truncate(n.name, max(w-1-len(indent)-2, 1), "…")
		text := " " + indent + icon + name
		out = append(out, m.th.Paint(st, text+strings.Repeat(" ", max(w-ansi.StringWidth(text), 0))))
	}
	return out
}

// fit truncates or pads s to exactly w columns.
func fit(s string, w int) string {
	s = ansi.Truncate(s, w, "…")
	return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
}

func (m *Model) statusBar() string {
	th := m.th
	bar := th.StatusBar
	if m.searching {
		right := ""
		if m.input != "" {
			right = itoa(min(m.mi+1, len(m.matches))) + "/" + itoa(len(m.matches)) + " "
		}
		left := th.Paint(th.StatusAccent, " / ") + th.Paint(bar, " "+m.input+"█")
		return m.joinBar(left, th.Paint(th.StatusFaint, right))
	}

	label := " chudown "
	if m.focus == focusTree {
		label = " tree "
	}
	left := th.Paint(th.StatusAccent, label)
	name := "welcome"
	if m.path != "" {
		name = shortPath(m.hist, m.path)
		if m.root != "" && !m.recentsMode {
			if rel, err := filepath.Rel(m.root, m.path); err == nil {
				name = rel
			}
		}
	}
	left += th.Paint(bar, " "+name+" ")
	if m.doc != nil {
		if h := m.doc.HeadingAt(m.off); h >= 0 {
			left += th.Paint(th.StatusFaint, "› "+m.doc.Headings[h].Text+" ")
		}
	}
	if m.msg != "" {
		st := th.StatusFaint
		if m.msgErr {
			st = th.Error.Over(theme.Style{Bg: bar.Bg})
		}
		left = th.Paint(th.StatusAccent, label) + th.Paint(st, " "+m.msg+" ")
	}

	var right []string
	if m.pending != "" || m.count > 0 {
		c := ""
		if m.count > 0 {
			c = itoa(m.count)
		}
		right = append(right, c+m.pending)
	}
	if m.query != "" && len(m.matches) > 0 {
		right = append(right, "/"+m.query+" "+itoa(m.mi+1)+"/"+itoa(len(m.matches)))
	}
	if m.doc != nil && m.sel >= 0 {
		right = append(right, "link "+itoa(m.sel+1)+"/"+itoa(len(m.doc.Links)))
	}
	right = append(right, m.percent(), "? help")
	return m.joinBar(left, th.Paint(th.StatusFaint, strings.Join(right, " · ")+" "))
}

func (m *Model) joinBar(left, right string) string {
	lw, rw := ansi.StringWidth(left), ansi.StringWidth(right)
	if lw+rw > m.w {
		left = ansi.Truncate(left, max(m.w-rw, 0), "…")
		lw = ansi.StringWidth(left)
	}
	gap := m.th.Paint(m.th.StatusBar, strings.Repeat(" ", max(m.w-lw-rw, 0)))
	return ansi.Truncate(left+gap+right, m.w, "")
}

func (m *Model) percent() string {
	if m.doc == nil {
		return ""
	}
	mo := m.maxOff()
	switch {
	case mo == 0:
		return "All"
	case m.off == 0:
		return "Top"
	case m.off >= mo:
		return "Bot"
	}
	return itoa(m.off*100/mo) + "%"
}

var helpKeys = [][2]string{
	{"j k  ↓ ↑", "scroll"},
	{"^d ^u  ^f ^b  space", "half page / page"},
	{"gg  G  {n}G", "top / bottom / source line n"},
	{"]]  [[", "next / previous heading"},
	{"o  gO", "outline"},
	{"Tab  S-Tab", "select next / previous link"},
	{"Enter  click", "follow link"},
	{"^o  H  /  ^i  L", "jump back / forward"},
	{"/  n  N", "search, next / previous match"},
	{"f  ^p", "find file in project"},
	{"R  ^r", "recent files"},
	{"t  ^h  ^w h/l", "focus tree / viewer"},
	{"^n  \\", "toggle tree"},
	{"e", "edit in $EDITOR at this line"},
	{"E", "edit in a tmux split (live preview)"},
	{"y", "copy link / file path"},
	{"r", "reload"},
	{"Esc", "clear selection & search"},
	{"q", "quit"},
}

func (m *Model) helpBox() []string {
	th := m.th
	kw := 0
	for _, k := range helpKeys {
		kw = max(kw, ansi.StringWidth(k[0]))
	}
	inner := kw + 3 + 36
	b := th.PopupBorder
	out := []string{th.Paint(b, "╭─") + th.Paint(th.PopupTitle, " Keys ") + th.Paint(b, strings.Repeat("─", inner-5)+"╮")}
	for _, k := range helpKeys {
		line := th.Paint(th.PopupTitle, fit(k[0], kw)) + "   " + fit(k[1], 36)
		out = append(out, th.Paint(b, "│")+" "+line+" "+th.Paint(b, "│"))
	}
	out = append(out, th.Paint(b, "╰"+strings.Repeat("─", inner+2)+"╯"))
	return out
}

const welcomeText = `# chudown

No Markdown file to show yet.

- Run ` + "`chudown <dir>`" + ` or ` + "`chudown <file.md>`" + `, or start inside a git repo.
- Files you open are remembered; next time chudown reopens the most recent one.
- Press **f** to find files, **R** for recent files, **?** for all keys.
`

// shortPath shows path as "project/rel" when its project is known.
func shortPath(h *history.Store, path string) string {
	if e, ok := h.Get(path); ok && e.Root != "" {
		if rel, err := filepath.Rel(e.Root, path); err == nil {
			return filepath.Join(filepath.Base(e.Root), rel)
		}
	}
	return tildify(path)
}
