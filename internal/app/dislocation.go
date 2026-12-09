package app

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"didattica-tui/internal/ui"
)

// The seating plan ("dislocazione") is stored in the correction manifest under
// the "dislocazione" key. Each cell is either a student station, an empty
// station or a plain space (an aisle or an unusable desk).
const dislocationKey = "dislocazione"
const dislocationCellDoubleClick = 450 * time.Millisecond

type dislocationCellKind int

const (
	dislocationEmpty dislocationCellKind = iota
	dislocationStudent
	dislocationSpace
)

func (k dislocationCellKind) String() string {
	switch k {
	case dislocationStudent:
		return "student"
	case dislocationSpace:
		return "space"
	default:
		return "empty"
	}
}

type dislocationCell struct {
	Kind dislocationCellKind
	Name string
}

type dislocationData struct {
	Columns int
	Rows    [][]dislocationCell
	Absent  []string
}

func (d dislocationData) clone() dislocationData {
	out := dislocationData{Columns: d.Columns, Absent: append([]string(nil), d.Absent...)}
	out.Rows = make([][]dislocationCell, len(d.Rows))
	for row := range d.Rows {
		out.Rows[row] = append([]dislocationCell(nil), d.Rows[row]...)
	}
	return out
}

func (d dislocationData) rowCount() int {
	return len(d.Rows)
}

func (d *dislocationData) normalize() {
	columns := d.Columns
	for _, row := range d.Rows {
		if len(row) > columns {
			columns = len(row)
		}
	}
	if columns <= 0 {
		columns = 1
	}
	d.Columns = columns
	for row := range d.Rows {
		for len(d.Rows[row]) < columns {
			d.Rows[row] = append(d.Rows[row], dislocationCell{Kind: dislocationEmpty})
		}
		if len(d.Rows[row]) > columns {
			d.Rows[row] = d.Rows[row][:columns]
		}
	}
	d.cleanAbsent()
}

func (d dislocationData) colCount() int {
	if d.Columns > 0 {
		return d.Columns
	}
	columns := 0
	for _, row := range d.Rows {
		if len(row) > columns {
			columns = len(row)
		}
	}
	if columns == 0 {
		columns = 1
	}
	return columns
}

// cleanAbsent drops absent names that are no longer sitting in a student
// station, so the list cannot drift away from the grid.
func (d *dislocationData) cleanAbsent() {
	if len(d.Absent) == 0 {
		return
	}
	seen := make(map[string]bool)
	for _, row := range d.Rows {
		for _, cell := range row {
			if cell.Kind == dislocationStudent {
				seen[normalizeStudentName(cell.Name)] = true
			}
		}
	}
	out := d.Absent[:0]
	for _, name := range d.Absent {
		if seen[normalizeStudentName(name)] {
			out = append(out, name)
		}
	}
	d.Absent = out
}

func (d dislocationData) isAbsent(name string) bool {
	key := normalizeStudentName(name)
	for _, absent := range d.Absent {
		if normalizeStudentName(absent) == key {
			return true
		}
	}
	return false
}

func (d *dislocationData) setAbsent(name string, absent bool) {
	key := normalizeStudentName(name)
	out := d.Absent[:0]
	for _, current := range d.Absent {
		if normalizeStudentName(current) != key {
			out = append(out, current)
		}
	}
	d.Absent = out
	if absent {
		d.Absent = append(d.Absent, name)
	}
}

func (d *dislocationData) students() []string {
	out := make([]string, 0)
	for _, row := range d.Rows {
		for _, cell := range row {
			if cell.Kind == dislocationStudent && strings.TrimSpace(cell.Name) != "" {
				out = append(out, cell.Name)
			}
		}
	}
	return out
}

func normalizeStudentName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "\n", " ")
	name = strings.TrimRight(name, ",.;:")
	return strings.Join(strings.Fields(name), " ")
}

// dislocationFromManifest decodes the seating plan stored in a correction
// manifest. It is intentionally tolerant: the cells may be objects written by
// this editor, bare strings (students) or nulls (empty stations).
func dislocationFromManifest(object map[string]any) (dislocationData, bool) {
	raw, ok := object[dislocationKey]
	if !ok || raw == nil {
		return dislocationData{}, false
	}
	mapping, ok := raw.(map[string]any)
	if !ok {
		return dislocationData{}, false
	}

	data := dislocationData{}
	if columns, ok := intValue(mapping["columns"]); ok && columns > 0 {
		data.Columns = columns
	}
	rows, _ := mapping["rows"].([]any)
	if len(rows) == 0 {
		return dislocationData{}, false
	}
	for _, rawRow := range rows {
		rowValues, _ := rawRow.([]any)
		row := make([]dislocationCell, 0, len(rowValues))
		for _, rawCell := range rowValues {
			row = append(row, decodeDislocationCell(rawCell))
		}
		data.Rows = append(data.Rows, row)
	}
	absent, _ := mapping["absent"].([]any)
	for _, rawName := range absent {
		if name, ok := rawName.(string); ok && strings.TrimSpace(name) != "" {
			data.Absent = append(data.Absent, name)
		}
	}
	data.normalize()
	return data, len(data.Rows) > 0
}

func decodeDislocationCell(raw any) dislocationCell {
	switch value := raw.(type) {
	case nil:
		return dislocationCell{Kind: dislocationEmpty}
	case string:
		if strings.TrimSpace(value) == "" {
			return dislocationCell{Kind: dislocationSpace}
		}
		return dislocationCell{Kind: dislocationStudent, Name: value}
	case map[string]any:
		name, _ := value["name"].(string)
		if name == "" {
			name, _ = value["student"].(string)
		}
		kind, _ := value["kind"].(string)
		if kind == "" {
			kind, _ = value["type"].(string)
		}
		switch kind {
		case "space":
			return dislocationCell{Kind: dislocationSpace}
		case "student":
			return dislocationCell{Kind: dislocationStudent, Name: name}
		case "empty", "":
			if strings.TrimSpace(name) != "" {
				return dislocationCell{Kind: dislocationStudent, Name: name}
			}
			return dislocationCell{Kind: dislocationEmpty}
		}
	}
	return dislocationCell{Kind: dislocationEmpty}
}

func intValue(raw any) (int, bool) {
	switch value := raw.(type) {
	case int:
		return value, true
	case int64:
		return int(value), true
	case float64:
		return int(value), true
	}
	return 0, false
}

func (d dislocationData) manifestValue() map[string]any {
	rows := make([]any, 0, len(d.Rows))
	for _, row := range d.Rows {
		values := make([]any, 0, len(row))
		for _, cell := range row {
			values = append(values, cell.manifestValue())
		}
		rows = append(rows, values)
	}
	value := map[string]any{
		"columns": d.colCount(),
		"rows":    rows,
	}
	if len(d.Absent) > 0 {
		absent := make([]any, 0, len(d.Absent))
		for _, name := range d.Absent {
			absent = append(absent, name)
		}
		value["absent"] = absent
	}
	return value
}

func (c dislocationCell) manifestValue() map[string]any {
	value := map[string]any{"kind": c.Kind.String()}
	if c.Kind == dislocationStudent {
		value["name"] = c.Name
	}
	return value
}

// --- editor state ----------------------------------------------------------

type dislocationStage int

const (
	dislocationPickSource dislocationStage = iota
	dislocationPickSize
	dislocationEditGrid
)

type dislocationSource struct {
	Label string
	Data  dislocationData
}

type dislocationEditor struct {
	Stage dislocationStage
	Data  dislocationData

	Sources      []dislocationSource
	SourceCursor int
	Query        string
	Searching    bool

	NewRow int
	NewCol int

	Row int
	Col int

	CellEditing     bool
	EditValue       string
	EditCursor      int
	SuggestionIndex int
	Suggestions     []string

	Clipboard       dislocationCell
	ClipboardAbsent bool
	HasClipboard    bool

	PendingG bool

	HoverActive bool
	HoverRow    int
	HoverCol    int

	Undo []dislocationData

	LastClickAt  time.Time
	LastClickRow int
	LastClickCol int
	LastClickX   int
	LastClickY   int

	Status    string
	StatusErr bool
}

func (d *dislocationEditor) setStatus(message string, isErr bool) {
	d.Status = message
	d.StatusErr = isErr
}

const dislocationUndoDepth = 100

// pushUndo snapshots the current grid before a mutation. The snapshot is a
// deep copy, so later edits to cells or the absent list cannot change it.
func (d *dislocationEditor) pushUndo() {
	d.Undo = append(d.Undo, d.Data.clone())
	if len(d.Undo) > dislocationUndoDepth {
		d.Undo = d.Undo[len(d.Undo)-dislocationUndoDepth:]
	}
}

func (d *dislocationEditor) undo() bool {
	if len(d.Undo) == 0 {
		d.setStatus("nothing to undo", false)
		return false
	}
	d.Data = d.Undo[len(d.Undo)-1]
	d.Undo = d.Undo[:len(d.Undo)-1]
	d.clamp()
	return true
}

func (d *dislocationEditor) clamp() {
	if d.Row < 0 {
		d.Row = 0
	}
	if d.Row >= d.Data.rowCount() {
		d.Row = d.Data.rowCount() - 1
	}
	if d.Row < 0 {
		d.Row = 0
	}
	if d.Col < 0 {
		d.Col = 0
	}
	if d.Col >= d.Data.colCount() {
		d.Col = d.Data.colCount() - 1
	}
	if d.Col < 0 {
		d.Col = 0
	}
}

func (d *dislocationEditor) move(rowDelta, colDelta int) {
	d.Row += rowDelta
	d.Col += colDelta
	d.clamp()
}

func (d *dislocationEditor) current() *dislocationCell {
	d.clamp()
	if d.Row < 0 || d.Row >= len(d.Data.Rows) {
		return nil
	}
	if d.Col < 0 || d.Col >= len(d.Data.Rows[d.Row]) {
		return nil
	}
	return &d.Data.Rows[d.Row][d.Col]
}

func (d *dislocationEditor) setCurrent(cell dislocationCell) {
	d.clamp()
	if d.Row < 0 || d.Row >= len(d.Data.Rows) {
		return
	}
	for d.Col >= len(d.Data.Rows[d.Row]) {
		d.Data.Rows[d.Row] = append(d.Data.Rows[d.Row], dislocationCell{Kind: dislocationEmpty})
	}
	d.Data.Rows[d.Row][d.Col] = cell
	d.Data.cleanAbsent()
}

func (d *dislocationEditor) toggleAbsent() bool {
	cell := d.current()
	if cell == nil || cell.Kind != dislocationStudent || strings.TrimSpace(cell.Name) == "" {
		d.setStatus("a: select a station with a student", true)
		return false
	}
	d.pushUndo()
	d.Data.setAbsent(cell.Name, !d.Data.isAbsent(cell.Name))
	return true
}

func (d *dislocationEditor) yank() bool {
	cell := d.current()
	if cell == nil {
		return false
	}
	d.Clipboard = *cell
	d.ClipboardAbsent = cell.Kind == dislocationStudent && d.Data.isAbsent(cell.Name)
	d.HasClipboard = true
	return true
}

func (d *dislocationEditor) paste() bool {
	if !d.HasClipboard {
		d.setStatus("clipboard is empty · y copies a cell", false)
		return false
	}
	d.pushUndo()
	cell := d.Clipboard
	d.setCurrent(cell)
	if cell.Kind == dislocationStudent {
		d.Data.setAbsent(cell.Name, d.ClipboardAbsent)
	}
	return true
}

func (d *dislocationEditor) delete() bool {
	cell := d.current()
	if cell == nil || cell.Kind != dislocationStudent {
		d.setStatus("d: select a station with a student", true)
		return false
	}
	d.pushUndo()
	d.Clipboard = dislocationCell{
		Kind: dislocationStudent,
		Name: cell.Name,
	}
	d.ClipboardAbsent = d.Data.isAbsent(cell.Name)
	d.HasClipboard = true
	d.setCurrent(dislocationCell{Kind: dislocationEmpty})
	return true
}

func (d *dislocationEditor) openCellEdit() {
	cell := d.current()
	d.CellEditing = true
	d.EditValue = ""
	if cell != nil && cell.Kind == dislocationStudent {
		d.EditValue = cell.Name
	}
	d.EditCursor = len([]rune(d.EditValue))
	d.SuggestionIndex = 0
	d.Suggestions = nil
	d.setStatus("", false)
}

func (d *dislocationEditor) closeCellEdit() {
	d.CellEditing = false
	d.EditValue = ""
	d.EditCursor = 0
	d.Suggestions = nil
	d.SuggestionIndex = 0
}

func (d *dislocationEditor) refreshSuggestions(roster []string) {
	query := strings.TrimSpace(d.EditValue)
	matches := make([]string, 0)
	for _, name := range roster {
		if query == "" {
			matches = append(matches, name)
			continue
		}
		if _, ok := fuzzyScore(query, name); ok {
			matches = append(matches, name)
		}
	}
	sort.Strings(matches)
	d.Suggestions = matches
	if d.SuggestionIndex >= len(matches) {
		d.SuggestionIndex = 0
	}
	if d.SuggestionIndex < 0 {
		d.SuggestionIndex = 0
	}
}

func (d *dislocationEditor) cycleSuggestion(delta int) {
	if len(d.Suggestions) == 0 {
		return
	}
	d.SuggestionIndex = (d.SuggestionIndex + delta + len(d.Suggestions)) % len(d.Suggestions)
	d.EditValue = d.Suggestions[d.SuggestionIndex]
	d.EditCursor = len([]rune(d.EditValue))
}

func (d *dislocationEditor) commitCellEdit() {
	name := strings.TrimSpace(d.EditValue)
	d.pushUndo()
	if name == "" {
		d.setCurrent(dislocationCell{Kind: dislocationEmpty})
		d.setStatus("station cleared", false)
		d.closeCellEdit()
		return
	}
	name = strings.Join(strings.Fields(name), " ")
	if cell := d.current(); cell != nil && cell.Kind == dislocationStudent &&
		normalizeStudentName(cell.Name) == normalizeStudentName(name) {
		// Preserve the absent flag when the name did not change.
	} else {
		d.Data.setAbsent(name, false)
	}
	d.setCurrent(dislocationCell{Kind: dislocationStudent, Name: name})
	d.setStatus("station set · "+name, false)
	d.closeCellEdit()
}

func (d *dislocationEditor) sourceEntries() []dislocationSource {
	out := make([]dislocationSource, 0, len(d.Sources)+1)
	query := strings.TrimSpace(d.Query)
	for _, source := range d.Sources {
		if query != "" {
			if _, ok := fuzzyScore(query, source.Label); !ok {
				continue
			}
		}
		out = append(out, source)
	}
	return out
}

func (d *dislocationEditor) clampSourceCursor() {
	entries := len(d.sourceEntries())
	if d.SourceCursor < 0 {
		d.SourceCursor = 0
	}
	if d.SourceCursor > entries {
		d.SourceCursor = entries
	}
}

func (d *dislocationEditor) newDataFromSize() dislocationData {
	rows := d.NewRow + 1
	columns := d.NewCol + 1
	if rows < 1 {
		rows = 1
	}
	if columns < 1 {
		columns = 1
	}
	out := dislocationData{Columns: columns, Rows: make([][]dislocationCell, rows)}
	for row := range out.Rows {
		out.Rows[row] = make([]dislocationCell, columns)
	}
	return out
}

// --- model integration -----------------------------------------------------

func (e *ManifestEditor) hasManifestDislocation() bool {
	_, ok := dislocationFromManifest(e.Data)
	return ok
}

// showDislocationRow keeps the seating-plan entry visible for every correction
// manifest. Legacy misc/dislocazione.typ files are ignored entirely.
func (e *ManifestEditor) showDislocationRow() bool {
	return e.Kind == manifestCorrection
}

func (m Model) dislocationClass(path string) string {
	if cohort := m.cohortByManifestPath(path); cohort != nil {
		return cohort.Class
	}
	return ""
}

func (m Model) openDislocationFlow() (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	if data, ok := dislocationFromManifest(editor.Data); ok {
		editor.Dislocation = &dislocationEditor{Stage: dislocationEditGrid, Data: data}
		editor.Dislocation.clamp()
		return m, nil
	}
	editor.Dislocation = &dislocationEditor{
		Stage:   dislocationPickSource,
		Sources: m.dislocationSources(m.dislocationClass(editor.Path)),
	}
	editor.Dislocation.setStatus("choose a seating plan or create a new one", false)
	return m, nil
}

func (m Model) dislocationSources(class string) []dislocationSource {
	if class == "" {
		return nil
	}
	sources := make([]dislocationSource, 0)
	for _, cohort := range m.state.Cohorts {
		if cohort.Class != class {
			continue
		}
		dir := cohort.Dir
		if dir == "" && cohort.ManifestPath != "" {
			dir = filepath.Dir(cohort.ManifestPath)
		}
		if dir == "" {
			continue
		}
		base := cohort.Class + " / " + cohort.Name
		if cohort.TestName != nil && *cohort.TestName != "" {
			base += " · " + *cohort.TestName
		}

		manifestPath := cohort.ManifestPath
		if manifestPath == "" {
			manifestPath = filepath.Join(dir, "manifest.json")
		}
		if object, err := readJSONObject(manifestPath); err == nil {
			if data, ok := dislocationFromManifest(object); ok {
				sources = append(sources, dislocationSource{
					Label: base + " · manifest",
					Data:  data,
				})
			}
		}
	}
	sort.SliceStable(sources, func(i, j int) bool {
		return sources[i].Label < sources[j].Label
	})
	return sources
}

func (m Model) dislocationRoster() []string {
	editor := m.manifest
	if editor == nil {
		return nil
	}
	class := ""
	if cohort := m.cohortByManifestPath(editor.Path); cohort != nil {
		class = cohort.Class
	}
	seen := make(map[string]bool)
	names := make([]string, 0)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := normalizeStudentName(name)
		if seen[key] {
			return
		}
		seen[key] = true
		names = append(names, name)
	}
	for _, student := range m.state.Roster {
		if class == "" || student.Class == class {
			add(student.DisplayName)
		}
	}
	if cohort := m.cohortByManifestPath(editor.Path); cohort != nil {
		for _, student := range cohort.Students {
			add(student.DisplayName)
		}
	}
	sort.Strings(names)
	return names
}

func (m Model) dislocationMissingStudents(data dislocationData) []string {
	roster := m.dislocationRoster()
	if len(roster) == 0 {
		return nil
	}
	seated := make(map[string]bool)
	for _, name := range data.students() {
		seated[normalizeStudentName(name)] = true
	}
	missing := make([]string, 0)
	for _, name := range roster {
		if !seated[normalizeStudentName(name)] {
			missing = append(missing, name)
		}
	}
	return missing
}

func (e *ManifestEditor) persistDislocation(data dislocationData) error {
	if e.Data == nil {
		return fmt.Errorf("manifest is empty")
	}
	data.normalize()
	e.Data[dislocationKey] = data.manifestValue()
	return e.write()
}

func (m Model) handleDislocationKey(key string) (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil || editor.Dislocation == nil {
		return m, nil
	}
	d := editor.Dislocation
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if !d.CellEditing && !(d.Stage == dislocationPickSource && d.Searching) {
		switch key {
		case "1":
			return m.switchMode(ModeCorrections)
		case "2":
			return m.switchMode(ModeTests)
		case "3":
			return m.switchMode(ModeGrades)
		case "4":
			return m.switchMode(ModeSingleGrades)
		case "5":
			return m.switchMode(ModeExtras)
		}
	}
	switch d.Stage {
	case dislocationPickSource:
		return m.handleDislocationSourceKey(key)
	case dislocationPickSize:
		return m.handleDislocationSizeKey(key)
	default:
		return m.handleDislocationGridKey(key)
	}
}

func (m Model) handleDislocationSourceKey(key string) (tea.Model, tea.Cmd) {
	d := m.manifest.Dislocation
	switch key {
	case "esc", "q":
		if d.Searching {
			d.Searching = false
			d.Query = ""
			d.SourceCursor = 0
			d.setStatus("choose a seating plan or create a new one", false)
			return m, nil
		}
		m.manifest.Dislocation = nil
		m.manifest.setStatus("dislocation closed", false)
		return m, nil
	case "/":
		d.Searching = true
		d.Query = ""
		d.SourceCursor = 0
		return m, nil
	case "g":
		d.SourceCursor = 0
		return m, nil
	case "G":
		d.SourceCursor = len(d.sourceEntries())
		return m, nil
	case "up", "k", "ctrl+p":
		d.SourceCursor--
		d.clampSourceCursor()
		return m, nil
	case "down", "j", "ctrl+n":
		d.SourceCursor++
		d.clampSourceCursor()
		return m, nil
	case "enter":
		return m.chooseDislocationSource()
	case "backspace", "ctrl+h":
		if d.Searching {
			runes := []rune(d.Query)
			if len(runes) > 0 {
				d.Query = string(runes[:len(runes)-1])
				d.SourceCursor = 0
			}
		}
		return m, nil
	case "ctrl+u":
		if d.Searching {
			d.Query = ""
			d.SourceCursor = 0
		}
		return m, nil
	}
	if d.Searching {
		if text, ok := typedText(key); ok {
			d.Query += text
			d.SourceCursor = 0
		}
	}
	return m, nil
}

func (m Model) chooseDislocationSource() (tea.Model, tea.Cmd) {
	editor := m.manifest
	d := editor.Dislocation
	entries := d.sourceEntries()
	if d.SourceCursor < len(entries) {
		d.Data = entries[d.SourceCursor].Data.clone()
		d.Data.normalize()
		d.Stage = dislocationEditGrid
		d.Row, d.Col = 0, 0
		d.setStatus("copied · "+entries[d.SourceCursor].Label, false)
		if err := editor.persistDislocation(d.Data); err != nil {
			d.setStatus("write manifest: "+err.Error(), true)
		}
		return m, nil
	}
	if entries == nil || d.SourceCursor >= len(entries) {
		d.Stage = dislocationPickSize
		d.NewRow, d.NewCol = 0, 0
		d.setStatus("select the grid size · enter creates it", false)
	}
	return m, nil
}

func (m Model) handleDislocationSizeKey(key string) (tea.Model, tea.Cmd) {
	d := m.manifest.Dislocation
	if d.PendingG {
		d.PendingG = false
		if key == "g" {
			d.NewRow, d.NewCol = 0, 0
		}
		return m, nil
	}
	if d.HoverActive {
		d.HoverActive = false
	}
	switch key {
	case "esc":
		d.Stage = dislocationPickSource
		return m, nil
	case "up", "k":
		d.NewRow--
	case "down", "j":
		d.NewRow++
	case "left", "h":
		d.NewCol--
	case "right", "l":
		d.NewCol++
	case "K":
		d.NewRow -= 5
	case "J":
		d.NewRow += 5
	case "H":
		d.NewCol -= 5
	case "L":
		d.NewCol += 5
	case "g":
		d.PendingG = true
		return m, nil
	case "0", "home":
		d.NewCol = 0
	case "$", "end":
		d.NewCol = 9
	case "G":
		d.NewRow = 9
		d.NewCol = 9
	case "enter":
		return m.createDislocation()
	default:
		return m, nil
	}
	if d.NewRow < 0 {
		d.NewRow = 0
	}
	if d.NewRow > 9 {
		d.NewRow = 9
	}
	if d.NewCol < 0 {
		d.NewCol = 0
	}
	if d.NewCol > 9 {
		d.NewCol = 9
	}
	return m, nil
}

func (m Model) createDislocation() (tea.Model, tea.Cmd) {
	editor := m.manifest
	d := editor.Dislocation
	d.Data = d.newDataFromSize()
	d.Data.normalize()
	d.Stage = dislocationEditGrid
	d.Row, d.Col = 0, 0
	if err := editor.persistDislocation(d.Data); err != nil {
		d.setStatus("write manifest: "+err.Error(), true)
		return m, nil
	}
	d.setStatus(fmt.Sprintf("new %d×%d dislocation · i edits a station", d.Data.rowCount(), d.Data.colCount()), false)
	return m, nil
}

func (m Model) handleDislocationGridKey(key string) (tea.Model, tea.Cmd) {
	editor := m.manifest
	d := editor.Dislocation
	if d.CellEditing {
		return m.handleDislocationCellEditKey(key)
	}
	if d.PendingG {
		d.PendingG = false
		if key == "g" {
			d.Row, d.Col = 0, 0
			d.clamp()
		}
		return m, nil
	}
	switch key {
	case "esc", "q":
		m.manifest.Dislocation = nil
		m.manifest.setStatus("dislocation saved", false)
		return m, nil
	case "up", "k":
		d.move(-1, 0)
	case "down", "j":
		d.move(1, 0)
	case "left", "h":
		d.move(0, -1)
	case "right", "l":
		d.move(0, 1)
	case "K":
		d.move(-5, 0)
	case "J":
		d.move(5, 0)
	case "H":
		d.move(0, -5)
	case "L":
		d.move(0, 5)
	case "g":
		d.PendingG = true
	case "0", "home":
		d.Col = 0
		d.clamp()
	case "$", "end":
		d.Col = d.Data.colCount() - 1
		d.clamp()
	case "G":
		d.Row = d.Data.rowCount() - 1
		d.Col = d.Data.colCount() - 1
		d.clamp()
	case "i", "enter":
		d.openCellEdit()
		d.refreshSuggestions(m.dislocationRoster())
		return m, nil
	case "a":
		if d.toggleAbsent() {
			d.persist(editor)
		}
	case "e":
		d.pushUndo()
		d.setCurrent(dislocationCell{Kind: dislocationEmpty})
		d.persist(editor)
		d.setStatus("empty station", false)
	case "s":
		d.pushUndo()
		d.setCurrent(dislocationCell{Kind: dislocationSpace})
		d.persist(editor)
		d.setStatus("space", false)
	case "u":
		if d.undo() {
			d.persist(editor)
			d.setStatus("undo", false)
		}
	case "y":
		if d.yank() {
			if d.Clipboard.Kind == dislocationStudent {
				d.setStatus("yanked "+d.Clipboard.Name, false)
			} else {
				d.setStatus("yanked "+d.Clipboard.Kind.String()+" cell", false)
			}
		}
	case "p":
		if d.paste() {
			d.persist(editor)
			d.setStatus("pasted "+d.Clipboard.Kind.String()+" cell", false)
		}
	case "d":
		if d.delete() {
			d.persist(editor)
			d.setStatus("deleted "+d.Clipboard.Name, false)
		}
	}
	return m, nil
}

func (d *dislocationEditor) persist(editor *ManifestEditor) {
	if err := editor.persistDislocation(d.Data); err != nil {
		d.setStatus("write manifest: "+err.Error(), true)
		return
	}
	if d.StatusErr {
		d.setStatus("saved", false)
	}
}

func (m Model) handleDislocationCellEditKey(key string) (tea.Model, tea.Cmd) {
	editor := m.manifest
	d := editor.Dislocation
	switch key {
	case "esc":
		d.closeCellEdit()
		d.setStatus("edit cancelled", false)
		return m, nil
	case "enter":
		d.commitCellEdit()
		d.persist(editor)
		return m, nil
	case "tab":
		d.cycleSuggestion(1)
		return m, nil
	case "shift+tab":
		d.cycleSuggestion(-1)
		return m, nil
	case "up", "ctrl+p":
		d.cycleSuggestion(-1)
		return m, nil
	case "down", "ctrl+n":
		d.cycleSuggestion(1)
		return m, nil
	case "left":
		if d.EditCursor > 0 {
			d.EditCursor--
		}
	case "right":
		if d.EditCursor < len([]rune(d.EditValue)) {
			d.EditCursor++
		}
	case "home":
		d.EditCursor = 0
	case "end":
		d.EditCursor = len([]rune(d.EditValue))
	case "backspace", "ctrl+h":
		runes := []rune(d.EditValue)
		if d.EditCursor > 0 {
			d.EditValue = string(append(runes[:d.EditCursor-1], runes[d.EditCursor:]...))
			d.EditCursor--
		}
	case "delete":
		runes := []rune(d.EditValue)
		if d.EditCursor < len(runes) {
			d.EditValue = string(append(runes[:d.EditCursor], runes[d.EditCursor+1:]...))
		}
	case "ctrl+u":
		d.EditValue = ""
		d.EditCursor = 0
	default:
		if text, ok := typedText(key); ok {
			runes := []rune(d.EditValue)
			d.EditValue = string(append(append(runes[:d.EditCursor], []rune(text)...), runes[d.EditCursor:]...))
			d.EditCursor += len([]rune(text))
		}
	}
	d.refreshSuggestions(m.dislocationRoster())
	return m, nil
}

// --- rendering -------------------------------------------------------------

const (
	dislocationGridTop    = 5
	dislocationRowHeight  = 4
	dislocationCellHeight = 3
)

func (m Model) handleManifestMouse(msg tea.MouseMsg, mouse tea.Mouse) (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	if m.picker != nil {
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return m.handleModalMouse(mouse)
		}
		return m, nil
	}
	if editor.Dislocation == nil {
		return m, nil
	}
	d := editor.Dislocation
	layout := m.dislocationViewLayout()

	switch msg.(type) {
	case tea.MouseMotionMsg:
		return m.handleDislocationHover(d, mouse, layout)
	case tea.MouseClickMsg:
		if mouse.Button != tea.MouseLeft || d.CellEditing {
			return m, nil
		}
	default:
		return m, nil
	}

	contentLine := mouse.Y - layout.contentY + layout.offset
	relativeX := mouse.X - layout.contentX
	if relativeX < 0 {
		return m, nil
	}

	switch d.Stage {
	case dislocationPickSource:
		entries := d.sourceEntries()
		start := 6
		if contentLine < start {
			return m, nil
		}
		index := contentLine - start
		if index < 0 || index > len(entries) {
			return m, nil
		}
		d.SourceCursor = index
		return m.chooseDislocationSource()
	case dislocationPickSize:
		row, col, ok := dislocationGridHit(contentLine, relativeX, 10, 10, layout.width)
		if !ok {
			return m, nil
		}
		d.NewRow, d.NewCol = row, col
		return m.createDislocation()
	default:
		row, col, ok := dislocationGridHit(contentLine, relativeX, d.Data.rowCount(), d.Data.colCount(), layout.width)
		if !ok {
			return m, nil
		}
		d.Row, d.Col = row, col
		now := time.Now()
		double := !d.LastClickAt.IsZero() &&
			now.Sub(d.LastClickAt) <= dislocationCellDoubleClick &&
			d.LastClickX == mouse.X && d.LastClickY == mouse.Y
		d.LastClickAt = now
		d.LastClickRow = row
		d.LastClickCol = col
		d.LastClickX = mouse.X
		d.LastClickY = mouse.Y
		if double {
			d.openCellEdit()
			d.refreshSuggestions(m.dislocationRoster())
		}
		return m, nil
	}
}

type dislocationViewLayout struct {
	width    int
	offset   int
	contentX int
	contentY int
}

func (m Model) dislocationViewLayout() dislocationViewLayout {
	bodyHeight := m.bodyHeightForMouse()
	boxWidth, boxHeight := manifestBoxSize(m.width, bodyHeight)
	paneX := (m.width - boxWidth) / 2
	paneY := m.bodyTop() + (bodyHeight-boxHeight)/2
	lines, selected := m.dislocationLines(boxWidth - 4)
	capacity := boxHeight - 3
	if capacity < 1 {
		capacity = 1
	}
	return dislocationViewLayout{
		width:    boxWidth - 4,
		offset:   editorScrollOffset(selected, capacity, len(lines)),
		contentX: paneX + 2,
		contentY: paneY + 2,
	}
}

func (m Model) handleDislocationHover(d *dislocationEditor, mouse tea.Mouse, layout dislocationViewLayout) (tea.Model, tea.Cmd) {
	d.HoverActive = false
	contentLine := mouse.Y - layout.contentY + layout.offset
	relativeX := mouse.X - layout.contentX
	if relativeX >= 0 {
		switch d.Stage {
		case dislocationPickSize:
			if row, col, ok := dislocationGridHit(contentLine, relativeX, 10, 10, layout.width); ok {
				d.HoverActive = true
				d.HoverRow, d.HoverCol = row, col
				d.NewRow, d.NewCol = row, col
			}
		case dislocationEditGrid:
			if row, col, ok := dislocationGridHit(contentLine, relativeX, d.Data.rowCount(), d.Data.colCount(), layout.width); ok {
				d.HoverActive = true
				d.HoverRow, d.HoverCol = row, col
			}
		}
	}
	return m, nil
}

func dislocationGridHit(contentLine, x, rows, columns, width int) (int, int, bool) {
	if contentLine < dislocationGridTop {
		return 0, 0, false
	}
	line := contentLine - dislocationGridTop
	row := line / dislocationRowHeight
	if row < 0 || row >= rows || line%dislocationRowHeight >= dislocationCellHeight {
		return 0, 0, false
	}
	cellWidth := dislocationCellWidth(width, columns)
	col := x / (cellWidth + 1)
	if col < 0 || col >= columns {
		return 0, 0, false
	}
	return row, col, true
}

func (m Model) renderDislocationView(width, height int) string {
	editor := m.manifest
	if editor == nil || editor.Dislocation == nil {
		return ""
	}
	boxWidth, boxHeight := manifestBoxSize(width, height)
	lines, selected := m.dislocationLines(boxWidth - 4)
	capacity := boxHeight - 3
	if capacity < 1 {
		capacity = 1
	}
	offset := editorScrollOffset(selected, capacity, len(lines))
	if len(lines) > capacity {
		lines = lines[offset : offset+capacity]
	}
	title := "dislocazione · " + editor.Label
	pane := ui.Pane(title, lines, boxWidth, boxHeight, true)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, pane)
}

func (m Model) dislocationLines(width int) ([]string, int) {
	editor := m.manifest
	if editor == nil || editor.Dislocation == nil {
		return nil, 0
	}
	d := editor.Dislocation
	switch d.Stage {
	case dislocationPickSource:
		return m.dislocationSourceLines(width)
	case dislocationPickSize:
		return m.dislocationSizeLines(width)
	default:
		return m.dislocationGridLines(width)
	}
}

func (m Model) dislocationSourceLines(width int) ([]string, int) {
	d := m.manifest.Dislocation
	hint := "j/k move · / fuzzy find · enter copy · esc close"
	if d.Searching {
		hint = "type to filter · j/k move · enter copy · esc stop searching"
	}
	lines := []string{
		ui.DimStyle.Render(ui.Truncate(hint, width)),
		"",
		ui.Section.Render("SEATING PLANS"),
		"",
	}
	if d.Searching || d.Query != "" {
		lines = append(lines, ui.Text.Render("> "+d.Query)+ui.Cursor.Render(" "))
	} else {
		lines = append(lines, ui.DimStyle.Render("press / to fuzzy find"))
	}
	lines = append(lines, "")

	entries := d.sourceEntries()
	selected := 0
	if len(entries) == 0 {
		lines = append(lines, ui.DimStyle.Render("no seating plans found"))
	} else {
		for index, entry := range entries {
			label := entry.Label
			if index == d.SourceCursor {
				selected = len(lines)
				lines = append(lines, ui.Selected.Render("▌ "+ui.Truncate(label, width-2)))
			} else {
				lines = append(lines, "  "+ui.Truncate(label, width-2))
			}
		}
	}
	createLabel := "＋ create a new dislocation"
	if d.SourceCursor == len(entries) {
		selected = len(lines)
		lines = append(lines, ui.Selected.Render("▌ "+createLabel))
	} else {
		lines = append(lines, "  "+ui.AccentTx.Render(createLabel))
	}
	if d.Status != "" {
		lines = append(lines, "", dislocationStatusLine(d, width))
	}
	return lines, selected
}

func (m Model) dislocationSizeLines(width int) ([]string, int) {
	d := m.manifest.Dislocation
	anchorRow, anchorCol := d.NewRow, d.NewCol
	rows := anchorRow + 1
	columns := anchorCol + 1
	notice := m.dislocationCapacityWarning(rows * columns)
	if notice != "" {
		notice = ui.Warn.Render(ui.Truncate(notice, width))
	} else if roster := m.dislocationRoster(); len(roster) > 0 {
		notice = ui.Success.Render(fmt.Sprintf("enough stations for %d students", len(roster)))
	}
	lines := []string{
		ui.DimStyle.Render(ui.Truncate("hjkl move · HJKL 5 cells · enter creates · esc back", width)),
		"",
		ui.Section.Render(fmt.Sprintf("NEW DISLOCATION · %d rows × %d columns · %d stations", rows, columns, rows*columns)),
		notice,
		"",
	}
	lines = append(lines, dislocationGridLines(dislocationData{}, 10, 10, anchorRow, anchorCol, true, d.HoverActive, d.HoverRow, d.HoverCol, width)...)
	lines = append(lines, "", ui.DimStyle.Render("highlighted area becomes the classroom grid"))
	selected := dislocationGridTop + anchorRow*dislocationRowHeight + 1
	return lines, selected
}

func (m Model) dislocationGridLines(width int) ([]string, int) {
	d := m.manifest.Dislocation
	info := "no selection"
	if cell := d.current(); cell != nil {
		switch cell.Kind {
		case dislocationStudent:
			info = cell.Name
			if d.Data.isAbsent(cell.Name) {
				info += " · assente"
			}
		case dislocationSpace:
			info = "space"
		default:
			info = "empty station"
		}
	}
	hint := "hjkl move · HJKL 5 · gg/G · 0/$ · i edit · a absent · e empty · s space · y/p copy/paste · d delete · u undo · esc close"
	missing := m.dislocationMissingStudents(d.Data)
	notice := ui.Success.Render("all students are seated")
	if len(missing) > 0 {
		notice = ui.Warn.Render(ui.Truncate("not seated: "+strings.Join(missing, ", "), width))
	}
	lines := []string{
		ui.DimStyle.Render(ui.Truncate(hint, width)),
		"",
		ui.Text.Render(fmt.Sprintf("row %d · column %d · %s", d.Row+1, d.Col+1, info)),
		notice,
		"",
	}
	lines = append(lines, dislocationGridLines(d.Data, d.Data.rowCount(), d.Data.colCount(), d.Row, d.Col, false, d.HoverActive, d.HoverRow, d.HoverCol, width)...)
	lines = append(lines, "", renderDislocationLegend(width))
	selected := dislocationGridTop + d.Row*dislocationRowHeight + 1
	if d.CellEditing {
		lines = append(lines, "")
		start := len(lines)
		editLines := m.dislocationEditLines(width)
		lines = append(lines, editLines...)
		if len(editLines) > 1 {
			selected = start + 1
		} else {
			selected = start
		}
	}
	if d.Status != "" {
		lines = append(lines, dislocationStatusLine(d, width))
	}
	return lines, selected
}

func (m Model) dislocationCapacityWarning(stations int) string {
	roster := m.dislocationRoster()
	if len(roster) == 0 || stations >= len(roster) {
		return ""
	}
	return fmt.Sprintf("not enough stations: %d for %d students", stations, len(roster))
}

func dislocationStatusLine(d *dislocationEditor, width int) string {
	style := ui.Success
	if d.StatusErr {
		style = ui.Error
	}
	return style.Render(ui.Truncate(d.Status, width))
}

func renderDislocationLegend(width int) string {
	parts := []string{
		ui.Success.Render("● student"),
		ui.DimStyle.Render("○ empty"),
		ui.Override.Render("┄ space"),
		ui.Warn.Render("× absent"),
	}
	return ui.Truncate(strings.Join(parts, "   "), width)
}

func (m Model) dislocationEditLines(width int) []string {
	d := m.manifest.Dislocation
	lines := []string{ui.Section.Render("station")}
	value := d.EditValue
	cursor := ui.Cursor.Render(" ")
	if d.EditCursor >= len([]rune(value)) {
		value += cursor
	} else {
		runes := []rune(value)
		value = string(runes[:d.EditCursor]) + cursor + string(runes[d.EditCursor:])
	}
	lines = append(lines, "  "+ui.Text.Render(value))
	if len(d.Suggestions) > 0 {
		max := 6
		if len(d.Suggestions) < max {
			max = len(d.Suggestions)
		}
		start := 0
		if d.SuggestionIndex >= max {
			start = d.SuggestionIndex - max + 1
		}
		lines = append(lines, ui.DimStyle.Render("  tab completes · suggestions"))
		for index := start; index < len(d.Suggestions) && index < start+max; index++ {
			name := d.Suggestions[index]
			if index == d.SuggestionIndex {
				lines = append(lines, ui.Selected.Render("▌ "+ui.Truncate(name, width-2)))
			} else {
				lines = append(lines, "  "+ui.Truncate(name, width-2))
			}
		}
	}
	return lines
}

func dislocationGridLines(data dislocationData, rows, columns, cursorRow, cursorCol int, sizeSelect, hoverActive bool, hoverRow, hoverCol, width int) []string {
	if rows <= 0 || columns <= 0 {
		return nil
	}
	cellWidth := dislocationCellWidth(width, columns)
	out := make([]string, 0, rows*dislocationRowHeight)
	for row := 0; row < rows; row++ {
		cellLines := make([][]string, columns)
		for col := 0; col < columns; col++ {
			contents := dislocationCell{}
			if row < len(data.Rows) && col < len(data.Rows[row]) {
				contents = data.Rows[row][col]
			}
			selected := row == cursorRow && col == cursorCol
			highlighted := sizeSelect && row <= cursorRow && col <= cursorCol
			hovered := hoverActive && row == hoverRow && col == hoverCol
			absent := contents.Kind == dislocationStudent && data.isAbsent(contents.Name)
			cellLines[col] = renderDislocationCell(contents, absent, selected, highlighted, hovered, cellWidth)
		}
		for line := 0; line < dislocationCellHeight; line++ {
			parts := make([]string, 0, columns)
			for col := 0; col < columns; col++ {
				parts = append(parts, cellLines[col][line])
			}
			out = append(out, strings.Join(parts, " "))
		}
		if row < rows-1 {
			out = append(out, "")
		}
	}
	return out
}

func dislocationCellWidth(width, columns int) int {
	if columns < 1 {
		columns = 1
	}
	cellWidth := (width - (columns - 1)) / columns
	if cellWidth > 16 {
		cellWidth = 16
	}
	if cellWidth < 4 {
		cellWidth = 4
	}
	return cellWidth
}

// renderDislocationCell draws a borderless tinted block. The three lines keep
// the mouse grid geometry simple and give the plan some visual weight.
func renderDislocationCell(cell dislocationCell, absent, selected, highlighted, hovered bool, width int) []string {
	if width < 1 {
		width = 1
	}
	label := ""
	switch cell.Kind {
	case dislocationStudent:
		label = abbreviation(cell.Name)
		if absent {
			label = "× " + label
		}
	case dislocationSpace:
		label = "spazio"
	default:
		label = "libero"
	}
	marker := ""
	contentWidth := width
	if selected && width > 1 {
		marker = "▌"
		contentWidth = width - 1
	}
	label = ui.Truncate(label, contentWidth)
	blank := marker + strings.Repeat(" ", contentWidth)
	lines := []string{
		blank,
		marker + centerDislocationText(label, contentWidth),
		blank,
	}
	style := dislocationCellStyle(cell.Kind, absent, selected, highlighted, hovered)
	for index := range lines {
		lines[index] = style.Render(lines[index])
	}
	return lines
}

func centerDislocationText(value string, width int) string {
	value = ui.Truncate(value, width)
	padding := width - lipgloss.Width(value)
	if padding < 0 {
		padding = 0
	}
	left := padding / 2
	right := padding - left
	return strings.Repeat(" ", left) + value + strings.Repeat(" ", right)
}

func dislocationCellStyle(kind dislocationCellKind, absent, selected, highlighted, hovered bool) lipgloss.Style {
	if selected || highlighted {
		background := ui.SelBg
		if hovered {
			background = ui.SelBgHover
		}
		style := lipgloss.NewStyle().Background(background).Foreground(ui.Accent)
		if selected {
			style = style.Bold(true)
		}
		return style
	}
	if absent {
		background := ui.YellowBg
		if hovered {
			background = ui.YellowBgHover
		}
		return lipgloss.NewStyle().Background(background).Foreground(ui.Ink).Bold(true)
	}
	switch kind {
	case dislocationStudent:
		background := ui.GreenBg
		if hovered {
			background = ui.GreenBgHover
		}
		return lipgloss.NewStyle().Background(background).Foreground(ui.Ink)
	case dislocationSpace:
		background := ui.MagentaBg
		if hovered {
			background = ui.MagentaHover
		}
		return lipgloss.NewStyle().Background(background).Foreground(ui.Ink)
	default:
		background := ui.DimBg
		if hovered {
			background = ui.DimBgHover
		}
		return lipgloss.NewStyle().Background(background).Foreground(ui.Dim)
	}
}

// abbreviation turns "Mario Marino" into "M. Marino" for the compact cells.
func abbreviation(name string) string {
	fields := strings.Fields(name)
	if len(fields) <= 1 {
		return name
	}
	first := []rune(fields[0])
	if len(first) == 0 {
		return name
	}
	return string(first[0]) + ". " + fields[len(fields)-1]
}
