package app

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/runner"
)

func key(value string) tea.KeyMsg {
	switch value {
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(value)}
	}
}

func navigationModel() Model {
	state := sampleState()
	state.Cohorts[0].TestName = strptr("2-prova-1")
	state.Tests = append(state.Tests, materiale.Test{
		Name:          "2-prova-1",
		Valid:         true,
		Sets:          []materiale.Set{{Name: "default", MaxPoints: 110, LaudeThreshold: 100}, {Name: "bes", MaxPoints: 110, LaudeThreshold: 100}},
		StudentsCount: 1,
		ClassCount:    1,
	})
	m := New(config.Default(), "/tmp/materiale", runner.New(config.Default(), "/tmp/materiale"))
	m.state = state
	m.loaded = true
	m.width = 140
	m.height = 45
	return m
}

func update(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}

func TestEnterFocusesRightPane(t *testing.T) {
	m := navigationModel()
	if m.focus != FocusLeft {
		t.Fatal("expected left focus")
	}
	m = update(m, key("enter"))
	if m.focus != FocusRight {
		t.Fatalf("focus = %v, want right", m.focus)
	}
}

func TestLeftGoToTestsUsesManifestTest(t *testing.T) {
	m := navigationModel()
	m = update(m, key("t"))
	if m.mode != ModeTests {
		t.Fatalf("mode = %v, want tests", m.mode)
	}
	if got := m.selectedTest(); got == nil || got.Name != "2-prova-1" {
		t.Fatalf("selected test = %+v, want 2-prova-1", got)
	}
}

func TestRightGoToTestsUsesEffectiveTest(t *testing.T) {
	m := navigationModel()
	m.focus = FocusRight
	m = update(m, key("t"))
	if m.mode != ModeTests {
		t.Fatalf("mode = %v, want tests", m.mode)
	}
	if got := m.selectedTest(); got == nil || got.Name != "2-prova-1-recupero" {
		t.Fatalf("selected test = %+v, want override test", got)
	}
	if m.focus != FocusRight {
		t.Fatalf("focus = %v, want right", m.focus)
	}
	if got := m.selectedAttempt(); got == nil || got.Slug != "mezzena-nicolò" {
		t.Fatalf("selected attempt = %+v, want mezzena", got)
	}
}

func TestGPrefixDoesNotTriggerGoToTests(t *testing.T) {
	m := navigationModel()
	m = update(m, key("g"))
	if !m.pendingG {
		t.Fatal("expected pending g")
	}
	next, cmd := m.Update(key("t"))
	m = next.(Model)
	if m.pendingG {
		t.Fatal("pending g should reset")
	}
	if m.mode != ModeCorrections {
		t.Fatalf("mode = %v, gt must not switch to tests", m.mode)
	}
	if cmd == nil {
		t.Fatal("expected a shell command")
	}
}

func TestCompileTestOpensSetPicker(t *testing.T) {
	m := navigationModel()
	m.mode = ModeTests
	m.focus = FocusLeft
	m.leftCursor = m.testIndex("2-prova-1")
	m = update(m, key("c"))
	if m.picker == nil {
		t.Fatal("expected a set picker")
	}
	if len(m.picker.Items) != 2 {
		t.Fatalf("picker items = %d, want 2", len(m.picker.Items))
	}
	if !strings.Contains(m.picker.Title, "2-prova-1") {
		t.Fatalf("picker title = %q", m.picker.Title)
	}
}

func TestHelpOverlayOpensAndCloses(t *testing.T) {
	m := navigationModel()
	m = update(m, key("?"))
	if m.overlay == nil {
		t.Fatal("expected help overlay")
	}
	m = update(m, key("esc"))
	if m.overlay != nil {
		t.Fatal("escape should close the overlay")
	}
}

func TestAnswerOnlyStudentCannotOpenCorrection(t *testing.T) {
	m := navigationModel()
	m.focus = FocusRight
	m.rightCursor = 1 // answer-only student
	m = update(m, key("enter"))
	if !strings.Contains(m.status, "no correction") {
		t.Fatalf("status = %q", m.status)
	}
}
