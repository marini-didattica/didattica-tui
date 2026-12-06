package app

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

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
	Published    bool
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
	// Group by class first, like the corrections pane, so the headers stay
	// contiguous under every sort mode.
	sort.SliceStable(order, func(i, j int) bool {
		a := m.state.Cohorts[order[i]]
		b := m.state.Cohorts[order[j]]
		if strings.ToLower(a.Class) != strings.ToLower(b.Class) {
			return strings.ToLower(a.Class) < strings.ToLower(b.Class)
		}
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
			Published:    student.Published,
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

// openSingleGradeForStudent opens the single-grade editor on one additional
// student entry, identified by its snapshot record.
func (m Model) openSingleGradeForStudent(student *materiale.Student) (tea.Model, tea.Cmd) {
	if student == nil || student.CorrectionPath == nil {
		m.setStatus("this student has no grade file", true)
		return m, nil
	}
	index := 0
	if student.EntryIndex != nil {
		index = *student.EntryIndex
	}
	entry := singleGradeEntry{
		Class:       student.Class,
		Cohort:      student.Cohort,
		Path:        *student.CorrectionPath,
		StudentKey:  student.Slug,
		StudentName: student.DisplayName,
		Index:       index,
	}
	return m.openSingleGradeEditor(entry)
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

// openSingleGradeFilePicker lists the single-grade files of one class for the
// "add grade" flow. The last item creates a new file.
func (m Model) openSingleGradeFilePicker(class, studentKey, studentName string) (tea.Model, tea.Cmd) {
	items := make([]PickerItem, 0)
	for _, index := range m.singleGradeOrder() {
		cohort := m.state.Cohorts[index]
		if class != "" && cohort.Class != class {
			continue
		}
		title := cohort.Name
		if cohort.Title != nil && *cohort.Title != "" {
			title = *cohort.Title
		}
		label := cohort.Class + " / " + cohort.Name + " · " + title
		if date := manifestDate(cohort.Manifest); date != "" {
			label += " · " + date
		}
		items = append(items, PickerItem{
			Label:       label,
			Path:        cohort.ManifestPath,
			Class:       cohort.Class,
			StudentKey:  studentKey,
			StudentName: studentName,
		})
	}
	items = append(items, PickerItem{
		Label:       "＋ create new single-grade file",
		Class:       class,
		StudentKey:  studentKey,
		StudentName: studentName,
		IsNew:       true,
	})
	title := "Add grade"
	if studentName != "" {
		title += " · " + studentName
	}
	m.picker = &Picker{
		Title:  title + " · choose a single-grade file",
		Kind:   PickerSingleGradeFile,
		Items:  items,
		Cursor: 0,
	}
	return m, nil
}

// singleGradeClasses lists the classes known to the snapshot, sorted.
func (m Model) singleGradeClasses() []string {
	seen := make(map[string]bool, len(m.state.Cohorts))
	classes := make([]string, 0, len(m.state.Cohorts))
	for _, cohort := range m.state.Cohorts {
		if cohort.Class == "" || seen[cohort.Class] {
			continue
		}
		seen[cohort.Class] = true
		classes = append(classes, cohort.Class)
	}
	sort.Strings(classes)
	return classes
}

// openSingleGradeClassPicker asks which class the new single-grade file
// belongs to. The cursor starts on the class under the cursor when n was
// pressed; with a single class the picker is skipped.
func (m Model) openSingleGradeClassPicker(defaultClass, studentKey, studentName string) (tea.Model, tea.Cmd) {
	classes := m.singleGradeClasses()
	if len(classes) == 0 {
		if defaultClass == "" {
			m.setStatus("no classes in the snapshot", true)
			return m, nil
		}
		classes = []string{defaultClass}
	}
	if len(classes) == 1 {
		return m.openSingleGradeFileInput(classes[0], studentKey, studentName)
	}

	items := make([]PickerItem, 0, len(classes))
	cursor := 0
	for index, class := range classes {
		item := PickerItem{Label: class, Class: class}
		if studentKey != "" && class == defaultClass {
			// The student entry only makes sense in their own class.
			item.StudentKey = studentKey
			item.StudentName = studentName
		}
		items = append(items, item)
		if class == defaultClass {
			cursor = index
		}
	}
	m.picker = &Picker{
		Title:  "New single-grade file · choose a class",
		Kind:   PickerSingleGradeClass,
		Items:  items,
		Cursor: cursor,
	}
	return m, nil
}

// openSingleGradeFileInput asks for the file name once the class is known.
func (m Model) openSingleGradeFileInput(class, studentKey, studentName string) (tea.Model, tea.Cmd) {
	if class == "" {
		m.setStatus("no class selected", false)
		return m, nil
	}
	m.input = &InputState{
		Kind:           InputNewSingleGradeFile,
		Label:          "New single-grade file · " + class,
		NewClass:       class,
		NewStudentKey:  studentKey,
		NewStudentName: studentName,
		NewOpenEntry:   studentKey != "",
	}
	return m, nil
}

func (m Model) openGradeNewSingleGradePicker() (tea.Model, tea.Cmd) {
	class, ok := m.selectedGradeClass()
	if !ok {
		m.setStatus("no class selected", false)
		return m, nil
	}
	student, ok := m.selectedGradeStudent()
	if !ok {
		m.setStatus("no student selected", false)
		return m, nil
	}
	return m.openSingleGradeFilePicker(class.Name, student.Slug, student.Name)
}

// newSingleGradeFromPane backs `n`. On a cohort/file row (left focus) it
// creates a new single-grade file in the class of the current selection; on a
// student/vote row (right focus) it adds a new vote for that student, choosing
// or creating the file exactly like the calendar flow.
func (m Model) newSingleGradeFromPane() (tea.Model, tea.Cmd) {
	class := ""

	switch m.mode {
	case ModeSingleGrades:
		if m.focus == FocusRight {
			if entry, ok := m.selectedSingleGradeEntry(); ok {
				// The file is already selected here: append directly.
				return m.appendSingleGradeEntry(entry.Path, entry.StudentKey, "new grade · "+entry.StudentName)
			}
		}
		if cohort := m.selectedSingleGradeCohort(); cohort != nil {
			class = cohort.Class
		}
	case ModeCorrections:
		if m.focus == FocusRight {
			student := m.selectedStudent()
			if student == nil {
				m.setStatus("no student selected", false)
				return m, nil
			}
			return m.openSingleGradeFilePicker(student.Class, student.Slug, student.DisplayName)
		}
		if cohort := m.selectedCohort(); cohort != nil {
			class = cohort.Class
		}
	}

	if class == "" {
		if selected, ok := m.selectedGradeClass(); ok {
			class = selected.Name
		}
	}
	if class == "" {
		m.setStatus("no class selected", false)
		return m, nil
	}
	return m.openSingleGradeClassPicker(class, "", "")
}

func sanitizeSingleGradeName(raw string) string {
	text := strings.ToLower(strings.TrimSpace(raw))
	var builder strings.Builder
	dash := false
	for _, value := range text {
		switch {
		case value >= 'a' && value <= 'z', value >= '0' && value <= '9', value == '_':
			builder.WriteRune(value)
			dash = false
		case value == ' ' || value == '-':
			if !dash && builder.Len() > 0 {
				builder.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(builder.String(), "-")
}

func humanizeSingleGradeName(name string) string {
	text := strings.ReplaceAll(name, "-", " ")
	text = strings.ReplaceAll(text, "_", " ")
	return text
}

func (m Model) createSingleGradeFile(input *InputState) (tea.Model, tea.Cmd) {
	name := sanitizeSingleGradeName(input.Value)
	if name == "" {
		m.setStatus("file name required", true)
		return m, nil
	}
	class := input.NewClass
	if class == "" {
		m.setStatus("no class selected", true)
		return m, nil
	}
	path := filepath.Join(m.root, "content", "raw", "private", "admin", "corrections", class, name+".json")
	if _, err := os.Stat(path); err == nil {
		m.setStatus("file already exists: "+name+".json", true)
		return m, nil
	}
	object := map[string]any{
		"$schema":        "../../misc/additional-grades.schema.json",
		"date":           time.Now().Format(time.DateOnly),
		"title":          humanizeSingleGradeName(name),
		"publish":        true,
		"count-in-stats": true,
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		m.setStatus("create single-grade file: "+err.Error(), true)
		return m, nil
	}
	if err := writeJSONObject(path, object); err != nil {
		m.setStatus("create single-grade file: "+err.Error(), true)
		return m, nil
	}
	if input.NewOpenEntry && input.NewStudentKey != "" {
		return m.appendSingleGradeEntry(path, input.NewStudentKey, "new grade · "+input.NewStudentName)
	}
	m.setStatus("created "+class+"/"+name+".json", false)
	return m.openManifestObject(path, "single grades · "+class+"/"+name, manifestAdditional, object, nil)
}
