package ui

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/SenZmaKi/chudown/internal/history"
)

type node struct {
	name     string
	path     string // absolute; empty for virtual group nodes
	dir      bool
	open     bool
	depth    int
	parent   *node
	children []*node
}

type tree struct {
	title  string
	root   *node
	flat   []*node
	cursor int
	scroll int
}

// newTree builds a tree from slash-separated paths relative to base.
func newTree(title, base string, rels []string, expandAll bool) *tree {
	root := &node{dir: true, open: true, depth: -1}
	dirs := map[string]*node{"": root}
	var ensure func(rel string) *node
	ensure = func(rel string) *node {
		if n, ok := dirs[rel]; ok {
			return n
		}
		parentRel := ""
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			parentRel = rel[:i]
		}
		p := ensure(parentRel)
		n := &node{name: filepath.Base(rel), path: filepath.Join(base, rel), dir: true, open: expandAll, parent: p}
		p.children = append(p.children, n)
		dirs[rel] = n
		return n
	}
	for _, rel := range rels {
		dir := ""
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			dir = rel[:i]
		}
		p := ensure(dir)
		p.children = append(p.children, &node{name: filepath.Base(rel), path: filepath.Join(base, filepath.FromSlash(rel)), parent: p})
	}
	sortTree(root, 0)
	t := &tree{title: title, root: root}
	t.flatten()
	return t
}

// recentTree groups history entries by project root.
func recentTree(title string, entries []history.Entry) *tree {
	root := &node{dir: true, open: true, depth: -1}
	groups := map[string]*node{}
	for _, e := range entries {
		gk := e.Root
		if gk == "" {
			gk = filepath.Dir(e.Path)
		}
		g, ok := groups[gk]
		if !ok {
			g = &node{name: filepath.Base(gk), dir: true, open: true, parent: root}
			groups[gk] = g
			root.children = append(root.children, g)
		}
		rel, err := filepath.Rel(gk, e.Path)
		if err != nil {
			rel = filepath.Base(e.Path)
		}
		g.children = append(g.children, &node{name: rel, path: e.Path, parent: g})
	}
	setDepth(root, 0)
	t := &tree{title: title, root: root}
	t.flatten()
	return t
}

func setDepth(n *node, d int) {
	for _, c := range n.children {
		c.depth = d
		setDepth(c, d+1)
	}
}

func sortTree(n *node, depth int) {
	sort.SliceStable(n.children, func(i, j int) bool {
		a, b := n.children[i], n.children[j]
		if a.dir != b.dir {
			return a.dir
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
	for _, c := range n.children {
		c.depth = depth
		sortTree(c, depth+1)
	}
}

func (t *tree) flatten() {
	t.flat = t.flat[:0]
	var walk func(n *node)
	walk = func(n *node) {
		for _, c := range n.children {
			t.flat = append(t.flat, c)
			if c.dir && c.open {
				walk(c)
			}
		}
	}
	walk(t.root)
	t.cursor = min(max(t.cursor, 0), max(len(t.flat)-1, 0))
}

func (t *tree) current() *node {
	if t == nil || t.cursor >= len(t.flat) {
		return nil
	}
	return t.flat[t.cursor]
}

func (t *tree) find(path string) *node {
	var found *node
	var walk func(n *node)
	walk = func(n *node) {
		for _, c := range n.children {
			if found != nil {
				return
			}
			if !c.dir && c.path == path {
				found = c
				return
			}
			walk(c)
		}
	}
	walk(t.root)
	return found
}

// reveal expands the ancestors of path and moves the cursor onto it.
func (t *tree) reveal(path string) {
	if t == nil {
		return
	}
	n := t.find(path)
	if n == nil {
		return
	}
	for p := n.parent; p != nil; p = p.parent {
		p.open = true
	}
	t.flatten()
	for i, f := range t.flat {
		if f == n {
			t.cursor = i
		}
	}
}

func (t *tree) move(d int) {
	t.cursor = min(max(t.cursor+d, 0), max(len(t.flat)-1, 0))
}

func (t *tree) toggle(n *node) {
	n.open = !n.open
	t.flatten()
}

// collapse closes the node's directory or jumps to its parent.
func (t *tree) collapse() {
	n := t.current()
	if n == nil {
		return
	}
	if n.dir && n.open {
		t.toggle(n)
		return
	}
	if n.parent != nil && n.parent != t.root {
		for i, f := range t.flat {
			if f == n.parent {
				t.cursor = i
			}
		}
	}
}

// clampScroll keeps the cursor within a window of h rows.
func (t *tree) clampScroll(h int) {
	if h <= 0 {
		return
	}
	if t.cursor < t.scroll {
		t.scroll = t.cursor
	}
	if t.cursor >= t.scroll+h {
		t.scroll = t.cursor - h + 1
	}
	t.scroll = min(max(t.scroll, 0), max(len(t.flat)-h, 0))
}
