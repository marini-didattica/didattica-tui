package app

import (
	"sort"

	tea "github.com/charmbracelet/bubbletea"

	"didattica-tui/internal/materiale"
)

// singleGradeEntry is one vote inside a class-level additional-grades file.
// The same student can appear several times, once per entry index.
type singleGradeEntry struct {
	Class        string
	Cohort       string
	Path         string
	Title        string
	StudentKey   string
	StudentName  string
	Date         string
	Index        int
	Grade        *float64
	CountInStats bool
	Linkable     bool
	Comment      string
	Annotation   string
}

func (m Model) singleGradeOrder() []int {
	order := make([]int, 0)
	for index := range m.state.Cohorts {
		if m.state.Cohorts[index].Kind == "additional" {
			order = append(order, index)
		}
	}
	mode := m.singleSort.left
	sort.SliceStable(order, func(i, j int) bool {
		a := m.state.Cohorts[order[i]]
		b := m.state.Cohorts[order[j]]
		return lessByMode(
			mode,
			cohortName(a), cohortName(b),
			manifestDate(a.Manifest), manifestDate(b.Manifest),
			nil, nil,
		)
	})
	return order
}

func (m Model) singleGradeAt(position int) *materiale.Cohort {
	order := m.singleGradeOrder()
	if position < 0 || position >= len(order) {
		return nil
	}
	return &m.state.Cohorts[order[position]]
}

func (m Model) selectedSingleGradeCohort() *materiale.Cohort {
	if m.mode != ModeSingleGrades {
		return nil
	}
	return m.singleGradeAt(m.leftCursor)
}

func (m Model) singleGradeIndex(class, name string) int {
	for position, index := range m.singleGradeOrder() {
		cohort := m.state.Cohorts[index]
		if cohort.Class == class && cohort.Name == name {
			return position
		}
	}
	return -1
}

// singleGradeEntries returns the votes of the selected file, grouped by
// student and then by entry index.
func (m Model) singleGradeEntries() []singleGradeEntry {
	cohort := m.selectedSingleGradeCohort()
	if cohort == nil {
		return nil
	}
	title := cohort.Name
	if cohort.Title != nil && *cohort.Title != "" {
		title = *cohort.Title
	}
	entries := make([]singleGradeEntry, 0, len(cohort.Students))
	for _, student := range cohort.Students {
		if student.Kind != "additional" {
			continue
		}
		index := 0
		if student.EntryIndex != nil {
			index = *student.EntryIndex
		}
		entries = append(entries, singleGradeEntry{
			Class:        cohort.Class,
			Cohort:       cohort.Name,
			Path:         cohort.ManifestPath,
			Title:        title,
			StudentKey:   student.Slug,
			StudentName:  student.DisplayName,
			Date:         pointerString(student.Date),
			Index:        index,
			Grade:        student.Grade,
			CountInStats: student.CountInStats,
			Linkable:     student.Linkable,
			Comment:      pointerString(student.Comment),
			Annotation:   pointerString(student.Annotation),
		})
	}
	mode := m.singleSort.right
	sort.SliceStable(entries, func(i, j int) bool {
		return lessByMode(
			mode,
			entries[i].StudentName, entries[j].StudentName,
			entries[i].Date, entries[j].Date,
			entries[i].Grade, entries[j].Grade,
		)
	})
	return entries
}

func (m Model) selectedSingleGradeEntry() (singleGradeEntry, bool) {
	entries := m.singleGradeEntries()
	if len(entries) == 0 {
		return singleGradeEntry{}, false
	}
	index := m.rightCursor
	if index < 0 {
		index = 0
	}
	if index >= len(entries) {
		index = len(entries) - 1
	}
	return entries[index], true
}

func (m Model) singleGradeEntryPosition(student string, index int) int {
	for position, entry := range m.singleGradeEntries() {
		if entry.StudentKey == student && entry.Index == index {
			return position
		}
	}
	return -1
}

func (m Model) openSingleGradeManifest() (tea.Model, tea.Cmd) {
	cohort := m.selectedSingleGradeCohort()
	if cohort == nil {
		m.setStatus("no single-grade file selected", false)
		return m, nil
	}
	return m.openCorrectionManifest(cohort)
}

func (m Model) openSingleGradeEditor(entry singleGradeEntry) (tea.Model, tea.Cmd) {
	object, err := readJSONObject(entry.Path)
	if err != nil {
		m.setStatus("open single grade: "+err.Error(), true)
		return m, nil
	}
	entries, ok := object[entry.StudentKey].([]any)
	if !ok || entry.Index < 0 || entry.Index >= len(entries) {
		m.setStatus("single grade entry not found", true)
		return m, nil
	}
	label := "single grade · " + entry.StudentName
	if entry.Index > 0 {
		label += " #" + meNumberText(float64(entry.Index+1))
	}
	return m.openSingleGradeObject(entry.Path, label, entry.StudentKey, entry.Index, object)
}

func (m Model) openSelectedSingleGradeEditor() (tea.Model, tea.Cmd) {
	entry, ok := m.selectedSingleGradeEntry()
	if !ok {
		m.setStatus("no single grade selected", false)
		return m, nil
	}
	return m.openSingleGradeEditor(entry)
}

func (m Model) openSingleGradeObject(path, label, student string, index int, object map[string]any) (tea.Model, tea.Cmd) {
	editor := &ManifestEditor{
		Path:       path,
		Label:      label,
		Kind:       manifestSingleGrade,
		Data:       object,
		StudentKey: student,
		EntryIndex: index,
	}
	editor.Fields = meBuildFields(editor)
	editor.clamp()
	m.manifest = editor
	return m, nil
}

// appendSingleGradeEntry adds a new placeholder vote for a student and opens
// the single-grade editor on it. The file is written only when the editor is
// committed.
func (m Model) appendSingleGradeEntry(path, studentKey, label string) (tea.Model, tea.Cmd) {
	object, err := readJSONObject(path)
	if err != nil {
		m.setStatus("open single grades: "+err.Error(), true)
		return m, nil
	}
	var entries []any
	if raw, ok := object[studentKey]; ok {
		parsed, ok := raw.([]any)
		if !ok {
			m.setStatus("student entry is not a list", true)
			return m, nil
		}
		entries = parsed
	}
	index := len(entries)
	entries = append(entries, map[string]any{"grade": nil})
	object[studentKey] = entries
	return m.openSingleGradeObject(path, label, studentKey, index, object)
}

func (m Model) openSelectedSingleGradeManifestExternal() (tea.Model, tea.Cmd) {
	cohort := m.selectedSingleGradeCohort()
	if cohort == nil {
		m.setStatus("no single-grade file selected", false)
		return m, nil
	}
	return m.editPath(cohort.ManifestPath, "single grades")
}

func (m Model) selectedSingleGradeExternalPath() string {
	if cohort := m.selectedSingleGradeCohort(); cohort != nil {
		if entry, ok := m.selectedSingleGradeEntry(); ok && m.focus == FocusRight {
			return entry.Path
		}
		return cohort.ManifestPath
	}
	return ""
}
