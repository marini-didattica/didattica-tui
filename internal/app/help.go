package app

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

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
	if m.mode == ModeExtras {
		mode = "extras"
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
			{"tab", "switch pane in the list panes · cycle tests in the grades calendar"},
			{"/", "fuzzy find in the focused pane (students in Grades) or in an open picker"},
			{",", "sort the focused list pane"},
			{"s / S", "toggle count-in-stats: the selected item / the shared manifest"},
			{"p / P", "cycle publish on/off/grade-only: the selected item / the shared manifest"},
			{"ctrl+o / ctrl+p", "go back to the previous view/location"},
			{"ctrl+i / ctrl+n", "go forward (most terminals send ctrl+i as tab)"},
			{"mouse", "click rows/cards, wheel scrolls, click picker/finder results"},
			{"1 / 2 / 3 / 4 / 5", "switch pane (in Grades, 5 edits the selected individual grade)"},
			{"d", "delete the selection (list views confirm; seating-plan cells delete directly)"},
			{"u", "undo the last delete (or the last seating-cell edit)"},
			{"r", "reload the snapshot"},
			{"g", "prefix: s shell (stats in grades) · x files (empty months in grades) · t/c test/correction in grades · g top"},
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
			{"y / p", "copy the value under the cursor / paste it into the selected field"},
			{"ctrl+o / ctrl+p · ctrl+i / ctrl+n", "back / forward across manifests opened with m (without history it leaves the editor)"},
			{"ge", "open the selected exercise file in the external editor"},
			{"gt / gc", "go to the correction's test / correction in the corresponding pane"},
			{"a / ga", "show / hide advanced manifest fields and optional per-set fields"},
			{"enter", "save the edited value (multiline: saves the whole comment)"},
			{"shift+enter", "insert a newline in a multiline value (alt+enter and ctrl+j work too)"},
			{"e", "edit the selected multiline field in the external editor"},
			{"t", "open the referenced test manifest (correction manifests)"},
			{"c", "compile/watch this test or correction and open the PDF viewer"},
			{"space", "toggle a boolean property"},
			{"E", "open the file in the external editor"},
			{"1-5", "switch pane; the overlay hides here and is restored when you come back"},
			{"esc", "close the editor"},
		},
	}

	correctionsLeft := keySection{
		title: "Corrections · left",
		hints: []keyHint{
			{"enter", "compile/watch the test + edit its manifest in the integrated editor"},
			{"s / S", "count-in-stats: this cohort manifest / the shared manifest"},
			{"p / P", "cycle publish on/off/grade-only: this cohort manifest / the shared manifest"},
			{"C", "compile/watch stats.typ + zathura"},
			{"t", "tests mode at the manifest test"},
			{"e", "edit manifest.json in the integrated editor"},
			{"E", "edit manifest.json in the external editor"},
			{"n", "create a new correction folder (choose the class; default: the selected one)"},
			{"d", "delete the whole cohort (manifest, answers, corrections)"},
			{"ctrl+u / ctrl+d", "previous / next class"},
			{"gs", "shell in the cohort directory"},
			{"gx", "file manager in the cohort directory"},
		},
	}

	correctionsRight := keySection{
		title: "Corrections · right",
		hints: []keyHint{
			{"enter", "compile/watch the correction and edit it in the integrated editor"},
			{"s / S", "count-in-stats: this correction / the shared manifest"},
			{"p / P", "cycle publish on/off/grade-only: this correction override / the cohort manifest"},
			{"C", "compile/watch stats.typ for this cohort"},
			{"t", "tests mode at the effective test"},
			{"e", "edit correction.json in the integrated editor"},
			{"E", "edit correction.json in the external editor"},
			{"n", "add a single grade to this student (pick or create the file; the new-file class defaults to the selected one)"},
			{"d", "delete this student's correction file"},
			{"ctrl+u / ctrl+d", "previous / next class"},
			{"gs", "shell in the cohort directory"},
			{"gx", "file manager in the cohort directory"},
		},
	}

	testsLeft := keySection{
		title: "Tests · left",
		hints: []keyHint{
			{"enter", "compile/watch the test + edit its manifest in the integrated editor"},
			{"c", "compile/watch the test (set picker when >1)"},
			{"t", "tests mode (already here)"},
			{"e", "edit the test descriptor in the integrated editor"},
			{"E", "edit the test descriptor in the external editor"},
			{"s / S / p / P", "not available on a test descriptor: toggle them on its cohort"},
			{"d", "delete the whole test directory"},
			{"gs", "shell in the test directory"},
			{"gx", "file manager in the test directory"},
		},
	}

	testsRight := keySection{
		title: "Tests · right",
		hints: []keyHint{
			{"enter", "compile/watch the correction and edit it in the integrated editor"},
			{"t", "tests mode (already here)"},
			{"e", "edit correction.json in the integrated editor"},
			{"E", "edit correction.json in the external editor"},
			{"s / S", "count-in-stats: this correction / the shared manifest"},
			{"p / P", "cycle publish on/off/grade-only: this correction override / the cohort manifest"},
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
			{"enter", "single votes open the integrated editor; test votes compile and open the correction"},
			{"n", "add a grade to the selected student (choose or create the file; / searches the student list)"},
			{"5", "edit the selected individual grade"},
			{"e", "edit the selected grade in the integrated editor"},
			{"E", "edit the selected grade JSON in the external editor"},
			{"t", "open the corresponding test manifest in the integrated editor"},
			{"c", "open the cohort's shared correction manifest in the integrated editor"},
			{"gt", "open the corresponding test tab"},
			{"gc", "open the corresponding correction tab"},
			{"a", "edit the annotation in a popup"},
			{"A", "edit the annotation in the integrated editor"},
			{"o", "override the selected correction grade"},
			{"s", "toggle count-in-stats for the selected grade (x is an alias)"},
			{"S", "toggle count-in-stats in the shared manifest"},
			{"p", "cycle publish on/off/grade-only for the selected vote (per-vote override where the backend allows it)"},
			{"P", "cycle publish on/off/grade-only in the manifest"},
			{"i", "toggle the legend overlay (colors and symbols)"},
			{"d", "delete the selected grade (its correction file, or the single-grade entry)"},
			{"gs", "compile/watch the cohort stats.typ + zathura"},
			{"ctrl+s", "toggle the details panel"},
			{"gx", "toggle empty months"},
		},
	}

	singleGrades := keySection{
		title: "Single grades",
		hints: []keyHint{
			{"tab", "switch pane"},
			{"↑/↓ j/k", "previous / next file or grade"},
			{"ctrl+u / ctrl+d", "previous / next class"},
			{"enter / e", "edit the selected file manifest or single grade in the integrated editor"},
			{"E", "open the selected file in the external editor"},
			{"n", "new single-grade file (left; choose the class) or new grade in the selected file (right; / searches the student list)"},
			{"s / S", "count-in-stats: the selected file/grade / the whole file"},
			{"p / P", "cycle publish on/off/grade-only: the selected grade override / the whole file"},
			{"d", "delete the selected file (left) or single grade (right)"},
			{"/", "fuzzy find"},
			{",", "sort"},
			{"gs / gx", "shell / file manager"},
		},
	}

	extras := keySection{
		title: "Extras",
		hints: []keyHint{
			{"]/[", "previous / next extra feature"},
			{"h/l", "previous / next class"},
			{"enter / click", "extract a random student from the selected class"},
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
			others = []keySection{correctionsLeft, correctionsRight, testsLeft, testsRight, singleGrades, extras}
		case ModeExtras:
			current = extras
			others = []keySection{correctionsLeft, correctionsRight, testsLeft, testsRight, grades, singleGrades}
		case ModeSingleGrades:
			if m.focus == FocusLeft {
				current = singleGrades
				others = []keySection{correctionsLeft, correctionsRight, testsLeft, testsRight, grades, extras}
			} else {
				current = singleGrades
				others = []keySection{correctionsLeft, correctionsRight, testsLeft, testsRight, grades, extras}
			}
		case ModeTests:
			if m.focus == FocusLeft {
				current = testsLeft
				others = []keySection{testsRight, correctionsLeft, correctionsRight, grades, singleGrades, extras}
			} else {
				current = testsRight
				others = []keySection{testsLeft, correctionsLeft, correctionsRight, grades, singleGrades, extras}
			}
		default:
			if m.focus == FocusLeft {
				current = correctionsLeft
				others = []keySection{correctionsRight, testsLeft, testsRight, grades, singleGrades, extras}
			} else {
				current = correctionsRight
				others = []keySection{correctionsLeft, testsLeft, testsRight, grades, singleGrades, extras}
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

	keyWidth := 10
	for _, section := range sections {
		for _, hint := range section.hints {
			if width := lipgloss.Width(hint.key); width > keyWidth {
				keyWidth = width
			}
		}
	}

	for index, section := range sections {
		lines = append(lines, ui.Section.Render(section.title))
		for _, hint := range section.hints {
			lines = append(lines, fmt.Sprintf(
				"  %s %s",
				ui.KeyStyle.Render(ui.PadRight(hint.key, keyWidth)),
				ui.DimStyle.Render(hint.desc),
			))
		}
		if index < len(sections)-1 {
			lines = append(lines, "")
		}
	}

	return &Overlay{Title: "Keybindings", Lines: lines}
}

// pickerHeaderLines is how many lines precede the items in a picker overlay.
// The mouse hit test uses it to map a click to its item.
func pickerHeaderLines(picker *Picker) int {
	if picker != nil && picker.Searching {
		return 3
	}
	return 2
}

func (m Model) pickerOverlay() *Overlay {
	if m.picker == nil {
		return nil
	}
	instruction := "↑/↓ choose · / search · enter confirm · esc cancel"
	if m.picker.Kind == PickerSort {
		instruction = "↑/↓ or number/letter · / search · enter confirm · esc cancel"
	}
	if m.picker.Kind == PickerDelete {
		instruction = "↑/↓ choose · enter confirm · esc cancel"
	}
	lines := []string{ui.DimStyle.Render(instruction)}
	if m.picker.Searching {
		instruction = "type to filter · ↑/↓ choose · enter confirm · esc clear search"
		lines[0] = ui.DimStyle.Render(instruction)
		lines = append(lines, ui.Text.Render("> "+m.picker.Query)+ui.Cursor.Render(" "))
	}
	lines = append(lines, "")
	for index, item := range m.picker.Items {
		line := "  " + item.Label
		if index == m.picker.Cursor {
			line = ui.Selected.Render("▌ " + item.Label)
		}
		lines = append(lines, line)
	}
	if len(m.picker.Items) == 0 {
		lines = append(lines, ui.DimStyle.Render("no matches"))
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
