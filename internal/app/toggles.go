package app

import (
	"fmt"

	"charm.land/bubbletea/v2"

	"didattica-tui/internal/materiale"
)

// boolProperty is a publish-related boolean shared by manifests and overrides.
type boolProperty string

const (
	propPublish boolProperty = "publish"
	propCount   boolProperty = "count-in-stats"
)

// boolTarget locates the manifest-level flag of the current selection and,
// when the backend supports it, the per-item override:
//   - single-grade files: file-level publish/count-in-stats + per-entry override
//   - correction cohorts: manifest publish/count-in-stats + per-correction
//     count-in-stats (corrections have no publish of their own)
type boolTarget struct {
	manifestPath    string
	manifestDefault bool

	itemPath    string // empty when the selection has no per-item override
	itemEntry   bool   // item is one entry of a single-grade file
	studentKey  string
	entryIndex  int
	itemDefault bool

	label string
}

// toggleBoolProperty toggles publish or count-in-stats for the current
// selection. With manifestOnly it always writes the manifest-level flag;
// otherwise the most specific override wins, falling back to the manifest
// when the selection has none.
func (m Model) toggleBoolProperty(prop boolProperty, manifestOnly bool) (tea.Model, tea.Cmd) {
	target, notice, ok := m.boolTargetFor(prop)
	if !ok {
		if notice != "" {
			m.setStatus(notice, false)
		}
		return m, nil
	}

	useItem := target.itemPath != "" && !manifestOnly
	scope := ""
	if !useItem {
		scope = " · manifest"
	}

	if prop == propPublish {
		current, err := m.readPublishState(target, useItem)
		if err != nil {
			m.setStatus("read: "+err.Error(), true)
			return m, nil
		}

		next := nextPublishState(current)
		if err := m.writePublishState(target, useItem, next); err != nil {
			m.setStatus("write: "+err.Error(), true)
			return m, nil
		}

		m.setStatus(fmt.Sprintf("%s · %s%s", prop, next, scope), false)
		return m, m.reloadCmd()
	}

	var (
		current bool
		err     error
	)
	if useItem {
		current, err = readItemBool(target, prop)
	} else {
		current, err = readJSONBool(target.manifestPath, string(prop), target.manifestDefault)
	}
	if err != nil {
		m.setStatus("read: "+err.Error(), true)
		return m, nil
	}

	next := !current
	if useItem {
		err = writeItemBool(target, prop, next)
	} else {
		err = writeJSONBool(target.manifestPath, string(prop), next)
	}
	if err != nil {
		m.setStatus("write: "+err.Error(), true)
		return m, nil
	}

	state := "off"
	if next {
		state = "on"
	}
	m.setStatus(fmt.Sprintf("%s · %s%s", prop, state, scope), false)
	return m, m.reloadCmd()
}

// publishStateFromJSON normalises a JSON publish value, accepting booleans
// from older descriptors.
func publishStateFromJSON(value any, fallback string) string {
	switch typed := value.(type) {
	case bool:
		if typed {
			return "on"
		}
		return "off"
	case string:
		if typed == "on" || typed == "off" || typed == "grade-only" {
			return typed
		}
	}
	return fallback
}

func nextPublishState(current string) string {
	switch current {
	case "on":
		return "off"
	case "grade-only":
		return "on"
	default:
		return "grade-only"
	}
}

func (m Model) readPublishState(target boolTarget, useItem bool) (string, error) {
	fallback := "off"
	if target.manifestDefault {
		fallback = "on"
	}
	if useItem {
		fallback = "off"
		if target.itemDefault {
			fallback = "on"
		}
	}

	if useItem && target.itemEntry {
		object, err := readJSONObject(target.itemPath)
		if err != nil {
			return fallback, err
		}
		entry, ok := editAdditionalEntry(object, target.studentKey, target.entryIndex)
		if !ok {
			return fallback, fmt.Errorf("grade %d of %s not found", target.entryIndex+1, target.studentKey)
		}
		return publishStateFromJSON(entry[string(propPublish)], fallback), nil
	}

	path := target.manifestPath
	if useItem {
		path = target.itemPath
	}
	object, err := readJSONObject(path)
	if err != nil {
		return fallback, err
	}
	return publishStateFromJSON(object[string(propPublish)], fallback), nil
}

func (m Model) writePublishState(target boolTarget, useItem bool, state string) error {
	if useItem && target.itemEntry {
		object, err := readJSONObject(target.itemPath)
		if err != nil {
			return err
		}
		entry, ok := editAdditionalEntry(object, target.studentKey, target.entryIndex)
		if !ok {
			return fmt.Errorf("grade %d of %s not found", target.entryIndex+1, target.studentKey)
		}
		defaultState := "off"
		if target.itemDefault {
			defaultState = "on"
		}
		if state == defaultState {
			delete(entry, string(propPublish))
		} else {
			entry[string(propPublish)] = state
		}
		return writeJSONObject(target.itemPath, object)
	}

	path := target.manifestPath
	if useItem {
		path = target.itemPath
	}
	object, err := readJSONObject(path)
	if err != nil {
		return err
	}
	if useItem {
		defaultState := "off"
		if target.itemDefault {
			defaultState = "on"
		}
		if state == defaultState {
			delete(object, string(propPublish))
		} else {
			object[string(propPublish)] = state
		}
	} else {
		object[string(propPublish)] = state
	}
	return writeJSONObject(path, object)
}

func (m Model) boolTargetFor(prop boolProperty) (boolTarget, string, bool) {
	switch m.mode {
	case ModeGrades:
		event, ok := m.selectedGradeEvent()
		if !ok {
			return boolTarget{}, "no grade selected", false
		}
		label := fmt.Sprintf("grade %s · %s", event.StudentName, event.TestName)
		if path, studentKey, index, additional := m.additionalGradeContext(event); additional {
			return m.additionalEntryTarget(path, studentKey, index, prop, label)
		}
		if path, ok := m.gradeDescriptorPath(event); ok {
			return m.correctionTarget(event.Class, event.Cohort, path, prop, label)
		}
		return boolTarget{}, "no file behind this grade", false

	case ModeCorrections:
		if m.focus == FocusLeft {
			cohort := m.selectedCohort()
			if cohort == nil {
				return boolTarget{}, "no cohort selected", false
			}
			return m.cohortTarget(*cohort, prop)
		}
		student := m.selectedStudent()
		if student == nil {
			return boolTarget{}, "no student selected", false
		}
		label := fmt.Sprintf("correction %s · %s", student.DisplayName, student.Cohort)
		if student.Kind == "additional" {
			if student.CorrectionPath == nil || student.EntryIndex == nil {
				return boolTarget{}, "no single-grade entry selected", false
			}
			return m.additionalEntryTarget(*student.CorrectionPath, student.Slug, *student.EntryIndex, prop, label)
		}
		if !student.HasCorrection || student.CorrectionPath == nil {
			return boolTarget{}, "no correction file for this student", false
		}
		return m.correctionTarget(student.Class, student.Cohort, *student.CorrectionPath, prop, label)

	case ModeTests:
		if m.focus == FocusLeft {
			test := m.selectedTest()
			if test == nil {
				return boolTarget{}, "no test selected", false
			}
			return boolTarget{}, fmt.Sprintf("%s has no %s property; toggle its cohort manifest", test.Name, prop), false
		}
		attempt := m.selectedAttempt()
		if attempt == nil {
			return boolTarget{}, "no attempt selected", false
		}
		if !attempt.HasCorrection || attempt.CorrectionPath == "" {
			return boolTarget{}, "no correction file behind this attempt", false
		}
		label := fmt.Sprintf("correction %s · %s", attempt.DisplayName, attempt.Cohort)
		return m.correctionTarget(attempt.Class, attempt.Cohort, attempt.CorrectionPath, prop, label)

	case ModeSingleGrades:
		cohort := m.selectedSingleGradeCohort()
		if m.focus == FocusLeft {
			if cohort == nil {
				return boolTarget{}, "no file selected", false
			}
			return m.cohortTarget(*cohort, prop)
		}
		entry, ok := m.selectedSingleGradeEntry()
		if !ok {
			return boolTarget{}, "no grade selected", false
		}
		label := fmt.Sprintf("grade %s · %s", entry.StudentName, entry.Title)
		return m.additionalEntryTarget(entry.Path, entry.StudentKey, entry.Index, prop, label)
	}
	return boolTarget{}, "nothing to toggle here", false
}

// cohortTarget points at a cohort manifest. Single-grade files are their own
// manifest, so the same helper covers both kinds.
func (m Model) cohortTarget(cohort materiale.Cohort, prop boolProperty) (boolTarget, string, bool) {
	if cohort.ManifestPath == "" {
		return boolTarget{}, "no manifest behind this cohort", false
	}
	label := fmt.Sprintf("%s %s/%s", cohortKindLabel(cohort.Kind), cohort.Class, cohort.Name)
	return boolTarget{
		manifestPath:    cohort.ManifestPath,
		manifestDefault: manifestBoolDefault(cohort.Kind, prop),
		label:           label,
	}, "", true
}

// correctionTarget points at a correction file and the manifest of its cohort.
// Both count-in-stats and publish can be overridden per correction; the
// override defaults to the manifest value.
func (m Model) correctionTarget(class, name, correctionPath string, prop boolProperty, label string) (boolTarget, string, bool) {
	cohort := m.cohortByName(class, name)
	if cohort == nil || cohort.ManifestPath == "" {
		return boolTarget{}, "cohort manifest not found", false
	}
	object, err := readJSONObject(cohort.ManifestPath)
	if err != nil {
		return boolTarget{}, "read the cohort manifest: " + err.Error(), false
	}
	def := manifestBool(object, prop)
	return boolTarget{
		manifestPath:    cohort.ManifestPath,
		manifestDefault: def,
		itemPath:        correctionPath,
		itemDefault:     def,
		label:           label,
	}, "", true
}

// manifestBool is the effective value of a manifest flag (schema defaults:
// publish off, count-in-stats on).
func manifestBool(object map[string]any, prop boolProperty) bool {
	if value, ok := object[string(prop)].(bool); ok {
		return value
	}
	return prop == propCount
}

// additionalEntryTarget points at one entry of a single-grade file. The entry
// defaults come from the file-level flags.
func (m Model) additionalEntryTarget(path, studentKey string, index int, prop boolProperty, label string) (boolTarget, string, bool) {
	object, err := readJSONObject(path)
	if err != nil {
		return boolTarget{}, "read: " + err.Error(), false
	}
	def := true
	if value, ok := object[string(prop)].(bool); ok {
		def = value
	}
	return boolTarget{
		manifestPath:    path,
		manifestDefault: def,
		itemPath:        path,
		itemEntry:       true,
		studentKey:      studentKey,
		entryIndex:      index,
		itemDefault:     def,
		label:           label,
	}, "", true
}

func (m Model) cohortByName(class, name string) *materiale.Cohort {
	for index := range m.state.Cohorts {
		if m.state.Cohorts[index].Class == class && m.state.Cohorts[index].Name == name {
			return &m.state.Cohorts[index]
		}
	}
	return nil
}

func cohortKindLabel(kind string) string {
	if kind == "additional" {
		return "single grades"
	}
	return "cohort"
}

func manifestBoolDefault(kind string, prop boolProperty) bool {
	if kind == "additional" {
		// Single-grade files default both flags to true.
		return true
	}
	// Cohort manifests default to published=false, counted=true.
	return prop == propCount
}

func readJSONBool(path, key string, def bool) (bool, error) {
	object, err := readJSONObject(path)
	if err != nil {
		return def, err
	}
	if value, ok := object[key].(bool); ok {
		return value, nil
	}
	return def, nil
}

func writeJSONBool(path, key string, value bool) error {
	object, err := readJSONObject(path)
	if err != nil {
		return err
	}
	object[key] = value
	return writeJSONObject(path, object)
}

// readItemBool reads a per-item override, falling back to its default.
func readItemBool(target boolTarget, prop boolProperty) (bool, error) {
	if target.itemEntry {
		object, err := readJSONObject(target.itemPath)
		if err != nil {
			return target.itemDefault, err
		}
		entry, ok := editAdditionalEntry(object, target.studentKey, target.entryIndex)
		if !ok {
			return target.itemDefault, fmt.Errorf("grade %d of %s not found", target.entryIndex+1, target.studentKey)
		}
		if value, ok := entry[string(prop)].(bool); ok {
			return value, nil
		}
		return target.itemDefault, nil
	}
	return readJSONBool(target.itemPath, string(prop), target.itemDefault)
}

// writeItemBool writes an override and drops it again when it matches the
// manifest default: the individual files only keep the exceptions.
func writeItemBool(target boolTarget, prop boolProperty, value bool) error {
	if target.itemEntry {
		object, err := readJSONObject(target.itemPath)
		if err != nil {
			return err
		}
		entry, ok := editAdditionalEntry(object, target.studentKey, target.entryIndex)
		if !ok {
			return fmt.Errorf("grade %d of %s not found", target.entryIndex+1, target.studentKey)
		}
		if value == target.itemDefault {
			delete(entry, string(prop))
		} else {
			entry[string(prop)] = value
		}
		return writeJSONObject(target.itemPath, object)
	}

	object, err := readJSONObject(target.itemPath)
	if err != nil {
		return err
	}
	if value == target.itemDefault {
		delete(object, string(prop))
	} else {
		object[string(prop)] = value
	}
	return writeJSONObject(target.itemPath, object)
}
