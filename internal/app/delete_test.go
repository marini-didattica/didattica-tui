package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
)

// deleteTestModel builds a model over a real (temporary) content tree with
// one correction cohort, one single-grade file and one test, so deletes have
// something on disk to remove and restores can be verified byte for byte.
func deleteTestModel(t *testing.T) (Model, materiale.State) {
	t.Helper()
	dir := t.TempDir()

	cohortDir := filepath.Join(dir, "corrections", "2c", "prova-1")
	correctionsDir := filepath.Join(cohortDir, "correzioni")
	if err := os.MkdirAll(correctionsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifestBody := []byte(`{"test": "2-prova-1", "date": "2026-11-14", "publish": true}`)
	if err := os.WriteFile(filepath.Join(cohortDir, "manifest.json"), manifestBody, 0o644); err != nil {
		t.Fatal(err)
	}
	correctionPath := filepath.Join(correctionsDir, "mezzena-nicolò.json")
	correctionBody := []byte(`{"set": "default", "exercises": {"D1": {"score": 5}}}`)
	if err := os.WriteFile(correctionPath, correctionBody, 0o644); err != nil {
		t.Fatal(err)
	}

	singlePath := filepath.Join(dir, "corrections", "2c", "voto-intervento.json")
	singleBody := []byte(`{
	"date": "2026-12-03",
	"title": "Voto di intervento",
	"publish": true,
	"mezzena-nicolò": [
		{"grade": 10, "comment": "Ottimo"},
		{"grade": 7}
	]
}`)
	if err := os.WriteFile(singlePath, singleBody, 0o644); err != nil {
		t.Fatal(err)
	}

	testDir := filepath.Join(dir, "tests", "2-prova-1")
	if err := os.MkdirAll(testDir, 0o755); err != nil {
		t.Fatal(err)
	}
	testDescriptor := []byte(`{"title": "Prova 1", "sets": {"default": {"max-points": 110}}}`)
	if err := os.WriteFile(filepath.Join(testDir, "test.json"), testDescriptor, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "esercizio1.py"), []byte("# test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	state := materiale.State{
		Version: 1,
		Root:    dir,
		Cohorts: []materiale.Cohort{{
			Class:           "2c",
			Name:            "prova-1",
			Dir:             cohortDir,
			ManifestPath:    filepath.Join(cohortDir, "manifest.json"),
			Valid:           true,
			Kind:            "corrections",
			TestName:        strptr("2-prova-1"),
			Manifest:        &materiale.Manifest{Test: strptr("2-prova-1"), Date: strptr("2026-11-14"), Publish: true},
			AnswerCount:     1,
			CorrectionCount: 1,
			Students: []materiale.Student{
				{
					Slug:           "mezzena-nicolò",
					DisplayName:    "Mezzena Nicolò",
					Class:          "2c",
					Cohort:         "prova-1",
					HasCorrection:  true,
					Valid:          true,
					Set:            strptr("default"),
					Grade:          f64ptr(6),
					GradeMax:       f64ptr(10),
					CountInStats:   true,
					Published:      true,
					CorrectionPath: strptr(correctionPath),
				},
				{
					Slug:        "answer-only",
					DisplayName: "Answer Only",
					Class:       "2c",
					Cohort:      "prova-1",
					HasAnswers:  true,
					Valid:       true,
				},
			},
		}, {
			Class:        "2c",
			Name:         "voto-intervento",
			Dir:          filepath.Join(dir, "corrections", "2c"),
			ManifestPath: singlePath,
			Valid:        true,
			Kind:         "additional",
			Title:        strptr("Voto di intervento"),
			Manifest:     &materiale.Manifest{Date: strptr("2026-12-03"), Publish: true, Title: strptr("Voto di intervento")},
			Students: []materiale.Student{{
				Slug:           "mezzena-nicolò",
				DisplayName:    "Mezzena Nicolò",
				Class:          "2c",
				Cohort:         "voto-intervento",
				HasCorrection:  true,
				Valid:          true,
				Grade:          f64ptr(7),
				GradeMax:       f64ptr(10),
				CountInStats:   true,
				Published:      true,
				Kind:           "additional",
				Date:           strptr("2026-12-03"),
				EntryIndex:     intptr(1),
				CorrectionPath: strptr(singlePath),
			}},
		}},
		Tests: []materiale.Test{{
			Name:           "2-prova-1",
			Dir:            testDir,
			DescriptorPath: filepath.Join(testDir, "test.json"),
			Valid:          true,
			StudentsCount:  1,
			ClassCount:     1,
			Sets:           []materiale.Set{{Name: "default", MaxPoints: 110, GradeMin: 3, GradeMax: 10, ExerciseCount: 1}},
			Attempts: []materiale.Attempt{{
				Class:          "2c",
				Cohort:         "prova-1",
				CohortDir:      cohortDir,
				Slug:           "mezzena-nicolò",
				DisplayName:    "Mezzena Nicolò",
				HasCorrection:  true,
				Set:            strptr("default"),
				Grade:          f64ptr(6),
				GradeMax:       f64ptr(10),
				Published:      true,
				CountInStats:   true,
				Valid:          true,
				CorrectionPath: correctionPath,
			}},
		}},
	}

	m := New(config.Default(), dir, nil)
	m.state = state
	m.loaded = true
	m.width = 150
	m.height = 45
	m.mode = ModeCorrections
	m.clampCursors()
	return m, state
}

func confirmDeletePopup(t *testing.T, m Model, titlePart string) Model {
	t.Helper()
	m = update(m, key("d"))
	if m.picker == nil || m.picker.Kind != PickerDelete {
		t.Fatalf("expected the delete confirmation, status = %q", m.status)
	}
	if !strings.Contains(m.picker.Title, titlePart) {
		t.Fatalf("popup title = %q, want something containing %q", m.picker.Title, titlePart)
	}
	return update(m, key("enter"))
}

func TestDeleteCorrectionCohortAndUndo(t *testing.T) {
	m, state := deleteTestModel(t)
	cohortDir := state.Cohorts[0].Dir

	m = confirmDeletePopup(t, m, "corrections 2c/prova-1")
	if _, err := os.Stat(cohortDir); !os.IsNotExist(err) {
		t.Fatalf("cohort directory still on disk: %v", err)
	}
	if len(m.undoStack) != 1 {
		t.Fatalf("undo stack = %d, want 1", len(m.undoStack))
	}
	if !strings.Contains(m.status, "u undoes") {
		t.Fatalf("status = %q", m.status)
	}
	if out := m.plainContent(); !strings.Contains(out, "corrections") {
		t.Fatalf("the view does not render after a delete\n%s", out)
	}

	m = update(m, key("u"))
	manifest, err := os.ReadFile(filepath.Join(cohortDir, "manifest.json"))
	if err != nil {
		t.Fatalf("manifest not restored: %v", err)
	}
	if !strings.Contains(string(manifest), `"test": "2-prova-1"`) {
		t.Fatalf("restored manifest content differs: %s", manifest)
	}
	if _, err := os.Stat(filepath.Join(cohortDir, "correzioni", "mezzena-nicolò.json")); err != nil {
		t.Fatalf("correction not restored: %v", err)
	}
	if len(m.undoStack) != 0 {
		t.Fatalf("undo stack should be empty, has %d", len(m.undoStack))
	}
	if !strings.Contains(m.status, "restored") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestDeleteStudentCorrectionAndUndo(t *testing.T) {
	m, state := deleteTestModel(t)
	m.focus = FocusRight
	m.rightCursor = m.studentIndex("mezzena-nicolò", "prova-1")
	correctionPath := *state.Cohorts[0].Students[0].CorrectionPath

	m = confirmDeletePopup(t, m, "correction Mezzena")
	if _, err := os.Stat(correctionPath); !os.IsNotExist(err) {
		t.Fatalf("correction file still on disk: %v", err)
	}

	m = update(m, key("u"))
	data, err := os.ReadFile(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"set": "default", "exercises": {"D1": {"score": 5}}}` {
		t.Fatalf("restored content differs from the original: %s", data)
	}
}

func TestDeleteWithoutCorrectionIsRefused(t *testing.T) {
	m, state := deleteTestModel(t)
	m.focus = FocusRight
	m.rightCursor = m.studentIndex("answer-only", "prova-1")

	m = update(m, key("d"))
	if m.picker != nil {
		t.Fatal("a student without corrections must not open the delete popup")
	}
	if !strings.Contains(m.status, "no correction file") {
		t.Fatalf("status = %q", m.status)
	}
	if _, err := os.Stat(*state.Cohorts[0].Students[0].CorrectionPath); err != nil {
		t.Fatalf("nothing should have been deleted: %v", err)
	}
}

func TestDeletePopupCanBeCancelled(t *testing.T) {
	m, state := deleteTestModel(t)
	m.focus = FocusRight
	m.rightCursor = m.studentIndex("mezzena-nicolò", "prova-1")
	correctionPath := *state.Cohorts[0].Students[0].CorrectionPath

	// esc closes the popup without deleting.
	m = press(m, "d")
	m = update(m, key("esc"))
	if _, err := os.Stat(correctionPath); err != nil {
		t.Fatalf("esc deleted the correction: %v", err)
	}
	if m.picker != nil || m.pendingDelete != nil {
		t.Fatal("esc must close the popup and forget the target")
	}

	// Moving to cancel and pressing enter does the same.
	m = press(m, "d", "j")
	m = update(m, key("enter"))
	if _, err := os.Stat(correctionPath); err != nil {
		t.Fatalf("cancel deleted the correction: %v", err)
	}
	if m.pendingDelete != nil {
		t.Fatal("cancel must forget the target")
	}
	if !strings.Contains(m.status, "cancelled") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestDeleteSingleGradeFileFromCorrectionsPane(t *testing.T) {
	m, state := deleteTestModel(t)
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.clampCursors()

	singlePath := state.Cohorts[1].ManifestPath
	m = confirmDeletePopup(t, m, "single grades 2c/voto-intervento")
	if _, err := os.Stat(singlePath); !os.IsNotExist(err) {
		t.Fatalf("single-grade file still on disk: %v", err)
	}

	m = update(m, key("u"))
	if _, err := os.Stat(singlePath); err != nil {
		t.Fatalf("single-grade file not restored: %v", err)
	}
}

func TestDeleteTestAndUndo(t *testing.T) {
	m, state := deleteTestModel(t)
	m.mode = ModeTests
	m.clampCursors()
	testDir := state.Tests[0].Dir

	m = confirmDeletePopup(t, m, "test 2-prova-1")
	if _, err := os.Stat(testDir); !os.IsNotExist(err) {
		t.Fatalf("test directory still on disk: %v", err)
	}

	m = update(m, key("u"))
	if _, err := os.Stat(filepath.Join(testDir, "test.json")); err != nil {
		t.Fatalf("descriptor not restored: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(testDir, "esercizio1.py"))
	if err != nil {
		t.Fatalf("exercise not restored: %v", err)
	}
	if string(data) != "# test\n" {
		t.Fatalf("restored exercise content differs: %q", data)
	}
}

func TestDeleteSingleGradeFileAndUndo(t *testing.T) {
	m, state := deleteTestModel(t)
	m.mode = ModeSingleGrades
	m.clampCursors()
	singlePath := state.Cohorts[1].ManifestPath

	m = confirmDeletePopup(t, m, "single grades 2c/voto-intervento")
	if _, err := os.Stat(singlePath); !os.IsNotExist(err) {
		t.Fatalf("single-grade file still on disk: %v", err)
	}

	m = update(m, key("u"))
	object, err := readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	entries, ok := object["mezzena-nicolò"].([]any)
	if !ok || len(entries) != 2 {
		t.Fatalf("restored entries = %#v, want the two original votes", object["mezzena-nicolò"])
	}
}

func TestDeleteSingleGradeEntryAndUndo(t *testing.T) {
	m, state := deleteTestModel(t)
	m.mode = ModeSingleGrades
	m.focus = FocusRight
	singlePath := state.Cohorts[1].ManifestPath

	// Point at the second vote of the student, whatever the sort order.
	position := -1
	for index, entry := range m.singleGradeEntries() {
		if entry.StudentKey == "mezzena-nicolò" && entry.Index == 1 {
			position = index
		}
	}
	if position < 0 {
		t.Fatal("the second vote is not listed in the right pane")
	}
	m.rightCursor = position
	m.clampCursors()

	m = confirmDeletePopup(t, m, "Mezzena Nicolò")
	object, err := readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	entries, ok := object["mezzena-nicolò"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("entries after the delete = %#v, want one", object["mezzena-nicolò"])
	}
	if entry := entries[0].(map[string]any); entry["grade"].(float64) != 10 {
		t.Fatalf("the wrong entry was removed: %#v", entries)
	}

	m = update(m, key("u"))
	object, err = readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	entries = object["mezzena-nicolò"].([]any)
	if len(entries) != 2 {
		t.Fatalf("restored entries = %#v, want two", entries)
	}
	if entry := entries[1].(map[string]any); entry["grade"].(float64) != 7 {
		t.Fatalf("the entry was not restored in its original position: %#v", entries)
	}
}

func TestDeleteGradesFromCalendarAndUndo(t *testing.T) {
	m, state := deleteTestModel(t)
	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()

	correctionPath := *state.Cohorts[0].Students[0].CorrectionPath
	singlePath := state.Cohorts[1].ManifestPath

	// The single vote: deleting it removes just its entry from the file.
	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("no class selected")
	}
	student, _ := m.selectedGradeStudent()
	for monthIndex, month := range m.gradeMonths(class) {
		for _, event := range m.gradeEvents(student, month.Key) {
			if event.Cohort == "voto-intervento" {
				m.gradesMonth = monthIndex
				m.gradesCard = 0
			}
		}
	}
	m.clampGradeCursors()
	if event, ok := m.selectedGradeEvent(); !ok || event.Cohort != "voto-intervento" {
		t.Fatalf("selected event = %#v, want the single vote", event)
	}

	m = confirmDeletePopup(t, m, "Voto di intervento")
	object, err := readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	if entries, ok := object["mezzena-nicolò"].([]any); !ok || len(entries) != 1 {
		t.Fatalf("entries after the delete = %#v, want one", object["mezzena-nicolò"])
	}

	m = update(m, key("u"))
	object, err = readJSONObject(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	if entries := object["mezzena-nicolò"].([]any); len(entries) != 2 {
		t.Fatalf("restored entries = %#v, want two", entries)
	}

	// The regular vote: deleting it removes the student's correction file.
	for monthIndex, month := range m.gradeMonths(class) {
		for cardIndex, event := range m.gradeEvents(student, month.Key) {
			if event.Cohort == "prova-1" {
				m.gradesMonth = monthIndex
				m.gradesCard = cardIndex
			}
		}
	}
	m.clampGradeCursors()
	if event, ok := m.selectedGradeEvent(); !ok || event.Cohort != "prova-1" {
		t.Fatalf("selected event = %#v, want the test vote", event)
	}

	m = confirmDeletePopup(t, m, "2-prova-1")
	if _, err := os.Stat(correctionPath); !os.IsNotExist(err) {
		t.Fatalf("correction file still on disk: %v", err)
	}

	m = update(m, key("u"))
	if _, err := os.Stat(correctionPath); err != nil {
		t.Fatalf("correction file not restored: %v", err)
	}
}

func TestUndoWithoutDeletes(t *testing.T) {
	m, _ := deleteTestModel(t)
	m = update(m, key("u"))
	if !strings.Contains(m.status, "nothing to undo") {
		t.Fatalf("status = %q", m.status)
	}
}

// Deleting a file must also close a manifest editor stashed in another pane
// on that file: saving it later would resurrect the deleted content.
func TestDeleteDropsStaleManifestEditor(t *testing.T) {
	m, state := deleteTestModel(t)
	singlePath := state.Cohorts[1].ManifestPath

	// Open the single-grade editor in pane 4, then hide it by leaving.
	m.mode = ModeSingleGrades
	m.clampCursors()
	m = update(m, key("e"))
	if m.manifest == nil || m.manifest.Path != singlePath {
		t.Fatalf("expected the single-grade editor on %s, status = %q", singlePath, m.status)
	}
	m = press(m, "1")
	if m.manifest != nil {
		t.Fatal("switching panes must stash the editor")
	}

	// The corrections pane lists the same file: delete it there.
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.clampCursors()
	m = confirmDeletePopup(t, m, "single grades 2c/voto-intervento")

	// The stashed editor must not come back.
	m = press(m, "4")
	if m.manifest != nil {
		t.Fatal("a manifest editor on the deleted file came back")
	}

	// The same applies to an open correction editor: delete its file from the
	// calendar (pane 3) while the editor is stashed in pane 1.
	m = press(m, "1")
	m.leftCursor = m.cohortIndex("2c", "prova-1")
	m.clampCursors()
	m.focus = FocusRight
	m.rightCursor = m.studentIndex("mezzena-nicolò", "prova-1")
	m = update(m, key("e"))
	if m.manifest == nil {
		t.Fatalf("expected the correction editor, status = %q", m.status)
	}
	m = press(m, "3")
	if m.manifest != nil {
		t.Fatal("switching panes must stash the editor")
	}

	m.mode = ModeGrades // already here via the number key
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()
	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("no class selected")
	}
	student, _ := m.selectedGradeStudent()
	for monthIndex, month := range m.gradeMonths(class) {
		for cardIndex, event := range m.gradeEvents(student, month.Key) {
			if event.Cohort == "prova-1" {
				m.gradesMonth = monthIndex
				m.gradesCard = cardIndex
			}
		}
	}
	m = confirmDeletePopup(t, m, "2-prova-1")

	m = press(m, "1")
	if m.manifest != nil {
		t.Fatal("a manifest editor on the deleted correction file came back")
	}
}
