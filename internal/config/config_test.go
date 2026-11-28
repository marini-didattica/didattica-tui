package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultHighlightsSelectedRow(t *testing.T) {
	if !Default().HighlightSelectedRow {
		t.Fatal("highlight_selected_row should default to true")
	}
}

func TestHighlightSelectedRowCanBeDisabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("highlight_selected_row = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HighlightSelectedRow {
		t.Fatal("highlight_selected_row = false was not respected")
	}
}
