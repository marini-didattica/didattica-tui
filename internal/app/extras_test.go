package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"didattica-tui/internal/materiale"
)

func extrasTestModel(t *testing.T) Model {
	t.Helper()
	m := navigationModel()
	m.state.Roster = []materiale.RosterStudent{
		{Class: "1d", DisplayName: "Angeli Lorenzo"},
		{Class: "1d", DisplayName: "Barbaro Arturo"},
		{Class: "2c", DisplayName: "Mezzena Nicolò"},
	}
	m.mode = ModeExtras
	m.clampExtras()
	m.width = 120
	m.height = 40
	return m
}

func TestExtrasShowsClassesAndExtractsStudent(t *testing.T) {
	m := extrasTestModel(t)
	out := m.plainContent()
	for _, expected := range []string{"EXTRAS", "random student", "1d", "2c"} {
		if !strings.Contains(out, expected) {
			t.Fatalf("extras view missing %q\n%s", expected, out)
		}
	}

	m = press(m, "enter")
	if !m.extrasRandom.Running {
		t.Fatal("enter should start the random extraction")
	}
	if m.extrasRandom.Class != "1d" {
		t.Fatalf("class = %q, want 1d", m.extrasRandom.Class)
	}
	for tick := 0; tick < 40 && m.extrasRandom.Running; tick++ {
		m = update(m, extrasTickMsg{runID: m.extrasRandom.RunID})
	}
	if m.extrasRandom.Running || !m.extrasRandom.Settled {
		t.Fatalf("animation did not settle: %#v", m.extrasRandom)
	}
	if m.extrasRandom.Current != "Angeli Lorenzo" && m.extrasRandom.Current != "Barbaro Arturo" {
		t.Fatalf("extracted %q from the wrong class", m.extrasRandom.Current)
	}
	if out := m.plainContent(); !strings.Contains(out, m.extrasRandom.Current) {
		t.Fatalf("settled name not rendered\n%s", out)
	}
}

func TestExtrasMouseClickStartsExtraction(t *testing.T) {
	m := extrasTestModel(t)
	_, chips := m.extrasView(m.width - 4)
	if len(chips) == 0 {
		t.Fatal("no class chips")
	}
	chip := chips[0]
	x := 2 + chip.X + 1
	y := m.bodyTop() + 2 + chip.Line
	next, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: y})
	m = next.(Model)
	if !m.extrasRandom.Running {
		t.Fatalf("click did not start extraction: %#v", m.extrasRandom)
	}
	if m.extrasRandom.Class != chip.Name {
		t.Fatalf("extracting from %q, want %q", m.extrasRandom.Class, chip.Name)
	}
}

func TestExtrasHorizontalClassNavigation(t *testing.T) {
	m := extrasTestModel(t)
	if m.extrasClass != 0 {
		t.Fatalf("start class = %d, want 0", m.extrasClass)
	}
	m = press(m, "l")
	if m.extrasClass != 1 {
		t.Fatalf("after l class = %d, want 1", m.extrasClass)
	}
	m = press(m, "h")
	if m.extrasClass != 0 {
		t.Fatalf("after h class = %d, want 0", m.extrasClass)
	}
}

func TestBigTextRendersThreeRows(t *testing.T) {
	lines, ok := bigTextLines("AB", 24)
	if !ok {
		t.Fatal("expected big text to fit")
	}
	if len(lines) != 3 {
		t.Fatalf("lines = %d, want 3", len(lines))
	}
	width := lipgloss.Width(lines[0])
	for index, line := range lines {
		if got := lipgloss.Width(line); got != width {
			t.Fatalf("line %d width = %d, want %d", index, got, width)
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "▄▀▄") {
		t.Fatalf("block glyphs missing:\n%s", strings.Join(lines, "\n"))
	}
	if _, ok := bigTextLines("UN NOME MOLTO LUNGO", 10); ok {
		t.Fatal("big text should fall back when it does not fit")
	}
}

func TestHeaderTabsKeepWidth(t *testing.T) {
	idle := headerTab("1 corrections", false, false)
	hovered := headerTab("1 corrections", false, true)
	selected := headerTab("1 corrections", true, false)
	want := lipgloss.Width(idle)
	if lipgloss.Width(hovered) != want || lipgloss.Width(selected) != want {
		t.Fatalf("tab widths idle=%d hover=%d selected=%d", want, lipgloss.Width(hovered), lipgloss.Width(selected))
	}
}

func TestHoverTracksHeaderAndLists(t *testing.T) {
	m := navigationModel()
	next, _ := m.Update(tea.MouseMotionMsg{X: 18, Y: 1})
	m = next.(Model)
	if !m.hover.active || m.hover.kind != hoverModeTab || m.hover.mode != ModeTests {
		t.Fatalf("header hover = %#v, want tests tab", m.hover)
	}

	next, _ = m.Update(tea.MouseMotionMsg{X: 5, Y: m.bodyTop() + 3})
	m = next.(Model)
	if !m.hover.active || m.hover.kind != hoverListLeft || m.hover.index != 0 {
		t.Fatalf("list hover = %#v, want first left row", m.hover)
	}
}

func TestHoverTracksExtrasAndGrades(t *testing.T) {
	m := extrasTestModel(t)
	_, chips := m.extrasView(m.width - 4)
	chip := chips[1]
	next, _ := m.Update(tea.MouseMotionMsg{X: 2 + chip.X + 1, Y: m.bodyTop() + 2 + chip.Line})
	m = next.(Model)
	if !m.hover.active || m.hover.kind != hoverExtrasClass || m.hover.index != 1 {
		t.Fatalf("extras hover = %#v, want class 1", m.hover)
	}

	g := navigationModel()
	g.mode = ModeGrades
	g.clampGradeCursors()
	next, _ = g.Update(tea.MouseMotionMsg{X: 10, Y: g.bodyTop() + 1})
	g = next.(Model)
	if !g.hover.active || g.hover.kind != hoverGradeClass {
		t.Fatalf("grade class hover = %#v", g.hover)
	}
}
