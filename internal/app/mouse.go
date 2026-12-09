package app

import (
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	appHeaderHeight    = 2
	appFooterHeight    = 2
	mouseWheelStep     = 1
	mouseWheelCoalesce = 50 * time.Millisecond
)

func (m Model) bodyTop() int {
	return appHeaderHeight
}

func (m Model) bodyHeightForMouse() int {
	height := m.height - appHeaderHeight - appFooterHeight
	if height < 6 {
		height = 6
	}
	return height
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	mouse := msg.Mouse()
	if m.manifest != nil {
		return m.handleManifestMouse(msg, mouse)
	}
	if _, ok := msg.(tea.MouseMotionMsg); ok {
		return m.handleHoverMouse(mouse)
	}
	if mouse.Button == tea.MouseWheelUp {
		next, ok := m.acceptWheel(-1)
		if !ok {
			return m, nil
		}
		return next.handleMouseWheel(-1, mouse)
	}
	if mouse.Button == tea.MouseWheelDown {
		next, ok := m.acceptWheel(1)
		if !ok {
			return m, nil
		}
		return next.handleMouseWheel(1, mouse)
	}
	// Bubble Tea v2 signals the mouse action through the message type
	// instead of a field on the event.
	if _, ok := msg.(tea.MouseClickMsg); !ok {
		return m, nil
	}
	if mouse.Button != tea.MouseLeft {
		return m, nil
	}
	if m.overlay != nil || m.picker != nil || m.finder != nil {
		return m.handleModalMouse(mouse)
	}

	if mouse.Y == 1 {
		if mode, ok := m.modeAtX(mouse.X); ok {
			return m.activateMode(mode)
		}
		return m, nil
	}
	if mouse.Y < m.bodyTop() || mouse.Y >= m.bodyTop()+m.bodyHeightForMouse() {
		return m, nil
	}
	if m.mode == ModeGrades {
		return m.handleGradesMouse(mouse)
	}
	if m.mode == ModeExtras {
		return m.handleExtrasMouse(mouse)
	}
	return m.handleListMouse(mouse)
}

// acceptWheel coalesces the burst of wheel events some terminals emit for a
// single physical notch. Without this, one notch can advance several rows.
func (m Model) acceptWheel(direction int) (Model, bool) {
	now := time.Now()
	if direction == m.lastWheelDir && !m.lastWheelAt.IsZero() &&
		now.Sub(m.lastWheelAt) < mouseWheelCoalesce {
		return m, false
	}
	m.lastWheelAt = now
	m.lastWheelDir = direction
	return m, true
}

func (m Model) handleMouseWheel(delta int, mouse tea.Mouse) (tea.Model, tea.Cmd) {
	if m.overlay != nil {
		m.overlay.Offset += delta * mouseWheelStep
		m.clampOverlayOffset()
		return m, nil
	}
	if m.picker != nil {
		m.picker.Cursor += delta
		if m.picker.Cursor < 0 {
			m.picker.Cursor = 0
		}
		if m.picker.Cursor >= len(m.picker.Items) {
			m.picker.Cursor = len(m.picker.Items) - 1
		}
		return m, nil
	}
	if m.finder != nil {
		m.finder.Cursor += delta
		m.clampFinderCursor()
		return m, nil
	}

	if mouse.Y < m.bodyTop() || mouse.Y >= m.bodyTop()+m.bodyHeightForMouse() {
		return m, nil
	}
	if m.mode == ModeGrades {
		return m.handleGradesWheel(delta, mouse)
	}

	leftWidth, _ := m.normalPaneWidths()
	if mouse.X < leftWidth {
		m.focus = FocusLeft
		m.moveLeft(delta * mouseWheelStep)
	} else {
		m.focus = FocusRight
		m.moveRight(delta * mouseWheelStep)
	}
	return m, nil
}

func (m Model) handleModalMouse(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	layout := m.modalLayout()
	if mouse.X < layout.x || mouse.X >= layout.x+layout.width ||
		mouse.Y < layout.y || mouse.Y >= layout.y+layout.height {
		m.overlay = nil
		m.picker = nil
		m.finder = nil
		return m, nil
	}

	contentLine := mouse.Y - layout.contentY
	if contentLine < 0 || contentLine >= layout.contentHeight {
		return m, nil
	}
	if m.picker != nil {
		itemIndex := contentLine - pickerHeaderLines(m.picker)
		if itemIndex >= 0 && itemIndex < len(m.picker.Items) {
			m.picker.Cursor = itemIndex
			return m.confirmPicker()
		}
		return m, nil
	}
	if m.finder != nil {
		maxItems := 14
		if m.height > 0 && m.height-12 < maxItems {
			maxItems = m.height - 12
		}
		if maxItems < 3 {
			maxItems = 3
		}
		start := 0
		if m.finder.Cursor >= maxItems {
			start = m.finder.Cursor - maxItems + 1
		}
		resultLine := 4
		if start > 0 {
			resultLine++
		}
		matchIndex := start + contentLine - resultLine
		if matchIndex >= 0 && matchIndex < len(m.finder.Matches) {
			m.finder.Cursor = matchIndex
			return m.confirmFinder()
		}
	}
	return m, nil
}

type modalLayout struct {
	x             int
	y             int
	width         int
	height        int
	contentX      int
	contentY      int
	contentHeight int
}

func (m Model) modalLayout() modalLayout {
	bodyHeight := m.bodyHeightForMouse()
	boxWidth := min(104, m.width-4)
	boxHeight := min(36, bodyHeight-2)
	if boxWidth < 30 {
		boxWidth = m.width
	}
	if boxHeight < 8 {
		boxHeight = bodyHeight
	}
	return modalLayout{
		x:             (m.width - boxWidth) / 2,
		y:             m.bodyTop() + (bodyHeight-boxHeight)/2,
		width:         boxWidth,
		height:        boxHeight,
		contentX:      (m.width-boxWidth)/2 + 2,
		contentY:      m.bodyTop() + (bodyHeight-boxHeight)/2 + 2,
		contentHeight: boxHeight - 3,
	}
}

func (m Model) activateMode(mode Mode) (tea.Model, tea.Cmd) {
	if m.mode == mode {
		return m, nil
	}
	return m.switchMode(mode)
}

func (m Model) modeAtX(x int) (Mode, bool) {
	type segment struct {
		mode  Mode
		start int
		end   int
	}
	labels := []struct {
		mode  Mode
		label string
	}{
		{ModeCorrections, "1 corrections"},
		{ModeTests, "2 tests"},
		{ModeGrades, "3 grades"},
		{ModeSingleGrades, "4 singles"},
		{ModeExtras, "5 extras"},
	}
	segments := make([]segment, 0, len(labels))
	cursor := 0
	for index, item := range labels {
		if index > 0 {
			cursor += 3
		}
		width := len([]rune(item.label)) + 2
		segments = append(segments, segment{mode: item.mode, start: cursor, end: cursor + width})
		cursor += width
	}
	for _, item := range segments {
		if x >= item.start && x < item.end {
			return item.mode, true
		}
	}
	return 0, false
}

func (m Model) normalPaneWidths() (int, int) {
	leftWidth := m.width * 44 / 100
	if leftWidth < 36 {
		leftWidth = 36
	}
	if leftWidth > m.width-34 {
		leftWidth = m.width - 34
	}
	if leftWidth < 24 {
		leftWidth = 24
	}
	rightWidth := m.width - leftWidth - 1
	if rightWidth < 20 {
		rightWidth = 20
	}
	return leftWidth, rightWidth
}

func (m Model) handleListMouse(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	height := m.bodyHeightForMouse()
	leftWidth, _ := m.normalPaneWidths()
	contentY := m.bodyTop() + 2
	row := mouse.Y - contentY
	if row < 0 {
		return m, nil
	}

	if mouse.X < leftWidth {
		listHeight := height - 3
		index := selectableItemAt(m.leftItems(), m.leftCursor, listHeight, row)
		if index < 0 {
			return m, nil
		}
		if index == m.leftCursor && m.focus == FocusLeft {
			if m.rightCount() > 0 {
				m.pushHistory()
				m.focus = FocusRight
			}
			return m, nil
		}
		m.focus = FocusLeft
		m.leftCursor = index
		m.rightCursor = 0
		m.clampCursors()
		return m, nil
	}

	bodyRows := height - 3
	detail := m.detailLines()
	maxDetail := bodyRows - 3
	if maxDetail > 7 {
		maxDetail = 7
	}
	if maxDetail < 2 {
		maxDetail = 2
	}
	if len(detail) > maxDetail {
		detail = detail[:maxDetail]
	}
	listStart := len(detail) + 1
	listHeight := bodyRows - len(detail) - 1
	if listHeight < 2 {
		listHeight = 2
	}
	listRow := row - listStart
	if listRow < 0 || listRow >= listHeight {
		return m, nil
	}
	index := selectableItemAt(m.rightItems(), m.rightCursor, listHeight, listRow)
	if index < 0 {
		return m, nil
	}
	if index == m.rightCursor && m.focus == FocusRight {
		if m.mode == ModeSingleGrades {
			return m.openSelectedSingleGradeEditor()
		}
		return m.openCorrection()
	}
	m.focus = FocusRight
	m.rightCursor = index
	m.clampCursors()
	return m, nil
}

func selectableItemAt(items []viewItem, cursor, height, row int) int {
	if height <= 0 || row < 0 || row >= height {
		return -1
	}
	type itemRange struct {
		index int
		start int
		end   int
	}
	ranges := make([]itemRange, 0)
	line := 0
	selectableIndex := 0
	selectedStart := -1
	selectedEnd := -1
	for _, item := range items {
		index := -1
		if item.selectable {
			index = selectableIndex
			selectableIndex++
		}
		start := line
		line += len(item.lines)
		end := line
		if index >= 0 {
			ranges = append(ranges, itemRange{index: index, start: start, end: end})
		}
		if index == cursor {
			selectedStart = start
			selectedEnd = end
		}
	}

	offset := 0
	if selectedStart >= 0 {
		offset = selectedStart - height/2
		if selectedEnd-selectedStart > height {
			offset = selectedStart
		}
	}
	maxOffset := line - height
	if maxOffset < 0 {
		maxOffset = 0
	}
	if offset > maxOffset {
		offset = maxOffset
	}
	if offset < 0 {
		offset = 0
	}

	target := offset + row
	for _, item := range ranges {
		if target >= item.start && target < item.end {
			return item.index
		}
	}
	return -1
}

func (m Model) handleGradesMouse(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	data := m.gradeData()
	if len(data.Classes) == 0 {
		return m, nil
	}
	class := data.Classes[0]
	if m.gradesClass >= 0 && m.gradesClass < len(data.Classes) {
		class = data.Classes[m.gradesClass]
	}

	statsWidth := 0
	if m.gradesPanelOpen && m.width >= 72 {
		statsWidth = 30
		if m.width < 100 {
			statsWidth = 25
		}
	}
	calendarWidth := m.width
	if statsWidth > 0 {
		calendarWidth = m.width - statsWidth - 1
		if calendarWidth < 40 {
			calendarWidth = m.width
			statsWidth = 0
		}
	}

	bar := m.renderGradeClassBar(data.Classes, class.Name, calendarWidth)
	barHeight := lipgloss.Height(bar)
	barY := m.bodyTop() + 1
	if mouse.Y == barY && mouse.X < calendarWidth {
		if index, ok := gradeClassAtX(data.Classes, class.Name, mouse.X); ok {
			if index != m.gradesClass {
				m.gradesClass = index
				m.gradesRow = 0
				m.gradesMonth = 0
				m.gradesCard = 0
				m.clampGradeCursors()
				m.setStatus("class · "+m.gradeClassName(), false)
			}
		}
		return m, nil
	}

	calendarHeight := m.bodyHeightForMouse() - 1 - barHeight
	if calendarHeight < 6 {
		calendarHeight = 6
	}
	calendarY := m.bodyTop() + 1 + barHeight
	if mouse.X >= calendarWidth || mouse.Y < calendarY || mouse.Y >= calendarY+calendarHeight {
		return m, nil
	}
	return m.handleGradeCalendarClick(class, calendarWidth, calendarHeight, calendarY, mouse)
}

func (m Model) handleGradeCalendarClick(class gradeClassData, width, height, originY int, mouse tea.Mouse) (tea.Model, tea.Cmd) {
	layout, ok := m.gradeCalendarLayout(class, width, height)
	if !ok {
		return m, nil
	}
	contentX := 2
	contentY := originY + 2
	if mouse.X < contentX || mouse.X >= contentX+layout.innerWidth {
		return m, nil
	}
	row := mouse.Y - contentY
	if row < 2 {
		return m, nil
	}
	studentRow := layout.rowStart + (row - 2)
	if studentRow < layout.rowStart || studentRow >= layout.rowEnd {
		return m, nil
	}

	relativeX := mouse.X - contentX
	if relativeX < layout.numberWidth {
		m.gradesRow = studentRow
		m.gradesCard = 0
		m.clampGradeCursors()
		return m, nil
	}
	relativeX -= layout.numberWidth
	if relativeX < layout.nameWidth {
		m.gradesRow = studentRow
		m.gradesCard = 0
		m.clampGradeCursors()
		return m, nil
	}
	monthX := relativeX - layout.nameWidth - gradeNameGap
	if monthX < 0 {
		return m, nil
	}
	cursor := 0
	for _, column := range layout.columns {
		if monthX >= cursor && monthX < cursor+column.width {
			events := m.gradeEvents(class.Students[studentRow], column.month.Key)
			cardIndex := -1
			groupLeft := (column.width - column.groupWidth) / 2
			if groupLeft < 0 {
				groupLeft = 0
			}
			groupX := monthX - cursor
			if groupX >= groupLeft && groupX < groupLeft+column.groupWidth {
				subX := groupX - groupLeft
				subCursor := 0
				for cohortIndex, cohortColumn := range column.cohorts {
					if cohortIndex > 0 {
						subCursor += gradeCohortGap
					}
					if subX >= subCursor && subX < subCursor+cohortColumn.width {
						slots := gradeCardSlots(events, cohortColumn.cohort.Key)
						cardX := subX - subCursor
						cursor := 0
						for _, slot := range slots {
							if cardX >= cursor && cardX < cursor+slot.width {
								cardIndex = slot.index
								break
							}
							cursor += slot.width + gradeCardGap
						}
						break
					}
					subCursor += cohortColumn.width
				}
			}

			selected := studentRow == m.gradesRow &&
				column.index == m.gradesMonth &&
				cardIndex >= 0 &&
				cardIndex == m.gradesCard
			if selected {
				return m.openGradeCorrectionFile()
			}
			m.gradesRow = studentRow
			m.gradesMonth = column.index
			if cardIndex >= 0 {
				m.gradesCard = cardIndex
			} else {
				m.gradesCard = 0
			}
			m.clampGradeCursors()
			return m, nil
		}
		cursor += column.width + gradeMonthGap
	}

	m.gradesRow = studentRow
	m.gradesCard = 0
	m.clampGradeCursors()
	return m, nil
}

func (m Model) handleGradesWheel(delta int, mouse tea.Mouse) (tea.Model, tea.Cmd) {
	data := m.gradeData()
	if len(data.Classes) == 0 {
		return m, nil
	}
	class := data.Classes[0]
	if m.gradesClass >= 0 && m.gradesClass < len(data.Classes) {
		class = data.Classes[m.gradesClass]
	}
	barHeight := lipgloss.Height(m.renderGradeClassBar(data.Classes, class.Name, m.width))
	statsWidth := 0
	if m.gradesPanelOpen && m.width >= 72 {
		statsWidth = 30
		if m.width < 100 {
			statsWidth = 25
		}
	}
	calendarWidth := m.width
	if statsWidth > 0 {
		calendarWidth = m.width - statsWidth - 1
		if calendarWidth < 40 {
			calendarWidth = m.width
			statsWidth = 0
		}
	}
	if statsWidth > 0 && mouse.X >= calendarWidth {
		return m, nil
	}
	if mouse.Y < m.bodyTop()+1+barHeight {
		return m, nil
	}
	m.moveGradeStudent(delta * mouseWheelStep)
	return m, nil
}

func gradeClassAtX(classes []gradeClassData, selected string, x int) (int, bool) {
	cursor := len([]rune("CLASSES"))
	for index, class := range classes {
		cursor += 2
		width := len([]rune(class.Name)) + 2
		if x >= cursor && x < cursor+width {
			return index, true
		}
		cursor += width
	}
	return 0, false
}
