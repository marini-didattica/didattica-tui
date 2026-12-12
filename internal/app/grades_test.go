package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"didattica-tui/internal/config"
	"didattica-tui/internal/materiale"
	"didattica-tui/internal/runner"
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

func TestFormatGradeEventMarksAdjustments(t *testing.T) {
	cases := []struct {
		event gradeEvent
		want  string
	}{
		{gradeEvent{Grade: 5.5, HasGrade: true}, "5.5"},
		{gradeEvent{Grade: 4, HasGrade: true, GradeAdjusted: "raised"}, "4.0↑"},
		{gradeEvent{Grade: 9, HasGrade: true, GradeAdjusted: "lowered"}, "9.0↓"},
		{gradeEvent{Grade: 8, HasGrade: true, GradeAdjusted: "override"}, "8.0"},
		{gradeEvent{Grade: 10, HasGrade: true, Lode: true}, "10L"},
	}
	for _, test := range cases {
		if got := formatGradeEvent(test.event); got != test.want {
			t.Fatalf("formatGradeEvent(%+v) = %q, want %q", test.event, got, test.want)
		}
	}
}

func TestGradeStats(t *testing.T) {
	events := []gradeEvent{
		{Grade: 6, HasGrade: true, CountInStats: true},
		{Grade: 8, HasGrade: true, CountInStats: true},
		{Grade: 5, HasGrade: true, CountInStats: true},
		{Grade: 10, HasGrade: true, Lode: true, CountInStats: true},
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

func TestRenderGradeCardUsesVariableWidth(t *testing.T) {
	cases := []struct {
		name  string
		event gradeEvent
		width int
		parts []string
	}{
		{name: "plain", event: gradeEvent{Grade: 5.5, HasGrade: true, CountInStats: true, Published: true}, width: gradeCardMinWidth},
		{name: "override", event: gradeEvent{Grade: 5.5, HasGrade: true, CountInStats: true, Published: true, Override: true}, width: gradeCardMinWidth, parts: []string{"🮇", "5.5"}},
		{name: "not counted", event: gradeEvent{Grade: 6, HasGrade: true, CountInStats: false, Published: true}, width: gradeCardMinWidth + 3, parts: []string{"6.0", "⊘"}},
		{name: "not published", event: gradeEvent{Grade: 6, HasGrade: true, CountInStats: true, Published: false}, width: gradeCardMinWidth, parts: []string{"6.0", "⡇"}},
		{name: "raised", event: gradeEvent{Grade: 4, HasGrade: true, CountInStats: true, Published: true, GradeAdjusted: "raised"}, width: gradeCardMinWidth + 3, parts: []string{"4.0", "↑"}},
		{name: "annotation", event: gradeEvent{Grade: 6, HasGrade: true, CountInStats: true, Published: true, Annotation: "nota"}, width: gradeCardMinWidth + 3, parts: []string{"6.0", "!"}},
		{name: "grade override", event: gradeEvent{Grade: 6, HasGrade: true, CountInStats: true, Published: true, GradeOverride: true}, width: gradeCardMinWidth + 3, parts: []string{"6.0", "◆"}},
		{name: "both markers", event: gradeEvent{Grade: 4, HasGrade: true, CountInStats: false, Published: true, GradeAdjusted: "raised"}, width: gradeCardMinWidth + 4, parts: []string{"4.0", "⊘", "↑"}},
		{name: "override and excluded", event: gradeEvent{Grade: 4, HasGrade: true, CountInStats: false, Published: true, Override: true}, width: gradeCardMinWidth + 3, parts: []string{"4.0", "🮇", "⊘"}},
	}
	for _, test := range cases {
		card := renderGradeCard(test.event, 0, false, false, false)
		if got := lipgloss.Width(card); got != test.width {
			t.Fatalf("%s card width = %d, want %d", test.name, got, test.width)
		}
		for _, part := range test.parts {
			if !strings.Contains(card, part) {
				t.Fatalf("%s card does not contain %q: %q", test.name, part, card)
			}
		}
	}
}

func TestGradeCellsAreLeftAligned(t *testing.T) {
	if got := gradeLeftCell("5.5", 8, false); got != "5.5     " {
		t.Fatalf("gradeLeftCell = %q, want right padding", got)
	}
}

func TestGradeMonthLayoutReservesWiderMarkerCards(t *testing.T) {
	key := gradeCohortKey("2c", "prova-1")
	month := "2026-10"
	class := gradeClassData{
		MonthCohorts: map[string][]gradeMonthCohort{
			month: {{Key: key, Slots: 1}},
		},
		Students: []gradeStudentData{
			{Events: map[string][]gradeEvent{
				month: {{Class: "2c", Cohort: "prova-1", Grade: 5, HasGrade: true, CountInStats: true, Published: true}},
			}},
			{Events: map[string][]gradeEvent{
				month: {{Class: "2c", Cohort: "prova-1", Grade: 4, HasGrade: true, CountInStats: false, Published: true, GradeAdjusted: "raised"}},
			}},
		},
	}

	columns := gradeMonthCohortLayouts(class, month)
	if len(columns) != 1 {
		t.Fatalf("columns = %d, want 1", len(columns))
	}
	if columns[0].width != gradeCardMinWidth+4 {
		t.Fatalf("column width = %d, want %d", columns[0].width, gradeCardMinWidth+4)
	}
}

func TestGradeStatsSkipsExcludedCorrections(t *testing.T) {
	events := []gradeEvent{
		{Grade: 6, HasGrade: true, CountInStats: true},
		{Grade: 10, HasGrade: true, CountInStats: false},
	}
	stats := computeGradeStats(events)
	if stats.Count != 1 || stats.Average != 6 {
		t.Fatalf("stats = %+v, want one counted grade", stats)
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

	out := m.plainContent()
	for _, expected := range []string{
		"3 grades", "CLASSES", "Grades · 2c", "STUDENT",
		"Mezzena Nicolò", "Grade details", "SELECTED TEST",
		"ANNOTATION", "Da recuperare oralmente",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("grades view does not contain %q\n%s", expected, out)
		}
	}
}

func additionalGradeState() materiale.State {
	state := sampleState()
	state.Cohorts = append(state.Cohorts, materiale.Cohort{
		Class:           "2c",
		Name:            "voto-intervento",
		Valid:           true,
		Manifest:        &materiale.Manifest{Date: strptr("2026-12-03"), Publish: true, Title: strptr("Voto di intervento")},
		CorrectionCount: 1,
		ClassSize:       2,
		Kind:            "additional",
		Title:           strptr("Voto di intervento"),
		Students: []materiale.Student{{
			Slug:          "mezzena-nicolò",
			DisplayName:   "Mezzena Nicolò",
			Class:         "2c",
			Cohort:        "voto-intervento",
			HasCorrection: true,
			Valid:         true,
			Grade:         f64ptr(10),
			GradeMax:      f64ptr(10),
			CountInStats:  true,
			Published:     true,
			Kind:          "additional",
			Date:          strptr("2026-12-03"),
			Linkable:      false,
		}},
	})
	return state
}

func TestCorrectionsViewShowsIndividualGrades(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = additionalGradeState()
	m.loaded = true
	m.width = 150
	m.height = 45
	m.mode = ModeCorrections
	m.leftCursor = m.cohortIndex("2c", "voto-intervento")
	m.clampCursors()

	out := m.plainContent()
	for _, expected := range []string{
		"2c / voto-intervento", "individual · 2026-12-03",
		"Voto di intervento", "voto 10.0/10", "no pdf",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("individual grade view does not contain %q\n%s", expected, out)
		}
	}
}

func TestGradesCalendarIncludesIndividualGrades(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = additionalGradeState()
	m.loaded = true
	m.width = 150
	m.height = 45
	m.mode = ModeGrades
	m.clampGradeCursors()

	data := m.gradeData()
	var found *gradeEvent
	for classIndex := range data.Classes {
		class := data.Classes[classIndex]
		if class.Name != "2c" {
			continue
		}
		for studentIndex := range class.Students {
			student := class.Students[studentIndex]
			if student.Slug != "mezzena-nicolò" {
				continue
			}
			for _, events := range student.Events {
				for eventIndex := range events {
					event := events[eventIndex]
					if event.Cohort == "voto-intervento" {
						found = &event
					}
				}
			}
		}
	}
	if found == nil {
		t.Fatal("individual grade event not found")
	}
	if found.Grade != 10 || found.TestName != "Voto di intervento" {
		t.Fatalf("individual grade event = %+v", *found)
	}
	if got := formatGradeEvent(*found); got != "10" {
		t.Fatalf("individual grade = %q, want 10", got)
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

func TestGradeLegendHasPanelBackground(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()
	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("no grade class")
	}
	legend := m.renderGradeLegend(class)
	if !strings.Contains(legend, "\x1b[48") {
		t.Fatalf("legend has no background: %q", legend)
	}
}

// The legend overlay is hidden until i is pressed, shows both the color map
// and the symbols, and floats inside the calendar pane without changing the
// layout below it.
func TestGradesLegendOverlay(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()

	if out := m.plainContent(); strings.Contains(out, "SYMBOLS") {
		t.Fatal("the legend must be hidden until i is pressed")
	}

	m = press(m, "i")
	if !m.gradesLegend {
		t.Fatal("i should toggle the legend on")
	}
	out := m.plainContent()
	for _, expected := range []string{
		"Legend", "COLORS", "prova-1", "2-prova-1",
		"SYMBOLS", "override test", "not counted in stats", "not published",
		"grade-only", "grade raised", "grade lowered", "annotation", "grade override",
	} {
		if !strings.Contains(out, expected) {
			t.Fatalf("the legend does not contain %q\n%s", expected, out)
		}
	}
	lines := strings.Split(out, "\n")
	width := 0
	for _, line := range lines {
		if lineWidth := lipgloss.Width(line); lineWidth > width {
			width = lineWidth
		}
	}
	if width > m.width {
		t.Fatalf("the legend made the view %d cells wide, want at most %d", width, m.width)
	}

	m = press(m, "i")
	if m.gradesLegend {
		t.Fatal("i should toggle the legend off")
	}
	if out := m.plainContent(); strings.Contains(out, "SYMBOLS") {
		t.Fatal("the legend must hide again")
	}
}

func TestCalendarReflectsManifestPublish(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()

	eventPublished := func() bool {
		data := m.gradeData()
		for _, class := range data.Classes {
			for _, student := range class.Students {
				for _, events := range student.Events {
					for _, event := range events {
						if event.Class == "2c" && event.Cohort == "prova-1" {
							return event.Published
						}
					}
				}
			}
		}
		return true
	}

	if !eventPublished() {
		t.Fatal("a published correction must not mark its vote unpublished")
	}

	// The per-correction publish override now drives the calendar marker.
	m.state.Tests[0].Attempts[0].Published = false
	if eventPublished() {
		t.Fatal("an unpublished correction must mark its vote as not published")
	}
	out := m.plainContent()
	if !strings.Contains(out, "⡇") {
		t.Fatalf("the calendar does not mark the unpublished vote\n%s", out)
	}
}

func TestGradesViewSurvivesSizes(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {60, 14}, {200, 60}} {
		m := navigationModel()
		m.mode = ModeGrades
		m.width = size[0]
		m.height = size[1]
		m.clampGradeCursors()
		if strings.TrimSpace(m.plainContent()) == "" {
			t.Fatalf("empty grades view at %dx%d", size[0], size[1])
		}
		m.gradesPanelOpen = false
		if strings.TrimSpace(m.plainContent()) == "" {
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

func TestGradesSidePanelToggle(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()

	if !m.gradesPanelOpen {
		t.Fatal("side panel should start open")
	}
	m = press(m, "ctrl+s")
	if m.gradesPanelOpen {
		t.Fatal("side panel should close")
	}
	m = press(m, "ctrl+s")
	if !m.gradesPanelOpen {
		t.Fatal("side panel should open again")
	}
	m = press(m, "ctrl+s")
	out := m.plainContent()
	if strings.Contains(out, "STUDENT STATS") || strings.Contains(out, "LEGEND") {
		t.Fatalf("closed side panel should not render\n%s", out)
	}
}

// gs compiles the cohort's stats.typ instead of toggling the details panel.
func TestGradesGSCompilesStats(t *testing.T) {
	m := navigationModel()
	m.state.Cohorts[0].StatsSource = "stats-source"
	m.mode = ModeGrades
	m.clampGradeCursors()

	m = press(m, "g", "s")
	if !strings.Contains(m.status, "compiling stats") {
		t.Fatalf("status = %q, want the stats compilation", m.status)
	}
	if !m.gradesPanelOpen {
		t.Fatal("gs must not toggle the details panel")
	}
}

func TestGradesNavigationKeys(t *testing.T) {
	state := sampleState()
	for index := 1; index <= 7; index++ {
		state.Cohorts[0].Students = append(state.Cohorts[0].Students, materialeStudent(
			"student-"+string(rune('a'+index)),
			"Studente "+string(rune('A'+index)),
			"2c",
			"prova-1",
		))
	}
	state.Cohorts = append(state.Cohorts, materiale.Cohort{
		Class:        "2c",
		Name:         "prova-2",
		Valid:        true,
		Manifest:     &materiale.Manifest{Date: strptr("2026-12-02")},
		TestName:     strptr("2-prova-2"),
		ManifestPath: "manifest.json",
		Students: []materiale.Student{
			materialeStudent("mezzena-nicolò", "Mezzena Nicolò", "2c", "prova-2"),
		},
	})
	state.Tests = append(state.Tests, materiale.Test{
		Name:  "2-prova-2",
		Valid: true,
		Sets: []materiale.Set{{
			Name:           "default",
			MaxPoints:      110,
			LaudeThreshold: 110,
		}},
		Attempts: []materiale.Attempt{{
			Class:       "2c",
			Cohort:      "prova-2",
			Slug:        "mezzena-nicolò",
			DisplayName: "Mezzena Nicolò",
			Set:         strptr("default"),
			Total:       f64ptr(55),
			MaxPoints:   f64ptr(110),
			GradeMax:    f64ptr(10),
			Valid:       true,
			Via:         "manifest",
		}},
	})

	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = state
	m.loaded = true
	m.width = 140
	m.height = 45
	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()

	m = update(m, key("L"))
	if m.gradesMonth != 1 {
		t.Fatalf("month after L = %d, want 1", m.gradesMonth)
	}
	m = update(m, key("l"))
	class, _ := m.selectedGradeClass()
	months := m.gradeMonths(class)
	if months[m.gradesMonth].Key != "2026-12" {
		t.Fatalf("month after l = %s, want 2026-12", months[m.gradesMonth].Key)
	}
	m = update(m, key("h"))
	if months[m.gradesMonth].Key != "2026-10" {
		t.Fatalf("month after h = %s, want 2026-10", months[m.gradesMonth].Key)
	}
	m = update(m, key("$"))
	if months[m.gradesMonth].Key != "2026-12" {
		t.Fatalf("month after $ = %s, want 2026-12", months[m.gradesMonth].Key)
	}
	m = update(m, key("0"))
	if months[m.gradesMonth].Key != "2026-10" {
		t.Fatalf("month after 0 = %s, want 2026-10", months[m.gradesMonth].Key)
	}

	m.gradesRow = 0
	m = update(m, key("J"))
	if m.gradesRow != 5 {
		t.Fatalf("row after J = %d, want 5", m.gradesRow)
	}
	m = update(m, key("K"))
	if m.gradesRow != 0 {
		t.Fatalf("row after K = %d, want 0", m.gradesRow)
	}
}

func movementState() materiale.State {
	state := materiale.State{Version: 1, Root: "/tmp/materiale"}
	add := func(name, slug, display string, grade float64) {
		state.Cohorts = append(state.Cohorts, materiale.Cohort{
			Class:           "2c",
			Name:            name,
			Valid:           true,
			Manifest:        &materiale.Manifest{Date: strptr("2026-12-01"), Publish: true},
			CorrectionCount: 1,
			ClassSize:       3,
			Kind:            "additional",
			Students: []materiale.Student{{
				Slug:          slug,
				DisplayName:   display,
				Class:         "2c",
				Cohort:        name,
				HasCorrection: true,
				Valid:         true,
				Grade:         f64ptr(grade),
				GradeMax:      f64ptr(10),
				CountInStats:  true,
				Published:     true,
				Kind:          "additional",
				Date:          strptr("2026-12-01"),
			}},
		})
	}
	add("alpha-1", "a", "Alpha", 6)
	add("alpha-2", "a", "Alpha", 7)
	add("alpha-3", "a", "Alpha", 8)
	add("beta-1", "b", "Beta", 5)
	add("gamma-1", "c", "Gamma", 6)
	add("gamma-2", "c", "Gamma", 9)
	return state
}

func TestGradeVerticalMovementKeepsColumn(t *testing.T) {
	m := New(config.Default(), "/tmp/materiale", nil)
	m.state = movementState()
	m.loaded = true
	m.mode = ModeGrades
	m.clampGradeCursors()

	selectGradesStudent(&m, "a")
	m.clampGradeCursors()
	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("expected a class")
	}
	for monthIndex, month := range m.gradeMonths(class) {
		if month.Key == "2026-12" {
			m.gradesMonth = monthIndex
			break
		}
	}
	m.gradesCard = 1
	m.clampGradeCursors()

	m.moveGradeStudent(1)
	if event, ok := m.selectedGradeEvent(); !ok || event.StudentSlug != "b" {
		t.Fatalf("expected beta after one move, got %+v", event)
	}
	m.moveGradeStudent(1)
	event, ok := m.selectedGradeEvent()
	if !ok || event.StudentSlug != "c" {
		t.Fatalf("expected gamma after two moves, got %+v", event)
	}
	if event.Grade != 9 {
		t.Fatalf("remembered column selected grade %v, want the second gamma grade (9)", event.Grade)
	}
}

func TestGradeIndividualActions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "voto-intervento.json")
	initial := `{
		"date": "2026-12-03",
		"title": "Voto di intervento",
		"telini-greta": [{"grade": 10}]
	}`
	if err := os.WriteFile(path, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	index := 0
	state := materiale.State{
		Version: 1,
		Root:    "/tmp/materiale",
		Cohorts: []materiale.Cohort{{
			Class:           "1c",
			Name:            "voto-intervento",
			Valid:           true,
			Manifest:        &materiale.Manifest{Date: strptr("2026-12-03"), Publish: true, Title: strptr("Voto di intervento")},
			CorrectionCount: 1,
			ClassSize:       1,
			Kind:            "additional",
			Title:           strptr("Voto di intervento"),
			Students: []materiale.Student{{
				Slug:           "telini-greta",
				DisplayName:    "Telini Greta",
				Class:          "1c",
				Cohort:         "voto-intervento",
				HasCorrection:  true,
				Valid:          true,
				CorrectionPath: &path,
				Grade:          f64ptr(10),
				GradeMax:       f64ptr(10),
				CountInStats:   true,
				Published:      true,
				Kind:           "additional",
				Date:           strptr("2026-12-03"),
				EntryIndex:     &index,
			}},
		}},
	}

	m := New(config.Default(), "/tmp/materiale", runner.New(config.Default(), "/tmp/materiale"))
	m.state = state
	m.loaded = true
	m.mode = ModeGrades
	m.clampGradeCursors()

	next, cmd := m.Update(key("enter"))
	m = next.(Model)
	if cmd != nil {
		t.Fatal("enter should open the in-TUI editor, not an external editor")
	}
	if m.manifest == nil || m.manifest.Kind != manifestSingleGrade {
		t.Fatalf("enter should open the single-grade editor, status = %q", m.status)
	}
	m = update(m, key("esc"))

	next, _ = m.Update(key("5"))
	m = next.(Model)
	if m.input == nil || m.input.Kind != InputIndividualGrade {
		t.Fatal("5 should open the individual grade popup")
	}
	m.input.Value = "8"
	next, cmd = m.Update(key("enter"))
	m = next.(Model)
	if cmd == nil {
		t.Fatalf("saving the grade should reload, status = %q", m.status)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	entries := object["telini-greta"].([]any)
	entry := entries[0].(map[string]any)
	if entry["grade"] != float64(8) {
		t.Fatalf("grade = %v, want 8", entry["grade"])
	}

	next, _ = m.Update(key("a"))
	m = next.(Model)
	if m.input == nil || m.input.Kind != InputAnnotation {
		t.Fatal("a should open the annotation popup for an individual grade")
	}
	m.input.Value = "Nota individuale"
	next, _ = m.Update(key("enter"))
	m = next.(Model)

	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatal(err)
	}
	entries = object["telini-greta"].([]any)
	entry = entries[0].(map[string]any)
	if entry["annotation"] != "Nota individuale" {
		t.Fatalf("annotation = %v", entry["annotation"])
	}
}

func TestGradeActions(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()
	correctionPath := filepath.Join(t.TempDir(), "correction.json")
	if err := os.WriteFile(correctionPath, []byte(`{"set":"default","exercises":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m.state.Cohorts[0].Students[0].CorrectionPath = strptr(correctionPath)
	m.state.Cohorts[0].Students[0].CorrectionSource = strptr("correction source")

	next, cmd := m.Update(key("enter"))
	m = next.(Model)
	if cmd == nil || !strings.Contains(m.status, "compiling correction") {
		t.Fatalf("enter should open the correction, status = %q", m.status)
	}

	next, cmd = m.Update(key("e"))
	m = next.(Model)
	if cmd != nil {
		t.Fatal("e should open the in-TUI editor, not an external editor")
	}
	if m.manifest == nil {
		t.Fatalf("e should open the correction editor, status = %q", m.status)
	}
	m = update(m, key("esc"))

	next, cmd = m.Update(key("E"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("E should open the correction JSON in the external editor")
	}

	testPath := filepath.Join(t.TempDir(), "test.json")
	testBody, err := json.Marshal(testExamObject())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(testPath, testBody, 0o644); err != nil {
		t.Fatal(err)
	}
	if test := m.testByName("2-prova-1-recupero"); test != nil {
		test.DescriptorPath = testPath
	}
	next, cmd = m.Update(key("t"))
	m = next.(Model)
	if cmd != nil {
		t.Fatal("t should open the test manifest in the integrated editor, not compile")
	}
	if m.manifest == nil || m.manifest.Kind != manifestExam {
		t.Fatalf("t should open the test manifest, status = %q", m.status)
	}
	m = press(m, "esc")

	manifestPath := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(manifestPath, []byte(`{"test":"2-prova-1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m.state.Cohorts[0].ManifestPath = manifestPath
	next, cmd = m.Update(key("c"))
	m = next.(Model)
	if cmd != nil {
		t.Fatal("c should open the cohort manifest in the integrated editor")
	}
	if m.manifest == nil || m.manifest.Kind != manifestCorrection {
		t.Fatalf("c should open the cohort manifest, status = %q", m.status)
	}
	m = press(m, "esc")

	m = press(m, "g", "t")
	if m.mode != ModeTests {
		t.Fatalf("gt mode = %v, want tests", m.mode)
	}
	if test := m.selectedTest(); test == nil || test.Name != "2-prova-1-recupero" {
		t.Fatalf("gt selected test = %+v", test)
	}

	m.mode = ModeGrades
	m.clampGradeCursors()
	selectGradesStudent(&m, "mezzena-nicolò")
	m.clampGradeCursors()
	m = press(m, "g", "c")
	if m.mode != ModeCorrections {
		t.Fatalf("gc mode = %v, want corrections", m.mode)
	}
}

func TestGradeFinderSelectsStudent(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()
	m = update(m, key("/"))
	if m.finder == nil {
		t.Fatal("expected the grade finder")
	}
	m = press(m, "m", "e", "z", "z", "e", "n", "a")
	m = update(m, key("enter"))
	if m.finder != nil {
		t.Fatal("finder should close after selecting a student")
	}
	student, ok := m.selectedGradeStudent()
	if !ok || student.Slug != "mezzena-nicolò" {
		t.Fatalf("selected student = %+v", student)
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

	m = press(m, "g", "c")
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

func TestGradeTableRuleCrossesStudentDivider(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	m.clampGradeCursors()
	class, ok := m.selectedGradeClass()
	if !ok {
		t.Fatal("no grade class")
	}
	out := ansi.Strip(m.renderGradeCalendar(class, 110, 20))
	lines := strings.Split(out, "\n")
	for index, line := range lines {
		if !strings.Contains(line, "STUDENT") || index+1 >= len(lines) {
			continue
		}
		if !strings.Contains(line, "#") {
			t.Fatalf("grade table is missing the row-number header:\n%s", out)
		}
		if !strings.Contains(lines[index+1], "┼") {
			t.Fatalf("header rule does not cross the student divider:\n%s", out)
		}
		return
	}
	t.Fatalf("grade table header not found:\n%s", out)
}

func TestGradeClassBarHoverKeepsWidth(t *testing.T) {
	m := navigationModel()
	m.mode = ModeGrades
	classes := []gradeClassData{{Name: "1C"}, {Name: "2C"}}
	base := m.renderGradeClassBar(classes, "1C", 200)
	m.hover = hoverState{active: true, kind: hoverGradeClass, index: 1}
	hovered := m.renderGradeClassBar(classes, "1C", 200)
	if lipgloss.Width(base) != lipgloss.Width(hovered) {
		t.Fatalf("class bar width changed on hover: %d -> %d", lipgloss.Width(base), lipgloss.Width(hovered))
	}
	if index, ok := gradeClassAtX(classes, "1C", 15); !ok || index != 1 {
		t.Fatalf("class hitbox = %d (%v), want the second class", index, ok)
	}
}

// The card state lives on its borders: the override is a solid right border
// and the unpublished state a dashed left border.
func TestGradeCardBordersCarryTheState(t *testing.T) {
	plain := ansi.Strip(renderGradeCard(gradeEvent{Grade: 6, HasGrade: true, CountInStats: true, Published: true}, 0, false, false, false))
	if strings.HasPrefix(plain, "⡇") || strings.HasPrefix(plain, "▎") {
		t.Fatalf("a published vote must not carry border marks: %q", plain)
	}
	if got := []rune(plain); len(got) != gradeCardMinWidth || got[0] != ' ' {
		t.Fatalf("a plain card must be 5 blank-edged cells: %q", plain)
	}

	unpublished := []rune(ansi.Strip(renderGradeCard(gradeEvent{Grade: 6, HasGrade: true, CountInStats: true}, 0, false, false, false)))
	if len(unpublished) != gradeCardMinWidth || unpublished[0] != '⡇' || unpublished[gradeCardMinWidth-1] != ' ' {
		t.Fatalf("the dotted bar must sit on the left only: %q", string(unpublished))
	}

	gradeOnly := []rune(ansi.Strip(renderGradeCard(
		gradeEvent{Grade: 6, HasGrade: true, CountInStats: true, PublishState: "grade-only"},
		0, false, false, false,
	)))
	if len(gradeOnly) != gradeCardMinWidth || gradeOnly[0] != '⡇' || gradeOnly[gradeCardMinWidth-1] != ' ' {
		t.Fatalf("the grade-only dotted bar must sit on the left only: %q", string(gradeOnly))
	}

	override := []rune(ansi.Strip(renderGradeCard(
		gradeEvent{Grade: 6, HasGrade: true, CountInStats: true, Published: true, Override: true},
		0, false, false, false,
	)))
	if len(override) != gradeCardMinWidth || override[0] != ' ' || override[gradeCardMinWidth-1] != '🮇' {
		t.Fatalf("the solid bar must sit on the right only: %q", string(override))
	}

	both := []rune(ansi.Strip(renderGradeCard(
		gradeEvent{Grade: 6, HasGrade: true, CountInStats: true, Override: true},
		0, false, false, false,
	)))
	if len(both) != gradeCardMinWidth || both[0] != '⡇' || both[gradeCardMinWidth-1] != '🮇' {
		t.Fatalf("unpublished and override must combine: %q", string(both))
	}
}
