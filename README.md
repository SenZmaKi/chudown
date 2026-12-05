# chudown

A fast, read-first terminal Markdown browser with Vim keys, followable links,
and zero-config project awareness.

```sh
make build && ./bin/chudown          # browse the current git repo
chudown docs/guide.md                # open a file (its repo becomes the project)
chudown ~/notes                      # browse any directory
chudown -r                           # jump straight to recent files
chudown --print README.md | less -R  # render once to stdout
```

- **Inside a git repo** it lists every Markdown file (honouring `.gitignore`) and
  reopens the last file you read there, else the README.
- **Outside a repo** it shows your recent files grouped by project and reopens
  the most recent one.
- Reading positions are remembered per file in `~/.local/state/chudown/history.json`.

## Keys

| Key | Action |
|---|---|
| `j` `k`, `^e` `^y` | scroll a line |
| `^d` `^u`, `^f` `^b`, `space` | half page / page |
| `gg` `G`, `{n}G` | top / bottom / source line n |
| `]]` `[[` | next / previous heading |
| `o`, `gO` | outline (fuzzy) |
| `Tab` `S-Tab` | select next / previous link |
| `Enter`, click | follow link: Markdown opens in place, `#anchor` scrolls, URLs and other files open externally |
| `^o` `H` / `^i` `L` | jump back / forward |
| `/` `n` `N` | search (smart-case), next / previous |
| `f`, `^p` | find a file in the project |
| `R`, `^r` | recent files |
| `t`, `^h`, `^w h/l/w` | focus tree / viewer |
| `^n`, `\` | toggle the tree |
| `e` | edit in `$EDITOR` at the line you're reading |
| `E` | edit in a tmux split; chudown live-reloads on save |
| `y` | copy the selected link (or file path) via OSC 52 |
| `r` | reload |
| `Esc` | clear selection and search |
| `?` | help · `q` quit |

Tree: `j` `k` move, `l`/`Enter` open, `space` preview (keep focus), `h` collapse, `za` toggle.

## Config

`~/.config/chudown/config.toml` (all optional):

```toml
theme = "auto"     # auto | dark | light
max_width = 100    # reading column width
tree_width = 32
show_tree = true
mouse = true       # shift+drag still selects text in most terminals
editor = ""        # overrides $VISUAL / $EDITOR
```

`NO_COLOR` is respected.
