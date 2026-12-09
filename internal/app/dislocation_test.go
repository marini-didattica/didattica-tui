package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"didattica-tui/internal/materiale"
)

func testDislocationData() dislocationData {
	return dislocationData{
		Columns: 3,
		Rows: [][]dislocationCell{
			{
				{Kind: dislocationStudent, Name: "Angeli Lorenzo"},
				{Kind: dislocationStudent, Name: "Barbaro Arturo"},
				{Kind: dislocationEmpty},
			},
			{
				{Kind: dislocationStudent, Name: "Laccona Alessandro Massimo"},
				{Kind: dislocationSpace},
				{Kind: dislocationStudent, Name: "Melis Riccardo"},
			},
		},
		Absent: []string{"Melis Riccardo"},
	}
}

func TestDislocazioneManifestRoundTrip(t *testing.T) {
	data := testDislocationData()
	encoded, err := json.Marshal(map[string]any{dislocationKey: data.manifestValue()})
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(encoded, &object); err != nil {
		t.Fatal(err)
	}
	decoded, ok := dislocationFromManifest(object)
	if !ok {
		t.Fatal("decode failed")
	}
	if decoded.rowCount() != data.rowCount() || decoded.colCount() != data.colCount() {
		t.Fatalf("round trip grid = %d×%d", decoded.rowCount(), decoded.colCount())
	}
	if decoded.Rows[1][0].Name != "Laccona Alessandro Massimo" {
		t.Fatalf("round trip name = %q", decoded.Rows[1][0].Name)
	}
	if decoded.Rows[1][1].Kind != dislocationSpace {
		t.Fatalf("round trip space = %v", decoded.Rows[1][1].Kind)
	}
	if !decoded.isAbsent("Melis Riccardo") {
		t.Fatalf("round trip absent = %#v", decoded.Absent)
	}
}

func TestDislocationRowAndNewGridFlow(t *testing.T) {
	m, path := dislocationModel(t)
	rows := m.manifest.rows()
	if len(rows) == 0 || rows[len(rows)-1].Kind != meRowDislocation {
		t.Fatalf("last row = %#v, want dislocation", rows)
	}
	out := m.plainContent()
	for _, expected := range []string{"DISLOCATION", "add dislocation", "choose source"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("manifest editor does not contain %q\n%s", expected, out)
		}
	}

	m = press(m, "G", "enter")
	if m.manifest.Dislocation == nil || m.manifest.Dislocation.Stage != dislocationPickSource {
		t.Fatalf("stage = %#v, want source picker", m.manifest.Dislocation)
	}
	out = m.plainContent()
	for _, expected := range []string{"SEATING PLANS", "2c / esercitazione-1", "create a new dislocation"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("source picker does not contain %q\n%s", expected, out)
		}
	}
	if strings.Contains(out, "1d / prova-1") {
		t.Fatalf("source picker should not list another class:\n%s", out)
	}

	// The only source is the fixture, so the last entry creates a new plan.
	m = press(m, "j", "enter")
	if m.manifest.Dislocation.Stage != dislocationPickSize {
		t.Fatalf("stage = %v, want size picker", m.manifest.Dislocation.Stage)
	}
	out = m.plainContent()
	for _, expected := range []string{"NEW DISLOCATION", "1 rows × 1 columns", "not enough stations"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("size picker does not contain %q\n%s", expected, out)
		}
	}
	m = press(m, "l", "j", "enter")
	d := m.manifest.Dislocation
	if d.Stage != dislocationEditGrid {
		t.Fatalf("stage = %v, want grid editor", d.Stage)
	}
	if d.Data.rowCount() != 2 || d.Data.colCount() != 2 {
		t.Fatalf("new grid = %d×%d, want 2×2", d.Data.rowCount(), d.Data.colCount())
	}

	object, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if !m.manifest.hasManifestDislocation() || object[dislocationKey] == nil {
		t.Fatalf("dislocation was not written to the manifest: %#v", object)
	}
}

func TestDislocationGridEditing(t *testing.T) {
	m, _ := dislocationModel(t)
	m.manifest.Dislocation = &dislocationEditor{
		Stage: dislocationEditGrid,
		Data: dislocationData{
			Columns: 2,
			Rows: [][]dislocationCell{
				{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
				{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
			},
		},
	}
	m.manifest.Dislocation.clamp()

	// i opens the station editor; typing filters the roster and enter commits.
	m = press(m, "i")
	if !m.manifest.Dislocation.CellEditing {
		t.Fatal("expected the station editor")
	}
	m = typeText(m, "Mezzena")
	if len(m.manifest.Dislocation.Suggestions) == 0 {
		t.Fatal("expected student suggestions")
	}
	m = press(m, "tab", "enter")
	cell := m.manifest.Dislocation.Data.Rows[0][0]
	if cell.Kind != dislocationStudent || !strings.Contains(cell.Name, "Mezzena") {
		t.Fatalf("cell = %#v, want a student station", cell)
	}

	m = press(m, "a")
	if !m.manifest.Dislocation.Data.isAbsent(cell.Name) {
		t.Fatalf("absent = %#v, want %q", m.manifest.Dislocation.Data.Absent, cell.Name)
	}
	m = press(m, "a")
	if m.manifest.Dislocation.Data.isAbsent(cell.Name) {
		t.Fatal("second a should clear the absent flag")
	}

	m = press(m, "s")
	if m.manifest.Dislocation.Data.Rows[0][0].Kind != dislocationSpace {
		t.Fatalf("s cell = %v, want space", m.manifest.Dislocation.Data.Rows[0][0].Kind)
	}
	m = press(m, "e")
	if m.manifest.Dislocation.Data.Rows[0][0].Kind != dislocationEmpty {
		t.Fatalf("e cell = %v, want empty", m.manifest.Dislocation.Data.Rows[0][0].Kind)
	}

	// y copies the student, p pastes it after moving.
	m = press(m, "i")
	m.manifest.Dislocation.EditValue = "Mezzena Nicolò"
	m.manifest.Dislocation.EditCursor = len([]rune("Mezzena Nicolò"))
	m = press(m, "enter", "y", "l", "p")
	if got := m.manifest.Dislocation.Data.Rows[0][1]; got.Kind != dislocationStudent || got.Name != "Mezzena Nicolò" {
		t.Fatalf("pasted cell = %#v", got)
	}

	// d empties a student station and copies it.
	m = press(m, "d")
	if got := m.manifest.Dislocation.Data.Rows[0][1]; got.Kind != dislocationEmpty {
		t.Fatalf("deleted cell = %#v, want empty", got)
	}
	if m.manifest.Dislocation.Clipboard.Kind != dislocationStudent {
		t.Fatalf("clipboard = %#v", m.manifest.Dislocation.Clipboard)
	}
}

func TestDislocationMissingStudentWarning(t *testing.T) {
	m, _ := dislocationModel(t)
	m.state.Roster = []materiale.RosterStudent{
		{Class: "2c", DisplayName: "Mezzena Nicolò"},
		{Class: "2c", DisplayName: "Rossi Mario"},
	}
	m.manifest.Dislocation = &dislocationEditor{
		Stage: dislocationEditGrid,
		Data: dislocationData{
			Columns: 1,
			Rows: [][]dislocationCell{{
				{Kind: dislocationStudent, Name: "Mezzena Nicolò"},
			}},
		},
	}
	m.manifest.Dislocation.clamp()
	out := m.plainContent()
	if !strings.Contains(out, "Rossi Mario") || !strings.Contains(out, "not seated:") {
		t.Fatalf("missing warning not rendered:\n%s", out)
	}
	if strings.Contains(out, "all students are seated") {
		t.Fatalf("unexpected all-seated message:\n%s", out)
	}
}

func TestDislocationLegacyTypstIsIgnored(t *testing.T) {
	m, _ := dislocationModel(t)
	misc := filepath.Join(filepath.Dir(m.manifest.Path), "misc")
	if err := os.MkdirAll(misc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(misc, "dislocazione.typ"), []byte("#dislocazione(((\"Vecchio Nome\",),))"), 0o644); err != nil {
		t.Fatal(err)
	}
	rows := m.manifest.rows()
	if len(rows) == 0 || rows[len(rows)-1].Kind != meRowDislocation {
		t.Fatalf("legacy Typst files must not hide the add row: %#v", rows)
	}
	out := m.plainContent()
	if !strings.Contains(out, "add dislocation") {
		t.Fatalf("legacy Typst file should be ignored:\n%s", out)
	}
}

func TestDislocationRowShowsEditAfterSave(t *testing.T) {
	m, _ := dislocationModel(t)
	data := dislocationData{
		Columns: 1,
		Rows:    [][]dislocationCell{{{Kind: dislocationEmpty}}},
	}
	if err := m.manifest.persistDislocation(data); err != nil {
		t.Fatal(err)
	}
	rows := m.manifest.rows()
	if len(rows) == 0 || rows[len(rows)-1].Kind != meRowDislocation {
		t.Fatalf("last row = %#v, want dislocation", rows)
	}
	out := m.plainContent()
	if !strings.Contains(out, "seating plan · 1×1") {
		t.Fatalf("saved plan not rendered:\n%s", out)
	}
	if !strings.Contains(out, "SEATING PLAN · preview") {
		t.Fatalf("seating plan preview not rendered:\n%s", out)
	}
}

func TestDislocationUndo(t *testing.T) {
	m, _ := dislocationModel(t)
	m.manifest.Dislocation = &dislocationEditor{
		Stage: dislocationEditGrid,
		Data: dislocationData{
			Columns: 1,
			Rows:    [][]dislocationCell{{{Kind: dislocationEmpty}}},
		},
	}
	m.manifest.Dislocation.clamp()
	m = press(m, "i")
	m.manifest.Dislocation.EditValue = "Mezzena Nicolò"
	m.manifest.Dislocation.EditCursor = len([]rune("Mezzena Nicolò"))
	m = press(m, "enter")
	if m.manifest.Dislocation.Data.Rows[0][0].Kind != dislocationStudent {
		t.Fatal("expected the student to be committed")
	}
	m = press(m, "s")
	if m.manifest.Dislocation.Data.Rows[0][0].Kind != dislocationSpace {
		t.Fatal("expected s to replace the student with a space")
	}
	m = press(m, "u")
	if got := m.manifest.Dislocation.Data.Rows[0][0]; got.Kind != dislocationStudent || got.Name != "Mezzena Nicolò" {
		t.Fatalf("first undo = %#v, want the student back", got)
	}
	m = press(m, "u")
	if got := m.manifest.Dislocation.Data.Rows[0][0]; got.Kind != dislocationEmpty {
		t.Fatalf("second undo = %#v, want the empty station", got)
	}
	object, err := readJSONObject(m.manifest.Path)
	if err != nil {
		t.Fatal(err)
	}
	if object[dislocationKey] == nil {
		t.Fatal("undo should persist the restored plan")
	}
}

func TestDislocationPaneShortcutsWork(t *testing.T) {
	m, _ := dislocationModel(t)
	m.manifest.Dislocation = &dislocationEditor{
		Stage: dislocationEditGrid,
		Data: dislocationData{
			Columns: 1,
			Rows:    [][]dislocationCell{{{Kind: dislocationEmpty}}},
		},
	}
	m.manifest.Dislocation.clamp()
	m = press(m, "2")
	if m.mode != ModeTests {
		t.Fatalf("mode = %v, want tests", m.mode)
	}
	if m.manifestStash[ModeCorrections] == nil {
		t.Fatal("the seating-plan editor should be stashed when switching panes")
	}
}

func TestDislocationHoverTracksCells(t *testing.T) {
	m, _ := dislocationModel(t)
	m.manifest.Dislocation = &dislocationEditor{
		Stage: dislocationEditGrid,
		Data: dislocationData{
			Columns: 3,
			Rows: [][]dislocationCell{
				{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
				{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
			},
		},
	}
	m.manifest.Dislocation.clamp()
	if mode := m.View().MouseMode; mode != tea.MouseModeAllMotion {
		t.Fatalf("mouse mode = %v, want all motion for hover", mode)
	}

	x, y := m.dislocationCellPoint(1, 2)
	next, _ := m.Update(tea.MouseMotionMsg{X: x, Y: y})
	m = next.(Model)
	d := m.manifest.Dislocation
	if !d.HoverActive || d.HoverRow != 1 || d.HoverCol != 2 {
		t.Fatalf("hover = %v at %d,%d, want active at 1,2", d.HoverActive, d.HoverRow, d.HoverCol)
	}
	next, _ = m.Update(tea.MouseMotionMsg{X: 0, Y: 0})
	m = next.(Model)
	if m.manifest.Dislocation.HoverActive {
		t.Fatal("moving outside the grid should clear the hover")
	}
}

func TestDislocationSizeHoverSelectsRectangle(t *testing.T) {
	m, _ := dislocationModel(t)
	m.state.Roster = []materiale.RosterStudent{{Class: "2c", DisplayName: "Mezzena Nicolò"}}
	m.manifest.Dislocation = &dislocationEditor{Stage: dislocationPickSize}
	x, y := m.dislocationSizeCellPoint(2, 3)
	next, _ := m.Update(tea.MouseMotionMsg{X: x, Y: y})
	m = next.(Model)
	d := m.manifest.Dislocation
	if !d.HoverActive || d.HoverRow != 2 || d.HoverCol != 3 {
		t.Fatalf("hover = %v at %d,%d, want 2,3", d.HoverActive, d.HoverRow, d.HoverCol)
	}
	out := m.plainContent()
	if !strings.Contains(out, "3 rows × 4 columns") {
		t.Fatalf("hover should preview a 3×4 grid:\n%s", out)
	}
	// Pressing enter commits the hovered size.
	m = press(m, "enter")
	if m.manifest.Dislocation.Stage != dislocationEditGrid {
		t.Fatal("enter should create the hovered grid")
	}
	if m.manifest.Dislocation.Data.rowCount() != 3 || m.manifest.Dislocation.Data.colCount() != 4 {
		t.Fatalf("created grid = %d×%d, want 3×4", m.manifest.Dislocation.Data.rowCount(), m.manifest.Dislocation.Data.colCount())
	}
}

func TestDislocationSelectedCellHasBar(t *testing.T) {
	m, _ := dislocationModel(t)
	m.manifest.Dislocation = &dislocationEditor{
		Stage: dislocationEditGrid,
		Data: dislocationData{
			Columns: 2,
			Rows: [][]dislocationCell{
				{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
				{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
			},
		},
	}
	m.manifest.Dislocation.clamp()
	if out := m.plainContent(); !strings.Contains(out, "▌") {
		t.Fatalf("selected cell should render a left bar:\n%s", out)
	}
}

func TestDislocationDeleteFromManifestRow(t *testing.T) {
	m, path := dislocationModel(t)
	data := dislocationData{
		Columns: 1,
		Rows:    [][]dislocationCell{{{Kind: dislocationStudent, Name: "Mezzena Nicolò"}}},
	}
	if err := m.manifest.persistDislocation(data); err != nil {
		t.Fatal(err)
	}
	m = press(m, "G", "d")
	if m.picker == nil || m.picker.Kind != PickerDelete {
		t.Fatalf("expected a delete confirmation, got %#v", m.picker)
	}
	if out := m.plainContent(); !strings.Contains(out, "Delete · dislocation") {
		t.Fatalf("confirmation popup not rendered:\n%s", out)
	}
	m = press(m, "enter")
	object, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if object[dislocationKey] != nil {
		t.Fatalf("dislocation should be deleted: %#v", object[dislocationKey])
	}
	out := m.plainContent()
	if !strings.Contains(out, "add dislocation") {
		t.Fatalf("the row should go back to add dislocation:\n%s", out)
	}
}

func TestDislocationDeleteConfirmationCanBeCancelled(t *testing.T) {
	m, path := dislocationModel(t)
	data := dislocationData{
		Columns: 1,
		Rows:    [][]dislocationCell{{{Kind: dislocationStudent, Name: "Mezzena Nicolò"}}},
	}
	if err := m.manifest.persistDislocation(data); err != nil {
		t.Fatal(err)
	}
	m = press(m, "G", "d", "down", "enter")
	object, err := readJSONObject(path)
	if err != nil {
		t.Fatal(err)
	}
	if object[dislocationKey] == nil {
		t.Fatal("choosing cancel should keep the dislocation")
	}
}

func TestDislocationGridLinesHaveEqualWidth(t *testing.T) {
	data := dislocationData{
		Columns: 3,
		Rows: [][]dislocationCell{
			{{Kind: dislocationStudent, Name: "Mezzena Nicolò"}, {Kind: dislocationEmpty}, {Kind: dislocationSpace}},
			{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
		},
	}
	lines := dislocationGridLines(data, 2, 3, 0, 0, false, false, 0, 0, 80)
	if len(lines) == 0 {
		t.Fatal("no grid lines")
	}
	width := lipgloss.Width(lines[0])
	for index, line := range lines {
		if line == "" {
			continue
		}
		if got := lipgloss.Width(line); got != width {
			t.Fatalf("line %d width = %d, want %d\n%q", index, got, width, line)
		}
	}
}

func TestDislocationSizeHoverRemainsOnGap(t *testing.T) {
	m, _ := dislocationModel(t)
	m.state.Roster = []materiale.RosterStudent{{Class: "2c", DisplayName: "Mezzena Nicolò"}}
	m.manifest.Dislocation = &dislocationEditor{Stage: dislocationPickSize}
	x, y := m.dislocationSizeCellPoint(2, 3)
	next, _ := m.Update(tea.MouseMotionMsg{X: x, Y: y})
	m = next.(Model)
	d := m.manifest.Dislocation
	if d.NewRow != 2 || d.NewCol != 3 {
		t.Fatalf("hover position = %d,%d, want 2,3", d.NewRow, d.NewCol)
	}

	// Move into the vertical gap below the same cell: the last mouse position
	// must stay selected instead of falling back to the previous keyboard one.
	next, _ = m.Update(tea.MouseMotionMsg{X: x, Y: y + 2})
	m = next.(Model)
	d = m.manifest.Dislocation
	if d.HoverActive {
		t.Fatal("the spacer line should not be hovered as a cell")
	}
	if d.NewRow != 2 || d.NewCol != 3 {
		t.Fatalf("gap reset position to %d,%d, want 2,3", d.NewRow, d.NewCol)
	}
	if out := m.plainContent(); !strings.Contains(out, "3 rows × 4 columns") {
		t.Fatalf("hover size was lost across the gap:\n%s", out)
	}
}

func TestDislocationHoverDoesNotShiftText(t *testing.T) {
	m, _ := dislocationModel(t)
	m.manifest.Dislocation = &dislocationEditor{
		Stage: dislocationEditGrid,
		Data: dislocationData{
			Columns: 3,
			Rows: [][]dislocationCell{{
				{Kind: dislocationStudent, Name: "Mezzena Nicolò"},
				{Kind: dislocationStudent, Name: "Rossi Mario"},
				{Kind: dislocationEmpty},
			}},
		},
	}
	m.manifest.Dislocation.clamp()
	base := ansi.Strip(m.plainContent())
	x, y := m.dislocationCellPoint(0, 1)
	next, _ := m.Update(tea.MouseMotionMsg{X: x, Y: y})
	m = next.(Model)
	hovered := ansi.Strip(m.plainContent())
	if base != hovered {
		t.Fatalf("hover changed the rendered text\nbase:\n%s\nhovered:\n%s", base, hovered)
	}
}

func TestDislocationMouseFocusAndDoubleClick(t *testing.T) {
	m, _ := dislocationModel(t)
	m.manifest.Dislocation = &dislocationEditor{
		Stage: dislocationEditGrid,
		Data: dislocationData{
			Columns: 3,
			Rows: [][]dislocationCell{
				{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
				{{Kind: dislocationEmpty}, {Kind: dislocationEmpty}, {Kind: dislocationEmpty}},
			},
		},
	}
	m.manifest.Dislocation.clamp()

	x, y := m.dislocationCellPoint(1, 2)
	click := tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y}
	next, _ := m.Update(click)
	m = next.(Model)
	if m.manifest.Dislocation.Row != 1 || m.manifest.Dislocation.Col != 2 {
		t.Fatalf("clicked cell = %d,%d, want 1,2", m.manifest.Dislocation.Row, m.manifest.Dislocation.Col)
	}
	next, _ = m.Update(click)
	m = next.(Model)
	if !m.manifest.Dislocation.CellEditing {
		t.Fatal("second click on the same cell should open the station editor")
	}
}

func TestDislocationSizeMouseClickCreates(t *testing.T) {
	m, _ := dislocationModel(t)
	m.manifest.Dislocation = &dislocationEditor{Stage: dislocationPickSize}
	x, y := m.dislocationSizeCellPoint(2, 3)
	next, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	m = next.(Model)
	d := m.manifest.Dislocation
	if d.Stage != dislocationEditGrid {
		t.Fatalf("stage = %v, want grid editor", d.Stage)
	}
	if d.Data.rowCount() != 3 || d.Data.colCount() != 4 {
		t.Fatalf("grid = %d×%d, want 3×4", d.Data.rowCount(), d.Data.colCount())
	}
}

func dislocationModel(t *testing.T) (Model, string) {
	t.Helper()
	root := t.TempDir()
	currentDir := filepath.Join(root, "content", "raw", "private", "admin", "corrections", "2c", "prova-1")
	sourceDir := filepath.Join(root, "content", "raw", "private", "admin", "corrections", "2c", "esercitazione-1")
	otherDir := filepath.Join(root, "content", "raw", "private", "admin", "corrections", "1d", "prova-1")
	for _, dir := range []string{currentDir, sourceDir, otherDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	path := filepath.Join(currentDir, "manifest.json")
	writeDislocationManifest(t, path, map[string]any{
		"version": float64(1),
		"date":    "2026-11-09",
		"test":    "2-prova-1",
	})
	writeDislocationManifest(t, filepath.Join(sourceDir, "manifest.json"), map[string]any{
		"version":      float64(1),
		"date":         "2026-11-08",
		"test":         "2-esercitazione-1",
		dislocationKey: testDislocationData().manifestValue(),
	})
	writeDislocationManifest(t, filepath.Join(otherDir, "manifest.json"), map[string]any{
		"version":      float64(1),
		"date":         "2026-11-07",
		"test":         "1-prova-1b",
		dislocationKey: testDislocationData().manifestValue(),
	})

	m := navigationModel()
	m.state.Roster = []materiale.RosterStudent{
		{Class: "2c", DisplayName: "Mezzena Nicolò"},
		{Class: "2c", DisplayName: "Rossi Mario"},
	}
	m.state.Cohorts = append(m.state.Cohorts,
		materiale.Cohort{
			Class:        "2c",
			Name:         "esercitazione-1",
			Dir:          sourceDir,
			ManifestPath: filepath.Join(sourceDir, "manifest.json"),
			TestName:     strptr("2-esercitazione-1"),
		},
		materiale.Cohort{
			Class:        "1d",
			Name:         "prova-1",
			Dir:          otherDir,
			ManifestPath: filepath.Join(otherDir, "manifest.json"),
			TestName:     strptr("1-prova-1b"),
		},
	)
	m.state.Cohorts[0].Dir = currentDir
	m.state.Cohorts[0].ManifestPath = path
	m.state.Cohorts[0].TestName = strptr("2-prova-1")
	m.mode = ModeCorrections
	m.focus = FocusLeft
	m.manifest = &ManifestEditor{
		Path:  path,
		Label: "manifest · 2c/prova-1",
		Kind:  manifestCorrection,
		Data: map[string]any{
			"version": float64(1),
			"date":    "2026-11-09",
			"test":    "2-prova-1",
		},
	}
	m.manifest.Fields = meBuildFields(m.manifest)
	m.manifest.clamp()
	return m, path
}

func writeDislocationManifest(t *testing.T, path string, object map[string]any) {
	t.Helper()
	body, err := json.Marshal(object)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func typeText(m Model, text string) Model {
	for _, value := range text {
		m = update(m, key(string(value)))
	}
	return m
}

// dislocationCellPoint returns a screen coordinate inside the cell.
func (m Model) dislocationCellPoint(row, col int) (int, int) {
	bodyHeight := m.bodyHeightForMouse()
	boxWidth, boxHeight := manifestBoxSize(m.width, bodyHeight)
	paneX := (m.width - boxWidth) / 2
	paneY := m.bodyTop() + (bodyHeight-boxHeight)/2
	contentX := paneX + 2
	contentY := paneY + 2
	lines, selected := m.dislocationLines(boxWidth - 4)
	capacity := boxHeight - 3
	offset := editorScrollOffset(selected, capacity, len(lines))
	d := m.manifest.Dislocation
	cellWidth := dislocationCellWidth(boxWidth-4, d.Data.colCount())
	line := dislocationGridTop + row*dislocationRowHeight + 1
	return contentX + col*(cellWidth+1) + 2, contentY + line - offset
}

func (m Model) dislocationSizeCellPoint(row, col int) (int, int) {
	bodyHeight := m.bodyHeightForMouse()
	boxWidth, boxHeight := manifestBoxSize(m.width, bodyHeight)
	paneX := (m.width - boxWidth) / 2
	paneY := m.bodyTop() + (bodyHeight-boxHeight)/2
	contentX := paneX + 2
	contentY := paneY + 2
	lines, selected := m.dislocationLines(boxWidth - 4)
	capacity := boxHeight - 3
	offset := editorScrollOffset(selected, capacity, len(lines))
	cellWidth := dislocationCellWidth(boxWidth-4, 10)
	line := dislocationGridTop + row*dislocationRowHeight + 1
	return contentX + col*(cellWidth+1) + 2, contentY + line - offset
}
