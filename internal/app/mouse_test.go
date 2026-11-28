package app

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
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
