package app

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"didattica-tui/internal/ui"
)

const (
	// A card is always 5 cells: [left border] + a 3-cell grade body + [right
	// border]. Solid border bars mark an override test, dotted braille bars a
	// vote that is not published. Optional markers are appended on the right,
	// followed by one trailing blank cell when at least one marker is present.
	gradeCardBodyWidth      = 3
	gradeCardMinWidth       = gradeCardBodyWidth + 2
	gradeNumberWidth        = 5
	gradeCardGap            = 2
	gradeCohortGap          = 2
	gradeMonthGap           = 2
	gradeNameGap            = 3 // " │ "
	gradeNameMax            = 28
	gradeNameMin            = 12
	gradeMonthLabelMinWidth = 8
)

type gradeColorStyle struct {
	Background ui.AdaptiveColor
	Text       ui.AdaptiveColor
	Fail       ui.AdaptiveColor
}

var gradePalette = []gradeColorStyle{
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#cfe2ff"), Dark: lipgloss.Color("#1e3a5f")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#0b2a4a"), Dark: lipgloss.Color("#e6edf3")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ff8a80")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#d1f2d8"), Dark: lipgloss.Color("#1f4d2e")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#0f3d20"), Dark: lipgloss.Color("#e6f4ea")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ff8a80")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#fff3bf"), Dark: lipgloss.Color("#5c4a00")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#4a3b00"), Dark: lipgloss.Color("#fff4d6")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ff9e9e")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#e6d6ff"), Dark: lipgloss.Color("#3b2b5e")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#2e1b55"), Dark: lipgloss.Color("#efe7ff")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ff8fa3")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#cff4fc"), Dark: lipgloss.Color("#0f4c5c")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#063a47"), Dark: lipgloss.Color("#e0f7fa")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ff8a80")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#ffe0c2"), Dark: lipgloss.Color("#5a3200")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#4a2500"), Dark: lipgloss.Color("#fff0e0")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ff9b9b")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#c6f6e5"), Dark: lipgloss.Color("#174a3a")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#063a2c"), Dark: lipgloss.Color("#e0fff5")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ff8a80")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#dcd6ff"), Dark: lipgloss.Color("#2c2b6b")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#1f1b4d"), Dark: lipgloss.Color("#e8e7ff")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ff9aa2")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#f3e3c3"), Dark: lipgloss.Color("#4a3a1e")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#3f2e0f"), Dark: lipgloss.Color("#fff6e0")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ffb3b3")},
	},
	{
		Background: ui.AdaptiveColor{Light: lipgloss.Color("#ffd6e7"), Dark: lipgloss.Color("#5a1f3a")},
		Text:       ui.AdaptiveColor{Light: lipgloss.Color("#4a1028"), Dark: lipgloss.Color("#ffe6f0")},
		Fail:       ui.AdaptiveColor{Light: lipgloss.Color("#a61b1b"), Dark: lipgloss.Color("#ffb0b0")},
	},
}

var gradeOverrideColor = ui.AdaptiveColor{Light: lipgloss.Color("#6b21a8"), Dark: lipgloss.Color("#ffd166")}

func gradeColorFor(index int) gradeColorStyle {
	if len(gradePalette) == 0 {
		return gradeColorStyle{
			Background: ui.Accent,
			Text:       ui.Ink,
			Fail:       ui.Red,
		}
	}
	index %= len(gradePalette)
	if index < 0 {
		index += len(gradePalette)
	}
	return gradePalette[index]
}

func (m Model) renderGradesBody(width, height int) string {
	data := m.gradeData()
	if len(data.Classes) == 0 {
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center,
			ui.DimStyle.Render("No grades"))
	}

	class := data.Classes[0]
	if m.gradesClass >= 0 && m.gradesClass < len(data.Classes) {
		class = data.Classes[m.gradesClass]
	}

	statsWidth := 0
	if m.gradesPanelOpen && width >= 72 {
		statsWidth = 30
		if width < 100 {
			statsWidth = 25
		}
	}
	calendarWidth := width
	if statsWidth > 0 {
		calendarWidth = width - statsWidth - 1
		if calendarWidth < 40 {
			calendarWidth = width
			statsWidth = 0
		}
	}

	bar := m.renderGradeClassBar(data.Classes, class.Name, calendarWidth)
	barHeight := lipgloss.Height(bar)
	calendarHeight := height - 1 - barHeight
	if calendarHeight < 6 {
		calendarHeight = 6
	}

	calendar := m.renderGradeCalendar(class, calendarWidth, calendarHeight)
	if m.gradesLegend {
		calendar = ui.OverlayBottomRightFlush(calendar, m.renderGradeLegend(class))
	}
	left := lipgloss.JoinVertical(lipgloss.Left, "", bar, calendar)
	if statsWidth == 0 {
		return left
	}
	stats := m.renderGradeSidePanel(class, statsWidth, height-1)
	stats = strings.Join(ui.BackgroundLines(strings.Split(stats, "\n"), statsWidth, ui.PanelBg), "\n")
	right := lipgloss.JoinVertical(lipgloss.Left, "", stats)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func (m Model) renderGradeClassBar(classes []gradeClassData, selected string, width int) string {
	parts := []string{ui.Section.Render("CLASSES")}
	hover := m.gradeClassHover()
	idle := lipgloss.NewStyle().Foreground(ui.Dim).Padding(0, 1)
	for index, class := range classes {
		if class.Name == selected {
			parts = append(parts, ui.ChipAccent(class.Name))
		} else if hover == index {
			parts = append(parts, ui.ChipHover(class.Name))
		} else {
			parts = append(parts, idle.Render(class.Name))
		}
	}
	line := strings.Join(parts, "  ")
	return lipgloss.NewStyle().MaxWidth(width).Render(line)
}

type gradeMonthCohortColumn struct {
	cohort gradeMonthCohort
	width  int
}

type gradeMonthColumn struct {
	month      gradeMonth
	index      int
	cohorts    []gradeMonthCohortColumn
	groupWidth int
	width      int
}

type gradeCalendarLayout struct {
	bodyHeight  int
	innerWidth  int
	numberWidth int
	nameWidth   int
	columns     []gradeMonthColumn
	rowStart    int
	rowEnd      int
}

func (m Model) gradeCalendarLayout(class gradeClassData, width, height int) (gradeCalendarLayout, bool) {
	layout := gradeCalendarLayout{
		bodyHeight: height - 3,
		innerWidth: width - 4,
	}
	if layout.bodyHeight < 2 {
		layout.bodyHeight = 2
	}
	if layout.innerWidth < 10 {
		layout.innerWidth = 10
	}

	months := m.gradeMonths(class)
	if len(months) == 0 || len(class.Students) == 0 {
		return layout, false
	}

	layout.numberWidth = gradeNumberWidth
	layout.nameWidth = m.gradeNameWidth(class, layout.innerWidth-layout.numberWidth)
	monthAvail := layout.innerWidth - layout.numberWidth - layout.nameWidth - gradeNameGap
	if monthAvail < gradeCardMinWidth {
		monthAvail = gradeCardMinWidth
	}

	layout.columns = gradeMonthColumns(class, months, m.gradesMonth, monthAvail)
	widths := allocateGradeColumnWidths(monthAvail, layout.columns)
	for index := range layout.columns {
		layout.columns[index].width = widths[index]
	}

	rowHeight := layout.bodyHeight - 2
	start := 0
	if rowHeight > 0 && m.gradesRow >= rowHeight {
		start = m.gradesRow - rowHeight + 1
	}
	if start+rowHeight > len(class.Students) {
		start = len(class.Students) - rowHeight
	}
	if start < 0 {
		start = 0
	}
	end := start + rowHeight
	if end > len(class.Students) {
		end = len(class.Students)
	}
	layout.rowStart = start
	layout.rowEnd = end
	return layout, true
}

func (m Model) renderGradeCalendar(class gradeClassData, width, height int) string {
	title := "Grades · " + class.Name
	layout, ok := m.gradeCalendarLayout(class, width, height)
	if !ok {
		return ui.Pane(title, []string{ui.DimStyle.Render("No grades in this class")}, width, height, true)
	}
	bodyHeight := layout.bodyHeight
	innerWidth := layout.innerWidth
	numberWidth := layout.numberWidth
	nameWidth := layout.nameWidth
	columns := layout.columns

	lines := make([]string, 0, bodyHeight)
	hoverRow, hoverMonth, hoverCard, hoverOK := m.gradeCellHover()
	header := ui.DimStyle.Render(gradeNumberCell("#", numberWidth)) +
		gradePadLeft(ui.Section.Render("STUDENT"), nameWidth) + ui.DimStyle.Render(" │ ")
	for columnIndex, column := range columns {
		if columnIndex > 0 {
			header += strings.Repeat(" ", gradeMonthGap)
		}
		label := centerGradeText(truncateGradeCells(column.month.Label, column.width), column.width)
		if column.index == m.gradesMonth {
			label = ui.Selected.Render(label)
		} else {
			label = ui.DimStyle.Render(label)
		}
		header += label
	}
	lines = append(lines, header)
	rule := []rune(strings.Repeat("─", innerWidth))
	if junction := numberWidth + nameWidth + 1; junction >= 0 && junction < len(rule) {
		rule[junction] = '┼'
	}
	lines = append(lines, ui.DimStyle.Render(string(rule)))

	for row := layout.rowStart; row < layout.rowEnd; row++ {
		student := class.Students[row]
		selectedRow := row == m.gradesRow
		highlightRow := selectedRow && m.cfg.HighlightSelectedRow
		name := truncateGradeCells(student.Name, max(1, nameWidth-2))
		markerText := marker(selectedRow)
		if highlightRow {
			markerText = lipgloss.NewStyle().
				Foreground(ui.Accent).
				Bold(true).
				Background(ui.SelBg).
				Render("▌ ")
			name = lipgloss.NewStyle().
				Foreground(ui.Accent).
				Bold(true).
				Background(ui.SelBg).
				Render(name)
		} else if selectedRow {
			name = ui.Selected.Render(name)
		} else {
			name = ui.Text.Render(name)
		}
		nameCell := markerText + name
		nameCell += gradeRowFill(nameWidth-lipgloss.Width(nameCell), highlightRow)
		numberCell := gradeNumberCell(row+1, numberWidth)
		if highlightRow {
			numberCell = lipgloss.NewStyle().
				Foreground(ui.Accent).
				Bold(true).
				Background(ui.SelBg).
				Render(numberCell)
		} else if hoverOK && row == hoverRow {
			numberCell = ui.BackgroundLines([]string{numberCell}, numberWidth, ui.HoverBg)[0]
			nameCell = ui.BackgroundLines([]string{nameCell}, nameWidth, ui.HoverBg)[0]
		} else {
			numberCell = ui.DimStyle.Render(numberCell)
		}
		divider := " │ "
		if highlightRow {
			divider = lipgloss.NewStyle().Foreground(ui.Dim).Background(ui.SelBg).Render(divider)
		} else {
			divider = ui.DimStyle.Render(divider)
		}
		line := numberCell + nameCell + divider
		for columnIndex, column := range columns {
			if columnIndex > 0 {
				line += gradeRowFill(gradeMonthGap, highlightRow)
			}
			events := m.gradeEvents(student, column.month.Key)
			cardCursor := m.gradeCardCursor(events)
			cell := ""
			for cohortIndex, cohortColumn := range column.cohorts {
				if cohortIndex > 0 {
					cell += gradeRowFill(gradeCohortGap, highlightRow)
				}
				cards := ""
				for slotIndex, slot := range gradeCardSlots(events, cohortColumn.cohort.Key) {
					if slotIndex > 0 {
						cards += gradeRowFill(gradeCardGap, highlightRow)
					}
					selected := selectedRow && column.index == m.gradesMonth && slot.index == cardCursor
					hovered := hoverOK && row == hoverRow && column.index == hoverMonth && slot.index == hoverCard
					cards += renderGradeCard(
						events[slot.index],
						cohortColumn.cohort.ColorIndex,
						selected,
						highlightRow,
						hovered,
					)
				}
				cell += gradeLeftCell(cards, cohortColumn.width, highlightRow)
			}
			left := (column.width - column.groupWidth) / 2
			if left < 0 {
				left = 0
			}
			right := column.width - left - column.groupWidth
			if right < 0 {
				right = 0
			}
			line += gradeRowFill(left, highlightRow) + cell + gradeRowFill(right, highlightRow)
		}
		lines = append(lines, line)
	}
	if len(class.Students) == 0 {
		lines = append(lines, ui.DimStyle.Render("No students"))
	}

	return ui.Pane(title, lines, width, height, true)
}

func (m Model) gradeNameWidth(class gradeClassData, innerWidth int) int {
	maxName := 0
	for _, student := range class.Students {
		if width := lipgloss.Width(student.Name); width > maxName {
			maxName = width
		}
	}
	nameWidth := maxName + 2
	if nameWidth < gradeNameMin {
		nameWidth = gradeNameMin
	}
	if nameWidth > gradeNameMax {
		nameWidth = gradeNameMax
	}
	if nameWidth > innerWidth-8 {
		nameWidth = max(8, innerWidth-8)
	}
	return nameWidth
}

func gradeMonthCohortLayouts(class gradeClassData, monthKey string) []gradeMonthCohortColumn {
	cohorts := class.MonthCohorts[monthKey]
	columns := make([]gradeMonthCohortColumn, 0, len(cohorts))
	for _, cohort := range cohorts {
		width := 0
		for _, student := range class.Students {
			slots := gradeCardSlots(student.Events[monthKey], cohort.Key)
			if rowWidth := gradeSlotsWidth(slots); rowWidth > width {
				width = rowWidth
			}
		}
		if width < gradeCardMinWidth {
			width = gradeCardMinWidth
		}
		columns = append(columns, gradeMonthCohortColumn{
			cohort: cohort,
			width:  width,
		})
	}
	return columns
}

func gradeMonthGroupWidth(cohorts []gradeMonthCohortColumn) int {
	width := 0
	for index, cohort := range cohorts {
		if index > 0 {
			width += gradeCohortGap
		}
		width += cohort.width
	}
	return width
}

func gradeMonthMinWidth(month gradeMonth, cohorts []gradeMonthCohortColumn) int {
	labelWidth := lipgloss.Width(month.Label)
	if labelWidth < gradeMonthLabelMinWidth {
		labelWidth = gradeMonthLabelMinWidth
	}
	return max(labelWidth, gradeMonthGroupWidth(cohorts))
}

func gradeMonthColumns(class gradeClassData, months []gradeMonth, selected, avail int) []gradeMonthColumn {
	minWidths := make([]int, len(months))
	for index, month := range months {
		minWidths[index] = gradeMonthMinWidth(month, gradeMonthCohortLayouts(class, month.Key))
	}

	start, end := 0, len(months)
	total := (len(months) - 1) * gradeMonthGap
	for _, value := range minWidths {
		total += value
	}
	if total > avail {
		start, end = selected, selected+1
		if start < 0 {
			start = 0
		}
		if end > len(months) {
			end = len(months)
		}
		used := minWidths[start]
		for {
			added := false
			if end < len(months) && used+gradeMonthGap+minWidths[end] <= avail {
				used += gradeMonthGap + minWidths[end]
				end++
				added = true
			}
			if start > 0 && used+gradeMonthGap+minWidths[start-1] <= avail {
				used += gradeMonthGap + minWidths[start-1]
				start--
				added = true
			}
			if !added {
				break
			}
		}
	}

	columns := make([]gradeMonthColumn, 0, end-start)
	for index := start; index < end; index++ {
		cohorts := gradeMonthCohortLayouts(class, months[index].Key)
		columns = append(columns, gradeMonthColumn{
			month:      months[index],
			index:      index,
			cohorts:    cohorts,
			groupWidth: gradeMonthGroupWidth(cohorts),
		})
	}
	return columns
}

func allocateGradeColumnWidths(total int, columns []gradeMonthColumn) []int {
	if len(columns) == 0 {
		return nil
	}
	minWidths := make([]int, len(columns))
	used := (len(columns) - 1) * gradeMonthGap
	sumMinimum := 0
	for index, column := range columns {
		minWidths[index] = gradeMonthMinWidth(column.month, column.cohorts)
		sumMinimum += minWidths[index]
	}
	widths := append([]int(nil), minWidths...)
	extra := total - used - sumMinimum
	if extra <= 0 {
		return widths
	}
	weights := make([]int, len(columns))
	sumWeights := 0
	for index, column := range columns {
		weight := 0
		for _, cohort := range column.cohorts {
			weight += max(1, cohort.cohort.Slots)
		}
		if weight == 0 {
			weight = 1
		}
		weights[index] = weight
		sumWeights += weight
	}
	distributed := 0
	for index := range columns {
		share := extra * weights[index] / sumWeights
		widths[index] += share
		distributed += share
	}
	for index := 0; distributed < extra; index = (index + 1) % len(widths) {
		widths[index]++
		distributed++
	}
	return widths
}

func gradeCardWidthFor(event gradeEvent) int {
	markers := 0
	if !event.CountInStats {
		markers++
	}
	switch event.GradeAdjusted {
	case "raised", "lowered":
		markers++
	}
	if event.Annotation != "" {
		markers++
	}
	if event.GradeOverride {
		markers++
	}
	if markers == 0 {
		return gradeCardMinWidth
	}
	return gradeCardMinWidth + 1 + markers + 1
}

// gradeUnpublishedColor marks the dotted left bar of a correction that is not
// published at all (red), while gradeOnlyColor marks a grade-only correction
// (yellow): the grade is shown but the correction folder is not uploaded.
var (
	gradeUnpublishedColor = ui.AdaptiveColor{Light: lipgloss.Color("#c92a2a"), Dark: lipgloss.Color("#ff6b6b")}
	gradeOnlyColor        = ui.AdaptiveColor{Light: lipgloss.Color("#9a6700"), Dark: lipgloss.Color("#e0af68")}
)

func gradePublishState(event gradeEvent) string {
	if event.PublishState != "" {
		return event.PublishState
	}
	if event.Published {
		return "on"
	}
	return "off"
}

func renderGradeCard(event gradeEvent, colorIndex int, selected, highlighted, hovered bool) string {
	palette := gradeColorFor(colorIndex)
	text := centerGradeText(formatGradeValue(event), gradeCardBodyWidth)

	foreground := palette.Text
	if event.HasGrade && event.Grade < 6 {
		foreground = palette.Fail
	}
	bodyStyle := lipgloss.NewStyle().
		Background(palette.Background).
		Foreground(foreground)
	if selected {
		bodyStyle = bodyStyle.Bold(true).Reverse(true)
	}
	if hovered {
		bodyStyle = bodyStyle.Background(ui.HoverBg)
	}

	// The box is always 5 cells wide. A dotted braille bar on the left marks
	// a vote that is not fully published: yellow for grade-only, red for
	// unpublished. A solid bar on the right marks an override test. All
	// states can show at once.
	leftGlyph, leftMarked := " ", false
	leftColor := gradeUnpublishedColor
	switch gradePublishState(event) {
	case "grade-only":
		leftGlyph, leftMarked = "⡇", true
		leftColor = gradeOnlyColor
	case "off":
		leftGlyph, leftMarked = "⡇", true
		leftColor = gradeUnpublishedColor
	}
	rightGlyph, rightMarked := " ", false
	if event.Override {
		rightGlyph, rightMarked = "🮇", true
	}

	borderStyle := func(color ui.AdaptiveColor, marked bool) lipgloss.Style {
		style := lipgloss.NewStyle().Background(palette.Background)
		if marked {
			style = style.Foreground(color).Bold(true)
		}
		return style
	}

	return borderStyle(leftColor, leftMarked).Render(leftGlyph) +
		bodyStyle.Render(text) +
		borderStyle(gradeOverrideColor, rightMarked).Render(rightGlyph) +
		renderGradeMarkers(event, gradeCardWidthFor(event)-gradeCardMinWidth, highlighted)
}

// renderGradeMarkers appends the optional symbols to the right of the grade
// base. A leading blank separates them from the box and a trailing blank keeps
// the card from ending directly on a symbol.
func renderGradeMarkers(event gradeEvent, width int, highlighted bool) string {
	if width <= 0 {
		return ""
	}
	markers := make([]string, 0, width)
	markers = append(markers, " ")
	if !event.CountInStats {
		markers = append(markers, "⊘")
	}
	switch event.GradeAdjusted {
	case "raised":
		markers = append(markers, "↑")
	case "lowered":
		markers = append(markers, "↓")
	}
	if event.Annotation != "" {
		markers = append(markers, "!")
	}
	if event.GradeOverride {
		markers = append(markers, "◆")
	}
	for len(markers) < width {
		markers = append(markers, " ")
	}

	var result strings.Builder
	for _, marker := range markers {
		// Markers sit outside the coloured grade box, so they normally keep the
		// terminal background; on the highlighted row they inherit the row
		// background like the rest of the line.
		style := lipgloss.NewStyle()
		if highlighted {
			style = style.Background(ui.SelBg)
		}
		switch marker {
		case "⊘":
			style = style.Foreground(ui.Dim).Bold(true)
		case "↑", "↓":
			style = style.Foreground(ui.Dim)
		case "!", "◆":
			style = style.Foreground(ui.Dim).Bold(true)
		}
		result.WriteString(style.Render(marker))
	}
	return result.String()
}

type gradeCardSlot struct {
	index int
	width int
}

func gradeCardSlots(events []gradeEvent, cohortKey string) []gradeCardSlot {
	slots := make([]gradeCardSlot, 0)
	for index, event := range events {
		if gradeCohortKey(event.Class, event.Cohort) != cohortKey {
			continue
		}
		slots = append(slots, gradeCardSlot{index: index, width: gradeCardWidthFor(event)})
	}
	return slots
}

func gradeSlotsWidth(slots []gradeCardSlot) int {
	width := 0
	for index, slot := range slots {
		if index > 0 {
			width += gradeCardGap
		}
		width += slot.width
	}
	return width
}

func formatGradeValue(event gradeEvent) string {
	if !event.HasGrade {
		return "—"
	}
	text := fmt.Sprintf("%.1f", event.Grade)
	if event.Grade >= 10 {
		// 10 and 10L are already three cells wide; no decimal tail.
		text = fmt.Sprintf("%.0f", event.Grade)
	}
	if event.Lode {
		text += "L"
	}
	return text
}

func formatGradeEvent(event gradeEvent) string {
	text := formatGradeValue(event)
	if !event.HasGrade {
		return text
	}
	switch event.GradeAdjusted {
	case "raised":
		text += "↑"
	case "lowered":
		text += "↓"
	}
	return text
}

func formatGradeStat(value float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", value), "0"), ".")
}

func truncateGradeCells(value string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(value) <= width {
		return value
	}
	runes := []rune(value)
	for len(runes) > 0 {
		candidate := string(runes) + "…"
		if lipgloss.Width(candidate) <= width {
			return candidate
		}
		runes = runes[:len(runes)-1]
	}
	return "…"
}

func centerGradeText(text string, width int) string {
	if width <= 0 {
		return ""
	}
	visible := lipgloss.Width(text)
	if visible >= width {
		return truncateGradeCells(text, width)
	}
	left := (width - visible) / 2
	right := width - visible - left
	return strings.Repeat(" ", left) + text + strings.Repeat(" ", right)
}

func gradePadLeft(value string, width int) string {
	visible := lipgloss.Width(value)
	if visible >= width {
		return value
	}
	return value + strings.Repeat(" ", width-visible)
}

// gradeNumberCell right-aligns a row number and leaves one trailing space.
func gradeNumberCell(value any, width int) string {
	text := fmt.Sprint(value)
	if width <= len(text)+1 {
		return text + " "
	}
	return strings.Repeat(" ", width-len(text)-1) + text + " "
}

func gradeRowFill(width int, highlighted bool) string {
	if width <= 0 {
		return ""
	}
	fill := strings.Repeat(" ", width)
	if !highlighted {
		return fill
	}
	return lipgloss.NewStyle().Background(ui.SelBg).Render(fill)
}

func gradeLeftCell(value string, width int, highlighted bool) string {
	visible := lipgloss.Width(value)
	if visible >= width {
		return value
	}
	return value + gradeRowFill(width-visible, highlighted)
}

func (m Model) renderGradeSidePanel(class gradeClassData, width, height int) string {
	event, ok := m.selectedGradeEvent()
	if !ok {
		return ui.Pane("Grade details", []string{ui.DimStyle.Render("No grade selected")}, width, height, false)
	}

	lines := []string{
		ui.Section.Render("SELECTED TEST"),
		ui.Text.Render(truncateGradeCells(event.TestName, max(1, width-6))),
		ui.DimStyle.Render(truncateGradeCells(event.Cohort+" · "+event.Date, max(1, width-6))),
		ui.DimStyle.Render("set " + dash(event.Set)),
		"Grade      " + formatGradeEvent(event) + "/10",
	}
	if event.GradeAdjusted != "" && event.GradeAdjusted != "override" {
		lines = append(lines, ui.DimStyle.Render(
			"converted  "+formatGradeStat(event.GradeConverted)+" → "+
				formatGradeStat(event.Grade),
		))
	}
	if event.Override {
		lines = append(lines, ui.DimStyle.Render("override test"))
	}
	if event.GradeOverride {
		note := "override grade"
		if event.GradeOverrideReason != "" {
			note += ": " + event.GradeOverrideReason
		}
		lines = append(lines, ui.DimStyle.Render(truncateGradeCells(note, max(1, width-6))))
	}
	if !event.CountInStats {
		lines = append(lines, ui.DimStyle.Render("not counted in stats"))
	}
	if gradePublishState(event) == "off" {
		lines = append(lines, ui.DimStyle.Render("not published"))
	} else if gradePublishState(event) == "grade-only" {
		lines = append(lines, ui.DimStyle.Render("grade-only · correction not uploaded"))
	}
	if event.Annotation != "" {
		lines = append(lines, "", ui.Section.Render("ANNOTATION"))
		for _, line := range ui.Wrap(event.Annotation, max(1, width-6)) {
			lines = append(lines, ui.Text.Render(line))
		}
	}

	return ui.Pane("Grade details", lines, width, height, false)
}
