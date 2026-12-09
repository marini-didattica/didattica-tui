package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
)

func singleGradeTestModel(t *testing.T) Model {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "voto-intervento.json")
	body := []byte(`{
	"date": "2026-12-03",
	"title": "Voto di intervento",
	"publish": true,
	"count-in-stats": true,
	"mezzena-nicolò": [
		{"grade": 10, "comment": "Ottimo"},
		{"grade": 7}
	]
}`)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}

	state := materiale.State{
		Version: 1,
		Cohorts: []materiale.Cohort{{
			Class:           "2c",
			Name:            "voto-intervento",
			Dir:             dir,
			ManifestPath:    path,
			Valid:           true,
			Kind:            "additional",
			Title:           strptr("Voto di intervento"),
			Manifest:        &materiale.Manifest{Date: strptr("2026-12-03"), Publish: true, CountInStats: true, Title: strptr("Voto di intervento")},
			CorrectionCount: 2,
			Students: []materiale.Student{
				{
					Slug:           "mezzena-nicolò",
					DisplayName:    "Mezzena Nicolò",
					Class:          "2c",
					Cohort:         "voto-intervento",
					HasCorrection:  true,
					Valid:          true,
					Grade:          f64ptr(10),
					GradeMax:       f64ptr(10),
					CountInStats:   true,
					Published:      true,
					Kind:           "additional",
					Date:           strptr("2026-12-03"),
					EntryIndex:     intptr(0),
					CorrectionPath: strptr(path),
					Linkable:       true,
					Comment:        strptr("Ottimo"),
				},
				{
					Slug:           "mezzena-nicolò",
					DisplayName:    "Mezzena Nicolò",
					Class:          "2c",
					Cohort:         "voto-intervento",
					HasCorrection:  true,
					Valid:          true,
					Grade:          f64ptr(7),
					GradeMax:       f64ptr(10),
					CountInStats:   true,
					Published:      false,
					Kind:           "additional",
					Date:           strptr("2026-12-03"),
					EntryIndex:     intptr(1),
					CorrectionPath: strptr(path),
					Linkable:       false,
				},
			},
		}},
	}

	m := New(config.Default(), dir, nil)
	m.state = state
	m.loaded = true
	m.width = 150
	m.height = 45
	m.mode = ModeSingleGrades
	m.clampCursors()
	return m
}

func intptr(value int) *int { return &value }

func TestSingleGradesCalendarEOpensSingleGradeEditor(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()

	m = update(m, key("e"))
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("expected the single-grade editor, status = %q", m.status)
	}
	if m.manifest.StudentKey != "mezzena-nicolò" {
		t.Fatalf("student = %q", m.manifest.StudentKey)
	}
}

func TestCorrectionsRightEnterOpensSingleGradeEditor(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeCorrections
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.clampCursors()
	m.focus = FocusRight
	m.rightCursor = 1

	m = update(m, key("enter"))
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("enter should open the single-grade editor, status = %q", m.status)
	}
	if m.manifest.StudentKey != "mezzena-nicolò" || m.manifest.EntryIndex != 1 {
		t.Fatalf("target = %q #%d", m.manifest.StudentKey, m.manifest.EntryIndex)
	}
}

func TestSingleGradesCalendarMarksUnpublishedVotes(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeGrades
	m.clampGradeCursors()

	// The second vote of the student is unpublished: it must still be listed
	// in the calendar and carry the dotted border marks on its card.
	found := false
	data := m.gradeData()
	for _, class := range data.Classes {
		for _, student := range class.Students {
			for _, events := range student.Events {
				for _, event := range events {
					if event.Cohort == "voto-intervento" && !event.Published {
						found = true
					}
				}
			}
		}
	}
	if !found {
		t.Fatal("unpublished vote is missing from the calendar data")
	}
	out := m.plainContent()
	if !strings.Contains(out, "⡇") {
		t.Fatalf("unpublished vote is not marked in the calendar\n%s", out)
	}
}

func TestSingleGradesCalendarNCanCreateFileAndGrade(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()

	m = update(m, key("n"))
	if m.picker == nil {
		t.Fatalf("expected the picker, status = %q", m.status)
	}
	m.picker.Cursor = len(m.picker.Items) - 1
	m = update(m, key("enter"))
	if m.input == nil || m.input.Kind != InputNewSingleGradeFile {
		t.Fatalf("expected the new-file prompt, status = %q", m.status)
	}
	m.input.Value = "voto-orale"
	m = update(m, key("enter"))
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("expected the single-grade editor, status = %q", m.status)
	}
	if m.manifest.StudentKey != "mezzena-nicolò" || m.manifest.EntryIndex != 0 {
		t.Fatalf("target = %q #%d", m.manifest.StudentKey, m.manifest.EntryIndex)
	}
	path := filepath.Join(m.root, "content", "raw", "private", "admin", "corrections", "2c", "voto-orale.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	entries, ok := m.manifest.Data["mezzena-nicolò"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("entries = %#v, want one new placeholder", m.manifest.Data["mezzena-nicolò"])
	}
}

func TestPaneSwitchUnderManifestOverlay(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeCorrections
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.clampCursors()

	m = update(m, key("e"))
	if m.manifest == nil {
		t.Fatalf("expected the manifest editor, status = %q", m.status)
	}

	// The overlay is per pane: it disappears in the pane being entered and
	// comes back when the pane is reopened.
	m = press(m, "3")
	if m.manifest != nil {
		t.Fatal("the overlay must be hidden in the new pane")
	}
	if m.mode != ModeGrades {
		t.Fatalf("mode = %v, want grades", m.mode)
	}
	m = press(m, "1")
	if m.manifest == nil {
		t.Fatal("returning to the pane should restore the overlay")
	}

	// Digits still type while a value is being edited.
	m.manifest.Row = correctionFieldRow(t, m.manifest, "date")
	m.manifest.Cell = 1
	m.manifest.clamp()
	m = press(m, "i")
	m = press(m, "3")
	if m.mode != ModeCorrections {
		t.Fatalf("typing 3 switched panes, mode = %v", m.mode)
	}
	if m.manifest == nil || !strings.HasSuffix(m.manifest.EditValue, "3") {
		t.Fatalf("digit was not typed into the value: %q", m.manifest.EditValue)
	}
	m = press(m, "esc") // cancel editing
	m = press(m, "esc") // close the overlay

	if m.manifest != nil {
		t.Fatal("esc should close the manifest editor")
	}
	if m.mode != ModeCorrections {
		t.Fatalf("esc should land on the switched pane, mode = %v", m.mode)
	}
}

func TestOverlayIsPerPane(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeCorrections
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.clampCursors()

	m = update(m, key("e"))
	first := m.manifest
	if first == nil {
		t.Fatalf("expected the manifest editor, status = %q", m.status)
	}

	// Switching panes hides the overlay; the new pane starts without one.
	m = press(m, "2")
	if m.mode != ModeTests {
		t.Fatalf("mode = %v, want tests", m.mode)
	}
	if m.manifest != nil {
		t.Fatal("the overlay must be hidden when switching pane")
	}

	// Coming back to the pane restores it.
	m = press(m, "1")
	if m.mode != ModeCorrections {
		t.Fatalf("mode = %v, want corrections", m.mode)
	}
	if m.manifest != first {
		t.Fatal("returning to the pane should restore its overlay")
	}

	// Closing it in this pane clears the memory for good.
	m = press(m, "esc")
	if m.manifest != nil {
		t.Fatal("esc should close the overlay")
	}
	m = press(m, "2")
	m = press(m, "1")
	if m.manifest != nil {
		t.Fatal("a closed overlay must not come back")
	}
}

func TestOverlayFollowsHistoryNavigation(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeCorrections
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.clampCursors()

	m = update(m, key("e"))
	first := m.manifest
	if first == nil {
		t.Fatalf("expected the manifest editor, status = %q", m.status)
	}

	m = press(m, "2")
	if m.manifest != nil {
		t.Fatal("switching panes must hide the overlay")
	}
	m = update(m, key("ctrl+o"))
	if m.mode != ModeCorrections {
		t.Fatalf("ctrl+o mode = %v, want corrections", m.mode)
	}
	if m.manifest != first {
		t.Fatal("ctrl+o back to the pane should restore its overlay")
	}
}

func TestPanesGroupEntriesByClass(t *testing.T) {
	m := singleGradeTestModel(t)
	// A second single-grade file in another class, with a later date so a
	// date sort would love to move it first.
	m.state.Cohorts = append(m.state.Cohorts, materiale.Cohort{
		Class:        "1c",
		Name:         "voto-orale",
		Dir:          m.root,
		ManifestPath: filepath.Join(m.root, "voto-orale.json"),
		Valid:        true,
		Kind:         "additional",
		Title:        strptr("Voto orale"),
		Manifest:     &materiale.Manifest{Date: strptr("2026-12-10"), Publish: true, Title: strptr("Voto orale")},
	})

	m.mode = ModeCorrections
	m.clampCursors()
	out := m.plainContent()
	if !strings.Contains(out, "1C") || !strings.Contains(out, "2C") {
		t.Fatalf("corrections left pane is not grouped by class\n%s", out)
	}

	m.mode = ModeSingleGrades
	m.leftCursor = 0
	m.clampCursors()
	out = m.plainContent()
	first, second := strings.Index(out, "1C"), strings.Index(out, "2C")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("single grades left pane is not grouped by class\n%s", out)
	}

	// A date sort must keep the classes contiguous (class-major ordering).
	m = press(m, ",")
	m = press(m, "d")
	out = m.plainContent()
	first, second = strings.Index(out, "1C"), strings.Index(out, "2C")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("date sort broke the class grouping\n%s", out)
	}
}

func TestCorrectionsLeftNCreatesCorrectionFolder(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeCorrections
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.clampCursors()

	m = update(m, key("n"))
	if m.input == nil || m.input.Kind != InputNewCorrectionFolder {
		t.Fatalf("expected the correction-folder prompt, status = %q", m.status)
	}
	if m.input.NewClass != "2c" {
		t.Fatalf("new folder class = %q, want the class of the selected cohort", m.input.NewClass)
	}

	m.input.Value = "prova-2"
	m = update(m, key("enter"))
	folder := filepath.Join(m.root, "content", "raw", "private", "admin", "corrections", "2c", "prova-2")
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		t.Fatalf("correction folder not created: %v", err)
	}
	manifestPath := filepath.Join(folder, "manifest.json")
	object, err := readJSONObject(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if object["version"] != float64(1) {
		t.Fatalf("version = %#v, want 1", object["version"])
	}
	if object["date"] != time.Now().Format(time.DateOnly) {
		t.Fatalf("date = %#v, want today", object["date"])
	}
	if m.manifest == nil || m.manifest.Kind != manifestCorrection || m.manifest.Path != manifestPath {
		t.Fatalf("manifest editor = %#v", m.manifest)
	}
	want := meCorrectionManifestFields(m.manifest)
	if len(m.manifest.Fields) != len(want) {
		t.Fatalf("fields = %d, want %d", len(m.manifest.Fields), len(want))
	}
	for index := range want {
		if m.manifest.Fields[index].Label != want[index].Label {
			t.Fatalf("field %d = %q, want %q", index, m.manifest.Fields[index].Label, want[index].Label)
		}
	}
}

func TestCorrectionsLeftNChoosesClassWhenAmbiguous(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeCorrections
	m.state.Roster = []materiale.RosterStudent{
		{Class: "1d", DisplayName: "Angeli Lorenzo"},
		{Class: "2c", DisplayName: "Mezzena Nicolò"},
	}
	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerCorrectionClass {
		t.Fatalf("expected the class picker, status = %q", m.status)
	}
	if len(m.picker.Items) != 2 {
		t.Fatalf("picker items = %d, want 2", len(m.picker.Items))
	}
	m.picker.Cursor = 0
	m = update(m, key("enter"))
	if m.input == nil || m.input.Kind != InputNewCorrectionFolder {
		t.Fatalf("expected the folder prompt, status = %q", m.status)
	}
	if m.input.NewClass == "" {
		t.Fatal("expected the chosen class")
	}
}

func TestCorrectionsRightNOpensStudentPicker(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeCorrections
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.focus = FocusRight
	m.clampCursors()

	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeFile {
		t.Fatalf("expected the single-grade file picker, status = %q", m.status)
	}
	if len(m.picker.Items) == 0 || m.picker.Items[0].StudentKey != "mezzena-nicolò" {
		t.Fatalf("picker is not scoped to the selected student: %+v", m.picker.Items)
	}
}

func TestSingleGradesPaneRendersFilesAndGrades(t *testing.T) {
	m := singleGradeTestModel(t)
	out := m.plainContent()
	for _, expected := range []string{
		"4 singles", "Single grades (1)", "2c / voto-intervento",
		"Grades · voto-intervento", "Mezzena Nicolò", "#1", "#2", "voto 10.0/10",
		"counted · not published",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("single grades view missing %q\n%s", expected, out)
		}
	}
}

func TestSingleGradesLeftOpensManifestEditor(t *testing.T) {
	m := singleGradeTestModel(t)
	m = update(m, key("e"))
	if m.manifest == nil {
		t.Fatalf("expected manifest editor, status = %q", m.status)
	}
	if m.manifest.Kind != manifestAdditional {
		t.Fatalf("kind = %v, want additional manifest", m.manifest.Kind)
	}
	if m.manifest.Path != m.state.Cohorts[0].ManifestPath {
		t.Fatalf("path = %q", m.manifest.Path)
	}
}

func TestSingleGradesCalendarAddGradePicker(t *testing.T) {
	m := singleGradeTestModel(t)
	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()

	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeFile {
		t.Fatalf("expected the single-grade file picker, status = %q", m.status)
	}
	if len(m.picker.Items) != 2 {
		t.Fatalf("picker items = %d, want one file + create", len(m.picker.Items))
	}
	if !m.picker.Items[1].IsNew {
		t.Fatal("last picker item should create a new file")
	}

	// Choosing the existing file appends a third grade for the student.
	m.picker.Cursor = 0
	m = update(m, key("enter"))
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("expected the single-grade editor, status = %q", m.status)
	}
	if m.manifest.StudentKey != "mezzena-nicolò" || m.manifest.EntryIndex != 2 {
		t.Fatalf("target = %q #%d, want the appended entry", m.manifest.StudentKey, m.manifest.EntryIndex)
	}
}

func TestSingleGradesRightNAddsGrade(t *testing.T) {
	m := singleGradeTestModel(t)
	m.focus = FocusRight
	m.rightCursor = 0
	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeStudent {
		t.Fatalf("expected the student picker, status = %q", m.status)
	}
	if got := m.picker.Items[m.picker.Cursor].StudentKey; got != "mezzena-nicolò" {
		t.Fatalf("default student = %q, want the one under the cursor", got)
	}
	m = update(m, key("enter"))
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("expected the single-grade editor, status = %q", m.status)
	}
	if m.manifest.EntryIndex != 2 {
		t.Fatalf("entry index = %d, want 2", m.manifest.EntryIndex)
	}
	entries, ok := m.manifest.Data["mezzena-nicolò"].([]any)
	if !ok || len(entries) != 3 {
		t.Fatalf("entries = %#v, want three grades", m.manifest.Data["mezzena-nicolò"])
	}
	entry, ok := entries[2].(map[string]any)
	if !ok {
		t.Fatalf("new entry = %#v", entries[2])
	}
	if got := entry["date"]; got != time.Now().Format(time.DateOnly) {
		t.Fatalf("new vote date = %#v, want today", got)
	}
}

// The student picker lists the whole class from the roster, not just the
// students already present in the file.
func TestSingleGradesRightNChoosesAnyStudent(t *testing.T) {
	m := singleGradeTestModel(t)
	m.state.Roster = []materiale.RosterStudent{
		{Class: "2c", Slug: "bottea-sofia", DisplayName: "Bottea Sofia"},
		{Class: "2c", Slug: "mezzena-nicolò", DisplayName: "Mezzena Nicolò"},
	}
	m.focus = FocusRight
	m.rightCursor = 0
	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeStudent {
		t.Fatalf("expected the student picker, status = %q", m.status)
	}
	if len(m.picker.Items) != 2 {
		t.Fatalf("picker items = %d, want the two class students", len(m.picker.Items))
	}
	if got := m.picker.Items[m.picker.Cursor].StudentKey; got != "mezzena-nicolò" {
		t.Fatalf("default student = %q, want the one under the cursor", got)
	}

	for index, item := range m.picker.Items {
		if item.StudentKey == "bottea-sofia" {
			m.picker.Cursor = index
		}
	}
	m = update(m, key("enter"))
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("expected the single-grade editor, status = %q", m.status)
	}
	if m.manifest.StudentKey != "bottea-sofia" || m.manifest.EntryIndex != 0 {
		t.Fatalf("target = %q #%d", m.manifest.StudentKey, m.manifest.EntryIndex)
	}
	entries, ok := m.manifest.Data["bottea-sofia"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("bottea-sofia entries = %#v, want one new grade", m.manifest.Data["bottea-sofia"])
	}
}

// The student picker can be filtered with `/` before choosing who gets the
// new vote.
func TestSingleGradeStudentPickerSearch(t *testing.T) {
	m := singleGradeTestModel(t)
	m.state.Roster = []materiale.RosterStudent{
		{Class: "2c", Slug: "bottea-sofia", DisplayName: "Bottea Sofia"},
		{Class: "2c", Slug: "mezzena-nicolò", DisplayName: "Mezzena Nicolò"},
	}
	m.focus = FocusRight
	m.rightCursor = 0
	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeStudent {
		t.Fatalf("expected the student picker, status = %q", m.status)
	}

	m = update(m, key("/"))
	if !m.picker.Searching {
		t.Fatal("the / key should start the picker search")
	}
	m = press(m, "b", "o", "t")
	if len(m.picker.Items) != 1 || m.picker.Items[0].StudentKey != "bottea-sofia" {
		t.Fatalf("filtered items = %+v, want only Bottea Sofia", m.picker.Items)
	}
	m = update(m, key("enter"))
	if m.manifest == nil || m.manifest.StudentKey != "bottea-sofia" {
		t.Fatalf("expected the Bottea Sofia editor, status = %q", m.status)
	}
}

// Even a file without grades opens the student picker on the right pane.
func TestSingleGradesRightNOnEmptyFileOpensStudentPicker(t *testing.T) {
	m := singleGradeTestModel(t)
	m.state.Cohorts[0].Students = nil
	m.state.Roster = []materiale.RosterStudent{
		{Class: "2c", Slug: "mezzena-nicolò", DisplayName: "Mezzena Nicolò"},
	}
	m.mode = ModeSingleGrades
	m.focus = FocusRight
	m.clampCursors()
	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeStudent {
		t.Fatalf("expected the student picker, status = %q", m.status)
	}
}

func TestSingleGradesLeftNCreatesFile(t *testing.T) {
	m := singleGradeTestModel(t)
	m.focus = FocusLeft
	m = update(m, key("n"))
	if m.input == nil || m.input.Kind != InputNewSingleGradeFile {
		t.Fatalf("expected the new-file prompt, status = %q", m.status)
	}
	m.input.Value = "voto orale"
	m = update(m, key("enter"))
	if m.manifest == nil || m.manifest.Kind != manifestAdditional {
		t.Fatalf("expected the manifest editor, status = %q", m.status)
	}
	path := filepath.Join(m.root, "content", "raw", "private", "admin", "corrections", "2c", "voto-orale.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("new file not created: %v", err)
	}
	object, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if object["title"] != "voto orale" {
		t.Fatalf("title = %#v", object["title"])
	}
}

func TestSingleGradesRightOpensSingleGradeEditor(t *testing.T) {
	m := singleGradeTestModel(t)
	m.focus = FocusRight
	m.rightCursor = 1
	m = update(m, key("e"))
	if m.manifest == nil {
		t.Fatalf("expected single-grade editor, status = %q", m.status)
	}
	if m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("kind = %v, want single grade", m.manifest.Kind)
	}
	if m.manifest.StudentKey != "mezzena-nicolò" || m.manifest.EntryIndex != 1 {
		t.Fatalf("target = %q #%d", m.manifest.StudentKey, m.manifest.EntryIndex)
	}
	out := m.plainContent()
	for _, expected := range []string{"single grade", "GRADE", "grade", "comment", "annotation"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("single-grade editor missing %q\n%s", expected, out)
		}
	}
}

func multiClassSingleGradeModel(t *testing.T) Model {
	t.Helper()
	dir := t.TempDir()
	state := materiale.State{
		Version: 1,
		Cohorts: []materiale.Cohort{
			{Class: "1c", Name: "a", Kind: "additional", ManifestPath: filepath.Join(dir, "a.json")},
			{Class: "2c", Name: "b", Kind: "additional", ManifestPath: filepath.Join(dir, "b.json")},
		},
	}
	m := New(config.Default(), dir, nil)
	m.state = state
	m.loaded = true
	m.width = 120
	m.height = 40
	m.mode = ModeSingleGrades
	m.clampCursors()
	return m
}

// n asks for the class of the new single-grade file, starting on the class
// under the cursor.
func TestNewSingleGradeFileAsksForClass(t *testing.T) {
	m := multiClassSingleGradeModel(t)
	m.leftCursor = m.singleGradeIndex("2c", "b")
	m.clampCursors()

	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeClass {
		t.Fatalf("expected the class picker, status = %q", m.status)
	}
	if got := m.picker.Items[m.picker.Cursor].Class; got != "2c" {
		t.Fatalf("default class = %q, want the class under the cursor (2c)", got)
	}

	m.picker.Cursor = 0 // 1c
	m = update(m, key("enter"))
	if m.input == nil || m.input.NewClass != "1c" {
		t.Fatalf("input class = %+v, want 1c", m.input)
	}
	m.input.Value = "voto-orale"
	m = update(m, key("enter"))

	path := filepath.Join(m.root, "content", "raw", "private", "admin", "corrections", "1c", "voto-orale.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the file was not created in 1c: %v", err)
	}
	object, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if object["title"] != "voto orale" {
		t.Fatalf("title = %#v", object["title"])
	}
	if _, ok := object["mezzena-nicolò"]; ok {
		t.Fatal("no student entry should be added in the other class")
	}
}

// The calendar flow keeps the student for their own class and drops it when
// the chosen class is another one.
func TestCalendarNewSingleGradeFileClassChoice(t *testing.T) {
	m := singleGradeTestModel(t)
	// Add another class to the snapshot.
	m.state.Cohorts = append(m.state.Cohorts, materiale.Cohort{
		Class: "1c", Name: "altro", Kind: "additional",
		ManifestPath: filepath.Join(m.root, "altro.json"),
	})
	m.mode = ModeGrades
	for index, class := range m.gradeData().Classes {
		if class.Name == "2c" {
			m.gradesClass = index
		}
	}
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()

	m = update(m, key("n"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeFile {
		t.Fatalf("expected the file picker, status = %q", m.status)
	}
	m.picker.Cursor = len(m.picker.Items) - 1 // create new
	m = update(m, key("enter"))
	if m.picker == nil || m.picker.Kind != PickerSingleGradeClass {
		t.Fatalf("expected the class picker, status = %q", m.status)
	}
	if got := m.picker.Items[m.picker.Cursor].Class; got != "2c" {
		t.Fatalf("default class = %q, want the class at n time (2c)", got)
	}

	// Pick the other class: the student entry must not follow.
	for index, item := range m.picker.Items {
		if item.Class == "1c" {
			m.picker.Cursor = index
		}
	}
	m = update(m, key("enter"))
	if m.input == nil || m.input.NewClass != "1c" {
		t.Fatalf("input class = %+v, want 1c", m.input)
	}
	if m.input.NewStudentKey != "" || m.input.NewOpenEntry {
		t.Fatalf("student = %q open=%v, want no entry in another class", m.input.NewStudentKey, m.input.NewOpenEntry)
	}
	m.input.Value = "voto-orale"
	m = update(m, key("enter"))

	path := filepath.Join(m.root, "content", "raw", "private", "admin", "corrections", "1c", "voto-orale.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the file was not created in 1c: %v", err)
	}
	object, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object["mezzena-nicolò"]; ok {
		t.Fatal("the student from 2c must not be added to a 1c file")
	}
}
