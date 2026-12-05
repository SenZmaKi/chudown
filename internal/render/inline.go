package render

import (
	"html"
	"path"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
	"go.abhg.dev/goldmark/wikilink"

	"github.com/SenZmaKi/chudown/internal/theme"
)

// inlines flattens n's inline children into styled segments.
func (r *renderer) inlines(n ast.Node, st theme.Style) []Seg {
	var out []Seg
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		r.inline(c, st, -1, &out)
	}
	// Drop the space left behind a task checkbox.
	if _, ok := n.FirstChild().(*extast.TaskCheckBox); ok && len(out) > 0 {
		out[0].Text = strings.TrimLeft(out[0].Text, " ")
	}
	return out
}

func (r *renderer) addLink(dest string) int {
	r.doc.Links = append(r.doc.Links, Link{Dest: dest, Line: -1, EndLine: -1})
	return len(r.doc.Links) - 1
}

func (r *renderer) children(n ast.Node, st theme.Style, link int, out *[]Seg) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		r.inline(c, st, link, out)
	}
}

func (r *renderer) inline(n ast.Node, st theme.Style, link int, out *[]Seg) {
	add := func(s string, st theme.Style, src int) {
		*out = append(*out, Seg{Text: s, Style: st, Link: link, Src: src})
	}
	switch n := n.(type) {
	case *ast.Text:
		v := r.seg(n.Segment)
		if !n.IsRaw() {
			v = unescape(v)
		}
		add(string(v), st, r.abs(n.Segment.Start))
		switch {
		case n.HardLineBreak():
			add("\n", st, -1)
		case n.SoftLineBreak():
			add(" ", st, -1)
		}
	case *ast.String:
		v := n.Value
		if !n.IsCode() && !n.IsRaw() {
			v = unescape(v)
		}
		add(string(v), st, -1)
	case *ast.CodeSpan:
		var b strings.Builder
		src := -1
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch t := c.(type) {
			case *ast.Text:
				if src < 0 {
					src = r.abs(t.Segment.Start)
				}
				b.Write(r.seg(t.Segment))
			case *ast.String:
				b.Write(t.Value)
			}
		}
		code := strings.ReplaceAll(b.String(), "\n", " ")
		// Non-breaking spaces keep code spans from wrapping mid-span when short.
		if len(code) <= 24 {
			code = strings.ReplaceAll(code, " ", " ")
		}
		add(code, st.Over(r.th.Code), src)
	case *ast.Emphasis:
		s := st
		if n.Level >= 2 {
			s.Bold = true
		} else {
			s.Italic = true
		}
		r.children(n, s, link, out)
	case *extast.Strikethrough:
		s := st
		s.Strike = true
		s.Faint = true
		r.children(n, s, link, out)
	case *ast.Link:
		idx := r.linkFor(string(n.Destination), link)
		start := len(*out)
		r.children(n, st.Over(r.th.Link), idx, out)
		if start == len(*out) {
			add(string(n.Destination), st.Over(r.th.Link), -1)
			(*out)[len(*out)-1].Link = idx
		}
		r.doc.Links[idx].Text = plainText((*out)[start:])
	case *ast.AutoLink:
		url := string(n.URL(r.src[r.base:]))
		if n.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(url), "mailto:") {
			url = "mailto:" + url
		}
		idx := r.linkFor(url, link)
		label := string(n.Label(r.src[r.base:]))
		*out = append(*out, Seg{Text: label, Style: st.Over(r.th.Link), Link: idx, Src: -1})
		r.doc.Links[idx].Text = label
	case *ast.Image:
		alt := plainText(r.inlines(n, st))
		if alt == "" {
			alt = path.Base(string(n.Destination))
		}
		idx := link
		if idx < 0 {
			idx = r.addLink(string(n.Destination))
			r.doc.Links[idx].Text = alt
		}
		*out = append(*out, Seg{Text: "▣ " + alt, Style: st.Over(r.th.Link), Link: idx, Src: -1})
	case *ast.RawHTML:
		var b strings.Builder
		for i := 0; i < n.Segments.Len(); i++ {
			b.Write(r.seg(n.Segments.At(i)))
		}
		tag := strings.ToLower(b.String())
		if strings.HasPrefix(tag, "<br") {
			add("\n", st, -1)
		}
	case *extast.TaskCheckBox, *extast.FootnoteBacklink:
	case *extast.FootnoteLink:
		idx := r.addLink("#fn-" + strconv.Itoa(n.Index))
		label := "[" + strconv.Itoa(n.Index) + "]"
		r.doc.Links[idx].Text = label
		*out = append(*out, Seg{Text: label, Style: st.Over(r.th.Link), Link: idx, Src: -1})
	case *wikilink.Node:
		dest := "wiki:" + string(n.Target)
		if len(n.Fragment) > 0 {
			dest += "#" + string(n.Fragment)
		}
		idx := r.linkFor(dest, link)
		start := len(*out)
		label := string(n.Target)
		if n.Embed {
			add("▣ "+label, st.Over(r.th.Link), -1)
		} else {
			r.children(n, st.Over(r.th.Link), idx, out)
			if start == len(*out) {
				if label == "" {
					label = string(n.Fragment)
				}
				add(label, st.Over(r.th.Link), -1)
			}
		}
		for i := start; i < len(*out); i++ {
			(*out)[i].Link = idx
		}
		r.doc.Links[idx].Text = plainText((*out)[start:])
	default:
		r.children(n, st, link, out)
	}
}

// linkFor registers dest unless we're already inside a link.
func (r *renderer) linkFor(dest string, outer int) int {
	if outer >= 0 {
		return outer
	}
	return r.addLink(dest)
}

func unescape(b []byte) []byte {
	if !strings.ContainsAny(string(b), `\&`) {
		return b
	}
	b = util.UnescapePunctuations(b)
	b = util.ResolveNumericReferences(b)
	return util.ResolveEntityNames(b)
}

func unescapeHTML(s string) string { return html.UnescapeString(s) }
