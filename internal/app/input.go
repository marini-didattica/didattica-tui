package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"didattica-tui/internal/materiale"
	"didattica-tui/internal/ui"
)

// eventStudent finds the cohort and student behind one grade event.
func (m Model) eventStudent(event gradeEvent) (materiale.Cohort, materiale.Student, bool) {
	for cohortIndex := range m.state.Cohorts {
		cohort := m.state.Cohorts[cohortIndex]
		if cohort.Class != event.Class || cohort.Name != event.Cohort {
			continue
		}
		for studentIndex := range cohort.Students {
			student := cohort.Students[studentIndex]
			if student.Slug == event.StudentSlug {
				return cohort, student, true
			}
		}
	}
	return materiale.Cohort{}, materiale.Student{}, false
}

func (m Model) additionalGradeContext(event gradeEvent) (string, string, int, bool) {
	_, student, ok := m.eventStudent(event)
	if !ok || student.Kind != "additional" || student.CorrectionPath == nil || student.EntryIndex == nil {
		return "", "", 0, false
	}
	return *student.CorrectionPath, student.Slug, *student.EntryIndex, true
}

func (m Model) gradeDescriptorPath(event gradeEvent) (string, bool) {
	_, student, ok := m.eventStudent(event)
	if !ok || student.Kind == "additional" || student.CorrectionPath == nil {
		return "", false
	}
	return *student.CorrectionPath, true
}

// gradeEditPath is the JSON that owns the selected grade.
func (m Model) gradeEditPath(event gradeEvent) (string, bool) {
	if path, _, _, ok := m.additionalGradeContext(event); ok {
		return path, true
	}
	return m.gradeDescriptorPath(event)
}

func readJSONObject(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var object map[string]any
	if err := json.Unmarshal(data, &object); err != nil {
		return nil, err
	}
	return object, nil
}

func writeJSONObject(path string, object map[string]any) error {
	data, err := json.MarshalIndent(object, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func editAdditionalEntry(object map[string]any, studentSlug string, index int) (map[string]any, bool) {
	raw, ok := object[studentSlug]
	if !ok {
		return nil, false
	}
	entries, ok := raw.([]any)
	if !ok || index < 0 || index >= len(entries) {
		return nil, false
	}
	entry, ok := entries[index].(map[string]any)
	return entry, ok
}

func (m Model) openGradeAnnotationInput() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	if _, ok := m.gradeEditPath(event); !ok {
		m.setStatus("no editable grade selected", true)
		return m, nil
	}
	m.input = &InputState{
		Kind:  InputAnnotation,
		Event: event,
		Value: event.Annotation,
		Label: "Annotation · " + event.TestName,
	}
	return m, nil
}

func (m Model) editGradeAnnotation() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	path, ok := m.gradeEditPath(event)
	if !ok {
		m.setStatus("no editable grade selected", true)
		return m, nil
	}
	return m.editPath(path, "annotation")
}

func (m Model) openGradeOverrideInput() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	if _, ok := m.gradeDescriptorPath(event); !ok {
		m.setStatus("grade override is available only for correction grades", true)
		return m, nil
	}
	value := ""
	if event.GradeOverride {
		value = fmt.Sprintf("%.1f", event.Grade)
	}
	m.input = &InputState{
		Kind:  InputGradeOverride,
		Event: event,
		Value: value,
		Label: "Grade override · " + event.TestName,
	}
	return m, nil
}

func (m Model) openIndividualGradeInput() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	if _, _, _, ok := m.additionalGradeContext(event); !ok {
		m.setStatus("5 edits only individual grades", true)
		return m, nil
	}
	m.input = &InputState{
		Kind:  InputIndividualGrade,
		Event: event,
		Value: fmt.Sprintf("%.1f", event.Grade),
		Label: "Grade · " + event.TestName,
	}
	return m, nil
}

func (m Model) toggleGradeCountInStats() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}

	if path, studentKey, index, additional := m.additionalGradeContext(event); additional {
		object, err := readJSONObject(path)
		if err != nil {
			m.setStatus("read additional grades: "+err.Error(), true)
			return m, nil
		}
		entry, ok := editAdditionalEntry(object, studentKey, index)
		if !ok {
			m.setStatus("individual grade not found", true)
			return m, nil
		}
		counted := !event.CountInStats
		entry["count-in-stats"] = counted
		if err := writeJSONObject(path, object); err != nil {
			m.setStatus("write additional grades: "+err.Error(), true)
			return m, nil
		}
		if counted {
			m.setStatus("count-in-stats · on", false)
		} else {
			m.setStatus("count-in-stats · off", false)
		}
		return m, m.reloadCmd()
	}

	path, ok := m.gradeDescriptorPath(event)
	if !ok {
		m.setStatus("count-in-stats is available only for grades", true)
		return m, nil
	}
	object, err := readJSONObject(path)
	if err != nil {
		m.setStatus("read correction: "+err.Error(), true)
		return m, nil
	}
	counted := !event.CountInStats
	object["count-in-stats"] = counted
	if err := writeJSONObject(path, object); err != nil {
		m.setStatus("write correction: "+err.Error(), true)
		return m, nil
	}
	if counted {
		m.setStatus("count-in-stats · on", false)
	} else {
		m.setStatus("count-in-stats · off", false)
	}
	return m, m.reloadCmd()
}

func (m Model) handleInputKey(key string) (tea.Model, tea.Cmd) {
	if m.input == nil {
		return m, nil
	}
	switch key {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.input = nil
		m.setStatus("", false)
		return m, nil
	case "enter":
		return m.submitInput()
	case "backspace", "ctrl+h":
		runes := []rune(m.input.Value)
		if len(runes) > 0 {
			m.input.Value = string(runes[:len(runes)-1])
		}
		return m, nil
	case "ctrl+u":
		m.input.Value = ""
		return m, nil
	default:
		if len([]rune(key)) == 1 {
			m.input.Value += key
		}
		return m, nil
	}
}

func (m Model) submitInput() (tea.Model, tea.Cmd) {
	if m.input == nil {
		return m, nil
	}
	input := m.input
	m.input = nil

	if input.Kind == InputNewSingleGradeFile {
		return m.createSingleGradeFile(input)
	}

	if input.Kind == InputIndividualGrade {
		path, studentKey, index, ok := m.additionalGradeContext(input.Event)
		if !ok {
			m.setStatus("individual grade not found", true)
			return m, nil
		}
		value := strings.TrimSpace(strings.ReplaceAll(input.Value, ",", "."))
		grade, err := strconv.ParseFloat(value, 64)
		if err != nil {
			m.setStatus("invalid grade: "+input.Value, true)
			return m, nil
		}
		object, err := readJSONObject(path)
		if err != nil {
			m.setStatus("read additional grades: "+err.Error(), true)
			return m, nil
		}
		entry, ok := editAdditionalEntry(object, studentKey, index)
		if !ok {
			m.setStatus("individual grade not found", true)
			return m, nil
		}
		entry["grade"] = grade
		if err := writeJSONObject(path, object); err != nil {
			m.setStatus("write additional grades: "+err.Error(), true)
			return m, nil
		}
		m.setStatus("grade saved", false)
		return m, m.reloadCmd()
	}

	if input.Kind == InputAnnotation {
		if path, studentKey, index, additional := m.additionalGradeContext(input.Event); additional {
			object, err := readJSONObject(path)
			if err != nil {
				m.setStatus("read additional grades: "+err.Error(), true)
				return m, nil
			}
			entry, ok := editAdditionalEntry(object, studentKey, index)
			if !ok {
				m.setStatus("individual grade not found", true)
				return m, nil
			}
			value := strings.TrimSpace(input.Value)
			if value == "" {
				delete(entry, "annotation")
				m.setStatus("annotation cleared", false)
			} else {
				entry["annotation"] = value
				m.setStatus("annotation saved", false)
			}
			if err := writeJSONObject(path, object); err != nil {
				m.setStatus("write additional grades: "+err.Error(), true)
				return m, nil
			}
			return m, m.reloadCmd()
		}

		path, ok := m.gradeDescriptorPath(input.Event)
		if !ok {
			m.setStatus("this grade cannot be edited", true)
			return m, nil
		}
		object, err := readJSONObject(path)
		if err != nil {
			m.setStatus("read correction: "+err.Error(), true)
			return m, nil
		}
		value := strings.TrimSpace(input.Value)
		if value == "" {
			delete(object, "annotation")
			m.setStatus("annotation cleared", false)
		} else {
			object["annotation"] = value
			m.setStatus("annotation saved", false)
		}
		if err := writeJSONObject(path, object); err != nil {
			m.setStatus("write correction: "+err.Error(), true)
			return m, nil
		}
		return m, m.reloadCmd()
	}

	path, ok := m.gradeDescriptorPath(input.Event)
	if !ok {
		m.setStatus("this grade cannot be edited", true)
		return m, nil
	}
	object, err := readJSONObject(path)
	if err != nil {
		m.setStatus("read correction: "+err.Error(), true)
		return m, nil
	}

	value := strings.TrimSpace(strings.ReplaceAll(input.Value, ",", "."))
	if value == "" {
		delete(object, "grade-override")
		m.setStatus("grade override cleared", false)
	} else {
		grade, err := strconv.ParseFloat(value, 64)
		if err != nil {
			m.setStatus("invalid grade: "+input.Value, true)
			return m, nil
		}
		object["grade-override"] = grade
		m.setStatus("grade override · "+strconv.FormatFloat(grade, 'f', 1, 64), false)
	}

	if err := writeJSONObject(path, object); err != nil {
		m.setStatus("write correction: "+err.Error(), true)
		return m, nil
	}
	return m, m.reloadCmd()
}

func (m Model) inputOverlay() *Overlay {
	if m.input == nil {
		return nil
	}
	hint := "enter save · esc cancel"
	switch m.input.Kind {
	case InputGradeOverride:
		hint = "enter save · empty clears the override · esc cancel"
	case InputIndividualGrade:
		hint = "enter save · esc cancel"
	case InputNewSingleGradeFile:
		hint = "enter create · letters, numbers, - and _ · esc cancel"
	}
	return &Overlay{
		Title: m.input.Label,
		Lines: []string{
			ui.DimStyle.Render(hint),
			"",
			ui.Text.Render("> " + m.input.Value + "▌"),
		},
	}
}

func (m Model) openGradeItem() (tea.Model, tea.Cmd) {
	event, ok := m.selectedGradeEvent()
	if !ok {
		m.setStatus("no grade selected", false)
		return m, nil
	}
	if _, _, _, additional := m.additionalGradeContext(event); additional {
		// A single vote has no PDF to compile: open its TUI editor directly.
		return m.editGradeCorrectionTUI()
	}
	return m.openGradeCorrectionFile()
}
