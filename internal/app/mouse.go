package app

import tea "github.com/charmbracelet/bubbletea"

const (
	appHeaderHeight = 2
	appFooterHeight = 2
	mouseWheelStep  = 3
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
	if msg.Button == tea.MouseButtonWheelUp {
		return m.handleMouseWheel(-1, msg)
	}
	if msg.Button == tea.MouseButtonWheelDown {
		return m.handleMouseWheel(1, msg)
	}
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	if m.overlay != nil || m.picker != nil || m.finder != nil {
		return m.handleModalMouse(msg)
	}

	if msg.Y == 1 {
		if mode, ok := m.modeAtX(msg.X); ok {
			return m.activateMode(mode)
		}
		return m, nil
	}
	if msg.Y < m.bodyTop() || msg.Y >= m.bodyTop()+m.bodyHeightForMouse() {
		return m, nil
	}
	if m.mode == ModeGrades {
		return m.handleGradesMouse(msg)
	}
	return m.handleListMouse(msg)
}

func (m Model) handleMouseWheel(delta int, msg tea.MouseMsg) (tea.Model, tea.Cmd) {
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

	if msg.Y < m.bodyTop() || msg.Y >= m.bodyTop()+m.bodyHeightForMouse() {
		return m, nil
	}
	if m.mode == ModeGrades {
		return m.handleGradesWheel(delta)
	}

	leftWidth, _ := m.normalPaneWidths()
	if msg.X < leftWidth {
		m.focus = FocusLeft
		m.moveLeft(delta * mouseWheelStep)
	} else {
		m.focus = FocusRight
		m.moveRight(delta * mouseWheelStep)
	}
	return m, nil
}

func (m Model) handleModalMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	return m, nil
}

func (m Model) activateMode(mode Mode) (tea.Model, tea.Cmd) {
	if m.mode == mode {
		return m, nil
	}
	m.pushHistory()
	switch mode {
	case ModeTests:
		m.mode = ModeTests
		m.focus = FocusLeft
		m.leftCursor = 0
		m.rightCursor = 0
		m.clampCursors()
		m.setStatus("tests", false)
	case ModeGrades:
		m.mode = ModeGrades
		m.focus = FocusLeft
		m.clampGradeCursors()
		m.setStatus("grades", false)
	default:
		m.mode = ModeCorrections
		m.focus = FocusLeft
		m.leftCursor = 0
		m.rightCursor = 0
		m.clampCursors()
		m.setStatus("corrections", false)
	}
	return m, nil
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
	}
	segments := make([]segment, 0, len(labels))
	cursor := 0
	for index, item := range labels {
		if index > 0 {
			cursor += 3
		}
		width := len([]rune(item.label))
		if m.mode == item.mode {
			width += 2
		}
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

func (m Model) handleListMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	height := m.bodyHeightForMouse()
	leftWidth, _ := m.normalPaneWidths()
	contentY := m.bodyTop() + 2
	row := msg.Y - contentY
	if row < 0 {
		return m, nil
	}

	if msg.X < leftWidth {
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

func (m Model) handleGradesMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	return m, nil
}

func (m Model) handleGradesWheel(delta int) (tea.Model, tea.Cmd) {
	return m, nil
}
