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

func TestSingleGradesPaneRendersFilesAndGrades(t *testing.T) {
	m := singleGradeTestModel(t)
	out := m.View()
	for _, expected := range []string{
		"4 singles", "Single grades (1)", "2c / voto-intervento",
		"Grades · voto-intervento", "Mezzena Nicolò", "#1", "#2", "voto 10.0/10",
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
