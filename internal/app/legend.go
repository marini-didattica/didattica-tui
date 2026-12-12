package app

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"didattica-tui/internal/ui"
)

// legendCohortLimit caps the color list so the legend stays a small overlay
// even in classes with many cohorts.
const legendCohortLimit = 8

// renderGradeLegend builds the legend overlay of the calendar: the map from
// card colors to cohorts/tests of the selected class, and every symbol the
// grade cards can carry. It floats over the bottom-right corner of the
// calendar pane, toggled with i.
func (m Model) renderGradeLegend(class gradeClassData) string {
	lines := []string{ui.Section.Render("COLORS")}
	for index, cohort := range class.Cohorts {
		if index == legendCohortLimit {
			lines = append(lines, ui.DimStyle.Render(fmt.Sprintf("+ %d more", len(class.Cohorts)-index)))
			break
		}
		swatch := lipgloss.NewStyle().
			Background(gradeColorFor(cohort.ColorIndex).Background).
			Render("  ")
		text := swatch + " " + ui.Text.Render(cohort.Name)
		if cohort.MainTest != "" {
			text += ui.DimStyle.Render(" · " + cohort.MainTest)
		}
		lines = append(lines, text)
	}

	symbols := []struct {
		marker lipgloss.Style
		text   string
		note   string
	}{
		{lipgloss.NewStyle().Foreground(gradeUnpublishedColor).Bold(true), "⡇", "not published (red dotted left bar)"},
		{lipgloss.NewStyle().Foreground(gradeOnlyColor).Bold(true), "⡇", "grade-only (yellow dotted left bar)"},
		{lipgloss.NewStyle().Foreground(gradeOverrideColor).Bold(true), "🮇", "override test (solid right bar)"},
		{lipgloss.NewStyle().Foreground(ui.Dim).Bold(true), "⊘", "not counted in stats"},
		{lipgloss.NewStyle().Foreground(ui.Dim), "↑", "grade raised"},
		{lipgloss.NewStyle().Foreground(ui.Dim), "↓", "grade lowered"},
		{lipgloss.NewStyle().Foreground(ui.Dim).Bold(true), "!", "annotation"},
		{lipgloss.NewStyle().Foreground(ui.Dim).Bold(true), "◆", "grade override"},
	}
	lines = append(lines, "", ui.Section.Render("SYMBOLS"))
	for _, symbol := range symbols {
		lines = append(lines, symbol.marker.Render(symbol.text)+" "+ui.DimStyle.Render(symbol.note))
	}
	lines = append(lines,
		ui.Text.Render("—")+" "+ui.DimStyle.Render("no grade"),
		ui.Text.Render("10L")+" "+ui.DimStyle.Render("lode"),
	)

	width := 0
	for _, line := range lines {
		if lineWidth := lipgloss.Width(line); lineWidth > width {
			width = lineWidth
		}
	}
	pane := ui.Pane("Legend", lines, width+4, len(lines)+3, true)
	paneLines := ui.BackgroundLines(strings.Split(pane, "\n"), width+4, ui.PanelBg)
	return strings.Join(paneLines, "\n")
}
