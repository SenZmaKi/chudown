// Package config loads ~/.config/chudown/config.toml.
package config

import (
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config is the user configuration.
type Config struct {
	Theme     string `toml:"theme"`      // auto | dark | light
	MaxWidth  int    `toml:"max_width"`  // reading column width
	TreeWidth int    `toml:"tree_width"` // sidebar width
	ShowTree  bool   `toml:"show_tree"`
	Mouse     bool   `toml:"mouse"`
	Editor    string `toml:"editor"` // overrides $VISUAL / $EDITOR
}

// Default returns the built-in defaults.
func Default() Config {
	return Config{Theme: "auto", MaxWidth: 100, TreeWidth: 32, ShowTree: true, Mouse: true}
}

// Path returns the config file location.
func Path() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "chudown", "config.toml")
}

// Load reads the config at path over the defaults. A missing file is not an error.
func Load(path string) (Config, error) {
	c := Default()
	if _, err := os.Stat(path); err != nil {
		return c, nil
	}
	_, err := toml.DecodeFile(path, &c)
	if c.MaxWidth < 20 {
		c.MaxWidth = 20
	}
	if c.TreeWidth < 12 {
		c.TreeWidth = 12
	}
	return c, err
}
