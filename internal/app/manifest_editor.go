package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"didattica-tui/internal/materiale"
	"didattica-tui/internal/ui"
)

// manifestKind selects the layout used by the in-TUI manifest editor.
type manifestKind int

const (
	manifestExam manifestKind = iota
	manifestCorrection
	manifestCorrectionStudent
	manifestAdditional
	manifestSingleGrade
	manifestGeneric
)

// meValueKind is the scalar type of an editable field.
type meValueKind int

const (
	meText meValueKind = iota
	meNumber
	meInt
	meBool
	mePublish
	meList
	meGradeOverride
	meReadOnly
)

// meSegment addresses one level of a JSON object/array.
type meSegment struct {
	Key   string
	Index int
	IsIdx bool
}

func meKey(key string) meSegment { return meSegment{Key: key} }
func meIdx(index int) meSegment  { return meSegment{Index: index, IsIdx: true} }

func mePath(keys ...string) []meSegment {
	path := make([]meSegment, 0, len(keys))
	for _, key := range keys {
		path = append(path, meKey(key))
	}
	return path
}

// meField is one editable property shown as a label/value row.
type meField struct {
	Label       string
	Path        []meSegment
	Kind        meValueKind
	Default     any
	Placeholder string
	PerSet      bool
	Group       string
	ReadOnly    bool
	Multiline   bool
	Advanced    bool
}

type meRowKind int

const (
	meRowField meRowKind = iota
	meRowCategory
	meRowExercise
	meRowTotal
	meRowDislocation
)

// Points cell rendering kinds: a value, a dim dash for an exercise that is not
// part of the set, and a red marker for one that is part of it but has no
// points value.
const (
	mePointsValue = iota
	mePointsExcluded
	mePointsMissing
)

type meRow struct {
	Kind  meRowKind
	Field int
	Cat   int
	Ex    int
}

// meTarget identifies the value being edited.
type meTarget struct {
	Field int // index into Fields, -1 for table rows
	Cat   int
	Ex    int
	Name  string // table column: id/title/points/difficulty/sets/file/answer-file/tag/intro
	Set   string // per-set value target
}

// ManifestEditor is the in-TUI JSON editor state.
type ManifestEditor struct {
	Path   string
	Label  string
	Kind   manifestKind
	Data   map[string]any
	Sets   []string
	Fields []meField

	// Single-grade editors address one entry inside Data[StudentKey][EntryIndex].
	StudentKey string
	EntryIndex int

	Row       int
	Cell      int
	ActiveSet int

	// SectionCell and ExerciseCell remember the column separately for section
	// (category) rows and exercise rows. The two kinds of rows align their
	// columns differently, so a single cursor would jump to another column
	// when crossing a section banner.
	SectionCell  int
	ExerciseCell int

	ShowOptional bool
	pendingG     bool

	SetPopup    bool
	PopupRow    int
	PopupTarget meTarget

	Editing       bool
	EditValue     string
	EditCursor    int
	EditMultiline bool
	EditScroll    int
	EditTarget    meTarget
	EditFromPopup bool

	Status    string
	StatusErr bool

	// Dislocation is non-nil while the seating-plan editor is open on top of
	// this manifest editor.
	Dislocation *dislocationEditor

	// Summary holds extra read-only lines (score summary) appended by the view.
	Summary []string
}

// --- opening ---------------------------------------------------------------

func (m Model) openExamManifest(test *materiale.Test) (tea.Model, tea.Cmd) {
	if test == nil {
		m.setStatus("no test selected", false)
		return m, nil
	}
	if test.DescriptorPath == "" {
		m.setStatus("this test has no descriptor", true)
		return m, nil
	}
	object, err := readJSONObject(test.DescriptorPath)
	if err != nil {
		m.setStatus("open test manifest: "+err.Error(), true)
		return m, nil
	}
	fallback := make([]string, 0, len(test.Sets))
	for _, set := range test.Sets {
		fallback = append(fallback, set.Name)
	}
	return m.openManifestObject(test.DescriptorPath, "test manifest · "+test.Name, manifestExam, object, fallback)
}

func (m Model) openCorrectionManifest(cohort *materiale.Cohort) (tea.Model, tea.Cmd) {
	if cohort == nil {
		m.setStatus("no cohort selected", false)
		return m, nil
	}
	if cohort.ManifestPath == "" {
		m.setStatus("this cohort has no manifest", true)
		return m, nil
	}
	object, err := readJSONObject(cohort.ManifestPath)
	if err != nil {
		m.setStatus("open manifest: "+err.Error(), true)
		return m, nil
	}
	kind := manifestCorrection
	label := "manifest · " + cohort.Class + "/" + cohort.Name
	if cohort.Kind == "additional" {
		kind = manifestAdditional
		label = "additional grades · " + cohort.Class + "/" + cohort.Name
	}
	return m.openManifestObject(cohort.ManifestPath, label, kind, object, nil)
}

func (m Model) openCorrectionStudent(path, label string) (tea.Model, tea.Cmd) {
	if path == "" {
		m.setStatus("this student has no correction", false)
		return m, nil
	}
	object, err := readJSONObject(path)
	if err != nil {
		m.setStatus("open correction: "+err.Error(), true)
		return m, nil
	}
	return m.openManifestObject(path, "correction · "+label, manifestCorrectionStudent, object, nil)
}

func (m Model) openManifestObject(path, label string, kind manifestKind, object map[string]any, fallbackSets []string) (tea.Model, tea.Cmd) {
	editor := &ManifestEditor{
		Path:  path,
		Label: label,
		Kind:  kind,
		Data:  object,
	}
	if kind == manifestExam {
		editor.Sets = meSetList(object["sets"])
		if len(editor.Sets) == 0 {
			editor.Sets = append(editor.Sets, fallbackSets...)
		}
		if len(editor.Sets) == 0 {
			editor.Sets = []string{"default"}
		}
	}
	if m.manifest != nil {
		m.manifestBack = append(m.manifestBack, m.manifest)
		m.manifestForward = nil
	} else {
		m.manifestBack = nil
		m.manifestForward = nil
	}
	editor.Fields = meBuildFields(editor)
	if kind == manifestCorrectionStudent {
		// The per-correction publish override defaults to the cohort manifest.
		if _, cohort := m.studentAndCohortByCorrectionPath(path); cohort != nil && cohort.Manifest != nil {
			for index := range editor.Fields {
				if editor.Fields[index].Label == "publish" {
					editor.Fields[index].Default = resolvePublishState(
						cohort.Manifest.PublishState,
						cohort.Manifest.Publish,
					)
				}
			}
		}
	}
	editor.clamp()
	m.manifest = editor
	return m, nil
}

// editCurrentManifest replaces the old external-editor `e` binding with the
// in-TUI popup editor. The target mirrors what `e` used to open.
func (m Model) editCurrentManifest() (tea.Model, tea.Cmd) {
	if m.mode == ModeTests {
		if m.focus == FocusLeft {
			return m.openExamManifest(m.selectedTest())
		}
		attempt := m.selectedAttempt()
		if attempt == nil {
			m.setStatus("no student selected", false)
			return m, nil
		}
		if !attempt.HasCorrection || attempt.CorrectionPath == "" {
			m.setStatus("this student has no correction", false)
			return m, nil
		}
		return m.openCorrectionStudent(attempt.CorrectionPath, attempt.DisplayName)
	}

	if m.focus == FocusLeft {
		return m.openCorrectionManifest(m.selectedCohort())
	}
	student := m.selectedStudent()
	if student == nil {
		m.setStatus("no student selected", false)
		return m, nil
	}
	if !student.HasCorrection || student.CorrectionPath == nil {
		m.setStatus("this student has no correction", false)
		return m, nil
	}
	return m.openCorrectionStudent(*student.CorrectionPath, student.DisplayName)
}

// editCurrentManifestExternal is the old `e` behaviour, now bound to `E`.
func (m Model) editCurrentManifestExternal() (tea.Model, tea.Cmd) {
	if m.mode == ModeTests {
		if m.focus == FocusLeft {
			return m.editTestDescriptor()
		}
		return m.editCorrection()
	}
	if m.focus == FocusLeft {
		return m.editManifest()
	}
	return m.editCorrection()
}

// openExerciseFile implements `ge`: it opens the Typst source of the selected
// exercise in the configured external editor. Exercise paths in the manifest
// are relative to the descriptor that contains them.
func (m Model) openExerciseFile() (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	rows := editor.rows()
	if editor.Row < 0 || editor.Row >= len(rows) {
		return m, nil
	}
	row := rows[editor.Row]
	if row.Kind != meRowExercise {
		editor.setStatus("ge: select an exercise row", true)
		return m, nil
	}
	exercise := editor.exerciseMap(row.Cat, row.Ex)
	if exercise == nil {
		editor.setStatus("exercise not found", true)
		return m, nil
	}
	file := meFormatValue(meText, exercise["file"])
	if file == "" || file == "—" {
		editor.setStatus("this exercise has no file", true)
		return m, nil
	}
	path := file
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(editor.Path), file)
	}
	if _, err := os.Stat(path); err != nil {
		editor.setStatus("exercise file: "+err.Error(), true)
		return m, nil
	}
	if m.runner == nil {
		editor.setStatus("no editor available", true)
		return m, nil
	}
	editor.setStatus("editing "+file+"…", false)
	cmd := m.runner.EditorCommand(path)
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return editorDoneMsg{path: path, err: err}
	})
}

// editMultilineFieldExternal opens the selected multiline property in the
// external editor. The value is staged in a temp file and written back into
// the JSON when the editor exits.
func (m Model) editMultilineFieldExternal() (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	rows := editor.rows()
	if editor.Row < 0 || editor.Row >= len(rows) {
		return m, nil
	}
	row := rows[editor.Row]
	if row.Kind != meRowField {
		editor.setStatus("e: select a multiline field", true)
		return m, nil
	}
	field := editor.Fields[row.Field]
	if !field.Multiline {
		editor.setStatus("e: this field is not multiline", true)
		return m, nil
	}
	if m.runner == nil {
		editor.setStatus("no editor available", true)
		return m, nil
	}
	value := editor.fieldEditText(field)
	temp, err := os.CreateTemp("", "didattica-field-*.typ")
	if err != nil {
		editor.setStatus("temp file: "+err.Error(), true)
		return m, nil
	}
	path := temp.Name()
	if _, err := temp.WriteString(value); err != nil {
		_ = temp.Close()
		_ = os.Remove(path)
		editor.setStatus("temp file: "+err.Error(), true)
		return m, nil
	}
	_ = temp.Close()

	target := meTarget{Field: row.Field, Cat: -1, Ex: -1}
	editor.setStatus("editing "+field.Label+"…", false)
	cmd := m.runner.EditorCommand(path)
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return externalFieldEditedMsg{path: path, target: target, err: err}
	})
}

func (m Model) handleExternalFieldEdited(msg externalFieldEditedMsg) (tea.Model, tea.Cmd) {
	defer os.Remove(msg.path)
	if msg.err != nil {
		m.setStatus("editor: "+msg.err.Error(), true)
		return m, nil
	}
	if m.manifest == nil {
		return m, nil
	}
	data, err := os.ReadFile(msg.path)
	if err != nil {
		m.setStatus("read edited field: "+err.Error(), true)
		return m, nil
	}
	value := strings.TrimSuffix(string(data), "\n")
	editor := m.manifest
	editor.EditTarget = msg.target
	editor.EditValue = value
	editor.EditFromPopup = false
	editor.commit()
	return m, nil
}

// openCorrespondingManifest backs `m` inside the editors: the correction
// editor jumps to its cohort manifest, the single-grade editor to its cohort
// file (sharing the in-memory data, so pending edits are kept).
func (m Model) openCorrespondingManifest() (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	switch editor.Kind {
	case manifestCorrectionStudent:
		_, cohort := m.studentAndCohortByCorrectionPath(editor.Path)
		if cohort == nil {
			editor.setStatus("cohort not found for this correction", true)
			return m, nil
		}
		return m.openCorrectionManifest(cohort)
	case manifestSingleGrade:
		label := "single grades"
		if cohort := m.cohortByManifestPath(editor.Path); cohort != nil {
			label = "single grades · " + cohort.Class + "/" + cohort.Name
		}
		return m.openManifestObject(editor.Path, label, manifestAdditional, editor.Data, nil)
	default:
		editor.setStatus("m: this editor has no corresponding manifest", true)
		return m, nil
	}
}

func (m Model) cohortByManifestPath(path string) *materiale.Cohort {
	if path == "" {
		return nil
	}
	for index := range m.state.Cohorts {
		if m.state.Cohorts[index].ManifestPath == path {
			return &m.state.Cohorts[index]
		}
	}
	return nil
}

// --- field construction ----------------------------------------------------

func meSetList(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		if !ok || text == "" {
			continue
		}
		out = append(out, text)
	}
	return out
}

func meAnyStrings(values []string) []any {
	out := make([]any, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}
	return out
}

func meBuildFields(editor *ManifestEditor) []meField {
	switch editor.Kind {
	case manifestExam:
		return meExamFields()
	case manifestCorrection:
		return meCorrectionManifestFields(editor)
	case manifestCorrectionStudent:
		return meCorrectionStudentFields(editor)
	case manifestAdditional:
		return meAdditionalFields(editor.Data)
	case manifestSingleGrade:
		return meSingleGradeFields(editor)
	default:
		return meGenericFields(editor.Data)
	}
}

func meExamFields() []meField {
	return []meField{
		{Label: "title", Path: mePath("metadata", "title"), Kind: meText, PerSet: true, Group: "HEADMATTER", Placeholder: "required"},
		{Label: "subtitle", Path: mePath("metadata", "subtitle"), Kind: meText, PerSet: true, Group: "HEADMATTER", Placeholder: "—"},
		{Label: "class", Path: mePath("metadata", "class"), Kind: meText, PerSet: true, Group: "HEADMATTER", Placeholder: "required"},
		{Label: "duration", Path: mePath("metadata", "duration"), Kind: meNumber, PerSet: true, Group: "HEADMATTER", Placeholder: "required"},
		{Label: "author", Path: mePath("metadata", "author"), Kind: meText, PerSet: true, Group: "HEADMATTER", Default: "Marini Mattia"},
		{Label: "top", Path: mePath("metadata", "top"), Kind: meText, PerSet: true, Group: "HEADMATTER", Placeholder: "—"},
		{Label: "max-points", Path: mePath("max-points"), Kind: meNumber, PerSet: true, Group: "POINTS & GRADES", Placeholder: "sum"},
		{Label: "laude-threshold", Path: mePath("laude-threshold"), Kind: meNumber, Group: "POINTS & GRADES", Placeholder: "sum"},
		{Label: "preamble-file", Path: mePath("preamble-file"), Kind: meText, Group: "OTHER", Placeholder: "—"},
		{Label: "sets", Path: mePath("sets"), Kind: meList, Group: "OTHER", Placeholder: "default"},
		{Label: "version", Path: mePath("version"), Kind: meReadOnly, Group: "OTHER", Default: 1, ReadOnly: true},
		{Label: "$schema", Path: mePath("$schema"), Kind: meReadOnly, Group: "OTHER", ReadOnly: true, Placeholder: "—"},
	}
}

func meCorrectionManifestFields(editor *ManifestEditor) []meField {
	_, legacyTestJSON := editor.Data["test-json"]
	return []meField{
		{Label: "$schema", Path: mePath("$schema"), Kind: meReadOnly, ReadOnly: true, Group: "MANIFEST", Placeholder: "—", Advanced: true},
		{Label: "version", Path: mePath("version"), Kind: meReadOnly, Default: 1, ReadOnly: true, Group: "MANIFEST", Advanced: true},
		{Label: "test", Path: mePath("test"), Kind: meText, Group: "MANIFEST", Placeholder: "required"},
		{Label: "test-json", Path: mePath("test-json"), Kind: meText, Group: "MANIFEST", Placeholder: "—", Advanced: !legacyTestJSON},
		{Label: "tests-root", Path: mePath("tests-root"), Kind: meText, Group: "MANIFEST", Placeholder: "—", Advanced: true},
		{Label: "answer-folder", Path: mePath("answer-folder"), Kind: meText, Group: "MANIFEST", Default: "risposte", Advanced: true},
		{Label: "date", Path: mePath("date"), Kind: meText, Group: "MANIFEST", Placeholder: "YYYY-MM-DD"},
		{Label: "publish", Path: mePath("publish"), Kind: mePublish, Default: "off", Group: "MANIFEST"},
		{Label: "name", Path: mePath("name"), Kind: meText, Group: "MANIFEST", Placeholder: "—"},
		{Label: "force-publish", Path: mePath("force-publish"), Kind: meBool, Default: false, Group: "MANIFEST"},
		{Label: "title", Path: mePath("title"), Kind: meText, Group: "PUBLISHING", Placeholder: "—"},
		{Label: "subtitle", Path: mePath("subtitle"), Kind: meText, Group: "PUBLISHING", Placeholder: "—"},
		{Label: "import-answers", Path: mePath("import-answers"), Kind: meBool, Default: true, Group: "PUBLISHING", Advanced: true},
		{Label: "count-in-stats", Path: mePath("count-in-stats"), Kind: meBool, Default: true, Group: "PUBLISHING"},
		{Label: "grade-range-min", Path: mePath("grade-range-min"), Kind: meNumber, Group: "GRADES", Default: 3},
		{Label: "grade-range-max", Path: mePath("grade-range-max"), Kind: meNumber, Group: "GRADES", Default: 10},
		{Label: "grade-hard-min", Path: mePath("grade-hard-min"), Kind: meNumber, Group: "GRADES", Placeholder: "—"},
		{Label: "grade-hard-max", Path: mePath("grade-hard-max"), Kind: meNumber, Group: "GRADES", Placeholder: "—"},
		{Label: "grade-rounding", Path: mePath("grade-rounding"), Kind: meNumber, Group: "GRADES", Default: 0.5},
	}
}

func meCorrectionStudentFields(editor *ManifestEditor) []meField {
	data := editor.Data
	fields := []meField{
		{Label: "test", Path: mePath("test"), Kind: meText, Group: "DESCRIPTOR", Placeholder: "manifest test"},
		{Label: "set", Path: mePath("set"), Kind: meText, Group: "DESCRIPTOR", Placeholder: "required"},
		{Label: "import-answers", Path: mePath("import-answers"), Kind: meBool, Default: true, Group: "DESCRIPTOR"},
		{Label: "publish", Path: mePath("publish"), Kind: mePublish, Default: "off", Group: "DESCRIPTOR"},
		{Label: "count-in-stats", Path: mePath("count-in-stats"), Kind: meBool, Default: true, Group: "DESCRIPTOR"},
		{Label: "grade-override", Path: mePath("grade-override"), Kind: meGradeOverride, Group: "DESCRIPTOR", Placeholder: "—"},
		{Label: "date", Path: mePath("date"), Kind: meText, Group: "DESCRIPTOR", Placeholder: "YYYY-MM-DD"},
		{Label: "annotation", Path: mePath("annotation"), Kind: meText, Group: "DESCRIPTOR", Placeholder: "—", Multiline: true},
		{Label: "comment", Path: mePath("comment"), Kind: meText, Group: "DESCRIPTOR", Placeholder: "—", Multiline: true},
		{Label: "title", Path: mePath("title"), Kind: meText, Group: "DESCRIPTOR", Placeholder: "—"},
		{Label: "subtitle", Path: mePath("subtitle"), Kind: meText, Group: "DESCRIPTOR", Placeholder: "—"},
	}

	exercises, ok := data["exercises"].(map[string]any)
	if !ok {
		if raw, exists := data["exercises"]; exists && raw != nil {
			fields = append(fields, meField{
				Label: "exercises", Path: mePath("exercises"), Kind: meReadOnly, ReadOnly: true,
				Group: "EXERCISES", Placeholder: "—",
			})
		}
		return fields
	}

	ids := make([]string, 0, len(exercises))
	for id := range exercises {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		group := "EXERCISE " + id
		base := []meSegment{meKey("exercises"), meKey(id)}
		fields = append(fields,
			meField{Label: "score", Path: appendPath(base, "score"), Kind: meNumber, Group: group, Placeholder: "required"},
		)
		if editor.ShowOptional {
			fields = append(fields,
				meField{Label: "answer-file", Path: appendPath(base, "answer-file"), Kind: meText, Group: group, Placeholder: "required"},
				meField{Label: "import-answer", Path: appendPath(base, "import-answer"), Kind: meBool, Default: true, Group: group},
				meField{Label: "import-answers", Path: appendPath(base, "import-answers"), Kind: meBool, Default: true, Group: group},
			)
		}
		fields = append(fields,
			meField{Label: "comment", Path: appendPath(base, "comment"), Kind: meText, Group: group, Placeholder: "—", Multiline: true},
		)
	}
	return fields
}

func meSingleGradeFields(editor *ManifestEditor) []meField {
	filePublish := publishStateFromJSON(editor.Data["publish"], "on")
	fileCount := true
	if value, ok := editor.Data["count-in-stats"].(bool); ok {
		fileCount = value
	}
	fileDate := ""
	if value, ok := editor.Data["date"].(string); ok {
		fileDate = value
	}
	base := []meSegment{meKey(editor.StudentKey), meIdx(editor.EntryIndex)}
	dateField := meField{Label: "date", Path: appendPath(base, "date"), Kind: meText, Group: "GRADE", Placeholder: "YYYY-MM-DD"}
	if fileDate != "" {
		dateField.Placeholder = fileDate
		dateField.Default = fileDate
	}
	return []meField{
		{Label: "grade", Path: appendPath(base, "grade"), Kind: meNumber, Group: "GRADE", Placeholder: "required"},
		dateField,
		{Label: "publish", Path: appendPath(base, "publish"), Kind: mePublish, Default: filePublish, Group: "OPTIONS"},
		{Label: "count-in-stats", Path: appendPath(base, "count-in-stats"), Kind: meBool, Default: fileCount, Group: "OPTIONS"},
		{Label: "comment", Path: appendPath(base, "comment"), Kind: meText, Group: "NOTES", Placeholder: "—", Multiline: true},
		{Label: "annotation", Path: appendPath(base, "annotation"), Kind: meText, Group: "NOTES", Placeholder: "—", Multiline: true},
	}
}

func meAdditionalFields(data map[string]any) []meField {
	filePublish := publishStateFromJSON(data["publish"], "on")
	fields := []meField{
		{Label: "$schema", Path: mePath("$schema"), Kind: meReadOnly, ReadOnly: true, Group: "MANIFEST", Placeholder: "—"},
		{Label: "date", Path: mePath("date"), Kind: meText, Group: "MANIFEST", Placeholder: "YYYY-MM-DD"},
		{Label: "grade-hard-min", Path: mePath("grade-hard-min"), Kind: meNumber, Group: "MANIFEST", Placeholder: "—"},
		{Label: "grade-hard-max", Path: mePath("grade-hard-max"), Kind: meNumber, Group: "MANIFEST", Placeholder: "—"},
		{Label: "publish", Path: mePath("publish"), Kind: mePublish, Default: "on", Group: "MANIFEST"},
		{Label: "count-in-stats", Path: mePath("count-in-stats"), Kind: meBool, Default: true, Group: "MANIFEST"},
		{Label: "title", Path: mePath("title"), Kind: meText, Group: "MANIFEST", Placeholder: "required"},
	}

	reserved := map[string]bool{
		"$schema": true, "date": true, "grade-hard-min": true, "grade-hard-max": true,
		"publish": true, "count-in-stats": true, "title": true,
	}
	keys := make([]string, 0, len(data))
	for key := range data {
		if reserved[key] {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		entries, ok := data[key].([]any)
		if !ok {
			fields = append(fields, meField{
				Label: key, Path: mePath(key), Kind: meReadOnly, ReadOnly: true,
				Group: "STUDENTS", Placeholder: "—",
			})
			continue
		}
		for index, raw := range entries {
			if _, ok := raw.(map[string]any); !ok {
				continue
			}
			group := fmt.Sprintf("STUDENT %s [%d]", key, index)
			base := []meSegment{meKey(key), meIdx(index)}
			for _, name := range []string{"grade", "date", "publish", "count-in-stats", "comment", "annotation"} {
				kind := meText
				switch name {
				case "grade":
					kind = meNumber
				case "publish":
					kind = mePublish
				case "count-in-stats":
					kind = meBool
				}
				field := meField{Label: name, Path: appendPath(base, name), Kind: kind, Group: group}
				if name == "comment" || name == "annotation" {
					field.Multiline = true
				}
				if name == "publish" {
					field.Default = filePublish
				}
				if name == "count-in-stats" {
					field.Default = true
				}
				if name == "date" {
					field.Placeholder = "YYYY-MM-DD"
				}
				fields = append(fields, field)
			}
		}
	}
	return fields
}

func meGenericFields(data map[string]any) []meField {
	keys := make([]string, 0, len(data))
	for key := range data {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fields := make([]meField, 0, len(keys))
	for _, key := range keys {
		kind := meText
		readOnly := false
		switch data[key].(type) {
		case bool:
			kind = meBool
		case float64, int, int64:
			kind = meNumber
		case string:
			kind = meText
		default:
			kind = meReadOnly
			readOnly = true
		}
		fields = append(fields, meField{
			Label: key, Path: mePath(key), Kind: kind, ReadOnly: readOnly, Group: "PROPERTIES",
		})
	}
	return fields
}

func appendPath(base []meSegment, key string) []meSegment {
	path := make([]meSegment, 0, len(base)+1)
	path = append(path, base...)
	path = append(path, meKey(key))
	return path
}

// --- JSON path helpers -----------------------------------------------------

func meGetPath(data map[string]any, path []meSegment) (any, bool) {
	var current any = data
	for _, segment := range path {
		if segment.IsIdx {
			items, ok := current.([]any)
			if !ok || segment.Index < 0 || segment.Index >= len(items) {
				return nil, false
			}
			current = items[segment.Index]
			continue
		}
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[segment.Key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func meSetPath(data map[string]any, path []meSegment, value any) bool {
	if len(path) == 0 {
		return false
	}
	return meSetIn(data, path, value)
}

func meSetIn(container any, path []meSegment, value any) bool {
	segment := path[0]
	if segment.IsIdx {
		items, ok := container.([]any)
		if !ok || segment.Index < 0 || segment.Index >= len(items) {
			return false
		}
		if len(path) == 1 {
			items[segment.Index] = value
			return true
		}
		return meSetIn(items[segment.Index], path[1:], value)
	}

	object, ok := container.(map[string]any)
	if !ok {
		return false
	}
	if len(path) == 1 {
		object[segment.Key] = value
		return true
	}

	child, ok := object[segment.Key]
	if !ok || child == nil {
		child = map[string]any{}
		object[segment.Key] = child
	}
	if path[1].IsIdx {
		if _, ok := child.([]any); !ok {
			return false
		}
	}
	return meSetIn(child, path[1:], value)
}

func meDeletePath(data map[string]any, path []meSegment) bool {
	if len(path) == 0 {
		return false
	}
	return meDeleteIn(data, path)
}

func meDeleteIn(container any, path []meSegment) bool {
	segment := path[0]
	if segment.IsIdx {
		items, ok := container.([]any)
		if !ok || segment.Index < 0 || segment.Index >= len(items) {
			return false
		}
		if len(path) == 1 {
			items[segment.Index] = nil
			return true
		}
		return meDeleteIn(items[segment.Index], path[1:])
	}

	object, ok := container.(map[string]any)
	if !ok {
		return false
	}
	if len(path) == 1 {
		delete(object, segment.Key)
		return true
	}
	child, ok := object[segment.Key]
	if !ok {
		return false
	}
	return meDeleteIn(child, path[1:])
}

// --- value formatting ------------------------------------------------------

func meNumberText(value any) string {
	switch typed := value.(type) {
	case float64:
		text := strconv.FormatFloat(typed, 'f', -1, 64)
		return text
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case json.Number:
		return typed.String()
	default:
		return fmt.Sprint(value)
	}
}

func meFormatValue(kind meValueKind, value any) string {
	if value == nil {
		return "—"
	}
	switch kind {
	case meBool:
		flag, _ := value.(bool)
		if flag {
			return "on"
		}
		return "off"
	case mePublish:
		return publishStateFromJSON(value, "off")
	case meNumber, meInt:
		return meNumberText(value)
	case meList:
		list := meSetList(value)
		if len(list) == 0 {
			if raw, ok := value.([]any); ok && len(raw) == 0 {
				return "—"
			}
		}
		return strings.Join(list, ", ")
	case meGradeOverride:
		return meGradeOverrideText(value)
	default:
		text, ok := value.(string)
		if !ok {
			return fmt.Sprint(value)
		}
		if text == "" {
			return "—"
		}
		return text
	}
}

func meGradeOverrideEditText(value any) string {
	switch typed := value.(type) {
	case []any:
		if len(typed) >= 2 {
			return meNumberText(typed[0]) + " | " + fmt.Sprint(typed[1])
		}
		if len(typed) == 1 {
			return meNumberText(typed[0])
		}
		return ""
	default:
		if value == nil {
			return ""
		}
		return meNumberText(value)
	}
}

func meGradeOverrideText(value any) string {
	switch typed := value.(type) {
	case float64:
		return meNumberText(typed)
	case []any:
		if len(typed) == 0 {
			return "—"
		}
		grade := meNumberText(typed[0])
		if len(typed) > 1 {
			if reason, ok := typed[1].(string); ok && reason != "" {
				return grade + " · " + reason
			}
		}
		return grade
	default:
		return fmt.Sprint(value)
	}
}

func meMapSummary(mapping map[string]any, sets []string, kind meValueKind) string {
	if len(sets) == 0 {
		sets = make([]string, 0, len(mapping))
		for key := range mapping {
			sets = append(sets, key)
		}
		sort.Strings(sets)
	}
	parts := make([]string, 0, len(sets))
	for _, set := range sets {
		value, ok := mapping[set]
		if !ok {
			continue
		}
		parts = append(parts, set+"="+meFormatValue(kind, value))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

func meParseFloat(raw string) (float64, error) {
	text := strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if text == "" {
		return 0, fmt.Errorf("empty number")
	}
	return strconv.ParseFloat(text, 64)
}

func meParseInt(raw string) (int, error) {
	value, err := meParseFloat(raw)
	if err != nil {
		return 0, err
	}
	return int(value), nil
}

func meParseBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes", "y":
		return true, nil
	case "0", "false", "off", "no", "n", "":
		return false, nil
	default:
		return false, fmt.Errorf("expected on/off")
	}
}

func meParseList(raw string) []string {
	replaced := strings.NewReplacer(",", " ", ";", " ").Replace(raw)
	seen := map[string]bool{}
	out := []string{}
	for _, part := range strings.Fields(replaced) {
		if part == "" || seen[part] {
			continue
		}
		seen[part] = true
		out = append(out, part)
	}
	return out
}

func meParseKind(kind meValueKind, raw, set string) (any, error) {
	text := strings.TrimSpace(raw)
	switch kind {
	case meNumber:
		return meParseFloat(text)
	case meInt:
		return meParseInt(text)
	case meBool:
		return meParseBool(text)
	case mePublish:
		state := publishStateFromJSON(strings.ToLower(text), "")
		if state == "" {
			return nil, fmt.Errorf("expected on/off/grade-only")
		}
		return state, nil
	case meList:
		return meAnyStrings(meParseList(text)), nil
	case meGradeOverride:
		return meParseGradeOverride(text)
	default:
		return text, nil
	}
}

func meParseGradeOverride(raw string) (any, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, fmt.Errorf("empty")
	}
	parts := strings.SplitN(text, "|", 2)
	grade, err := meParseFloat(parts[0])
	if err != nil {
		return nil, err
	}
	if len(parts) == 2 {
		reason := strings.TrimSpace(parts[1])
		if reason == "" {
			return grade, nil
		}
		return []any{grade, reason}, nil
	}
	return grade, nil
}

// --- navigation ------------------------------------------------------------

func (e *ManifestEditor) rows() []meRow {
	rows := make([]meRow, 0, len(e.Fields)+8)
	for index := range e.Fields {
		if e.Kind == manifestCorrection && !e.ShowOptional && e.Fields[index].Advanced {
			continue
		}
		rows = append(rows, meRow{Kind: meRowField, Field: index, Cat: -1, Ex: -1})
	}
	if e.Kind != manifestExam {
		if e.showDislocationRow() {
			rows = append(rows, meRow{Kind: meRowDislocation, Field: -1, Cat: -1, Ex: -1})
		}
		return rows
	}

	categories, _ := e.Data["categories"].([]any)
	for catIndex, raw := range categories {
		category, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		rows = append(rows, meRow{Kind: meRowCategory, Field: -1, Cat: catIndex, Ex: -1})
		exercises, _ := category["exercises"].([]any)
		for exIndex := range exercises {
			rows = append(rows, meRow{Kind: meRowExercise, Field: -1, Cat: catIndex, Ex: exIndex})
		}
	}
	rows = append(rows, meRow{Kind: meRowTotal, Field: -1, Cat: -1, Ex: -1})
	return rows
}

func (e *ManifestEditor) cellCount(row meRow) int {
	switch row.Kind {
	case meRowField:
		return 2
	case meRowCategory:
		count := 3
		if e.ShowOptional {
			count += 2
		}
		return count
	case meRowExercise:
		count := 2 + len(e.Sets)
		if e.ShowOptional {
			count += 4
		}
		return count
	case meRowTotal:
		return 1 + len(e.Sets)
	case meRowDislocation:
		return 1
	default:
		return 1
	}
}

func (e *ManifestEditor) clamp() {
	rows := e.rows()
	if len(rows) == 0 {
		e.Row = 0
		e.Cell = 0
		return
	}
	if e.Row < 0 {
		e.Row = 0
	}
	if e.Row >= len(rows) {
		e.Row = len(rows) - 1
	}
	count := e.cellCount(rows[e.Row])
	if count < 1 {
		count = 1
	}
	// Field rows are a key/value table: the label column is read-only, so the
	// cursor always starts and stays on the value column.
	minCell := 0
	if rows[e.Row].Kind == meRowField && count > 1 {
		minCell = 1
	}
	if e.Cell < minCell {
		e.Cell = minCell
	}
	if e.Cell >= count {
		e.Cell = count - 1
	}
	e.storeCell(rows[e.Row])
	if len(e.Sets) == 0 {
		e.ActiveSet = 0
	} else {
		if e.ActiveSet < 0 {
			e.ActiveSet = 0
		}
		if e.ActiveSet >= len(e.Sets) {
			e.ActiveSet = len(e.Sets) - 1
		}
	}
	e.syncActiveSet(rows[e.Row])
}

// storeCell remembers the current column in the slot that belongs to the kind
// of row under the cursor (sections and exercises keep independent columns).
// The TOTAL row is deliberately transparent: its set columns are offset by one
// relative to the exercise grid, so storing its clamped cell would silently
// shift the remembered exercise column when the cursor dips onto it.
func (e *ManifestEditor) storeCell(row meRow) {
	switch row.Kind {
	case meRowCategory:
		e.SectionCell = e.Cell
	case meRowExercise:
		e.ExerciseCell = e.Cell
	}
}

func (e *ManifestEditor) restoreCell(row meRow) {
	switch row.Kind {
	case meRowCategory:
		e.Cell = e.SectionCell
	case meRowExercise:
		e.Cell = e.ExerciseCell
	}
}

func (e *ManifestEditor) syncActiveSet(row meRow) {
	if row.Kind != meRowExercise || len(e.Sets) == 0 {
		return
	}
	if e.Cell >= 2 && e.Cell < 2+len(e.Sets) {
		e.ActiveSet = e.Cell - 2
	}
}

func (e *ManifestEditor) moveRow(delta int) {
	rows := e.rows()
	if len(rows) == 0 {
		return
	}
	if e.Row >= 0 && e.Row < len(rows) {
		e.storeCell(rows[e.Row])
	}
	next := e.Row + delta
	if next < 0 {
		next = 0
	}
	if next >= len(rows) {
		next = len(rows) - 1
	}
	e.Row = next
	e.restoreCell(rows[e.Row])
	e.clamp()
}

func (e *ManifestEditor) moveCell(delta int) {
	e.Cell += delta
	e.clamp()
}

// sectionAnchors returns the rows that start a logical section: the first row
// of every field group, every category banner and the total row.
func (e *ManifestEditor) sectionAnchors(rows []meRow) []int {
	anchors := make([]int, 0)
	lastGroup := ""
	haveGroup := false
	for index, row := range rows {
		switch row.Kind {
		case meRowField:
			group := e.Fields[row.Field].Group
			if !haveGroup || group != lastGroup {
				anchors = append(anchors, index)
				lastGroup = group
				haveGroup = true
			}
		case meRowCategory, meRowTotal:
			anchors = append(anchors, index)
		}
	}
	return anchors
}

// moveSection snaps the cursor to the previous/next section start.
func (e *ManifestEditor) moveSection(delta int) {
	rows := e.rows()
	if len(rows) == 0 {
		return
	}
	anchors := e.sectionAnchors(rows)
	if len(anchors) == 0 {
		return
	}
	target := -1
	if delta > 0 {
		for _, index := range anchors {
			if index > e.Row {
				target = index
				break
			}
		}
	} else {
		for index := len(anchors) - 1; index >= 0; index-- {
			if anchors[index] < e.Row {
				target = anchors[index]
				break
			}
		}
	}
	if target < 0 {
		return
	}
	if e.Row >= 0 && e.Row < len(rows) {
		e.storeCell(rows[e.Row])
	}
	e.Row = target
	e.restoreCell(rows[target])
	e.clamp()
}

func (e *ManifestEditor) activeSetName() string {
	if len(e.Sets) == 0 {
		return ""
	}
	index := e.ActiveSet
	if index < 0 || index >= len(e.Sets) {
		return ""
	}
	return e.Sets[index]
}

// --- row/cell accessors ----------------------------------------------------

func (e *ManifestEditor) categoryMap(cat int) map[string]any {
	categories, _ := e.Data["categories"].([]any)
	if cat < 0 || cat >= len(categories) {
		return nil
	}
	object, _ := categories[cat].(map[string]any)
	return object
}

func (e *ManifestEditor) exerciseMap(cat, ex int) map[string]any {
	category := e.categoryMap(cat)
	if category == nil {
		return nil
	}
	exercises, _ := category["exercises"].([]any)
	if ex < 0 || ex >= len(exercises) {
		return nil
	}
	object, _ := exercises[ex].(map[string]any)
	return object
}

func (e *ManifestEditor) categorySets(cat int) []string {
	category := e.categoryMap(cat)
	if list := meSetList(category["sets"]); len(list) > 0 {
		return list
	}
	return append([]string(nil), e.Sets...)
}

func (e *ManifestEditor) exerciseSets(cat, ex int) []string {
	exercise := e.exerciseMap(cat, ex)
	if list := meSetList(exercise["sets"]); len(list) > 0 {
		return list
	}
	return e.categorySets(cat)
}

func meContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func meSameSets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, value := range a {
		if !meContains(b, value) {
			return false
		}
	}
	return true
}

func (e *ManifestEditor) effectiveSetsFor(row meRow) []string {
	switch row.Kind {
	case meRowCategory:
		return e.categorySets(row.Cat)
	case meRowExercise:
		return e.exerciseSets(row.Cat, row.Ex)
	default:
		return e.Sets
	}
}

func (e *ManifestEditor) tableCell(row meRow, cell int) (name, set string) {
	switch row.Kind {
	case meRowCategory:
		names := []string{"id", "tag", "title"}
		if e.ShowOptional {
			names = append(names, "intro", "sets")
		}
		if cell >= 0 && cell < len(names) {
			return names[cell], ""
		}
	case meRowExercise:
		if cell == 0 {
			return "id", ""
		}
		if cell == 1 {
			return "title", ""
		}
		if cell >= 2 && cell < 2+len(e.Sets) {
			return "points", e.Sets[cell-2]
		}
		if e.ShowOptional {
			names := []string{"difficulty", "sets", "file", "answer-file"}
			index := cell - 2 - len(e.Sets)
			if index >= 0 && index < len(names) {
				return names[index], ""
			}
		}
	case meRowTotal:
		if cell == 0 {
			return "total", ""
		}
		if cell >= 1 && cell <= len(e.Sets) {
			return "total-set", e.Sets[cell-1]
		}
	}
	return "", ""
}

func (e *ManifestEditor) resolvedPerSet(object map[string]any, key, set string, kind meValueKind) (string, bool) {
	raw, ok := object[key]
	if !ok || raw == nil {
		return "", false
	}
	if mapping, isMap := raw.(map[string]any); isMap {
		value, exists := mapping[set]
		if !exists {
			return "", false
		}
		return meFormatValue(kind, value), true
	}
	return meFormatValue(kind, raw), true
}

func (e *ManifestEditor) fieldDisplay(field meField) (string, bool) {
	raw, ok := meGetPath(e.Data, field.Path)
	if !ok || raw == nil {
		if field.Default != nil {
			return meFormatValue(field.Kind, field.Default), true
		}
		if field.Placeholder == "sum" {
			if set := e.activeSetName(); set != "" {
				if sum, _, totalOK, _ := e.setTotal(set); totalOK {
					return meNumberText(sum), true
				}
			}
		}
		if field.Placeholder != "" {
			return field.Placeholder, true
		}
		return "—", true
	}
	if field.Kind == meReadOnly {
		return meFormatValue(meText, raw), false
	}
	if field.PerSet {
		if mapping, isMap := raw.(map[string]any); isMap {
			set := e.activeSetName()
			if set != "" {
				if value, exists := mapping[set]; exists {
					return meFormatValue(field.Kind, value) + " ∗", false
				}
			}
			return meMapSummary(mapping, e.Sets, field.Kind), false
		}
	}
	return meFormatValue(field.Kind, raw), false
}

func (e *ManifestEditor) cellDisplay(row meRow, cell int) (string, bool) {
	if row.Kind == meRowField {
		if cell == 0 {
			return e.Fields[row.Field].Label, false
		}
		return e.fieldDisplay(e.Fields[row.Field])
	}

	name, set := e.tableCell(row, cell)
	switch row.Kind {
	case meRowTotal:
		if name == "total" {
			return "TOTAL", false
		}
		sum, expected, ok, mismatch := e.setTotal(set)
		if !ok {
			return "—", false
		}
		if expected != nil {
			text := meNumberText(sum) + "/" + meNumberText(*expected)
			if mismatch {
				return text, false
			}
			return text, false
		}
		return meNumberText(sum), false
	case meRowCategory:
		category := e.categoryMap(row.Cat)
		if category == nil {
			return "", false
		}
		switch name {
		case "id":
			return meFormatValue(meText, category["id"]), false
		case "intro":
			return meFormatValue(meText, category["intro"]), false
		case "sets":
			if list := meSetList(category["sets"]); len(list) > 0 {
				return strings.Join(list, ", "), false
			}
			return "all", true
		case "tag", "title":
			text, ok := e.resolvedPerSet(category, name, e.activeSetName(), meText)
			if !ok {
				return "—", true
			}
			if _, isMap := category[name].(map[string]any); isMap {
				return text + " ∗", false
			}
			return text, false
		}
	case meRowExercise:
		exercise := e.exerciseMap(row.Cat, row.Ex)
		if exercise == nil {
			return "", false
		}
		switch name {
		case "id":
			return meFormatValue(meText, exercise["id"]), false
		case "file":
			return meFormatValue(meText, exercise["file"]), false
		case "answer-file":
			return meFormatValue(meText, exercise["answer-file"]), true
		case "sets":
			if list := meSetList(exercise["sets"]); len(list) > 0 {
				return strings.Join(list, ", "), false
			}
			return "all", true
		case "points":
			value, ok := e.pointsForSet(row.Cat, row.Ex, set)
			if !ok {
				return "", true
			}
			return meNumberText(value), false
		case "title":
			text, ok := e.resolvedPerSet(exercise, "title", e.activeSetName(), meText)
			if !ok {
				return "—", true
			}
			if _, isMap := exercise["title"].(map[string]any); isMap {
				return text + " ∗", false
			}
			return text, false
		case "difficulty":
			text, ok := e.resolvedPerSet(exercise, "difficulty", e.activeSetName(), meInt)
			if !ok {
				return "—", true
			}
			if _, isMap := exercise["difficulty"].(map[string]any); isMap {
				return text + " ∗", false
			}
			return text, false
		}
	}
	return "", false
}

// pointsForSet returns the declared points and whether the exercise belongs to
// the set (an exercise without a points entry is not included).
func (e *ManifestEditor) pointsForSet(cat, ex int, set string) (any, bool) {
	exercise := e.exerciseMap(cat, ex)
	if exercise == nil {
		return nil, false
	}
	if !meContains(e.exerciseSets(cat, ex), set) {
		return nil, false
	}
	raw, ok := exercise["points"]
	if !ok || raw == nil {
		return nil, false
	}
	if mapping, isMap := raw.(map[string]any); isMap {
		value, exists := mapping[set]
		if !exists || value == nil {
			return nil, false
		}
		return value, true
	}
	return raw, true
}

// --- totals ----------------------------------------------------------------

func (e *ManifestEditor) setTotal(set string) (sum float64, expected *float64, ok bool, mismatch bool) {
	categories, _ := e.Data["categories"].([]any)
	for catIndex, raw := range categories {
		category, isMap := raw.(map[string]any)
		if !isMap {
			continue
		}
		if !meContains(e.categorySets(catIndex), set) {
			continue
		}
		exercises, _ := category["exercises"].([]any)
		for exIndex, item := range exercises {
			if _, isMap := item.(map[string]any); !isMap {
				continue
			}
			if !meContains(e.exerciseSets(catIndex, exIndex), set) {
				continue
			}
			ok = true
			value, exists := e.pointsForSet(catIndex, exIndex, set)
			if !exists {
				mismatch = true
				continue
			}
			number, err := strconv.ParseFloat(meNumberText(value), 64)
			if err != nil {
				mismatch = true
				continue
			}
			sum += number
		}
	}

	if raw, exists := e.Data["max-points"]; exists && raw != nil {
		var value any = raw
		if mapping, isMap := raw.(map[string]any); isMap {
			mapped, ok := mapping[set]
			if !ok || mapped == nil {
				mismatch = true
			}
			value = mapped
		}
		if value != nil {
			number, err := strconv.ParseFloat(meNumberText(value), 64)
			if err == nil {
				expected = &number
				if number != sum {
					mismatch = true
				}
			}
		}
	}
	return sum, expected, ok, mismatch
}

// --- editing ---------------------------------------------------------------

func (e *ManifestEditor) fieldEditText(field meField) string {
	raw, ok := meGetPath(e.Data, field.Path)
	if !ok || raw == nil {
		raw = field.Default
	}
	if field.PerSet {
		if mapping, isMap := raw.(map[string]any); isMap {
			set := e.activeSetName()
			if value, exists := mapping[set]; exists {
				raw = value
			} else {
				first := ""
				for _, candidate := range e.Sets {
					if value, exists := mapping[candidate]; exists {
						first = candidate
						raw = value
						break
					}
				}
				_ = first
			}
		}
	}
	if field.Kind == meList {
		list := meSetList(raw)
		return strings.Join(list, ", ")
	}
	if field.Kind == meGradeOverride {
		return meGradeOverrideEditText(raw)
	}
	if raw == nil {
		return ""
	}
	return meFormatValue(field.Kind, raw)
}

func (e *ManifestEditor) tableEditText(row meRow, name, set string) string {
	switch row.Kind {
	case meRowCategory:
		category := e.categoryMap(row.Cat)
		if category == nil {
			return ""
		}
		if name == "sets" {
			list := meSetList(category["sets"])
			return strings.Join(list, ", ")
		}
		raw := category[name]
		if name == "tag" || name == "title" {
			if mapping, isMap := raw.(map[string]any); isMap {
				if value, exists := mapping[e.activeSetName()]; exists {
					return meFormatValue(meText, value)
				}
			}
		}
		return meFormatValue(meText, raw)
	case meRowExercise:
		exercise := e.exerciseMap(row.Cat, row.Ex)
		if exercise == nil {
			return ""
		}
		switch name {
		case "points":
			value, ok := e.pointsForSet(row.Cat, row.Ex, set)
			if !ok {
				return ""
			}
			return meNumberText(value)
		case "sets":
			list := meSetList(exercise["sets"])
			return strings.Join(list, ", ")
		case "title", "difficulty":
			kind := meText
			if name == "difficulty" {
				kind = meInt
			}
			if mapping, isMap := exercise[name].(map[string]any); isMap {
				if value, exists := mapping[e.activeSetName()]; exists {
					return meFormatValue(kind, value)
				}
			}
			if value, exists := exercise[name]; exists {
				return meFormatValue(kind, value)
			}
			return ""
		default:
			if value, exists := exercise[name]; exists {
				return meFormatValue(meText, value)
			}
			return ""
		}
	default:
		return ""
	}
}

func (e *ManifestEditor) startEdit() {
	e.startEditMode(false)
}

// startSubstitute is `i` with an empty prompt: typing replaces the whole value
// instead of appending to it. Cancelling with esc leaves the original value
// untouched.
func (e *ManifestEditor) startSubstitute() {
	e.startEditMode(true)
}

func (e *ManifestEditor) startEditMode(empty bool) {
	rows := e.rows()
	if e.Row < 0 || e.Row >= len(rows) {
		return
	}
	row := rows[e.Row]
	value := func(text string) string {
		if empty {
			return ""
		}
		return text
	}

	if row.Kind == meRowField {
		field := e.Fields[row.Field]
		if field.ReadOnly || field.Kind == meReadOnly {
			e.setStatus("this property is read-only", true)
			return
		}
		if field.Kind == mePublish {
			e.cyclePublishField(field)
			return
		}
		if field.Kind == meBool {
			e.toggleField(field)
			return
		}
		e.beginEditing(value(e.fieldEditText(field)), meTarget{Field: row.Field, Cat: -1, Ex: -1}, field.Multiline)
		return
	}

	if row.Kind == meRowTotal {
		e.setStatus("totals are read-only", false)
		return
	}

	name, set := e.tableCell(row, e.Cell)
	if name == "" {
		return
	}
	if name == "sets" {
		e.beginEditing(value(e.tableEditText(row, name, "")), meTarget{Field: -1, Cat: row.Cat, Ex: row.Ex, Name: name}, false)
		return
	}
	if name == "id" {
		e.beginEditing(value(e.tableEditText(row, name, "")), meTarget{Field: -1, Cat: row.Cat, Ex: row.Ex, Name: name}, false)
		return
	}

	// Per-set properties: `i` edits the shared value, `o` the per-set one.
	perSet := name == "points" || name == "title" || name == "difficulty" || name == "tag"
	if perSet && name != "points" {
		e.beginEditing(value(e.tableEditText(row, name, "")), meTarget{Field: -1, Cat: row.Cat, Ex: row.Ex, Name: name}, false)
		return
	}

	e.beginEditing(
		value(e.tableEditText(row, name, set)),
		meTarget{Field: -1, Cat: row.Cat, Ex: row.Ex, Name: name, Set: set},
		false,
	)
}

func (e *ManifestEditor) beginEditing(value string, target meTarget, multiline bool) {
	e.Editing = true
	e.EditValue = value
	e.EditTarget = target
	e.EditMultiline = multiline
	e.EditCursor = len([]rune(value))
	e.EditScroll = 0
	e.EditFromPopup = false
}

func (e *ManifestEditor) startPerSet() {
	rows := e.rows()
	if e.Row < 0 || e.Row >= len(rows) {
		return
	}
	row := rows[e.Row]
	var target meTarget

	if row.Kind == meRowField {
		field := e.Fields[row.Field]
		if !field.PerSet || field.ReadOnly {
			e.setStatus("this property is not per-set", false)
			return
		}
		target = meTarget{Field: row.Field, Cat: -1, Ex: -1}
	} else if row.Kind == meRowCategory || row.Kind == meRowExercise {
		name, set := e.tableCell(row, e.Cell)
		switch name {
		case "points", "title", "difficulty", "tag":
			target = meTarget{Field: -1, Cat: row.Cat, Ex: row.Ex, Name: name, Set: set}
		default:
			e.setStatus("this property is not per-set", false)
			return
		}
	} else {
		e.setStatus("this property is not per-set", false)
		return
	}

	e.SetPopup = true
	e.PopupTarget = target
	e.PopupRow = e.ActiveSet
	e.clampPopup()
}

func (e *ManifestEditor) clampPopup() {
	if len(e.Sets) == 0 {
		e.PopupRow = 0
		return
	}
	if e.PopupRow < 0 {
		e.PopupRow = 0
	}
	if e.PopupRow >= len(e.Sets) {
		e.PopupRow = len(e.Sets) - 1
	}
}

func (e *ManifestEditor) perSetValue(target meTarget, set string) (string, bool) {
	if target.Field >= 0 {
		field := e.Fields[target.Field]
		raw, ok := meGetPath(e.Data, field.Path)
		if !ok || raw == nil {
			if field.Default != nil {
				return meFormatValue(field.Kind, field.Default), true
			}
			return "", false
		}
		if mapping, isMap := raw.(map[string]any); isMap {
			value, exists := mapping[set]
			if !exists || value == nil {
				return "", false
			}
			return meFormatValue(field.Kind, value), true
		}
		return meFormatValue(field.Kind, raw), true
	}

	if target.Name == "points" {
		value, ok := e.pointsForSet(target.Cat, target.Ex, set)
		if !ok {
			return "", false
		}
		return meNumberText(value), true
	}

	object := e.categoryMap(target.Cat)
	kind := meText
	if target.Ex >= 0 {
		object = e.exerciseMap(target.Cat, target.Ex)
	}
	if target.Name == "difficulty" {
		kind = meInt
	}
	if object == nil {
		return "", false
	}
	raw, ok := object[target.Name]
	if !ok || raw == nil {
		return "", false
	}
	if mapping, isMap := raw.(map[string]any); isMap {
		value, exists := mapping[set]
		if !exists || value == nil {
			return "", false
		}
		return meFormatValue(kind, value), true
	}
	return meFormatValue(kind, raw), true
}

func (e *ManifestEditor) popupLabel() string {
	target := e.PopupTarget
	if target.Field >= 0 {
		return e.Fields[target.Field].Label
	}
	prefix := ""
	if target.Ex >= 0 {
		if exercise := e.exerciseMap(target.Cat, target.Ex); exercise != nil {
			prefix = meFormatValue(meText, exercise["id"]) + " · "
		}
	} else if category := e.categoryMap(target.Cat); category != nil {
		prefix = meFormatValue(meText, category["id"]) + " · "
	}
	return prefix + target.Name
}

// --- committing ------------------------------------------------------------

func (e *ManifestEditor) setStatus(message string, isErr bool) {
	e.Status = message
	e.StatusErr = isErr
}

func (e *ManifestEditor) commit() {
	target := e.EditTarget
	raw := e.EditValue
	var err error

	if target.Field >= 0 {
		field := e.Fields[target.Field]
		if e.EditFromPopup {
			err = e.applyFieldPerSet(field, target.Set, raw)
		} else {
			err = e.applyFieldScalar(field, raw)
		}
	} else {
		err = e.applyTableCell(target, raw)
	}

	if err != nil {
		e.setStatus(err.Error(), true)
		return
	}
	if err := e.write(); err != nil {
		e.setStatus("write manifest: "+err.Error(), true)
		return
	}
	e.setStatus("saved", false)
	e.Editing = false
	e.EditValue = ""
	e.EditCursor = 0
	e.EditMultiline = false
	e.EditScroll = 0
	if e.EditFromPopup {
		e.SetPopup = true
		e.clampPopup()
	}
	e.EditFromPopup = false
	e.Fields = meBuildFields(e)
	e.clamp()
}

func (e *ManifestEditor) applyFieldScalar(field meField, raw string) error {
	if field.ReadOnly || field.Kind == meReadOnly {
		return fmt.Errorf("this property is read-only")
	}
	text := strings.TrimSpace(raw)

	if text == "" {
		meDeletePath(e.Data, field.Path)
		if e.isTopLevelSetField(field) {
			e.Sets = []string{"default"}
			meSetPath(e.Data, field.Path, meAnyStrings(e.Sets))
		}
		return nil
	}

	value, err := meParseKind(field.Kind, text, "")
	if err != nil {
		return fmt.Errorf("invalid value: %v", err)
	}
	if e.isTopLevelSetField(field) {
		list := meSetList(value)
		if len(list) == 0 {
			return fmt.Errorf("sets cannot be empty")
		}
		e.Sets = list
		e.ActiveSet = 0
	}
	meSetPath(e.Data, field.Path, value)
	return nil
}

func (e *ManifestEditor) applyFieldPerSet(field meField, set, raw string) error {
	if field.ReadOnly || field.Kind == meReadOnly {
		return fmt.Errorf("this property is read-only")
	}
	if set == "" {
		return fmt.Errorf("no set selected")
	}
	return meApplyPerSetOnPath(e.Data, field.Path, field.Kind, set, raw, e.Sets, field.Default)
}

func (e *ManifestEditor) isTopLevelSetField(field meField) bool {
	return e.Kind == manifestExam && len(field.Path) == 1 && !field.Path[0].IsIdx && field.Path[0].Key == "sets"
}

func (e *ManifestEditor) applyTableCell(target meTarget, raw string) error {
	if target.Name == "points" {
		return e.applyPoints(target.Cat, target.Ex, target.Set, raw)
	}

	if target.Ex >= 0 {
		exercise := e.exerciseMap(target.Cat, target.Ex)
		if exercise == nil {
			return fmt.Errorf("exercise not found")
		}
		switch target.Name {
		case "id":
			text := strings.TrimSpace(raw)
			if text == "" {
				return fmt.Errorf("id cannot be empty")
			}
			exercise["id"] = text
			return nil
		case "title":
			if target.Set == "" {
				return meApplySharedOnObject(exercise, "title", meText, raw)
			}
			return meApplyPerSetOnObject(exercise, "title", meText, target.Set, raw, e.exerciseSets(target.Cat, target.Ex), nil)
		case "difficulty":
			if target.Set == "" {
				return meApplySharedOnObject(exercise, "difficulty", meInt, raw)
			}
			return meApplyPerSetOnObject(exercise, "difficulty", meInt, target.Set, raw, e.exerciseSets(target.Cat, target.Ex), nil)
		case "sets":
			return e.applySetsList(exercise, raw, e.categorySets(target.Cat))
		case "file":
			return meApplySharedOnObject(exercise, "file", meText, raw)
		case "answer-file":
			return meApplySharedOnObject(exercise, "answer-file", meText, raw)
		default:
			return fmt.Errorf("unknown field %s", target.Name)
		}
	}

	category := e.categoryMap(target.Cat)
	if category == nil {
		return fmt.Errorf("category not found")
	}
	switch target.Name {
	case "id":
		text := strings.TrimSpace(raw)
		if text == "" {
			return fmt.Errorf("id cannot be empty")
		}
		category["id"] = text
		return nil
	case "tag":
		if target.Set == "" {
			return meApplySharedOnObject(category, "tag", meText, raw)
		}
		return meApplyPerSetOnObject(category, "tag", meText, target.Set, raw, e.categorySets(target.Cat), nil)
	case "title":
		if target.Set == "" {
			return meApplySharedOnObject(category, "title", meText, raw)
		}
		return meApplyPerSetOnObject(category, "title", meText, target.Set, raw, e.categorySets(target.Cat), nil)
	case "intro":
		return meApplySharedOnObject(category, "intro", meText, raw)
	case "sets":
		return e.applySetsList(category, raw, e.Sets)
	default:
		return fmt.Errorf("unknown field %s", target.Name)
	}
}

func (e *ManifestEditor) applySetsList(object map[string]any, raw string, parent []string) error {
	list := meParseList(raw)
	if len(list) == 0 {
		delete(object, "sets")
		return nil
	}
	for _, set := range list {
		if !meContains(e.Sets, set) {
			return fmt.Errorf("unknown set %q", set)
		}
		if !meContains(parent, set) {
			return fmt.Errorf("set %q is not available here", set)
		}
	}
	object["sets"] = meAnyStrings(list)
	return nil
}

// applyPoints implements the "empty points means the exercise is not in the
// set" rule. It materialises the set list/map only when needed and collapses
// back to a scalar when every set shares the same value.
func (e *ManifestEditor) applyPoints(cat, ex int, set, raw string) error {
	if set == "" {
		return fmt.Errorf("no set selected")
	}
	exercise := e.exerciseMap(cat, ex)
	if exercise == nil {
		return fmt.Errorf("exercise not found")
	}
	parent := e.categorySets(cat)
	if !meContains(parent, set) {
		return fmt.Errorf("set %q is not available for this category", set)
	}

	explicit := meSetList(exercise["sets"])
	if len(explicit) == 0 {
		explicit = append([]string(nil), parent...)
	}

	rawPoints := exercise["points"]
	pointMap := map[string]any{}
	var scalar any
	isMap := false
	if mapping, ok := rawPoints.(map[string]any); ok {
		isMap = true
		for key, value := range mapping {
			pointMap[key] = value
		}
	} else {
		scalar = rawPoints
	}

	text := strings.TrimSpace(raw)
	if text == "" {
		newSets := make([]string, 0, len(explicit))
		for _, candidate := range explicit {
			if candidate != set {
				newSets = append(newSets, candidate)
			}
		}
		if len(newSets) == 0 {
			return fmt.Errorf("an exercise must stay in at least one set")
		}
		delete(pointMap, set)
		if !isMap {
			for _, candidate := range newSets {
				if scalar != nil {
					pointMap[candidate] = scalar
				}
			}
			isMap = true
		}
		exercise["points"] = pointMap
		meNormalizePoints(exercise, parent, newSets)
		return nil
	}

	value, err := meParseFloat(text)
	if err != nil {
		return fmt.Errorf("invalid points: %v", err)
	}
	if value < 0 {
		return fmt.Errorf("points cannot be negative")
	}

	newSets := explicit
	if !meContains(newSets, set) {
		newSets = append(newSets, set)
	}

	if isMap {
		pointMap[set] = value
	} else {
		pointMap[set] = value
		for _, candidate := range newSets {
			if candidate == set {
				continue
			}
			if scalar != nil {
				pointMap[candidate] = scalar
			}
		}
		isMap = true
	}

	exercise["points"] = pointMap
	meNormalizePoints(exercise, parent, newSets)
	return nil
}

func meNormalizePoints(exercise map[string]any, parent, sets []string) {
	if meSameSets(parent, sets) {
		delete(exercise, "sets")
	} else {
		exercise["sets"] = meAnyStrings(sets)
	}

	mapping, ok := exercise["points"].(map[string]any)
	if !ok {
		return
	}
	for key := range mapping {
		if !meContains(sets, key) {
			delete(mapping, key)
		}
	}
	if !meSameSets(parent, sets) {
		return
	}
	var first any
	firstSet := false
	equal := true
	for _, set := range sets {
		value, exists := mapping[set]
		if !exists {
			equal = false
			break
		}
		if !firstSet {
			first = value
			firstSet = true
			continue
		}
		if meNumberText(value) != meNumberText(first) {
			equal = false
			break
		}
	}
	if equal && firstSet {
		exercise["points"] = first
	}
}

func meApplySharedOnObject(object map[string]any, key string, kind meValueKind, raw string) error {
	text := strings.TrimSpace(raw)
	if text == "" {
		delete(object, key)
		return nil
	}
	value, err := meParseKind(kind, text, "")
	if err != nil {
		return fmt.Errorf("invalid %s: %v", key, err)
	}
	object[key] = value
	return nil
}

func meApplyPerSetOnObject(object map[string]any, key string, kind meValueKind, set, raw string, effective []string, def any) error {
	if set == "" {
		return fmt.Errorf("no set selected")
	}
	existing, ok := object[key]
	if !ok {
		existing = def
	}

	text := strings.TrimSpace(raw)
	if text == "" {
		if mapping, isMap := existing.(map[string]any); isMap {
			delete(mapping, set)
			if len(mapping) == 0 {
				delete(object, key)
			} else {
				object[key] = mapping
			}
		} else {
			delete(object, key)
		}
		return nil
	}

	value, err := meParseKind(kind, text, set)
	if err != nil {
		return fmt.Errorf("invalid %s: %v", key, err)
	}

	if mapping, isMap := existing.(map[string]any); isMap {
		mapping[set] = value
		object[key] = mapping
		return nil
	}

	mapping := map[string]any{}
	base := existing
	if base == nil {
		base = def
	}
	if base == nil {
		base = meZeroValue(kind)
	}
	for _, candidate := range effective {
		if candidate == set {
			mapping[candidate] = value
			continue
		}
		mapping[candidate] = base
	}
	if meMapAllEqual(mapping, effective) {
		object[key] = value
	} else {
		object[key] = mapping
	}
	return nil
}

func meApplyPerSetOnPath(data map[string]any, path []meSegment, kind meValueKind, set, raw string, effective []string, def any) error {
	if set == "" {
		return fmt.Errorf("no set selected")
	}
	existing, ok := meGetPath(data, path)
	if !ok {
		existing = def
	}

	text := strings.TrimSpace(raw)
	if text == "" {
		if mapping, isMap := existing.(map[string]any); isMap {
			delete(mapping, set)
			if len(mapping) == 0 {
				meDeletePath(data, path)
			} else {
				meSetPath(data, path, mapping)
			}
		} else {
			meDeletePath(data, path)
		}
		return nil
	}

	value, err := meParseKind(kind, text, set)
	if err != nil {
		return fmt.Errorf("invalid value: %v", err)
	}

	if mapping, isMap := existing.(map[string]any); isMap {
		mapping[set] = value
		meSetPath(data, path, mapping)
		return nil
	}

	mapping := map[string]any{}
	base := existing
	if base == nil {
		base = def
	}
	if base == nil {
		base = meZeroValue(kind)
	}
	for _, candidate := range effective {
		if candidate == set {
			mapping[candidate] = value
			continue
		}
		mapping[candidate] = base
	}
	if meMapAllEqual(mapping, effective) {
		meSetPath(data, path, value)
	} else {
		meSetPath(data, path, mapping)
	}
	return nil
}

func meZeroValue(kind meValueKind) any {
	switch kind {
	case meNumber, meInt:
		return float64(0)
	case meBool:
		return false
	case mePublish:
		return "off"
	case meList:
		return []any{}
	default:
		return ""
	}
}

// meDisplayLen is the rendered width of one property value: for per-set maps
// it is the longest set value plus the " ∗" marker, so column widths derived
// from it never truncate content that would fit.
func meDisplayLen(raw any) int {
	switch typed := raw.(type) {
	case map[string]any:
		best := 0
		for _, value := range typed {
			best = max(best, len([]rune(meFormatValue(meText, value))))
		}
		if len(typed) == 0 {
			return 2
		}
		return best + 2
	case nil:
		return 1 // "—"
	default:
		return len([]rune(meFormatValue(meText, raw)))
	}
}

// mePadLeft right-aligns plain text inside width terminal cells.
func mePadLeft(value string, width int) string {
	visible := lipgloss.Width(value)
	if visible >= width {
		return value
	}
	return strings.Repeat(" ", width-visible) + value
}

func meMapAllEqual(mapping map[string]any, sets []string) bool {
	if len(sets) == 0 {
		return true
	}
	var first any
	firstSet := false
	for _, set := range sets {
		value, ok := mapping[set]
		if !ok {
			return false
		}
		if !firstSet {
			first = value
			firstSet = true
			continue
		}
		if meNumberText(value) != meNumberText(first) {
			return false
		}
	}
	return true
}

func (e *ManifestEditor) toggleOptional() {
	e.ShowOptional = !e.ShowOptional
	// The correction editor builds its exercise fields from this flag: off
	// shows only score and comment, on reveals the answer/import fields too.
	if e.Kind == manifestCorrectionStudent {
		e.Fields = meBuildFields(e)
	}
	if e.Kind == manifestCorrection {
		if e.ShowOptional {
			e.setStatus("advanced manifest fields shown", false)
		} else {
			e.setStatus("advanced manifest fields hidden", false)
		}
	}
	e.clamp()
}

func (e *ManifestEditor) toggleField(field meField) {
	current := false
	if raw, ok := meGetPath(e.Data, field.Path); ok {
		current, _ = raw.(bool)
	} else if def, ok := field.Default.(bool); ok {
		current = def
	}
	meSetPath(e.Data, field.Path, !current)
	if err := e.write(); err != nil {
		e.setStatus("write manifest: "+err.Error(), true)
		return
	}
	e.setStatus("saved", false)
	e.Fields = meBuildFields(e)
}

// cyclePublishField cycles publish through on -> off -> grade-only -> on.
func (e *ManifestEditor) cyclePublishField(field meField) {
	defaultState := "off"
	if def, ok := field.Default.(string); ok {
		defaultState = publishStateFromJSON(def, "off")
	} else if def, ok := field.Default.(bool); ok && def {
		defaultState = "on"
	}

	current := defaultState
	if raw, ok := meGetPath(e.Data, field.Path); ok {
		current = publishStateFromJSON(raw, defaultState)
	}

	next := nextPublishState(current)
	meSetPath(e.Data, field.Path, next)
	if err := e.write(); err != nil {
		e.setStatus("write manifest: "+err.Error(), true)
		return
	}
	e.setStatus("publish · "+next, false)
	e.Fields = meBuildFields(e)
}

func (e *ManifestEditor) write() error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "\t")
	if err := encoder.Encode(e.Data); err != nil {
		return err
	}
	return os.WriteFile(e.Path, buffer.Bytes(), 0o644)
}

// --- key handling ----------------------------------------------------------

// watchManifestInViewer compiles the document behind the current editor, opens
// it in the PDF viewer and starts watching it. It supports test descriptors and
// per-student corrections; the other editors have no Typst output.
func (m Model) watchManifestInViewer() (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	switch editor.Kind {
	case manifestExam:
		test := m.testByDescriptorPath(editor.Path)
		if test == nil {
			editor.setStatus("this test is not in the snapshot", true)
			return m, nil
		}
		return m.openTestPicker(*test, editor.activeSetName(), false)
	case manifestCorrectionStudent:
		student, cohort := m.studentAndCohortByCorrectionPath(editor.Path)
		if student == nil || cohort == nil || student.CorrectionSource == nil {
			editor.setStatus("this correction has no Typst source", true)
			return m, nil
		}
		key := fmt.Sprintf("corrections/%s/%s/%s", student.Class, student.Cohort, student.Slug)
		label := "correction · " + student.DisplayName
		editor.setStatus("compiling correction…", false)
		return m.startPrepare(
			prepareKindCorrection, key, *student.CorrectionSource,
			"correzione.typ", "correzione.pdf", editor.Path, label, false,
		)
	default:
		editor.setStatus("c: no Typst preview for this editor", true)
		return m, nil
	}
}

// meDislocationRowKey reports whether key is meaningful on the synthetic
// dislocation row. All the other editing keys are ignored there so they cannot
// accidentally target a field that is not under the cursor.
func meDislocationRowKey(key string) bool {
	switch key {
	case "up", "k", "down", "j", "left", "h", "right", "l",
		"0", "$", "home", "end", "g", "G", "K", "J", "pgup", "pgdown",
		"ctrl+u", "alt+u", "ctrl+d", "alt+d", "/", "1", "2", "3", "4", "5",
		"?", "ctrl+o", "ctrl+p", "ctrl+i", "ctrl+n", "E", "esc", "q":
		return true
	}
	return false
}

func (m Model) handleManifestKey(key string) (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	if m.finder != nil && m.finder.Manifest {
		return m.handleFinderKey(key)
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.picker != nil {
		return m.handlePickerKey(key)
	}
	if editor.Dislocation != nil {
		return m.handleDislocationKey(key)
	}
	if editor.Editing {
		return m.handleManifestEditing(key)
	}
	if editor.SetPopup {
		return m.handleManifestPopup(key)
	}
	if editor.pendingG {
		editor.pendingG = false
		switch key {
		case "g":
			editor.Row = 0
			editor.Cell = 0
			editor.clamp()
			return m, nil
		case "a":
			editor.toggleOptional()
			return m, nil
		case "e":
			return m.openExerciseFile()
		case "t":
			return m.manifestGotoTest()
		case "c":
			return m.manifestGotoCorrection()
		default:
			editor.clamp()
			return m, nil
		}
	}

	rows := editor.rows()
	onDislocation := editor.Row >= 0 && editor.Row < len(rows) && rows[editor.Row].Kind == meRowDislocation
	if onDislocation {
		switch key {
		case "i", "enter":
			return m.openDislocationFlow()
		case "d":
			if !editor.hasManifestDislocation() {
				editor.setStatus("no dislocation to delete", false)
				return m, nil
			}
			target := deleteTarget{
				kind:  deleteJSONKey,
				path:  editor.Path,
				key:   dislocationKey,
				title: "dislocation · " + editor.Label,
			}
			m.pendingDelete = &target
			m.picker = &Picker{
				Title: "Delete · " + target.title,
				Kind:  PickerDelete,
				Items: []PickerItem{
					{Label: "delete"},
					{Label: "cancel"},
				},
			}
			return m, nil
		case "esc", "q":
			return m.closeManifestEditor()
		}
		if !meDislocationRowKey(key) {
			return m, nil
		}
	}

	switch key {
	case "esc", "q":
		return m.closeManifestEditor()
	case "up", "k":
		editor.moveRow(-1)
	case "down", "j":
		editor.moveRow(1)
	case "left", "h":
		editor.moveCell(-1)
	case "right", "l":
		editor.moveCell(1)
	case "0", "home":
		editor.Cell = 0
		editor.clamp()
	case "$", "end":
		rows := editor.rows()
		if editor.Row >= 0 && editor.Row < len(rows) {
			editor.Cell = editor.cellCount(rows[editor.Row]) - 1
		}
		editor.clamp()
	case "g":
		editor.pendingG = true
	case "G":
		rows := editor.rows()
		editor.Row = len(rows) - 1
		editor.Cell = 0
		editor.clamp()
	case "K", "pgup":
		editor.moveRow(-5)
	case "J", "pgdown":
		editor.moveRow(5)
	case "ctrl+u", "alt+u":
		editor.moveSection(-1)
	case "ctrl+d", "alt+d":
		editor.moveSection(1)
	case "i", "enter":
		editor.startEdit()
	case "y":
		return m.yankField()
	case "p":
		return m.pasteField()
	case "ctrl+o", "ctrl+p":
		return m.manifestBackKey()
	case "ctrl+i", "ctrl+n":
		return m.manifestForwardKey()
	case "/":
		m.openManifestFinder()
		return m, nil
	case "m":
		return m.openCorrespondingManifest()
	case "1", "2", "3", "4", "5":
		// Switch the pane underneath while the overlay stays open. These
		// cases sit after the Editing/SetPopup checks, so digits still type
		// into the value being edited.
		mode := ModeCorrections
		switch key {
		case "2":
			mode = ModeTests
		case "3":
			mode = ModeGrades
		case "4":
			mode = ModeSingleGrades
		case "5":
			mode = ModeExtras
		}
		return m.switchMode(mode)
	case "s":
		editor.startSubstitute()
	case "o":
		editor.startPerSet()
	case "a":
		editor.toggleOptional()
	case "tab", "shift+tab":
		if len(editor.Sets) > 0 {
			delta := 1
			if key == "shift+tab" {
				delta = -1
			}
			editor.ActiveSet = (editor.ActiveSet + delta + len(editor.Sets)) % len(editor.Sets)
			rows := editor.rows()
			if editor.Row >= 0 && editor.Row < len(rows) && rows[editor.Row].Kind == meRowExercise {
				if editor.Cell >= 2 && editor.Cell < 2+len(editor.Sets) {
					editor.Cell = 2 + editor.ActiveSet
				}
			}
		}
	case " ", "space":
		rows := editor.rows()
		if editor.Row >= 0 && editor.Row < len(rows) && rows[editor.Row].Kind == meRowField {
			field := editor.Fields[rows[editor.Row].Field]
			if field.Kind == mePublish {
				editor.cyclePublishField(field)
			} else if field.Kind == meBool {
				editor.toggleField(field)
			}
		}
	case "E":
		return m.editPath(editor.Path, editor.Label)
	case "c":
		return m.watchManifestInViewer()
	case "e":
		return m.editMultilineFieldExternal()
	case "t":
		if editor.Kind == manifestCorrection {
			raw, ok := meGetPath(editor.Data, mePath("test"))
			name, isString := raw.(string)
			if ok && isString && name != "" {
				if test := m.testByName(name); test != nil {
					return m.openExamManifest(test)
				}
				editor.setStatus("test not found: "+name, true)
				return m, nil
			}
			editor.setStatus("this manifest has no test", true)
			return m, nil
		}
	case "?":
		editor.setStatus("i edit · s substitute · o per-set · y/p copy/paste · ge exercise · gt/gc tabs · a columns · c watch · ctrl+o back · E external editor · esc close", false)
	}
	editor.clamp()
	return m, nil
}

func (m Model) handleManifestEditing(key string) (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	cancel := func() {
		editor.Editing = false
		editor.EditValue = ""
		editor.EditCursor = 0
		editor.EditMultiline = false
		editor.EditScroll = 0
		if editor.EditFromPopup {
			editor.SetPopup = true
		}
		editor.EditFromPopup = false
	}

	if editor.EditMultiline {
		switch key {
		case "esc":
			cancel()
		case "enter":
			editor.commit()
		case "shift+enter", "alt+enter", "ctrl+j":
			editor.insertEditText("\n")
		case "up", "ctrl+u", "alt+u":
			editor.moveEditLine(-1)
		case "down", "ctrl+d", "alt+d":
			editor.moveEditLine(1)
		case "left":
			editor.moveEditRune(-1)
		case "right":
			editor.moveEditRune(1)
		case "home":
			editor.moveEditLineEdge(false)
		case "end":
			editor.moveEditLineEdge(true)
		case "backspace", "ctrl+h":
			editor.deleteEditBefore()
		case "delete":
			editor.deleteEditAfter()
		default:
			if text, ok := typedText(key); ok {
				editor.insertEditText(text)
			}
		}
		return m, nil
	}

	switch key {
	case "esc":
		cancel()
	case "enter":
		editor.commit()
	case "left":
		editor.moveEditRune(-1)
	case "right":
		editor.moveEditRune(1)
	case "home":
		editor.EditCursor = 0
	case "end":
		editor.EditCursor = len([]rune(editor.EditValue))
	case "backspace", "ctrl+h":
		editor.deleteEditBefore()
	case "delete":
		editor.deleteEditAfter()
	case "ctrl+u":
		editor.EditValue = ""
		editor.EditCursor = 0
		editor.EditScroll = 0
	default:
		if text, ok := typedText(key); ok {
			editor.insertEditText(text)
		}
	}
	return m, nil
}

func (e *ManifestEditor) editRuneCount() int {
	return len([]rune(e.EditValue))
}

func (e *ManifestEditor) clampEditCursor() {
	if e.EditCursor < 0 {
		e.EditCursor = 0
	}
	if e.EditCursor > e.editRuneCount() {
		e.EditCursor = e.editRuneCount()
	}
}

func (e *ManifestEditor) moveEditRune(delta int) {
	e.EditCursor += delta
	e.clampEditCursor()
}

func (e *ManifestEditor) insertEditText(text string) {
	e.clampEditCursor()
	runes := []rune(e.EditValue)
	cursor := e.EditCursor
	inserted := []rune(text)
	out := make([]rune, 0, len(runes)+len(inserted))
	out = append(out, runes[:cursor]...)
	out = append(out, inserted...)
	out = append(out, runes[cursor:]...)
	e.EditValue = string(out)
	e.EditCursor = cursor + len(inserted)
}

func (e *ManifestEditor) deleteEditBefore() {
	e.clampEditCursor()
	if e.EditCursor == 0 {
		return
	}
	runes := []rune(e.EditValue)
	e.EditValue = string(append(runes[:e.EditCursor-1], runes[e.EditCursor:]...))
	e.EditCursor--
}

func (e *ManifestEditor) deleteEditAfter() {
	e.clampEditCursor()
	runes := []rune(e.EditValue)
	if e.EditCursor >= len(runes) {
		return
	}
	e.EditValue = string(append(runes[:e.EditCursor], runes[e.EditCursor+1:]...))
}

// editLineBounds returns the rune offsets of one line in EditValue.
func (e *ManifestEditor) editLineBounds(line int) (start, end int) {
	lines := strings.Split(e.EditValue, "\n")
	if line < 0 {
		line = 0
	}
	if line >= len(lines) {
		line = len(lines) - 1
	}
	for index := 0; index < line; index++ {
		start += len([]rune(lines[index])) + 1
	}
	end = start + len([]rune(lines[line]))
	return start, end
}

func (e *ManifestEditor) editLineColumn() (line, column int) {
	e.clampEditCursor()
	runes := []rune(e.EditValue)
	for index := 0; index < e.EditCursor; index++ {
		if runes[index] == '\n' {
			line++
			column = 0
			continue
		}
		column++
	}
	return line, column
}

func (e *ManifestEditor) moveEditLine(delta int) {
	lines := strings.Split(e.EditValue, "\n")
	line, column := e.editLineColumn()
	line += delta
	if line < 0 {
		line = 0
	}
	if line >= len(lines) {
		line = len(lines) - 1
	}
	start, end := e.editLineBounds(line)
	if start+column > end {
		column = end - start
	}
	e.EditCursor = start + column
}

func (e *ManifestEditor) moveEditLineEdge(endOfLine bool) {
	line, _ := e.editLineColumn()
	start, end := e.editLineBounds(line)
	if endOfLine {
		e.EditCursor = end
	} else {
		e.EditCursor = start
	}
}

// editCursorCell returns the cursor's logical line and its display-cell offset
// within that line.
func (e *ManifestEditor) editCursorCell() (line, cell int) {
	line, column := e.editLineColumn()
	parts := strings.Split(e.EditValue, "\n")
	if line < 0 || line >= len(parts) {
		return 0, 0
	}
	runes := []rune(parts[line])
	if column > len(runes) {
		column = len(runes)
	}
	return line, lipgloss.Width(string(runes[:column]))
}

// wrapEditLine wraps one logical line and locates the cursor cell in the
// resulting visual lines. cursorCell < 0 means the cursor is elsewhere.
func wrapEditLine(part string, width int, cursorCell int) (segments []string, cursorSegment, cursorColumn int) {
	segments = ui.WrapRunes(part, width)
	if len(segments) == 0 {
		segments = []string{""}
	}
	if cursorCell < 0 {
		return segments, -1, -1
	}
	accumulated := 0
	for index, segment := range segments {
		segmentWidth := lipgloss.Width(segment)
		if cursorCell >= accumulated && cursorCell <= accumulated+segmentWidth {
			if cursorCell == accumulated+segmentWidth {
				if index < len(segments)-1 {
					// The cursor sits exactly on a soft-wrap boundary: show it
					// at the start of the next visual line.
					accumulated += segmentWidth
					continue
				}
				if segmentWidth >= width {
					// A full last line needs a new visual line for the cursor.
					return append(segments, ""), len(segments), 0
				}
			}
			return segments, index, cursorCell - accumulated
		}
		accumulated += segmentWidth
	}
	last := len(segments) - 1
	return segments, last, lipgloss.Width(segments[last])
}

// renderEditSegment renders one visual line, optionally padding it to width,
// and inverts the cursor cell so it never shifts the text.
func renderEditSegment(segment string, cursorColumn int, padTo int) string {
	if padTo > lipgloss.Width(segment) {
		segment += strings.Repeat(" ", padTo-lipgloss.Width(segment))
	}
	if cursorColumn < 0 {
		return ui.Text.Render(segment)
	}
	if cursorColumn >= lipgloss.Width(segment) {
		return ui.Text.Render(segment) + ui.Cursor.Render(" ")
	}
	prefix := ansi.Truncate(segment, cursorColumn, "")
	rest := ansi.TruncateLeft(segment, cursorColumn, "")
	cluster, cell := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
	if cluster == "" || cell == 0 {
		return ui.Text.Render(segment) + ui.Cursor.Render(" ")
	}
	return ui.Text.Render(prefix) + ui.Cursor.Render(cluster) + ui.Text.Render(rest[len(cluster):])
}

// renderEditLines renders the editing prompt and returns the line that holds
// the cursor, so the popup can scroll it into view. The text is hard-wrapped:
// long lines never get cut with an ellipsis, and multiline values are drawn
// inside a labelled box.
func (e *ManifestEditor) renderEditLines(width int) ([]string, int) {
	if width < 10 {
		width = 10
	}
	hint := "enter save · esc cancel · arrows move"
	if e.EditMultiline {
		hint = "enter save · shift/alt+enter newline · esc cancel"
	}
	lines := []string{ui.DimStyle.Render(ui.Truncate(hint, width))}

	inner := width
	if e.EditMultiline {
		title := ui.Truncate(e.editBoxTitle(), max(1, width-8))
		top := "╭─ " + title + " "
		fill := width - lipgloss.Width(top) - 1
		if fill < 0 {
			fill = 0
		}
		lines = append(lines, ui.DimStyle.Render(top+strings.Repeat("─", fill)+"╮"))
		inner = max(1, width-4)
	}

	cursorDisplay := -1
	cursorLine, cursorCell := e.editCursorCell()
	for lineIndex, part := range strings.Split(e.EditValue, "\n") {
		cell := -1
		if lineIndex == cursorLine {
			cell = cursorCell
		}
		segments, cursorSegment, cursorColumn := wrapEditLine(part, inner, cell)
		for index, segment := range segments {
			column := -1
			if index == cursorSegment {
				column = cursorColumn
			}
			rendered := renderEditSegment(segment, column, 0)
			if e.EditMultiline {
				rendered = renderEditSegment(segment, column, inner)
				if index == cursorSegment {
					cursorDisplay = len(lines)
				}
				lines = append(lines,
					ui.DimStyle.Render("│ ")+
						rendered+
						ui.DimStyle.Render(" │"),
				)
			} else {
				if index == cursorSegment {
					cursorDisplay = len(lines)
				}
				lines = append(lines, rendered)
			}
		}
	}
	if e.EditMultiline {
		lines = append(lines, ui.DimStyle.Render("╰"+strings.Repeat("─", max(0, width-2))+"╯"))
	}
	if cursorDisplay < 0 {
		cursorDisplay = len(lines) - 1
	}
	return lines, cursorDisplay
}

// editBoxTitle is the label shown on the multiline edit box.
func (e *ManifestEditor) editBoxTitle() string {
	if e.EditTarget.Field >= 0 && e.EditTarget.Field < len(e.Fields) {
		return e.Fields[e.EditTarget.Field].Label
	}
	if e.EditTarget.Name != "" {
		return e.EditTarget.Name
	}
	return "value"
}

func (m Model) handleManifestPopup(key string) (tea.Model, tea.Cmd) {
	editor := m.manifest
	if editor == nil {
		return m, nil
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	switch key {
	case "esc", "q":
		editor.SetPopup = false
		return m, nil
	case "up", "k":
		editor.PopupRow--
		editor.clampPopup()
		return m, nil
	case "down", "j":
		editor.PopupRow++
		editor.clampPopup()
		return m, nil
	case "i", "enter":
		if len(editor.Sets) == 0 {
			editor.setStatus("no sets", true)
			return m, nil
		}
		set := editor.Sets[editor.PopupRow]
		value, _ := editor.perSetValue(editor.PopupTarget, set)
		target := editor.PopupTarget
		target.Set = set
		editor.beginEditing(value, target, false)
		editor.EditFromPopup = true
		return m, nil
	case "o":
		return m, nil
	}
	return m, nil
}

// currentTarget describes the value under the cursor, mirroring what i would
// edit: a field row or one exercise/category table cell.
func (e *ManifestEditor) currentTarget() (meTarget, string, bool) {
	rows := e.rows()
	if e.Row < 0 || e.Row >= len(rows) {
		return meTarget{}, "", false
	}
	row := rows[e.Row]
	switch row.Kind {
	case meRowField:
		field := e.Fields[row.Field]
		if field.ReadOnly || field.Kind == meReadOnly {
			e.setStatus("this property is read-only", true)
			return meTarget{}, "", false
		}
		return meTarget{Field: row.Field, Cat: -1, Ex: -1}, e.fieldEditText(field), true
	case meRowTotal:
		e.setStatus("totals are read-only", false)
		return meTarget{}, "", false
	}

	name, set := e.tableCell(row, e.Cell)
	if name == "" {
		return meTarget{}, "", false
	}
	if name == "sets" || name == "id" {
		return meTarget{Field: -1, Cat: row.Cat, Ex: row.Ex, Name: name},
			e.tableEditText(row, name, ""), true
	}
	// Per-set properties: the row cell edits the shared value.
	if name == "title" || name == "difficulty" || name == "tag" {
		return meTarget{Field: -1, Cat: row.Cat, Ex: row.Ex, Name: name},
			e.tableEditText(row, name, ""), true
	}
	return meTarget{Field: -1, Cat: row.Cat, Ex: row.Ex, Name: name, Set: set},
		e.tableEditText(row, name, set), true
}

func (e *ManifestEditor) targetName(target meTarget) string {
	if target.Field >= 0 && target.Field < len(e.Fields) {
		return e.Fields[target.Field].Label
	}
	if target.Name != "" {
		return target.Name
	}
	return "value"
}

// yankField copies the value under the cursor for pasting into any field.
func (m Model) yankField() (tea.Model, tea.Cmd) {
	editor := m.manifest
	target, text, ok := editor.currentTarget()
	if !ok {
		return m, nil
	}
	m.fieldClipboard = text
	m.clipboardSet = true
	editor.setStatus("yanked "+editor.targetName(target), false)
	return m, nil
}

// pasteField writes the yanked value into the cell under the cursor, through
// the same validation as normal editing.
func (m Model) pasteField() (tea.Model, tea.Cmd) {
	editor := m.manifest
	if !m.clipboardSet {
		editor.setStatus("clipboard is empty · y copies a value", false)
		return m, nil
	}
	target, _, ok := editor.currentTarget()
	if !ok {
		return m, nil
	}

	var err error
	if target.Field >= 0 {
		err = editor.applyFieldScalar(editor.Fields[target.Field], m.fieldClipboard)
	} else {
		err = editor.applyTableCell(target, m.fieldClipboard)
	}
	if err != nil {
		editor.setStatus(err.Error(), true)
		return m, nil
	}
	if err := editor.write(); err != nil {
		editor.setStatus("write manifest: "+err.Error(), true)
		return m, nil
	}
	editor.Fields = meBuildFields(editor)
	editor.clamp()
	editor.setStatus("pasted "+editor.targetName(target), false)
	return m, nil
}

// manifestBackKey walks the overlay chain opened with m/t (ctrl+o). With no
// chain it leaves the editor and steps back in the pane history.
func (m Model) manifestBackKey() (tea.Model, tea.Cmd) {
	if len(m.manifestBack) > 0 {
		previous := m.manifestBack[len(m.manifestBack)-1]
		m.manifestBack = m.manifestBack[:len(m.manifestBack)-1]
		if m.manifest != nil {
			m.manifestForward = append(m.manifestForward, m.manifest)
		}
		m.manifest = previous
		previous.setStatus("back", false)
		return m, nil
	}

	delete(m.manifestStash, m.mode)
	m.manifest = nil
	m.manifestForward = nil
	if m.goBackLocation() {
		m.setStatus("back", false)
	} else {
		m.setStatus("no previous location", false)
	}
	return m, nil
}

// manifestForwardKey reopens an overlay left with ctrl+o (ctrl+i).
func (m Model) manifestForwardKey() (tea.Model, tea.Cmd) {
	if len(m.manifestForward) == 0 {
		m.setStatus("no next location", false)
		return m, nil
	}
	next := m.manifestForward[len(m.manifestForward)-1]
	m.manifestForward = m.manifestForward[:len(m.manifestForward)-1]
	if m.manifest != nil {
		m.manifestBack = append(m.manifestBack, m.manifest)
	}
	m.manifest = next
	next.setStatus("forward", false)
	return m, nil
}

// dismissManifestEditor removes the overlay without the "manifest closed"
// status or the post-close reload used by esc.
func (m *Model) dismissManifestEditor() {
	if m.manifest != nil {
		delete(m.manifestStash, m.mode)
	}
	m.manifest = nil
	m.manifestBack = nil
	m.manifestForward = nil
}

// correctionEditorContext resolves the student and cohort behind the open
// per-correction editor.
func (m Model) correctionEditorContext() (*materiale.Student, *materiale.Cohort) {
	if m.manifest == nil || m.manifest.Kind != manifestCorrectionStudent {
		return nil, nil
	}
	return m.studentAndCohortByCorrectionPath(m.manifest.Path)
}

// manifestGotoTest backs `gt` in the correction editor: close the editor and
// select the student's effective test in the tests pane.
func (m Model) manifestGotoTest() (tea.Model, tea.Cmd) {
	student, cohort := m.correctionEditorContext()
	if student == nil || cohort == nil {
		if m.manifest != nil {
			m.manifest.setStatus("gt: no corresponding test", true)
		}
		return m, nil
	}

	name := pointerString(student.EffectiveTest)
	if name == "" {
		name = pointerString(cohort.TestName)
	}
	index := m.testIndex(name)
	if index < 0 {
		if m.manifest != nil {
			m.manifest.setStatus("test not found: "+name, true)
		}
		return m, nil
	}

	m.dismissManifestEditor()
	delete(m.manifestStash, ModeTests)
	m.pushHistory()
	m.setMode(ModeTests)
	m.focus = FocusLeft
	m.leftCursor = index
	m.rightCursor = 0
	m.clampCursors()
	if attempt := m.attemptIndex(student.Slug, student.Cohort); attempt >= 0 {
		m.focus = FocusRight
		m.rightCursor = attempt
	}
	m.setStatus("tests · "+name, false)
	return m, nil
}

// manifestGotoCorrection backs `gc` in the correction editor: close the editor
// and select the student's correction in the corrections pane.
func (m Model) manifestGotoCorrection() (tea.Model, tea.Cmd) {
	student, cohort := m.correctionEditorContext()
	if student == nil || cohort == nil {
		if m.manifest != nil {
			m.manifest.setStatus("gc: no corresponding correction", true)
		}
		return m, nil
	}

	m.dismissManifestEditor()
	delete(m.manifestStash, ModeCorrections)
	m.pushHistory()
	m.restoreSelection(selection{
		mode:          ModeCorrections,
		cohortClass:   cohort.Class,
		cohortName:    cohort.Name,
		studentSlug:   student.Slug,
		studentCohort: student.Cohort,
	})
	m.focus = FocusRight
	m.clampCursors()
	m.setStatus(fmt.Sprintf("correction · %s/%s · %s", cohort.Class, cohort.Name, student.DisplayName), false)
	return m, nil
}

func (m Model) closeManifestEditor() (tea.Model, tea.Cmd) {
	if m.manifest != nil {
		delete(m.manifestStash, m.mode)
	}
	m.manifest = nil
	m.manifestBack = nil
	m.manifestForward = nil
	m.setStatus("manifest closed", false)
	if m.cfg.RefreshAfterEditor {
		return m, m.reloadCmd()
	}
	return m, nil
}

// --- rendering -------------------------------------------------------------

// correctionSummaryLines is the score summary shown at the bottom of the
// correction editor. The grade is recomputed from the editor data on every
// render, applying the whole correction pipeline: conversion, manifest bounds,
// grade override and rounding. The symbols and the muted note sit next to the
// final grade, mirroring what the correction document reports.
func (m Model) correctionSummaryLines(editor *ManifestEditor) []string {
	student, cohort := m.studentAndCohortByCorrectionPath(editor.Path)
	if student == nil {
		return nil
	}
	points := "—"
	total, hasTotal := summaryTotal(editor.Data)
	if hasTotal {
		if student.MaxPoints != nil {
			points = formatPoints(&total) + " / " + formatPoints(student.MaxPoints)
		} else {
			points = formatPoints(&total)
		}
	}

	grade := m.summaryGrade(editor, cohort, student, total, hasTotal)

	final := ui.Text.Render("final      " + grade.final)
	if grade.symbols != "" {
		final += ui.Text.Render(" " + grade.symbols)
	}
	if grade.note != "" {
		final += "  " + ui.DimStyle.Render(grade.note)
	}

	return []string{
		"",
		ui.Section.Render("SCORE SUMMARY"),
		ui.Text.Render("points     " + points),
		ui.Text.Render("converted  " + grade.converted),
		final,
	}
}

type summaryGradeResult struct {
	converted string
	final     string
	symbols   string
	note      string
}

// summaryGrade applies the correction pipeline to the editor data. It falls
// back to the last snapshot values when the test or the scores are not known.
func (m Model) summaryGrade(editor *ManifestEditor, cohort *materiale.Cohort, student *materiale.Student, total float64, hasTotal bool) summaryGradeResult {
	var manifest *materiale.Manifest
	var gradeHardMin, gradeHardMax *float64
	rounding := 0.5
	if cohort != nil && cohort.Manifest != nil {
		manifest = cohort.Manifest
		gradeHardMin = manifest.GradeHardMin
		gradeHardMax = manifest.GradeHardMax
		if manifest.GradeRounding != nil && *manifest.GradeRounding > 0 {
			rounding = *manifest.GradeRounding
		}
	}

	set := m.summarySet(cohort, editor)
	if hasTotal && set != nil {
		base := set.LaudeThreshold
		if base <= 0 && student.MaxPoints != nil {
			base = *student.MaxPoints
		}
		minimum, maximum := manifestGradeRange(manifest)
		if auto, ok := normalizeGrade(&total, base, minimum, maximum); ok {
			bounded := auto
			if gradeHardMin != nil && bounded < *gradeHardMin {
				bounded = *gradeHardMin
			}
			if gradeHardMax != nil && bounded > *gradeHardMax {
				bounded = *gradeHardMax
			}

			final := bounded
			adjustment := ""
			reason := ""
			if override, overrideReason, ok := summaryOverride(editor.Data["grade-override"]); ok {
				final = override
				adjustment = "override"
				reason = overrideReason
			} else if bounded > auto {
				adjustment = "raised"
			} else if bounded < auto {
				adjustment = "lowered"
			}
			final = roundToStep(final, rounding)

			result := summaryGradeResult{
				converted: formatGrade(&auto),
				final:     summaryFinalText(final, total, set),
			}
			result.symbols, result.note = summaryAdjustment(adjustment, reason, auto, gradeHardMin, gradeHardMax)
			return result
		}
	}

	// Fallback: the last snapshot values (for example while the test is not in
	// the state yet). The snapshot final is unrounded, so round it here too.
	result := summaryGradeResult{
		converted: formatGrade(student.GradeConverted),
		final:     formatGrade(student.Grade),
	}
	if student.Grade != nil {
		rounded := roundToStep(*student.Grade, rounding)
		result.final = summaryFinalText(rounded, 0, nil)
		if student.Lode != nil && *student.Lode {
			result.final = formatGrade(&rounded) + "L"
		}
	}
	adjustment := pointerString(student.GradeAdjusted)
	if adjustment == "" && student.GradeOverride {
		adjustment = "override"
	}
	if student.GradeConverted != nil {
		result.symbols, result.note = summaryAdjustment(
			adjustment, pointerString(student.GradeOverrideReason),
			*student.GradeConverted, gradeHardMin, gradeHardMax,
		)
	} else if adjustment == "override" {
		result.symbols, result.note = summaryAdjustment(
			adjustment, pointerString(student.GradeOverrideReason), 0, gradeHardMin, gradeHardMax,
		)
	}
	return result
}

// summarySet resolves the exam set of the correction being edited.
func (m Model) summarySet(cohort *materiale.Cohort, editor *ManifestEditor) *materiale.Set {
	if cohort == nil {
		return nil
	}
	testName := pointerString(cohort.TestName)
	if override, ok := editor.Data["test"].(string); ok && override != "" {
		testName = override
	}
	if testName == "" {
		return nil
	}
	test := m.testByName(testName)
	if test == nil {
		return nil
	}
	setName, _ := editor.Data["set"].(string)
	for index := range test.Sets {
		if test.Sets[index].Name == setName {
			return &test.Sets[index]
		}
	}
	if len(test.Sets) > 0 {
		return &test.Sets[0]
	}
	return nil
}

// summaryTotal sums the scores currently stored in the editor.
func summaryTotal(data map[string]any) (float64, bool) {
	exercises, ok := data["exercises"].(map[string]any)
	if !ok {
		return 0, false
	}
	total := 0.0
	found := false
	for _, raw := range exercises {
		entry, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if score, ok := entry["score"].(float64); ok {
			total += score
			found = true
		}
	}
	return total, found
}

// summaryOverride reads correction `grade-override` (number or [number, reason]).
func summaryOverride(raw any) (float64, string, bool) {
	switch value := raw.(type) {
	case float64:
		return value, "", true
	case []any:
		if len(value) == 0 {
			return 0, "", false
		}
		number, ok := value[0].(float64)
		if !ok {
			return 0, "", false
		}
		reason := ""
		if len(value) > 1 {
			reason, _ = value[1].(string)
		}
		return number, reason, true
	}
	return 0, "", false
}

func roundToStep(value, step float64) float64 {
	if step <= 0 {
		return value
	}
	return math.Round(value/step) * step
}

func summaryFinalText(value float64, total float64, set *materiale.Set) string {
	text := formatGrade(&value)
	if set != nil && set.LaudeThreshold > 0 && total > set.LaudeThreshold {
		text += "L"
	}
	return text
}

// summaryAdjustment returns the calendar symbol and the note reported by the
// correction for the given adjustment.
func summaryAdjustment(adjustment, reason string, auto float64, gradeHardMin, gradeHardMax *float64) (string, string) {
	switch adjustment {
	case "override":
		note := "set manually"
		if reason != "" {
			note = "set manually: " + reason
		}
		return "◆", note
	case "raised":
		if gradeHardMin != nil {
			return "↑", "converted " + formatGrade(&auto) + "; raised to the minimum of " + formatGrade(gradeHardMin)
		}
		return "↑", "converted " + formatGrade(&auto) + "; raised to the manifest minimum"
	case "lowered":
		if gradeHardMax != nil {
			return "↓", "converted " + formatGrade(&auto) + "; lowered to the maximum of " + formatGrade(gradeHardMax)
		}
		return "↓", "converted " + formatGrade(&auto) + "; lowered to the manifest maximum"
	}
	return "", ""
}

func (m Model) studentAndCohortByCorrectionPath(path string) (*materiale.Student, *materiale.Cohort) {
	if path == "" {
		return nil, nil
	}
	for cohortIndex := range m.state.Cohorts {
		cohort := &m.state.Cohorts[cohortIndex]
		for studentIndex := range cohort.Students {
			student := &cohort.Students[studentIndex]
			if pointerString(student.CorrectionPath) == path {
				return student, cohort
			}
		}
	}
	return nil, nil
}

func (m Model) renderManifestEditorView(width, height int) string {
	editor := m.manifest
	if editor == nil {
		return ""
	}
	if editor.Dislocation != nil {
		return m.renderDislocationView(width, height)
	}
	boxWidth, boxHeight := manifestBoxSize(width, height)
	if editor.Kind == manifestCorrectionStudent {
		editor.Summary = m.correctionSummaryLines(editor)
	}
	lines, selected := editor.renderLines(boxWidth - 4)
	capacity := boxHeight - 3
	if capacity < 1 {
		capacity = 1
	}
	offset := editorScrollOffset(selected, capacity, len(lines))
	if len(lines) > capacity {
		lines = lines[offset : offset+capacity]
	}
	pane := ui.Pane(editor.Label, lines, boxWidth, boxHeight, true)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, pane)
}

// manifestBoxSize is the outer size of the manifest editor pane. The mouse
// handling uses the same calculation so clicks land on the rendered cells.
func manifestBoxSize(width, height int) (int, int) {
	boxWidth := min(170, width-4)
	if boxWidth < 40 {
		boxWidth = width
	}
	boxHeight := height
	if boxHeight < 8 {
		boxHeight = height
	}
	return boxWidth, boxHeight
}

// editorScrollOffset keeps the selected line near the middle of the viewport,
// mirroring the pane lists: the cursor only touches the top and bottom edges
// at the ends of the content, instead of being pinned to the last line.
func editorScrollOffset(selected, capacity, lineCount int) int {
	if capacity < 1 {
		capacity = 1
	}
	maxOffset := lineCount - capacity
	if maxOffset < 0 {
		maxOffset = 0
	}
	offset := selected - capacity/2
	if offset > maxOffset {
		offset = maxOffset
	}
	if offset < 0 {
		offset = 0
	}
	return offset
}

func (e *ManifestEditor) renderLines(width int) ([]string, int) {
	if width < 20 {
		width = 20
	}
	if e.SetPopup {
		return e.renderPopupLines(width)
	}

	lines := []string{}
	selected := 0
	hint := "j/k rows · ctrl+u/d sections · h/l cells · 0/$ ends · / find · i edit · s subst · o per-set · ge exercise · gt/gc tabs · c watch · a fields · E editor · esc close"
	lines = append(lines, ui.DimStyle.Render(ui.Truncate(hint, width)))
	lines = append(lines, "")

	rows := e.rows()
	group := ""
	var layout meTableLayout
	haveLayout := false
	tableStarted := false
	for index, row := range rows {
		if row.Kind == meRowField {
			field := e.Fields[row.Field]
			if field.Group != "" && field.Group != group {
				group = field.Group
				lines = append(lines, ui.Section.Render(field.Group))
			}
			if index == e.Row {
				selected = len(lines)
			}
			lines = append(lines, e.renderFieldRows(index, field, width)...)
			continue
		}
		if row.Kind == meRowDislocation {
			lines = append(lines, "")
			lines = append(lines, ui.Section.Render("DISLOCATION"))
			lines = append(lines, e.renderDislocationRow(index, width))
			if index == e.Row {
				selected = len(lines) - 1
			}
			continue
		}
		if !haveLayout {
			layout = e.tableLayout(width)
			haveLayout = true
		}
		if !tableStarted && (row.Kind == meRowCategory || row.Kind == meRowExercise) {
			tableStarted = true
			lines = append(lines, "")
			lines = append(lines, e.renderTableTitle(width))
			lines = append(lines, e.renderTableHeader(layout))
			lines = append(lines, e.renderGridRule(layout))
		}
		switch row.Kind {
		case meRowCategory:
			if index == e.Row {
				selected = len(lines)
			}
			lines = append(lines, e.renderCategoryBanner(index, row, layout))
		case meRowExercise:
			if index == e.Row {
				selected = len(lines)
			}
			lines = append(lines, e.renderExerciseRow(index, row, layout))
		case meRowTotal:
			if index == e.Row {
				selected = len(lines)
			}
			lines = append(lines, e.renderGridRule(layout))
			lines = append(lines, e.renderTotalRow(index, row, layout))
		}
	}

	if e.Kind == manifestCorrection && e.hasManifestDislocation() {
		if data, ok := dislocationFromManifest(e.Data); ok {
			lines = append(lines, "")
			lines = append(lines, ui.Section.Render("SEATING PLAN · preview"))
			lines = append(lines, dislocationGridLines(
				data,
				data.rowCount(),
				data.colCount(),
				-1, -1,
				false, false,
				0, 0,
				width,
			)...)
			lines = append(lines, ui.DimStyle.Render("enter on the dislocation row above to edit the plan"))
		}
	}

	lines = append(lines, e.Summary...)
	lines = append(lines, "")
	if e.Status != "" {
		style := ui.Success
		if e.StatusErr {
			style = ui.Error
		}
		lines = append(lines, style.Render(ui.Truncate(e.Status, width)))
	}
	if e.Editing {
		lines = append(lines, "")
		editLines, cursorLine := e.renderEditLines(width - 2)
		selected = len(lines) + cursorLine
		lines = append(lines, editLines...)
	}
	return lines, selected
}

func (e *ManifestEditor) selectedCell(rowIndex int) bool {
	return rowIndex == e.Row
}

// renderDislocationRow is the synthetic last row of the correction manifest
// editor. It opens the seating-plan editor, or offers to create one when the
// cohort has no plan yet.
func (e *ManifestEditor) renderDislocationRow(rowIndex, width int) string {
	marker := "  "
	if rowIndex == e.Row {
		marker = ui.Selected.Render("▌ ")
	}
	label := "add dislocation"
	value := "⏎ choose source"
	if data, ok := dislocationFromManifest(e.Data); ok {
		label = fmt.Sprintf("seating plan · %d×%d", data.rowCount(), data.colCount())
		absent := ""
		if len(data.Absent) > 0 {
			absent = fmt.Sprintf(" · %d absent", len(data.Absent))
		}
		value = "⏎ edit · d delete" + absent
	}
	labelCell := ui.DimStyle.Render(ui.PadRight(label, 28))
	if rowIndex == e.Row {
		labelCell = meSelectedStyle.Render(ui.PadRight(label, 28))
	}
	valueCell := ui.Success.Render(value)
	return marker + labelCell + ui.DimStyle.Render(" │ ") + valueCell
}

// renderTableTitle is the heading of the exercise block, with the active set
// on the right so per-set values are unambiguous.
func (e *ManifestEditor) renderTableTitle(width int) string {
	title := ui.Section.Render("CATEGORIES & EXERCISES")
	if set := e.activeSetName(); set != "" {
		return ui.Spread(title, ui.DimStyle.Render("active set · "+set), width)
	}
	return title
}

// renderFieldRows renders one property. Multiline values (comments) are shown
// across several indented lines, wrapping long lines instead of truncating
// them, so the whole comment is always visible.
func (e *ManifestEditor) renderFieldRows(rowIndex int, field meField, width int) []string {
	text, placeholder := e.fieldDisplay(field)
	labelWidth := 16
	valueWidth := max(8, width-2-labelWidth-3)

	var display []string
	if field.Multiline {
		for _, part := range strings.Split(text, "\n") {
			display = append(display, ui.WrapWords(part, valueWidth)...)
		}
		if len(display) == 0 {
			display = []string{""}
		}
	} else {
		display = []string{ui.Truncate(text, valueWidth)}
	}

	selected := e.selectedCell(rowIndex)
	markerText := "  "
	if selected {
		markerText = ui.Selected.Render("▌ ")
	}
	continuation := "  "

	lines := make([]string, 0, len(display))
	for index, part := range display {
		label := strings.Repeat(" ", labelWidth)
		if index == 0 {
			label = ui.PadRight(field.Label, labelWidth)
		}
		labelCell := ui.DimStyle.Render(label)
		if selected && e.Cell == 0 && index == 0 {
			labelCell = meSelectedStyle.Render(label)
		}

		valueCell := ui.Text.Render(part)
		if placeholder {
			valueCell = ui.DimStyle.Render(part)
		}
		if field.ReadOnly {
			valueCell = ui.DimStyle.Render(part)
		}
		if selected && e.Cell == 1 {
			valueCell = meSelectedStyle.Render(part)
		}

		marker := continuation
		if index == 0 {
			marker = markerText
		}
		lines = append(lines, marker+labelCell+ui.DimStyle.Render(" │ ")+valueCell)
	}
	return lines
}

// renderTableHeader is the column header of the exercise grid. Its │
// separators use the same dim style as the data rows.
func (e *ManifestEditor) renderTableHeader(layout meTableLayout) string {
	cells := []string{
		ui.Section.Render(ui.PadRight("ID", layout.idWidth)),
		ui.Section.Render(ui.PadRight("EXERCISE", layout.nameWidth)),
	}
	for index, set := range e.Sets {
		cells = append(cells, ui.Section.Render(mePadLeft(set, layout.pointWidths[index])))
	}
	if layout.showOptional {
		cells = append(cells,
			ui.Section.Render(mePadLeft("DIFF", layout.diffWidth)),
			ui.Section.Render(ui.PadRight("SETS", layout.setsWidth)),
			ui.Section.Render(ui.PadRight("FILE", layout.fileWidth)),
			ui.Section.Render(ui.PadRight("ANS", layout.answerWidth)),
		)
	}
	return "  " + strings.Join(cells, ui.DimStyle.Render(" │ "))
}

// renderGridRule draws the dim horizontal rule that frames the header and the
// TOTAL row. Every position where a │ separator of the data rows falls gets a
// ┼ junction, so the vertical lines cross it without gaps.
func (e *ManifestEditor) renderGridRule(layout meTableLayout) string {
	ruleWidth := max(3, layout.tableWidth())
	runes := make([]rune, ruleWidth)
	for index := range runes {
		if index < 2 {
			runes[index] = ' '
		} else {
			runes[index] = '─'
		}
	}
	for _, x := range layout.junctions() {
		if x >= 0 && x < len(runes) {
			runes[x] = '┼'
		}
	}
	return ui.DimStyle.Render(string(runes))
}

type meTableLayout struct {
	idWidth      int
	nameWidth    int
	pointWidths  []int
	diffWidth    int
	setsWidth    int
	fileWidth    int
	answerWidth  int
	tagWidth     int
	introWidth   int
	showOptional bool
}

// junctions returns the x positions (inside a rendered line) of the │ column
// separators, so horizontal rules can meet them with ┼ instead of leaving
// gaps.
func (l meTableLayout) junctions() []int {
	cols := []int{l.idWidth, l.nameWidth}
	cols = append(cols, l.pointWidths...)
	if l.showOptional {
		cols = append(cols, l.diffWidth, l.setsWidth, l.fileWidth, l.answerWidth)
	}
	positions := make([]int, 0, max(0, len(cols)-1))
	x := 2 // marker column
	for _, colWidth := range cols[:max(0, len(cols)-1)] {
		x += colWidth
		positions = append(positions, x+1) // the │ sits one cell into the separator
		x += 3                             // rest of the " │ " separator
	}
	return positions
}

// tableWidth is the visible width of one exercise row.
func (l meTableLayout) tableWidth() int {
	width := 2 + l.idWidth + 3 + l.nameWidth
	for _, pointWidth := range l.pointWidths {
		width += 3 + pointWidth
	}
	if l.showOptional {
		width += 3 + l.diffWidth + 3 + l.setsWidth + 3 + l.fileWidth + 3 + l.answerWidth
	}
	return width
}

func (e *ManifestEditor) tableLayout(width int) meTableLayout {
	layout := meTableLayout{
		idWidth: 3, nameWidth: 8, diffWidth: 4, setsWidth: 6,
		fileWidth: 6, answerWidth: 6, tagWidth: 8, introWidth: 6,
	}
	layout.showOptional = e.ShowOptional

	// Column widths come from the rendered content, so nothing is truncated
	// while it fits. Shrinking only happens when the terminal is too narrow.
	categories, _ := e.Data["categories"].([]any)
	for _, raw := range categories {
		category, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		layout.idWidth = max(layout.idWidth, meDisplayLen(category["id"]))
		layout.nameWidth = max(layout.nameWidth, meDisplayLen(category["title"]))
		layout.tagWidth = max(layout.tagWidth, meDisplayLen(category["tag"]))
		layout.introWidth = max(layout.introWidth, meDisplayLen(category["intro"]))
		layout.setsWidth = max(layout.setsWidth, len(strings.Join(meSetList(category["sets"]), ", ")))
		exercises, _ := category["exercises"].([]any)
		for _, item := range exercises {
			exercise, ok := item.(map[string]any)
			if !ok {
				continue
			}
			layout.idWidth = max(layout.idWidth, meDisplayLen(exercise["id"]))
			layout.nameWidth = max(layout.nameWidth, meDisplayLen(exercise["title"]))
			layout.fileWidth = max(layout.fileWidth, meDisplayLen(exercise["file"]))
			layout.answerWidth = max(layout.answerWidth, meDisplayLen(exercise["answer-file"]))
			layout.setsWidth = max(layout.setsWidth, len(strings.Join(meSetList(exercise["sets"]), ", ")))
		}
	}
	layout.pointWidths = make([]int, len(e.Sets))
	for index, set := range e.Sets {
		pointWidth := max(5, len(set), 7)
		if sum, expected, ok, _ := e.setTotal(set); ok {
			if expected != nil {
				pointWidth = max(pointWidth, len(meNumberText(sum))+1+len(meNumberText(*expected)))
			} else {
				pointWidth = max(pointWidth, len(meNumberText(sum)))
			}
		}
		layout.pointWidths[index] = min(12, pointWidth)
	}

	// Shrink in priority order: the flexible text columns first, then the
	// optional columns, and only as a last resort the points columns.
	fits := func() bool { return layout.tableWidth() <= width }
	for !fits() && layout.nameWidth > 12 {
		layout.nameWidth--
	}
	for !fits() && layout.fileWidth > 10 {
		layout.fileWidth--
	}
	for !fits() && layout.answerWidth > 8 {
		layout.answerWidth--
	}
	for !fits() && layout.setsWidth > 8 {
		layout.setsWidth--
	}
	if !fits() && layout.showOptional {
		layout.showOptional = false
	}
	for !fits() && layout.nameWidth > 6 {
		layout.nameWidth--
	}
	if !fits() {
		for index := range layout.pointWidths {
			for !fits() && layout.pointWidths[index] > 3 {
				layout.pointWidths[index]--
			}
			if fits() {
				break
			}
		}
	}
	return layout
}

// renderCategoryBanner draws a section as a full-width banner instead of a
// grid row: "▸ D · Domanda — Teoria ──────". The individual fields stay
// editable: the selected field is highlighted inside the banner.
func (e *ManifestEditor) renderCategoryBanner(rowIndex int, row meRow, layout meTableLayout) string {
	category := e.categoryMap(row.Cat)
	if category == nil {
		return ""
	}
	selected := e.selectedCell(rowIndex)

	markerText := ui.Section.Render("▸ ")
	if selected {
		markerText = ui.Selected.Render("▌ ")
	}

	idText, _ := e.cellDisplay(row, 0)
	tagText, _ := e.cellDisplay(row, 1)
	titleText, _ := e.cellDisplay(row, 2)
	idText = ui.Truncate(idText, layout.idWidth)
	tagText = ui.Truncate(tagText, layout.tagWidth)
	titleText = ui.Truncate(titleText, layout.nameWidth)

	segment := func(cell int, text string) string {
		if selected && e.Cell == cell {
			return meSelectedStyle.Render(text)
		}
		return ui.Section.Render(text)
	}

	line := markerText + segment(0, idText) +
		ui.DimStyle.Render(" · ") + segment(1, tagText) +
		ui.DimStyle.Render(" — ") + segment(2, titleText)
	visible := 2 + len([]rune(idText)) + 3 + len([]rune(tagText)) + 3 + len([]rune(titleText))

	if e.ShowOptional {
		introText, _ := e.cellDisplay(row, 3)
		setsText, _ := e.cellDisplay(row, 4)
		introText = ui.Truncate(introText, layout.introWidth)
		setsText = ui.Truncate(setsText, layout.setsWidth)
		line += ui.DimStyle.Render(" · intro ") + segment(3, introText)
		visible += 3 + len("intro ") + len([]rune(introText))
		line += ui.DimStyle.Render(" · sets ") + segment(4, setsText)
		visible += 3 + len("sets ") + len([]rune(setsText))
	}

	// The rule fill closes the banner up to the table edge, crossing the
	// column separators with ┼ junctions so the vertical lines stay unbroken.
	if room := layout.tableWidth() - visible - 1; room > 0 {
		fill := make([]rune, room)
		for index := range fill {
			fill[index] = '─'
		}
		for _, x := range layout.junctions() {
			relative := x - visible - 1
			if relative >= 0 && relative < len(fill) {
				fill[relative] = '┼'
			}
		}
		line += ui.DimStyle.Render(" " + string(fill))
	}
	return line
}

// pointsCellText renders one points cell: the value, a dim dash when the
// exercise is not part of the set, or a red marker when it belongs to the
// set but has no points value.
func (e *ManifestEditor) pointsCellText(cat, ex int, set string) (string, int) {
	if !meContains(e.exerciseSets(cat, ex), set) {
		return "–", mePointsExcluded
	}
	exercise := e.exerciseMap(cat, ex)
	if exercise == nil {
		return "–", mePointsExcluded
	}
	raw := exercise["points"]
	if mapping, isMap := raw.(map[string]any); isMap {
		value, ok := mapping[set]
		if !ok || value == nil {
			return "∅", mePointsMissing
		}
		return meNumberText(value), mePointsValue
	}
	if raw == nil {
		return "∅", mePointsMissing
	}
	return meNumberText(raw), mePointsValue
}

func (e *ManifestEditor) renderPointCells(row meRow, layout meTableLayout, selected bool) []string {
	cells := make([]string, 0, len(e.Sets))
	for index, set := range e.Sets {
		text, kind := e.pointsCellText(row.Cat, row.Ex, set)
		cell := mePadLeft(ui.Truncate(text, layout.pointWidths[index]), layout.pointWidths[index])
		if selected && e.Cell == 2+index {
			cells = append(cells, meSelectedStyle.Render(cell))
			continue
		}
		switch kind {
		case mePointsExcluded:
			cells = append(cells, ui.DimStyle.Render(cell))
		case mePointsMissing:
			cells = append(cells, ui.Error.Render(cell))
		default:
			cells = append(cells, ui.Text.Render(cell))
		}
	}
	return cells
}

func (e *ManifestEditor) renderExerciseRow(rowIndex int, row meRow, layout meTableLayout) string {
	exercise := e.exerciseMap(row.Cat, row.Ex)
	if exercise == nil {
		return ""
	}
	selected := e.selectedCell(rowIndex)
	markerText := "  "
	if selected {
		markerText = ui.Selected.Render("▌ ")
	}

	idCell := ui.PadRight(ui.Truncate(meFormatValue(meText, exercise["id"]), layout.idWidth), layout.idWidth)
	titleCell := ui.PadRight(ui.Truncate(meFormatValue(meText, exercise["title"]), layout.nameWidth), layout.nameWidth)
	if selected && e.Cell == 0 {
		idCell = meSelectedStyle.Render(idCell)
	} else {
		idCell = ui.Text.Render(idCell)
	}
	if selected && e.Cell == 1 {
		titleCell = meSelectedStyle.Render(titleCell)
	} else {
		titleCell = ui.Text.Render(titleCell)
	}

	cells := []string{idCell, titleCell}
	cells = append(cells, e.renderPointCells(row, layout, selected)...)
	if layout.showOptional {
		cells = append(cells, e.renderExerciseOptionalCells(row, layout, selected)...)
	}
	return markerText + strings.Join(cells, ui.DimStyle.Render(" │ "))
}

func (e *ManifestEditor) renderExerciseOptionalCells(row meRow, layout meTableLayout, selected bool) []string {
	exercise := e.exerciseMap(row.Cat, row.Ex)
	if exercise == nil {
		return nil
	}
	difficulty, _ := e.cellDisplay(row, 2+len(e.Sets))
	sets, _ := e.cellDisplay(row, 3+len(e.Sets))
	file := meFormatValue(meText, exercise["file"])
	answer := meFormatValue(meText, exercise["answer-file"])

	specs := []struct {
		text      string
		width     int
		right     bool
		cellIndex int
	}{
		{ui.Truncate(difficulty, layout.diffWidth), layout.diffWidth, true, 2 + len(e.Sets)},
		{ui.Truncate(sets, layout.setsWidth), layout.setsWidth, false, 3 + len(e.Sets)},
		{ui.Truncate(file, layout.fileWidth), layout.fileWidth, false, 4 + len(e.Sets)},
		{ui.Truncate(answer, layout.answerWidth), layout.answerWidth, false, 5 + len(e.Sets)},
	}

	cells := make([]string, 0, len(specs))
	for _, spec := range specs {
		cell := ui.PadRight(spec.text, spec.width)
		if spec.right {
			cell = mePadLeft(spec.text, spec.width)
		}
		if selected && e.Cell == spec.cellIndex {
			cell = meSelectedStyle.Render(cell)
		} else {
			cell = ui.Text.Render(cell)
		}
		cells = append(cells, cell)
	}
	return cells
}

func (e *ManifestEditor) renderTotalRow(rowIndex int, row meRow, layout meTableLayout) string {
	selected := e.selectedCell(rowIndex)
	markerText := "  "
	if selected {
		markerText = ui.Selected.Render("▌ ")
	}

	span := layout.idWidth + 3 + layout.nameWidth
	label := mePadLeft("TOTAL", span)
	if selected && e.Cell == 0 {
		label = meSelectedStyle.Render(label)
	} else {
		label = ui.Section.Render(label)
	}

	cells := []string{label}
	for index, set := range e.Sets {
		sum, expected, ok, mismatch := e.setTotal(set)
		text := "—"
		if ok {
			if expected != nil {
				text = meNumberText(sum) + "/" + meNumberText(*expected)
			} else {
				text = meNumberText(sum)
			}
		}
		cell := mePadLeft(ui.Truncate(text, layout.pointWidths[index]), layout.pointWidths[index])
		if selected && e.Cell == index+1 {
			cells = append(cells, meSelectedStyle.Render(cell))
			continue
		}
		style := ui.Text
		if mismatch {
			style = ui.Error
		} else if ok {
			style = ui.Success
		}
		cells = append(cells, style.Render(cell))
	}
	return markerText + strings.Join(cells, ui.DimStyle.Render(" │ "))
}

func (e *ManifestEditor) renderPopupLines(width int) ([]string, int) {
	lines := []string{
		ui.Section.Render("Per-set values · " + e.popupLabel()),
		ui.DimStyle.Render("j/k move · i/enter edit · esc back"),
		"",
	}
	selected := 0
	labelWidth := 10
	for _, set := range e.Sets {
		labelWidth = max(labelWidth, len(set))
	}
	if len(e.Sets) > 0 {
		lines = append(lines,
			"  "+ui.DimStyle.Render(ui.PadRight("SET", labelWidth)+"  VALUE"),
			"  "+ui.DimStyle.Render(strings.Repeat("─", labelWidth+2)+"┬"+strings.Repeat("─", 6)),
		)
	}
	for index, set := range e.Sets {
		value, ok := e.perSetValue(e.PopupTarget, set)
		if !ok {
			value = "—"
		}
		label := ui.PadRight(set, labelWidth)
		valueCell := value
		line := "  " + label + "  " + valueCell
		if index == e.PopupRow {
			selected = len(lines)
			line = meSelectedStyle.Render("▌ " + label + "  " + valueCell)
		} else {
			line = ui.Text.Render("  "+label) + "  " + ui.Text.Render(valueCell)
		}
		lines = append(lines, line)
	}
	if len(e.Sets) == 0 {
		lines = append(lines, ui.DimStyle.Render("No sets"))
	}
	if e.Editing {
		lines = append(lines, "")
		editLines, cursorLine := e.renderEditLines(width - 2)
		selected = len(lines) + cursorLine
		lines = append(lines, editLines...)
	}
	if e.Status != "" {
		style := ui.Success
		if e.StatusErr {
			style = ui.Error
		}
		lines = append(lines, style.Render(ui.Truncate(e.Status, width)))
	}
	return lines, selected
}

var meSelectedStyle = lipgloss.NewStyle().
	Background(ui.SelBg).
	Foreground(ui.Accent).
	Bold(true)
