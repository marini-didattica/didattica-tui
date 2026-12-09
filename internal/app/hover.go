package app

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type hoverKind int

const (
	hoverNone hoverKind = iota
	hoverModeTab
	hoverListLeft
	hoverListRight
	hoverGradeClass
	hoverGradeCell
	hoverExtrasClass
)

type hoverState struct {
	active bool
	kind   hoverKind
	mode   Mode
	focus  Focus
	index  int
	row    int
	month  int
	card   int
}

func (m Model) headerHover() (Mode, bool) {
	if !m.hover.active || m.hover.kind != hoverModeTab {
		return 0, false
	}
	return m.hover.mode, true
}

func (m Model) listHover(focus Focus) int {
	if !m.hover.active || m.hover.kind == hoverNone || m.hover.mode != m.mode || m.hover.focus != focus {
		return -1
	}
	if focus == FocusLeft && m.hover.kind == hoverListLeft {
		return m.hover.index
	}
	if focus == FocusRight && m.hover.kind == hoverListRight {
		return m.hover.index
	}
	return -1
}

func (m Model) gradeClassHover() int {
	if !m.hover.active || m.hover.kind != hoverGradeClass {
		return -1
	}
	return m.hover.index
}

func (m Model) gradeCellHover() (row, month, card int, ok bool) {
	if !m.hover.active || m.hover.kind != hoverGradeCell {
		return 0, 0, 0, false
	}
	return m.hover.row, m.hover.month, m.hover.card, true
}

func (m Model) extrasClassHover() int {
	if !m.hover.active || m.hover.kind != hoverExtrasClass {
		return -1
	}
	return m.hover.index
}

func (m Model) handleHoverMouse(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	hover := hoverState{}
	if m.overlay != nil || m.picker != nil || m.finder != nil || m.input != nil {
		m.hover = hover
		return m, nil
	}
	if mouse.Y == 1 {
		if mode, ok := m.modeAtX(mouse.X); ok {
			hover = hoverState{active: true, kind: hoverModeTab, mode: mode}
		}
		m.hover = hover
		return m, nil
	}
	if mouse.Y < m.bodyTop() || mouse.Y >= m.bodyTop()+m.bodyHeightForMouse() {
		m.hover = hover
		return m, nil
	}

	switch m.mode {
	case ModeExtras:
		if index, ok := m.extrasChipAt(mouse); ok {
			hover = hoverState{active: true, kind: hoverExtrasClass, mode: m.mode, index: index}
		}
	case ModeGrades:
		hover = m.gradeHoverAt(mouse)
	default:
		hover = m.listHoverAt(mouse)
	}
	m.hover = hover
	return m, nil
}

func (m Model) listHoverAt(mouse tea.Mouse) hoverState {
	height := m.bodyHeightForMouse()
	leftWidth, _ := m.normalPaneWidths()
	contentY := m.bodyTop() + 2
	row := mouse.Y - contentY
	if row < 0 {
		return hoverState{}
	}

	if mouse.X < leftWidth {
		listHeight := height - 3
		index := selectableItemAt(m.leftItems(), m.leftCursor, listHeight, row)
		if index >= 0 {
			return hoverState{active: true, kind: hoverListLeft, mode: m.mode, focus: FocusLeft, index: index}
		}
		return hoverState{}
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
		return hoverState{}
	}
	index := selectableItemAt(m.rightItems(), m.rightCursor, listHeight, listRow)
	if index < 0 {
		return hoverState{}
	}
	return hoverState{active: true, kind: hoverListRight, mode: m.mode, focus: FocusRight, index: index}
}

func (m Model) gradeHoverAt(mouse tea.Mouse) hoverState {
	data := m.gradeData()
	if len(data.Classes) == 0 {
		return hoverState{}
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
	barHeight := lipgloss.Height(m.renderGradeClassBar(data.Classes, class.Name, calendarWidth))
	barY := m.bodyTop() + 1
	if mouse.Y == barY && mouse.X < calendarWidth {
		if index, ok := gradeClassAtX(data.Classes, class.Name, mouse.X); ok {
			return hoverState{active: true, kind: hoverGradeClass, mode: ModeGrades, index: index}
		}
		return hoverState{}
	}
	calendarHeight := m.bodyHeightForMouse() - 1 - barHeight
	if calendarHeight < 6 {
		calendarHeight = 6
	}
	calendarY := m.bodyTop() + 1 + barHeight
	if mouse.X >= calendarWidth || mouse.Y < calendarY || mouse.Y >= calendarY+calendarHeight {
		return hoverState{}
	}
	hit, ok := m.gradeCalendarHit(class, calendarWidth, calendarHeight, calendarY, mouse)
	if !ok {
		return hoverState{}
	}
	return hoverState{
		active: true,
		kind:   hoverGradeCell,
		mode:   ModeGrades,
		row:    hit.StudentRow,
		month:  hit.Month,
		card:   hit.Card,
	}
}

type gradeCalendarHit struct {
	StudentRow int
	Month      int
	Card       int
	OnName     bool
}

func (m Model) gradeCalendarHit(class gradeClassData, width, height, originY int, mouse tea.Mouse) (gradeCalendarHit, bool) {
	layout, ok := m.gradeCalendarLayout(class, width, height)
	if !ok {
		return gradeCalendarHit{}, false
	}
	contentX := 2
	contentY := originY + 2
	if mouse.X < contentX || mouse.X >= contentX+layout.innerWidth {
		return gradeCalendarHit{}, false
	}
	row := mouse.Y - contentY
	if row < 2 {
		return gradeCalendarHit{}, false
	}
	studentRow := layout.rowStart + (row - 2)
	if studentRow < layout.rowStart || studentRow >= layout.rowEnd {
		return gradeCalendarHit{}, false
	}

	relativeX := mouse.X - contentX
	if relativeX < layout.numberWidth {
		return gradeCalendarHit{StudentRow: studentRow, Card: -1, OnName: true}, true
	}
	relativeX -= layout.numberWidth
	if relativeX < layout.nameWidth {
		return gradeCalendarHit{StudentRow: studentRow, Card: -1, OnName: true}, true
	}
	monthX := relativeX - layout.nameWidth - gradeNameGap
	if monthX < 0 {
		return gradeCalendarHit{}, false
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
			return gradeCalendarHit{StudentRow: studentRow, Month: column.index, Card: cardIndex}, true
		}
		cursor += column.width + gradeMonthGap
	}
	return gradeCalendarHit{}, false
}
