package app

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// deleteKind describes what a delete operation removes from disk.
type deleteKind int

const (
	// deleteFile removes one file: a student correction or a whole
	// single-grade file.
	deleteFile deleteKind = iota
	// deleteDir removes a whole directory: a correction cohort (manifest,
	// answers, corrections) or a test.
	deleteDir
	// deleteEntry removes one entry from a single-grade file.
	deleteEntry
	// deleteJSONKey removes one key from a JSON object, such as the
	// sitting plan stored in a correction manifest.
	deleteJSONKey
)

// deleteTarget is the disk object a confirmation popup refers to.
type deleteTarget struct {
	kind       deleteKind
	path       string
	key        string // deleteJSONKey: the object key to remove
	studentKey string // deleteEntry: the student the entry belongs to
	entryIndex int    // deleteEntry: position of the entry
	title      string // shown in the popup, status bar and undo messages
}

// undoFile is one file remembered for an undo.
type undoFile struct {
	path string
	data []byte
}

// undoOp restores one delete.
type undoOp struct {
	target deleteTarget
	files  []undoFile      // deleteFile / deleteDir: the removed content
	dirs   []string        // deleteDir: directories to recreate
	entry  json.RawMessage // deleteEntry: the removed entry
}

// undoLimit caps how many deletions can be undone in a row.
const undoLimit = 30

// requestDelete opens the confirmation popup for the object under the
// cursor; every pane deletes what makes sense there.
func (m Model) requestDelete() (tea.Model, tea.Cmd) {
	target, notice, ok := m.deleteTargetForSelection()
	if !ok {
		if notice != "" {
			m.setStatus(notice, false)
		}
		return m, nil
	}
	m.pendingDelete = &target
	m.picker = &Picker{
		Title: "Delete · " + target.title,
		Kind:  PickerDelete,
		Items: []PickerItem{
			{Label: "delete"},
			{Label: "cancel"},
		},
	}
	return m, nil
}

// deleteTargetForSelection maps the current selection to the disk object a
// delete would remove. The second return value is a status notice for the
// cases where nothing can be deleted.
func (m Model) deleteTargetForSelection() (deleteTarget, string, bool) {
	switch m.mode {
	case ModeGrades:
		event, ok := m.selectedGradeEvent()
		if !ok {
			return deleteTarget{}, "no grade selected", false
		}
		title := fmt.Sprintf("grade %s · %s", event.StudentName, event.TestName)
		if path, studentKey, index, additional := m.additionalGradeContext(event); additional {
			return deleteTarget{
				kind:       deleteEntry,
				path:       path,
				studentKey: studentKey,
				entryIndex: index,
				title:      title,
			}, "", true
		}
		if path, ok := m.gradeDescriptorPath(event); ok {
			return deleteTarget{kind: deleteFile, path: path, title: title}, "", true
		}
		return deleteTarget{}, "no file behind this grade", false

	case ModeCorrections:
		if m.focus == FocusLeft {
			cohort := m.selectedCohort()
			if cohort == nil {
				return deleteTarget{}, "no cohort selected", false
			}
			if cohort.Kind == "additional" {
				if cohort.ManifestPath == "" {
					return deleteTarget{}, "no file behind this cohort", false
				}
				title := fmt.Sprintf("single grades %s/%s", cohort.Class, cohort.Name)
				return deleteTarget{kind: deleteFile, path: cohort.ManifestPath, title: title}, "", true
			}
			if cohort.Dir == "" {
				return deleteTarget{}, "no directory behind this cohort", false
			}
			title := fmt.Sprintf("corrections %s/%s · %d corrections · %d answers",
				cohort.Class, cohort.Name, cohort.CorrectionCount, cohort.AnswerCount)
			return deleteTarget{kind: deleteDir, path: cohort.Dir, title: title}, "", true
		}
		student := m.selectedStudent()
		if student == nil {
			return deleteTarget{}, "no student selected", false
		}
		if !student.HasCorrection || student.CorrectionPath == nil || *student.CorrectionPath == "" {
			return deleteTarget{}, "no correction file for this student", false
		}
		title := fmt.Sprintf("correction %s · %s", student.DisplayName, student.Cohort)
		return deleteTarget{kind: deleteFile, path: *student.CorrectionPath, title: title}, "", true

	case ModeTests:
		if m.focus == FocusLeft {
			test := m.selectedTest()
			if test == nil {
				return deleteTarget{}, "no test selected", false
			}
			if test.Dir == "" {
				return deleteTarget{}, "no directory behind this test", false
			}
			title := fmt.Sprintf("test %s · %d files", test.Name, countFiles(test.Dir))
			return deleteTarget{kind: deleteDir, path: test.Dir, title: title}, "", true
		}
		attempt := m.selectedAttempt()
		if attempt == nil {
			return deleteTarget{}, "no attempt selected", false
		}
		if !attempt.HasCorrection || attempt.CorrectionPath == "" {
			return deleteTarget{}, "no correction file behind this attempt", false
		}
		title := fmt.Sprintf("correction %s · %s", attempt.DisplayName, attempt.Cohort)
		return deleteTarget{kind: deleteFile, path: attempt.CorrectionPath, title: title}, "", true

	case ModeSingleGrades:
		cohort := m.selectedSingleGradeCohort()
		if m.focus == FocusLeft {
			if cohort == nil {
				return deleteTarget{}, "no file selected", false
			}
			if cohort.ManifestPath == "" {
				return deleteTarget{}, "no file behind this cohort", false
			}
			title := fmt.Sprintf("single grades %s/%s", cohort.Class, cohort.Name)
			return deleteTarget{kind: deleteFile, path: cohort.ManifestPath, title: title}, "", true
		}
		entry, ok := m.selectedSingleGradeEntry()
		if !ok {
			return deleteTarget{}, "no grade selected", false
		}
		title := fmt.Sprintf("grade %s · %s", entry.StudentName, entry.Title)
		return deleteTarget{
			kind:       deleteEntry,
			path:       entry.Path,
			studentKey: entry.StudentKey,
			entryIndex: entry.Index,
			title:      title,
		}, "", true
	}
	return deleteTarget{}, "nothing to delete here", false
}

// performDelete removes the target from disk, remembering everything needed
// to restore it with u.
func (m Model) performDelete(target deleteTarget) (tea.Model, tea.Cmd) {
	op := undoOp{target: target}
	switch target.kind {
	case deleteFile:
		data, err := os.ReadFile(target.path)
		if err != nil {
			m.setStatus("read: "+err.Error(), true)
			return m, nil
		}
		op.files = []undoFile{{path: target.path, data: data}}
		if err := os.Remove(target.path); err != nil {
			m.setStatus("delete: "+err.Error(), true)
			return m, nil
		}
	case deleteDir:
		files, dirs, err := snapshotDir(target.path)
		if err != nil {
			m.setStatus("read: "+err.Error(), true)
			return m, nil
		}
		op.files, op.dirs = files, dirs
		if err := os.RemoveAll(target.path); err != nil {
			m.setStatus("delete: "+err.Error(), true)
			return m, nil
		}
	case deleteEntry:
		entry, err := removeAdditionalEntry(target)
		if err != nil {
			m.setStatus("delete: "+err.Error(), true)
			return m, nil
		}
		op.entry = entry
	case deleteJSONKey:
		data, err := os.ReadFile(target.path)
		if err != nil {
			m.setStatus("read: "+err.Error(), true)
			return m, nil
		}
		object, err := readJSONObject(target.path)
		if err != nil {
			m.setStatus("read: "+err.Error(), true)
			return m, nil
		}
		if _, ok := object[target.key]; !ok {
			m.setStatus("delete: key not found", true)
			return m, nil
		}
		op.files = []undoFile{{path: target.path, data: data}}
		delete(object, target.key)
		if err := writeJSONObject(target.path, object); err != nil {
			m.setStatus("delete: "+err.Error(), true)
			return m, nil
		}
	}

	if target.kind == deleteJSONKey && m.manifest != nil && m.manifest.Path == target.path {
		delete(m.manifest.Data, target.key)
		m.manifest.clamp()
		m.manifest.setStatus("dislocation deleted", false)
	}

	m.pushUndo(op)
	m.dropStaleEditors(target)
	m.setStatus("deleted "+target.title+" · u undoes", false)
	return m, m.reloadCmd()
}

// dropStaleEditors closes the manifest editor (open or stashed in another
// pane) when the file it edits has just been deleted: saving it would
// resurrect the deleted content.
func (m *Model) dropStaleEditors(target deleteTarget) {
	if target.kind == deleteJSONKey {
		return
	}
	stale := func(editor *ManifestEditor) bool {
		if editor == nil || editor.Path == "" {
			return false
		}
		if target.kind == deleteDir {
			return editor.Path == target.path ||
				strings.HasPrefix(editor.Path, target.path+string(filepath.Separator))
		}
		return editor.Path == target.path
	}
	if stale(m.manifest) {
		m.manifest = nil
	}
	for mode, editor := range m.manifestStash {
		if stale(editor) {
			delete(m.manifestStash, mode)
		}
	}
}

// undoDelete restores the most recent deletion.
func (m Model) undoDelete() (tea.Model, tea.Cmd) {
	if len(m.undoStack) == 0 {
		m.setStatus("nothing to undo", false)
		return m, nil
	}
	op := m.undoStack[len(m.undoStack)-1]
	m.undoStack = m.undoStack[:len(m.undoStack)-1]

	switch op.target.kind {
	case deleteFile, deleteJSONKey:
		if err := os.MkdirAll(filepath.Dir(op.target.path), 0o755); err != nil {
			m.setStatus("undo: "+err.Error(), true)
			return m, nil
		}
		if err := os.WriteFile(op.target.path, op.files[0].data, 0o644); err != nil {
			m.setStatus("undo: "+err.Error(), true)
			return m, nil
		}
	case deleteDir:
		for _, dir := range op.dirs {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				m.setStatus("undo: "+err.Error(), true)
				return m, nil
			}
		}
		for _, file := range op.files {
			if err := os.MkdirAll(filepath.Dir(file.path), 0o755); err != nil {
				m.setStatus("undo: "+err.Error(), true)
				return m, nil
			}
			if err := os.WriteFile(file.path, file.data, 0o644); err != nil {
				m.setStatus("undo: "+err.Error(), true)
				return m, nil
			}
		}
	case deleteEntry:
		if err := restoreAdditionalEntry(op); err != nil {
			m.setStatus("undo: "+err.Error(), true)
			return m, nil
		}
	}

	m.setStatus("restored "+op.target.title, false)
	return m, m.reloadCmd()
}

func (m *Model) pushUndo(op undoOp) {
	m.undoStack = append(m.undoStack, op)
	if len(m.undoStack) > undoLimit {
		m.undoStack = m.undoStack[len(m.undoStack)-undoLimit:]
	}
}

// snapshotDir reads every file and directory under root for an undo.
func snapshotDir(root string) ([]undoFile, []string, error) {
	var files []undoFile
	var dirs []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files = append(files, undoFile{path: path, data: data})
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return files, dirs, nil
}

func countFiles(root string) int {
	count := 0
	_ = filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !entry.IsDir() && entry.Type().IsRegular() {
			count++
		}
		return nil
	})
	return count
}

// removeAdditionalEntry deletes one entry of a single-grade file from disk
// and returns the removed entry as JSON for an undo.
func removeAdditionalEntry(target deleteTarget) (json.RawMessage, error) {
	object, err := readJSONObject(target.path)
	if err != nil {
		return nil, err
	}
	raw, ok := object[target.studentKey]
	if !ok {
		return nil, fmt.Errorf("no grades for %s", target.studentKey)
	}
	entries, ok := raw.([]any)
	if !ok || target.entryIndex < 0 || target.entryIndex >= len(entries) {
		return nil, fmt.Errorf("grade %d of %s not found", target.entryIndex+1, target.studentKey)
	}
	removed, err := json.Marshal(entries[target.entryIndex])
	if err != nil {
		return nil, err
	}
	updated := make([]any, 0, len(entries)-1)
	updated = append(updated, entries[:target.entryIndex]...)
	updated = append(updated, entries[target.entryIndex+1:]...)
	if len(updated) == 0 {
		delete(object, target.studentKey)
	} else {
		object[target.studentKey] = updated
	}
	if err := writeJSONObject(target.path, object); err != nil {
		return nil, err
	}
	return removed, nil
}

// restoreAdditionalEntry reinserts a previously removed entry, keeping the
// order it had before the delete.
func restoreAdditionalEntry(op undoOp) error {
	object, err := readJSONObject(op.target.path)
	if err != nil {
		return err
	}
	var value any
	if err := json.Unmarshal(op.entry, &value); err != nil {
		return err
	}

	entries := make([]any, 0)
	if raw, ok := object[op.target.studentKey]; ok {
		if list, ok := raw.([]any); ok {
			entries = list
		}
	}
	index := op.target.entryIndex
	if index > len(entries) {
		index = len(entries)
	}
	updated := make([]any, 0, len(entries)+1)
	updated = append(updated, entries[:index]...)
	updated = append(updated, value)
	updated = append(updated, entries[index:]...)
	object[op.target.studentKey] = updated
	return writeJSONObject(op.target.path, object)
}
