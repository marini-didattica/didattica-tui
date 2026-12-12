package app

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"didattica-tui/internal/materiale"
	"didattica-tui/internal/ui"
)

type viewItem struct {
	lines      []string
	selectable bool
}

// View implements tea.Model. The alternate screen and mouse are configured
// here because Bubble Tea v2 moved them from program options to the view.
func (m Model) View() tea.View {
	view := tea.NewView(m.renderContent())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeAllMotion
	view.BackgroundColor = ui.AppBg
	return view
}

// renderContent builds the styled screen content. It is kept separate from
// View so tests can inspect the rendered string without a Program.
func (m Model) renderContent() string {
	if m.width == 0 || m.height == 0 {
		return "loading…"
	}
	if m.width < 60 || m.height < 14 {
		return lipgloss.Place(
			m.width, m.height, lipgloss.Center, lipgloss.Center,
			"Terminal too small\n\nresize to at least 60x14",
		)
	}

	header := m.headerView()
	footer := m.footerView()
	bodyHeight := m.height - lipgloss.Height(header) - lipgloss.Height(footer)
	if bodyHeight < 6 {
		bodyHeight = 6
	}

	var body string
	if !m.loaded {
		message := "loading state…"
		if m.loadErr != nil {
			message = "cannot load state\n\n" + m.loadErr.Error()
		}
		body = lipgloss.Place(m.width, bodyHeight, lipgloss.Center, lipgloss.Center,
			ui.DimStyle.Render(message))
	} else if m.mode == ModeGrades {
		body = m.renderGradesBody(m.width, bodyHeight)
	} else if m.mode == ModeExtras {
		body = m.renderExtrasBody(m.width, bodyHeight)
	} else {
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

		left := m.renderLeftPane(leftWidth, bodyHeight)
		right := m.renderRightPane(rightWidth, bodyHeight)
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
	}

	if m.manifest != nil {
		body = m.renderManifestEditorView(m.width, bodyHeight)
		// Modals opened on top of the editor (the row finder) render over it.
		if m.overlay != nil || m.picker != nil || m.finder != nil || m.input != nil {
			body = m.renderModal(m.width, bodyHeight)
		}
	} else if m.overlay != nil || m.picker != nil || m.finder != nil || m.input != nil {
		body = m.renderModal(m.width, bodyHeight)
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) headerView() string {
	title := ui.AppTitle.Render("didattica-tui") + " " +
		ui.DimStyle.Render("· "+filepath.Base(m.root))
	top := ui.ChipAccent("tests")
	switch m.mode {
	case ModeCorrections:
		top = ui.ChipAccent("corrections")
	case ModeTests:
		top = ui.ChipAccent("tests")
	case ModeSingleGrades:
		top = ui.ChipAccent("singles")
	case ModeGrades:
		top = ui.ChipAccent("grades")
	case ModeExtras:
		top = ui.ChipAccent("extras")
	}
	line1 := ui.Spread(title, top, m.width)

	hoverMode, hovered := m.headerHover()
	tab := func(mode Mode, label string) string {
		return headerTab(label, m.mode == mode, hovered && hoverMode == mode)
	}
	corrections := tab(ModeCorrections, "1 corrections")
	tests := tab(ModeTests, "2 tests")
	grades := tab(ModeGrades, "3 grades")
	singles := tab(ModeSingleGrades, "4 singles")
	extras := tab(ModeExtras, "5 extras")

	focus := "left"
	if m.focus == FocusRight {
		focus = "right"
	}
	focusChip := ui.ChipDim("focus: " + focus)
	if m.mode == ModeGrades {
		focusChip = ui.ChipDim("class: " + m.gradeClassName())
	}
	if m.mode == ModeExtras {
		focusChip = ui.ChipDim("feature: " + m.extrasFeatureName())
	}
	line2 := ui.Spread(corrections+"   "+tests+"   "+grades+"   "+singles+"   "+extras, focusChip, m.width)

	lines := ui.BackgroundLines([]string{line1, line2}, m.width, ui.PanelBg)
	return strings.Join(lines, "\n")
}

// headerTab keeps selected, hovered and idle tabs exactly the same width: the
// padding is always present, only the background/foreground change.
func headerTab(label string, selected, hovered bool) string {
	if selected {
		return ui.ChipAccent(label)
	}
	if hovered {
		return ui.ChipHover(label)
	}
	return lipgloss.NewStyle().Foreground(ui.Dim).Padding(0, 1).Render(label)
}

func (m Model) footerView() string {
	status := m.status
	if status == "" {
		status = "ready"
	}
	statusStyle := ui.DimStyle
	if m.statusErr {
		statusStyle = ui.Error
	} else if m.loaded {
		statusStyle = ui.Success
	}

	statusLine := ui.Spread(
		statusStyle.Render(ui.Truncate(status, m.width-24)),
		ui.DimStyle.Render("r reload · ctrl+o/i history · ? help"),
		m.width,
	)

	hints := m.hintLine()
	hintLine := ui.DimStyle.Render(ui.Truncate(hints, m.width))

	return lipgloss.JoinVertical(lipgloss.Left, statusLine, hintLine)
}

func (m Model) hintLine() string {
	if m.manifest != nil {
		if m.manifest.Dislocation != nil {
			switch m.manifest.Dislocation.Stage {
			case dislocationPickSource:
				return "dislocation · j/k move · / fuzzy find · ⏎ copy · esc close"
			case dislocationPickSize:
				return "dislocation · hjkl move · HJKL 5 · gg/G · ⏎ create · mouse click creates · esc back"
			default:
				return "dislocation · hjkl move · HJKL 5 · gg/G · 0/$ · i edit · a absent · e empty · s space · y/p copy/paste · d delete · u undo · esc close"
			}
		}
		return "manifest · hjkl move · ctrl/alt+u/d sections · / find · i edit · s substitute · o per-set · ge exercise · a advanced fields · e external field · E editor · esc close"
	}
	if m.pendingG {
		return "g…  s shell · x files · t tests · g top · esc cancel"
	}
	switch m.mode {
	case ModeGrades:
		return "[ / ] class · H/L month · h/l grade · j/k student · ⏎ edit · 5 grade · a/A annotation · s/S count · p/P publish · o override · i legend · d delete · ctrl+s details · gs stats · gt/gc tabs · gx months"
	case ModeExtras:
		return "]/[ feature · h/l class · ⏎ extract · click a class · gs shell · gx files · ? help"
	case ModeSingleGrades:
		if m.focus == FocusLeft {
			return "↑↓ · ⇥ focus · ctrl+u/d class · ⏎/e editor · n new file · s/S count · p/P publish · d delete · / find · , sort · gs shell · gx files · ? help · q quit"
		}
		return "↑↓ · ⇥ focus · ctrl+u/d class · ⏎/e editor · n new grade · s/S count · p/P publish · d delete · / find · , sort · gs shell · gx files · ? help · q quit"
	case ModeTests:
		if m.focus == FocusLeft {
			return "↑↓ · ⇥ focus · / find · , sort · ⏎ compile+edit · c compile · e editor · d delete · E external · gs shell · gx files · ? help · q quit"
		}
		return "↑↓ · ⇥ focus · / find · , sort · ⏎ compile+edit · s/S count · p/P publish · e editor · d delete · E external · gs shell · gx files · ? help · q quit"
	default:
		if m.focus == FocusLeft {
			return "↑↓ · ⇥ focus · ctrl+u/d class · / find · , sort · ⏎ compile+edit · s/S count · p/P publish · t tests · e editor · n correction · C pdf · d delete · gs shell · gx files · ? help"
		}
		return "↑↓ · ⇥ focus · ctrl+u/d class · / find · , sort · ⏎ compile+edit · s/S count · p/P publish · e editor · n grade · C pdf · d delete · E external · gs shell · gx files · ? help"
	}
}

func (m Model) renderLeftPane(width, height int) string {
	title := "Corrections"
	switch m.mode {
	case ModeTests:
		title = "Tests"
	case ModeSingleGrades:
		title = "Single grades"
	}
	title = fmt.Sprintf("%s (%d)", title, m.leftCount())

	bodyHeight := height - 3
	lines := m.renderScrollable(m.leftItems(), m.leftCursor, bodyHeight, m.listHover(FocusLeft), width-4)
	return ui.Pane(title, lines, width, height, m.focus == FocusLeft)
}

func (m Model) renderRightPane(width, height int) string {
	title := "Students"
	if m.mode == ModeTests {
		title = "Students"
		if test := m.selectedTest(); test != nil {
			title = "Students · " + test.Name
		}
	}
	if m.mode == ModeSingleGrades {
		title = "Grades"
		if cohort := m.selectedSingleGradeCohort(); cohort != nil {
			title = "Grades · " + cohort.Name
		}
	}
	if m.mode == ModeCorrections {
		if cohort := m.selectedCohort(); cohort != nil {
			title = fmt.Sprintf("Students · %s/%s", cohort.Class, cohort.Name)
		}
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
		detail = append(detail[:maxDetail-1], ui.DimStyle.Render("…"))
	}

	listHeight := bodyRows - len(detail) - 1
	if listHeight < 2 {
		listHeight = 2
	}
	list := m.renderScrollable(m.rightItems(), m.rightCursor, listHeight, m.listHover(FocusRight), width-4)

	body := make([]string, 0, len(detail)+1+len(list))
	body = append(body, detail...)
	body = append(body, "")
	body = append(body, list...)

	return ui.Pane(title, body, width, height, m.focus == FocusRight)
}

func (m Model) leftItems() []viewItem {
	switch m.mode {
	case ModeTests:
		return m.testItems()
	case ModeSingleGrades:
		return m.singleGradeItems()
	default:
		return m.cohortItems()
	}
}

func (m Model) cohortItems() []viewItem {
	order := m.cohortOrder()
	items := make([]viewItem, 0, len(order)+4)
	lastClass := ""
	for position, index := range order {
		cohort := m.state.Cohorts[index]
		if cohort.Class != lastClass {
			lastClass = cohort.Class
			items = append(items, viewItem{
				lines: []string{ui.Section.Render(strings.ToUpper(cohort.Class))},
			})
		}
		items = append(items, m.cohortItem(cohort, position == m.leftCursor))
	}
	if len(items) == 0 {
		items = append(items, viewItem{lines: []string{ui.DimStyle.Render("No cohorts")}})
	}
	return items
}

func (m Model) testItems() []viewItem {
	order := m.testOrder()
	items := make([]viewItem, 0, len(order))
	for position, index := range order {
		items = append(items, m.testItem(m.state.Tests[index], position == m.leftCursor))
	}
	if len(items) == 0 {
		items = append(items, viewItem{lines: []string{ui.DimStyle.Render("No tests")}})
	}
	return items
}

func (m Model) cohortItem(cohort materiale.Cohort, selected bool) viewItem {
	if cohort.Kind == "additional" {
		return m.additionalCohortItem(cohort, selected)
	}

	name := fmt.Sprintf("%s / %s", cohort.Class, cohort.Name)
	warn := ""
	if !cohort.Valid {
		warn = " " + ui.Warn.Render(fmt.Sprintf("⚠ %d", len(cohort.Issues)))
	}

	lines := []string{
		marker(selected) + nameStyle(name, selected, !cohort.Valid) + warn,
	}

	testName := "—"
	date := "—"
	publish := "off"
	force := "off"
	if cohort.Manifest != nil {
		if cohort.Manifest.Test != nil {
			testName = *cohort.Manifest.Test
		}
		if cohort.Manifest.Date != nil {
			date = *cohort.Manifest.Date
		}
		publish = resolvePublishState(cohort.Manifest.PublishState, cohort.Manifest.Publish)
		if cohort.Manifest.ForcePublish {
			force = "on"
		}
	}

	lines = append(lines,
		marker(selected)+ui.DimStyle.Render(fmt.Sprintf("test %s · %s", testName, date)),
		marker(selected)+ui.DimStyle.Render(fmt.Sprintf("publish %s · force-publish %s", publish, force)),
		marker(selected)+ui.DimStyle.Render(fmt.Sprintf(
			"ans %d · corr %d · class %d",
			cohort.AnswerCount, cohort.CorrectionCount, cohort.ClassSize,
		)),
	)

	if len(cohort.Issues) > 0 {
		lines = append(lines, marker(selected)+ui.Error.Render("⚠ "+ui.Truncate(cohort.Issues[0], 74)))
	}

	return viewItem{lines: lines, selectable: true}
}

func (m Model) additionalCohortItem(cohort materiale.Cohort, selected bool) viewItem {
	name := fmt.Sprintf("%s / %s", cohort.Class, cohort.Name)
	lines := []string{marker(selected) + nameStyle(name, selected, false)}

	date := "—"
	publish := "off"
	title := "—"
	if cohort.Manifest != nil {
		if cohort.Manifest.Date != nil {
			date = *cohort.Manifest.Date
		}
		publish = resolvePublishState(cohort.Manifest.PublishState, cohort.Manifest.Publish)
	}
	if cohort.Title != nil && *cohort.Title != "" {
		title = *cohort.Title
	}

	lines = append(lines,
		marker(selected)+ui.DimStyle.Render("individual · "+date),
		marker(selected)+ui.DimStyle.Render(truncateGradeCells(title, 70)),
		marker(selected)+ui.DimStyle.Render(fmt.Sprintf(
			"publish %s · grades %d · class %d",
			publish, cohort.CorrectionCount, cohort.ClassSize,
		)),
	)

	if len(cohort.Issues) > 0 {
		lines = append(lines, marker(selected)+ui.Error.Render("⚠ "+ui.Truncate(cohort.Issues[0], 74)))
	}

	return viewItem{lines: lines, selectable: true}
}

func (m Model) testItem(test materiale.Test, selected bool) viewItem {
	warn := ""
	if !test.Valid {
		warn = " " + ui.Warn.Render(fmt.Sprintf("⚠ %d", len(test.Issues)))
	}

	lines := []string{
		marker(selected) + nameStyle(test.Name, selected, !test.Valid) + warn,
	}

	setNames := make([]string, 0, len(test.Sets))
	for _, set := range test.Sets {
		setNames = append(setNames, set.Name)
	}
	sets := "—"
	if len(setNames) > 0 {
		sets = strings.Join(setNames, ", ")
	}
	lines = append(lines, marker(selected)+ui.DimStyle.Render("sets: "+sets))

	limit := len(test.Sets)
	if limit > 4 {
		limit = 4
	}
	for _, set := range test.Sets[:limit] {
		lines = append(lines, marker(selected)+ui.DimStyle.Render(fmt.Sprintf(
			"  %s · max %s · lode %s",
			set.Name,
			formatPoints(&set.MaxPoints),
			formatPoints(&set.LaudeThreshold),
		)))
	}
	if len(test.Sets) > limit {
		lines = append(lines, marker(selected)+ui.DimStyle.Render("  …"))
	}

	lines = append(lines, marker(selected)+ui.DimStyle.Render(fmt.Sprintf(
		"%d %s · %d %s",
		test.StudentsCount, plural(test.StudentsCount, "student", "students"),
		test.ClassCount, plural(test.ClassCount, "class", "classes"),
	)))

	if len(test.Issues) > 0 {
		lines = append(lines, marker(selected)+ui.Error.Render("⚠ "+ui.Truncate(test.Issues[0], 74)))
	}

	return viewItem{lines: lines, selectable: true}
}

func (m Model) rightItems() []viewItem {
	switch m.mode {
	case ModeTests:
		return m.attemptItems()
	case ModeSingleGrades:
		return m.singleGradeEntryItems()
	default:
		return m.studentItems()
	}
}

func (m Model) studentItems() []viewItem {
	cohort := m.selectedCohort()
	if cohort == nil {
		return []viewItem{{lines: []string{ui.DimStyle.Render("Select a cohort")}}}
	}

	corrections := 0
	answersOnly := 0
	for _, student := range cohort.Students {
		if student.HasCorrection {
			corrections++
		} else {
			answersOnly++
		}
	}

	items := []viewItem{{
		lines: []string{ui.Section.Render(fmt.Sprintf("CORREZIONI (%d)", corrections))},
	}}

	order := m.studentOrder()
	addedAnswersHeader := false
	for position, index := range order {
		if position == corrections {
			items = append(items, viewItem{
				lines: []string{ui.Section.Render(fmt.Sprintf("SENZA CORREZIONE (%d)", answersOnly))},
			})
			addedAnswersHeader = true
		}
		items = append(items, m.studentItem(cohort.Students[index], position == m.rightCursor))
	}
	if !addedAnswersHeader {
		items = append(items, viewItem{
			lines: []string{ui.Section.Render(fmt.Sprintf("SENZA CORREZIONE (%d)", answersOnly))},
		})
	}

	if len(cohort.Students) == 0 {
		items = append(items, viewItem{lines: []string{ui.DimStyle.Render("No students")}})
	}

	return items
}

func (m Model) singleGradeItems() []viewItem {
	order := m.singleGradeOrder()
	items := make([]viewItem, 0, len(order)+4)
	lastClass := ""
	for position, index := range order {
		cohort := m.state.Cohorts[index]
		if cohort.Class != lastClass {
			lastClass = cohort.Class
			items = append(items, viewItem{
				lines: []string{ui.Section.Render(strings.ToUpper(cohort.Class))},
			})
		}
		items = append(items, m.additionalCohortItem(cohort, position == m.leftCursor))
	}
	if len(items) == 0 {
		items = append(items, viewItem{lines: []string{ui.DimStyle.Render("No single-grade files")}})
	}
	return items
}

func (m Model) singleGradeEntryItems() []viewItem {
	cohort := m.selectedSingleGradeCohort()
	if cohort == nil {
		return []viewItem{{lines: []string{ui.DimStyle.Render("Select a single-grade file")}}}
	}
	entries := m.singleGradeEntries()
	if len(entries) == 0 {
		return []viewItem{{lines: []string{ui.DimStyle.Render("No grades in this file")}}}
	}

	items := make([]viewItem, 0, len(entries)*2)
	lastStudent := ""
	for position, entry := range entries {
		if entry.StudentName != lastStudent {
			lastStudent = entry.StudentName
			items = append(items, viewItem{
				lines: []string{ui.Section.Render(entry.StudentName)},
			})
		}
		items = append(items, m.singleGradeEntryItem(entry, position == m.rightCursor))
	}
	return items
}

func (m Model) singleGradeEntryItem(entry singleGradeEntry, selected bool) viewItem {
	markerText := marker(selected)
	line1 := markerText + "  " + nameStyle(entry.StudentName, selected, false) +
		" " + ui.ChipDim("#"+meNumberText(float64(entry.Index+1)))

	status := "counted"
	if !entry.CountInStats {
		status = "not counted"
	}
	state := resolvePublishState(entry.PublishState, entry.Published)
	if state == "off" {
		status += " · not published"
	} else if state == "grade-only" {
		status += " · grade-only"
	}
	pdf := "no pdf"
	if entry.Linkable {
		pdf = "pdf"
	}
	details := dash(entry.Date) + " · " + status + " · " + pdf
	line2 := markerText + "  " + gradeTagLine(entry.Grade, nil, nil, details)
	return viewItem{lines: []string{line1, line2}, selectable: true}
}

func (m Model) singleGradeDetail() []string {
	cohort := m.selectedSingleGradeCohort()
	if cohort == nil {
		return []string{ui.DimStyle.Render("Select a single-grade file")}
	}
	title := cohort.Name
	if cohort.Title != nil && *cohort.Title != "" {
		title = *cohort.Title
	}
	if entry, ok := m.selectedSingleGradeEntry(); ok {
		lines := []string{
			ui.AppTitle.Render(entry.StudentName) + " " +
				ui.DimStyle.Render(entry.Class+"/"+entry.Cohort),
			ui.Text.Render("GRADE " + gradeLabel(entry.Grade, nil, nil)),
			ui.DimStyle.Render("date " + dash(entry.Date) + " · entry #" + meNumberText(float64(entry.Index+1))),
		}
		if !entry.CountInStats {
			lines = append(lines, ui.DimStyle.Render("not counted in stats"))
		}
		state := resolvePublishState(entry.PublishState, entry.Published)
		if state == "off" {
			lines = append(lines, ui.DimStyle.Render("not published"))
		} else if state == "grade-only" {
			lines = append(lines, ui.DimStyle.Render("grade-only · correction not uploaded"))
		}
		if entry.Annotation != "" {
			lines = append(lines, "", ui.Section.Render("ANNOTATION"))
			for _, line := range ui.Wrap(entry.Annotation, 70) {
				lines = append(lines, ui.Text.Render(line))
			}
		}
		return lines
	}

	lines := []string{
		ui.AppTitle.Render(title) + " " + ui.DimStyle.Render(cohort.Class+"/"+cohort.Name),
		ui.DimStyle.Render("date " + dash(manifestDate(cohort.Manifest))),
		ui.DimStyle.Render("grades " + meNumberText(float64(len(cohort.Students)))),
	}
	if cohort.Manifest != nil {
		publish := resolvePublishState(cohort.Manifest.PublishState, cohort.Manifest.Publish)
		count := "off"
		if cohort.Manifest.CountInStats {
			count = "on"
		}
		lines = append(lines, ui.DimStyle.Render("publish "+publish+" · count-in-stats "+count))
	}
	lines = append(lines, ui.DimStyle.Render(cohort.ManifestPath))
	return lines
}

func (m Model) studentItem(student materiale.Student, selected bool) viewItem {
	chips := make([]string, 0, 2)
	if student.TestOverride {
		chips = append(chips, ui.ChipMagenta("override"))
	}
	if !student.Valid {
		chips = append(chips, ui.Warn.Render("⚠"))
	}

	line1 := marker(selected) + nameStyle(student.DisplayName, selected, !student.Valid)
	if len(chips) > 0 {
		line1 += " " + strings.Join(chips, " ")
	}

	line2 := ""
	if student.Kind == "additional" {
		details := "individual · " + dash(pointerString(student.Date))
		state := resolvePublishState(student.PublishState, student.Published)
		if state == "off" {
			details += " · not published"
		} else if state == "grade-only" {
			details += " · grade-only"
		}
		if !student.Linkable {
			details += " · no pdf"
		}
		line2 = gradeTagLine(student.Grade, student.GradeMax, student.Lode, details)
	} else if student.HasCorrection {
		details := fmt.Sprintf(
			"set %s · %s",
			dash(pointerString(student.Set)),
			totalLabel(student.Total, student.MaxPoints),
		)
		line2 = gradeTagLine(student.Grade, student.GradeMax, student.Lode, details)
	} else {
		line2 = ui.DimStyle.Render("no correction · answers only")
	}

	lines := []string{line1, marker(selected) + line2}
	return viewItem{lines: lines, selectable: true}
}

func (m Model) attemptItems() []viewItem {
	test := m.selectedTest()
	if test == nil {
		return []viewItem{{lines: []string{ui.DimStyle.Render("Select a test")}}}
	}

	manifestCount := 0
	overrideCount := 0
	for _, attempt := range test.Attempts {
		if attempt.Via == "override" {
			overrideCount++
		} else {
			manifestCount++
		}
	}

	order := m.attemptOrder()
	items := make([]viewItem, 0, len(test.Attempts)+4)
	if manifestCount > 0 {
		items = append(items, viewItem{
			lines: []string{ui.Section.Render(fmt.Sprintf("TOOK IT · COHORT MANIFEST (%d)", manifestCount))},
		})
		items = append(items, m.attemptGroup("manifest", test.Attempts, order)...)
	}
	if overrideCount > 0 {
		items = append(items, viewItem{
			lines: []string{ui.Section.Render(fmt.Sprintf("TOOK IT · CORRECTION OVERRIDE (%d)", overrideCount))},
		})
		items = append(items, m.attemptGroup("override", test.Attempts, order)...)
	}

	if len(test.Attempts) == 0 {
		items = append(items, viewItem{lines: []string{ui.DimStyle.Render("No students")}})
	}

	return items
}

func (m Model) attemptGroup(via string, attempts []materiale.Attempt, order []int) []viewItem {
	items := make([]viewItem, 0)
	lastCohort := ""
	for position, index := range order {
		attempt := attempts[index]
		if attempt.Via != via {
			continue
		}
		cohortKey := attempt.Class + "/" + attempt.Cohort
		if cohortKey != lastCohort {
			lastCohort = cohortKey
			items = append(items, viewItem{
				lines: []string{ui.DimStyle.Render("  " + strings.ToUpper(attempt.Class) + " · " + attempt.Cohort)},
			})
		}
		items = append(items, m.attemptItem(attempt, position == m.rightCursor))
	}
	return items
}

func (m Model) attemptItem(attempt materiale.Attempt, selected bool) viewItem {
	if !attempt.HasCorrection {
		line1 := marker(selected) + "  " + nameStyle(attempt.DisplayName, selected, false) +
			" " + ui.ChipDim("no correction")
		line2 := marker(selected) + "  " + ui.DimStyle.Render("answers only")
		return viewItem{lines: []string{line1, line2}, selectable: true}
	}

	chips := make([]string, 0, 2)
	if attempt.TestOverride {
		chips = append(chips, ui.ChipMagenta("override"))
	}
	if !attempt.Valid {
		chips = append(chips, ui.Warn.Render("⚠"))
	}

	line1 := marker(selected) + "  " + nameStyle(attempt.DisplayName, selected, !attempt.Valid)
	if len(chips) > 0 {
		line1 += " " + strings.Join(chips, " ")
	}

	line2 := ""
	if attempt.Valid {
		details := fmt.Sprintf(
			"set %s · %s",
			dash(pointerString(attempt.Set)),
			totalLabel(attempt.Total, attempt.MaxPoints),
		)
		line2 = gradeTagLine(attempt.Grade, attempt.GradeMax, attempt.Lode, details)
	} else {
		line2 = ui.DimStyle.Render("correction invalid")
	}

	lines := []string{line1, marker(selected) + "  " + line2}
	return viewItem{lines: lines, selectable: true}
}

func (m Model) detailLines() []string {
	switch m.mode {
	case ModeTests:
		return m.attemptDetail()
	case ModeSingleGrades:
		return m.singleGradeDetail()
	default:
		return m.studentDetail()
	}
}

func (m Model) studentDetail() []string {
	student := m.selectedStudent()
	if student == nil {
		return []string{ui.DimStyle.Render("Select a student")}
	}

	lines := []string{
		ui.AppTitle.Render(student.DisplayName) + " " +
			ui.DimStyle.Render(student.Class+"/"+student.Cohort),
	}

	if !student.HasCorrection {
		lines = append(lines, ui.DimStyle.Render("No correction — answers only"))
		if student.AnswerDir != nil {
			lines = append(lines, ui.DimStyle.Render("answers: "+*student.AnswerDir))
		}
		return lines
	}

	if student.Kind == "additional" {
		if cohort := m.selectedCohort(); cohort != nil && cohort.Title != nil && *cohort.Title != "" {
			lines = append(lines, ui.Text.Render(*cohort.Title))
		}
		lines = append(lines,
			ui.DimStyle.Render("individual · "+dash(pointerString(student.Date))),
			ui.Text.Render("GRADE "+gradeLabel(student.Grade, student.GradeMax, student.Lode)),
		)
		state := resolvePublishState(student.PublishState, student.Published)
		if state == "off" {
			lines = append(lines, ui.DimStyle.Render("not published"))
		} else if state == "grade-only" {
			lines = append(lines, ui.DimStyle.Render("grade-only · correction not uploaded"))
		}
		if student.Comment != nil && *student.Comment != "" {
			for _, line := range ui.Wrap(*student.Comment, 70) {
				lines = append(lines, ui.DimStyle.Render(line))
			}
		}
		return lines
	}

	effectiveTest := "—"
	if student.EffectiveTest != nil {
		effectiveTest = *student.EffectiveTest
	}
	lines = append(lines,
		ui.DimStyle.Render(fmt.Sprintf(
			"set %s · test %s",
			dash(pointerString(student.Set)), effectiveTest,
		)),
		ui.Text.Render(fmt.Sprintf(
			"TOTAL %s · GRADE %s",
			totalLabel(student.Total, student.MaxPoints),
			gradeLabel(student.Grade, student.GradeMax, student.Lode),
		)),
	)

	publishState := resolvePublishState(student.PublishState, student.Published)
	if publishState == "off" {
		lines = append(lines, ui.DimStyle.Render("not published"))
	} else if publishState == "grade-only" {
		lines = append(lines, ui.DimStyle.Render("grade-only · correction not uploaded"))
	}

	for _, override := range student.Overrides {
		lines = append(lines, ui.Override.Render(fmt.Sprintf(
			"⚑ %s: %s → %s",
			override.Field,
			valueString(override.ManifestValue),
			valueString(override.CorrectionValue),
		)))
	}

	if len(student.Issues) > 0 {
		lines = append(lines, ui.Error.Render("⚠ "+ui.Truncate(student.Issues[0], 90)))
		if len(student.Issues) > 1 {
			lines = append(lines, ui.DimStyle.Render(fmt.Sprintf("  +%d more issues", len(student.Issues)-1)))
		}
	}

	return lines
}

func (m Model) attemptDetail() []string {
	attempt := m.selectedAttempt()
	if attempt == nil {
		return []string{ui.DimStyle.Render("Select a student")}
	}

	lines := []string{
		ui.AppTitle.Render(attempt.DisplayName) + " " +
			ui.DimStyle.Render(attempt.Class+"/"+attempt.Cohort),
	}

	if !attempt.HasCorrection {
		lines = append(lines, ui.DimStyle.Render("No correction — answers only"))
		if attempt.AnswerDir != nil {
			lines = append(lines, ui.DimStyle.Render("answers: "+*attempt.AnswerDir))
		}
		return lines
	}

	lines = append(lines,
		ui.DimStyle.Render(fmt.Sprintf(
			"set %s · via %s",
			dash(pointerString(attempt.Set)), attempt.Via,
		)),
		ui.Text.Render(fmt.Sprintf(
			"TOTAL %s · GRADE %s",
			totalLabel(attempt.Total, attempt.MaxPoints),
			gradeLabel(attempt.Grade, attempt.GradeMax, attempt.Lode),
		)),
	)

	publishState := resolvePublishState(attempt.PublishState, attempt.Published)
	if publishState == "off" {
		lines = append(lines, ui.DimStyle.Render("not published"))
	} else if publishState == "grade-only" {
		lines = append(lines, ui.DimStyle.Render("grade-only · correction not uploaded"))
	}

	for _, override := range attempt.Overrides {
		lines = append(lines, ui.Override.Render(fmt.Sprintf(
			"⚑ %s: %s → %s",
			override.Field,
			valueString(override.ManifestValue),
			valueString(override.CorrectionValue),
		)))
	}

	if len(attempt.Issues) > 0 {
		lines = append(lines, ui.Error.Render("⚠ "+ui.Truncate(attempt.Issues[0], 90)))
		if len(attempt.Issues) > 1 {
			lines = append(lines, ui.DimStyle.Render(fmt.Sprintf("  +%d more issues", len(attempt.Issues)-1)))
		}
	}

	return lines
}

func (m Model) renderScrollable(items []viewItem, cursor, height, hover, width int) []string {
	if height <= 0 {
		return nil
	}

	flat := make([]string, 0)
	selectableIndex := 0
	selectedStart := -1
	selectedEnd := -1

	for _, item := range items {
		index := -1
		if item.selectable {
			index = selectableIndex
			selectableIndex++
		}
		start := len(flat)
		lines := item.lines
		if index >= 0 && index == hover {
			lines = make([]string, len(item.lines))
			for lineIndex, line := range item.lines {
				if width > 0 {
					lines[lineIndex] = ui.BackgroundLines([]string{line}, width, ui.HoverBg)[0]
				} else {
					lines[lineIndex] = ui.HoverRow.Render(line)
				}
			}
		}
		flat = append(flat, lines...)
		end := len(flat)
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
	maxOffset := len(flat) - height
	if maxOffset < 0 {
		maxOffset = 0
	}
	if offset > maxOffset {
		offset = maxOffset
	}
	if offset < 0 {
		offset = 0
	}

	out := make([]string, 0, height)
	for index := offset; index < offset+height && index < len(flat); index++ {
		out = append(out, flat[index])
	}
	for len(out) < height {
		out = append(out, "")
	}
	return out
}

func (m Model) renderModal(width, height int) string {
	overlay := m.overlay
	if overlay == nil && m.input != nil {
		overlay = m.inputOverlay()
	}
	if overlay == nil && m.picker != nil {
		overlay = m.pickerOverlay()
	}
	if overlay == nil && m.finder != nil {
		overlay = m.finderOverlay()
	}
	if overlay == nil {
		return ""
	}

	boxWidth := min(104, width-4)
	boxHeight := min(36, height-2)
	if boxWidth < 30 {
		boxWidth = width
	}
	if boxHeight < 8 {
		boxHeight = height
	}

	contentHeight := boxHeight - 3
	contentWidth := boxWidth - 4
	lines := wrapForWidth(overlay.Lines, contentWidth)
	if overlay.Compact {
		// Title line, borders and one spare line.
		boxHeight = min(boxHeight, len(lines)+5)
		contentHeight = boxHeight - 3
	}
	if contentHeight > 0 && len(lines) > contentHeight {
		offset := overlay.Offset
		if offset > len(lines)-contentHeight {
			offset = len(lines) - contentHeight
		}
		if offset < 0 {
			offset = 0
		}
		lines = lines[offset : offset+contentHeight]
	}

	pane := ui.Pane(overlay.Title, lines, boxWidth, boxHeight, true)
	paneLines := ui.BackgroundLines(strings.Split(pane, "\n"), boxWidth, ui.PanelBg)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, strings.Join(paneLines, "\n"))
}

func marker(selected bool) string {
	if selected {
		return ui.Selected.Render("▌ ")
	}
	return "  "
}

func nameStyle(name string, selected, invalid bool) string {
	if invalid {
		return ui.Faint.Render(name)
	}
	if selected {
		return ui.Selected.Render(name)
	}
	return ui.Text.Render(name)
}

func dash(value string) string {
	if value == "" {
		return "—"
	}
	return value
}

func totalLabel(total, maxPoints *float64) string {
	if total == nil || maxPoints == nil {
		return "—"
	}
	return formatPoints(total) + "/" + formatPoints(maxPoints)
}

func plural(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

func gradeLabel(grade, gradeMax *float64, lode *bool) string {
	if grade == nil {
		return "—"
	}
	max := 10.0
	if gradeMax != nil {
		max = *gradeMax
	}
	label := fmt.Sprintf("%s/%s", formatGrade(grade), formatPoints(&max))
	if lode != nil && *lode {
		label += " e lode"
	}
	return label
}

func gradeTag(grade, gradeMax *float64, lode *bool) string {
	if grade == nil {
		return ""
	}
	label := "voto " + gradeLabel(grade, gradeMax, lode)
	if *grade < 6 {
		return ui.ChipRed(label)
	}
	return ui.ChipGreen(label)
}

func gradeTagLine(grade, gradeMax *float64, lode *bool, details string) string {
	tag := gradeTag(grade, gradeMax, lode)
	if tag == "" {
		return ui.DimStyle.Render(details)
	}
	return tag + " " + ui.DimStyle.Render(details)
}
