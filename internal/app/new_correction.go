package app

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
)

// newCorrectionFromPane backs `n` in the corrections pane: it creates a new
// cohort folder and opens the same manifest editor used by existing cohorts.
func (m Model) newCorrectionFromPane() (tea.Model, tea.Cmd) {
	defaultClass := ""
	if cohort := m.selectedCohort(); cohort != nil {
		defaultClass = cohort.Class
	}
	return m.openNewCorrectionClassPicker(defaultClass)
}

func (m Model) openNewCorrectionClassPicker(defaultClass string) (tea.Model, tea.Cmd) {
	classes := m.singleGradeClasses()
	if len(classes) == 0 {
		if defaultClass == "" {
			m.setStatus("no classes in the snapshot", true)
			return m, nil
		}
		classes = []string{defaultClass}
	}
	if len(classes) == 1 {
		return m.openNewCorrectionFolderInput(classes[0])
	}

	items := make([]PickerItem, 0, len(classes))
	cursor := 0
	for index, class := range classes {
		items = append(items, PickerItem{Label: class, Class: class})
		if class == defaultClass {
			cursor = index
		}
	}
	m.picker = &Picker{
		Title:  "New correction folder · choose a class",
		Kind:   PickerCorrectionClass,
		Items:  items,
		Cursor: cursor,
	}
	return m, nil
}

func (m Model) openNewCorrectionFolderInput(class string) (tea.Model, tea.Cmd) {
	if class == "" {
		m.setStatus("no class selected", false)
		return m, nil
	}
	m.input = &InputState{
		Kind:     InputNewCorrectionFolder,
		Label:    "New correction folder · " + class,
		NewClass: class,
	}
	return m, nil
}

// createCorrectionFolder creates the cohort directory and a manifest with the
// same editable fields as an existing correction manifest, then opens it.
func (m Model) createCorrectionFolder(input *InputState) (tea.Model, tea.Cmd) {
	name := sanitizeSingleGradeName(input.Value)
	if name == "" {
		m.setStatus("folder name required", true)
		return m, nil
	}
	class := input.NewClass
	if class == "" {
		m.setStatus("no class selected", true)
		return m, nil
	}

	dir := filepath.Join(m.root, "content", "raw", "private", "admin", "corrections", class, name)
	if _, err := os.Stat(dir); err == nil {
		m.setStatus("correction folder already exists: "+class+"/"+name, true)
		return m, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		m.setStatus("create correction folder: "+err.Error(), true)
		return m, nil
	}
	for _, sub := range []string{"correzioni", "risposte"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			m.setStatus("create correction folder: "+err.Error(), true)
			return m, nil
		}
	}

	object := map[string]any{
		"$schema": "../../../misc/manifest.schema.json",
		"version": 1,
		"date":    time.Now().Format(time.DateOnly),
		"publish": false,
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	if err := writeJSONObject(manifestPath, object); err != nil {
		m.setStatus("write manifest: "+err.Error(), true)
		return m, nil
	}

	next, _ := m.openManifestObject(
		manifestPath,
		"manifest · "+class+"/"+name,
		manifestCorrection,
		object,
		nil,
	)
	editor := next.(Model)
	editor.setStatus(fmt.Sprintf("created correction %s/%s · fill the manifest", class, name), false)
	return editor, editor.reloadCmd()
}
