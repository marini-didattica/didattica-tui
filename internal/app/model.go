package app

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/runner"
)

type Mode int

const (
	ModeCorrections Mode = iota
	ModeTests
	ModeGrades
	ModeSingleGrades
	ModeExtras
)

type Focus int

const (
	FocusLeft Focus = iota
	FocusRight
)

type Model struct {
	cfg    config.Config
	root   string
	runner *runner.Runner

	state        materiale.State
	loaded       bool
	loadErr      error
	preparing    bool
	preparingKey string

	width  int
	height int

	mode  Mode
	focus Focus

	leftCursor  int
	rightCursor int

	pendingG bool

	lastWheelAt  time.Time
	lastWheelDir int

	status    string
	statusErr bool

	overlay  *Overlay
	picker   *Picker
	finder   *Finder
	input    *InputState
	manifest *ManifestEditor
	// manifestStash remembers the open manifest editor per pane, so an
	// overlay hidden by a pane switch comes back when the pane is reopened.
	manifestStash map[Mode]*ManifestEditor
	// manifestBack and manifestForward remember the editor chain opened with
	// m/t inside the overlay, so ctrl+o and ctrl+i navigate across manifests.
	manifestBack    []*ManifestEditor
	manifestForward []*ManifestEditor
	// fieldClipboard is the value yanked with y in the manifest editor.
	fieldClipboard string
	clipboardSet   bool
	// pendingDelete is the target the delete confirmation popup refers to.
	pendingDelete *deleteTarget
	// undoStack remembers the deletions performed in this session, most
	// recent last, for u.
	undoStack []undoOp

	correctionSort sortState
	testSort       sortState
	singleSort     sortState

	gradesClass     int
	gradesRow       int
	gradesMonth     int
	gradesCard      int
	gradesPanelOpen bool
	gradesShowEmpty bool
	gradesLegend    bool

	extrasFeature int
	extrasClass   int
	extrasRandom  extrasRandomState
	extrasRun     int

	hover hoverState

	historyBack    []location
	historyForward []location
}

type Overlay struct {
	Title    string
	Lines    []string
	Offset   int
	EditPath string
	// Compact keeps the box just big enough for its lines (delete
	// confirmations) instead of the standard large modal.
	Compact bool
}

type PickerKind int

const (
	PickerCompileTest PickerKind = iota
	PickerSort
	PickerSingleGradeFile
	PickerSingleGradeClass
	PickerSingleGradeStudent
	PickerCorrectionClass
	PickerDelete
)

type PickerItem struct {
	Label       string
	Set         string
	Source      string
	Sort        SortMode
	Path        string
	Class       string
	StudentKey  string
	StudentName string
	IsNew       bool
}

type Picker struct {
	Title      string
	Kind       PickerKind
	Items      []PickerItem
	Cursor     int
	Target     Focus
	TestName   string
	OpenEditor bool
	// AllItems is the unfiltered list, kept while a `/` search filters Items.
	AllItems  []PickerItem
	Query     string
	Searching bool
}

type InputKind int

const (
	InputAnnotation InputKind = iota
	InputGradeOverride
	InputIndividualGrade
	InputNewSingleGradeFile
	InputNewCorrectionFolder
)

type InputState struct {
	Kind  InputKind
	Event gradeEvent
	Value string
	Label string

	NewClass       string
	NewStudentKey  string
	NewStudentName string
	NewOpenEntry   bool
}

type stateLoadedMsg struct {
	state   materiale.State
	err     error
	initial bool
}

type preparedKind int

const (
	prepareKindCorrection preparedKind = iota
	prepareKindStats
	prepareKindTest
)

type preparedMsg struct {
	kind       preparedKind
	label      string
	editPath   string
	pdf        string
	openEditor bool
	err        error
}

type editorDoneMsg struct {
	path string
	err  error
}

// externalFieldEditedMsg is delivered after an external editor closes on a
// multiline field value.
type externalFieldEditedMsg struct {
	path   string
	target meTarget
	err    error
}

type actionDoneMsg struct {
	label string
	err   error
}

// New creates the initial model. State is loaded asynchronously.
func New(cfg config.Config, root string, r *runner.Runner) Model {
	return Model{
		cfg:             cfg,
		root:            root,
		runner:          r,
		mode:            ModeCorrections,
		focus:           FocusLeft,
		status:          "loading…",
		gradesPanelOpen: true,
		gradesShowEmpty: true,
	}
}

func (m Model) Init() tea.Cmd {
	// Query the background asynchronously so the palette can adapt without
	// blocking the first render (see ui.init).
	return tea.Batch(m.loadCmd(true), tea.RequestBackgroundColor)
}

func (m Model) loadCmd(initial bool) tea.Cmd {
	return func() tea.Msg {
		state, err := materiale.Load(m.root, m.cfg.Bun, m.cfg.Typst)
		return stateLoadedMsg{state: state, err: err, initial: initial}
	}
}

func (m Model) reloadCmd() tea.Cmd {
	return m.loadCmd(false)
}

type selection struct {
	mode          Mode
	cohortClass   string
	cohortName    string
	testName      string
	studentSlug   string
	studentCohort string
	singleIndex   int
}

func (m Model) currentSelection() selection {
	sel := selection{mode: m.mode}
	switch m.mode {
	case ModeCorrections:
		if cohort := m.selectedCohort(); cohort != nil {
			sel.cohortClass = cohort.Class
			sel.cohortName = cohort.Name
			if student := m.selectedStudent(); student != nil {
				sel.studentSlug = student.Slug
				sel.studentCohort = student.Cohort
			}
		}
	case ModeTests:
		if test := m.selectedTest(); test != nil {
			sel.testName = test.Name
			if attempt := m.selectedAttempt(); attempt != nil {
				sel.studentSlug = attempt.Slug
				sel.studentCohort = attempt.Cohort
			}
		}
	case ModeGrades:
		if class, ok := m.selectedGradeClass(); ok {
			sel.cohortClass = class.Name
			if student, ok := m.selectedGradeStudent(); ok {
				sel.studentSlug = student.Slug
			}
			if event, ok := m.selectedGradeEvent(); ok {
				sel.testName = event.TestName
				sel.studentCohort = event.Cohort
				sel.cohortName = event.Cohort
			}
		}
	case ModeSingleGrades:
		if cohort := m.selectedSingleGradeCohort(); cohort != nil {
			sel.cohortClass = cohort.Class
			sel.cohortName = cohort.Name
			if entry, ok := m.selectedSingleGradeEntry(); ok {
				sel.studentSlug = entry.StudentKey
				sel.singleIndex = entry.Index
			}
		}
	}
	return sel
}

type location struct {
	selection selection
	focus     Focus
}

func (m Model) currentLocation() location {
	return location{selection: m.currentSelection(), focus: m.focus}
}

func sameLocation(a, b location) bool {
	return a.focus == b.focus && a.selection == b.selection
}

func (m *Model) pushHistory() {
	current := m.currentLocation()
	if len(m.historyBack) > 0 && sameLocation(m.historyBack[len(m.historyBack)-1], current) {
		m.historyForward = nil
		return
	}
	m.historyBack = append(m.historyBack, current)
	m.historyForward = nil
}

func (m *Model) applyLocation(loc location) {
	m.restoreSelection(loc.selection)
	m.focus = loc.focus
	m.clampCursors()
}

func (m *Model) goBackLocation() bool {
	if len(m.historyBack) == 0 {
		return false
	}
	loc := m.historyBack[len(m.historyBack)-1]
	m.historyBack = m.historyBack[:len(m.historyBack)-1]
	m.historyForward = append(m.historyForward, m.currentLocation())
	m.applyLocation(loc)
	return true
}

func (m *Model) goForwardLocation() bool {
	if len(m.historyForward) == 0 {
		return false
	}
	loc := m.historyForward[len(m.historyForward)-1]
	m.historyForward = m.historyForward[:len(m.historyForward)-1]
	m.historyBack = append(m.historyBack, m.currentLocation())
	m.applyLocation(loc)
	return true
}

// setMode switches the active pane and moves the open manifest overlay with
// it: the overlay is hidden in the pane being left (remembered there) and
// restored in the pane being entered, so it is never shown in a pane it does
// not belong to.
func (m *Model) setMode(next Mode) {
	if m.mode != next {
		if m.manifest != nil {
			if m.manifestStash == nil {
				m.manifestStash = make(map[Mode]*ManifestEditor)
			}
			m.manifestStash[m.mode] = m.manifest
			m.manifest = nil
			m.manifestBack = nil
			m.manifestForward = nil
		}
		if stashed, ok := m.manifestStash[next]; ok && m.manifest == nil {
			m.manifest = stashed
		}
	}
	m.mode = next
}

func (m *Model) restoreSelection(sel selection) {
	if sel.mode == ModeGrades {
		m.restoreGradeSelection(sel)
		return
	}
	if sel.mode == ModeTests {
		m.setMode(ModeTests)
		if index := m.testIndex(sel.testName); index >= 0 {
			m.leftCursor = index
		}
		m.clampCursors()
		if attemptIndex := m.attemptIndex(sel.studentSlug, sel.studentCohort); attemptIndex >= 0 {
			m.rightCursor = attemptIndex
		}
		return
	}
	if sel.mode == ModeSingleGrades {
		m.setMode(ModeSingleGrades)
		if index := m.singleGradeIndex(sel.cohortClass, sel.cohortName); index >= 0 {
			m.leftCursor = index
		}
		m.clampCursors()
		if index := m.singleGradeEntryPosition(sel.studentSlug, sel.singleIndex); index >= 0 {
			m.rightCursor = index
		}
		return
	}
	if sel.mode == ModeExtras {
		m.setMode(ModeExtras)
		m.clampExtras()
		return
	}

	m.setMode(ModeCorrections)
	if index := m.cohortIndex(sel.cohortClass, sel.cohortName); index >= 0 {
		m.leftCursor = index
	}
	m.clampCursors()
	if studentIndex := m.studentIndex(sel.studentSlug, sel.studentCohort); studentIndex >= 0 {
		m.rightCursor = studentIndex
	}
}

func (m Model) cohortIndex(class, name string) int {
	for position, index := range m.cohortOrder() {
		cohort := m.state.Cohorts[index]
		if cohort.Class == class && cohort.Name == name {
			return position
		}
	}
	return -1
}

func (m Model) testIndex(name string) int {
	for position, index := range m.testOrder() {
		if m.state.Tests[index].Name == name {
			return position
		}
	}
	return -1
}

func (m Model) studentIndex(slug, cohort string) int {
	selected := m.selectedCohort()
	if selected == nil {
		return -1
	}
	for position, index := range m.studentOrder() {
		student := selected.Students[index]
		if student.Slug == slug && student.Cohort == cohort {
			return position
		}
	}
	return -1
}

func (m Model) attemptIndex(slug, cohort string) int {
	selected := m.selectedTest()
	if selected == nil {
		return -1
	}
	for position, index := range m.attemptOrder() {
		attempt := selected.Attempts[index]
		if attempt.Slug == slug && attempt.Cohort == cohort {
			return position
		}
	}
	return -1
}

func (m Model) testByName(name string) *materiale.Test {
	for index := range m.state.Tests {
		if m.state.Tests[index].Name == name {
			return &m.state.Tests[index]
		}
	}
	return nil
}

func (m Model) testByDescriptorPath(path string) *materiale.Test {
	for index := range m.state.Tests {
		if m.state.Tests[index].DescriptorPath == path {
			return &m.state.Tests[index]
		}
	}
	return nil
}

func (m Model) cohortAt(position int) *materiale.Cohort {
	order := m.cohortOrder()
	if position < 0 || position >= len(order) {
		return nil
	}
	return &m.state.Cohorts[order[position]]
}

func (m Model) testAt(position int) *materiale.Test {
	order := m.testOrder()
	if position < 0 || position >= len(order) {
		return nil
	}
	return &m.state.Tests[order[position]]
}

func (m Model) studentAt(position int) *materiale.Student {
	cohort := m.selectedCohort()
	if cohort == nil {
		return nil
	}
	order := m.studentOrder()
	if position < 0 || position >= len(order) {
		return nil
	}
	return &cohort.Students[order[position]]
}

func (m Model) attemptAt(position int) *materiale.Attempt {
	test := m.selectedTest()
	if test == nil {
		return nil
	}
	order := m.attemptOrder()
	if position < 0 || position >= len(order) {
		return nil
	}
	return &test.Attempts[order[position]]
}

func (m Model) selectedCohort() *materiale.Cohort {
	if m.mode != ModeCorrections {
		return nil
	}
	return m.cohortAt(m.leftCursor)
}

func (m Model) selectedTest() *materiale.Test {
	if m.mode != ModeTests {
		return nil
	}
	return m.testAt(m.leftCursor)
}

func (m Model) selectedStudent() *materiale.Student {
	return m.studentAt(m.rightCursor)
}

func (m Model) selectedAttempt() *materiale.Attempt {
	return m.attemptAt(m.rightCursor)
}

func (m Model) leftCount() int {
	switch m.mode {
	case ModeTests:
		return len(m.state.Tests)
	case ModeSingleGrades:
		return len(m.singleGradeOrder())
	default:
		return len(m.state.Cohorts)
	}
}

func (m Model) rightCount() int {
	switch m.mode {
	case ModeTests:
		return len(m.attemptOrder())
	case ModeSingleGrades:
		return len(m.singleGradeEntries())
	default:
		return len(m.studentOrder())
	}
}

func (m *Model) clampCursors() {
	if m.leftCursor < 0 {
		m.leftCursor = 0
	}
	if m.leftCursor >= m.leftCount() {
		m.leftCursor = m.leftCount() - 1
	}
	if m.leftCursor < 0 {
		m.leftCursor = 0
	}

	if m.rightCursor < 0 {
		m.rightCursor = 0
	}
	if m.rightCursor >= m.rightCount() {
		m.rightCursor = m.rightCount() - 1
	}
	if m.rightCursor < 0 {
		m.rightCursor = 0
	}
}

func (m *Model) moveLeft(delta int) {
	next := m.leftCursor + delta
	if next < 0 {
		next = 0
	}
	if next >= m.leftCount() {
		next = m.leftCount() - 1
	}
	if next < 0 {
		next = 0
	}
	if next != m.leftCursor {
		m.leftCursor = next
		m.rightCursor = 0
	}
}

// leftOrder is the cohort order shown in the left pane of the current mode.
func (m Model) leftOrder() []int {
	if m.mode == ModeSingleGrades {
		return m.singleGradeOrder()
	}
	return m.cohortOrder()
}

// moveLeftClass jumps the left cursor to the first entry of the previous or
// next class, the same way the class headers group the list.
func (m *Model) moveLeftClass(delta int) {
	order := m.leftOrder()
	if len(order) == 0 {
		return
	}
	current := m.leftCursor
	if current < 0 {
		current = 0
	}
	if current >= len(order) {
		current = len(order) - 1
	}
	class := m.state.Cohorts[order[current]].Class

	target := -1
	if delta < 0 {
		for position := current - 1; position >= 0; position-- {
			if m.state.Cohorts[order[position]].Class != class {
				target = position
				break
			}
		}
		if target >= 0 {
			previous := m.state.Cohorts[order[target]].Class
			for target > 0 && m.state.Cohorts[order[target-1]].Class == previous {
				target--
			}
		}
	} else {
		for position := current + 1; position < len(order); position++ {
			if m.state.Cohorts[order[position]].Class != class {
				target = position
				break
			}
		}
	}
	if target < 0 {
		return
	}
	m.leftCursor = target
	m.rightCursor = 0
	m.clampCursors()
}

func (m *Model) moveRight(delta int) {
	next := m.rightCursor + delta
	if next < 0 {
		next = 0
	}
	if next >= m.rightCount() {
		next = m.rightCount() - 1
	}
	if next < 0 {
		next = 0
	}
	m.rightCursor = next
}

func (m *Model) setStatus(message string, isErr bool) {
	m.status = message
	m.statusErr = isErr
}

func valueString(value any) string {
	switch typed := value.(type) {
	case nil:
		return "∅"
	case string:
		if typed == "" {
			return "∅"
		}
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(typed)
	}
}

func formatPoints(value *float64) string {
	if value == nil {
		return "—"
	}
	text := fmt.Sprintf("%.2f", *value)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	return text
}

func formatGrade(value *float64) string {
	if value == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f", *value)
}

func pointerString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// resolvePublishState keeps older snapshots (boolean only) working while the
// backend exposes the full on/off/grade-only state.
func resolvePublishState(state string, published bool) string {
	if state != "" {
		return state
	}
	if published {
		return "on"
	}
	return "off"
}
