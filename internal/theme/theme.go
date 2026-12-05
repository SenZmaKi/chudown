// Package theme defines chudown's palettes and a minimal ANSI style type.
package theme

import (
	"strconv"
	"strings"
)

// Color is a "#rrggbb" hex color; empty means the terminal default.
type Color string

// Style is a set of SGR attributes.
type Style struct {
	Fg, Bg                                      Color
	Bold, Italic, Underline, Strike, Faint, Rev bool
}

// IsZero reports whether s applies no attributes.
func (s Style) IsZero() bool { return s == Style{} }

// Over returns s with any colors/attributes set in o layered on top.
func (s Style) Over(o Style) Style {
	if o.Fg != "" {
		s.Fg = o.Fg
	}
	if o.Bg != "" {
		s.Bg = o.Bg
	}
	s.Bold = s.Bold || o.Bold
	s.Italic = s.Italic || o.Italic
	s.Underline = s.Underline || o.Underline
	s.Strike = s.Strike || o.Strike
	s.Faint = s.Faint || o.Faint
	s.Rev = s.Rev || o.Rev
	return s
}

// SGR returns the escape sequence that switches to s from a reset state.
// Colors are omitted when noColor is set.
func (s Style) SGR(noColor bool) string {
	if s.IsZero() {
		return ""
	}
	var b strings.Builder
	b.WriteString("\x1b[0")
	attr := func(on bool, code string) {
		if on {
			b.WriteByte(';')
			b.WriteString(code)
		}
	}
	attr(s.Bold, "1")
	attr(s.Faint, "2")
	attr(s.Italic, "3")
	attr(s.Underline, "4")
	attr(s.Rev, "7")
	attr(s.Strike, "9")
	if !noColor {
		writeColor(&b, "38", s.Fg)
		writeColor(&b, "48", s.Bg)
	}
	b.WriteByte('m')
	return b.String()
}

// Reset is the SGR reset sequence.
const Reset = "\x1b[0m"

func writeColor(b *strings.Builder, kind string, c Color) {
	if len(c) != 7 || c[0] != '#' {
		return
	}
	v, err := strconv.ParseUint(string(c[1:]), 16, 32)
	if err != nil {
		return
	}
	b.WriteString(";" + kind + ";2;")
	b.WriteString(strconv.Itoa(int(v >> 16 & 0xff)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(v >> 8 & 0xff)))
	b.WriteByte(';')
	b.WriteString(strconv.Itoa(int(v & 0xff)))
}

// Theme is a named palette plus derived element styles.
type Theme struct {
	Name        string
	Dark        bool
	NoColor     bool
	ChromaStyle string

	Text, Faint, Subtle Style
	Headings            [6]Style
	Rule                Style
	Link, LinkSelected  Style
	Code, CodeBlock     Style // inline code; code block background
	CodeLabel           Style
	QuoteBar, QuoteText Style
	Bullet              Style
	TaskDone, TaskTodo  Style
	TableBorder         Style
	Callouts            map[string]Style
	Search, SearchCur   Style

	StatusBar, StatusAccent, StatusFaint Style
	TreeDir, TreeFile, TreeCurrent       Style
	TreeCursor, TreeHeader               Style
	PaneBorder                           Style
	PopupBorder, PopupTitle, PopupMatch  Style
	PopupCursor                          Style
	Error                                Style
}

type palette struct {
	fg, faint, subtle, surface, surface2, overlay, base Color
	h1, h2, h3, h4, h5, link, code, quote, bullet       Color
	blue, green, mauve, yellow, red, peach, teal        Color
	codeBg                                              Color
	chroma                                              string
}

// Catppuccin Mocha / Latte inspired palettes.
var (
	darkPalette = palette{
		fg: "#cdd6f4", faint: "#6c7086", subtle: "#a6adc8", surface: "#313244", surface2: "#45475a",
		overlay: "#585b70", base: "#1e1e2e",
		h1: "#cba6f7", h2: "#89b4fa", h3: "#94e2d5", h4: "#a6e3a1", h5: "#f9e2af",
		link: "#89dceb", code: "#fab387", quote: "#bac2de", bullet: "#f5c2e7",
		blue: "#89b4fa", green: "#a6e3a1", mauve: "#cba6f7", yellow: "#f9e2af", red: "#f38ba8",
		peach: "#fab387", teal: "#94e2d5", codeBg: "#181825", chroma: "catppuccin-mocha",
	}
	lightPalette = palette{
		fg: "#4c4f69", faint: "#9ca0b0", subtle: "#6c6f85", surface: "#ccd0da", surface2: "#bcc0cc",
		overlay: "#acb0be", base: "#eff1f5",
		h1: "#8839ef", h2: "#1e66f5", h3: "#179299", h4: "#40a02b", h5: "#df8e1d",
		link: "#209fb5", code: "#fe640b", quote: "#5c5f77", bullet: "#ea76cb",
		blue: "#1e66f5", green: "#40a02b", mauve: "#8839ef", yellow: "#df8e1d", red: "#d20f39",
		peach: "#fe640b", teal: "#179299", codeBg: "#e6e9ef", chroma: "catppuccin-latte",
	}
)

// Dark returns the dark theme.
func Dark() *Theme { return build("dark", true, darkPalette) }

// Light returns the light theme.
func Light() *Theme { return build("light", false, lightPalette) }

// ForName returns "light" or "dark" (anything else falls back to dark).
func ForName(name string) *Theme {
	if name == "light" {
		return Light()
	}
	return Dark()
}

func build(name string, dark bool, p palette) *Theme {
	return &Theme{
		Name:        name,
		Dark:        dark,
		ChromaStyle: p.chroma,
		Faint:       Style{Fg: p.faint},
		Subtle:      Style{Fg: p.subtle},
		Headings: [6]Style{
			{Fg: p.h1, Bold: true},
			{Fg: p.h2, Bold: true},
			{Fg: p.h3, Bold: true},
			{Fg: p.h4, Bold: true},
			{Fg: p.h5, Bold: true},
			{Fg: p.subtle, Bold: true},
		},
		Rule:         Style{Fg: p.surface2},
		Link:         Style{Fg: p.link, Underline: true},
		LinkSelected: Style{Fg: p.base, Bg: p.link, Bold: true},
		Code:         Style{Fg: p.code, Bg: p.surface},
		CodeBlock:    Style{Bg: p.codeBg},
		CodeLabel:    Style{Fg: p.faint, Bg: p.codeBg, Italic: true},
		QuoteBar:     Style{Fg: p.overlay},
		QuoteText:    Style{Fg: p.quote, Italic: true},
		Bullet:       Style{Fg: p.bullet},
		TaskDone:     Style{Fg: p.green},
		TaskTodo:     Style{Fg: p.faint},
		TableBorder:  Style{Fg: p.overlay},
		Callouts: map[string]Style{
			"NOTE":      {Fg: p.blue},
			"TIP":       {Fg: p.green},
			"IMPORTANT": {Fg: p.mauve},
			"WARNING":   {Fg: p.yellow},
			"CAUTION":   {Fg: p.red},
		},
		Search:       Style{Fg: p.base, Bg: p.yellow},
		SearchCur:    Style{Fg: p.base, Bg: p.peach, Bold: true},
		StatusBar:    Style{Fg: p.fg, Bg: p.surface},
		StatusAccent: Style{Fg: p.base, Bg: p.mauve, Bold: true},
		StatusFaint:  Style{Fg: p.subtle, Bg: p.surface},
		TreeDir:      Style{Fg: p.blue},
		TreeCurrent:  Style{Fg: p.green, Bold: true},
		TreeCursor:   Style{Bg: p.surface},
		TreeHeader:   Style{Fg: p.mauve, Bold: true},
		PaneBorder:   Style{Fg: p.surface2},
		PopupBorder:  Style{Fg: p.mauve},
		PopupTitle:   Style{Fg: p.mauve, Bold: true},
		PopupMatch:   Style{Fg: p.peach, Bold: true},
		PopupCursor:  Style{Bg: p.surface},
		Error:        Style{Fg: p.red, Bold: true},
	}
}

// Paint wraps s in st (and a trailing reset).
func (t *Theme) Paint(st Style, s string) string {
	sgr := st.SGR(t.NoColor)
	if sgr == "" {
		return s
	}
	return sgr + s + Reset
}
