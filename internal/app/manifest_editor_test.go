package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/runner"
	"didattica-tui/internal/ui"
)

func testExamObject() map[string]any {
	return map[string]any{
		"version":    float64(1),
		"sets":       []any{"default", "bes"},
		"max-points": map[string]any{"default": float64(10), "bes": float64(15)},
		"metadata":   map[string]any{"class": "1A", "title": "Titolo", "duration": float64(60)},
		"categories": []any{
			map[string]any{
				"id":    "E",
				"tag":   "Esercizio",
				"title": "Codice",
				"intro": "parts/E.typ",
				"exercises": []any{
					map[string]any{
						"id":          "E1",
						"file":        "parts/E1.typ",
						"answer-file": "e1.py",
						"title":       "Primo",
						"points":      float64(10),
						"difficulty":  float64(1),
					},
				},
			},
		},
	}
}

func newTestManifestEditor(t *testing.T, data map[string]any) *ManifestEditor {
	t.Helper()
	editor := &ManifestEditor{
		Path: filepath.Join(t.TempDir(), "exam.json"),
		Kind: manifestExam,
		Data: data,
		Sets: meSetList(data["sets"]),
	}
	editor.Fields = meBuildFields(editor)
	editor.clamp()
	return editor
}

func TestExamManifestEditorOpensWithE(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exam.json")
	body, err := json.Marshal(testExamObject())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}

	m := navigationModel()
	m.mode = ModeTests
	m.focus = FocusLeft
	m.state.Tests[0].DescriptorPath = path
	m.state.Tests[0].Sets = []materiale.Set{
		{Name: "default", MaxPoints: 10},
		{Name: "bes", MaxPoints: 15},
	}
	m.leftCursor = m.testIndex("2-prova-1-recupero")
	m.clampCursors()

	m = press(m, "e")
	if m.manifest == nil {
		t.Fatalf("expected the in-TUI manifest editor, status = %q", m.status)
	}
	if m.manifest.Kind != manifestExam {
		t.Fatalf("kind = %v, want exam", m.manifest.Kind)
	}
	if got := strings.Join(m.manifest.Sets, ","); got != "default,bes" {
		t.Fatalf("sets = %q, want default,bes", got)
	}

	out := m.plainContent()
	for _, expected := range []string{
		"test manifest", "HEADMATTER", "max-points", "laude-threshold",
		"CATEGORIES & EXERCISES", "E1",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("manifest editor does not contain %q\n%s", expected, out)
		}
	}

	m = press(m, "esc")
	if m.manifest != nil {
		t.Fatal("expected esc to close the manifest editor")
	}
}

func TestManifestEditorPointsMembership(t *testing.T) {
	data := testExamObject()
	editor := newTestManifestEditor(t, data)

	if err := editor.applyPoints(0, 0, "bes", "15"); err != nil {
		t.Fatal(err)
	}
	exercise := editor.exerciseMap(0, 0)
	points, ok := exercise["points"].(map[string]any)
	if !ok {
		t.Fatalf("points = %#v, want a per-set map", exercise["points"])
	}
	if points["default"] != float64(10) || points["bes"] != float64(15) {
		t.Fatalf("points = %#v", points)
	}
	if _, hasSets := exercise["sets"]; hasSets {
		t.Fatalf("sets should be inherited when every set is included: %#v", exercise["sets"])
	}

	if err := editor.applyPoints(0, 0, "bes", ""); err != nil {
		t.Fatal(err)
	}
	explicit := meSetList(exercise["sets"])
	if len(explicit) != 1 || explicit[0] != "default" {
		t.Fatalf("sets = %#v, want [default]", explicit)
	}
	if _, ok := editor.pointsForSet(0, 0, "bes"); ok {
		t.Fatal("clearing points should remove the exercise from that set")
	}
	if value, ok := editor.pointsForSet(0, 0, "default"); !ok || meNumberText(value) != "10" {
		t.Fatalf("default points = %v (%v)", value, ok)
	}
}

func TestManifestEditorLastSetIsKept(t *testing.T) {
	data := testExamObject()
	data["sets"] = []any{"default"}
	data["max-points"] = float64(10)
	editor := newTestManifestEditor(t, data)

	if err := editor.applyPoints(0, 0, "default", ""); err == nil {
		t.Fatal("expected clearing the only set to fail")
	}
}

func TestManifestEditorPerSetSharedAndIndividual(t *testing.T) {
	data := testExamObject()
	editor := newTestManifestEditor(t, data)
	var title meField
	for _, field := range editor.Fields {
		if field.Label == "title" {
			title = field
			break
		}
	}
	if title.Label == "" {
		t.Fatal("title field not found")
	}

	if err := editor.applyFieldPerSet(title, "bes", "Titolo BES"); err != nil {
		t.Fatal(err)
	}
	metadata := data["metadata"].(map[string]any)
	mapping, ok := metadata["title"].(map[string]any)
	if !ok {
		t.Fatalf("title = %#v, want a map", metadata["title"])
	}
	if mapping["default"] != "Titolo" || mapping["bes"] != "Titolo BES" {
		t.Fatalf("title map = %#v", mapping)
	}

	if err := editor.applyFieldScalar(title, "Titolo condiviso"); err != nil {
		t.Fatal(err)
	}
	if got, ok := metadata["title"].(string); !ok || got != "Titolo condiviso" {
		t.Fatalf("title = %#v, want the shared scalar", metadata["title"])
	}
}

func TestManifestEditorTotalsMismatch(t *testing.T) {
	data := testExamObject()
	editor := newTestManifestEditor(t, data)

	sum, expected, ok, mismatch := editor.setTotal("default")
	if !ok || expected == nil {
		t.Fatalf("totals = %v/%v ok=%v", sum, expected, ok)
	}
	if sum != 10 || *expected != 10 || mismatch {
		t.Fatalf("totals = %v/%v mismatch=%v, want 10/10 clean", sum, *expected, mismatch)
	}

	if err := editor.applyPoints(0, 0, "default", "8"); err != nil {
		t.Fatal(err)
	}
	sum, expected, ok, mismatch = editor.setTotal("default")
	if !ok || expected == nil || sum != 8 || *expected != 10 || !mismatch {
		t.Fatalf("totals = %v/%v mismatch=%v, want 8/10 mismatch", sum, *expected, mismatch)
	}
}

func TestManifestEditorCorrectionDescriptorFields(t *testing.T) {
	data := map[string]any{
		"set": "default",
		"exercises": map[string]any{
			"E1": map[string]any{
				"answer-file": "e1.py",
				"score":       float64(4),
			},
		},
	}
	editor := &ManifestEditor{Kind: manifestCorrectionStudent, Data: data}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	var score meField
	for _, field := range editor.Fields {
		if field.Label == "score" {
			score = field
			break
		}
	}
	if score.Label == "" {
		t.Fatal("score field not found")
	}
	if err := editor.applyFieldScalar(score, "7"); err != nil {
		t.Fatal(err)
	}
	exercises := data["exercises"].(map[string]any)
	entry := exercises["E1"].(map[string]any)
	if entry["score"] != float64(7) {
		t.Fatalf("score = %#v, want 7", entry["score"])
	}
}

func TestManifestEditorNavigationVimStyle(t *testing.T) {
	editor := newTestManifestEditor(t, testExamObject())

	editor.moveRow(3)
	editor.moveCell(1)
	editor.Row = 0
	editor.Cell = 0
	editor.clamp()

	rows := editor.rows()
	var exerciseRow = -1
	for index, row := range rows {
		if row.Kind == meRowExercise {
			exerciseRow = index
			break
		}
	}
	if exerciseRow < 0 {
		t.Fatal("exercise row not found")
	}
	editor.Row = exerciseRow
	editor.Cell = 0
	editor.clamp()
	editor.Cell = editor.cellCount(rows[exerciseRow]) - 1
	editor.clamp()
	if editor.Cell != 3 {
		t.Fatalf("last cell = %d, want 3 (id, title, default, bes)", editor.Cell)
	}
	if editor.activeSetName() != "bes" {
		t.Fatalf("active set = %q, want bes", editor.activeSetName())
	}
}

func TestManifestEditorKeyFlowEditsPoints(t *testing.T) {
	path := filepath.Join(t.TempDir(), "exam.json")
	body, err := json.Marshal(testExamObject())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	editor := &ManifestEditor{Path: path, Kind: manifestExam, Data: data, Sets: meSetList(data["sets"])}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 140
	m.height = 45

	rows := editor.rows()
	exerciseRow := -1
	for index, row := range rows {
		if row.Kind == meRowExercise {
			exerciseRow = index
			break
		}
	}
	if exerciseRow < 0 {
		t.Fatal("exercise row not found")
	}
	editor.Row = exerciseRow
	editor.Cell = 3 // points for "bes"
	editor.clamp()

	m = press(m, "i")
	if m.manifest == nil || !m.manifest.Editing {
		t.Fatalf("expected editing, status = %q", m.status)
	}
	m.manifest.EditValue = "15"
	m = press(m, "enter")

	written, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	categories := written["categories"].([]any)
	category := categories[0].(map[string]any)
	exercises := category["exercises"].([]any)
	exercise := exercises[0].(map[string]any)
	points, ok := exercise["points"].(map[string]any)
	if !ok {
		t.Fatalf("points = %#v, want a map", exercise["points"])
	}
	if points["bes"] != float64(15) {
		t.Fatalf("bes points = %#v, want 15", points["bes"])
	}

	// o opens the per-set popup on the same cell.
	m = press(m, "o")
	if m.manifest == nil || !m.manifest.SetPopup {
		t.Fatal("o should open the per-set popup")
	}
	m = press(m, "esc")
	if m.manifest == nil || m.manifest.SetPopup {
		t.Fatal("esc should close the per-set popup")
	}
}

func TestManifestEditorCorrectionsLeftOpensManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	raw := []byte("{\n\t\"version\": 1,\n\t\"test\": \"2-prova-1\",\n\t\"date\": \"2026-11-12\"\n}\n")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	m := navigationModel()
	m.mode = ModeCorrections
	m.focus = FocusLeft
	m.state.Cohorts[0].ManifestPath = path
	m = press(m, "e")
	if m.manifest == nil {
		t.Fatalf("expected manifest editor, status = %q", m.status)
	}
	if m.manifest.Kind != manifestCorrection {
		t.Fatalf("kind = %v, want correction manifest", m.manifest.Kind)
	}
	out := m.plainContent()
	for _, expected := range []string{"MANIFEST", "test", "date", "grade-rounding"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("correction manifest editor does not contain %q\n%s", expected, out)
		}
	}
	for _, hidden := range []string{"$schema", "version", "test-json", "tests-root", "answer-folder", "import-answers"} {
		if strings.Contains(out, hidden) {
			t.Fatalf("advanced field %q should be hidden by default\n%s", hidden, out)
		}
	}
	m = press(m, "a")
	out = m.plainContent()
	for _, expected := range []string{"$schema", "version", "tests-root", "answer-folder", "import-answers"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("advanced field %q should be visible after a\n%s", expected, out)
		}
	}
}

func TestManifestEditorSectionBannerRendering(t *testing.T) {
	editor := newTestManifestEditor(t, testExamObject())
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45
	m.loaded = true

	out := m.plainContent()
	for _, expected := range []string{
		"▸ E · Esercizio — Codice", // section banner instead of a grid row
		"─┼─",                      // grid rule under the header
		"TOTAL",
		"10/10", // default points vs max-points
		"10/15", // bes points vs max-points
		"active set · default",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("table render missing %q\n%s", expected, out)
		}
	}

	// Selecting a banner keeps every field on one line and swaps the glyph.
	rows := editor.rows()
	for index, row := range rows {
		if row.Kind == meRowCategory {
			editor.Row = index
			editor.Cell = 1 // tag
			editor.clamp()
			break
		}
	}
	out = m.plainContent()
	if !strings.Contains(out, "▌ E · Esercizio — Codice") {
		t.Fatalf("selected banner not rendered:\n%s", out)
	}

	// Optional columns extend the banner with the intro and sets fields.
	editor.ShowOptional = true
	editor.clamp()
	out = m.plainContent()
	if !strings.Contains(out, "intro parts/E.typ") || !strings.Contains(out, "sets all") {
		t.Fatalf("banner optional fields missing:\n%s", out)
	}
}

func TestManifestEditorGridRulesAlignWithSeparators(t *testing.T) {
	editor := newTestManifestEditor(t, testExamObject())
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45
	m.loaded = true
	m.status = ""

	out := m.plainContent()

	type gridLine struct {
		kind  string
		index []int
	}
	var parsed []gridLine
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.Contains(line, "Primo"): // the exercise row
			parsed = append(parsed, gridLine{"row", meLineIndexes(line, '│')})
		case strings.HasPrefix(strings.TrimLeft(line, " │"), "──") && strings.Contains(line, "┼"):
			parsed = append(parsed, gridLine{"rule", meLineIndexes(line, '┼')})
		case strings.Contains(line, "▸"):
			parsed = append(parsed, gridLine{"banner", meLineIndexes(line, '┼')})
		}
	}

	var bars []int
	rules := 0
	for _, item := range parsed {
		if item.kind == "row" {
			bars = item.index
		}
	}
	if len(bars) == 0 {
		t.Fatal("exercise row not found in the rendered view")
	}
	for _, item := range parsed {
		switch item.kind {
		case "rule":
			rules++
			if !meSameIndexes(item.index, bars) {
				t.Fatalf("grid rule junctions %v do not sit on the row separators %v", item.index, bars)
			}
		case "banner":
			for _, x := range item.index {
				if !meContainsInt(bars, x) {
					t.Fatalf("banner junction %d not aligned with row separators %v", x, bars)
				}
			}
		}
	}
	if rules < 2 {
		t.Fatalf("expected the header and total rules, found %d", rules)
	}
}

func meLineIndexes(line string, char rune) []int {
	var out []int
	for index, value := range []rune(line) {
		if value == char {
			out = append(out, index)
		}
	}
	return out
}

func meSameIndexes(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func meContainsInt(values []int, target int) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func TestManifestEditorSubstituteStartsEmptyAndEscKeepsValue(t *testing.T) {
	data := testExamObject()
	editor := newTestManifestEditor(t, data)
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45

	// Row 0 is the metadata title, a per-set text field.
	editor.Row = 0
	editor.Cell = 1
	editor.clamp()
	original := editor.fieldEditText(editor.Fields[0])
	if original == "" {
		t.Fatal("expected a non-empty original title")
	}

	m = press(m, "s")
	if !editor.Editing {
		t.Fatal("s should start editing")
	}
	if editor.EditValue != "" {
		t.Fatalf("substitute prompt = %q, want empty", editor.EditValue)
	}

	m = press(m, "esc")
	if editor.Editing {
		t.Fatal("esc should stop editing")
	}
	if got := editor.fieldEditText(editor.Fields[0]); got != original {
		t.Fatalf("value after esc = %q, want the original %q", got, original)
	}

	// i still pre-fills the current value.
	m = press(m, "i")
	if editor.EditValue != original {
		t.Fatalf("edit prompt = %q, want %q", editor.EditValue, original)
	}
}

func TestManifestEditorGoToExerciseOpensFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "parts"), 0o755); err != nil {
		t.Fatal(err)
	}
	exercisePath := filepath.Join(dir, "parts", "E1.typ")
	if err := os.WriteFile(exercisePath, []byte("#ex 1"), 0o644); err != nil {
		t.Fatal(err)
	}

	editor := newTestManifestEditor(t, testExamObject())
	editor.Path = filepath.Join(dir, "exam.json")
	m := New(config.Default(), dir, runner.New(config.Default(), dir))
	m.manifest = editor
	m.width = 120
	m.height = 45

	exerciseRow := -1
	for index, row := range editor.rows() {
		if row.Kind == meRowExercise {
			exerciseRow = index
			break
		}
	}
	if exerciseRow < 0 {
		t.Fatal("exercise row not found")
	}
	editor.Row = exerciseRow
	editor.clamp()

	m = press(m, "g", "e")
	if !strings.Contains(m.manifest.Status, "editing") {
		t.Fatalf("ge status = %q", m.manifest.Status)
	}

	editor.Row = 0
	editor.clamp()
	m = press(m, "g", "e")
	if !strings.Contains(m.manifest.Status, "select an exercise") {
		t.Fatalf("ge on a non-exercise row status = %q", m.manifest.Status)
	}
}

func TestCorrectionEditorCompactExerciseFields(t *testing.T) {
	data := map[string]any{
		"set": "default",
		"exercises": map[string]any{
			"E1": map[string]any{
				"answer-file": "e1.py",
				"score":       float64(4),
				"comment":     "ok",
			},
		},
	}
	editor := &ManifestEditor{Kind: manifestCorrectionStudent, Data: data}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	labels := func() map[string]bool {
		out := make(map[string]bool)
		for _, field := range editor.Fields {
			if field.Group == "EXERCISE E1" {
				out[field.Label] = true
			}
		}
		return out
	}

	got := labels()
	for _, expected := range []string{"score", "comment"} {
		if !got[expected] {
			t.Fatalf("compact correction editor is missing %q: %v", expected, got)
		}
	}
	for _, hidden := range []string{"answer-file", "import-answer", "import-answers"} {
		if got[hidden] {
			t.Fatalf("compact correction editor should hide %q: %v", hidden, got)
		}
	}

	editor.toggleOptional()
	got = labels()
	for _, expected := range []string{"answer-file", "import-answer", "import-answers", "score", "comment"} {
		if !got[expected] {
			t.Fatalf("expanded correction editor is missing %q: %v", expected, got)
		}
	}
}

func TestCorrectionEditorMultilineCommentEditing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "correzione.json")
	data := map[string]any{
		"set": "default",
		"exercises": map[string]any{
			"E1": map[string]any{
				"score":   float64(4),
				"comment": "prima\nseconda",
			},
		},
	}
	editor := &ManifestEditor{Path: path, Kind: manifestCorrectionStudent, Data: data}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	commentRow := correctionFieldRow(t, editor, "comment")
	editor.Row = commentRow
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	if !editor.Editing || !editor.EditMultiline {
		t.Fatal("comment should open a multiline editor")
	}
	if editor.EditCursor != len([]rune("prima\nseconda")) {
		t.Fatalf("cursor = %d, want the end of the value", editor.EditCursor)
	}

	// Move to the first line and insert text at its end.
	editor.moveEditLine(-1)
	editor.insertEditText("!")
	editor.commit()

	written, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	exercise := written["exercises"].(map[string]any)["E1"].(map[string]any)
	if got, _ := exercise["comment"].(string); got != "prima!\nseconda" {
		t.Fatalf("comment = %q, want %q", got, "prima!\nseconda")
	}
}

func TestCorrectionCommentIsMultiline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "correzione.json")
	editor := &ManifestEditor{
		Path: path,
		Kind: manifestCorrectionStudent,
		Data: map[string]any{
			"set":     "default",
			"comment": "prima\nseconda",
		},
	}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	commentRow := -1
	for index, row := range editor.rows() {
		if row.Kind != meRowField {
			continue
		}
		field := editor.Fields[row.Field]
		if field.Label == "comment" && field.Group == "DESCRIPTOR" {
			commentRow = index
			break
		}
	}
	if commentRow < 0 {
		t.Fatal("correction comment field not found")
	}
	editor.Row = commentRow
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	if !editor.Editing || !editor.EditMultiline {
		t.Fatal("correction comment should open a multiline editor")
	}

	editor.moveEditLine(-1)
	editor.insertEditText("!")
	editor.commit()

	written, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := written["comment"].(string); got != "prima!\nseconda" {
		t.Fatalf("comment = %q, want %q", got, "prima!\nseconda")
	}
}

func TestCorrectionEditorTextCursorMovesWithArrows(t *testing.T) {
	editor := newTestManifestEditor(t, testExamObject())
	editor.Row = 0 // metadata title
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	original := editor.EditValue
	if original == "" {
		t.Fatal("expected a non-empty title")
	}

	editor.moveEditRune(-1)
	editor.insertEditText("X")
	runes := []rune(original)
	want := string(runes[:len(runes)-1]) + "X" + string(runes[len(runes)-1:])
	if editor.EditValue != want {
		t.Fatalf("value = %q, want %q", editor.EditValue, want)
	}
	if editor.EditCursor != len(runes) {
		t.Fatalf("cursor = %d, want %d", editor.EditCursor, len(runes))
	}
}

func TestCorrectionEditorShowsScoreSummary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "correzione.json")
	state := materiale.State{
		Version: 1,
		Cohorts: []materiale.Cohort{{
			Class:    "2c",
			Name:     "prova-1",
			TestName: strptr("2-prova-1"),
			Manifest: &materiale.Manifest{
				GradeRangeMin: 3,
				GradeRangeMax: 10,
				GradeHardMin:  f64ptr(6),
				GradeHardMax:  f64ptr(10),
			},
			Students: []materiale.Student{{
				Slug:           "mezzena-nicolò",
				DisplayName:    "Mezzena Nicolò",
				Class:          "2c",
				Cohort:         "prova-1",
				HasCorrection:  true,
				CorrectionPath: strptr(path),
				MaxPoints:      f64ptr(110),
			}},
		}},
		Tests: []materiale.Test{{
			Name: "2-prova-1",
			Sets: []materiale.Set{{
				Name: "default", MaxPoints: 110, LaudeThreshold: 110,
			}},
		}},
	}
	editor := &ManifestEditor{
		Path: path,
		Kind: manifestCorrectionStudent,
		Data: map[string]any{
			"set":       "default",
			"exercises": map[string]any{"E1": map[string]any{"score": float64(45)}},
		},
	}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = state
	m.loaded = true
	m.width = 120
	m.height = 45
	m.manifest = editor

	// 45/110 converts to 5.9, is raised to the minimum of 6 and rounded.
	out := m.plainContent()
	for _, expected := range []string{
		"SCORE SUMMARY", "points     45 / 110", "converted  5.9",
		"final      6.0 ↑", "converted 5.9; raised to the minimum of 6.0",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("summary missing %q\n%s", expected, out)
		}
	}

	// The summary follows the editor data, without a snapshot reload.
	entry := editor.Data["exercises"].(map[string]any)["E1"].(map[string]any)
	entry["score"] = float64(110)
	out = m.plainContent()
	if !strings.Contains(out, "points     110 / 110") || !strings.Contains(out, "final      10.0") {
		t.Fatalf("the summary did not follow the edited score\n%s", out)
	}

	// A manual override wins over the bounds and is rounded as well.
	editor.Data["grade-override"] = []any{float64(9.7), "orale"}
	out = m.plainContent()
	if !strings.Contains(out, "final      9.5 ◆") || !strings.Contains(out, "set manually: orale") {
		t.Fatalf("the override is not reported next to the grade\n%s", out)
	}
}

// The exercise column must survive the TOTAL row too: its set columns are
// offset by one, so it must not share the exercise slot.
func TestManifestEditorKeepsColumnAcrossTotalRow(t *testing.T) {
	editor := newTestManifestEditor(t, testExamObject())
	rows := editor.rows()
	exerciseRow, totalRow := -1, -1
	for index, row := range rows {
		if row.Kind == meRowExercise && exerciseRow < 0 {
			exerciseRow = index
		}
		if row.Kind == meRowTotal {
			totalRow = index
		}
	}
	if exerciseRow < 0 || totalRow < 0 {
		t.Fatal("exercise or total row not found")
	}

	editor.Row = exerciseRow
	editor.Cell = 3 // bes points
	editor.clamp()
	editor.moveRow(1) // onto the TOTAL row
	if editor.Row != totalRow {
		t.Fatalf("row %d is not the total row", editor.Row)
	}
	if editor.ExerciseCell != 3 {
		t.Fatalf("exercise slot while on the total row = %d, want 3", editor.ExerciseCell)
	}
	editor.moveRow(-1)
	if editor.Cell != 3 {
		t.Fatalf("column after crossing the total row = %d, want 3", editor.Cell)
	}
}

func TestManifestEditorGKeepsExerciseColumn(t *testing.T) {
	editor := newTestManifestEditor(t, testExamObject())
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45

	rows := editor.rows()
	exerciseRow := -1
	for index, row := range rows {
		if row.Kind == meRowExercise {
			exerciseRow = index
			break
		}
	}
	editor.Row = exerciseRow
	editor.Cell = 3 // bes points
	editor.clamp()

	m = press(m, "G") // jump to the last row (the TOTAL)
	if editor.Cell != 0 {
		t.Fatalf("G should land on the total label, got cell %d", editor.Cell)
	}
	if editor.ExerciseCell != 3 {
		t.Fatalf("G must not clobber the exercise slot, got %d", editor.ExerciseCell)
	}
	m = press(m, "k") // back up to the exercise row
	if editor.Cell != 3 {
		t.Fatalf("column after G and k = %d, want 3", editor.Cell)
	}
}

func newTestCorrectionEditor(t *testing.T, comment string) *ManifestEditor {
	t.Helper()
	editor := &ManifestEditor{
		Path: filepath.Join(t.TempDir(), "correzione.json"),
		Kind: manifestCorrectionStudent,
		Data: map[string]any{
			"set": "default",
			"exercises": map[string]any{
				"E1": map[string]any{"score": float64(4), "comment": comment},
			},
		},
	}
	editor.Fields = meBuildFields(editor)
	editor.clamp()
	return editor
}

func correctionFieldRow(t *testing.T, editor *ManifestEditor, label string) int {
	t.Helper()
	first := -1
	for index, row := range editor.rows() {
		if row.Kind != meRowField || editor.Fields[row.Field].Label != label {
			continue
		}
		if first < 0 {
			first = index
		}
		// "comment" exists both at the descriptor top level and inside every
		// exercise group. The helper is used by the exercise-comment tests, so
		// prefer the exercise field when the label is ambiguous.
		if strings.HasPrefix(editor.Fields[row.Field].Group, "EXERCISE ") {
			return index
		}
	}
	if first < 0 {
		t.Fatalf("field %q not found", label)
	}
	return first
}

func TestAdditionalEditorCommentsAreMultiline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voto-intervento.json")
	data := map[string]any{
		"date":  "2026-12-05",
		"title": "Voto di intervento",
		"mezzena-nicolò": []any{
			map[string]any{"grade": float64(8), "comment": "riga", "annotation": "nota"},
		},
	}
	if err := writeJSONObject(path, data); err != nil {
		t.Fatal(err)
	}
	editor := &ManifestEditor{Path: path, Kind: manifestAdditional, Data: data}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	var comment, annotation meField
	for _, field := range editor.Fields {
		if field.Group == "" {
			continue
		}
		switch field.Label {
		case "comment":
			comment = field
		case "annotation":
			annotation = field
		}
	}
	if comment.Label == "" || annotation.Label == "" {
		t.Fatal("per-student comment/annotation fields not found")
	}
	if !comment.Multiline || !annotation.Multiline {
		t.Fatalf("comment multiline=%v annotation multiline=%v, want both", comment.Multiline, annotation.Multiline)
	}

	// The comment opens a real multiline box when edited.
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 120
	m.height = 45
	m.manifest = editor
	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	m = press(m, "i")
	if !editor.Editing || !editor.EditMultiline {
		t.Fatalf("expected the multiline editor, status = %q", m.status)
	}
	m = update(m, key("shift+enter")) // insert a newline
	m = press(m, "s", "e", "c", "o", "n", "d", "a")
	m = update(m, key("enter"))
	if editor.Editing {
		t.Fatalf("enter should commit, status = %q", editor.Status)
	}
	written, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := written["mezzena-nicolò"].([]any)[0].(map[string]any)
	if got, _ := entry["comment"].(string); got != "riga\nseconda" {
		t.Fatalf("comment = %q, want %q", got, "riga\nseconda")
	}
}

func TestCorrectionEditorMultilineEditBoxRenders(t *testing.T) {
	editor := newTestCorrectionEditor(t, "prima\nseconda")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 120
	m.height = 45
	m.manifest = editor

	commentRow := correctionFieldRow(t, editor, "comment")
	editor.Row = commentRow
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()

	out := m.plainContent()
	for _, expected := range []string{"╭─ comment", "│ prima", "│ seconda", "╰"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("multiline edit box missing %q\n%s", expected, out)
		}
	}
}

// TestSectionSnapKeys exercises the section-snapping bindings through real
// bubbletea key messages, including the alt alternates.
func TestSectionSnapKeys(t *testing.T) {
	data := map[string]any{
		"set": "default",
		"exercises": map[string]any{
			"E1": map[string]any{"score": float64(1)},
			"E2": map[string]any{"score": float64(2)},
		},
	}
	editor := &ManifestEditor{Kind: manifestCorrectionStudent, Data: data}
	editor.Fields = meBuildFields(editor)
	editor.clamp()
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45

	groupAt := func() string {
		rows := editor.rows()
		if editor.Row < 0 || editor.Row >= len(rows) || rows[editor.Row].Kind != meRowField {
			return ""
		}
		return editor.Fields[rows[editor.Row].Field].Group
	}

	for _, value := range []string{"ctrl+d", "ctrl+d", "ctrl+u", "alt+d"} {
		next, _ := m.Update(key(value))
		m = next.(Model)
	}
	if got := groupAt(); got != "EXERCISE E2" {
		t.Fatalf("group after ctrl+d, ctrl+d, ctrl+u, alt+d = %q, want EXERCISE E2", got)
	}

	next, _ := m.Update(key("alt+u"))
	m = next.(Model)
	if got := groupAt(); got != "EXERCISE E1" {
		t.Fatalf("group after alt+u = %q, want EXERCISE E1", got)
	}
}

func TestMultilineEditCtrlUDMovesLines(t *testing.T) {
	editor := newTestCorrectionEditor(t, "prima\nseconda")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45

	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	line, _ := editor.editLineColumn()
	if line != 1 {
		t.Fatalf("cursor starts on line %d, want 1", line)
	}

	next, _ := m.Update(key("ctrl+u"))
	m = next.(Model)
	if line, _ = editor.editLineColumn(); line != 0 {
		t.Fatalf("ctrl+u moved to line %d, want 0", line)
	}
	next, _ = m.Update(key("ctrl+d"))
	m = next.(Model)
	if line, _ = editor.editLineColumn(); line != 1 {
		t.Fatalf("ctrl+d moved to line %d, want 1", line)
	}
}

// Bubble Tea v2 renders the space key as "space" (v1 used " "), so the
// tri-state publish cycle must keep working through a real v2 key message.
func TestSpaceCyclesPublishField(t *testing.T) {
	if got := key("space").String(); got != "space" {
		t.Fatalf("v2 space key string = %q, want space", got)
	}
	editor := newTestCorrectionEditor(t, "")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45

	editor.Row = correctionFieldRow(t, editor, "publish")
	editor.Cell = 0
	editor.clamp()

	next, _ := m.Update(key("space"))
	m = next.(Model)
	value, ok := editor.Data["publish"].(string)
	if !ok || value != "grade-only" {
		t.Fatalf("space did not cycle publish to grade-only: %#v", editor.Data["publish"])
	}
}

func TestSpaceKeyTypesSpacesInFields(t *testing.T) {
	editor := newTestCorrectionEditor(t, "prima")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45

	// Single-line field.
	editor.Row = correctionFieldRow(t, editor, "set")
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	m = update(m, key("space"))
	if editor.EditValue != "default " {
		t.Fatalf("single-line value = %q, want a trailing space", editor.EditValue)
	}

	// Multiline field.
	editor.Editing = false
	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	m = update(m, key("space"))
	if editor.EditValue != "prima " {
		t.Fatalf("multiline value = %q, want a trailing space", editor.EditValue)
	}
}

func TestFieldRowsKeepCursorOnValueColumn(t *testing.T) {
	editor := newTestCorrectionEditor(t, "")
	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 0
	editor.clamp()
	if editor.Cell != 1 {
		t.Fatalf("field row cursor starts on cell %d, want the value column", editor.Cell)
	}

	editor.moveCell(-1)
	if editor.Cell != 1 {
		t.Fatalf("left on a field row moved to cell %d, want the value column", editor.Cell)
	}
	editor.moveCell(1)
	if editor.Cell != 1 {
		t.Fatalf("right on a field row moved to cell %d, want the value column", editor.Cell)
	}
	editor.moveRow(1)
	if editor.Cell != 1 {
		t.Fatalf("moving to the next field row landed on cell %d, want the value column", editor.Cell)
	}

	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45
	m = update(m, key("0"))
	if editor.Cell != 1 {
		t.Fatalf("0 on a field row landed on cell %d, want the value column", editor.Cell)
	}
}

func TestEditCursorDoesNotShiftText(t *testing.T) {
	editor := newTestCorrectionEditor(t, "abcdef")
	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	editor.EditCursor = 3

	lines, _ := editor.renderEditLines(20)
	raw := strings.Join(lines, "\n")
	plain := ansi.Strip(raw)
	if !strings.Contains(plain, "abcdef") {
		t.Fatalf("edited text was shifted or broken: %q", plain)
	}
	if strings.Contains(plain, "▌") {
		t.Fatalf("the edit box still inserts a bar cursor: %q", plain)
	}
	if !strings.Contains(raw, ui.Cursor.Render("d")) {
		t.Fatalf("the cursor is not drawn in place on %q", "d")
	}
}

func TestManifestEditorCWatchesTestAndCorrection(t *testing.T) {
	testPath := filepath.Join(t.TempDir(), "test.json")
	body, err := json.Marshal(testExamObject())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(testPath, body, 0o644); err != nil {
		t.Fatal(err)
	}
	m := navigationModel()
	m.state.Tests = append(m.state.Tests, materiale.Test{
		Name:           "watch-me",
		DescriptorPath: testPath,
		Sets: []materiale.Set{
			{Name: "default", Source: "// default source"},
			{Name: "bes", Source: "// bes source"},
		},
	})
	opened, _ := m.openExamManifest(&m.state.Tests[len(m.state.Tests)-1])
	m = opened.(Model)
	next, cmd := m.Update(key("c"))
	m = next.(Model)
	if cmd == nil || !strings.Contains(m.status, "compiling test") {
		t.Fatalf("c on a test manifest should compile/watch it, status = %q", m.status)
	}

	editor := newTestCorrectionEditor(t, "")
	m.state.Cohorts[0].Students[0].CorrectionPath = strptr(editor.Path)
	m.state.Cohorts[0].Students[0].CorrectionSource = strptr("// correction source")
	m.manifest = editor
	next, cmd = m.Update(key("c"))
	m = next.(Model)
	if cmd == nil || !strings.Contains(editor.Status, "compiling correction") {
		t.Fatalf("c on a correction manifest should compile/watch it, status = %q", m.status)
	}
}

func TestManifestKeyOpensCorrespondingManifest(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "manifest.json")
	correctionPath := filepath.Join(dir, "correzione.json")
	if err := os.WriteFile(manifestPath, []byte(`{"test":"2-prova-1","date":"2026-10-29"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(correctionPath, []byte(`{"set":"default"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	state := materiale.State{
		Version: 1,
		Cohorts: []materiale.Cohort{{
			Class:        "2c",
			Name:         "prova-1",
			Dir:          dir,
			ManifestPath: manifestPath,
			Valid:        true,
			Manifest:     &materiale.Manifest{Test: strptr("2-prova-1"), Date: strptr("2026-10-29"), Publish: true},
			Students: []materiale.Student{{
				Slug:           "mezzena-nicolò",
				DisplayName:    "Mezzena Nicolò",
				Class:          "2c",
				Cohort:         "prova-1",
				HasCorrection:  true,
				CorrectionPath: strptr(correctionPath),
				Valid:          true,
			}},
		}},
	}
	data, err := readJSONObject(correctionPath)
	if err != nil {
		t.Fatal(err)
	}
	editor := &ManifestEditor{Path: correctionPath, Kind: manifestCorrectionStudent, Data: data}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	m := New(config.Default(), dir, nil)
	m.state = state
	m.loaded = true
	m.width = 120
	m.height = 45
	m.manifest = editor

	m = press(m, "m")
	if m.manifest == nil || m.manifest.Kind != manifestCorrection {
		t.Fatalf("m should open the cohort manifest, status = %q", m.status)
	}
	if m.manifest.Path != manifestPath {
		t.Fatalf("manifest path = %q, want %q", m.manifest.Path, manifestPath)
	}
}

func TestManifestKeyOpensSingleGradeCohortManifest(t *testing.T) {
	m := singleGradeTestModel(t)
	m.focus = FocusRight
	m.rightCursor = 0
	m = update(m, key("e"))
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("expected the single-grade editor, status = %q", m.status)
	}

	m = press(m, "m")
	if m.manifest == nil || m.manifest.Kind != manifestAdditional {
		t.Fatalf("m should open the cohort manifest, status = %q", m.status)
	}
	if m.manifest.Path != m.state.Cohorts[0].ManifestPath {
		t.Fatalf("cohort manifest path = %q", m.manifest.Path)
	}
	if _, ok := m.manifest.Data["mezzena-nicolò"]; !ok {
		t.Fatal("the cohort manifest editor lost the student entries")
	}
}

func TestManifestFinderJumpsToRows(t *testing.T) {
	data := map[string]any{
		"set": "default",
		"exercises": map[string]any{
			"E1": map[string]any{"score": float64(1)},
			"E2": map[string]any{"score": float64(2)},
		},
	}
	editor := &ManifestEditor{Kind: manifestCorrectionStudent, Data: data}
	editor.Fields = meBuildFields(editor)
	editor.clamp()
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 120
	m.height = 45
	m.manifest = editor

	m = press(m, "/")
	if m.finder == nil || !m.finder.Manifest {
		t.Fatal("/ should open the manifest row finder")
	}
	out := m.plainContent()
	if !strings.Contains(out, "Find ·") {
		t.Fatalf("the finder overlay is not rendered over the editor\n%s", out)
	}

	m = press(m, "E", "2")
	m = update(m, key("enter"))
	if m.finder != nil {
		t.Fatal("enter should close the finder after the jump")
	}
	rows := editor.rows()
	if editor.Row < 0 || editor.Row >= len(rows) || rows[editor.Row].Kind != meRowField {
		t.Fatalf("jump landed outside the field rows: %d", editor.Row)
	}
	if got := editor.Fields[rows[editor.Row].Field].Group; got != "EXERCISE E2" {
		t.Fatalf("jump landed in %q, want EXERCISE E2", got)
	}
}

func TestManifestFinderDoesNotStealTyping(t *testing.T) {
	editor := newTestCorrectionEditor(t, "nota")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 120
	m.height = 45

	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	m = press(m, "i")
	m = press(m, "/")
	if !editor.Editing {
		t.Fatal("the edit should still be open")
	}
	if !strings.HasSuffix(editor.EditValue, "/") {
		t.Fatalf("slash was not typed into the value: %q", editor.EditValue)
	}
}

func TestEditorScrollOffsetCentersTheCursor(t *testing.T) {
	const capacity = 13
	const lineCount = 40

	// Top of the content: start at the first line.
	if got := editorScrollOffset(0, capacity, lineCount); got != 0 {
		t.Fatalf("offset at 0 = %d, want 0", got)
	}
	// The upper half still shows the first lines.
	if got := editorScrollOffset(capacity/2, capacity, lineCount); got != 0 {
		t.Fatalf("offset at the middle threshold = %d, want 0", got)
	}
	// Middle of a long editor: the cursor stays centered instead of being
	// glued to the bottom edge of the box (the old bottom-pin behaviour).
	offset := editorScrollOffset(26, capacity, lineCount)
	if offset != 26-capacity/2 {
		t.Fatalf("offset at 26 = %d, want %d", offset, 26-capacity/2)
	}
	if relative := 26 - offset; relative != capacity/2 {
		t.Fatalf("cursor sits at viewport row %d, want %d", relative, capacity/2)
	}
	// The very end still shows the last lines.
	if got := editorScrollOffset(lineCount-1, capacity, lineCount); got != lineCount-capacity {
		t.Fatalf("offset at the end = %d, want %d", got, lineCount-capacity)
	}
	// Short content never scrolls.
	if got := editorScrollOffset(5, capacity, 10); got != 0 {
		t.Fatalf("offset in short content = %d, want 0", got)
	}
}

// Every publish-related property of the backend schemas must be reachable
// from the integrated editors. Correction descriptors have no per-student
// publish key at all: their votes inherit the cohort manifest flags.
func TestCorrectionEditorsExposeEveryPublishProperty(t *testing.T) {
	fieldLabels := func(editor *ManifestEditor) map[string]bool {
		out := make(map[string]bool)
		for _, field := range editor.Fields {
			out[field.Label] = true
		}
		return out
	}

	manifest := &ManifestEditor{Kind: manifestCorrection, Data: map[string]any{}}
	manifest.Fields = meBuildFields(manifest)
	labels := fieldLabels(manifest)
	if !labels["publish"] || !labels["force-publish"] {
		t.Fatalf("the manifest editor must expose publish and force-publish: %v", labels)
	}

	student := newTestCorrectionEditor(t, "")
	if labels := fieldLabels(student); !labels["publish"] {
		t.Fatalf("the correction editor must expose the per-correction publish override: %v", labels)
	}

	single := &ManifestEditor{
		Kind:       manifestSingleGrade,
		Path:       filepath.Join(t.TempDir(), "voto.json"),
		Data:       map[string]any{"date": "2026-12-05", "title": "Voto"},
		StudentKey: "student",
		EntryIndex: 0,
	}
	single.Fields = meBuildFields(single)
	if !fieldLabels(single)["publish"] {
		t.Fatal("the single-grade editor must expose the per-entry publish override")
	}
}

// A long comment must be fully visible: wrapped across lines in the table and
// in the edit box, never cut with an ellipsis.
func TestLongCommentIsNeverTruncated(t *testing.T) {
	head := strings.Repeat("commento lunghissimo ", 7) // ~168 cells
	tail := "FINE DEL COMMENTO"
	editor := newTestCorrectionEditor(t, head+tail)
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.status = "" // the default "loading…" status carries its own ellipsis
	m.width = 170
	m.height = 45
	m.manifest = editor

	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()

	out := m.plainContent()
	if strings.Contains(out, "…") {
		t.Fatalf("the long comment is still truncated with an ellipsis\n%s", out)
	}
	if !strings.Contains(out, head[:40]) || !strings.Contains(out, tail) {
		t.Fatalf("the table does not show the whole comment\n%s", out)
	}

	editor.startEdit()
	out = m.plainContent()
	if strings.Contains(out, "…") {
		t.Fatalf("the edit box truncates the comment with an ellipsis\n%s", out)
	}
	if !strings.Contains(out, head[:40]) || !strings.Contains(out, tail) {
		t.Fatalf("the edit box does not show the whole comment\n%s", out)
	}
	if !strings.Contains(out, "MENTO ") {
		t.Fatalf("the cursor is not at the end of the comment\n%s", out)
	}
	if !strings.Contains(m.renderContent(), ui.Cursor.Render(" ")) {
		t.Fatal("the edit box does not draw a block cursor")
	}
}

func TestManifestEditorSectionSnapping(t *testing.T) {
	data := map[string]any{
		"set": "default",
		"exercises": map[string]any{
			"E1": map[string]any{"score": float64(1)},
			"E2": map[string]any{"score": float64(2)},
		},
	}
	editor := &ManifestEditor{Kind: manifestCorrectionStudent, Data: data}
	editor.Fields = meBuildFields(editor)
	editor.clamp()

	groupAt := func() string {
		rows := editor.rows()
		if editor.Row < 0 || editor.Row >= len(rows) || rows[editor.Row].Kind != meRowField {
			return ""
		}
		return editor.Fields[rows[editor.Row].Field].Group
	}

	editor.Row = 0
	editor.clamp()
	editor.moveSection(1)
	if got := groupAt(); got != "EXERCISE E1" {
		t.Fatalf("first ctrl+d group = %q, want EXERCISE E1", got)
	}
	editor.moveSection(1)
	if got := groupAt(); got != "EXERCISE E2" {
		t.Fatalf("second ctrl+d group = %q, want EXERCISE E2", got)
	}
	editor.moveSection(-1)
	if got := groupAt(); got != "EXERCISE E1" {
		t.Fatalf("ctrl+u group = %q, want EXERCISE E1", got)
	}
}

func TestManifestEditorKeepsColumnAcrossSections(t *testing.T) {
	data := testExamObject()
	categories := data["categories"].([]any)
	data["categories"] = append(categories, map[string]any{
		"id":    "S",
		"tag":   "Snippet",
		"title": "Lettura",
		"intro": "parts/S.typ",
		"exercises": []any{
			map[string]any{
				"id":          "S1",
				"file":        "parts/S1.typ",
				"answer-file": "s1.txt",
				"title":       "Frammento",
				"points":      float64(10),
				"difficulty":  float64(2),
			},
		},
	})
	editor := newTestManifestEditor(t, data)

	var categoryRows, exerciseRows []int
	for index, row := range editor.rows() {
		switch row.Kind {
		case meRowCategory:
			categoryRows = append(categoryRows, index)
		case meRowExercise:
			exerciseRows = append(exerciseRows, index)
		}
	}
	if len(categoryRows) != 2 || len(exerciseRows) != 2 {
		t.Fatalf("rows: %d categories, %d exercises", len(categoryRows), len(exerciseRows))
	}

	// An exercise column survives the section banner between the two sections.
	editor.Row = exerciseRows[0]
	editor.Cell = 3
	editor.clamp()
	editor.moveRow(1) // first section banner
	if rows := editor.rows(); rows[editor.Row].Kind != meRowCategory {
		t.Fatalf("row %d is not a section banner", editor.Row)
	}
	editor.moveRow(1) // first exercise of the next section
	if rows := editor.rows(); rows[editor.Row].Kind != meRowExercise {
		t.Fatalf("row %d is not an exercise", editor.Row)
	}
	if editor.Cell != 3 {
		t.Fatalf("exercise column after crossing = %d, want 3", editor.Cell)
	}

	// The banner column is remembered independently.
	editor.Row = categoryRows[0]
	editor.Cell = 1
	editor.clamp()
	editor.moveRow(1)
	if editor.Cell != 3 {
		t.Fatalf("exercise column = %d, want the stored 3", editor.Cell)
	}
	editor.moveRow(-1)
	if editor.Cell != 1 {
		t.Fatalf("section column after coming back = %d, want 1", editor.Cell)
	}
}

func TestManifestEditorOptionalColumnsToggle(t *testing.T) {
	editor := newTestManifestEditor(t, testExamObject())
	if editor.ShowOptional {
		t.Fatal("optional columns should start hidden")
	}
	m := New(config.Default(), "/tmp/materiale", nil)
	m.manifest = editor
	m.width = 140
	m.height = 45
	m = press(m, "a")
	if m.manifest == nil || !m.manifest.ShowOptional {
		t.Fatal("a should show the optional columns")
	}
	out := m.plainContent()
	if !strings.Contains(out, "DIFF") || !strings.Contains(out, "FILE") {
		t.Fatalf("optional headers missing:\n%s", out)
	}
	for _, size := range [][2]int{{80, 24}, {60, 14}, {200, 60}} {
		m.width = size[0]
		m.height = size[1]
		if strings.TrimSpace(m.plainContent()) == "" {
			t.Fatalf("empty manifest editor at %dx%d", size[0], size[1])
		}
	}
}

// Enter saves a multiline value, shift+enter (or alt+enter) inserts a newline
// and ctrl+s no longer commits.
func TestMultilineEditsSaveOnEnter(t *testing.T) {
	editor := newTestCorrectionEditor(t, "prima")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 120
	m.height = 45
	m.manifest = editor

	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	m = press(m, "i")
	if !editor.Editing || !editor.EditMultiline {
		t.Fatalf("expected the multiline editor, status = %q", m.status)
	}

	m = update(m, key("shift+enter"))
	m = press(m, "s", "e", "c", "o", "n", "d", "a")
	m = update(m, key("ctrl+s"))
	if !editor.Editing {
		t.Fatal("ctrl+s must not save the value any more")
	}

	m = update(m, key("alt+enter"))
	m = press(m, "t", "e", "r", "z", "a")
	m = update(m, key("enter"))
	if editor.Editing {
		t.Fatalf("enter should save, status = %q", editor.Status)
	}
	written, err := readJSONObject(editor.Path)
	if err != nil {
		t.Fatal(err)
	}
	exercises := written["exercises"].(map[string]any)
	entry := exercises["E1"].(map[string]any)
	if got, _ := entry["comment"].(string); got != "prima\nseconda\nterza" {
		t.Fatalf("comment = %q, want the three lines", got)
	}
}

// The vertical lines of the multiline box use the muted border style, like the
// rest of the outline, instead of the text style.
func TestMultilineEditBoxBordersAreMuted(t *testing.T) {
	editor := newTestCorrectionEditor(t, "prima\nseconda")
	editor.Row = correctionFieldRow(t, editor, "comment")
	editor.Cell = 1
	editor.clamp()
	editor.startEdit()
	if !editor.EditMultiline {
		t.Fatal("expected the multiline editor")
	}

	lines, _ := editor.renderEditLines(60)
	dimBorder := ui.DimStyle.Render("│ ")
	found := 0
	for _, line := range lines {
		if strings.HasPrefix(line, dimBorder) {
			found++
		}
	}
	if found < 2 {
		t.Fatalf("expected muted vertical borders on every text line, found %d\n%s", found, strings.Join(lines, "\n"))
	}
}

// ctrl+o walks back through manifests opened with m and, with no chain left,
// leaves the overlay and steps back in the pane history.
func TestManifestOverlayHistory(t *testing.T) {
	m, _ := deleteTestModel(t)
	m.focus = FocusRight
	m.rightCursor = m.studentIndex("mezzena-nicolò", "prova-1")

	m = update(m, key("e"))
	correctionEditor := m.manifest
	if correctionEditor == nil || correctionEditor.Kind != manifestCorrectionStudent {
		t.Fatalf("expected the correction editor, status = %q", m.status)
	}

	m = update(m, key("m"))
	cohortEditor := m.manifest
	if cohortEditor == nil || cohortEditor == correctionEditor || cohortEditor.Kind != manifestCorrection {
		t.Fatalf("m should open the cohort manifest, status = %q", m.status)
	}

	m = update(m, key("ctrl+o"))
	if m.manifest != correctionEditor {
		t.Fatal("ctrl+o should return to the correction editor")
	}
	m = update(m, key("ctrl+n"))
	if m.manifest != cohortEditor {
		t.Fatal("ctrl+n should reopen the cohort manifest")
	}

	// No more overlays in the chain: ctrl+o closes the editor.
	m = update(m, key("ctrl+o"))
	if m.manifest != correctionEditor {
		t.Fatal("ctrl+o should still walk the chain first")
	}
	m = update(m, key("ctrl+o"))
	if m.manifest != nil {
		t.Fatal("ctrl+o without history should close the overlay")
	}
}

// y copies the value under the cursor and p writes it into any other field,
// through the normal validation and persistence.
func TestManifestEditorYankAndPaste(t *testing.T) {
	editor := newTestCorrectionEditor(t, "prima")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 120
	m.height = 45
	m.manifest = editor

	editor.Row = correctionFieldRow(t, editor, "set")
	editor.Cell = 1
	editor.clamp()
	m = update(m, key("y"))
	if !m.clipboardSet || m.fieldClipboard != "default" {
		t.Fatalf("clipboard = %q (set %v), want the set value", m.fieldClipboard, m.clipboardSet)
	}

	editor.Row = correctionFieldRow(t, editor, "title")
	editor.Cell = 1
	editor.clamp()
	m = update(m, key("p"))
	if got, _ := editor.Data["title"].(string); got != "default" {
		t.Fatalf("title = %q, want the pasted value", got)
	}
	written, err := readJSONObject(editor.Path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := written["title"].(string); got != "default" {
		t.Fatalf("title on disk = %q, want the pasted value", got)
	}

	// Pasting into a number validates the value.
	editor.Row = correctionFieldRow(t, editor, "score")
	editor.Cell = 1
	editor.clamp()
	m = update(m, key("p"))
	if editor.Status == "" || !strings.Contains(editor.Status, "invalid value") {
		t.Fatalf("pasting text into score should fail, status = %q", editor.Status)
	}
}

func TestExternalEditKeepsTUIEditorOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "correzione.json")
	if err := os.WriteFile(path, []byte(`{"set":"default","exercises":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	m := navigationModel()
	m.mode = ModeGrades
	m.manifest = &ManifestEditor{
		Path:  path,
		Label: "correction",
		Kind:  manifestCorrectionStudent,
		Data: map[string]any{
			"set":       "default",
			"exercises": map[string]any{},
		},
	}
	m.manifest.Fields = meBuildFields(m.manifest)
	m.manifest.clamp()

	next, cmd := m.handleManifestKey("E")
	m = next.(Model)
	if m.manifest == nil {
		t.Fatal("E must keep the in-TUI editor open")
	}
	if cmd == nil {
		t.Fatal("E must start the external editor")
	}

	if err := os.WriteFile(path, []byte(`{"set":"default","title":"ricaricato","exercises":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	next, _ = m.Update(editorDoneMsg{path: path})
	m = next.(Model)
	if m.manifest == nil {
		t.Fatal("closing the external editor must keep the in-TUI editor open")
	}
	if got, _ := m.manifest.Data["title"].(string); got != "ricaricato" {
		t.Fatalf("editor data was not reloaded: title = %q", got)
	}
}

func TestCorrectionEditorGotoTestAndCorrection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "correzione.json")
	if err := os.WriteFile(path, []byte(`{"set":"default","exercises":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	m := navigationModel()
	m.state.Cohorts[0].Students[0].CorrectionPath = strptr(path)
	m.mode = ModeGrades
	m.manifest = &ManifestEditor{
		Path:  path,
		Label: "correction",
		Kind:  manifestCorrectionStudent,
		Data: map[string]any{
			"set":       "default",
			"exercises": map[string]any{},
		},
	}
	m.manifest.Fields = meBuildFields(m.manifest)
	m.manifest.clamp()

	m = press(m, "g", "t")
	if m.manifest != nil {
		t.Fatal("gt must close the editor")
	}
	if m.mode != ModeTests {
		t.Fatalf("gt mode = %v, want tests", m.mode)
	}
	if test := m.selectedTest(); test == nil || test.Name != "2-prova-1-recupero" {
		t.Fatalf("gt selected test = %+v", test)
	}
	if attempt := m.selectedAttempt(); attempt == nil || attempt.Slug != "mezzena-nicolò" {
		t.Fatalf("gt selected attempt = %+v", attempt)
	}

	m.manifest = &ManifestEditor{
		Path:  path,
		Label: "correction",
		Kind:  manifestCorrectionStudent,
		Data: map[string]any{
			"set":       "default",
			"exercises": map[string]any{},
		},
	}
	m.manifest.Fields = meBuildFields(m.manifest)
	m.manifest.clamp()
	m = press(m, "g", "c")
	if m.manifest != nil {
		t.Fatal("gc must close the editor")
	}
	if m.mode != ModeCorrections {
		t.Fatalf("gc mode = %v, want corrections", m.mode)
	}
	if student := m.selectedStudent(); student == nil || student.Slug != "mezzena-nicolò" {
		t.Fatalf("gc selected student = %+v", student)
	}
}

func TestRapidPrepareIsDebounced(t *testing.T) {
	m := navigationModel()
	next, cmd := m.startPrepare(
		prepareKindTest, "tests/x/default", "= x", "x.typ", "x.pdf", "/tmp/x.json", "test · x", false,
	)
	m = next.(Model)
	if cmd == nil || !m.preparing {
		t.Fatal("the first prepare should start")
	}

	next, cmd = m.startPrepare(
		prepareKindTest, "tests/x/default", "= x", "x.typ", "x.pdf", "/tmp/x.json", "test · x", false,
	)
	m = next.(Model)
	if cmd != nil {
		t.Fatal("a second prepare before the first finishes must be ignored")
	}
	if !m.preparing {
		t.Fatal("the debounce flag should still be set")
	}

	next, _ = m.Update(preparedMsg{kind: prepareKindTest, label: "test · x"})
	m = next.(Model)
	if m.preparing {
		t.Fatal("the debounce flag should clear when the compile finishes")
	}
}
