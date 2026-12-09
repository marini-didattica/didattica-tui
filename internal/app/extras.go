package app

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"didattica-tui/internal/ui"
)

type extrasClass struct {
	Name     string
	Students []string
}

type extrasChip struct {
	Name  string
	Line  int
	X     int
	Width int
}

type extrasRandomState struct {
	Class     string
	Names     []string
	Current   string
	Running   bool
	Settled   bool
	Remaining int
	Delay     time.Duration
	RunID     int
}

type extrasTickMsg struct {
	runID int
}

func (m Model) extrasFeatures() []string {
	return []string{"random student"}
}

func (m Model) extrasFeatureName() string {
	features := m.extrasFeatures()
	if m.extrasFeature < 0 || m.extrasFeature >= len(features) {
		return features[0]
	}
	return features[m.extrasFeature]
}

// extrasClasses groups the roster by class, falling back to the students that
// the snapshot already associates with each cohort.
func (m Model) extrasClasses() []extrasClass {
	names := make(map[string]map[string]bool)
	add := func(class, name string) {
		class = strings.TrimSpace(class)
		name = strings.TrimSpace(name)
		if class == "" || name == "" {
			return
		}
		if names[class] == nil {
			names[class] = make(map[string]bool)
		}
		names[class][name] = true
	}
	for _, student := range m.state.Roster {
		add(student.Class, student.DisplayName)
	}
	for _, cohort := range m.state.Cohorts {
		for _, student := range cohort.Students {
			add(student.Class, student.DisplayName)
		}
	}

	classes := make([]extrasClass, 0, len(names))
	for class, set := range names {
		values := make([]string, 0, len(set))
		for name := range set {
			values = append(values, name)
		}
		sort.Strings(values)
		classes = append(classes, extrasClass{Name: class, Students: values})
	}
	sort.Slice(classes, func(i, j int) bool {
		return strings.ToLower(classes[i].Name) < strings.ToLower(classes[j].Name)
	})
	return classes
}

func (m *Model) clampExtras() {
	classes := m.extrasClasses()
	if m.extrasFeature < 0 {
		m.extrasFeature = 0
	}
	if len(m.extrasFeatures()) > 0 && m.extrasFeature >= len(m.extrasFeatures()) {
		m.extrasFeature = len(m.extrasFeatures()) - 1
	}
	if m.extrasClass < 0 {
		m.extrasClass = 0
	}
	if m.extrasClass >= len(classes) {
		m.extrasClass = len(classes) - 1
	}
	if m.extrasClass < 0 {
		m.extrasClass = 0
	}
}

func (m Model) handleExtrasKey(key string) (tea.Model, tea.Cmd) {
	if m.pendingG {
		m.pendingG = false
		switch key {
		case "s":
			return m.goShell()
		case "x":
			return m.goExplorer()
		case "esc":
			m.setStatus("", false)
		}
		return m, nil
	}
	if key == "g" {
		m.pendingG = true
		m.setStatus("g…  s shell · x files · esc cancel", false)
		return m, nil
	}
	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "?":
		m.overlay = m.helpOverlay()
		return m, nil
	case "r":
		m.setStatus("reloading…", false)
		return m, m.reloadCmd()
	case "1":
		return m.switchMode(ModeCorrections)
	case "2":
		return m.switchMode(ModeTests)
	case "3":
		return m.switchMode(ModeGrades)
	case "4":
		return m.switchMode(ModeSingleGrades)
	case "]":
		m.extrasFeature = (m.extrasFeature + 1) % len(m.extrasFeatures())
		m.extrasRandom = extrasRandomState{}
		return m, nil
	case "[":
		m.extrasFeature = (m.extrasFeature - 1 + len(m.extrasFeatures())) % len(m.extrasFeatures())
		m.extrasRandom = extrasRandomState{}
		return m, nil
	case "l", "right", "j", "down":
		m.extrasClass++
		m.clampExtras()
		return m, nil
	case "h", "left", "k", "up":
		m.extrasClass--
		m.clampExtras()
		return m, nil
	case "enter", " ":
		return m.startExtrasRandom()
	}
	return m, nil
}

func (m Model) startExtrasRandom() (tea.Model, tea.Cmd) {
	classes := m.extrasClasses()
	if len(classes) == 0 {
		m.setStatus("no classes in the snapshot", true)
		return m, nil
	}
	if m.extrasClass < 0 || m.extrasClass >= len(classes) {
		m.extrasClass = 0
	}
	class := classes[m.extrasClass]
	if len(class.Students) == 0 {
		m.setStatus("no students in "+class.Name, true)
		return m, nil
	}
	m.extrasRun++
	m.extrasRandom = extrasRandomState{
		Class:     class.Name,
		Names:     append([]string(nil), class.Students...),
		Current:   class.Students[rand.Intn(len(class.Students))],
		Running:   true,
		Remaining: 16,
		Delay:     25 * time.Millisecond,
		RunID:     m.extrasRun,
	}
	m.setStatus("extracting from "+class.Name+"…", false)
	return m, m.extrasTickCmd(m.extrasRandom.RunID, m.extrasRandom.Delay)
}

func (m Model) extrasTickCmd(runID int, delay time.Duration) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg {
		return extrasTickMsg{runID: runID}
	})
}

func (m Model) handleExtrasTick(msg extrasTickMsg) (tea.Model, tea.Cmd) {
	state := &m.extrasRandom
	if !state.Running || msg.runID != state.RunID || len(state.Names) == 0 {
		return m, nil
	}
	state.Current = state.Names[rand.Intn(len(state.Names))]
	state.Remaining--
	if state.Remaining <= 0 {
		state.Running = false
		state.Settled = true
		m.setStatus("extracted "+state.Current, false)
		return m, nil
	}
	state.Delay = time.Duration(float64(state.Delay) * 1.15)
	if state.Delay > 300*time.Millisecond {
		state.Delay = 300 * time.Millisecond
	}
	return m, m.extrasTickCmd(state.RunID, state.Delay)
}

func (m Model) extrasView(width int) ([]string, []extrasChip) {
	lines := []string{
		ui.DimStyle.Render(ui.Truncate("]/[ cycle feature · j/k class · click a class or press enter to extract", width)),
		"",
		ui.Section.Render("EXTRAS · " + m.extrasFeatureName()),
		"",
	}

	chipLines, chips := m.extrasClassChips(width)
	offset := len(lines)
	for index := range chips {
		chips[index].Line += offset
	}
	lines = append(lines, chipLines...)
	lines = append(lines, "")

	state := m.extrasRandom
	if state.Current == "" {
		lines = append(lines, ui.DimStyle.Render("select a class to extract a random student"))
	} else {
		label := state.Class
		if label != "" {
			lines = append(lines, ui.DimStyle.Render(label))
		}
		nameStyle := lipgloss.NewStyle().Bold(true).Foreground(ui.Accent)
		lines = append(lines, "")
		if big, ok := bigTextLines(state.Current, width); ok {
			for _, line := range big {
				lines = append(lines, nameStyle.Render(line))
			}
			lines = append(lines, ui.DimStyle.Render(centerText(state.Current, width)))
		} else {
			lines = append(lines, nameStyle.Render(centerText(state.Current, width)))
		}
		lines = append(lines, "")
		if state.Running {
			lines = append(lines, ui.DimStyle.Render("extracting…"))
		} else {
			lines = append(lines, ui.Success.Render("selected"))
		}
	}
	if m.status != "" {
		lines = append(lines, "", extrasStatusStyle(m.statusErr).Render(ui.Truncate(m.status, width)))
	}
	return lines, chips
}

func (m Model) extrasClassChips(width int) ([]string, []extrasChip) {
	classes := m.extrasClasses()
	if len(classes) == 0 {
		return []string{ui.DimStyle.Render("No classes")}, nil
	}
	lines := make([]string, 0, 2)
	chips := make([]extrasChip, 0, len(classes))
	x := 0
	line := ""
	for index, class := range classes {
		label := class.Name
		rendered := ui.ChipDim(label)
		if index == m.extrasClass {
			rendered = ui.ChipAccent(label)
		}
		if m.hover.active && m.hover.kind == hoverExtrasClass && m.hover.index == index {
			rendered = ui.ChipHover(label)
		}
		chipWidth := lipgloss.Width(rendered)
		if x > 0 && x+chipWidth > width {
			lines = append(lines, line)
			line = ""
			x = 0
		}
		if x > 0 {
			line += " "
			x++
		}
		chips = append(chips, extrasChip{Name: class.Name, Line: len(lines), X: x, Width: chipWidth})
		line += rendered
		x += chipWidth
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines, chips
}

func centerText(value string, width int) string {
	value = ui.Truncate(value, width)
	padding := width - lipgloss.Width(value)
	if padding < 0 {
		padding = 0
	}
	left := padding / 2
	right := padding - left
	return strings.Repeat(" ", left) + value + strings.Repeat(" ", right)
}

func extrasStatusStyle(isErr bool) lipgloss.Style {
	if isErr {
		return ui.Error
	}
	return ui.Success
}

func (m Model) renderExtrasBody(width, height int) string {
	boxWidth := width
	boxHeight := height
	lines, _ := m.extrasView(boxWidth - 4)
	return ui.Pane(fmt.Sprintf("Extras · %s", m.extrasFeatureName()), lines, boxWidth, boxHeight, true)
}

func (m Model) extrasChipAt(mouse tea.Mouse) (int, bool) {
	_, chips := m.extrasView(m.width - 4)
	contentX := 2
	contentY := m.bodyTop() + 2
	line := mouse.Y - contentY
	if line < 0 {
		return 0, false
	}
	for index, chip := range chips {
		if chip.Line == line && mouse.X >= contentX+chip.X && mouse.X < contentX+chip.X+chip.Width {
			return index, true
		}
	}
	return 0, false
}

func (m Model) handleExtrasMouse(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	index, ok := m.extrasChipAt(mouse)
	if !ok {
		return m, nil
	}
	m.extrasClass = index
	m.clampExtras()
	return m.startExtrasRandom()
}
