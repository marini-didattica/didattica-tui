package app

import (
	"math"
	"sort"
	"strings"
	"time"

	"didattica-tui/internal/materiale"
)

type gradeEvent struct {
	Class               string
	Cohort              string
	StudentSlug         string
	StudentName         string
	TestName            string
	Set                 string
	Date                string
	MonthKey            string
	MonthLabel          string
	Grade               float64
	GradeConverted      float64
	HasGrade            bool
	Lode                bool
	Override            bool
	CountInStats        bool
	GradeAdjusted       string
	GradeOverride       bool
	GradeOverrideReason string
	Annotation          string
	EntryIndex          *int
	Published           bool
	PublishState        string
}

type gradeStudentData struct {
	Slug   string
	Name   string
	Events map[string][]gradeEvent
}

type gradeMonth struct {
	Key       string
	Label     string
	HasEvents bool
}

type gradeCohortInfo struct {
	Class      string
	Name       string
	Key        string
	MainTest   string
	Date       string
	ColorIndex int
}

type gradeMonthCohort struct {
	Key        string
	ColorIndex int
	Slots      int
}

type gradeClassData struct {
	Name         string
	Cohorts      []gradeCohortInfo
	Students     []gradeStudentData
	Months       []gradeMonth
	AllMonths    []gradeMonth
	MonthCohorts map[string][]gradeMonthCohort
}

type gradeData struct {
	Classes []gradeClassData
	Cohorts map[string]gradeCohortInfo
}

type gradeClassBuilder struct {
	name       string
	cohorts    []gradeCohortInfo
	students   map[string]*gradeStudentData
	months     map[string]gradeMonth
	firstDate  time.Time
	lastDate   time.Time
	hasDate    bool
	hasUnknown bool
}

type gradeStats struct {
	Count   int
	Average float64
	StdDev  float64
	Min     float64
	Max     float64
	Failing int
	Lode    int
}

var italianShortMonths = []string{
	"gen", "feb", "mar", "apr", "mag", "giu",
	"lug", "ago", "set", "ott", "nov", "dic",
}

func gradeCohortKey(class, name string) string {
	return class + "\x00" + name
}

func (m Model) gradeData() gradeData {
	data := gradeData{Cohorts: make(map[string]gradeCohortInfo)}
	builders := make(map[string]*gradeClassBuilder)

	cohortKeys := make([]string, 0, len(m.state.Cohorts))
	for _, cohort := range m.state.Cohorts {
		cohortKeys = append(cohortKeys, gradeCohortKey(cohort.Class, cohort.Name))
	}
	sort.Strings(cohortKeys)
	colorIndex := make(map[string]int, len(cohortKeys))
	for index, key := range cohortKeys {
		colorIndex[key] = index
	}

	for _, cohort := range m.state.Cohorts {
		key := gradeCohortKey(cohort.Class, cohort.Name)
		info := gradeCohortInfo{
			Class:      cohort.Class,
			Name:       cohort.Name,
			Key:        key,
			MainTest:   pointerString(cohort.TestName),
			Date:       manifestDate(cohort.Manifest),
			ColorIndex: colorIndex[key],
		}
		data.Cohorts[key] = info

		builder := builders[cohort.Class]
		if builder == nil {
			builder = newGradeClassBuilder(cohort.Class)
			builders[cohort.Class] = builder
		}
		builder.cohorts = append(builder.cohorts, info)
		for _, student := range cohort.Students {
			entry := builder.students[student.Slug]
			if entry == nil {
				entry = &gradeStudentData{
					Slug:   student.Slug,
					Name:   student.DisplayName,
					Events: make(map[string][]gradeEvent),
				}
				builder.students[student.Slug] = entry
			}
			if entry.Name == "" {
				entry.Name = student.DisplayName
			}
		}
	}

	seenEvents := make(map[string]bool)
	for testIndex := range m.state.Tests {
		test := &m.state.Tests[testIndex]
		for attemptIndex := range test.Attempts {
			attempt := &test.Attempts[attemptIndex]
			key := gradeCohortKey(attempt.Class, attempt.Cohort)
			cohortInfo, ok := data.Cohorts[key]
			if !ok {
				cohortInfo = gradeCohortInfo{
					Class:      attempt.Class,
					Name:       attempt.Cohort,
					Key:        key,
					ColorIndex: 0,
				}
				data.Cohorts[key] = cohortInfo
			}

			builder := builders[attempt.Class]
			if builder == nil {
				builder = newGradeClassBuilder(attempt.Class)
				builders[attempt.Class] = builder
			}
			if !containsGradeCohort(builder.cohorts, cohortInfo.Key) {
				builder.cohorts = append(builder.cohorts, cohortInfo)
			}

			eventKey := strings.Join([]string{
				attempt.Class, attempt.Cohort, attempt.Slug, test.Name, pointerString(attempt.Set),
			}, "\x00")
			if seenEvents[eventKey] {
				continue
			}
			seenEvents[eventKey] = true

			student := builder.students[attempt.Slug]
			if student == nil {
				student = &gradeStudentData{
					Slug:   attempt.Slug,
					Name:   attempt.DisplayName,
					Events: make(map[string][]gradeEvent),
				}
				builder.students[attempt.Slug] = student
			}
			if student.Name == "" {
				student.Name = attempt.DisplayName
			}

			set := testSet(test, pointerString(attempt.Set))
			base := attemptGradeBase(attempt, set)
			minimum, maximum := m.gradeRangeForAttempt(attempt)
			grade, hasGrade := normalizeAttemptGrade(attempt, base, minimum, maximum)
			month := gradeMonthFromDate(cohortInfo.Date)
			converted := grade
			if attempt.GradeConverted != nil {
				converted = *attempt.GradeConverted
			}
			event := gradeEvent{
				Class:          attempt.Class,
				Cohort:         attempt.Cohort,
				StudentSlug:    attempt.Slug,
				StudentName:    attempt.DisplayName,
				TestName:       test.Name,
				Set:            pointerString(attempt.Set),
				Date:           cohortInfo.Date,
				MonthKey:       month.Key,
				MonthLabel:     month.Label,
				Grade:          grade,
				GradeConverted: converted,
				HasGrade:       hasGrade,
				Lode:           attempt.Lode != nil && *attempt.Lode,
				Override: attempt.TestOverride ||
					attempt.Via == "override" ||
					(cohortInfo.MainTest != "" && test.Name != cohortInfo.MainTest),
				CountInStats:        attempt.CountInStats,
				Published:           attempt.Published,
				PublishState:        attempt.PublishState,
				GradeAdjusted:       pointerString(attempt.GradeAdjusted),
				GradeOverride:       attempt.GradeOverride,
				GradeOverrideReason: pointerString(attempt.GradeOverrideReason),
				Annotation:          pointerString(attempt.Annotation),
			}

			builder.months[month.Key] = gradeMonth{
				Key:       month.Key,
				Label:     month.Label,
				HasEvents: true,
			}
			switch month.Key {
			case "unknown":
				builder.hasUnknown = true
			default:
				if parsed, ok := parseDate(cohortInfo.Date); ok {
					if !builder.hasDate || parsed.Before(builder.firstDate) {
						builder.firstDate = parsed
						builder.hasDate = true
					}
					if !builder.hasDate || parsed.After(builder.lastDate) {
						builder.lastDate = parsed
					}
				}
			}

			student.Events[month.Key] = append(student.Events[month.Key], event)
		}
	}

	// Individual grades have no test attempt: add them directly from their
	// pseudo-cohorts so they appear in the calendar and statistics.
	for _, cohort := range m.state.Cohorts {
		if cohort.Kind != "additional" {
			continue
		}

		key := gradeCohortKey(cohort.Class, cohort.Name)
		cohortInfo, ok := data.Cohorts[key]
		if !ok {
			cohortInfo = gradeCohortInfo{
				Class:      cohort.Class,
				Name:       cohort.Name,
				Key:        key,
				ColorIndex: 0,
			}
			data.Cohorts[key] = cohortInfo
		}

		builder := builders[cohort.Class]
		if builder == nil {
			builder = newGradeClassBuilder(cohort.Class)
			builders[cohort.Class] = builder
		}
		if !containsGradeCohort(builder.cohorts, cohortInfo.Key) {
			builder.cohorts = append(builder.cohorts, cohortInfo)
		}

		testName := cohort.Name
		if cohort.Title != nil && *cohort.Title != "" {
			testName = *cohort.Title
		}

		for _, student := range cohort.Students {
			if student.Kind != "additional" || student.Grade == nil {
				continue
			}

			date := pointerString(student.Date)
			if date == "" {
				date = manifestDate(cohort.Manifest)
			}
			month := gradeMonthFromDate(date)
			event := gradeEvent{
				Class:          cohort.Class,
				Cohort:         cohort.Name,
				StudentSlug:    student.Slug,
				StudentName:    student.DisplayName,
				TestName:       testName,
				Set:            "",
				Date:           date,
				MonthKey:       month.Key,
				MonthLabel:     month.Label,
				Grade:          *student.Grade,
				GradeConverted: *student.Grade,
				HasGrade:       true,
				Lode:           student.Lode != nil && *student.Lode,
				CountInStats:   student.CountInStats,
				Published:      student.Published,
				PublishState:   student.PublishState,
				Annotation:     pointerString(student.Annotation),
				EntryIndex:     student.EntryIndex,
			}

			builder.months[month.Key] = gradeMonth{
				Key:       month.Key,
				Label:     month.Label,
				HasEvents: true,
			}
			switch month.Key {
			case "unknown":
				builder.hasUnknown = true
			default:
				if parsed, ok := parseDate(date); ok {
					if !builder.hasDate || parsed.Before(builder.firstDate) {
						builder.firstDate = parsed
						builder.hasDate = true
					}
					if !builder.hasDate || parsed.After(builder.lastDate) {
						builder.lastDate = parsed
					}
				}
			}

			entry := builder.students[student.Slug]
			if entry == nil {
				entry = &gradeStudentData{
					Slug:   student.Slug,
					Name:   student.DisplayName,
					Events: make(map[string][]gradeEvent),
				}
				builder.students[student.Slug] = entry
			}
			entry.Events[month.Key] = append(entry.Events[month.Key], event)
		}
	}

	classNames := make([]string, 0, len(builders))
	for name := range builders {
		classNames = append(classNames, name)
	}
	sort.Strings(classNames)

	for _, name := range classNames {
		builder := builders[name]
		class := gradeClassData{
			Name:         builder.name,
			Cohorts:      builder.cohorts,
			MonthCohorts: make(map[string][]gradeMonthCohort),
		}
		sort.SliceStable(class.Cohorts, func(i, j int) bool {
			return strings.ToLower(class.Cohorts[i].Name) < strings.ToLower(class.Cohorts[j].Name)
		})

		for _, student := range builder.students {
			for monthKey, events := range student.Events {
				sort.SliceStable(events, func(i, j int) bool {
					left := gradeCohortKey(events[i].Class, events[i].Cohort)
					right := gradeCohortKey(events[j].Class, events[j].Cohort)
					if left != right {
						return left < right
					}
					return events[i].TestName < events[j].TestName
				})
				student.Events[monthKey] = events
			}
			class.Students = append(class.Students, *student)
		}
		sort.SliceStable(class.Students, func(i, j int) bool {
			return strings.ToLower(class.Students[i].Name) < strings.ToLower(class.Students[j].Name)
		})

		colorByCohort := make(map[string]int, len(class.Cohorts))
		for _, cohort := range class.Cohorts {
			colorByCohort[cohort.Key] = cohort.ColorIndex
		}
		for monthKey := range builder.months {
			slotsByCohort := make(map[string]int)
			for _, student := range class.Students {
				counts := make(map[string]int)
				for _, event := range student.Events[monthKey] {
					counts[gradeCohortKey(event.Class, event.Cohort)]++
				}
				for key, count := range counts {
					if count > slotsByCohort[key] {
						slotsByCohort[key] = count
					}
				}
			}
			keys := make([]string, 0, len(slotsByCohort))
			for key := range slotsByCohort {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			cohorts := make([]gradeMonthCohort, 0, len(keys))
			for _, key := range keys {
				cohorts = append(cohorts, gradeMonthCohort{
					Key:        key,
					ColorIndex: colorByCohort[key],
					Slots:      slotsByCohort[key],
				})
			}
			class.MonthCohorts[monthKey] = cohorts
		}

		for _, month := range builder.months {
			class.Months = append(class.Months, month)
		}
		sort.SliceStable(class.Months, func(i, j int) bool {
			return class.Months[i].Key < class.Months[j].Key
		})
		class.AllMonths = gradeMonthRange(builder, class.Months)
		data.Classes = append(data.Classes, class)
	}
	return data
}

func newGradeClassBuilder(name string) *gradeClassBuilder {
	return &gradeClassBuilder{
		name:     name,
		students: make(map[string]*gradeStudentData),
		months:   make(map[string]gradeMonth),
	}
}

func containsGradeCohort(cohorts []gradeCohortInfo, key string) bool {
	for _, cohort := range cohorts {
		if cohort.Key == key {
			return true
		}
	}
	return false
}

func gradeMonthRange(builder *gradeClassBuilder, eventMonths []gradeMonth) []gradeMonth {
	months := make([]gradeMonth, 0)
	if builder.hasDate {
		first := time.Date(builder.firstDate.Year(), builder.firstDate.Month(), 1, 0, 0, 0, 0, time.UTC)
		last := time.Date(builder.lastDate.Year(), builder.lastDate.Month(), 1, 0, 0, 0, 0, time.UTC)
		for cursor := first; !cursor.After(last); cursor = cursor.AddDate(0, 1, 0) {
			months = append(months, gradeMonth{
				Key:       cursor.Format("2006-01"),
				Label:     gradeMonthLabel(cursor),
				HasEvents: hasGradeMonth(eventMonths, cursor.Format("2006-01")),
			})
		}
	}
	if builder.hasUnknown {
		months = append(months, gradeMonth{Key: "unknown", Label: "—", HasEvents: hasGradeMonth(eventMonths, "unknown")})
	}
	if len(months) == 0 {
		return eventMonths
	}
	return months
}

func hasGradeMonth(months []gradeMonth, key string) bool {
	for _, month := range months {
		if month.Key == key && month.HasEvents {
			return true
		}
	}
	return false
}

func gradeMonthFromDate(date string) gradeMonth {
	parsed, ok := parseDate(date)
	if !ok {
		return gradeMonth{Key: "unknown", Label: "—"}
	}
	return gradeMonth{
		Key:       parsed.Format("2006-01"),
		Label:     gradeMonthLabel(parsed),
		HasEvents: true,
	}
}

func gradeMonthLabel(value time.Time) string {
	month := int(value.Month()) - 1
	if month < 0 || month >= len(italianShortMonths) {
		return value.Format("2006-01")
	}
	return italianShortMonths[month] + " " + value.Format("2006")
}

func testSet(test *materiale.Test, name string) *materiale.Set {
	for index := range test.Sets {
		if test.Sets[index].Name == name {
			return &test.Sets[index]
		}
	}
	if len(test.Sets) == 1 {
		return &test.Sets[0]
	}
	return nil
}

func attemptGradeBase(attempt *materiale.Attempt, set *materiale.Set) float64 {
	if set != nil && set.LaudeThreshold > 0 {
		return set.LaudeThreshold
	}
	if attempt.MaxPoints != nil && *attempt.MaxPoints > 0 {
		return *attempt.MaxPoints
	}
	return 0
}

func manifestGradeRange(manifest *materiale.Manifest) (float64, float64) {
	minimum := 3.0
	maximum := 10.0
	if manifest != nil && manifest.GradeRangeMax > 0 {
		minimum = manifest.GradeRangeMin
		maximum = manifest.GradeRangeMax
	}
	if maximum <= minimum {
		maximum = minimum + 1
	}
	return minimum, maximum
}

func (m Model) gradeRangeForAttempt(attempt *materiale.Attempt) (float64, float64) {
	for index := range m.state.Cohorts {
		cohort := &m.state.Cohorts[index]
		if cohort.Class == attempt.Class && cohort.Name == attempt.Cohort {
			return manifestGradeRange(cohort.Manifest)
		}
	}
	return manifestGradeRange(nil)
}

// normalizeGrade mirrors calcola-voto: 0..base is linearly compressed onto
// grade-range-min..grade-range-max, and scores above the base are capped at
// grade-range-max.
func normalizeGrade(total *float64, base, minimum, maximum float64) (float64, bool) {
	if total == nil || base <= 0 {
		return 0, false
	}
	value := *total
	if value < 0 {
		value = 0
	}
	if value > base {
		value = base
	}
	return minimum + (value/base)*(maximum-minimum), true
}

func normalizeAttemptGrade(attempt *materiale.Attempt, base, minimum, maximum float64) (float64, bool) {
	// The snapshot already contains the final grade: it applies the manifest
	// hard bounds and any roster override on top of the conversion.
	if attempt.Grade != nil {
		return *attempt.Grade, true
	}
	return normalizeGrade(attempt.Total, base, minimum, maximum)
}

func clampGradeRange(value, minimum, maximum float64) float64 {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func computeGradeStats(events []gradeEvent) gradeStats {
	values := make([]float64, 0, len(events))
	stats := gradeStats{}
	for _, event := range events {
		if !event.HasGrade || !event.CountInStats {
			continue
		}
		values = append(values, event.Grade)
		if event.Grade < 6 {
			stats.Failing++
		}
		if event.Lode {
			stats.Lode++
		}
	}
	if len(values) == 0 {
		return stats
	}
	stats.Count = len(values)
	stats.Min = values[0]
	stats.Max = values[0]
	sum := 0.0
	for _, value := range values {
		sum += value
		if value < stats.Min {
			stats.Min = value
		}
		if value > stats.Max {
			stats.Max = value
		}
	}
	stats.Average = sum / float64(len(values))
	if len(values) > 1 {
		sumSquares := 0.0
		for _, value := range values {
			delta := value - stats.Average
			sumSquares += delta * delta
		}
		stats.StdDev = math.Sqrt(sumSquares / float64(len(values)))
	}
	return stats
}

func (m Model) gradeMonths(class gradeClassData) []gradeMonth {
	if m.gradesShowEmpty {
		return class.AllMonths
	}
	return class.Months
}

func (m Model) gradeEvents(student gradeStudentData, monthKey string) []gradeEvent {
	return student.Events[monthKey]
}

func (m Model) selectedGradeClass() (gradeClassData, bool) {
	data := m.gradeData()
	if len(data.Classes) == 0 {
		return gradeClassData{}, false
	}
	index := m.gradesClass
	if index < 0 {
		index = 0
	}
	if index >= len(data.Classes) {
		index = len(data.Classes) - 1
	}
	return data.Classes[index], true
}

func (m Model) selectedGradeStudent() (gradeStudentData, bool) {
	class, ok := m.selectedGradeClass()
	if !ok || len(class.Students) == 0 {
		return gradeStudentData{}, false
	}
	index := m.gradesRow
	if index < 0 {
		index = 0
	}
	if index >= len(class.Students) {
		index = len(class.Students) - 1
	}
	return class.Students[index], true
}

func (m Model) selectedGradeEvents() []gradeEvent {
	student, ok := m.selectedGradeStudent()
	if !ok {
		return nil
	}
	class, ok := m.selectedGradeClass()
	if !ok {
		return nil
	}
	months := m.gradeMonths(class)
	if len(months) == 0 || m.gradesMonth < 0 || m.gradesMonth >= len(months) {
		return nil
	}
	return m.gradeEvents(student, months[m.gradesMonth].Key)
}

func (m Model) selectedGradeEvent() (gradeEvent, bool) {
	events := m.selectedGradeEvents()
	if len(events) == 0 {
		return gradeEvent{}, false
	}
	index := m.gradeCardCursor(events)
	return events[index], true
}

// gradeCardCursor clamps the remembered card column to the current row's
// available grades without losing the desired column for later rows.
func (m Model) gradeCardCursor(events []gradeEvent) int {
	if len(events) == 0 {
		return 0
	}
	index := m.gradesCard
	if index < 0 {
		index = 0
	}
	if index >= len(events) {
		index = len(events) - 1
	}
	return index
}

func (m *Model) clampGradeCursors() {
	data := m.gradeData()
	if len(data.Classes) == 0 {
		m.gradesClass = 0
		m.gradesRow = 0
		m.gradesMonth = 0
		m.gradesCard = 0
		return
	}
	if m.gradesClass < 0 {
		m.gradesClass = 0
	}
	if m.gradesClass >= len(data.Classes) {
		m.gradesClass = len(data.Classes) - 1
	}
	class := data.Classes[m.gradesClass]
	if m.gradesRow < 0 {
		m.gradesRow = 0
	}
	if m.gradesRow >= len(class.Students) {
		m.gradesRow = len(class.Students) - 1
	}
	if m.gradesRow < 0 {
		m.gradesRow = 0
	}
	months := m.gradeMonths(class)
	if m.gradesMonth < 0 {
		m.gradesMonth = 0
	}
	if m.gradesMonth >= len(months) {
		m.gradesMonth = len(months) - 1
	}
	if m.gradesMonth < 0 {
		m.gradesMonth = 0
	}
	if m.gradesCard < 0 {
		m.gradesCard = 0
	}
}

func (m *Model) moveGradeClass(delta int) {
	m.gradesClass += delta
	m.gradesRow = 0
	m.gradesMonth = 0
	m.gradesCard = 0
	m.clampGradeCursors()
}

func (m *Model) moveGradeStudent(delta int) {
	m.gradesRow += delta
	m.clampGradeCursors()
}

func (m *Model) moveGradeMonth(delta int) {
	m.gradesMonth += delta
	m.gradesCard = 0
	m.clampGradeCursors()
}

func (m *Model) moveGradeSelection(delta int) {
	class, ok := m.selectedGradeClass()
	if !ok {
		return
	}
	student, ok := m.selectedGradeStudent()
	if !ok {
		return
	}
	months := m.gradeMonths(class)
	type gradePosition struct {
		month int
		card  int
	}
	positions := make([]gradePosition, 0)
	for monthIndex, month := range months {
		for cardIndex := range m.gradeEvents(student, month.Key) {
			positions = append(positions, gradePosition{month: monthIndex, card: cardIndex})
		}
	}
	if len(positions) == 0 {
		m.gradesCard = 0
		return
	}

	current := -1
	currentCard := 0
	if m.gradesMonth >= 0 && m.gradesMonth < len(months) {
		currentCard = m.gradeCardCursor(m.gradeEvents(student, months[m.gradesMonth].Key))
	}
	for index, position := range positions {
		if position.month == m.gradesMonth && position.card == currentCard {
			current = index
			break
		}
	}
	if current < 0 {
		if delta >= 0 {
			current = len(positions)
			for index, position := range positions {
				if position.month >= m.gradesMonth {
					current = index - 1
					break
				}
			}
		} else {
			current = -1
			for index := len(positions) - 1; index >= 0; index-- {
				if positions[index].month <= m.gradesMonth {
					current = index + 1
					break
				}
			}
		}
	}

	next := current + delta
	if next < 0 {
		next = 0
	}
	if next >= len(positions) {
		next = len(positions) - 1
	}
	m.gradesMonth = positions[next].month
	m.gradesCard = positions[next].card
	m.clampGradeCursors()
}

func (m *Model) moveGradeSelectionEdge(last bool) {
	class, ok := m.selectedGradeClass()
	if !ok {
		return
	}
	student, ok := m.selectedGradeStudent()
	if !ok {
		return
	}
	months := m.gradeMonths(class)
	type gradePosition struct {
		month int
		card  int
	}
	positions := make([]gradePosition, 0)
	for monthIndex, month := range months {
		for cardIndex := range m.gradeEvents(student, month.Key) {
			positions = append(positions, gradePosition{month: monthIndex, card: cardIndex})
		}
	}
	if len(positions) == 0 {
		m.gradesCard = 0
		return
	}
	position := positions[0]
	if last {
		position = positions[len(positions)-1]
	}
	m.gradesMonth = position.month
	m.gradesCard = position.card
	m.clampGradeCursors()
}

func (m *Model) cycleGradeCard(delta int) {
	events := m.selectedGradeEvents()
	if len(events) == 0 {
		m.gradesCard = 0
		return
	}
	card := m.gradeCardCursor(events) + delta
	if card < 0 {
		card = len(events) - 1
	}
	if card >= len(events) {
		card = 0
	}
	m.gradesCard = card
}

func (m *Model) restoreGradeSelection(sel selection) {
	m.setMode(ModeGrades)
	data := m.gradeData()
	if index := gradeClassIndex(data, sel.cohortClass); index >= 0 {
		m.gradesClass = index
	}
	m.gradesRow = 0
	m.gradesMonth = 0
	m.gradesCard = 0
	m.clampGradeCursors()

	class, ok := m.selectedGradeClass()
	if !ok {
		return
	}
	for index, student := range class.Students {
		if student.Slug == sel.studentSlug {
			m.gradesRow = index
			break
		}
	}
	m.clampGradeCursors()
	if sel.testName == "" {
		return
	}
	student, ok := m.selectedGradeStudent()
	if !ok {
		return
	}
	months := m.gradeMonths(class)
	for monthIndex, month := range months {
		events := m.gradeEvents(student, month.Key)
		for cardIndex, event := range events {
			if event.TestName == sel.testName && event.Cohort == sel.studentCohort {
				m.gradesMonth = monthIndex
				m.gradesCard = cardIndex
				return
			}
		}
	}
}

func gradeClassIndex(data gradeData, name string) int {
	for index, class := range data.Classes {
		if class.Name == name {
			return index
		}
	}
	return -1
}
