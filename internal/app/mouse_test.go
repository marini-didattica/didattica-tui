package app

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"didattica-tui/internal/config"
)

func TestMouseHeaderSwitchesMode(t *testing.T) {
	m := navigationModel()
	next, _ := m.Update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      18,
		Y:      1,
	})
	m = next.(Model)
	if m.mode != ModeTests {
		t.Fatalf("mode = %v, want tests", m.mode)
	}
}

func TestMouseSelectsAndOpensGrade(t *testing.T) {
	state := sampleState()
	state.Cohorts[0].Students[0].CorrectionPath = strptr("correction.json")
	state.Cohorts[0].Students[0].CorrectionSource = strptr("correction source")
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = state
	m.loaded = true
	m.width = 150
	m.height = 45
	m.mode = ModeGrades
	m.clampGradeCursors()

	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("expected a class")
	}
	row := 0
	for index, student := range class.Students {
		if student.Slug == "mezzena-nicolò" {
			row = index
			break
		}
	}
	barHeight := lipgloss.Height(m.renderGradeClassBar(m.gradeData().Classes, class.Name, m.width))
	calendarHeight := m.bodyHeightForMouse() - barHeight
	calendarWidth := m.width - 30 - 1
	layout, ok := m.gradeCalendarLayout(class, calendarWidth, calendarHeight)
	if !ok || len(layout.columns) == 0 || len(layout.columns[0].cohorts) == 0 {
		t.Fatal("expected a grade column")
	}
	column := layout.columns[0]
	cohort := column.cohorts[0]
	events := m.gradeEvents(class.Students[row], column.month.Key)
	slots := gradeCardSlots(events, cohort.cohort.Key)
	if len(slots) == 0 {
		t.Fatal("expected a grade card")
	}
	groupLeft := (column.width - column.groupWidth) / 2
	cardLeft := (cohort.width - gradeSlotsWidth(slots)) / 2
	x := 2 + layout.nameWidth + gradeNameGap + groupLeft + cardLeft + slots[0].width/2
	y := m.bodyTop() + barHeight + 2 + 2 + (row - layout.rowStart)
	click := tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      x,
		Y:      y,
	}

	next, _ := m.Update(click)
	m = next.(Model)
	if m.gradesRow != row {
		t.Fatalf("clicked row = %d, want %d", m.gradesRow, row)
	}
	next, cmd := m.Update(click)
	m = next.(Model)
	if cmd == nil {
		t.Fatalf("second click should open the correction, status = %q", m.status)
	}
	if m.mode != ModeGrades {
		t.Fatalf("second click mode = %v, want grades", m.mode)
	}
}

func TestMouseSelectsPickerItem(t *testing.T) {
	m := navigationModel()
	next, _ := m.Update(key(","))
	m = next.(Model)
	if m.picker == nil {
		t.Fatal("expected the sort picker")
	}
	layout := m.modalLayout()
	click := tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      layout.contentX + 2,
		Y:      layout.contentY + 3,
	}
	next, _ = m.Update(click)
	m = next.(Model)
	if m.picker != nil {
		t.Fatal("click should confirm the picker")
	}
	if m.sortFor(FocusLeft) != SortNameDesc {
		t.Fatalf("sort = %v, want name descending", m.sortFor(FocusLeft))
	}
}

func TestMouseSelectsFinderResult(t *testing.T) {
	m := navigationModel()
	m.mode = ModeTests
	m.focus = FocusLeft
	next, _ := m.Update(key("/"))
	m = next.(Model)
	if m.finder == nil {
		t.Fatal("expected the finder")
	}
	layout := m.modalLayout()
	click := tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
		X:      layout.contentX + 2,
		Y:      layout.contentY + 4,
	}
	next, _ = m.Update(click)
	m = next.(Model)
	if m.finder != nil {
		t.Fatal("click should confirm the finder result")
	}
}

func TestMouseWheelMovesFocusedList(t *testing.T) {
	m := navigationModel()
	m.mode = ModeTests
	m.focus = FocusLeft
	m.leftCursor = 0
	next, _ := m.Update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonWheelDown,
		X:      2,
		Y:      4,
	})
	m = next.(Model)
	if m.leftCursor != 1 {
		t.Fatalf("leftCursor = %d, want 1", m.leftCursor)
	}
	next, _ = m.Update(tea.MouseMsg{
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonWheelDown,
		X:      2,
		Y:      4,
	})
	m = next.(Model)
	if m.leftCursor != 1 {
		t.Fatalf("wheel burst moved cursor to %d, want 1", m.leftCursor)
	}
}
