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
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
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
	groupLeft := (column.width - column.groupWidth) / 2
	cardLeft := (cohort.width - gradeCardWidth) / 2
	x := 2 + layout.nameWidth + gradeNameGap + groupLeft + cardLeft + 2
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
	next, _ = m.Update(click)
	m = next.(Model)
	if m.mode != ModeCorrections {
		t.Fatalf("second click mode = %v, want corrections", m.mode)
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
	if m.leftCursor == 0 {
		t.Fatal("wheel should move the list cursor")
	}
}
