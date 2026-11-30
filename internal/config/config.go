// Package config reads the TOML config of rook.
package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/nono/rook/internal/loopback"
)

// defaultListen is the address used when the config has no listen key.
const defaultListen = "127.0.0.1:7878"

// Config is the content of the config file.
type Config struct {
	Listen            string   `toml:"listen"`
	ShortcutWorkspace string   `toml:"shortcut_workspace"`
	IgnoreReviewers   []string `toml:"ignore_reviewers"`
	Shortcut          Shortcut `toml:"shortcut"`
}

// Shortcut is the config of the stories page.
type Shortcut struct {
	PriorityField string `toml:"priority_field"`
	Areas         []Area `toml:"areas"`
}

// The sort keys of an area.
const (
	SortPriority = "priority"
	SortState    = "state"
)

// Area is one area of the stories page. See the README for the keys.
type Area struct {
	Name    string   `toml:"name"`
	Query   string   `toml:"query"`
	States  []string `toml:"states"`
	Has     []string `toml:"has"`
	Missing []string `toml:"missing"`
	Sort    []string `toml:"sort"`
}

// DefaultPath gives the path of the config file in the user config directory.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "rook", "config.toml"), nil
}

// Load reads and checks the config file at path.
func Load(path string) (Config, error) {
	var cfg Config
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return Config{}, fmt.Errorf("config %s: unknown keys: %s", path, strings.Join(keys, ", "))
	}
	if cfg.Listen == "" {
		cfg.Listen = defaultListen
	}
	if cfg.Shortcut.PriorityField == "" {
		cfg.Shortcut.PriorityField = "Priority"
	}
	if err := cfg.check(); err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	return cfg, nil
}

func (c Config) check() error {
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("listen %q: %w", c.Listen, err)
	}
	if !loopback.Host(host) {
		return fmt.Errorf("listen %q: the host must be a loopback address", c.Listen)
	}
	return c.Shortcut.check()
}

func (s Shortcut) check() error {
	names := map[string]bool{}
	for i, a := range s.Areas {
		if a.Name == "" {
			return fmt.Errorf("area %d: no name", i+1)
		}
		if a.Query == "" {
			return fmt.Errorf("area %q: no query", a.Name)
		}
		if names[a.Name] {
			return fmt.Errorf("area %q: duplicate name", a.Name)
		}
		names[a.Name] = true
		for _, k := range a.Sort {
			switch k {
			case SortPriority:
			case SortState:
				if len(a.States) == 0 {
					return fmt.Errorf("area %q: sort \"state\" needs states", a.Name)
				}
			default:
				return fmt.Errorf("area %q: unknown sort key %q", a.Name, k)
			}
		}
	}
	return nil
}
