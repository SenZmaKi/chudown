package render

import (
	"strings"

	"github.com/rivo/uniseg"
)

// segsWidth returns the display width of segs.
func segsWidth(segs []Seg) int {
	w := 0
	for _, s := range segs {
		w += uniseg.StringWidth(s.Text)
	}
	return w
}

// wrap greedily wraps segs to width columns. "\n" in segment text forces a
// break; runs of whitespace collapse to a single space.
func wrap(segs []Seg, width int) [][]Seg {
	width = max(width, 1)
	var (
		lines [][]Seg
		cur   []Seg
		curW  int
		word  []Seg
		wordW int
		space *Seg
	)
	breakLine := func() {
		lines = append(lines, cur)
		cur, curW = nil, 0
	}
	flushWord := func() {
		if len(word) == 0 {
			return
		}
		sp := 0
		if space != nil && curW > 0 {
			sp = 1
		}
		if curW > 0 && curW+sp+wordW > width {
			breakLine()
			sp = 0
		}
		if sp == 1 {
			cur = append(cur, Seg{Text: " ", Style: space.Style, Link: space.Link, Src: -1})
			curW++
		}
		if curW+wordW > width {
			for _, chunk := range chunk(word, width-curW, width) {
				if curW > 0 && segsWidth(chunk)+curW > width {
					breakLine()
				}
				cur = append(cur, chunk...)
				curW += segsWidth(chunk)
			}
		} else {
			cur = append(cur, word...)
			curW += wordW
		}
		word, wordW, space = nil, 0, nil
	}
	for _, s := range segs {
		text := s.Text
		off := 0
		for text != "" {
			i := strings.IndexAny(text, " \t\n")
			if i < 0 {
				i = len(text)
			}
			if i > 0 {
				piece := s
				piece.Text = text[:i]
				if s.Src >= 0 {
					piece.Src = s.Src + off
				}
				word = append(word, piece)
				wordW += uniseg.StringWidth(piece.Text)
			}
			if i == len(text) {
				break
			}
			flushWord()
			if text[i] == '\n' {
				breakLine()
				space = nil
			} else if space == nil {
				sp := s
				space = &sp
			}
			text = text[i+1:]
			off += i + 1
		}
	}
	flushWord()
	if cur != nil || len(lines) == 0 {
		lines = append(lines, cur)
	}
	return lines
}

// chunk splits a word that's too wide into pieces: the first at most first
// columns wide, the rest at most width.
func chunk(word []Seg, first, width int) [][]Seg {
	if first <= 0 {
		first = width
	}
	var out [][]Seg
	var cur []Seg
	limit, curW := first, 0
	for _, s := range word {
		var b strings.Builder
		flush := func() {
			if b.Len() > 0 {
				p := s
				p.Text = b.String()
				cur = append(cur, p)
				b.Reset()
			}
		}
		g := uniseg.NewGraphemes(s.Text)
		for g.Next() {
			w := g.Width()
			if curW+w > limit && curW > 0 {
				flush()
				out = append(out, cur)
				cur, curW, limit = nil, 0, width
			}
			b.WriteString(g.Str())
			curW += w
		}
		flush()
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// pad returns segs right-padded with spaces in style of fill to width.
func padSegs(segs []Seg, width int, fill Seg) []Seg {
	if w := segsWidth(segs); w < width {
		fill.Text = strings.Repeat(" ", width-w)
		segs = append(segs, fill)
	}
	return segs
}

// truncSegs cuts segs to at most width columns, ending with tail if cut.
func truncSegs(segs []Seg, width int, tail string) []Seg {
	if segsWidth(segs) <= width {
		return segs
	}
	limit := width - uniseg.StringWidth(tail)
	var out []Seg
	w := 0
	for _, s := range segs {
		var b strings.Builder
		g := uniseg.NewGraphemes(s.Text)
		done := false
		for g.Next() {
			if w+g.Width() > limit {
				done = true
				break
			}
			b.WriteString(g.Str())
			w += g.Width()
		}
		p := s
		p.Text = b.String()
		out = append(out, p)
		if done {
			t := s
			t.Text = tail
			out = append(out, t)
			break
		}
	}
	return out
}
