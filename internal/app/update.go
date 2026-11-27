package app

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"didattica-tui/internal/runner"
	"didattica-tui/internal/ui"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = typed.Width
		m.height = typed.Height
		m.clampCursors()
		return m, nil

	case stateLoadedMsg:
		return m.handleStateLoaded(typed)

	case preparedMsg:
		return m.handlePrepared(typed)

	case editorDoneMsg:
		if typed.err != nil {
			m.setStatus("editor: "+typed.err.Error(), true)
		} else {
			m.setStatus("editor closed", false)
		}
		if m.cfg.RefreshAfterEditor {
			m.setStatus("reloading…", false)
			return m, m.reloadCmd()
		}
		return m, nil

	case actionDoneMsg:
		if typed.err != nil {
			m.setStatus(typed.label+": "+typed.err.Error(), true)
		} else {
			m.setStatus(typed.label+" started", false)
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(typed)
	}

	return m, nil
}

func (m Model) handleStateLoaded(msg stateLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.loadErr = msg.err
		m.setStatus("reload failed: "+msg.err.Error(), true)
		if !m.loaded || msg.initial {
			m.overlay = m.errorOverlay("Snapshot error", msg.err.Error(), "")
		}
		return m, nil
	}

	previous := m.currentSelection()
	m.state = msg.state
	m.loaded = true
	m.loadErr = nil
	m.restoreSelection(previous)
	m.clampCursors()
	m.setStatus(
		fmt.Sprintf("loaded %d cohorts · %d tests", len(m.state.Cohorts), len(m.state.Tests)),
		false,
	)
	return m, nil
}

func (m Model) handlePrepared(msg preparedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.setStatus(msg.label+": failed", true)
		m.overlay = m.errorOverlay("Typst error", msg.err.Error(), msg.editPath)
		return m, nil
	}

	m.setStatus(msg.label+" · watching", false)

	if msg.kind == prepareKindCorrection && msg.editPath != "" {
		cmd := m.runner.EditorCommand(msg.editPath)
		m.setStatus(msg.label+" · opening editor", false)
		return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
			return editorDoneMsg{err: err}
		})
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.overlay != nil {
		return m.handleOverlayKey(key)
	}
	if m.picker != nil {
		return m.handlePickerKey(key)
	}

	if m.pendingG {
		m.pendingG = false
		switch key {
		case "t":
			return m.goShell()
		case "x":
			return m.goExplorer()
		case "g":
			m.leftCursor = 0
			m.rightCursor = 0
			m.setStatus("top", false)
			return m, nil
		case "esc":
			m.setStatus("", false)
			return m, nil
		}
	}

	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "?":
		m.overlay = m.helpOverlay()
		return m, nil
	case "tab":
		if m.focus == FocusLeft {
			m.focus = FocusRight
		} else {
			m.focus = FocusLeft
		}
		return m, nil
	case "shift+tab":
		if m.focus == FocusLeft {
			m.focus = FocusRight
		} else {
			m.focus = FocusLeft
		}
		return m, nil
	case "1":
		m.mode = ModeCorrections
		m.focus = FocusLeft
		m.leftCursor = 0
		m.rightCursor = 0
		m.clampCursors()
		m.setStatus("corrections", false)
		return m, nil
	case "2":
		m.mode = ModeTests
		m.focus = FocusLeft
		m.leftCursor = 0
		m.rightCursor = 0
		m.clampCursors()
		m.setStatus("tests", false)
		return m, nil
	case "r":
		m.setStatus("reloading…", false)
		return m, m.reloadCmd()
	case "g":
		m.pendingG = true
		m.setStatus("g…  t shell · x files · g top · esc cancel", false)
		return m, nil
	case "esc":
		m.pendingG = false
		m.setStatus("", false)
		return m, nil
	}

	switch key {
	case "up", "k":
		if m.focus == FocusLeft {
			m.moveLeft(-1)
		} else {
			m.moveRight(-1)
		}
		return m, nil
	case "down", "j":
		if m.focus == FocusLeft {
			m.moveLeft(1)
		} else {
			m.moveRight(1)
		}
		return m, nil
	case "pgup", "ctrl+u":
		if m.focus == FocusLeft {
			m.moveLeft(-6)
		} else {
			m.moveRight(-6)
		}
		return m, nil
	case "pgdown", "ctrl+d":
		if m.focus == FocusLeft {
			m.moveLeft(6)
		} else {
			m.moveRight(6)
		}
		return m, nil
	case "home":
		if m.focus == FocusLeft {
			m.leftCursor = 0
			m.rightCursor = 0
		} else {
			m.rightCursor = 0
		}
		return m, nil
	case "end", "G":
		if m.focus == FocusLeft {
			m.leftCursor = m.leftCount() - 1
			m.rightCursor = 0
		} else {
			m.rightCursor = m.rightCount() - 1
		}
		m.clampCursors()
		return m, nil
	case "enter":
		if m.focus == FocusLeft {
			if m.rightCount() == 0 {
				m.setStatus("no students in the right pane", false)
				return m, nil
			}
			m.focus = FocusRight
			return m, nil
		}
		return m.openCorrection()
	}

	switch m.mode {
	case ModeCorrections:
		return m.handleCorrectionsKey(key)
	case ModeTests:
		return m.handleTestsKey(key)
	}

	return m, nil
}

func (m Model) handleCorrectionsKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "s":
		return m.openStats()
	case "t":
		return m.gotoTestFromCorrection(m.focus == FocusRight)
	case "e":
		if m.focus == FocusLeft {
			return m.editManifest()
		}
		return m.editCorrection()
	}
	return m, nil
}

func (m Model) handleTestsKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "c":
		return m.compileSelectedTest()
	case "e":
		if m.focus == FocusLeft {
			return m.editTestDescriptor()
		}
		return m.editCorrection()
	}
	return m, nil
}

func (m Model) handleOverlayKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "?", "q":
		m.overlay = nil
		return m, nil
	case "up", "k":
		m.overlay.Offset--
	case "down", "j":
		m.overlay.Offset++
	case "pgup", "ctrl+u":
		m.overlay.Offset -= 8
	case "pgdown", "ctrl+d":
		m.overlay.Offset += 8
	case "home":
		m.overlay.Offset = 0
	case "end":
		m.overlay.Offset = 1 << 20
	case "e":
		if m.overlay.EditPath != "" {
			path := m.overlay.EditPath
			m.overlay = nil
			return m.editPath(path, "edit")
		}
	}
	m.clampOverlayOffset()
	return m, nil
}

func (m *Model) clampOverlayOffset() {
	if m.overlay == nil {
		return
	}
	boxHeight := min(36, m.height-2)
	contentHeight := boxHeight - 3
	if contentHeight < 1 {
		contentHeight = 1
	}
	maxOffset := len(m.overlay.Lines) - contentHeight
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.overlay.Offset > maxOffset {
		m.overlay.Offset = maxOffset
	}
	if m.overlay.Offset < 0 {
		m.overlay.Offset = 0
	}
}

func (m Model) handlePickerKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q":
		m.picker = nil
		return m, nil
	case "up", "k":
		m.picker.Cursor--
	case "down", "j":
		m.picker.Cursor++
	case "enter":
		if m.picker == nil || len(m.picker.Items) == 0 {
			m.picker = nil
			return m, nil
		}
		item := m.picker.Items[m.picker.Cursor]
		kind := m.picker.Kind
		m.picker = nil
		if kind == PickerCompileTest {
			test := m.selectedTest()
			if test == nil {
				m.setStatus("no test selected", true)
				return m, nil
			}
			return m.prepareTest(test.Name, test.DescriptorPath, item.Set, item.Source)
		}
		return m, nil
	default:
		return m, nil
	}

	if m.picker.Cursor < 0 {
		m.picker.Cursor = 0
	}
	if m.picker.Cursor >= len(m.picker.Items) {
		m.picker.Cursor = len(m.picker.Items) - 1
	}
	return m, nil
}

func (m Model) openCorrection() (tea.Model, tea.Cmd) {
	var (
		key     string
		source  string
		path    string
		label   string
		display string
	)

	switch m.mode {
	case ModeTests:
		attempt := m.selectedAttempt()
		if attempt == nil {
			m.setStatus("no student selected", false)
			return m, nil
		}
		if !attempt.HasCorrection || attempt.CorrectionPath == "" {
			m.setStatus("this student has no correction", false)
			return m, nil
		}
		key = fmt.Sprintf("tests/%s/%s/%s", attempt.Class, attempt.Cohort, attempt.Slug)
		source = attempt.CorrectionSource
		path = attempt.CorrectionPath
		display = attempt.DisplayName
	default:
		student := m.selectedStudent()
		if student == nil {
			m.setStatus("no student selected", false)
			return m, nil
		}
		if !student.HasCorrection || student.CorrectionPath == nil || student.CorrectionSource == nil {
			m.setStatus("this student has no correction", false)
			return m, nil
		}
		key = fmt.Sprintf("corrections/%s/%s/%s", student.Class, student.Cohort, student.Slug)
		source = *student.CorrectionSource
		path = *student.CorrectionPath
		display = student.DisplayName
	}

	label = "correction · " + display
	m.setStatus("compiling correction…", false)
	return m, m.prepareCmd(
		prepareKindCorrection, key, source, "correzione.typ", "correzione.pdf", path, label,
	)
}

func (m Model) openStats() (tea.Model, tea.Cmd) {
	cohort := m.selectedCohort()
	if cohort == nil {
		m.setStatus("no cohort selected", false)
		return m, nil
	}
	key := fmt.Sprintf("corrections/%s/%s/stats", cohort.Class, cohort.Name)
	label := "stats · " + cohort.Class + "/" + cohort.Name
	m.setStatus("compiling stats…", false)
	return m, m.prepareCmd(
		prepareKindStats, key, cohort.StatsSource, "stats.typ", "stats.pdf", cohort.ManifestPath, label,
	)
}

func (m Model) compileSelectedTest() (tea.Model, tea.Cmd) {
	test := m.selectedTest()
	if test == nil {
		m.setStatus("no test selected", false)
		return m, nil
	}
	if len(test.Sets) == 0 {
		m.overlay = m.errorOverlay(
			"Cannot compile test",
			fmt.Sprintf("%s has no resolvable sets.", test.Name),
			test.DescriptorPath,
		)
		return m, nil
	}
	if len(test.Sets) == 1 {
		set := test.Sets[0]
		return m.prepareTest(test.Name, test.DescriptorPath, set.Name, set.Source)
	}

	items := make([]PickerItem, 0, len(test.Sets))
	for _, set := range test.Sets {
		items = append(items, PickerItem{
			Label: fmt.Sprintf(
				"%s  max %s · lode %s",
				set.Name,
				formatPoints(&set.MaxPoints),
				formatPoints(&set.LaudeThreshold),
			),
			Set:    set.Name,
			Source: set.Source,
		})
	}
	m.picker = &Picker{
		Title:  "Compile " + test.Name + " — choose a set",
		Kind:   PickerCompileTest,
		Items:  items,
		Cursor: 0,
	}
	return m, nil
}

func (m Model) prepareTest(testName, descriptorPath, setName, source string) (tea.Model, tea.Cmd) {
	if source == "" {
		m.overlay = m.errorOverlay(
			"Cannot compile test",
			"No Typst source for set "+setName+".",
			descriptorPath,
		)
		return m, nil
	}
	key := fmt.Sprintf("tests/%s/%s", testName, setName)
	label := "test · " + testName + " · " + setName
	m.setStatus("compiling test…", false)
	return m, m.prepareCmd(
		prepareKindTest,
		key,
		source,
		fmt.Sprintf("%s-%s.typ", testName, setName),
		fmt.Sprintf("%s-%s.pdf", testName, setName),
		descriptorPath,
		label,
	)
}

func (m Model) prepareCmd(
	kind preparedKind,
	key, source, entryName, pdfName, editPath, label string,
) tea.Cmd {
	return func() tea.Msg {
		prepared, err := m.runner.Prepare(key, source, entryName, pdfName)
		return preparedMsg{
			kind:     kind,
			label:    label,
			editPath: editPath,
			pdf:      prepared.PDF,
			err:      err,
		}
	}
}

func (m Model) gotoTestFromCorrection(useEffective bool) (tea.Model, tea.Cmd) {
	cohort := m.selectedCohort()
	if cohort == nil {
		m.setStatus("no cohort selected", false)
		return m, nil
	}

	name := pointerString(cohort.TestName)
	if useEffective {
		if student := m.selectedStudent(); student != nil && student.EffectiveTest != nil {
			name = *student.EffectiveTest
		}
	}
	if name == "" {
		m.setStatus("no test for this cohort", true)
		return m, nil
	}

	index := m.testIndex(name)
	if index < 0 {
		m.setStatus("test not found: "+name, true)
		return m, nil
	}

	student := m.selectedStudent()
	m.mode = ModeTests
	m.focus = FocusLeft
	m.leftCursor = index
	m.rightCursor = 0
	m.clampCursors()

	if useEffective && student != nil {
		if attempt := m.attemptIndex(student.Slug, student.Cohort); attempt >= 0 {
			m.focus = FocusRight
			m.rightCursor = attempt
		}
	}
	m.setStatus("tests · "+name, false)
	return m, nil
}

func (m Model) editManifest() (tea.Model, tea.Cmd) {
	cohort := m.selectedCohort()
	if cohort == nil {
		m.setStatus("no cohort selected", false)
		return m, nil
	}
	return m.editPath(cohort.ManifestPath, "manifest")
}

func (m Model) editCorrection() (tea.Model, tea.Cmd) {
	switch m.mode {
	case ModeTests:
		attempt := m.selectedAttempt()
		if attempt == nil || !attempt.HasCorrection || attempt.CorrectionPath == "" {
			m.setStatus("no correction selected", false)
			return m, nil
		}
		return m.editPath(attempt.CorrectionPath, "correction")
	default:
		student := m.selectedStudent()
		if student == nil || student.CorrectionPath == nil {
			m.setStatus("no correction selected", false)
			return m, nil
		}
		return m.editPath(*student.CorrectionPath, "correction")
	}
}

func (m Model) editTestDescriptor() (tea.Model, tea.Cmd) {
	test := m.selectedTest()
	if test == nil {
		m.setStatus("no test selected", false)
		return m, nil
	}
	return m.editPath(test.DescriptorPath, "test descriptor")
}

func (m Model) editPath(path, label string) (tea.Model, tea.Cmd) {
	if path == "" {
		m.setStatus("empty path", true)
		return m, nil
	}
	m.setStatus("editing "+label+"…", false)
	cmd := m.runner.EditorCommand(path)
	return m, tea.ExecProcess(cmd, func(err error) tea.Msg {
		return editorDoneMsg{err: err}
	})
}

func (m Model) goShell() (tea.Model, tea.Cmd) {
	dir, label := m.currentDirectory()
	if dir == "" {
		m.setStatus("no directory selected", true)
		return m, nil
	}

	spec, err := m.runner.Shell(dir)
	if err != nil {
		m.setStatus("shell: "+err.Error(), true)
		return m, nil
	}

	m.setStatus("opening shell · "+label, false)
	if spec.Interactive {
		return m, tea.ExecProcess(spec.Command, func(err error) tea.Msg {
			return actionDoneMsg{label: "shell", err: err}
		})
	}

	return m, func() tea.Msg {
		return actionDoneMsg{label: "terminal", err: runner.StartDetached(spec.Command)}
	}
}

func (m Model) goExplorer() (tea.Model, tea.Cmd) {
	dir, label := m.currentDirectory()
	if dir == "" {
		m.setStatus("no directory selected", true)
		return m, nil
	}

	cmd := m.runner.ExplorerCommand(dir)
	m.setStatus("opening explorer · "+label, false)
	return m, func() tea.Msg {
		return actionDoneMsg{label: "explorer", err: runner.StartDetached(cmd)}
	}
}

func (m Model) currentDirectory() (string, string) {
	switch m.mode {
	case ModeTests:
		if m.focus == FocusRight {
			if attempt := m.selectedAttempt(); attempt != nil {
				return attempt.CohortDir, attempt.Class + "/" + attempt.Cohort
			}
		}
		if test := m.selectedTest(); test != nil {
			return test.Dir, test.Name
		}
	default:
		if cohort := m.selectedCohort(); cohort != nil {
			return cohort.Dir, cohort.Class + "/" + cohort.Name
		}
	}
	return "", ""
}

func (m Model) errorOverlay(title, text, editPath string) *Overlay {
	lines := ui.Wrap(strings.TrimSpace(text), 82)
	return &Overlay{Title: title, Lines: lines, EditPath: editPath}
}
