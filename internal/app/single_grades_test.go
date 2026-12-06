package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	// in the calendar and carry the open-circle marker on its card.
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
	out := m.View()
	if !strings.Contains(out, "○") {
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

	// The overlay stays open while the pane switches underneath.
	m = press(m, "3")
	if m.manifest == nil {
		t.Fatal("the manifest overlay should stay open")
	}
	if m.mode != ModeGrades {
		t.Fatalf("mode = %v, want grades", m.mode)
	}

	// Digits still type while a value is being edited.
	m.manifest.Row = correctionFieldRow(t, m.manifest, "date")
	m.manifest.Cell = 1
	m.manifest.clamp()
	m = press(m, "i")
	m = press(m, "3")
	if m.mode != ModeGrades {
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
	if m.mode != ModeGrades {
		t.Fatalf("esc should land on the switched pane, mode = %v", m.mode)
	}
}

func TestSingleGradesPaneRendersFilesAndGrades(t *testing.T) {
	m := singleGradeTestModel(t)
	out := m.View()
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
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("expected the single-grade editor, status = %q", m.status)
	}
	if m.manifest.EntryIndex != 2 {
		t.Fatalf("entry index = %d, want 2", m.manifest.EntryIndex)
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
	out := m.View()
	for _, expected := range []string{"single grade", "GRADE", "grade", "comment", "annotation"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("single-grade editor missing %q\n%s", expected, out)
		}
	}
}
