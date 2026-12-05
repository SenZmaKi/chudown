package render

import (
	"sort"
	"strings"

	"github.com/rivo/uniseg"
	extast "github.com/yuin/goldmark/extension/ast"
)

func (r *renderer) table(n *extast.Table) {
	type row struct {
		cells  [][]Seg
		header bool
		src    int
	}
	var rows []row
	ncol := len(n.Alignments)
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		_, header := c.(*extast.TableHeader)
		rw := row{header: header, src: r.abs(blockStart(c))}
		for cell := c.FirstChild(); cell != nil; cell = cell.NextSibling() {
			st := r.text
			if header {
				st.Bold = true
			}
			rw.cells = append(rw.cells, r.inlines(cell, st))
		}
		ncol = max(ncol, len(rw.cells))
		rows = append(rows, rw)
	}
	if ncol == 0 {
		return
	}

	natural := make([]int, ncol)
	minW := make([]int, ncol)
	for _, rw := range rows {
		for i, c := range rw.cells {
			for _, l := range strings.Split(plainText(c), "\n") {
				natural[i] = max(natural[i], uniseg.StringWidth(l))
				for _, w := range strings.Fields(l) {
					minW[i] = max(minW[i], min(uniseg.StringWidth(w), 12))
				}
			}
		}
	}
	widths := fitColumns(natural, minW, r.avail()-(3*ncol+1))

	border := r.th.TableBorder
	bseg := func(s string) Seg { return Seg{Text: s, Style: border, Link: -1, Src: -1} }
	rule := func(l, m, rr string) {
		var b strings.Builder
		b.WriteString(l)
		for i, w := range widths {
			b.WriteString(strings.Repeat("─", w+2))
			if i < ncol-1 {
				b.WriteString(m)
			}
		}
		b.WriteString(rr)
		r.emit([]Seg{bseg(b.String())}, -1)
	}

	rule("┌", "┬", "┐")
	for ri, rw := range rows {
		wrapped := make([][][]Seg, ncol)
		height := 1
		for i := range ncol {
			var cell []Seg
			if i < len(rw.cells) {
				cell = rw.cells[i]
			}
			wrapped[i] = wrap(cell, widths[i])
			height = max(height, len(wrapped[i]))
		}
		for h := range height {
			line := []Seg{bseg("│ ")}
			for i := range ncol {
				var content []Seg
				if h < len(wrapped[i]) {
					content = wrapped[i][h]
				}
				align := extast.AlignNone
				if i < len(n.Alignments) {
					align = n.Alignments[i]
				}
				line = append(line, alignSegs(content, widths[i], align)...)
				if i < ncol-1 {
					line = append(line, bseg(" │ "))
				}
			}
			line = append(line, bseg(" │"))
			r.emit(line, rw.src)
		}
		if rw.header && ri < len(rows)-1 {
			rule("├", "┼", "┤")
		}
	}
	rule("└", "┴", "┘")
}

func alignSegs(segs []Seg, width int, a extast.Alignment) []Seg {
	gap := max(width-segsWidth(segs), 0)
	left := 0
	switch a {
	case extast.AlignRight:
		left = gap
	case extast.AlignCenter:
		left = gap / 2
	}
	var out []Seg
	if left > 0 {
		out = append(out, Seg{Text: strings.Repeat(" ", left), Link: -1, Src: -1})
	}
	out = append(out, segs...)
	if gap-left > 0 {
		out = append(out, Seg{Text: strings.Repeat(" ", gap-left), Link: -1, Src: -1})
	}
	return out
}

// fitColumns shrinks natural widths to fit avail, giving narrow columns their
// full width first and splitting what's left among the wide ones.
func fitColumns(natural, minW []int, avail int) []int {
	out := make([]int, len(natural))
	total := 0
	for i, w := range natural {
		out[i] = max(w, 1)
		total += out[i]
	}
	if total <= avail {
		return out
	}
	idx := make([]int, len(natural))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return natural[idx[a]] < natural[idx[b]] })
	remaining := avail
	for k, i := range idx {
		share := remaining / (len(idx) - k)
		w := min(natural[i], max(share, min(minW[i], natural[i])))
		out[i] = max(w, 3)
		remaining -= out[i]
	}
	return out
}
