package render

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SenZmaKi/chudown/internal/theme"
)

var update = flag.Bool("update", false, "update golden files")

func plain(d *Document) string {
	var b strings.Builder
	for _, l := range d.Lines {
		b.WriteString(strings.TrimRight(l.Plain, " "))
		b.WriteByte('\n')
	}
	return b.String()
}

func TestGolden(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.md")
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range []int{40, 80} {
			name := strings.TrimSuffix(f, ".md") + "." + itoa(w) + ".golden"
			got := plain(Render(src, w, theme.Dark()))
			if *update {
				if err := os.WriteFile(name, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(name)
			if err != nil {
				t.Fatalf("%s: %v (run with -update)", name, err)
			}
			if got != string(want) {
				t.Errorf("%s mismatch:\n%s", name, got)
			}
		}
	}
}

func itoa(n int) string {
	if n == 40 {
		return "40"
	}
	return "80"
}

func TestLinksAndAnchors(t *testing.T) {
	src, _ := os.ReadFile("testdata/kitchen.md")
	d := Render(src, 80, theme.Dark())
	dests := map[string]bool{}
	for _, l := range d.Links {
		if l.Line < 0 {
			t.Errorf("link %q never rendered", l.Dest)
		}
		dests[l.Dest] = true
	}
	for _, want := range []string{"./other.md#setup", "https://example.com", "mailto:me@example.com", "wiki:Wiki Page", "#fn-1", "img/logo.png"} {
		if !dests[want] {
			t.Errorf("missing link %q, have %v", want, dests)
		}
	}
	for _, a := range []string{"kitchen-sink", "lists", "lists-1", "code", "fn-1"} {
		if _, ok := d.Anchors[a]; !ok {
			t.Errorf("missing anchor %q", a)
		}
	}
	if l := d.Links[0]; !strings.Contains(d.Lines[l.Line].Plain, "relative link") {
		t.Errorf("link line wrong: %q", d.Lines[l.Line].Plain)
	}
	if d.Lines[d.Anchors["code"]].Src != 27 {
		t.Errorf("code heading src = %d", d.Lines[d.Anchors["code"]].Src)
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Hello World":        "hello-world",
		"What's new? (v2.0)": "whats-new-v20",
		"  Über -- cool ":    "über----cool",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func BenchmarkRenderLarge(b *testing.B) {
	src, _ := os.ReadFile("testdata/kitchen.md")
	big := []byte(strings.Repeat(string(src[strings.Index(string(src), "# Kitchen"):]), 180)) // ~10k lines
	b.ResetTimer()
	for range b.N {
		Render(big, 100, theme.Dark())
	}
}
