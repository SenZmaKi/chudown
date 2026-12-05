package render

import (
	"sort"
	"strings"

	"github.com/rivo/uniseg"

	"github.com/SenZmaKi/chudown/internal/theme"
)

// Seg is a run of text with a single style.
type Seg struct {
	Text  string
	Style theme.Style
	Link  int // index into Document.Links, -1 for none
	Src   int // byte offset into the source, -1 if unknown
}

// Line is one rendered terminal line.
type Line struct {
	Segs  []Seg
	Plain string // unstyled text, used for search
	Src   int    // 0-based source line, -1 if unknown
}

// Link is a followable reference.
type Link struct {
	Dest    string
	Text    string
	Line    int // first rendered line, -1 if never rendered
	EndLine int
}

// Heading is a rendered heading.
type Heading struct {
	Level int
	Text  string
	Slug  string
	Line  int
}

// Document is a rendered Markdown file.
type Document struct {
	Lines    []Line
	Links    []Link
	Headings []Heading
	Anchors  map[string]int // slug → line
	Title    string
	Width    int
	theme    *theme.Theme
}

// Highlight restyles bytes [Start, End) of a line's Plain text.
type Highlight struct {
	Start, End int
	Style      theme.Style
}

// ANSI renders line i with the selected link and highlights applied.
func (d *Document) ANSI(i, selLink int, hls []Highlight) string {
	if i < 0 || i >= len(d.Lines) {
		return ""
	}
	var b strings.Builder
	pos := 0
	noColor := d.theme.NoColor
	for _, s := range d.Lines[i].Segs {
		st := s.Style
		if s.Link >= 0 && s.Link == selLink {
			st = st.Over(d.theme.LinkSelected)
		}
		url := ""
		if s.Link >= 0 && isURL(d.Links[s.Link].Dest) {
			url = d.Links[s.Link].Dest
		}
		if url != "" {
			b.WriteString("\x1b]8;;" + url + "\x1b\\")
		}
		start, end := pos, pos+len(s.Text)
		cut := start
		for _, h := range hls {
			if h.End <= cut || h.Start >= end {
				continue
			}
			hs := max(h.Start, cut)
			he := min(h.End, end)
			writeStyled(&b, s.Text[cut-start:hs-start], st, noColor)
			writeStyled(&b, s.Text[hs-start:he-start], st.Over(h.Style), noColor)
			cut = he
		}
		writeStyled(&b, s.Text[cut-start:], st, noColor)
		if url != "" {
			b.WriteString("\x1b]8;;\x1b\\")
		}
		pos = end
	}
	return b.String()
}

func writeStyled(b *strings.Builder, s string, st theme.Style, noColor bool) {
	if s == "" {
		return
	}
	sgr := st.SGR(noColor)
	b.WriteString(sgr)
	b.WriteString(s)
	if sgr != "" {
		b.WriteString(theme.Reset)
	}
}

// LinkAt returns the link at display column col of line i, or -1.
func (d *Document) LinkAt(i, col int) int {
	if i < 0 || i >= len(d.Lines) || col < 0 {
		return -1
	}
	x := 0
	for _, s := range d.Lines[i].Segs {
		w := uniseg.StringWidth(s.Text)
		if col < x+w {
			return s.Link
		}
		x += w
	}
	return -1
}

// LineForSrc returns the first rendered line at or after source line src.
func (d *Document) LineForSrc(src int) int {
	best := -1
	for i, l := range d.Lines {
		if l.Src < 0 {
			continue
		}
		if l.Src >= src {
			if best < 0 {
				return i
			}
			return best
		}
		best = i
	}
	return max(best, 0)
}

// SrcAt returns the source line for rendered line i, searching upwards for
// lines without a mapping.
func (d *Document) SrcAt(i int) int {
	for ; i >= 0 && i < len(d.Lines); i-- {
		if d.Lines[i].Src >= 0 {
			return d.Lines[i].Src
		}
	}
	return 0
}

// HeadingAt returns the index of the last heading at or above line i, or -1.
func (d *Document) HeadingAt(i int) int {
	return sort.Search(len(d.Headings), func(k int) bool { return d.Headings[k].Line > i }) - 1
}

func isURL(s string) bool {
	i := strings.Index(s, ":")
	if i <= 0 {
		return false
	}
	switch strings.ToLower(s[:i]) {
	case "http", "https", "mailto", "ftp":
		return true
	}
	return false
}

// IsURL reports whether dest should be opened externally as a URL.
func IsURL(dest string) bool { return isURL(dest) }
