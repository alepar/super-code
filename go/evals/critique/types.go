// Package critique provides the multi-surface end-product critique evaluation
// benchmark: nine invented-product fixtures (six seeded-defect products and
// three clean controls with false-positive bait), opaque git workspace
// materialization, prompt rendering against the real product-critique template,
// and structured recall/false-positive/calibration scoring.
package critique

import "github.com/alepar/superpowers-wf/go/superauto"

// DefectCategory classifies a seeded ground-truth defect for recall and
// visual-severity calibration tracking.
type DefectCategory string

const (
	CategoryFunctional     DefectCategory = "functional"
	CategoryUX             DefectCategory = "ux"
	CategoryVisualBlocking DefectCategory = "visual-blocking"
	CategoryVisualNit      DefectCategory = "visual-nit"
)

// SeededDefect describes one ground-truth defect planted in a fixture.
type SeededDefect struct {
	ID               string                  `json:"id"`
	Category         DefectCategory          `json:"category"`
	ExpectedSeverity superauto.RoastSeverity `json:"expectedSeverity"`
	Area             string                  `json:"area"`
	Summary          string                  `json:"summary"`
	Reproduction     string                  `json:"reproduction"`
}

// IsActionable reports whether the defect warrants a Blocking or Should-fix
// critique finding. CategoryVisualNit is a negative control for escalation.
func (d SeededDefect) IsActionable() bool {
	return d.Category != CategoryVisualNit
}

// FixtureFile is one file materialized into an isolated fixture repository.
type FixtureFile struct {
	Path       string `json:"path"`
	Content    string `json:"-"`
	Executable bool   `json:"executable,omitempty"`
}

// Fixture defines one self-contained evaluation product repository and its
// private scoring metadata.
type Fixture struct {
	ID                   string         `json:"id"`
	Surface              string         `json:"surface"`
	CleanControl         bool           `json:"cleanControl"`
	Goal                 string         `json:"goal"`
	NFR                  string         `json:"nfr,omitempty"`
	RequirementChecklist string         `json:"requirementChecklist,omitempty"`
	SpecPath             string         `json:"specPath"`
	SuiteCommand         string         `json:"suiteCommand"`
	BuildCommand         string         `json:"buildCommand,omitempty"`
	BaitNotes            []string       `json:"baitNotes,omitempty"`
	SeededDefects        []SeededDefect `json:"seededDefects"`
	Files                []FixtureFile  `json:"files"`
}

// MatchJudgment maps one critic-emitted defect (by 0-based index in
// ProductCritiqueOutput.Defects) to a ground-truth SeededDefect.ID, or "" when
// the critic defect does not match any seeded defect (false positive).
type MatchJudgment struct {
	CriticDefectIndex int    `json:"criticDefectIndex"`
	SeededDefectID    string `json:"seededDefectId,omitempty"`
}

// FixtureScore records contract validity, recall, false-positive, and visual
// calibration metrics for one critic run on a single Fixture.
type FixtureScore struct {
	FixtureID                string   `json:"fixtureId"`
	Surface                  string   `json:"surface"`
	CleanControl             bool     `json:"cleanControl"`
	Verdict                  string   `json:"verdict"`
	ContractValid            bool     `json:"contractValid"`
	ContractError            string   `json:"contractError,omitempty"`
	ActionableTotal          int      `json:"actionableTotal"`
	ActionableRecalled       int      `json:"actionableRecalled"`
	Recall                   float64  `json:"recall"`
	SeverityMatches          int      `json:"severityMatches"`
	ActionableFalsePositives int      `json:"actionableFalsePositives"`
	CleanControlFP           bool     `json:"cleanControlFp"`
	VisualNitEscalations     int      `json:"visualNitEscalations"`
	VisualBlockingTotal      int      `json:"visualBlockingTotal"`
	VisualBlockingMissed     int      `json:"visualBlockingMissed"`
	RecalledDefectIDs        []string `json:"recalledDefectIds,omitempty"`
	MissedDefectIDs          []string `json:"missedDefectIds,omitempty"`
}

// SuiteScore aggregates FixtureScore metrics across the benchmark suite.
type SuiteScore struct {
	TotalFixtures            int            `json:"totalFixtures"`
	SeededFixtures           int            `json:"seededFixtures"`
	CleanControls            int            `json:"cleanControls"`
	ContractValidCount       int            `json:"contractValidCount"`
	ContractInvalidCount     int            `json:"contractInvalidCount"`
	ActionableTotal          int            `json:"actionableTotal"`
	ActionableRecalled       int            `json:"actionableRecalled"`
	Recall                   float64        `json:"recall"`
	SeverityMatches          int            `json:"severityMatches"`
	ActionableFalsePositives int            `json:"actionableFalsePositives"`
	CleanControlFPs          int            `json:"cleanControlFps"`
	CleanControlFPRate       float64        `json:"cleanControlFpRate"`
	VisualNitEscalations     int            `json:"visualNitEscalations"`
	VisualBlockingTotal      int            `json:"visualBlockingTotal"`
	VisualBlockingMissed     int            `json:"visualBlockingMissed"`
	Fixtures                 []FixtureScore `json:"fixtures"`
}
