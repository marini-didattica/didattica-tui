package app

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/runner"
	"didattica-tui/internal/ui"
)

// key builds the Bubble Tea v2 key message a terminal would send for value.
func key(value string) tea.KeyPressMsg {
	special := func(code rune, mod tea.KeyMod) tea.KeyPressMsg {
		return tea.KeyPressMsg{Code: code, Mod: mod}
	}
	switch value {
	case "tab":
		return special(tea.KeyTab, 0)
	case "shift+tab":
		return special(tea.KeyTab, tea.ModShift)
	case "enter":
		return special(tea.KeyEnter, 0)
	case "shift+enter":
		return special(tea.KeyEnter, tea.ModShift)
	case "alt+enter":
		return special(tea.KeyEnter, tea.ModAlt)
	case "ctrl+j":
		return special('j', tea.ModCtrl)
	case "esc":
		return special(tea.KeyEscape, 0)
	case "backspace":
		return special(tea.KeyBackspace, 0)
	case "space":
		return special(tea.KeySpace, 0)
	}
	if name, ok := strings.CutPrefix(value, "ctrl+"); ok {
		return special([]rune(name)[0], tea.ModCtrl)
	}
	if name, ok := strings.CutPrefix(value, "alt+"); ok {
		return special([]rune(name)[0], tea.ModAlt)
	}
	if runes := []rune(value); len(runes) == 1 {
		return tea.KeyPressMsg{Code: runes[0], Text: value}
	}
	return tea.KeyPressMsg{Code: tea.KeyExtended, Text: value}
}

// Bubble Tea v2 reports shift+enter distinctly once the terminal honors basic
// key disambiguation. The rest of the app keys are matched by String(), so pin
// the ones whose representation matters here.
func TestV2KeyStrings(t *testing.T) {
	cases := map[string]string{
		"enter":       "enter",
		"shift+enter": "shift+enter",
		"alt+enter":   "alt+enter",
		"ctrl+j":      "ctrl+j",
		"tab":         "tab",
		"shift+tab":   "shift+tab",
		"space":       "space",
		"ctrl+o":      "ctrl+o",
		"ctrl+n":      "ctrl+n",
		"ctrl+c":      "ctrl+c",
	}
	for value, want := range cases {
		if got := key(value).String(); got != want {
			t.Errorf("key(%q).String() = %q, want %q", value, got, want)
		}
	}
}

// The palette must follow Bubble Tea's asynchronous background report.
func TestSpaceKeyTypesInInputOverlay(t *testing.T) {
	m := navigationModel()
	m.input = &InputState{Kind: InputAnnotation, Value: "a"}
	m = update(m, key("space"))
	if m.input.Value != "a " {
		t.Fatalf("input value = %q, want a trailing space", m.input.Value)
	}
}

func TestSpaceKeyTypesInFinder(t *testing.T) {
	m := press(navigationModel(), "/")
	if m.finder == nil {
		t.Fatal("expected the finder")
	}
	m = update(m, key("space"))
	if m.finder.Query != " " {
		t.Fatalf("finder query = %q, want a space", m.finder.Query)
	}
}

func TestBackgroundColorMsgUpdatesPalette(t *testing.T) {
	previous := ui.DarkBackground()
	defer ui.SetDarkBackground(previous)

	m := navigationModel()
	ui.SetDarkBackground(false)
	m = update(m, tea.BackgroundColorMsg{Color: color.RGBA{A: 0xff}})
	if !ui.DarkBackground() {
		t.Fatal("a black background should select the dark palette")
	}

	m = update(m, tea.BackgroundColorMsg{Color: color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}})
	if ui.DarkBackground() {
		t.Fatal("a white background should select the light palette")
	}
}

func press(m Model, values ...string) Model {
	for _, value := range values {
		m = update(m, key(value))
	}
	return m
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

func TestEnterOnCohortStartsTestWatch(t *testing.T) {
	m := navigationModel()
	if m.focus != FocusLeft {
		t.Fatal("expected left focus")
	}
	m = update(m, key("enter"))
	if m.picker == nil {
		t.Fatalf("expected the multi-set picker, status = %q", m.status)
	}
}

func TestLeftGoToTestsUsesManifestTest(t *testing.T) {
	m := press(navigationModel(), "t")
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
	m = press(m, "t")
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

func TestRightGoToTestsStillUsesEffectiveTest(t *testing.T) {
	m := navigationModel()
	m.focus = FocusRight
	m = press(m, "t")
	if m.mode != ModeTests {
		t.Fatalf("mode = %v, want tests", m.mode)
	}
	if got := m.selectedTest(); got == nil || got.Name != "2-prova-1-recupero" {
		t.Fatalf("selected test = %+v, want override test", got)
	}
}

func TestTestsEnterWatchesSelectedTest(t *testing.T) {
	m := navigationModel()
	m.mode = ModeTests
	m.focus = FocusLeft
	m.leftCursor = m.testIndex("2-prova-1")
	m.clampCursors()
	test := m.selectedTest()
	if test == nil || len(test.Sets) != 2 {
		t.Fatalf("unexpected test: %+v", test)
	}
	m = update(m, key("enter"))
	if m.picker == nil {
		t.Fatalf("expected the set picker for a multi-set test, status = %q", m.status)
	}
}

func TestGPrefixShell(t *testing.T) {
	m := navigationModel()
	m = update(m, key("g"))
	if !m.pendingG {
		t.Fatal("expected pending g")
	}
	next, cmd := m.Update(key("s"))
	m = next.(Model)
	if m.pendingG {
		t.Fatal("pending g should reset")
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

func TestPreparedCorrectionOpensTUIEditor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "correzione.json")
	if err := os.WriteFile(path, []byte(`{"set":"default","exercises":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	m := navigationModel()
	next, cmd := m.Update(preparedMsg{
		kind:       prepareKindCorrection,
		label:      "correction · Test",
		editPath:   path,
		openEditor: true,
	})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("compiling a correction must not open an external editor")
	}
	if m.manifest == nil {
		t.Fatalf("expected the in-TUI editor, status = %q", m.status)
	}
	if m.manifest.Kind != manifestCorrectionStudent {
		t.Fatalf("kind = %v, want correction student", m.manifest.Kind)
	}
}

func TestPreparedTestOpensTUIExamEditor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exam.json")
	body, err := json.Marshal(testExamObject())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}

	m := navigationModel()
	next, cmd := m.Update(preparedMsg{
		kind:       prepareKindTest,
		label:      "test · 2-prova-1 · default",
		editPath:   path,
		openEditor: true,
	})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("compiling a test must not open an external editor")
	}
	if m.manifest == nil {
		t.Fatalf("expected the in-TUI editor, status = %q", m.status)
	}
	if m.manifest.Kind != manifestExam {
		t.Fatalf("kind = %v, want exam", m.manifest.Kind)
	}
}

func TestPreparedWithoutEditorDoesNotOpenTUIEditor(t *testing.T) {
	m := navigationModel()
	next, cmd := m.Update(preparedMsg{
		kind:     prepareKindTest,
		label:    "test · 2-prova-1 · default",
		editPath: filepath.Join(t.TempDir(), "exam.json"),
	})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("no command expected")
	}
	if m.manifest != nil {
		t.Fatal("a plain compile must not open the manifest editor")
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

func TestSortMenuAppliesAndKeepsSelection(t *testing.T) {
	m := navigationModel()
	m.mode = ModeTests
	m.focus = FocusLeft
	if got := m.selectedTest(); got == nil || got.Name != "2-prova-1" {
		t.Fatalf("initial test = %+v", got)
	}

	m = update(m, key(","))
	if m.picker == nil || m.picker.Kind != PickerSort {
		t.Fatal("expected the sort menu")
	}
	for _, item := range m.picker.Items {
		if item.Sort == SortGradeAsc || item.Sort == SortGradeDesc {
			t.Fatal("grade sorting must not be offered on the left pane")
		}
	}

	m = update(m, key("N"))
	if m.picker != nil {
		t.Fatal("sort menu should close after choosing")
	}
	if got := m.sortFor(FocusLeft); got != SortNameDesc {
		t.Fatalf("sort = %v, want name descending", got)
	}
	if got := m.selectedTest(); got == nil || got.Name != "2-prova-1" {
		t.Fatalf("selection changed to %+v", got)
	}
	if m.leftCursor != 1 {
		t.Fatalf("leftCursor = %d, want 1", m.leftCursor)
	}
}

func TestGradeSortOnlyOnRightPane(t *testing.T) {
	m := navigationModel()
	m.focus = FocusRight
	m = update(m, key(","))
	if m.picker == nil || m.picker.Kind != PickerSort {
		t.Fatal("expected the sort menu")
	}
	found := false
	for _, item := range m.picker.Items {
		if item.Sort == SortGradeDesc {
			found = true
		}
	}
	if !found {
		t.Fatal("grade sorting should be offered on the right pane")
	}
}

func TestFinderJumpsToFuzzyMatch(t *testing.T) {
	m := navigationModel()
	m.mode = ModeTests
	m.focus = FocusLeft
	m = update(m, key("/"))
	if m.finder == nil {
		t.Fatal("expected the finder")
	}
	m = press(m, "r", "e", "c", "u", "p", "e", "r", "o")
	if len(m.finder.Matches) != 1 {
		t.Fatalf("matches = %v, want one", m.finder.Matches)
	}
	m = update(m, key("enter"))
	if m.finder != nil {
		t.Fatal("finder should close after jumping")
	}
	if got := m.selectedTest(); got == nil || got.Name != "2-prova-1-recupero" {
		t.Fatalf("selected test = %+v", got)
	}
}

func TestFinderAcceptsQAsText(t *testing.T) {
	m := navigationModel()
	m.mode = ModeTests
	m.focus = FocusLeft
	m = update(m, key("/"))
	m = update(m, key("q"))
	if m.finder == nil {
		t.Fatal("q must be typed into the finder, not close it")
	}
	if m.finder.Query != "q" {
		t.Fatalf("query = %q, want q", m.finder.Query)
	}
}

func TestHistoryRestoresViewAndCursor(t *testing.T) {
	m := navigationModel()
	m.focus = FocusRight
	m.rightCursor = 0
	cohort := m.selectedCohort()
	student := m.selectedStudent()
	if cohort == nil || student == nil {
		t.Fatal("expected a selected cohort and student")
	}

	m = press(m, "t")
	if m.mode != ModeTests {
		t.Fatalf("mode = %v, want tests", m.mode)
	}

	m = update(m, key("ctrl+o"))
	if m.mode != ModeCorrections {
		t.Fatalf("mode = %v, want corrections", m.mode)
	}
	if m.focus != FocusRight {
		t.Fatalf("focus = %v, want right", m.focus)
	}
	if got := m.selectedCohort(); got == nil || got.Class != cohort.Class || got.Name != cohort.Name {
		t.Fatalf("cohort = %+v, want %+v", got, cohort)
	}
	if got := m.selectedStudent(); got == nil || got.Slug != student.Slug || got.Cohort != student.Cohort {
		t.Fatalf("student = %+v, want %+v", got, student)
	}

	m = update(m, key("ctrl+n"))
	if m.mode != ModeTests {
		t.Fatalf("mode = %v, want tests after forward", m.mode)
	}
	if m.focus != FocusRight {
		t.Fatalf("focus = %v, want right after forward", m.focus)
	}
}
