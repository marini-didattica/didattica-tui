// Package config loads didattica-tui options from the XDG config directory.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// TerminalMode selects how `gt` opens a shell.
const (
	TerminalCurrent = "current"
	TerminalWindow  = "window"
)

// Terminal controls the `gt` shortcut.
type Terminal struct {
	// Mode is "current" (suspend the TUI and run a shell here) or "window"
	// (launch Command with the selected directory as its working directory).
	Mode string `toml:"mode"`
	// Command is the terminal emulator command used in "window" mode.
	Command string `toml:"command"`
}

// Config is the on-disk configuration.
type Config struct {
	Editor               string   `toml:"editor"`
	Shell                string   `toml:"shell"`
	Explorer             string   `toml:"explorer"`
	Typst                string   `toml:"typst"`
	Zathura              string   `toml:"zathura"`
	Bun                  string   `toml:"bun"`
	CacheDir             string   `toml:"cache_dir"`
	RefreshAfterEditor   bool     `toml:"refresh_after_editor"`
	HighlightSelectedRow bool     `toml:"highlight_selected_row"`
	Terminal             Terminal `toml:"terminal"`
}

// DefaultPath returns $XDG_CONFIG_HOME/didattica-tui/config.toml (or the
// platform equivalent from os.UserConfigDir).
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config directory: %w", err)
	}
	return filepath.Join(dir, "didattica-tui", "config.toml"), nil
}

// Default returns the built-in defaults.
func Default() Config {
	return Config{
		Editor:               "nvim",
		Shell:                "",
		Explorer:             "xdg-open",
		Typst:                "typst",
		Zathura:              "zathura",
		Bun:                  "bun",
		CacheDir:             ".didattica-tui",
		RefreshAfterEditor:   true,
		HighlightSelectedRow: true,
		Terminal: Terminal{
			Mode:    TerminalCurrent,
			Command: "",
		},
	}
}

// Load reads path, creating a commented default file when it does not exist.
func Load(path string) (Config, error) {
	cfg := Default()

	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := writeDefault(path); err != nil {
			return cfg, err
		}
	} else if err != nil {
		return cfg, fmt.Errorf("config %s: %w", path, err)
	}

	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return cfg, fmt.Errorf("config %s: %w", path, err)
	}

	cfg.normalize()
	if cfg.Terminal.Mode != TerminalCurrent && cfg.Terminal.Mode != TerminalWindow {
		return cfg, fmt.Errorf(
			"config %s: terminal.mode must be %q or %q",
			path, TerminalCurrent, TerminalWindow,
		)
	}
	return cfg, nil
}

func (c *Config) normalize() {
	c.Editor = strings.TrimSpace(c.Editor)
	if c.Editor == "" {
		c.Editor = firstNonEmpty(os.Getenv("VISUAL"), os.Getenv("EDITOR"), "nvim")
	}

	c.Shell = strings.TrimSpace(c.Shell)
	if c.Shell == "" {
		c.Shell = firstNonEmpty(os.Getenv("SHELL"), "/bin/sh")
	}

	c.Explorer = strings.TrimSpace(c.Explorer)
	if c.Explorer == "" {
		c.Explorer = "xdg-open"
	}

	c.Typst = strings.TrimSpace(c.Typst)
	if c.Typst == "" {
		c.Typst = "typst"
	}

	c.Zathura = strings.TrimSpace(c.Zathura)
	if c.Zathura == "" {
		c.Zathura = "zathura"
	}

	c.Bun = strings.TrimSpace(c.Bun)
	if c.Bun == "" {
		c.Bun = "bun"
	}

	c.CacheDir = strings.TrimSpace(c.CacheDir)
	if c.CacheDir == "" {
		c.CacheDir = ".didattica-tui"
	}

	c.Terminal.Mode = strings.ToLower(strings.TrimSpace(c.Terminal.Mode))
	if c.Terminal.Mode == "" {
		c.Terminal.Mode = TerminalCurrent
	}
	c.Terminal.Command = strings.TrimSpace(c.Terminal.Command)
	if c.Terminal.Command == "" {
		c.Terminal.Command = strings.TrimSpace(os.Getenv("TERMINAL"))
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func writeDefault(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	content := `# didattica-tui configuration
#
# Format: TOML (provisional: the final format will be discussed).
# This file is created automatically on first run.

editor = "nvim"                # $VISUAL/$EDITOR are used only when empty
shell = ""                     # empty -> $SHELL (used by terminal.mode = "current")
explorer = "xdg-open"          # external file manager for gx
typst = "typst"                # executable; use a wrapper for extra args
zathura = "zathura"
bun = "bun"                    # executable; runs materiale/scripts/tui.ts
cache_dir = ".didattica-tui"   # relative to materiale root; keep it inside the root
refresh_after_editor = true    # reload the snapshot after nvim exits
highlight_selected_row = true  # highlight the selected Grades calendar row

[terminal]
# "current": suspend the TUI and open the shell in the current terminal.
# "window":  launch terminal.command with the selected directory as its cwd.
mode = "current"
command = ""                   # e.g. "alacritty", "kitty", "foot"
`

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	return nil
}

// SplitCommand splits a simple command line (no shell quoting).
func SplitCommand(value string) []string {
	return strings.Fields(value)
}
