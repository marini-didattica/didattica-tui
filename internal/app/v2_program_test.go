package app

import (
	"bytes"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"didattica-tui/internal/config"
)

// programModel makes the app's Model usable as a tea.Model without running the
// initial snapshot load (which would shell out to bun/typst).
type programModel struct {
	Model
}

func (m programModel) Init() tea.Cmd { return nil }

func (m programModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.Model.Update(msg)
	m.Model = next.(Model)
	return m, cmd
}

func (m programModel) View() tea.View { return m.Model.View() }

// TestShiftEnterThroughRealProgram drives a real Bubble Tea v2 program with the
// Kitty keyboard sequence a terminal sends for shift+enter. This is the
// regression that motivated the v2 port: v1 could not tell shift+enter from
// enter, so the multiline editor saved instead of inserting a newline.
func TestShiftEnterThroughRealProgram(t *testing.T) {
	editor := newTestCorrectionEditor(t, "prima")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45
	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	if !editor.Editing || !editor.EditMultiline {
		t.Fatal("expected the multiline editor")
	}

	// CSI 13;2u = shift+enter, then "seconda", then ctrl+c to stop the program.
	input := strings.NewReader("\x1b[13;2u" + "seconda" + "\x03")
	program := tea.NewProgram(
		programModel{Model: m},
		tea.WithInput(input),
		tea.WithOutput(io.Discard),
		tea.WithoutRenderer(),
	)
	final, err := program.Run()
	if err != nil {
		t.Fatal(err)
	}

	got := final.(programModel).Model
	if got.manifest == nil {
		t.Fatal("the manifest editor disappeared")
	}
	if !got.manifest.Editing {
		t.Fatal("shift+enter must not commit the value")
	}
	if want := "prima\nseconda"; got.manifest.EditValue != want {
		t.Fatalf("EditValue = %q, want %q", got.manifest.EditValue, want)
	}
}

// TestViewRequestsKeyDisambiguation checks the escape sequences the renderer
// writes: Kitty keyboard push with flags=1 (basic disambiguation) and
// modifyOtherKeys=2. Both are what make shift+enter distinguishable from enter.
func TestViewRequestsKeyDisambiguation(t *testing.T) {
	var out bytes.Buffer
	program := tea.NewProgram(
		programModel{Model: navigationModel()},
		tea.WithInput(strings.NewReader("\x03")),
		tea.WithOutput(&out),
		tea.WithWindowSize(80, 24),
	)
	if _, err := program.Run(); err != nil {
		t.Fatal(err)
	}
	rendered := out.String()
	for _, sequence := range []string{
		"\x1b[>1u",    // Kitty keyboard protocol, basic key disambiguation
		"\x1b[>4;2m",  // xterm modifyOtherKeys=2
		"\x1b[?1049h", // alternate screen
		"\x1b[?1003h", // all-motion mouse tracking for hover
	} {
		if !strings.Contains(rendered, sequence) {
			t.Fatalf("renderer did not emit %q\n%s", sequence, rendered)
		}
	}
}

// Plain enter must still commit a multiline value through a real program.
func TestEnterThroughRealProgramCommits(t *testing.T) {
	editor := newTestCorrectionEditor(t, "prima")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45
	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()

	input := strings.NewReader("\r" + "\x03")
	program := tea.NewProgram(
		programModel{Model: m},
		tea.WithInput(input),
		tea.WithOutput(io.Discard),
		tea.WithoutRenderer(),
	)
	final, err := program.Run()
	if err != nil {
		t.Fatal(err)
	}

	got := final.(programModel).Model
	if got.manifest == nil {
		t.Fatal("the manifest editor disappeared")
	}
	if got.manifest.Editing {
		t.Fatal("enter must commit the multiline value")
	}
	exercises := got.manifest.Data["exercises"].(map[string]any)
	entry := exercises["E1"].(map[string]any)
	if value, _ := entry["comment"].(string); value != "prima" {
		t.Fatalf("comment = %q, want the original value", value)
	}
}
