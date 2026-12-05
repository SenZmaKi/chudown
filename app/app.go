// Package app is chudown's embeddable entrypoint.
package app

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"

	"github.com/SenZmaKi/chudown/internal/config"
	"github.com/SenZmaKi/chudown/internal/history"
	"github.com/SenZmaKi/chudown/internal/render"
	"github.com/SenZmaKi/chudown/internal/theme"
	"github.com/SenZmaKi/chudown/internal/ui"
)

// Version is set at build time via -ldflags.
var Version = "dev"

const usage = `chudown — a terminal Markdown browser

Usage:
  chudown [flags] [path]

  path is a Markdown file or a directory (default: current directory).
  Inside a git repo the whole repo is browsed; elsewhere chudown reopens
  your most recently viewed file.

Flags:
`

// Run parses args, runs chudown and returns an exit code.
func Run(args []string) int {
	fs := flag.NewFlagSet("chudown", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), usage)
		fs.PrintDefaults()
	}
	version := fs.Bool("version", false, "print version and exit")
	recents := fs.Bool("r", false, "start in the recent files picker")
	print := fs.Bool("print", false, "render the file to stdout and exit")
	width := fs.Int("width", 0, "render width for --print (default: terminal width, max 100)")
	themeName := fs.String("theme", "", "color theme: auto, dark or light")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *version {
		fmt.Println("chudown", Version)
		return 0
	}

	cfg, err := config.Load(config.Path())
	if err != nil {
		fmt.Fprintln(os.Stderr, "chudown: config:", err)
	}
	if *themeName != "" {
		cfg.Theme = *themeName
	}
	path := "."
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}

	if *print {
		return printFile(path, *width, cfg)
	}

	m := ui.New(ui.Options{
		Path:     path,
		Explicit: fs.NArg() > 0,
		Recents:  *recents,
		Config:   cfg,
		History:  history.Load(history.DefaultPath()),
	})
	if _, err := tea.NewProgram(m).Run(); err != nil {
		return fail(os.Stderr, err)
	}
	return 0
}

func printFile(path string, width int, cfg config.Config) int {
	var src []byte
	var err error
	if path == "-" {
		src, err = io.ReadAll(os.Stdin)
	} else {
		src, err = os.ReadFile(path)
	}
	if err != nil {
		return fail(os.Stderr, err)
	}
	if width <= 0 {
		width = 80
		if w, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && w > 0 {
			width = min(w, cfg.MaxWidth)
		}
	}
	th := theme.ForName(printTheme(cfg.Theme))
	_, th.NoColor = os.LookupEnv("NO_COLOR")
	doc := render.Render(src, width, th)
	out := bufio.NewWriter(colorprofile.NewWriter(os.Stdout, os.Environ()))
	for i := range doc.Lines {
		fmt.Fprintln(out, strings.TrimRight(doc.ANSI(i, -1, nil), " "))
	}
	if err := out.Flush(); err != nil {
		return fail(os.Stderr, err)
	}
	return 0
}

// printTheme resolves "auto" without querying the terminal, using COLORFGBG.
func printTheme(name string) string {
	if name == "dark" || name == "light" {
		return name
	}
	if v := os.Getenv("COLORFGBG"); v != "" {
		parts := strings.Split(v, ";")
		switch parts[len(parts)-1] {
		case "7", "15":
			return "light"
		}
	}
	return "dark"
}

func fail(w io.Writer, err error) int {
	fmt.Fprintln(w, "chudown:", err)
	return 1
}
