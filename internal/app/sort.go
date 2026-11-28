package app

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"didattica-tui/internal/materiale"
)

// SortMode is the order used for one pane.
type SortMode int

const (
	SortNameAsc SortMode = iota
	SortNameDesc
	SortDateAsc
	SortDateDesc
	SortGradeAsc
	SortGradeDesc
)

type sortState struct {
	left  SortMode
	right SortMode
}

type sortOption struct {
	Mode  SortMode
	Key   string
	Label string
}

func (m Model) sortFor(focus Focus) SortMode {
	state := m.correctionSort
	if m.mode == ModeTests {
		state = m.testSort
	}
	if focus == FocusRight {
		return state.right
	}
	return state.left
}

func (m *Model) setSortFor(focus Focus, mode SortMode) {
	if m.mode == ModeTests {
		if focus == FocusRight {
			m.testSort.right = mode
		} else {
			m.testSort.left = mode
		}
		return
	}
	if focus == FocusRight {
		m.correctionSort.right = mode
	} else {
		m.correctionSort.left = mode
	}
}

func sortModeKey(mode SortMode) string {
	switch mode {
	case SortNameDesc:
		return "N"
	case SortDateAsc:
		return "d"
	case SortDateDesc:
		return "D"
	case SortGradeAsc:
		return "g"
	case SortGradeDesc:
		return "G"
	default:
		return "n"
	}
}

func sortModeLabel(mode SortMode) string {
	switch mode {
	case SortNameDesc:
		return "name descending"
	case SortDateAsc:
		return "date ascending"
	case SortDateDesc:
		return "date descending"
	case SortGradeAsc:
		return "grade ascending"
	case SortGradeDesc:
		return "grade descending"
	default:
		return "name ascending"
	}
}

// sortOptions returns the methods that make sense for the focused list.
func (m Model) sortOptions() []sortOption {
	options := []sortOption{
		{Mode: SortNameAsc, Key: "n", Label: "name ascending"},
		{Mode: SortNameDesc, Key: "N", Label: "name descending"},
	}
	// Only cohorts carry a manifest date. Test descriptors and students do not
	// expose one in the snapshot, so date sorting is offered just here.
	if m.mode == ModeCorrections && m.focus == FocusLeft {
		options = append(options,
			sortOption{Mode: SortDateAsc, Key: "d", Label: "date ascending"},
			sortOption{Mode: SortDateDesc, Key: "D", Label: "date descending"},
		)
	}
	if m.focus == FocusRight {
		options = append(options,
			sortOption{Mode: SortGradeAsc, Key: "g", Label: "grade ascending"},
			sortOption{Mode: SortGradeDesc, Key: "G", Label: "grade descending"},
		)
	}
	return options
}

func (m Model) cohortOrder() []int {
	order := make([]int, len(m.state.Cohorts))
	for index := range order {
		order[index] = index
	}
	mode := m.correctionSort.left
	sort.SliceStable(order, func(i, j int) bool {
		a := m.state.Cohorts[order[i]]
		b := m.state.Cohorts[order[j]]
		return lessByMode(
			mode,
			cohortName(a), cohortName(b),
			manifestDate(a.Manifest), manifestDate(b.Manifest),
			nil, nil,
		)
	})
	return order
}

func (m Model) testOrder() []int {
	order := make([]int, len(m.state.Tests))
	for index := range order {
		order[index] = index
	}
	mode := m.testSort.left
	sort.SliceStable(order, func(i, j int) bool {
		a := m.state.Tests[order[i]]
		b := m.state.Tests[order[j]]
		return lessByMode(mode, a.Name, b.Name, "", "", nil, nil)
	})
	return order
}

func (m Model) studentOrder() []int {
	cohort := m.selectedCohort()
	if cohort == nil {
		return nil
	}

	groups := [2][]int{}
	for index, student := range cohort.Students {
		if student.HasCorrection {
			groups[0] = append(groups[0], index)
		} else {
			groups[1] = append(groups[1], index)
		}
	}

	mode := m.correctionSort.right
	date := manifestDate(cohort.Manifest)
	order := make([]int, 0, len(cohort.Students))
	for _, group := range groups {
		sort.SliceStable(group, func(i, j int) bool {
			a := cohort.Students[group[i]]
			b := cohort.Students[group[j]]
			return lessByMode(
				mode,
				a.DisplayName, b.DisplayName,
				date, date,
				a.Grade, b.Grade,
			)
		})
		order = append(order, group...)
	}
	return order
}

func (m Model) attemptOrder() []int {
	test := m.selectedTest()
	if test == nil {
		return nil
	}

	// Keep the existing via/cohort grouping and sort inside each group, so the
	// section and cohort headers stay meaningful.
	groups := make([][]int, 0)
	groupIndex := make(map[string]int)
	for index, attempt := range test.Attempts {
		key := attempt.Via + "\x00" + attempt.Class + "\x00" + attempt.Cohort
		position, exists := groupIndex[key]
		if !exists {
			position = len(groups)
			groupIndex[key] = position
			groups = append(groups, nil)
		}
		groups[position] = append(groups[position], index)
	}

	mode := m.testSort.right
	order := make([]int, 0, len(test.Attempts))
	for _, group := range groups {
		sort.SliceStable(group, func(i, j int) bool {
			a := test.Attempts[group[i]]
			b := test.Attempts[group[j]]
			return lessByMode(
				mode,
				a.DisplayName, b.DisplayName,
				m.cohortDate(a.Class, a.Cohort), m.cohortDate(b.Class, b.Cohort),
				a.Grade, b.Grade,
			)
		})
		order = append(order, group...)
	}
	return order
}

func lessByMode(mode SortMode, nameA, nameB, dateA, dateB string, gradeA, gradeB *float64) bool {
	var comparison int
	switch mode {
	case SortNameDesc:
		comparison = compareName(nameA, nameB, true)
	case SortDateAsc:
		comparison = compareDate(dateA, dateB, false)
	case SortDateDesc:
		comparison = compareDate(dateA, dateB, true)
	case SortGradeAsc:
		comparison = compareGrade(gradeA, gradeB, false)
	case SortGradeDesc:
		comparison = compareGrade(gradeA, gradeB, true)
	default:
		comparison = compareName(nameA, nameB, false)
	}
	if comparison == 0 {
		comparison = compareName(nameA, nameB, false)
	}
	return comparison < 0
}

func compareName(a, b string, descending bool) int {
	left := strings.ToLower(a)
	right := strings.ToLower(b)
	if left == right {
		return 0
	}
	if left < right {
		if descending {
			return 1
		}
		return -1
	}
	if descending {
		return -1
	}
	return 1
}

func compareDate(a, b string, descending bool) int {
	left, leftOK := parseDate(a)
	right, rightOK := parseDate(b)
	if !leftOK && !rightOK {
		return 0
	}
	// Entries without a date always go last.
	if !leftOK {
		return 1
	}
	if !rightOK {
		return -1
	}
	if left.Equal(right) {
		return 0
	}
	if left.Before(right) {
		if descending {
			return 1
		}
		return -1
	}
	if descending {
		return -1
	}
	return 1
}

func compareGrade(a, b *float64, descending bool) int {
	if a == nil && b == nil {
		return 0
	}
	// Entries without a grade always go last.
	if a == nil {
		return 1
	}
	if b == nil {
		return -1
	}
	if *a == *b {
		return 0
	}
	if *a < *b {
		if descending {
			return 1
		}
		return -1
	}
	if descending {
		return -1
	}
	return 1
}

func cohortName(cohort materiale.Cohort) string {
	return cohort.Class + " / " + cohort.Name
}

func manifestDate(manifest *materiale.Manifest) string {
	if manifest == nil || manifest.Date == nil {
		return ""
	}
	return *manifest.Date
}

func (m Model) cohortDate(class, cohort string) string {
	for index := range m.state.Cohorts {
		item := m.state.Cohorts[index]
		if item.Class == class && item.Name == cohort {
			return manifestDate(item.Manifest)
		}
	}
	return ""
}

var italianMonths = map[string]time.Month{
	"gennaio":   time.January,
	"febbraio":  time.February,
	"marzo":     time.March,
	"aprile":    time.April,
	"maggio":    time.May,
	"giugno":    time.June,
	"luglio":    time.July,
	"agosto":    time.August,
	"settembre": time.September,
	"ottobre":   time.October,
	"novembre":  time.November,
	"dicembre":  time.December,
	"gen":       time.January,
	"feb":       time.February,
	"mar":       time.March,
	"apr":       time.April,
	"mag":       time.May,
	"giu":       time.June,
	"lug":       time.July,
	"ago":       time.August,
	"set":       time.September,
	"ott":       time.October,
	"nov":       time.November,
	"dic":       time.December,
}

func parseDate(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}

	for _, layout := range []string{"2006-01-02", "02/01/2006", "2/1/2006"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}

	fields := strings.Fields(strings.ToLower(value))
	if len(fields) < 3 {
		return time.Time{}, false
	}
	day, err := strconv.Atoi(fields[0])
	if err != nil {
		return time.Time{}, false
	}
	monthName := strings.TrimSuffix(fields[1], ".")
	month, ok := italianMonths[monthName]
	if !ok {
		return time.Time{}, false
	}
	year, err := strconv.Atoi(fields[2])
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC), true
}
