package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/runner"
)

// Run with DIDATTICA_TUI_INTEGRATION=1 to use the sibling materiale checkout.
func TestRealMaterialeView(t *testing.T) {
	if os.Getenv("DIDATTICA_TUI_INTEGRATION") == "" {
		t.Skip("set DIDATTICA_TUI_INTEGRATION=1 to run against ../../../materiale")
	}

	root, err := filepath.Abs("../../../materiale")
	if err != nil {
		t.Fatal(err)
	}
	if err := materiale.ValidateRoot(root); err != nil {
		t.Skip(err)
	}

	state, err := materiale.Load(root, "bun", "typst")
	if err != nil {
		t.Fatal(err)
	}

	m := New(config.Default(), root, nil)
	m.state = state
	m.loaded = true
	m.width = 140
	m.height = 45

	out := m.plainContent()
	if os.Getenv("DIDATTICA_TUI_DUMP") != "" {
		t.Log("\n" + out)
	}
	if !strings.Contains(out, "Corrections") || !strings.Contains(out, "1c /") {
		t.Fatalf("unexpected corrections view:\n%s", out)
	}

	m.mode = ModeTests
	out = m.plainContent()
	if os.Getenv("DIDATTICA_TUI_DUMP") != "" {
		t.Log("\n" + out)
	}
	if !strings.Contains(out, "Tests") || !strings.Contains(out, "sets:") {
		t.Fatalf("unexpected tests view:\n%s", out)
	}

	// 1d/prova-1-recupero has one student with answers but no correction.
	m.leftCursor = m.testIndex("1-prova-1b-recupero")
	m.clampCursors()
	if index := m.attemptIndex("malanotti-stefano", "prova-1b-recupero"); index >= 0 {
		m.rightCursor = index
	}
	out = m.plainContent()
	if os.Getenv("DIDATTICA_TUI_DUMP") != "" {
		t.Log("\n" + out)
	}
	if !strings.Contains(out, "no correction") {
		t.Fatalf("answer-only student not rendered:\n%s", out)
	}
}

// Run with DIDATTICA_TUI_INTEGRATION=1 to compile a real correction and start
// a real typst watch (zathura is replaced by `true`).
func TestOpenCorrectionFlow(t *testing.T) {
	if os.Getenv("DIDATTICA_TUI_INTEGRATION") == "" {
		t.Skip("set DIDATTICA_TUI_INTEGRATION=1 to run against ../../../materiale")
	}

	root, err := filepath.Abs("../../../materiale")
	if err != nil {
		t.Fatal(err)
	}
	if err := materiale.ValidateRoot(root); err != nil {
		t.Skip(err)
	}

	state, err := materiale.Load(root, "bun", "typst")
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Zathura = "true"
	cfg.Editor = "true"
	cfg.CacheDir = ".didattica-tui"
	cfg.RefreshAfterEditor = false

	r := runner.New(cfg, root)
	defer r.Close()

	m := New(cfg, root, r)
	m.state = state
	m.loaded = true
	m.width = 140
	m.height = 45
	m.focus = FocusRight

	cohort := m.selectedCohort()
	if cohort == nil || len(cohort.Students) == 0 || !cohort.Students[0].HasCorrection {
		t.Fatal("expected a correction in the first cohort")
	}

	next, cmd := m.openCorrection()
	m = next.(Model)
	if cmd == nil {
		t.Fatalf("openCorrection returned no command: %s", m.status)
	}

	msg := cmd()
	prepared, ok := msg.(preparedMsg)
	if !ok {
		t.Fatalf("unexpected message %T", msg)
	}
	if prepared.err != nil {
		t.Fatalf("prepare failed: %v", prepared.err)
	}

	next, editorCmd := m.Update(prepared)
	m = next.(Model)
	if editorCmd != nil {
		t.Fatal("compiling should open the in-TUI editor, not an external editor")
	}
	if m.manifest == nil {
		t.Fatalf("expected the in-TUI manifest editor, status = %q", m.status)
	}
	if m.manifest.Kind != manifestCorrectionStudent {
		t.Fatalf("manifest kind = %v, want correction student", m.manifest.Kind)
	}

	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join(root, ".didattica-tui", "entries", "corrections"))
	})
}
