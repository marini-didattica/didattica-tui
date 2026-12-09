package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/ui"
)

func strptr(value string) *string   { return &value }
func f64ptr(value float64) *float64 { return &value }
func boolptr(value bool) *bool      { return &value }

func sampleState() materiale.State {
	student := materiale.Student{
		Slug:           "mezzena-nicolò",
		DisplayName:    "Mezzena Nicolò",
		Class:          "2c",
		Cohort:         "prova-1",
		HasCorrection:  true,
		HasAnswers:     true,
		Valid:          true,
		EffectiveTest:  strptr("2-prova-1-recupero"),
		TestOverride:   true,
		Set:            strptr("default"),
		Total:          f64ptr(40),
		MaxPoints:      f64ptr(110),
		Grade:          f64ptr(5.545),
		GradeConverted: f64ptr(5.545),
		GradeMax:       f64ptr(10),
		Lode:           boolptr(false),
		Annotation:     strptr("Da recuperare oralmente"),
		CountInStats:   true,
		Overrides: []materiale.Override{{
			Field:           "test",
			ManifestValue:   "2-prova-1",
			CorrectionValue: "2-prova-1-recupero",
		}},
	}
	answerOnly := materiale.Student{
		Slug:        "answer-only",
		DisplayName: "Answer Only",
		Class:       "2c",
		Cohort:      "prova-1",
		HasAnswers:  true,
		Valid:       true,
	}

	return materiale.State{
		Version: 1,
		Root:    "/tmp/materiale",
		Cohorts: []materiale.Cohort{{
			Class:           "2c",
			Name:            "prova-1",
			Dir:             "/tmp/materiale/content/raw/private/admin/corrections/2c/prova-1",
			Valid:           true,
			Manifest:        &materiale.Manifest{Test: strptr("2-prova-1"), Date: strptr("2026-10-29"), Publish: true},
			AnswerCount:     20,
			CorrectionCount: 1,
			ClassSize:       20,
			Students:        []materiale.Student{student, answerOnly},
		}},
		Tests: []materiale.Test{{
			Name:          "2-prova-1-recupero",
			Valid:         true,
			Sets:          []materiale.Set{{Name: "default", MaxPoints: 110, LaudeThreshold: 110, GradeMin: 3, GradeMax: 10, ExerciseCount: 5}},
			StudentsCount: 1,
			ClassCount:    1,
			Attempts: []materiale.Attempt{{
				Class:          "2c",
				Cohort:         "prova-1",
				Slug:           "mezzena-nicolò",
				DisplayName:    "Mezzena Nicolò",
				HasCorrection:  true,
				Set:            strptr("default"),
				Total:          f64ptr(40),
				MaxPoints:      f64ptr(110),
				Grade:          f64ptr(5.545),
				GradeConverted: f64ptr(5.545),
				GradeMax:       f64ptr(10),
				Published:      true,
				CountInStats:   true,
				Valid:          true,
				Via:            "override",
				TestOverride:   true,
				Annotation:     strptr("Da recuperare oralmente"),
				Overrides: []materiale.Override{{
					Field:           "test",
					ManifestValue:   "2-prova-1",
					CorrectionValue: "2-prova-1-recupero",
				}},
			}},
		}},
	}
}

func TestCorrectionsViewRenders(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 120
	m.height = 40

	out := m.plainContent()
	for _, expected := range []string{
		"Corrections", "2c / prova-1", "publish on", "Mezzena Nicolò",
		"SENZA CORREZIONE", "2-prova-1-recupero", "override", "voto 5.5/10",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("view does not contain %q\n%s", expected, out)
		}
	}
}

func TestTestsViewRenders(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 120
	m.height = 40
	m.mode = ModeTests
	m.focus = FocusLeft

	out := m.plainContent()
	for _, expected := range []string{
		"Tests", "2-prova-1-recupero", "sets: default", "max 110",
		"lode 110", "Students · 2-prova-1-recupero", "voto 5.5/10",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("view does not contain %q\n%s", expected, out)
		}
	}
}

func TestViewSurvivesCommonSizes(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 14}, {200, 60}} {
		m := New(config.Default(), "/tmp/materiale", nil)
		m.state = sampleState()
		m.loaded = true
		m.width = size[0]
		m.height = size[1]
		out := m.plainContent()
		if strings.TrimSpace(out) == "" {
			t.Fatalf("empty view at %dx%d", size[0], size[1])
		}
	}
}

func TestHelpOverlayRenders(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 120
	m.height = 40
	m.mode = ModeTests
	m.focus = FocusRight
	m.overlay = m.helpOverlay()

	out := m.plainContent()
	for _, expected := range []string{"Keybindings", "Tests · right  (current)", "Global", "compile/watch"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("overlay does not contain %q\n%s", expected, out)
		}
	}
}

// The move to Bubble Tea v2 put the alternate screen and mouse configuration
// on the view instead of the program options. Keep them wired up.
func TestModalOverlayUsesPanelBackground(t *testing.T) {
	m := navigationModel()
	m.overlay = &Overlay{Title: "Find", Lines: []string{"hello"}}
	modal := m.renderModal(80, 20)
	if !strings.Contains(modal, "\x1b[48") {
		t.Fatalf("modal overlay has no background: %q", modal)
	}
}

func TestHoverRowSpansFullColumn(t *testing.T) {
	m := Model{}
	items := []viewItem{{lines: []string{ui.Success.Render("foo")}, selectable: true}}
	lines := m.renderScrollable(items, 0, 1, 0, 30)
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
	if got := lipgloss.Width(lines[0]); got != 30 {
		t.Fatalf("hover row width = %d, want 30", got)
	}
	end := strings.Index(lines[0], "m")
	if end < 0 {
		t.Fatalf("hover row has no ANSI sequence: %q", lines[0])
	}
	background := lines[0][:end+1]
	if count := strings.Count(lines[0], background); count < 2 {
		t.Fatalf("hover background was cleared by inner styling: %q", lines[0])
	}
}

func TestViewConfiguresTerminalModes(t *testing.T) {
	m := navigationModel()
	view := m.View()
	if !view.AltScreen {
		t.Fatal("View() must enable the alternate screen")
	}
	if view.MouseMode != tea.MouseModeAllMotion {
		t.Fatalf("mouse mode = %v, want all motion", view.MouseMode)
	}
	if view.BackgroundColor == nil {
		t.Fatal("View() must apply the app background color")
	}
	if view.Content != m.renderContent() {
		t.Fatal("View() content must match the rendered model")
	}
}

func TestFormatting(t *testing.T) {
	if got := totalLabel(f64ptr(78), f64ptr(110)); got != "78/110" {
		t.Fatalf("totalLabel = %q", got)
	}
	if got := gradeLabel(f64ptr(8.46), f64ptr(10), boolptr(true)); got != "8.5/10 e lode" {
		t.Fatalf("gradeLabel = %q", got)
	}
}
