# chudown — implementation plan

A fast, read-first terminal Markdown browser with Vim navigation, real links, and
zero-config project awareness. Editing is delegated to `$EDITOR`.

## Goals / non-goals

**Goals**
- Rendering that actually looks good: headings, lists, task lists, tables, code
  (syntax highlighted), blockquotes/callouts, footnotes, frontmatter.
- Links are first-class: jump between them, follow them, go back/forward.
- Open in a git repo → browse that repo's Markdown. Outside a repo → reopen the
  most recent file.
- Cheap to leave open: target < 25 MB RSS, < 50 ms to first paint on a repo with
  ~1k Markdown files, ~0% CPU when idle.
- Embeddable: the app is a library with a `Run(args)` entrypoint so it can later
  become a subcommand of your CLI.

**Non-goals**
- Editing inside chudown. `e` hands off to `$EDITOR` at the current line.
- Scanning the whole home directory.
- Plugins, sync, web export.

## Stack

| Concern | Choice |
|---|---|
| Language | Go (single static binary) |
| TUI runtime | `charm.land/bubbletea/v2` |
| Styling / layout | `charm.land/lipgloss/v2` |
| Markdown parse | `github.com/yuin/goldmark` + GFM, footnote, frontmatter (`go.abhg.dev/goldmark/frontmatter`) extensions |
| Rendering | **Custom renderer** over goldmark's AST (not Glamour) |
| Syntax highlighting | `github.com/alecthomas/chroma/v2` |
| Text width / wrapping | `github.com/rivo/uniseg` (grapheme-aware widths, CJK, emoji) |
| Fuzzy finder | `github.com/sahilm/fuzzy` |
| File watching | `github.com/fsnotify/fsnotify` |
| Config | TOML via `github.com/BurntSushi/toml` (later milestone) |

## Package layout

```
chudown/
  cmd/chudown/main.go        # thin: os.Exit(app.Run(os.Args[1:]))
  app/                       # public: Run(args) int, Options — embeddable entrypoint
  internal/
    project/                 # root detection + Markdown file discovery
    render/                  # AST → Document (styled lines + metadata)
    ui/                      # Bubble Tea models: root, tree, viewer, outline, finder, search, help
    history/                 # recents, per-file scroll position, jumplist persistence
    watch/                   # fsnotify wrapper → tea.Msg
    open/                    # open URL / external file (open, xdg-open), exec $EDITOR
    theme/                   # palettes, dark/light detection
  testdata/                  # Markdown fixtures + golden renders
```

## Core design

### 1. Project detection (`internal/project`)
- Walk up from the start path looking for `.git` (dir or file, so worktrees and
  submodules work). The first hit is the project root. No `git` subprocess needed.
- File discovery inside a repo: run `git ls-files -co --exclude-standard -- '*.md' '*.markdown' '*.mdx'`.
  One fast call with correct `.gitignore` semantics. Fallback when `git` isn't
  available: `filepath.WalkDir` that skips `.git`, `node_modules`, `vendor`,
  `dist`, `build`, and dot-directories.
- Run discovery async (`tea.Cmd`): the viewer paints the initial file
  immediately and the tree fills in when discovery finishes.
- Launch modes:
  - `chudown` in a repo → tree of that repo; open `README.md`, or the last file
    viewed in this repo if there is one.
  - `chudown` outside a repo → open the most recent file from history; the
    sidebar shows recent files grouped by project.
  - `chudown <dir>` → that dir's repo root if it's in one, otherwise the dir itself.
  - `chudown <file.md>` → open the file; the tree is its repo, if any.

### 2. Renderer (`internal/render`) — the heart of it
Input: source bytes + width + theme. Output:

```go
type Document struct {
    Lines    []Line      // pre-wrapped, pre-styled; View() just slices this
    Links    []Link      // {Line, ColStart, ColEnd, Dest, Kind(Local|Anchor|URL)}
    Headings []Heading   // {Level, Text, Slug, Line}
    SrcLine  []int       // rendered line → source line (for `e` and reload anchoring)
}
type Line struct {
    Text  string         // ANSI-styled, exactly width cells
    Plain string         // unstyled, for search
}
```

- Walk the goldmark AST and emit styled spans into a line builder that wraps by
  display width (uniseg), carrying indentation/prefixes for lists, quotes, and
  nested blocks.
- Every link span records its screen position as it's emitted. This is why we
  aren't using Glamour.
- Source line mapping comes from node `Lines()` segments (byte offset → line
  number via a precomputed newline index).
- Elements:
  - Headings: H1/H2 with an underline rule, distinct colors per level, GitHub-style slugs for anchors.
  - Lists, ordered lists, task lists (`☐`/`☑`).
  - Code blocks: Chroma highlighting, a background box, and a language label. Long lines are clipped with `…`, not wrapped, with optional horizontal scroll later.
  - Tables: column widths computed to fit; cells wrap when too wide; box-drawing borders.
  - Blockquotes, and GitHub callouts (`> [!NOTE]`, `[!WARNING]`, …) with an icon and color.
  - Footnotes: the reference becomes a link that jumps to the footnote definition.
  - Frontmatter: a dim key/value block at the top, collapsible.
  - Images: `🖼 alt text` as a followable link (actual inline images via the kitty/iTerm protocol are a stretch goal).
  - HTML: strip tags but keep the text; `<br>` becomes a newline; `<details>` renders its summary.
  - Wikilinks `[[note]]`: resolved against the project's file list (cheap, and makes Obsidian vaults work).
- Caching: re-render only when (mtime, width, theme) changes. Typical files
  render in a few ms; a 10k-line file should stay under 100 ms.

### 3. UI (`internal/ui`)
Root model with a focus state machine: `tree | viewer | finder | search | outline | help`.

```
┌ chudown ─ ~/Dev/foo (main) ─────────────────────────────────┐
│ ▾ docs/            │ # Architecture                          │
│   ▸ adr/           │                                         │
│   architecture.md ●│ The system is split into **three**     │
│   setup.md         │ services: [api](./api.md), …           │
│ README.md          │                                         │
│                    │ ```go                                   │
│                    │ func main() { … }                      │
├────────────────────┴─────────────────────────────────────────┤
│ docs/architecture.md   §Overview   42%   [2/7 links]   ? help │
└──────────────────────────────────────────────────────────────┘
```
- The viewer holds a `Document` plus a scroll offset. `View()` slices only the
  visible lines, so the cost doesn't grow with file size.
- The tree sidebar can be toggled (`<C-n>` / `\`); it auto-hides on narrow
  terminals (< 80 columns).
- The status line shows the file, the current section (nearest heading above
  the viewport), scroll %, and the selected link.

### 4. Keybindings (Vim-first)

| Key | Action |
|---|---|
| `j`/`k`, `<C-e>`/`<C-y>` | line down/up |
| `<C-d>`/`<C-u>`, `<C-f>`/`<C-b>`, `space` | half / full page |
| `gg` / `G`, `{count}G` | top / bottom / line |
| `]]` / `[[` | next / prev heading |
| `Tab` / `S-Tab` | next / prev link (scrolls into view, highlights) |
| `Enter` | follow link (local md → open in-app; `#anchor` → scroll; URL → browser; other file → system opener) |
| `<C-o>` / `<C-i>` | jumplist back / forward (across files and anchors) |
| `/`, `?`, `n`, `N` | search rendered text, highlight matches |
| `gO` / `o` | outline popup of headings (fuzzy-filterable) |
| `<C-p>` / `f` | fuzzy-find files in the project |
| `<C-r>` / `R` | recent files |
| `<C-n>` or `\` | toggle tree; `<C-w>h/l` or `<C-h>/<C-l>` switch focus |
| tree: `j/k`, `l`/`Enter` open/expand, `h` collapse, `za` toggle | |
| `e` | open `$EDITOR +<srcline> file` (suspend via `tea.ExecProcess`, resume on exit) |
| `E` | inside tmux: open the editor in a split pane (`tmux split-window`); chudown stays live |
| `y` | yank: link under cursor URL / file path (OSC 52, so it works over SSH) |
| `r` | reload; also automatic via fsnotify |
| `?` | help overlay · `q` quit |

`{count}` prefixes work for motions (`5j`, `3]]`). A small key-sequence parser
handles `gg`, `gO`, `]]`, and `<C-w>`.

### 5. Editing handoff
- `e` → `tea.ExecProcess(exec.Command($EDITOR, "+N", path))`, where N comes from
  `SrcLine` at the top of the viewport (or the selected link/heading). On
  return, re-render and restore position.
- `$VISUAL` → `$EDITOR` → `nvim` → `vi` fallback chain.
- fsnotify watches the open file (and the tree root for added/removed `.md`
  files, debounced 100 ms). With nvim in a tmux split, every `:w` re-renders
  chudown, which makes it a live preview.
- On reload, keep the reader's place by anchoring to the source line, not the
  rendered line, so edits above the viewport don't make the view jump.

### 6. History (`internal/history`)
- File: `$XDG_STATE_HOME/chudown/history.json` (default `~/.local/state/chudown/`).
- Stores: recent files (path, project root, last opened, scroll source-line),
  capped at ~500 entries; per-project last file.
- Written atomically (temp file + rename) on file switch and on quit. Never on
  every keypress.

### 7. Theme
- Auto-detect dark/light from the terminal background (lipgloss); `--theme` flag
  and config override.
- Two built-in palettes tuned by hand. Chroma style chosen to match the theme.
- Respect `NO_COLOR`.

### 8. CLI surface
```
chudown [path]          # file or dir; default: cwd
chudown -r              # open recents picker immediately
chudown --print file.md # render to stdout once and exit (pipe-friendly, `less -R`)
chudown --version
```
`--print` comes nearly for free from the renderer and is useful for scripting and
for golden tests.

## Milestones

**M0 — Skeleton (½ day)**
`go mod init`, `cmd/` + `app.Run`, Bubble Tea program in alt-screen, quit on `q`.
Makefile: `build`, `test`, `fmt` (gofumpt), `lint` (golangci-lint).

**M1 — Renderer + viewer (core, biggest chunk)**
Custom renderer for all block and inline elements, wrapping, Chroma, tables,
callouts. Viewer with scrolling, Vim motions, and mouse-wheel scrolling. `--print` mode. Golden tests
over `testdata/*.md` at widths 40/80/120.
*Exit criteria: renders this PLAN.md and a few real-world READMEs well.*

**M2 — Projects + tree**
Root detection, `git ls-files` discovery with walk fallback, tree sidebar with
expand/collapse, focus switching, launch modes.

**M3 — Links + navigation**
Link selection/following, anchors, jumplist, `]]`/`[[`, outline popup,
footnotes, wikilinks, external opener, `y` yank.

**M4 — Search + finder + history**
In-document search with highlighting, fuzzy file finder, recents picker,
history persistence, launch-outside-repo behavior, scroll restore.

**M5 — Editing handoff + live reload**
`e` via ExecProcess at the right line, `E` tmux split, fsnotify reload with
source-line anchoring.

**M6 — Polish**
Config file (keymap overrides, theme, sidebar width), help overlay,
narrow-terminal layout, mouse clicks on links/tree, memory/perf pass
(`pprof`, check RSS against the 25 MB target), `goreleaser` + Homebrew tap.

**Stretch**
Inline images (kitty/iTerm graphics), Mermaid as ASCII, cross-file
search (ripgrep-style) across the project, a backlinks panel.

## Testing
- Renderer: golden files (`testdata/*.golden`, updated with `-update`), plain-text
  variants so diffs are readable, plus assertions on link/heading positions.
- Project detection: temp dirs with fake `.git`, worktree `.git` files, nested repos.
- UI: `teatest` for key sequences → expected state (scroll offset, focused link, open file).
- Benchmarks: render a 10k-line fixture; discovery on a generated 5k-file tree.

## Decisions
1. **Wikilinks** `[[note]]` / `[[note#heading]]` / `[[note|alias]]` ship in M3, resolved against the project file list.
2. **Module path**: `github.com/SenZmaKi/chudown`, standalone repo. Local git only for now; no GitHub remote or push yet.
3. **Mouse**: on by default (wheel scroll, click links and tree items). Shift+drag still does native text selection in most terminals; `mouse = false` in config disables it.

## Implementation notes (deviations from the plan above)
- `?` opens help; there is no backward search (`/` then `N` covers it).
- `<C-i>` is indistinguishable from `Tab` in most terminals, so `L` is the reliable "jump forward"; `H`/`<C-o>` go back.
- Outside a repo with no args, chudown uses recents mode. If there's no history yet it walks the current directory, unless that's `$HOME` or `/`.
- Frontmatter renders as a dim key/value block. It isn't collapsible yet.
- Keymap overrides in config are not implemented; the config covers theme, widths, tree, mouse and editor.
- Measured: ~22 MB RSS on a small repo; rendering a ~10k-line document takes ~29 ms.

