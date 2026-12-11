package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"didattica-tui/internal/materiale"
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

	case tea.BackgroundColorMsg:
		ui.SetDarkBackground(typed.IsDark())
		return m, nil

	case stateLoadedMsg:
		return m.handleStateLoaded(typed)

	case preparedMsg:
		return m.handlePrepared(typed)

	case extrasTickMsg:
		return m.handleExtrasTick(typed)

	case editorDoneMsg:
		if typed.err != nil {
			m.setStatus("editor: "+typed.err.Error(), true)
		} else {
			m.setStatus("editor closed", false)
		}
		// An external edit of the file behind an open in-TUI editor must leave
		// that editor open and refresh its data from disk.
		if m.manifest != nil && typed.path != "" && typed.path == m.manifest.Path {
			if object, err := readJSONObject(typed.path); err != nil {
				m.setStatus("reload editor: "+err.Error(), true)
			} else {
				m.manifest.Data = object
				m.manifest.Fields = meBuildFields(m.manifest)
				m.manifest.clamp()
			}
		}
		if m.cfg.RefreshAfterEditor {
			m.setStatus("reloading…", false)
			return m, m.reloadCmd()
		}
		return m, nil

	case externalFieldEditedMsg:
		return m.handleExternalFieldEdited(typed)

	case actionDoneMsg:
		if typed.err != nil {
			m.setStatus(typed.label+": "+typed.err.Error(), true)
		} else {
			m.setStatus(typed.label+" started", false)
		}
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(typed.String())

	case tea.MouseMsg:
		return m.handleMouse(typed)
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
	m.clampGradeCursors()
	m.setStatus(
		fmt.Sprintf("loaded %d cohorts · %d tests", len(m.state.Cohorts), len(m.state.Tests)),
		false,
	)
	return m, nil
}

func (m Model) handlePrepared(msg preparedMsg) (tea.Model, tea.Cmd) {
	m.preparing = false
	m.preparingKey = ""
	if msg.err != nil {
		m.setStatus(msg.label+": failed", true)
		m.overlay = m.errorOverlay("Typst error", msg.err.Error(), msg.editPath)
		return m, nil
	}

	m.setStatus(msg.label+" · watching", false)

	if msg.openEditor && msg.editPath != "" {
		return m.openManifestPath(msg.editPath, msg.label, manifestKindForPrepared(msg.kind))
	}

	return m, nil
}

// manifestKindForPrepared maps a compiled entry point back to the in-TUI
// editor layout for the JSON that produced it.
func manifestKindForPrepared(kind preparedKind) manifestKind {
	if kind == prepareKindTest {
		return manifestExam
	}
	return manifestCorrectionStudent
}

// openManifestPath opens the in-TUI editor on an already known JSON file.
func (m Model) openManifestPath(path, label string, kind manifestKind) (tea.Model, tea.Cmd) {
	object, err := readJSONObject(path)
	if err != nil {
		m.setStatus("open manifest: "+err.Error(), true)
		return m, nil
	}
	return m.openManifestObject(path, label, kind, object, nil)
}

// switchMode activates a top-level pane. It backs the 1-4 keys both in the
// normal view and while a manifest editor overlay is open: the overlay stays
// on top and closes back onto the newly selected pane.
func (m Model) switchMode(mode Mode) (tea.Model, tea.Cmd) {
	if m.mode == mode {
		return m, nil
	}
	m.pushHistory()
	m.setMode(mode)
	m.focus = FocusLeft
	switch mode {
	case ModeGrades:
		m.clampGradeCursors()
	case ModeExtras:
		m.clampExtras()
	default:
		m.leftCursor = 0
		m.rightCursor = 0
		m.clampCursors()
	}
	m.setStatus(modeLabel(mode), false)
	return m, nil
}

func modeLabel(mode Mode) string {
	switch mode {
	case ModeTests:
		return "tests"
	case ModeGrades:
		return "grades"
	case ModeSingleGrades:
		return "single grades"
	case ModeExtras:
		return "extras"
	default:
		return "corrections"
	}
}

// typedText maps a Bubble Tea key name to the text a text field should insert.
// Bubble Tea v2 reports the space key as "space", while v1 used " ".
func typedText(key string) (string, bool) {
	if key == "space" {
		return " ", true
	}
	if runes := []rune(key); len(runes) == 1 {
		return key, true
	}
	return "", false
}

func (m Model) handleKey(key string) (tea.Model, tea.Cmd) {
	m.hover = hoverState{}
	if m.manifest != nil {
		return m.handleManifestKey(key)
	}
	if m.input != nil {
		return m.handleInputKey(key)
	}
	if m.overlay != nil {
		return m.handleOverlayKey(key)
	}
	if m.picker != nil {
		return m.handlePickerKey(key)
	}
	if m.finder != nil {
		return m.handleFinderKey(key)
	}

	if m.mode == ModeExtras {
		return m.handleExtrasKey(key)
	}

	if m.pendingG {
		m.pendingG = false
		switch key {
		case "s":
			if m.mode == ModeGrades {
				return m.openGradeStats()
			}
			return m.goShell()
		case "x":
			if m.mode == ModeGrades {
				m.toggleGradeShowEmpty()
				return m, nil
			}
			return m.goExplorer()
		case "t":
			if m.mode == ModeGrades {
				return m.gotoGradeTest()
			}
			m.setStatus("use t to go to tests", false)
			return m, nil
		case "c":
			if m.mode == ModeGrades {
				return m.openGradeCorrection()
			}
			return m, nil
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
	case "/":
		m.openFinder()
		return m, nil
	case ",":
		if m.mode == ModeGrades {
			m.setStatus("grades has no sort menu", false)
			return m, nil
		}
		return m.openSortMenu()
	case "ctrl+s":
		if m.mode == ModeGrades {
			return m.toggleGradesPanel()
		}
		return m, nil
	case "ctrl+o", "ctrl+p":
		if m.goBackLocation() {
			m.setStatus("back", false)
		} else {
			m.setStatus("no previous location", false)
		}
		return m, nil
	case "ctrl+i", "ctrl+n":
		if m.goForwardLocation() {
			m.setStatus("forward", false)
		} else {
			m.setStatus("no next location", false)
		}
		return m, nil
	case "tab":
		if m.mode == ModeGrades {
			return m.handleGradesKey(key)
		}
		m.pushHistory()
		if m.focus == FocusLeft {
			m.focus = FocusRight
		} else {
			m.focus = FocusLeft
		}
		return m, nil
	case "shift+tab":
		if m.mode == ModeGrades {
			return m.handleGradesKey(key)
		}
		m.pushHistory()
		if m.focus == FocusLeft {
			m.focus = FocusRight
		} else {
			m.focus = FocusLeft
		}
		return m, nil
	case "1":
		return m.switchMode(ModeCorrections)
	case "2":
		return m.switchMode(ModeTests)
	case "3":
		return m.switchMode(ModeGrades)
	case "4":
		return m.switchMode(ModeSingleGrades)
	case "5":
		if m.mode == ModeGrades {
			return m.openIndividualGradeInput()
		}
		return m.switchMode(ModeExtras)
	case "r":
		m.setStatus("reloading…", false)
		return m, m.reloadCmd()
	case "g":
		m.pendingG = true
		if m.mode == ModeGrades {
			m.setStatus("g…  t test · c correction · s stats · x months · g top · esc cancel", false)
		} else {
			m.setStatus("g…  s shell · x files · g top · esc cancel", false)
		}
		return m, nil
	case "esc":
		m.pendingG = false
		m.setStatus("", false)
		return m, nil
	case "u":
		return m.undoDelete()
	}

	if m.mode == ModeGrades {
		return m.handleGradesKey(key)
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
	case "pgup":
		if m.focus == FocusLeft {
			m.moveLeft(-6)
		} else {
			m.moveRight(-6)
		}
		return m, nil
	case "pgdown":
		if m.focus == FocusLeft {
			m.moveLeft(6)
		} else {
			m.moveRight(6)
		}
		return m, nil
	case "ctrl+u":
		if m.mode == ModeCorrections || m.mode == ModeSingleGrades {
			m.moveLeftClass(-1)
			return m, nil
		}
		if m.focus == FocusLeft {
			m.moveLeft(-6)
		} else {
			m.moveRight(-6)
		}
		return m, nil
	case "ctrl+d":
		if m.mode == ModeCorrections || m.mode == ModeSingleGrades {
			m.moveLeftClass(1)
			return m, nil
		}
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
		if m.mode == ModeGrades {
			return m.handleGradesKey(key)
		}
		if m.focus == FocusLeft {
			switch m.mode {
			case ModeCorrections:
				return m.editAndWatchCurrentTest()
			case ModeTests:
				return m.editAndWatchSelectedTest()
			case ModeSingleGrades:
				return m.openSingleGradeManifest()
			default:
				if m.rightCount() == 0 {
					m.setStatus("no students in the right pane", false)
					return m, nil
				}
				m.pushHistory()
				m.focus = FocusRight
				return m, nil
			}
		}
		if m.mode == ModeSingleGrades {
			return m.openSelectedSingleGradeEditor()
		}
		return m.openCorrection()
	}

	switch m.mode {
	case ModeCorrections:
		return m.handleCorrectionsKey(key)
	case ModeTests:
		return m.handleTestsKey(key)
	case ModeSingleGrades:
		return m.handleSingleGradesKey(key)
	case ModeExtras:
		return m.handleExtrasKey(key)
	}

	return m, nil
}

func (m Model) handleCorrectionsKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "s":
		return m.toggleBoolProperty(propCount, false)
	case "S":
		return m.toggleBoolProperty(propCount, true)
	case "p":
		return m.toggleBoolProperty(propPublish, false)
	case "P":
		return m.toggleBoolProperty(propPublish, true)
	case "C":
		return m.openStats()
	case "t":
		return m.goToTest()
	case "e":
		return m.editCurrentManifest()
	case "E":
		return m.editCurrentManifestExternal()
	case "n":
		if m.focus == FocusLeft {
			return m.newCorrectionFromPane()
		}
		return m.newSingleGradeFromPane()
	case "d":
		return m.requestDelete()
	}
	return m, nil
}

func (m Model) handleTestsKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "c":
		return m.compileSelectedTest()
	case "t":
		return m.goToTest()
	case "e":
		return m.editCurrentManifest()
	case "E":
		return m.editCurrentManifestExternal()
	case "s":
		return m.toggleBoolProperty(propCount, false)
	case "S":
		return m.toggleBoolProperty(propCount, true)
	case "p":
		return m.toggleBoolProperty(propPublish, false)
	case "P":
		return m.toggleBoolProperty(propPublish, true)
	case "d":
		return m.requestDelete()
	}
	return m, nil
}

func (m Model) handleSingleGradesKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "e", "enter":
		if m.focus == FocusLeft {
			return m.openSingleGradeManifest()
		}
		return m.openSelectedSingleGradeEditor()
	case "E":
		path := m.selectedSingleGradeExternalPath()
		if path == "" {
			m.setStatus("no single-grade file selected", false)
			return m, nil
		}
		label := "single grades"
		if m.focus == FocusRight {
			label = "single grade"
		}
		return m.editPath(path, label)
	case "n":
		return m.newSingleGradeFromPane()
	case "s":
		return m.toggleBoolProperty(propCount, false)
	case "S":
		return m.toggleBoolProperty(propCount, true)
	case "p":
		return m.toggleBoolProperty(propPublish, false)
	case "P":
		return m.toggleBoolProperty(propPublish, true)
	case "d":
		return m.requestDelete()
	}
	return m, nil
}

func (m Model) handleGradesKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "[":
		m.moveGradeClass(-1)
		m.setStatus("class · "+m.gradeClassName(), false)
	case "]":
		m.moveGradeClass(1)
		m.setStatus("class · "+m.gradeClassName(), false)
	case "H":
		m.moveGradeMonth(-1)
		m.setStatus("month · "+m.gradeMonthName(), false)
	case "L":
		m.moveGradeMonth(1)
		m.setStatus("month · "+m.gradeMonthName(), false)
	case "left", "h":
		m.moveGradeSelection(-1)
	case "right", "l":
		m.moveGradeSelection(1)
	case "0":
		m.moveGradeSelectionEdge(false)
	case "$":
		m.moveGradeSelectionEdge(true)
	case "up", "k":
		m.moveGradeStudent(-1)
	case "down", "j":
		m.moveGradeStudent(1)
	case "K":
		m.moveGradeStudent(-5)
	case "J":
		m.moveGradeStudent(5)
	case "pgup", "ctrl+u":
		m.moveGradeStudent(-6)
	case "pgdown", "ctrl+d":
		m.moveGradeStudent(6)
	case "home":
		m.gradesRow = 0
		m.gradesMonth = 0
		m.gradesCard = 0
		m.clampGradeCursors()
	case "end":
		class, ok := m.selectedGradeClass()
		if ok {
			m.gradesRow = len(class.Students) - 1
			m.gradesMonth = len(m.gradeMonths(class)) - 1
			m.gradesCard = 0
			m.clampGradeCursors()
		}
	case "tab":
		m.cycleGradeCard(1)
	case "shift+tab":
		m.cycleGradeCard(-1)
	case "enter":
		return m.openGradeItem()
	case "n":
		return m.openGradeNewSingleGradePicker()
	case "5":
		return m.openIndividualGradeInput()
	case "e":
		return m.editGradeCorrectionTUI()
	case "E":
		return m.editGradeCorrectionExternal()
	case "t":
		return m.openGradeTestManifest()
	case "c":
		return m.openGradeCorrectionManifest()
	case "s":
		return m.toggleBoolProperty(propCount, false)
	case "S":
		return m.toggleBoolProperty(propCount, true)
	case "p":
		return m.toggleBoolProperty(propPublish, false)
	case "P":
		return m.toggleBoolProperty(propPublish, true)
	case "x":
		return m.toggleBoolProperty(propCount, false)
	case "i":
		m.gradesLegend = !m.gradesLegend
		if m.gradesLegend {
			m.setStatus("legend opened · i closes", false)
		} else {
			m.setStatus("legend closed", false)
		}
	case "a":
		return m.openGradeAnnotationInput()
	case "A":
		return m.editGradeAnnotation()
	case "o":
		return m.openGradeOverrideInput()
	case "d":
		return m.requestDelete()
	default:
		return m, nil
	}
	return m, nil
}

func (m *Model) toggleGradeShowEmpty() {
	m.gradesShowEmpty = !m.gradesShowEmpty
	m.clampGradeCursors()
	if m.gradesShowEmpty {
		m.setStatus("months · all", false)
	} else {
		m.setStatus("months · with grades", false)
	}
}

func (m Model) gradeClassName() string {
	class, ok := m.selectedGradeClass()
	if !ok {
		return "—"
	}
	return class.Name
}

func (m Model) gradeMonthName() string {
	class, ok := m.selectedGradeClass()
	if !ok {
		return "—"
	}
	months := m.gradeMonths(class)
	if m.gradesMonth < 0 || m.gradesMonth >= len(months) {
		return "—"
	}
	return months[m.gradesMonth].Label
}

func (m Model) openGradeCorrection() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	m.pushHistory()
	sel := selection{
		mode:          ModeCorrections,
		cohortClass:   event.Class,
		cohortName:    event.Cohort,
		studentSlug:   event.StudentSlug,
		studentCohort: event.Cohort,
	}
	m.restoreSelection(sel)
	m.focus = FocusRight
	m.clampCursors()
	m.setStatus(fmt.Sprintf("correction · %s/%s · %s", event.Class, event.Cohort, event.StudentName), false)
	return m, nil
}

func (m Model) openGradeCorrectionFile() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	path, source, ok := m.correctionFilesForEvent(event)
	if !ok {
		m.setStatus("this student has no correction", false)
		return m, nil
	}
	key := fmt.Sprintf("corrections/%s/%s/%s", event.Class, event.Cohort, event.StudentSlug)
	label := "correction · " + event.StudentName
	m.setStatus("compiling correction…", false)
	return m.startPrepare(
		prepareKindCorrection, key, source, "correzione.typ", "correzione.pdf", path, label, true,
	)
}

func (m Model) editGradeCorrectionTUI() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	if path, studentKey, index, additional := m.additionalGradeContext(event); additional {
		object, err := readJSONObject(path)
		if err != nil {
			m.setStatus("open single grade: "+err.Error(), true)
			return m, nil
		}
		label := "single grade · " + event.StudentName
		if index > 0 {
			label += " #" + meNumberText(float64(index+1))
		}
		return m.openSingleGradeObject(path, label, studentKey, index, object)
	}
	path, _, ok := m.correctionFilesForEvent(event)
	if !ok {
		m.setStatus("this student has no correction", false)
		return m, nil
	}
	return m.openCorrectionStudent(path, event.StudentName)
}

func (m Model) editGradeCorrectionExternal() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	path, ok := m.gradeEditPath(event)
	if !ok {
		m.setStatus("this grade has no JSON file", false)
		return m, nil
	}
	return m.editPath(path, "correction")
}

func (m Model) gotoGradeTest() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	index := m.testIndex(event.TestName)
	if index < 0 {
		m.setStatus("test not found: "+event.TestName, true)
		return m, nil
	}
	m.pushHistory()
	m.setMode(ModeTests)
	m.focus = FocusLeft
	m.leftCursor = index
	m.rightCursor = 0
	m.clampCursors()
	if attempt := m.attemptIndex(event.StudentSlug, event.Cohort); attempt >= 0 {
		m.focus = FocusRight
		m.rightCursor = attempt
	}
	m.setStatus("tests · "+event.TestName, false)
	return m, nil
}

func (m Model) correctionFilesForEvent(event gradeEvent) (string, string, bool) {
	for cohortIndex := range m.state.Cohorts {
		cohort := &m.state.Cohorts[cohortIndex]
		if cohort.Class != event.Class || cohort.Name != event.Cohort {
			continue
		}
		for studentIndex := range cohort.Students {
			student := &cohort.Students[studentIndex]
			if student.Slug != event.StudentSlug {
				continue
			}
			if !student.HasCorrection || student.CorrectionPath == nil || student.CorrectionSource == nil {
				return "", "", false
			}
			return *student.CorrectionPath, *student.CorrectionSource, true
		}
	}
	return "", "", false
}

// watchAttemptTest compiles and watches the set taken by the selected student
// in the tests view.
func (m Model) watchAttemptTest() (tea.Model, tea.Cmd) {
	test := m.selectedTest()
	if test == nil {
		m.setStatus("no test selected", false)
		return m, nil
	}
	attempt := m.selectedAttempt()
	if attempt == nil {
		m.setStatus("no student selected", false)
		return m, nil
	}
	return m.openTestPicker(*test, pointerString(attempt.Set), true)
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
	if m.picker == nil {
		return m, nil
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.picker.Searching {
		return m.handlePickerSearchKey(key)
	}
	switch key {
	case "esc", "q":
		if m.picker.Kind == PickerDelete {
			m.pendingDelete = nil
		}
		m.picker = nil
		return m, nil
	case "/":
		if m.picker.Kind != PickerDelete {
			m.picker.Searching = true
			m.filterPicker()
		}
		return m, nil
	case "up", "k":
		m.picker.Cursor--
	case "down", "j":
		m.picker.Cursor++
	case "enter":
		return m.confirmPicker()
	default:
		if m.picker.Kind == PickerSort {
			if index, ok := sortPickerIndex(m.picker, key); ok {
				m.picker.Cursor = index
				return m.confirmPicker()
			}
		}
	}
	m.clampPickerCursor()
	return m, nil
}

// handlePickerSearchKey edits the `/` query of a picker and moves through the
// filtered items.
func (m Model) handlePickerSearchKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.picker.Searching = false
		m.picker.Query = ""
		m.filterPicker()
		return m, nil
	case "enter":
		return m.confirmPicker()
	case "backspace", "ctrl+h":
		runes := []rune(m.picker.Query)
		if len(runes) > 0 {
			m.picker.Query = string(runes[:len(runes)-1])
			m.filterPicker()
		}
		return m, nil
	case "ctrl+u":
		m.picker.Query = ""
		m.filterPicker()
		return m, nil
	case "up", "ctrl+p":
		m.picker.Cursor--
	case "down", "ctrl+n":
		m.picker.Cursor++
	default:
		if text, ok := typedText(key); ok {
			runes := []rune(text)
			if len(runes) == 1 && runes[0] >= ' ' && runes[0] != 0x7f {
				m.picker.Query += text
				m.filterPicker()
			}
		}
		return m, nil
	}
	m.clampPickerCursor()
	return m, nil
}

// clampPickerCursor keeps the picker cursor inside the visible items.
func (m *Model) clampPickerCursor() {
	if m.picker == nil {
		return
	}
	if m.picker.Cursor < 0 || len(m.picker.Items) == 0 {
		m.picker.Cursor = 0
		return
	}
	if m.picker.Cursor >= len(m.picker.Items) {
		m.picker.Cursor = len(m.picker.Items) - 1
	}
}

// filterPicker narrows a picker to the items matching its query. AllItems keeps
// the full list so clearing the query restores it.
func (m *Model) filterPicker() {
	picker := m.picker
	if picker == nil {
		return
	}
	if picker.AllItems == nil {
		picker.AllItems = append([]PickerItem(nil), picker.Items...)
	}
	query := strings.TrimSpace(picker.Query)
	if query == "" {
		picker.Items = append([]PickerItem(nil), picker.AllItems...)
		m.clampPickerCursor()
		return
	}
	matches := make([]PickerItem, 0, len(picker.AllItems))
	for _, item := range picker.AllItems {
		haystack := strings.Join([]string{
			item.Label, item.StudentName, item.StudentKey, item.Class, item.Path,
		}, " ")
		if _, ok := fuzzyScore(query, haystack); ok {
			matches = append(matches, item)
		}
	}
	picker.Items = matches
	m.clampPickerCursor()
}

func sortPickerIndex(picker *Picker, key string) (int, bool) {
	runes := []rune(key)
	if len(runes) == 1 && runes[0] >= '1' && runes[0] <= '9' {
		index := int(runes[0] - '1')
		if index < len(picker.Items) {
			return index, true
		}
		return 0, false
	}
	for index, item := range picker.Items {
		if sortModeKey(item.Sort) == key {
			return index, true
		}
	}
	return 0, false
}

func (m Model) confirmPicker() (tea.Model, tea.Cmd) {
	picker := m.picker
	if picker == nil || len(picker.Items) == 0 {
		m.picker = nil
		return m, nil
	}
	if picker.Cursor < 0 {
		picker.Cursor = 0
	}
	if picker.Cursor >= len(picker.Items) {
		picker.Cursor = len(picker.Items) - 1
	}
	item := picker.Items[picker.Cursor]
	m.picker = nil

	switch picker.Kind {
	case PickerDelete:
		target := m.pendingDelete
		m.pendingDelete = nil
		if target == nil || picker.Cursor != 0 {
			m.setStatus("delete cancelled", false)
			return m, nil
		}
		return m.performDelete(*target)
	case PickerSort:
		return m.applySort(picker.Target, item.Sort)
	case PickerCompileTest:
		test := m.testByName(picker.TestName)
		if test == nil {
			m.setStatus("no test selected", true)
			return m, nil
		}
		return m.prepareTest(test.Name, test.DescriptorPath, item.Set, item.Source, picker.OpenEditor)
	case PickerSingleGradeFile:
		if item.IsNew {
			return m.openSingleGradeClassPicker(item.Class, item.StudentKey, item.StudentName)
		}
		label := "new grade · " + item.StudentName
		return m.appendSingleGradeEntry(item.Path, item.StudentKey, label)
	case PickerSingleGradeClass:
		return m.openSingleGradeFileInput(item.Class, item.StudentKey, item.StudentName)
	case PickerSingleGradeStudent:
		return m.appendSingleGradeEntry(item.Path, item.StudentKey, "new grade · "+item.StudentName)
	case PickerCorrectionClass:
		return m.openNewCorrectionFolderInput(item.Class)
	}
	return m, nil
}

func (m Model) handleFinderKey(key string) (tea.Model, tea.Cmd) {
	if m.finder == nil {
		return m, nil
	}
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.finder = nil
		m.setStatus("", false)
		return m, nil
	case "enter":
		return m.confirmFinder()
	case "backspace", "ctrl+h":
		runes := []rune(m.finder.Query)
		if len(runes) > 0 {
			m.finder.Query = string(runes[:len(runes)-1])
			m.refreshFinder(false)
		}
		return m, nil
	case "ctrl+u":
		m.finder.Query = ""
		m.refreshFinder(false)
		return m, nil
	case "up", "ctrl+p":
		m.finder.Cursor--
	case "down", "ctrl+n":
		m.finder.Cursor++
	default:
		if text, ok := typedText(key); ok {
			runes := []rune(text)
			if len(runes) == 1 && runes[0] >= ' ' && runes[0] != 0x7f {
				m.finder.Query += text
				m.refreshFinder(false)
			}
		}
		return m, nil
	}
	m.clampFinderCursor()
	return m, nil
}

func (m Model) confirmFinder() (tea.Model, tea.Cmd) {
	if m.finder == nil {
		return m, nil
	}
	if len(m.finder.Matches) == 0 {
		m.setStatus("no matches", false)
		return m, nil
	}
	target := m.finder.Target
	position := m.finder.Matches[m.finder.Cursor]
	label := m.finderLabel(target, position)
	if m.finder.Manifest {
		// Jump to a row of the open manifest editor, keeping the remembered
		// column of the destination row.
		m.finder = nil
		editor := m.manifest
		if editor == nil {
			return m, nil
		}
		rows := editor.rows()
		if position < 0 {
			position = 0
		}
		if position >= len(rows) {
			position = len(rows) - 1
		}
		if editor.Row >= 0 && editor.Row < len(rows) {
			editor.storeCell(rows[editor.Row])
		}
		editor.Row = position
		editor.restoreCell(rows[position])
		editor.clamp()
		m.setStatus("jump · "+label, false)
		return m, nil
	}
	m.pushHistory()
	m.finder = nil
	if m.mode == ModeGrades {
		m.gradesRow = position
		m.gradesCard = 0
		m.clampGradeCursors()
		m.setStatus("jump · "+label, false)
		return m, nil
	}
	m.focus = target
	if target == FocusLeft {
		m.leftCursor = position
		m.rightCursor = 0
	} else {
		m.rightCursor = position
	}
	m.clampCursors()
	m.setStatus("jump · "+label, false)
	return m, nil
}

func (m Model) openSortMenu() (tea.Model, tea.Cmd) {
	options := m.sortOptions()
	if len(options) == 0 {
		m.setStatus("nothing to sort", false)
		return m, nil
	}
	current := m.sortFor(m.focus)
	items := make([]PickerItem, 0, len(options))
	cursor := 0
	for index, option := range options {
		items = append(items, PickerItem{
			Label: fmt.Sprintf("%d  %s  %s", index+1, option.Key, option.Label),
			Sort:  option.Mode,
		})
		if option.Mode == current {
			cursor = index
		}
	}
	m.picker = &Picker{
		Title:  "Sort " + m.contextName(),
		Kind:   PickerSort,
		Items:  items,
		Cursor: cursor,
		Target: m.focus,
	}
	return m, nil
}

func (m Model) applySort(target Focus, mode SortMode) (tea.Model, tea.Cmd) {
	previous := m.currentSelection()
	m.setSortFor(target, mode)
	m.restoreSelection(previous)
	m.focus = target
	m.clampCursors()
	m.setStatus(
		fmt.Sprintf("sort · %s · %s", m.contextNameFor(target), sortModeLabel(mode)),
		false,
	)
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
		if student.Kind == "additional" {
			// A single vote opens its own editor instead of compiling a PDF.
			return m.openSingleGradeForStudent(student)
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
	return m.startPrepare(
		prepareKindCorrection, key, source, "correzione.typ", "correzione.pdf", path, label, true,
	)
}

// toggleGradesPanel shows or hides the grade details sidebar.
func (m Model) toggleGradesPanel() (tea.Model, tea.Cmd) {
	m.gradesPanelOpen = !m.gradesPanelOpen
	if m.gradesPanelOpen {
		m.setStatus("details panel opened", false)
	} else {
		m.setStatus("details panel closed", false)
	}
	return m, nil
}

// gradeStatsCohort returns the cohort whose stats.typ belongs to the current
// grades context: the cohort of the selected grade, or the first cohort of the
// selected class when no grade is under the cursor.
func (m Model) gradeStatsCohort() *materiale.Cohort {
	if event, ok := m.selectedGradeEvent(); ok {
		if cohort := m.cohortByName(event.Class, event.Cohort); cohort != nil && cohort.StatsSource != "" {
			return cohort
		}
	}
	class, ok := m.selectedGradeClass()
	if !ok {
		return nil
	}
	for _, info := range class.Cohorts {
		if cohort := m.cohortByName(class.Name, info.Name); cohort != nil && cohort.StatsSource != "" {
			return cohort
		}
	}
	return nil
}

// openGradeStats compiles the stats.typ of the cohort behind the current
// grade (or class) and opens it in zathura.
func (m Model) openGradeStats() (tea.Model, tea.Cmd) {
	cohort := m.gradeStatsCohort()
	if cohort == nil {
		m.setStatus("no stats for this class", false)
		return m, nil
	}
	key := fmt.Sprintf("corrections/%s/%s/stats", cohort.Class, cohort.Name)
	label := "stats · " + cohort.Class + "/" + cohort.Name
	m.setStatus("compiling stats…", false)
	return m.startPrepare(
		prepareKindStats, key, cohort.StatsSource, "stats.typ", "stats.pdf", cohort.ManifestPath, label, false,
	)
}

func (m Model) openStats() (tea.Model, tea.Cmd) {
	cohort := m.selectedCohort()
	if cohort == nil {
		m.setStatus("no cohort selected", false)
		return m, nil
	}
	if cohort.Kind == "additional" {
		m.setStatus("individual grades have no class statistics", false)
		return m, nil
	}
	key := fmt.Sprintf("corrections/%s/%s/stats", cohort.Class, cohort.Name)
	label := "stats · " + cohort.Class + "/" + cohort.Name
	m.setStatus("compiling stats…", false)
	return m.startPrepare(
		prepareKindStats, key, cohort.StatsSource, "stats.typ", "stats.pdf", cohort.ManifestPath, label, false,
	)
}

func (m Model) compileSelectedTest() (tea.Model, tea.Cmd) {
	test := m.selectedTest()
	if test == nil {
		m.setStatus("no test selected", false)
		return m, nil
	}
	return m.openTestPicker(*test, "", false)
}

func (m Model) openTestPicker(test materiale.Test, preferredSet string, openEditor bool) (tea.Model, tea.Cmd) {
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
		return m.prepareTest(test.Name, test.DescriptorPath, set.Name, set.Source, openEditor)
	}

	cursor := 0
	for index, set := range test.Sets {
		if set.Name == preferredSet {
			cursor = index
			break
		}
	}
	if preferredSet != "" && test.Sets[cursor].Name == preferredSet {
		set := test.Sets[cursor]
		return m.prepareTest(test.Name, test.DescriptorPath, set.Name, set.Source, openEditor)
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
		Title:      "Compile " + test.Name + " — choose a set",
		Kind:       PickerCompileTest,
		Items:      items,
		Cursor:     cursor,
		TestName:   test.Name,
		OpenEditor: openEditor,
	}
	return m, nil
}

func (m Model) editAndWatchCurrentTest() (tea.Model, tea.Cmd) {
	cohort := m.selectedCohort()
	if cohort == nil {
		m.setStatus("no cohort selected", false)
		return m, nil
	}
	if cohort.Kind == "additional" {
		m.setStatus("individual grades have no test", false)
		return m, nil
	}
	name := pointerString(cohort.TestName)
	if name == "" {
		m.setStatus("no test for this cohort", true)
		return m, nil
	}
	test := m.testByName(name)
	if test == nil {
		m.setStatus("test not found: "+name, true)
		return m, nil
	}
	return m.openTestPicker(*test, "", true)
}

func (m Model) editAndWatchSelectedTest() (tea.Model, tea.Cmd) {
	test := m.selectedTest()
	if test == nil {
		m.setStatus("no test selected", false)
		return m, nil
	}
	return m.openTestPicker(*test, "", true)
}

// openGradeTestManifest opens the selected grade's test descriptor in the
// integrated editor without compiling it or opening the PDF viewer.
func (m Model) openGradeTestManifest() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	test := m.testByName(event.TestName)
	if test == nil {
		m.setStatus("test not found: "+event.TestName, true)
		return m, nil
	}
	return m.openExamManifest(test)
}

// openGradeCorrectionManifest opens the cohort's shared correction manifest in
// the integrated editor.
func (m Model) openGradeCorrectionManifest() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	index := m.cohortIndex(event.Class, event.Cohort)
	if index < 0 {
		m.setStatus("cohort not found: "+event.Class+"/"+event.Cohort, true)
		return m, nil
	}
	return m.openCorrectionManifest(&m.state.Cohorts[index])
}

// watchCurrentTest compiles and watches the test that belongs to the current
// correction context. On the right pane it follows the student's effective test.
func (m Model) watchCurrentTest() (tea.Model, tea.Cmd) {
	cohort := m.selectedCohort()
	if cohort == nil {
		m.setStatus("no cohort selected", false)
		return m, nil
	}
	name := pointerString(cohort.TestName)
	preferredSet := ""
	if m.focus == FocusRight {
		if student := m.selectedStudent(); student != nil {
			if student.EffectiveTest != nil {
				name = *student.EffectiveTest
			}
			preferredSet = pointerString(student.Set)
		}
	}
	if name == "" {
		m.setStatus("no test for this cohort", true)
		return m, nil
	}
	test := m.testByName(name)
	if test == nil {
		m.setStatus("test not found: "+name, true)
		return m, nil
	}
	return m.openTestPicker(*test, preferredSet, true)
}

func (m Model) prepareTest(testName, descriptorPath, setName, source string, openEditor bool) (tea.Model, tea.Cmd) {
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
	m.setStatus("compiling test · "+testName+" · "+setName+"…", false)
	return m.startPrepare(
		prepareKindTest,
		key,
		source,
		fmt.Sprintf("%s-%s.typ", testName, setName),
		fmt.Sprintf("%s-%s.pdf", testName, setName),
		descriptorPath,
		label,
		openEditor,
	)
}

// startPrepare debounces compile/watch requests. Without it a rapid stream of
// enter presses launches the same compile several times and opens one PDF per
// request in zathura.
func (m Model) startPrepare(
	kind preparedKind,
	key, source, entryName, pdfName, editPath, label string,
	openEditor bool,
) (tea.Model, tea.Cmd) {
	if m.preparing && m.preparingKey == key {
		m.setStatus("compile already running…", false)
		return m, nil
	}
	m.preparing = true
	m.preparingKey = key
	return m, m.prepareCmd(kind, key, source, entryName, pdfName, editPath, label, openEditor)
}

func (m Model) prepareCmd(
	kind preparedKind,
	key, source, entryName, pdfName, editPath, label string,
	openEditor bool,
) tea.Cmd {
	return func() tea.Msg {
		prepared, err := m.runner.Prepare(key, source, entryName, pdfName)
		return preparedMsg{
			kind:       kind,
			label:      label,
			editPath:   editPath,
			pdf:        prepared.PDF,
			openEditor: openEditor,
			err:        err,
		}
	}
}

func (m Model) goToTest() (tea.Model, tea.Cmd) {
	if m.mode == ModeTests {
		m.setStatus("already in tests", false)
		return m, nil
	}
	return m.gotoTestFromCorrection(m.focus == FocusRight)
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
	m.pushHistory()
	m.setMode(ModeTests)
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
	label := "manifest"
	if cohort.Kind == "additional" {
		label = "additional grades"
	}
	return m.editPath(cohort.ManifestPath, label)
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
		return editorDoneMsg{path: path, err: err}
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
	case ModeSingleGrades:
		if cohort := m.selectedSingleGradeCohort(); cohort != nil {
			return cohort.Dir, cohort.Class + "/" + cohort.Name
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
