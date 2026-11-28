package app

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
)

func materialeStudent(slug, name, class, cohort string) materiale.Student {
	return materiale.Student{
		Slug:        slug,
		DisplayName: name,
		Class:       class,
		Cohort:      cohort,
		Valid:       true,
	}
}

func TestNormalizeGrade(t *testing.T) {
	cases := []struct {
		total float64
		want  float64
	}{
		{0, 3},
		{27.5, 4.75},
		{55, 6.5},
		{110, 10},
		{200, 10},
	}
	for _, test := range cases {
		got, ok := normalizeGrade(f64ptr(test.total), 110, 3, 10)
		if !ok {
			t.Fatalf("normalizeGrade(%v) not ok", test.total)
		}
		if diff := got - test.want; diff > 0.0001 || diff < -0.0001 {
			t.Fatalf("normalizeGrade(%v) = %v, want %v", test.total, got, test.want)
		}
	}
	if _, ok := normalizeGrade(nil, 110, 3, 10); ok {
		t.Fatal("nil total should not produce a grade")
	}
}

func TestGradeStats(t *testing.T) {
	events := []gradeEvent{
		{Grade: 6, HasGrade: true},
		{Grade: 8, HasGrade: true},
		{Grade: 5, HasGrade: true},
		{Grade: 10, HasGrade: true, Lode: true},
	}
	stats := computeGradeStats(events)
	if stats.Count != 4 {
		t.Fatalf("count = %d", stats.Count)
	}
	if stats.Average != 7.25 {
		t.Fatalf("average = %v", stats.Average)
	}
	if stats.Min != 5 || stats.Max != 10 {
		t.Fatalf("min/max = %v/%v", stats.Min, stats.Max)
	}
	if stats.Failing != 1 {
		t.Fatalf("failing = %d", stats.Failing)
	}
	if stats.Lode != 1 {
		t.Fatalf("lode = %d", stats.Lode)
	}
}

func selectGradesStudent(m *Model, slug string) {
	class, ok := m.selectedGradeClass()
	if !ok {
		return
	}
	for index, student := range class.Students {
		if student.Slug == slug {
			m.gradesRow = index
			return
		}
	}
}

func TestGradesViewRenders(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.width = 150
	m.height = 45
	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()

	out := m.View()
	for _, expected := range []string{
		"3 grades", "CLASSES", "Grades · 2c", "STUDENT",
		"Mezzena Nicolò", "STUDENT STATS", "Average",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("grades view does not contain %q\n%s", expected, out)
		}
	}

	next, _ := m.Update(key("l"))
	m = next.(Model)
	if m.overlay == nil {
		t.Fatal("l should open the legend")
	}
	if !strings.Contains(m.View(), "Legend · 2c") {
		t.Fatalf("legend overlay missing\n%s", m.View())
	}
	next, _ = m.Update(key("l"))
	m = next.(Model)
	if m.overlay != nil {
		t.Fatal("l should close the legend too")
	}
}

func TestGradesDataMarksOverrideAndDate(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = sampleState()
	m.loaded = true
	m.clampGradeCursors()

	class, ok := m.selectedGradeClass()
	if !ok || class.Name != "2c" {
		t.Fatalf("class = %+v", class)
	}
	if len(class.AllMonths) != 1 || class.AllMonths[0].Key != "2026-10" {
		t.Fatalf("months = %+v", class.AllMonths)
	}
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()
	student, ok := m.selectedGradeStudent()
	if !ok {
		t.Fatal("expected a student")
	}
	events := m.gradeEvents(student, "2026-10")
	if len(events) != 1 {
		t.Fatalf("events = %+v", events)
	}
	if !events[0].Override {
		t.Fatal("expected the override marker")
	}
	if got := formatGradeEvent(events[0]); got != "5.5" {
		t.Fatalf("grade = %q, want 5.5", got)
	}
}

func TestGradesViewSurvivesSizes(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 14}, {200, 60}} {
		m := navigationModel()
		m.mode = ModeGrades
		m.width = size[0]
		m.height = size[1]
		m.clampGradeCursors()
		if strings.TrimSpace(m.View()) == "" {
			t.Fatalf("empty grades view at %dx%d", size[0], size[1])
		}
		m.gradesStatsOpen = false
		if strings.TrimSpace(m.View()) == "" {
			t.Fatalf("empty grades view without stats at %dx%d", size[0], size[1])
		}
	}
}

func TestGradesCalendarLinesStayAligned(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	state := sampleState()
	state.Cohorts[0].Students = append(state.Cohorts[0].Students, materialeStudent(
		"long-name", "Lunghissimo Nome Cognome Davvero Troppo Lungo", "2c", "prova-1",
	))
	m.state = state
	m.loaded = true
	m.mode = ModeGrades
	m.clampGradeCursors()
	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("expected a class")
	}

	out := m.renderGradeCalendar(class, 100, 24)
	for _, line := range strings.Split(out, "\n") {
		if got := lipgloss.Width(line); got != 100 {
			t.Fatalf("calendar line width = %d, want 100: %q", got, line)
		}
	}
}

func TestGradesStatsPanelToggle(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()

	if !m.gradesStatsOpen {
		t.Fatal("stats panel should start open")
	}
	next, _ := m.Update(key("s"))
	m = next.(Model)
	if m.gradesStatsOpen {
		t.Fatal("stats panel should close")
	}
	if strings.Contains(m.View(), "STUDENT STATS") {
		t.Fatal("closed stats panel should not render")
	}
}

func TestGradesJumpToCorrection(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()

	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("expected a class")
	}
	for index, student := range class.Students {
		if student.Slug == "mezzena-nicolò" {
			m.gradesRow = index
			break
		}
	}
	m.clampGradeCursors()

	next, _ := m.Update(key("enter"))
	m = next.(Model)
	if m.mode != ModeCorrections {
		t.Fatalf("mode = %v, want corrections", m.mode)
	}
	if m.focus != FocusRight {
		t.Fatalf("focus = %v, want right", m.focus)
	}
	student := m.selectedStudent()
	if student == nil || student.Slug != "mezzena-nicolò" {
		t.Fatalf("selected student = %+v", student)
	}
}
