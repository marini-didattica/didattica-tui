package app

import (
	"strings"
	"testing"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
)

// selectGradesEvent moves the calendar cursor to the student's event of the
// given cohort, whatever month it lives in.
func selectGradesEvent(t *testing.T, m Model, cohort string) Model {
	t.Helper()
	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("no class selected")
	}
	student, ok := m.selectedGradeStudent()
	if !ok {
		t.Fatal("no student selected")
	}
	found := false
	for monthIndex, month := range m.gradeMonths(class) {
		for cardIndex, event := range m.gradeEvents(student, month.Key) {
			if event.Cohort == cohort {
				m.gradesMonth = monthIndex
				m.gradesCard = cardIndex
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("no %q event for the selected student", cohort)
	}
	m.clampGradeCursors()
	return m
}

func gradesToggleModel(t *testing.T) (Model, materiale.State) {
	t.Helper()
	m, state := deleteTestModel(t)
	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()
	return m, state
}

func TestCalendarTogglesSingleGradePublishOverride(t *testing.T) {
	m, state := gradesToggleModel(t)
	singlePath := state.Cohorts[1].ManifestPath
	m = selectGradesEvent(t, m, "voto-intervento")

	// p flips the per-vote override of the selected single grade.
	m = press(m, "p")
	if !strings.Contains(m.status, "publish · off") {
		t.Fatalf("status = %q", m.status)
	}
	object, err := readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	entries := object["mezzena-nicolò"].([]any)
	if entry := entries[1].(map[string]any); entry["publish"] != "off" {
		t.Fatalf("entry publish = %#v, want off", entry["publish"])
	}
	if _, ok := entries[0].(map[string]any)["publish"]; ok {
		t.Fatal("the other vote must keep the file default")
	}
	if object["publish"] != true {
		t.Fatalf("file publish = %#v, want it untouched", object["publish"])
	}

	// The cycle is on -> off -> grade-only -> on.
	m = press(m, "p")
	object, err = readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	entries = object["mezzena-nicolò"].([]any)
	if entry := entries[1].(map[string]any); entry["publish"] != "grade-only" {
		t.Fatalf("entry publish = %#v, want grade-only", entry["publish"])
	}

	// Toggling back to the manifest value removes the override.
	m = press(m, "p")
	object, err = readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	entries = object["mezzena-nicolò"].([]any)
	if _, ok := entries[1].(map[string]any)["publish"]; ok {
		t.Fatal("the per-vote override should be removed when it matches the file")
	}

	// P toggles the file-level publish instead.
	m = press(m, "P")
	object, err = readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	if object["publish"] != "off" {
		t.Fatalf("file publish = %#v, want off", object["publish"])
	}
}

func TestCalendarTogglesCorrectionAndManifest(t *testing.T) {
	m, state := gradesToggleModel(t)
	m = selectGradesEvent(t, m, "prova-1")
	correctionPath := *state.Cohorts[0].Students[0].CorrectionPath
	manifestPath := state.Cohorts[0].ManifestPath

	// s writes the per-correction count-in-stats override.
	m = press(m, "s")
	correction, err := readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if correction["count-in-stats"] != false {
		t.Fatalf("correction count-in-stats = %#v, want false", correction["count-in-stats"])
	}

	// S writes the cohort manifest flag.
	m = press(m, "S")
	manifest, err := readJSONObject(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest["count-in-stats"] != false {
		t.Fatalf("manifest count-in-stats = %#v, want false", manifest["count-in-stats"])
	}

	// p writes the per-correction publish override (manifest default: on).
	m = press(m, "p")
	correction, err = readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if correction["publish"] != "off" {
		t.Fatalf("correction publish = %#v, want off", correction["publish"])
	}
	manifest, err = readJSONObject(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest["publish"] != true {
		t.Fatalf("the manifest publish must stay untouched, got %#v", manifest["publish"])
	}

	// P toggles the manifest regardless of the correction override.
	m = press(m, "P")
	manifest, err = readJSONObject(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest["publish"] != "off" {
		t.Fatalf("manifest publish = %#v, want off", manifest["publish"])
	}
}

func TestCorrectionsLeftTogglesTheManifest(t *testing.T) {
	m, state := deleteTestModel(t)
	manifestPath := state.Cohorts[0].ManifestPath

	m = press(m, "s")
	manifest, err := readJSONObject(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest["count-in-stats"] != false {
		t.Fatalf("manifest count-in-stats = %#v, want false", manifest["count-in-stats"])
	}

	m = press(m, "p")
	manifest, err = readJSONObject(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest["publish"] != "off" {
		t.Fatalf("manifest publish = %#v, want off", manifest["publish"])
	}
}

func TestCorrectionsRightTogglesTheCorrection(t *testing.T) {
	m, state := deleteTestModel(t)
	m.focus = FocusRight
	m.rightCursor = m.studentIndex("mezzena-nicolò", "prova-1")
	correctionPath := *state.Cohorts[0].Students[0].CorrectionPath
	manifestPath := state.Cohorts[0].ManifestPath

	// s toggles the correction-level override...
	m = press(m, "s")
	correction, err := readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if correction["count-in-stats"] != false {
		t.Fatalf("correction count-in-stats = %#v, want false", correction["count-in-stats"])
	}
	// ...and toggling it back removes the override.
	m = press(m, "s")
	correction, err = readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := correction["count-in-stats"]; ok {
		t.Fatal("the correction override should be removed when it matches the manifest")
	}

	// p writes the per-correction publish override; the cycle is
	// on -> off -> grade-only -> on (which clears the override).
	m = press(m, "p")
	correction, err = readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if correction["publish"] != "off" {
		t.Fatalf("correction publish = %#v, want off", correction["publish"])
	}
	m = press(m, "p")
	correction, err = readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if correction["publish"] != "grade-only" {
		t.Fatalf("correction publish = %#v, want grade-only", correction["publish"])
	}
	m = press(m, "p")
	correction, err = readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := correction["publish"]; ok {
		t.Fatal("the correction publish override should be removed when it matches the manifest")
	}
	manifest, err := readJSONObject(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest["publish"] != true {
		t.Fatalf("manifest publish = %#v, want it untouched", manifest["publish"])
	}
}

func TestTestsPaneToggles(t *testing.T) {
	m, state := deleteTestModel(t)
	m.mode = ModeTests
	m.clampCursors()

	// A test descriptor has no manifest flags.
	m = press(m, "s")
	if m.picker != nil {
		t.Fatal("a test must not open a picker for count-in-stats")
	}
	if !strings.Contains(m.status, "has no count-in-stats") {
		t.Fatalf("status = %q", m.status)
	}

	// The attempt row toggles the correction and the cohort manifest.
	m.focus = FocusRight
	correctionPath := *state.Cohorts[0].Students[0].CorrectionPath
	manifestPath := state.Cohorts[0].ManifestPath
	m = press(m, "s")
	correction, err := readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if correction["count-in-stats"] != false {
		t.Fatalf("correction count-in-stats = %#v, want false", correction["count-in-stats"])
	}
	m = press(m, "P")
	manifest, err := readJSONObject(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if manifest["publish"] != "off" {
		t.Fatalf("manifest publish = %#v, want off", manifest["publish"])
	}
}

func TestSingleGradesPaneToggles(t *testing.T) {
	m, state := deleteTestModel(t)
	m.mode = ModeSingleGrades
	m.clampCursors()
	singlePath := state.Cohorts[1].ManifestPath

	// Left: the file-level flags.
	m = press(m, "s")
	object, err := readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	if object["count-in-stats"] != false {
		t.Fatalf("file count-in-stats = %#v, want false", object["count-in-stats"])
	}
	m = press(m, "p")
	object, err = readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	if object["publish"] != "off" {
		t.Fatalf("file publish = %#v, want off", object["publish"])
	}

	// Right: the selected vote override.
	position := -1
	m.focus = FocusRight
	for index, entry := range m.singleGradeEntries() {
		if entry.Index == 1 {
			position = index
		}
	}
	if position < 0 {
		t.Fatal("the second vote is not listed")
	}
	m.rightCursor = position
	m = press(m, "p")
	object, err = readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	entries := object["mezzena-nicolò"].([]any)
	if entry := entries[1].(map[string]any); entry["publish"] != "off" {
		t.Fatalf("entry publish = %#v, want off", entry["publish"])
	}
}

func TestCtrlUDJumpsBetweenClasses(t *testing.T) {
	corrections := materiale.State{Cohorts: []materiale.Cohort{
		{Class: "1c", Name: "a", Kind: "corrections", ManifestPath: "/tmp/a.json"},
		{Class: "1c", Name: "b", Kind: "corrections", ManifestPath: "/tmp/b.json"},
		{Class: "2c", Name: "c", Kind: "corrections", ManifestPath: "/tmp/c.json"},
		{Class: "2c", Name: "d", Kind: "corrections", ManifestPath: "/tmp/d.json"},
	}}
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = corrections
	m.loaded = true
	m.width = 140
	m.height = 45
	m.mode = ModeCorrections
	m.clampCursors()

	m = press(m, "ctrl+d")
	if got := m.state.Cohorts[m.cohortOrder()[m.leftCursor]].Class; got != "2c" {
		t.Fatalf("ctrl+d class = %q, want 2c", got)
	}
	if m.leftCursor != 2 {
		t.Fatalf("ctrl+d landed on %d, want the first row of the class (2)", m.leftCursor)
	}
	m = press(m, "ctrl+d") // already on the last class
	if m.leftCursor != 2 {
		t.Fatalf("ctrl+d past the last class moved to %d", m.leftCursor)
	}
	m = press(m, "ctrl+u")
	if m.leftCursor != 0 {
		t.Fatalf("ctrl+u landed on %d, want the first row of 1c (0)", m.leftCursor)
	}
	m.leftCursor = 3
	m.rightCursor = 1
	m = press(m, "ctrl+u")
	if m.leftCursor != 0 {
		t.Fatalf("ctrl+u from the last class landed on %d, want 0", m.leftCursor)
	}
	if m.rightCursor != 0 {
		t.Fatalf("the right cursor should reset, got %d", m.rightCursor)
	}

	singles := materiale.State{Cohorts: []materiale.Cohort{
		{Class: "1c", Name: "a", Kind: "additional", ManifestPath: "/tmp/a.json"},
		{Class: "1c", Name: "b", Kind: "additional", ManifestPath: "/tmp/b.json"},
		{Class: "2c", Name: "c", Kind: "additional", ManifestPath: "/tmp/c.json"},
	}}
	m = New(config.Default(), "/tmp/materiale", nil)
	m.state = singles
	m.loaded = true
	m.width = 140
	m.height = 45
	m.mode = ModeSingleGrades
	m.clampCursors()

	m = press(m, "ctrl+d")
	if m.leftCursor != 2 {
		t.Fatalf("singles ctrl+d landed on %d, want 2", m.leftCursor)
	}
	m = press(m, "ctrl+u")
	if m.leftCursor != 0 {
		t.Fatalf("singles ctrl+u landed on %d, want 0", m.leftCursor)
	}
}
