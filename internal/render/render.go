// Package render turns Markdown into pre-wrapped, styled terminal lines while
// tracking where links and headings land.
package render

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"go.abhg.dev/goldmark/wikilink"

	"github.com/SenZmaKi/chudown/internal/theme"
)

var md = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM,
		extension.Footnote,
		&wikilink.Extender{},
	),
)

// Render renders src to width columns using th.
func Render(src []byte, width int, th *theme.Theme) *Document {
	width = max(width, 10)
	r := &renderer{
		src:   src,
		th:    th,
		width: width,
		doc:   &Document{Anchors: map[string]int{}, Width: width, theme: th},
		slugs: map[string]int{},
	}
	r.indexLines()
	body := 0
	if fm, end := frontmatter(src); end > 0 {
		r.frontmatter(fm, 0)
		body = end
	}
	root := md.Parser().Parse(text.NewReader(src[body:]))
	r.base = body
	r.blocks(root)
	return r.doc
}

type prefix struct {
	first, rest []Seg
	used        bool
}

type renderer struct {
	src      []byte
	base     int // offset of the parsed body within src
	nl       []int
	th       *theme.Theme
	width    int
	doc      *Document
	prefixes []*prefix
	pending  bool // a blank line is owed before the next block
	listDep  int
	text     theme.Style // base style for inline text
	slugs    map[string]int
}

func (r *renderer) indexLines() {
	for i, c := range r.src {
		if c == '\n' {
			r.nl = append(r.nl, i)
		}
	}
}

// srcLine converts an absolute byte offset to a 0-based line number.
func (r *renderer) srcLine(off int) int {
	if off < 0 {
		return -1
	}
	return sort.SearchInts(r.nl, off)
}

// seg returns the bytes of a segment of the parsed body.
func (r *renderer) seg(s text.Segment) []byte { return s.Value(r.src[r.base:]) }

func (r *renderer) prefixWidth() int {
	w := 0
	for _, p := range r.prefixes {
		w += segsWidth(p.rest)
	}
	return w
}

func (r *renderer) avail() int { return max(r.width-r.prefixWidth(), 4) }

func (r *renderer) push(first, rest []Seg) *prefix {
	p := &prefix{first: first, rest: rest}
	r.prefixes = append(r.prefixes, p)
	return p
}

func (r *renderer) pop() { r.prefixes = r.prefixes[:len(r.prefixes)-1] }

// emit appends a line made of the active prefixes plus content. src is an
// absolute byte offset used when content carries no source position.
func (r *renderer) emit(content []Seg, src int) {
	var segs []Seg
	for _, p := range r.prefixes {
		if !p.used {
			segs = append(segs, p.first...)
			p.used = true
		} else {
			segs = append(segs, p.rest...)
		}
	}
	for _, s := range content {
		if s.Src >= 0 {
			src = s.Src
			break
		}
	}
	segs = append(segs, content...)
	r.appendLine(segs, r.srcLine(src))
}

func (r *renderer) appendLine(segs []Seg, src int) {
	var b strings.Builder
	idx := len(r.doc.Lines)
	for _, s := range segs {
		b.WriteString(s.Text)
		if s.Link >= 0 {
			l := &r.doc.Links[s.Link]
			if l.Line < 0 {
				l.Line = idx
			}
			l.EndLine = idx
		}
	}
	r.doc.Lines = append(r.doc.Lines, Line{Segs: segs, Plain: b.String(), Src: src})
}

// sep emits an empty line carrying the continuation prefixes (so quote bars
// stay connected) when one is owed.
func (r *renderer) sep() {
	if !r.pending || len(r.doc.Lines) == 0 {
		r.pending = false
		return
	}
	r.pending = false
	var segs []Seg
	for _, p := range r.prefixes {
		if p.used {
			segs = append(segs, p.rest...)
		}
	}
	// Trim trailing whitespace of the prefix so blank lines stay blank.
	for len(segs) > 0 {
		last := &segs[len(segs)-1]
		t := strings.TrimRight(last.Text, " ")
		if t != "" {
			segs[len(segs)-1].Text = t
			break
		}
		segs = segs[:len(segs)-1]
	}
	r.appendLine(segs, -1)
}

func blockStart(n ast.Node) int {
	for ; n != nil; n = n.FirstChild() {
		if n.Type() == ast.TypeBlock && n.Lines().Len() > 0 {
			return n.Lines().At(0).Start
		}
		if t, ok := n.(*ast.Text); ok {
			return t.Segment.Start
		}
	}
	return -1
}

func (r *renderer) abs(off int) int {
	if off < 0 {
		return -1
	}
	return off + r.base
}

func (r *renderer) blocks(parent ast.Node) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		r.block(n)
	}
}

func (r *renderer) block(n ast.Node) {
	switch n := n.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		r.sep()
		r.paragraph(r.inlines(n, r.text), r.abs(blockStart(n)))
	case *ast.Heading:
		r.heading(n)
	case *ast.ThematicBreak:
		r.sep()
		r.emit([]Seg{{Text: strings.Repeat("─", r.avail()), Style: r.th.Rule, Link: -1, Src: -1}}, -1)
	case *ast.FencedCodeBlock:
		r.sep()
		r.codeBlock(n, string(n.Language(r.src[r.base:])))
	case *ast.CodeBlock:
		r.sep()
		r.codeBlock(n, "")
	case *ast.Blockquote:
		r.blockquote(n)
	case *ast.List:
		r.list(n)
	case *ast.HTMLBlock:
		r.htmlBlock(n)
	case *extast.Table:
		r.sep()
		r.table(n)
	case *extast.FootnoteList:
		r.footnotes(n)
	default:
		if n.HasChildren() {
			r.blocks(n)
		}
		return
	}
	r.pending = true
}

func (r *renderer) paragraph(segs []Seg, src int) {
	for _, l := range wrap(segs, r.avail()) {
		r.emit(l, src)
	}
}

func (r *renderer) heading(n *ast.Heading) {
	r.sep()
	lvl := min(max(n.Level, 1), 6)
	st := r.th.Headings[lvl-1]
	segs := r.inlines(n, st)
	plain := plainText(segs)
	src := r.abs(blockStart(n))
	line := len(r.doc.Lines)
	if lvl >= 3 {
		marker := strings.Repeat("#", lvl) + " "
		r.push([]Seg{{Text: marker, Style: theme.Style{Fg: st.Fg, Faint: true}, Link: -1, Src: -1}},
			[]Seg{{Text: strings.Repeat(" ", len(marker)), Link: -1, Src: -1}})
		r.paragraph(segs, src)
		r.pop()
	} else {
		r.paragraph(segs, src)
		ch := "━"
		rst := theme.Style{Fg: st.Fg}
		if lvl == 2 {
			ch, rst = "─", r.th.Rule
		}
		r.emit([]Seg{{Text: strings.Repeat(ch, r.avail()), Style: rst, Link: -1, Src: -1}}, -1)
	}
	slug := r.slug(plain)
	r.doc.Headings = append(r.doc.Headings, Heading{Level: lvl, Text: plain, Slug: slug, Line: line})
	r.doc.Anchors[slug] = line
	if id, ok := n.AttributeString("id"); ok {
		if s, ok := id.([]byte); ok {
			r.doc.Anchors[string(s)] = line
		}
	}
	if lvl == 1 && r.doc.Title == "" {
		r.doc.Title = plain
	}
}

func (r *renderer) slug(s string) string {
	base := Slug(s)
	n := r.slugs[base]
	r.slugs[base] = n + 1
	if n > 0 {
		return base + "-" + strconv.Itoa(n)
	}
	return base
}

// Slug returns the GitHub-style anchor for heading text.
func Slug(s string) string {
	var b strings.Builder
	for _, c := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case c == ' ':
			b.WriteByte('-')
		case c == '-' || c == '_' || isAlnum(c):
			b.WriteRune(c)
		}
	}
	return b.String()
}

func isAlnum(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }

var calloutRe = regexp.MustCompile(`^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*\n?`)

var calloutIcons = map[string]string{
	"NOTE": "ℹ", "TIP": "✦", "IMPORTANT": "❢", "WARNING": "▲", "CAUTION": "✖",
}

func (r *renderer) blockquote(n *ast.Blockquote) {
	r.sep()
	bar := r.th.QuoteBar
	var kind string
	var first *ast.Paragraph
	if p, ok := n.FirstChild().(*ast.Paragraph); ok {
		segs := r.inlines(p, r.text)
		if m := calloutRe.FindStringSubmatch(strings.ToUpper(plainText(segs))); m != nil {
			kind, first = m[1], p
		}
	}
	if kind != "" {
		bar = r.th.Callouts[kind]
	}
	barSeg := []Seg{{Text: "│ ", Style: bar, Link: -1, Src: -1}}
	r.push(barSeg, barSeg)
	saved := r.text
	if kind == "" {
		r.text = r.th.QuoteText
	}
	if kind != "" {
		title := strings.ToUpper(kind[:1]) + strings.ToLower(kind[1:])
		st := bar
		st.Bold = true
		r.emit([]Seg{{Text: calloutIcons[kind] + " " + title, Style: st, Link: -1, Src: -1}}, r.abs(blockStart(n)))
		segs := r.inlines(first, r.text)
		m := calloutRe.FindStringIndex(strings.ToUpper(plainText(segs)))
		segs = dropBytes(segs, m[1])
		if plainText(segs) != "" {
			r.paragraph(segs, r.abs(blockStart(first)))
		}
		r.pending = true
		for c := first.NextSibling(); c != nil; c = c.NextSibling() {
			r.block(c)
		}
	} else {
		r.blocks(n)
	}
	r.text = saved
	r.pop()
}

// dropBytes removes the first n bytes of text from segs.
func dropBytes(segs []Seg, n int) []Seg {
	for len(segs) > 0 && n > 0 {
		if len(segs[0].Text) <= n {
			n -= len(segs[0].Text)
			segs = segs[1:]
			continue
		}
		s := segs[0]
		s.Text = s.Text[n:]
		if s.Src >= 0 {
			s.Src += n
		}
		segs = append([]Seg{s}, segs[1:]...)
		break
	}
	for len(segs) > 0 && strings.TrimLeft(segs[0].Text, " \n") == "" {
		segs = segs[1:]
	}
	return segs
}

var bullets = []string{"•", "◦", "▪", "▫"}

func (r *renderer) list(n *ast.List) {
	r.sep()
	tight := n.IsTight
	r.listDep++
	num := n.Start
	count := n.ChildCount()
	numW := len(strconv.Itoa(num + count - 1))
	first := true
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		if !first && !tight {
			r.pending = true
			r.sep()
		}
		first = false
		var marker string
		mst := r.th.Bullet
		saved := r.text
		if n.IsOrdered() {
			s := strconv.Itoa(num) + "."
			marker = strings.Repeat(" ", max(numW-len(s)+1, 0)) + s
			num++
		} else {
			marker = bullets[(r.listDep-1)%len(bullets)]
		}
		if cb := taskBox(item); cb != nil {
			if cb.IsChecked {
				marker, mst = "☑", r.th.TaskDone
				r.text = r.text.Over(r.th.Faint)
			} else {
				marker, mst = "☐", r.th.TaskTodo
			}
		}
		w := uniseg.StringWidth(marker) + 1
		r.push([]Seg{{Text: marker + " ", Style: mst, Link: -1, Src: -1}},
			[]Seg{{Text: strings.Repeat(" ", w), Link: -1, Src: -1}})
		r.pending = false
		for c := item.FirstChild(); c != nil; c = c.NextSibling() {
			if tight {
				r.pending = false
			}
			r.block(c)
		}
		r.pop()
		r.text = saved
	}
	r.listDep--
}

func taskBox(item ast.Node) *extast.TaskCheckBox {
	if c := item.FirstChild(); c != nil {
		if cb, ok := c.FirstChild().(*extast.TaskCheckBox); ok {
			return cb
		}
	}
	return nil
}

var (
	tagRe     = regexp.MustCompile(`(?s)<[^>]*>`)
	breakRe   = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|h[1-6]|li|tr|summary|details)>`)
	commentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	imgRe     = regexp.MustCompile(`(?i)<img[^>]*?alt="([^"]*)"[^>]*>`)
	summaryRe = regexp.MustCompile(`(?i)<summary[^>]*>`)
)

func (r *renderer) htmlBlock(n *ast.HTMLBlock) {
	var b bytes.Buffer
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		b.Write(r.seg(lines.At(i)))
	}
	if n.HasClosure() {
		b.Write(r.seg(n.ClosureLine))
	}
	s := commentRe.ReplaceAllString(b.String(), "")
	s = imgRe.ReplaceAllString(s, "▣ $1")
	s = summaryRe.ReplaceAllString(s, "▸ ")
	s = breakRe.ReplaceAllString(s, "\n")
	s = tagRe.ReplaceAllString(s, "")
	s = unescapeHTML(s)
	src := r.abs(blockStart(n))
	any := false
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !any {
			r.sep()
			any = true
		}
		r.paragraph([]Seg{{Text: line, Style: r.text.Over(r.th.Subtle), Link: -1, Src: -1}}, src)
	}
	if !any {
		return
	}
	r.pending = true
}

func (r *renderer) footnotes(n *extast.FootnoteList) {
	r.sep()
	r.emit([]Seg{{Text: strings.Repeat("─", min(20, r.avail())), Style: r.th.Rule, Link: -1, Src: -1}}, -1)
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		fn, ok := c.(*extast.Footnote)
		if !ok {
			continue
		}
		r.doc.Anchors["fn-"+strconv.Itoa(fn.Index)] = len(r.doc.Lines)
		label := "[" + strconv.Itoa(fn.Index) + "] "
		r.push([]Seg{{Text: label, Style: r.th.Faint, Link: -1, Src: -1}},
			[]Seg{{Text: strings.Repeat(" ", len(label)), Link: -1, Src: -1}})
		r.pending = false
		r.blocks(fn)
		r.pop()
	}
}

// frontmatter returns the YAML frontmatter body and the offset where the
// Markdown body starts, or end == 0 if there is none.
func frontmatter(src []byte) (string, int) {
	if !bytes.HasPrefix(src, []byte("---\n")) && !bytes.HasPrefix(src, []byte("---\r\n")) {
		return "", 0
	}
	start := bytes.IndexByte(src, '\n') + 1
	for i := start; i < len(src); {
		j := bytes.IndexByte(src[i:], '\n')
		end := len(src)
		if j >= 0 {
			end = i + j
		}
		line := strings.TrimRight(string(src[i:end]), "\r")
		if line == "---" || line == "..." {
			return string(src[start:i]), min(end+1, len(src))
		}
		if j < 0 {
			break
		}
		i = end + 1
	}
	return "", 0
}

func (r *renderer) frontmatter(fm string, _ int) {
	key := r.th.Subtle
	key.Bold = true
	off := 4
	for _, line := range strings.Split(strings.TrimRight(fm, "\n"), "\n") {
		line = strings.TrimRight(line, "\r")
		var segs []Seg
		if k, v, ok := strings.Cut(line, ":"); ok && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "-") {
			segs = []Seg{
				{Text: k, Style: key, Link: -1, Src: off},
				{Text: ":" + v, Style: r.th.Faint, Link: -1, Src: -1},
			}
		} else {
			segs = []Seg{{Text: line, Style: r.th.Faint, Link: -1, Src: off}}
		}
		barSeg := []Seg{{Text: "┊ ", Style: r.th.Rule, Link: -1, Src: -1}}
		r.push(barSeg, barSeg)
		for _, l := range wrap(segs, r.avail()) {
			r.emit(l, off)
		}
		r.pop()
		off += len(line) + 1
	}
	r.pending = true
}

func plainText(segs []Seg) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.Text)
	}
	return b.String()
}
