package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/sahilm/fuzzy"

	"github.com/SenZmaKi/chudown/internal/theme"
)

type pickKind int

const (
	pickFiles pickKind = iota
	pickRecent
	pickOutline
)

type pickItem struct {
	match  string // text the fuzzy matcher sees
	indent int
	hint   string
	path   string
	line   int
}

type picker struct {
	kind    pickKind
	title   string
	items   []pickItem
	query   string
	results []fuzzy.Match
	cursor  int
	scroll  int
}

func newPicker(kind pickKind, title string, items []pickItem, cursor int) *picker {
	p := &picker{kind: kind, title: title, items: items}
	p.filter()
	p.cursor = min(max(cursor, 0), max(len(p.results)-1, 0))
	return p
}

func (p *picker) filter() {
	p.results = p.results[:0]
	if p.query == "" {
		for i, it := range p.items {
			p.results = append(p.results, fuzzy.Match{Str: it.match, Index: i})
		}
	} else {
		data := make([]string, len(p.items))
		for i, it := range p.items {
			data[i] = it.match
		}
		p.results = fuzzy.Find(p.query, data)
	}
	p.cursor, p.scroll = 0, 0
}

func (p *picker) selected() (pickItem, bool) {
	if p.cursor < len(p.results) {
		return p.items[p.results[p.cursor].Index], true
	}
	return pickItem{}, false
}

func (p *picker) move(d, rows int) {
	if len(p.results) == 0 {
		return
	}
	p.cursor = (p.cursor + d + len(p.results)) % len(p.results)
	if p.cursor < p.scroll {
		p.scroll = p.cursor
	}
	if p.cursor >= p.scroll+rows {
		p.scroll = p.cursor - rows + 1
	}
}

// edit applies a key to the query; it reports whether the key was consumed.
func (p *picker) edit(key, text string) bool {
	switch key {
	case "backspace", "ctrl+h":
		if p.query != "" {
			r := []rune(p.query)
			p.query = string(r[:len(r)-1])
			p.filter()
		}
	case "ctrl+u":
		p.query = ""
		p.filter()
	case "ctrl+w":
		q := strings.TrimRight(p.query, " ")
		if i := strings.LastIndexAny(q, " /"); i >= 0 {
			p.query = q[:i+1]
		} else {
			p.query = ""
		}
		p.filter()
	default:
		if text == "" {
			return false
		}
		p.query += text
		p.filter()
	}
	return true
}

// render draws the picker as a bordered box width columns wide.
func (p *picker) render(th *theme.Theme, width, rows int) []string {
	inner := width - 4
	b := th.PopupBorder
	paint := th.Paint
	var out []string
	title := " " + p.title + " "
	out = append(out, paint(b, "╭─")+paint(th.PopupTitle, title)+paint(b, strings.Repeat("─", max(width-3-ansi.StringWidth(title), 0))+"╮"))
	line := func(s string, st theme.Style) string {
		s = ansi.Truncate(s, inner, "…")
		pad := strings.Repeat(" ", max(inner-ansi.StringWidth(s), 0))
		return paint(b, "│") + paint(st, " "+s+pad+" ") + paint(b, "│")
	}
	out = append(out, paint(b, "│")+" "+paint(th.PopupTitle, "› ")+ansi.Truncate(p.query, inner-3, "")+"█"+
		strings.Repeat(" ", max(inner-3-ansi.StringWidth(p.query), 0))+" "+paint(b, "│"))
	out = append(out, paint(b, "├"+strings.Repeat("─", width-2)+"┤"))
	end := min(p.scroll+rows, len(p.results))
	for i := p.scroll; i < end; i++ {
		res := p.results[i]
		it := p.items[res.Index]
		base := theme.Style{}
		if i == p.cursor {
			base = th.PopupCursor
		}
		out = append(out, itemLine(th, it, res.MatchedIndexes, inner, base, i == p.cursor))
	}
	for i := end - p.scroll; i < rows; i++ {
		out = append(out, line("", theme.Style{}))
	}
	count := " " + itoa(len(p.results)) + "/" + itoa(len(p.items)) + " "
	out = append(out, paint(b, "╰"+strings.Repeat("─", max(width-3-len(count), 0)))+paint(th.Faint, count)+paint(b, "─╯"))
	return out
}

func itemLine(th *theme.Theme, it pickItem, matched []int, inner int, base theme.Style, cur bool) string {
	mark := "  "
	if cur {
		mark = "▸ "
	}
	var b strings.Builder
	b.WriteString(th.Paint(base.Over(th.PopupTitle), mark))
	b.WriteString(th.Paint(base, strings.Repeat("  ", it.indent)))
	mi := 0
	for i, r := range it.match {
		st := base
		if mi < len(matched) && matched[mi] == i {
			st = base.Over(th.PopupMatch)
			mi++
		}
		b.WriteString(th.Paint(st, string(r)))
	}
	left := ansi.Truncate(b.String(), inner, "…")
	used := ansi.StringWidth(left)
	hint := ""
	if it.hint != "" && used+2+ansi.StringWidth(it.hint) <= inner {
		hint = it.hint
	}
	gap := max(inner-used-ansi.StringWidth(hint), 0)
	return th.Paint(th.PopupBorder, "│") + th.Paint(base, " ") + left + th.Paint(base, strings.Repeat(" ", gap)) +
		th.Paint(base.Over(th.Faint), hint) + th.Paint(base, " ") + th.Paint(th.PopupBorder, "│")
}
