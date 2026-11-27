package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/runner"
)

type Mode int

const (
	ModeCorrections Mode = iota
	ModeTests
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

	state   materiale.State
	loaded  bool
	loadErr error

	width  int
	height int

	mode  Mode
	focus Focus

	leftCursor  int
	rightCursor int

	pendingG bool

	status    string
	statusErr bool

	overlay *Overlay
	picker  *Picker
}

type Overlay struct {
	Title    string
	Lines    []string
	Offset   int
	EditPath string
}

type PickerKind int

const (
	PickerCompileTest PickerKind = iota
)

type PickerItem struct {
	Label  string
	Set    string
	Source string
}

type Picker struct {
	Title  string
	Kind   PickerKind
	Items  []PickerItem
	Cursor int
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
	kind     preparedKind
	label    string
	editPath string
	pdf      string
	err      error
}

type editorDoneMsg struct {
	err error
}

type actionDoneMsg struct {
	label string
	err   error
}

// New creates the initial model. State is loaded asynchronously.
func New(cfg config.Config, root string, r *runner.Runner) Model {
	return Model{
		cfg:    cfg,
		root:   root,
		runner: r,
		mode:   ModeCorrections,
		focus:  FocusLeft,
		status: "loading…",
	}
}

func (m Model) Init() tea.Cmd {
	return m.loadCmd(true)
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
	}
	return sel
}

func (m *Model) restoreSelection(sel selection) {
	if sel.mode == ModeTests {
		m.mode = ModeTests
		if index := m.testIndex(sel.testName); index >= 0 {
			m.leftCursor = index
		}
		m.clampCursors()
		if attemptIndex := m.attemptIndex(sel.studentSlug, sel.studentCohort); attemptIndex >= 0 {
			m.rightCursor = attemptIndex
		}
		return
	}

	m.mode = ModeCorrections
	if index := m.cohortIndex(sel.cohortClass, sel.cohortName); index >= 0 {
		m.leftCursor = index
	}
	m.clampCursors()
	if studentIndex := m.studentIndex(sel.studentSlug, sel.studentCohort); studentIndex >= 0 {
		m.rightCursor = studentIndex
	}
}

func (m Model) cohortIndex(class, name string) int {
	for index, cohort := range m.state.Cohorts {
		if cohort.Class == class && cohort.Name == name {
			return index
		}
	}
	return -1
}

func (m Model) testIndex(name string) int {
	for index, test := range m.state.Tests {
		if test.Name == name {
			return index
		}
	}
	return -1
}

func (m Model) studentIndex(slug, cohort string) int {
	selected := m.selectedCohort()
	if selected == nil {
		return -1
	}
	for index, student := range selected.Students {
		if student.Slug == slug && student.Cohort == cohort {
			return index
		}
	}
	return -1
}

func (m Model) attemptIndex(slug, cohort string) int {
	selected := m.selectedTest()
	if selected == nil {
		return -1
	}
	for index, attempt := range selected.Attempts {
		if attempt.Slug == slug && attempt.Cohort == cohort {
			return index
		}
	}
	return -1
}

func (m Model) selectedCohort() *materiale.Cohort {
	if m.mode != ModeCorrections || m.leftCursor < 0 || m.leftCursor >= len(m.state.Cohorts) {
		return nil
	}
	return &m.state.Cohorts[m.leftCursor]
}

func (m Model) selectedTest() *materiale.Test {
	if m.mode != ModeTests || m.leftCursor < 0 || m.leftCursor >= len(m.state.Tests) {
		return nil
	}
	return &m.state.Tests[m.leftCursor]
}

func (m Model) selectedStudent() *materiale.Student {
	cohort := m.selectedCohort()
	if cohort == nil || m.rightCursor < 0 || m.rightCursor >= len(cohort.Students) {
		return nil
	}
	return &cohort.Students[m.rightCursor]
}

func (m Model) selectedAttempt() *materiale.Attempt {
	test := m.selectedTest()
	if test == nil || m.rightCursor < 0 || m.rightCursor >= len(test.Attempts) {
		return nil
	}
	return &test.Attempts[m.rightCursor]
}

func (m Model) leftCount() int {
	switch m.mode {
	case ModeTests:
		return len(m.state.Tests)
	default:
		return len(m.state.Cohorts)
	}
}

func (m Model) rightCount() int {
	switch m.mode {
	case ModeTests:
		if test := m.selectedTest(); test != nil {
			return len(test.Attempts)
		}
	default:
		if cohort := m.selectedCohort(); cohort != nil {
			return len(cohort.Students)
		}
	}
	return 0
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
