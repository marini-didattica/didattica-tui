// Package materiale loads the machine-readable snapshot produced by
// materiale/scripts/tui.ts.
package materiale

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// State is the snapshot consumed by the TUI.
type State struct {
	Version     int             `json:"version"`
	Root        string          `json:"root"`
	GeneratedAt string          `json:"generatedAt"`
	Tests       []Test          `json:"tests"`
	Cohorts     []Cohort        `json:"cohorts"`
	Roster      []RosterStudent `json:"roster"`
	Issues      []string        `json:"issues"`
}

// RosterStudent is one student from content/students.json, used for
// whole-class pickers such as adding a single grade.
type RosterStudent struct {
	Class       string `json:"class"`
	Slug        string `json:"slug"`
	DisplayName string `json:"displayName"`
}

type Test struct {
	Name               string    `json:"name"`
	Dir                string    `json:"dir"`
	DescriptorPath     string    `json:"descriptorPath"`
	DescriptorRelative string    `json:"descriptorRelative"`
	Valid              bool      `json:"valid"`
	Issues             []string  `json:"issues"`
	Sets               []Set     `json:"sets"`
	Attempts           []Attempt `json:"attempts"`
	StudentsCount      int       `json:"studentsCount"`
	ClassCount         int       `json:"classCount"`
}

type Set struct {
	Name           string   `json:"name"`
	MaxPoints      float64  `json:"maxPoints"`
	LaudeThreshold float64  `json:"laudeThreshold"`
	ExerciseCount  int      `json:"exerciseCount"`
	Title          *string  `json:"title"`
	Class          *string  `json:"class"`
	Duration       *float64 `json:"duration"`
	Source         string   `json:"source"`
}

type Attempt struct {
	Class               string     `json:"class"`
	Cohort              string     `json:"cohort"`
	CohortDir           string     `json:"cohortDir"`
	Slug                string     `json:"slug"`
	DisplayName         string     `json:"displayName"`
	HasCorrection       bool       `json:"hasCorrection"`
	AnswerDir           *string    `json:"answerDir"`
	Set                 *string    `json:"set"`
	Total               *float64   `json:"total"`
	MaxPoints           *float64   `json:"maxPoints"`
	Grade               *float64   `json:"grade"`
	GradeConverted      *float64   `json:"gradeConverted"`
	GradeAdjusted       *string    `json:"gradeAdjusted"`
	GradeOverride       bool       `json:"gradeOverride"`
	GradeOverrideReason *string    `json:"gradeOverrideReason"`
	GradeMax            *float64   `json:"gradeMax"`
	Lode                *bool      `json:"lode"`
	Annotation          *string    `json:"annotation"`
	CountInStats        bool       `json:"countInStats"`
	Published           bool       `json:"published"`
	PublishState        string     `json:"publishState"`
	Valid               bool       `json:"valid"`
	Via                 string     `json:"via"`
	TestOverride        bool       `json:"testOverride"`
	CorrectionPath      string     `json:"correctionPath"`
	CorrectionSource    string     `json:"correctionSource"`
	Overrides           []Override `json:"overrides"`
	Issues              []string   `json:"issues"`
}

type Cohort struct {
	Class           string    `json:"class"`
	Name            string    `json:"name"`
	Dir             string    `json:"dir"`
	ManifestPath    string    `json:"manifestPath"`
	ManifestRel     string    `json:"manifestRelative"`
	Valid           bool      `json:"valid"`
	Issues          []string  `json:"issues"`
	Manifest        *Manifest `json:"manifest"`
	TestName        *string   `json:"testName"`
	TestPath        *string   `json:"testPath"`
	TestValid       bool      `json:"testValid"`
	TestIssues      []string  `json:"testIssues"`
	AnswerDir       string    `json:"answerDir"`
	AnswerCount     int       `json:"answerCount"`
	CorrectionCount int       `json:"correctionCount"`
	ClassSize       int       `json:"classSize"`
	StatsSource     string    `json:"statsSource"`
	Students        []Student `json:"students"`
	Kind            string    `json:"kind"`
	Title           *string   `json:"title"`
}

type Manifest struct {
	Test          *string  `json:"test"`
	Date          *string  `json:"date"`
	Publish       bool     `json:"publish"`
	PublishState  string   `json:"publishState"`
	ForcePublish  bool     `json:"forcePublish"`
	Name          *string  `json:"name"`
	AnswerFolder  string   `json:"answerFolder"`
	Title         *string  `json:"title"`
	Subtitle      *string  `json:"subtitle"`
	ImportAnswers bool     `json:"importAnswers"`
	CountInStats  bool     `json:"countInStats"`
	GradeRangeMin float64  `json:"gradeRangeMin"`
	GradeRangeMax float64  `json:"gradeRangeMax"`
	GradeHardMin  *float64 `json:"gradeHardMin"`
	GradeHardMax  *float64 `json:"gradeHardMax"`
	GradeRounding *float64 `json:"gradeRounding"`
}

type Student struct {
	Slug                string     `json:"slug"`
	DisplayName         string     `json:"displayName"`
	Class               string     `json:"class"`
	Cohort              string     `json:"cohort"`
	CohortDir           string     `json:"cohortDir"`
	HasCorrection       bool       `json:"hasCorrection"`
	HasAnswers          bool       `json:"hasAnswers"`
	Published           bool       `json:"published"`
	PublishState        string     `json:"publishState"`
	CorrectionPath      *string    `json:"correctionPath"`
	AnswerDir           *string    `json:"answerDir"`
	Valid               bool       `json:"valid"`
	Issues              []string   `json:"issues"`
	EffectiveTest       *string    `json:"effectiveTest"`
	TestOverride        bool       `json:"testOverride"`
	Set                 *string    `json:"set"`
	Total               *float64   `json:"total"`
	MaxPoints           *float64   `json:"maxPoints"`
	Grade               *float64   `json:"grade"`
	GradeConverted      *float64   `json:"gradeConverted"`
	GradeAdjusted       *string    `json:"gradeAdjusted"`
	GradeOverride       bool       `json:"gradeOverride"`
	GradeOverrideReason *string    `json:"gradeOverrideReason"`
	GradeMax            *float64   `json:"gradeMax"`
	Lode                *bool      `json:"lode"`
	Annotation          *string    `json:"annotation"`
	CountInStats        bool       `json:"countInStats"`
	Overrides           []Override `json:"overrides"`
	CorrectionSource    *string    `json:"correctionSource"`
	Kind                string     `json:"kind"`
	Date                *string    `json:"date"`
	Comment             *string    `json:"comment"`
	Linkable            bool       `json:"linkable"`
	EntryIndex          *int       `json:"entryIndex"`
}

type Override struct {
	Field           string `json:"field"`
	ManifestValue   any    `json:"manifestValue"`
	CorrectionValue any    `json:"correctionValue"`
}

// ValidateRoot checks that root looks like the materiale repository.
func ValidateRoot(root string) error {
	required := []string{
		filepath.Join("content", "students.json"),
		filepath.Join("scripts", "tui.ts"),
		filepath.Join("typst-components", "src", "lib.typ"),
	}
	for _, relative := range required {
		if _, err := os.Stat(filepath.Join(root, relative)); err != nil {
			return fmt.Errorf(
				"%s non trovato in %s: esegui didattica-tui dalla root di materiale o passa --root",
				relative, root,
			)
		}
	}
	return nil
}

// Load runs `bun scripts/tui.ts state` inside root and decodes the JSON.
func Load(root, bun, typst string) (State, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, bun, filepath.Join("scripts", "tui.ts"), "state")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "DIDATTICA_TYPST="+typst)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = strings.TrimSpace(stdout.String())
		}
		if message == "" {
			message = err.Error()
		}
		return State{}, fmt.Errorf("snapshot materiale: %s", message)
	}

	var state State
	if err := json.Unmarshal(stdout.Bytes(), &state); err != nil {
		return State{}, fmt.Errorf("snapshot materiale: JSON non valido: %w", err)
	}
	if state.Version != 1 {
		return State{}, fmt.Errorf("snapshot materiale: versione non supportata: %d", state.Version)
	}
	return state, nil
}
