package app

import (
	"fmt"
	"strings"

	"didattica-tui/internal/ui"
)

type keyHint struct {
	key  string
	desc string
}

type keySection struct {
	title string
	hints []keyHint
}

func (m Model) contextName() string {
	return m.contextNameFor(m.focus)
}

func (m Model) contextNameFor(focus Focus) string {
	if m.mode == ModeGrades {
		return "grades"
	}
	mode := "corrections"
	if m.mode == ModeTests {
		mode = "tests"
	}
	if m.mode == ModeSingleGrades {
		mode = "single grades"
	}
	side := "left"
	if focus == FocusRight {
		side = "right"
	}
	return mode + " · " + side
}

func (m Model) helpOverlay() *Overlay {
	global := keySection{
		title: "Global",
		hints: []keyHint{
			{"↑/↓ j/k", "move the cursor"},
			{"tab", "switch pane"},
			{"/", "fuzzy find in the focused pane (students in Grades)"},
			{",", "sort the focused list"},
			{"ctrl+o", "go back to the previous view/location"},
			{"ctrl+i", "go forward (ctrl+n also works; most terminals send ctrl+i as tab)"},
			{"mouse", "click rows/cards, wheel scrolls, click picker/finder results"},
			{"1 / 2 / 3 / 4", "corrections / tests / grades / single grades"},
			{"d", "delete the selection (a popup always asks for confirmation)"},
			{"u", "undo the last delete"},
			{"r", "reload the snapshot"},
			{"g", "prefix: s shell · x files · t/c test/correction in grades · g top"},
			{"?", "toggle this help"},
			{"q / ctrl+c", "quit"},
			{"esc", "close overlay / cancel g"},
		},
	}

	manifestEditor := keySection{
		title: "Manifest editor",
		hints: []keyHint{
			{"j/k ↑/↓", "previous / next row"},
			{"ctrl+d / ctrl+u", "snap to the next / previous section (alt+d / alt+u also work)"},
			{"h/l ←/→", "previous / next column"},
			{"0 / $", "first / last column"},
			{"gg / G", "first / last row"},
			{"K / J", "move 5 rows up / down"},
			{"tab / shift+tab", "cycle the active set (header values and point columns)"},
			{"/", "fuzzy find the rows of this editor (fields, sections, exercises)"},
			{"m", "open the corresponding manifest (correction → cohort, single grade → cohort file)"},
			{"i / enter", "edit the selected value (shared value for per-set properties)"},
			{"s", "substitute the selected value (starts empty; esc keeps the original)"},
			{"o", "edit individual values per set"},
			{"ge", "open the selected exercise file in the external editor"},
			{"a / ga", "show / hide optional fields (corrections start with score + comment only)"},
			{"enter / ctrl+s", "save · in a multiline comment enter adds a newline, ctrl+s saves"},
			{"e", "edit the selected multiline field in the external editor"},
			{"t", "open the referenced test manifest (correction manifests)"},
			{"space", "toggle a boolean property"},
			{"E", "open the file in the external editor"},
			{"1-4", "switch pane; the overlay hides here and is restored when you come back"},
			{"esc", "close the editor"},
		},
	}

	correctionsLeft := keySection{
		title: "Corrections · left",
		hints: []keyHint{
			{"enter", "compile/watch the test + edit its manifest in the TUI"},
			{"s", "compile/watch stats.typ + zathura"},
			{"t", "tests mode at the manifest test"},
			{"e", "edit manifest.json in a popup"},
			{"E", "edit manifest.json in the external editor"},
			{"n", "create a new single-grade file in this class"},
			{"d", "delete the whole cohort (manifest, answers, corrections)"},
			{"gs", "shell in the cohort directory"},
			{"gx", "file manager in the cohort directory"},
		},
	}

	correctionsRight := keySection{
		title: "Corrections · right",
		hints: []keyHint{
			{"enter", "compile/watch correction + zathura + edit its JSON in the TUI"},
			{"s", "compile/watch stats.typ for this cohort"},
			{"t", "tests mode at the effective test"},
			{"e", "edit correction.json in a popup"},
			{"E", "edit correction.json in the external editor"},
			{"n", "add a single grade to this student (pick or create the file)"},
			{"d", "delete this student's correction file"},
			{"gs", "shell in the cohort directory"},
			{"gx", "file manager in the cohort directory"},
		},
	}

	testsLeft := keySection{
		title: "Tests · left",
		hints: []keyHint{
			{"enter", "compile/watch the test + edit its manifest in the TUI"},
			{"c", "compile/watch the test (set picker when >1)"},
			{"t", "tests mode (already here)"},
			{"e", "edit the test descriptor in a popup"},
			{"E", "edit the test descriptor in the external editor"},
			{"d", "delete the whole test directory"},
			{"gs", "shell in the test directory"},
			{"gx", "file manager in the test directory"},
		},
	}

	testsRight := keySection{
		title: "Tests · right",
		hints: []keyHint{
			{"enter", "compile/watch correction + zathura + edit its JSON in the TUI"},
			{"t", "tests mode (already here)"},
			{"e", "edit correction.json in a popup"},
			{"E", "edit correction.json in the external editor"},
			{"d", "delete the correction file behind this attempt"},
			{"gs", "shell in the cohort directory"},
			{"gx", "file manager in the cohort directory"},
		},
	}

	grades := keySection{
		title: "Grades",
		hints: []keyHint{
			{"[ / ]", "previous / next class"},
			{"H / L", "previous / next month"},
			{"←/→ h/l", "previous / next grade (same student)"},
			{"0 / $", "first / last grade of the selected student"},
			{"↑/↓ j/k", "previous / next student"},
			{"K / J", "move 5 students up / down"},
			{"tab", "cycle tests inside the selected month cell"},
			{"enter", "open the selected grade JSON (individual grades) or compile/edit the correction in the TUI"},
			{"n", "add a grade to the selected student"},
			{"5", "edit the selected individual grade"},
			{"e", "edit the selected grade in the in-TUI editor"},
			{"E", "edit the selected grade JSON in the external editor"},
			{"t", "edit/watch the corresponding test"},
			{"gt", "open the corresponding test tab"},
			{"gc", "open the corresponding correction tab"},
			{"a", "edit the annotation in a popup"},
			{"A", "edit the annotation in the editor"},
			{"o", "override the selected correction grade"},
			{"d", "delete the selected grade (its correction file, or the single-grade entry)"},
			{"x", "toggle count-in-stats"},
			{"gx", "toggle empty months"},
			{"s", "toggle the details panel"},
			{"i", "toggle the legend overlay (colors and symbols)"},
		},
	}

	singleGrades := keySection{
		title: "Single grades",
		hints: []keyHint{
			{"tab", "switch pane"},
			{"↑/↓ j/k", "previous / next file or grade"},
			{"enter / e", "edit the selected file manifest or single grade in the TUI"},
			{"E", "open the selected file in the external editor"},
			{"n", "new single-grade file (left) or new grade for the selected student (right)"},
			{"d", "delete the selected file (left) or single grade (right)"},
			{"/", "fuzzy find"},
			{",", "sort"},
			{"gs / gx", "shell / file manager"},
		},
	}

	// Current context first, then the rest, with global navigation at the top.
	sections := []keySection{global}
	if m.manifest != nil {
		sections = append(sections, keySection{
			title: manifestEditor.title + "  (current)",
			hints: manifestEditor.hints,
		})
	} else {
		current := keySection{}
		others := []keySection{}

		switch m.mode {
		case ModeGrades:
			current = grades
			others = []keySection{correctionsLeft, correctionsRight, testsLeft, testsRight, singleGrades}
		case ModeSingleGrades:
			if m.focus == FocusLeft {
				current = singleGrades
				others = []keySection{correctionsLeft, correctionsRight, testsLeft, testsRight, grades}
			} else {
				current = singleGrades
				others = []keySection{correctionsLeft, correctionsRight, testsLeft, testsRight, grades}
			}
		case ModeTests:
			if m.focus == FocusLeft {
				current = testsLeft
				others = []keySection{testsRight, correctionsLeft, correctionsRight, grades, singleGrades}
			} else {
				current = testsRight
				others = []keySection{testsLeft, correctionsLeft, correctionsRight, grades, singleGrades}
			}
		default:
			if m.focus == FocusLeft {
				current = correctionsLeft
				others = []keySection{correctionsRight, testsLeft, testsRight, grades, singleGrades}
			} else {
				current = correctionsRight
				others = []keySection{correctionsLeft, testsLeft, testsRight, grades, singleGrades}
			}
		}

		sections = append(sections, keySection{
			title: current.title + "  (current)",
			hints: current.hints,
		})
		sections = append(sections, others...)
	}

	lines := []string{
		ui.DimStyle.Render("Context: " + m.contextName()),
		"",
		ui.DimStyle.Render("Invalid entries are dimmed with a ⚠ count. Overrides are marked ⚑."),
		ui.DimStyle.Render("Zathura reloads on PDF changes; press R there if your setup does not."),
		"",
	}

	for index, section := range sections {
		lines = append(lines, ui.Section.Render(section.title))
		for _, hint := range section.hints {
			lines = append(lines, fmt.Sprintf(
				"  %s %s",
				ui.KeyStyle.Render(ui.PadRight(hint.key, 10)),
				ui.DimStyle.Render(hint.desc),
			))
		}
		if index < len(sections)-1 {
			lines = append(lines, "")
		}
	}

	return &Overlay{Title: "Keybindings", Lines: lines}
}

func (m Model) pickerOverlay() *Overlay {
	if m.picker == nil {
		return nil
	}
	instruction := "↑/↓ choose · enter confirm · esc cancel"
	if m.picker.Kind == PickerSort {
		instruction = "↑/↓ or number/letter · enter confirm · esc cancel"
	}
	lines := []string{
		ui.DimStyle.Render(instruction),
		"",
	}
	for index, item := range m.picker.Items {
		line := "  " + item.Label
		if index == m.picker.Cursor {
			line = ui.Selected.Render("▌ " + item.Label)
		}
		lines = append(lines, line)
	}
	return &Overlay{Title: m.picker.Title, Lines: lines, Compact: m.picker.Kind == PickerDelete}
}

func wrapForWidth(lines []string, width int) []string {
	if width <= 0 {
		return lines
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		// Styled lines are assumed short; only wrap plain long lines.
		if strings.Contains(line, "\x1b[") {
			out = append(out, line)
			continue
		}
		if len([]rune(line)) <= width {
			out = append(out, line)
			continue
		}
		out = append(out, ui.Wrap(line, width)...)
	}
	return out
}
