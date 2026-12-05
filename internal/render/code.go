package render

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark/ast"

	"github.com/SenZmaKi/chudown/internal/theme"
)

func (r *renderer) codeBlock(n ast.Node, lang string) {
	var b strings.Builder
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		b.Write(r.seg(lines.At(i)))
	}
	code := strings.ReplaceAll(strings.TrimRight(b.String(), "\n"), "\t", "    ")
	first := -1
	if lines.Len() > 0 {
		first = r.abs(lines.At(0).Start)
	}
	bg := r.th.CodeBlock
	inner := r.avail() - 2
	fill := Seg{Style: bg, Link: -1, Src: -1}

	// Header row: language label on the right.
	head := []Seg{}
	if lang != "" {
		label := truncSegs([]Seg{{Text: lang, Style: r.th.CodeLabel, Link: -1, Src: -1}}, inner, "…")
		head = append(head, Seg{Text: strings.Repeat(" ", max(inner+1-segsWidth(label), 0)), Style: bg, Link: -1, Src: -1})
		head = append(head, label...)
		head = append(head, Seg{Text: " ", Style: bg, Link: -1, Src: -1})
	}
	r.emit(padSegs(head, inner+2, fill), first)

	for i, segs := range r.highlight(code, lang) {
		src := -1
		if first >= 0 && i < lines.Len() {
			src = r.abs(lines.At(i).Start)
		}
		row := []Seg{{Text: " ", Style: bg, Link: -1, Src: src}}
		row = append(row, truncSegs(segs, inner, "…")...)
		r.emit(padSegs(row, inner+2, fill), src)
	}
	r.emit(padSegs(nil, inner+2, fill), -1)
}

// highlight tokenises code and returns one segment slice per line.
func (r *renderer) highlight(code, lang string) [][]Seg {
	bg := r.th.CodeBlock
	plain := func() [][]Seg {
		var out [][]Seg
		for _, l := range strings.Split(code, "\n") {
			out = append(out, []Seg{{Text: l, Style: bg, Link: -1, Src: -1}})
		}
		return out
	}
	lexer := lexers.Get(lang)
	if lang == "" || lexer == nil || r.th.NoColor {
		return plain()
	}
	style := styles.Get(r.th.ChromaStyle)
	it, err := chroma.Coalesce(lexer).Tokenise(nil, code)
	if err != nil {
		return plain()
	}
	out := [][]Seg{nil}
	for _, tok := range it.Tokens() {
		e := style.Get(tok.Type)
		st := bg
		if e.Colour.IsSet() {
			st.Fg = theme.Color(e.Colour.String())
		}
		st.Bold = e.Bold == chroma.Yes
		st.Italic = e.Italic == chroma.Yes
		parts := strings.Split(tok.Value, "\n")
		for i, p := range parts {
			if i > 0 {
				out = append(out, nil)
			}
			if p != "" {
				out[len(out)-1] = append(out[len(out)-1], Seg{Text: p, Style: st, Link: -1, Src: -1})
			}
		}
	}
	// Chroma usually appends a trailing newline.
	if len(out) > 1 && len(out[len(out)-1]) == 0 && !strings.HasSuffix(code, "\n") {
		out = out[:len(out)-1]
	}
	return out
}
