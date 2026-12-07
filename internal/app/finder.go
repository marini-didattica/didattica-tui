package app

import (
	"fmt"
	"sort"
	"strings"

	"didattica-tui/internal/ui"
)

// Finder is the fuzzy search state for one pane. When Manifest is set the
// search targets the rows of the open manifest editor instead of a list.
type Finder struct {
	Target   Focus
	Query    string
	Matches  []int
	Cursor   int
	Manifest bool
}

type finderEntry struct {
	position int
	label    string
	search   string
}

type finderMatch struct {
	position int
	score    int
}

func (m Model) finderEntries(target Focus) []finderEntry {
	entries := make([]finderEntry, 0, m.leftCount()+m.rightCount())
	if target == FocusLeft {
		switch m.mode {
		case ModeTests:
			for position := 0; position < m.leftCount(); position++ {
				test := m.testAt(position)
				if test == nil {
					continue
				}
				entries = append(entries, finderEntry{
					position: position,
					label:    test.Name,
					search:   test.Name,
				})
			}
		case ModeSingleGrades:
			for position, index := range m.singleGradeOrder() {
				cohort := m.state.Cohorts[index]
				label := cohort.Class + " / " + cohort.Name
				entries = append(entries, finderEntry{
					position: position,
					label:    label,
					search:   label,
				})
			}
		default:
			for position := 0; position < m.leftCount(); position++ {
				cohort := m.cohortAt(position)
				if cohort == nil {
					continue
				}
				label := cohort.Class + " / " + cohort.Name
				entries = append(entries, finderEntry{
					position: position,
					label:    label,
					search:   label,
				})
			}
		}
		return entries
	}

	if m.mode == ModeSingleGrades {
		for position, entry := range m.singleGradeEntries() {
			label := fmt.Sprintf("%s · #%d", entry.StudentName, entry.Index+1)
			entries = append(entries, finderEntry{
				position: position,
				label:    label,
				search:   entry.StudentName + " " + entry.StudentKey + " " + entry.Cohort,
			})
		}
		return entries
	}

	if m.mode == ModeGrades {
		class, ok := m.selectedGradeClass()
		if !ok {
			return entries
		}
		for position, student := range class.Students {
			label := fmt.Sprintf("%s · %s", student.Name, class.Name)
			entries = append(entries, finderEntry{
				position: position,
				label:    label,
				search:   student.Name + " " + student.Slug + " " + class.Name,
			})
		}
		return entries
	}

	switch m.mode {
	case ModeTests:
		for position := 0; position < m.rightCount(); position++ {
			attempt := m.attemptAt(position)
			if attempt == nil {
				continue
			}
			label := fmt.Sprintf("%s · %s/%s", attempt.DisplayName, attempt.Class, attempt.Cohort)
			entries = append(entries, finderEntry{
				position: position,
				label:    label,
				search:   attempt.DisplayName + " " + attempt.Slug + " " + attempt.Class + "/" + attempt.Cohort,
			})
		}
	default:
		for position := 0; position < m.rightCount(); position++ {
			student := m.studentAt(position)
			if student == nil {
				continue
			}
			label := fmt.Sprintf("%s · %s/%s", student.DisplayName, student.Class, student.Cohort)
			entries = append(entries, finderEntry{
				position: position,
				label:    label,
				search:   student.DisplayName + " " + student.Slug + " " + student.Class + "/" + student.Cohort,
			})
		}
	}
	return entries
}

// manifestFinderEntries lists the rows of the open manifest editor: every
// property (with its group and current value), every section banner, every
// exercise and the total row.
func (m Model) manifestFinderEntries() []finderEntry {
	editor := m.manifest
	if editor == nil {
		return nil
	}
	rows := editor.rows()
	entries := make([]finderEntry, 0, len(rows))
	for index, row := range rows {
		var label, search string
		switch row.Kind {
		case meRowField:
			field := editor.Fields[row.Field]
			label = field.Group + " · " + field.Label
			search = label
			if value, _ := editor.fieldDisplay(field); value != "" && value != "—" {
				search += " " + value
			}
		case meRowCategory:
			id, _ := editor.cellDisplay(row, 0)
			tag, _ := editor.cellDisplay(row, 1)
			title, _ := editor.cellDisplay(row, 2)
			label = strings.TrimSpace(id + " · " + tag + " — " + title)
			search = label
		case meRowExercise:
			id, _ := editor.cellDisplay(row, 0)
			title, _ := editor.cellDisplay(row, 1)
			label = strings.TrimSpace(id + " · " + title)
			search = label
		case meRowTotal:
			label = "TOTAL"
			search = label
		default:
			continue
		}
		entries = append(entries, finderEntry{position: index, label: label, search: search})
	}
	return entries
}

func (m *Model) openFinder() {
	cursor := m.rightCursor
	target := m.focus
	if m.mode == ModeGrades {
		cursor = m.gradesRow
		target = FocusRight
	} else if m.focus == FocusLeft {
		cursor = m.leftCursor
	}
	m.finder = &Finder{Target: target, Cursor: cursor}
	m.refreshFinder(true)
}

// openManifestFinder starts a fuzzy search over the rows of the open editor.
func (m *Model) openManifestFinder() {
	if m.manifest == nil {
		return
	}
	m.finder = &Finder{Manifest: true, Cursor: m.manifest.Row}
	m.refreshFinder(true)
}

// finderEntryList returns the entries of the active finder, whichever scope
// it targets (a pane list or the rows of the open manifest editor).
func (m Model) finderEntryList() []finderEntry {
	if m.finder == nil {
		return nil
	}
	if m.finder.Manifest {
		return m.manifestFinderEntries()
	}
	return m.finderEntries(m.finder.Target)
}

func (m *Model) refreshFinder(keepCursor bool) {
	if m.finder == nil {
		return
	}
	entries := m.finderEntryList()
	query := strings.TrimSpace(m.finder.Query)

	if query == "" {
		matches := make([]int, 0, len(entries))
		for _, entry := range entries {
			matches = append(matches, entry.position)
		}
		m.finder.Matches = matches
		if !keepCursor {
			m.finder.Cursor = 0
		}
		m.clampFinderCursor()
		return
	}

	scored := make([]finderMatch, 0, len(entries))
	for _, entry := range entries {
		if score, ok := fuzzyScore(query, entry.search); ok {
			scored = append(scored, finderMatch{position: entry.position, score: score})
		}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].position < scored[j].position
	})

	matches := make([]int, len(scored))
	for index, match := range scored {
		matches[index] = match.position
	}
	m.finder.Matches = matches
	if !keepCursor {
		m.finder.Cursor = 0
	}
	m.clampFinderCursor()
}

func (m *Model) clampFinderCursor() {
	if m.finder == nil {
		return
	}
	if m.finder.Cursor < 0 {
		m.finder.Cursor = 0
	}
	if m.finder.Cursor >= len(m.finder.Matches) {
		m.finder.Cursor = len(m.finder.Matches) - 1
	}
	if m.finder.Cursor < 0 {
		m.finder.Cursor = 0
	}
}

func (m Model) finderLabel(target Focus, position int) string {
	for _, entry := range m.finderEntryList() {
		if entry.position == position {
			return entry.label
		}
	}
	return ""
}

// fuzzyScore does a case-insensitive subsequence match and rewards contiguous
// and word-boundary matches.
func fuzzyScore(query, target string) (int, bool) {
	q := []rune(strings.ToLower(query))
	t := []rune(strings.ToLower(target))
	if len(q) == 0 {
		return 0, true
	}

	score := 0
	index := 0
	previous := -2
	for _, wanted := range q {
		found := false
		for index < len(t) {
			if t[index] != wanted {
				index++
				continue
			}
			score++
			if index == previous+1 {
				score += 3
			}
			if index == 0 || isFinderBoundary(t[index-1]) {
				score += 4
			}
			previous = index
			index++
			found = true
			break
		}
		if !found {
			return 0, false
		}
	}
	score -= len(t) / 8
	return score, true
}

func isFinderBoundary(value rune) bool {
	switch value {
	case ' ', '/', '-', '_', '·', '.', '\t':
		return true
	default:
		return false
	}
}

func (m Model) finderOverlay() *Overlay {
	if m.finder == nil {
		return nil
	}
	finder := m.finder
	lines := []string{
		ui.DimStyle.Render("type to filter · ↑/↓ choose · enter jump · esc cancel"),
		"",
		ui.Text.Render("> "+finder.Query) + ui.Cursor.Render(" "),
		"",
	}

	if len(finder.Matches) == 0 {
		lines = append(lines, ui.DimStyle.Render("no matches"))
		title := "Find · " + m.contextNameFor(finder.Target)
		if finder.Manifest && m.manifest != nil {
			title = "Find · " + m.manifest.Label
		}
		return &Overlay{Title: title, Lines: lines}
	}

	entries := m.finderEntryList()
	labels := make(map[int]string, len(entries))
	for _, entry := range entries {
		labels[entry.position] = entry.label
	}

	maxItems := 14
	if m.height > 0 && m.height-12 < maxItems {
		maxItems = m.height - 12
	}
	if maxItems < 3 {
		maxItems = 3
	}
	start := 0
	if finder.Cursor >= maxItems {
		start = finder.Cursor - maxItems + 1
	}
	end := start + maxItems
	if end > len(finder.Matches) {
		end = len(finder.Matches)
	}
	if start > 0 {
		lines = append(lines, ui.DimStyle.Render(fmt.Sprintf("… %d before", start)))
	}
	for index := start; index < end; index++ {
		label := labels[finder.Matches[index]]
		if index == finder.Cursor {
			lines = append(lines, ui.Selected.Render("▌ "+ui.Truncate(label, 88)))
		} else {
			lines = append(lines, "  "+ui.Truncate(label, 88))
		}
	}
	if end < len(finder.Matches) {
		lines = append(lines, ui.DimStyle.Render(fmt.Sprintf("… %d more", len(finder.Matches)-end)))
	}
	title := "Find · " + m.contextNameFor(finder.Target)
	if finder.Manifest && m.manifest != nil {
		title = "Find · " + m.manifest.Label
	}
	return &Overlay{Title: title, Lines: lines}
}
