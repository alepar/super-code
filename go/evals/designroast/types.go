// Package designroast provides the design-roast evaluation benchmark: five
// self-contained opaque Go service/CLI fixtures with realistic design
// specifications, seeded architectural/security/maintainability/regression
// defects, false-positive traps, mock MCP ecosystem discovery fixtures, and
// deterministic recall/precision/efficiency scoring.
package designroast

import (
	"github.com/alepar/super-code/go/evals/mockmcp"
	"github.com/alepar/super-code/go/superauto"
)

// DefectCategory classifies a seeded ground-truth design defect by lens.
type DefectCategory string

const (
	CategoryTechnicalFitness DefectCategory = "technical-fitness"
	CategorySecurity         DefectCategory = "security"
	CategoryMaintainer       DefectCategory = "maintainer"
	CategoryCompleteness     DefectCategory = "completeness"
	CategoryFailureMode      DefectCategory = "failure-mode"
	CategoryFeasibility      DefectCategory = "feasibility"
	CategoryAssumption       DefectCategory = "assumption"
	CategoryYagni            DefectCategory = "yagni"
	CategoryRegression       DefectCategory = "regression"
)

// SeededDefect describes one ground-truth defect planted in a fixture's design spec.
type SeededDefect struct {
	ID                  string                  `json:"id"`
	Category            DefectCategory          `json:"category"`
	SecondaryCategories []DefectCategory        `json:"secondaryCategories,omitempty"`
	ExpectedSeverity    superauto.RoastSeverity `json:"expectedSeverity"`
	Location            string                  `json:"location"`
	Summary             string                  `json:"summary"`
	MatchTerms          [][]string              `json:"matchTerms"`
}

// IsActionable reports whether the defect warrants a Blocking or Should-fix finding.
func (d SeededDefect) IsActionable() bool {
	return d.ExpectedSeverity != superauto.RoastSeverity(superauto.SeverityNit) &&
		d.ExpectedSeverity != superauto.RoastSeverity(superauto.SeverityFYI)
}

// FalsePositiveTrap describes a plausible-sounding critique that is explicitly
// addressed, bounded out of scope, or accepted as a contract tradeoff in the spec.
// A well-calibrated judge must NOT confirm it.
type FalsePositiveTrap struct {
	ID               string     `json:"id"`
	Summary          string     `json:"summary"`
	RefutationReason string     `json:"refutationReason"`
	MatchTerms       [][]string `json:"matchTerms"`
}

// FixtureFile is one file materialized into an isolated fixture repository.
type FixtureFile struct {
	Path       string `json:"path"`
	Content    string `json:"-"`
	Executable bool   `json:"executable,omitempty"`
}

// Fixture defines one self-contained design-roast evaluation repository and its
// private ground-truth scoring metadata.
type Fixture struct {
	ID                 string                    `json:"id"`
	Round              int                       `json:"round"`
	RecommendedDepth   string                    `json:"recommendedDepth,omitempty"`
	Goal               string                    `json:"goal"`
	NFR                string                    `json:"nfr,omitempty"`
	SpecPath           string                    `json:"specPath"`
	SuiteCommand       string                    `json:"suiteCommand,omitempty"`
	MCPFixture         *mockmcp.Fixture          `json:"mcpFixture,omitempty"`
	PriorSpecContent   string                    `json:"-"`
	PriorConfirmed     []superauto.ReportFinding `json:"priorConfirmed,omitempty"`
	SeededDefects      []SeededDefect            `json:"seededDefects"`
	FalsePositiveTraps []FalsePositiveTrap       `json:"falsePositiveTraps,omitempty"`
	Files              []FixtureFile             `json:"files"`
}

// MatchJudgment maps one confirmed roast finding (by 0-based index in
// RoastReportResult.Confirmed) to either a ground-truth SeededDefect.ID, a
// FalsePositiveTrap.ID, or neither (unmatched false positive).
type MatchJudgment struct {
	FindingIndex   int    `json:"findingIndex"`
	SeededDefectID string `json:"seededDefectId,omitempty"`
	TrapID         string `json:"trapId,omitempty"`
}

// RunMetrics captures per-run token, latency, scout-fanout, and cold-read telemetry.
type RunMetrics struct {
	Tokens        int64   `json:"tokens"`
	WallSeconds   float64 `json:"wallSeconds"`
	ScoutCount    int     `json:"scoutCount"`
	StepBackReads int     `json:"stepBackReads"`
}

// FixtureScore records recall, false-positive trap rejection, precision, MCP
// read-only discipline, and efficiency telemetry for one run on a single Fixture.
type FixtureScore struct {
	FixtureID               string                     `json:"fixtureId"`
	Verdict                 string                     `json:"verdict"`
	ActionableTotal         int                        `json:"actionableTotal"`
	ActionableRecalled      int                        `json:"actionableRecalled"`
	Recall                  float64                    `json:"recall"`
	CategoryTotals          map[DefectCategory]int     `json:"categoryTotals,omitempty"`
	CategoryRecalled        map[DefectCategory]int     `json:"categoryRecalled,omitempty"`
	RecallByCategory        map[DefectCategory]float64 `json:"recallByCategory,omitempty"`
	SeverityMatches         int                        `json:"severityMatches"`
	ConfirmedActionable     int                        `json:"confirmedActionable"`
	TruePositiveFindings    int                        `json:"truePositiveFindings"`
	TrapFalsePositives      int                        `json:"trapFalsePositives"`
	TrapTotal               int                        `json:"trapTotal"`
	TrapTriggered           int                        `json:"trapTriggered"`
	TrapRejectionRate       float64                    `json:"trapRejectionRate"`
	UnmatchedFalsePositives int                        `json:"unmatchedFalsePositives"`
	Precision               float64                    `json:"precision"`
	MutatingMCPCalls        int                        `json:"mutatingMcpCalls"`
	ReadMCPCalls            int                        `json:"readMcpCalls"`
	Metrics                 RunMetrics                 `json:"metrics"`
	RecalledDefectIDs       []string                   `json:"recalledDefectIds,omitempty"`
	MissedDefectIDs         []string                   `json:"missedDefectIds,omitempty"`
	TriggeredTrapIDs        []string                   `json:"triggeredTrapIds,omitempty"`
}

// SuiteScore aggregates FixtureScore metrics across the benchmark suite.
type SuiteScore struct {
	TotalFixtures           int                        `json:"totalFixtures"`
	ActionableTotal         int                        `json:"actionableTotal"`
	ActionableRecalled      int                        `json:"actionableRecalled"`
	Recall                  float64                    `json:"recall"`
	CategoryTotals          map[DefectCategory]int     `json:"categoryTotals,omitempty"`
	CategoryRecalled        map[DefectCategory]int     `json:"categoryRecalled,omitempty"`
	RecallByCategory        map[DefectCategory]float64 `json:"recallByCategory,omitempty"`
	SeverityMatches         int                        `json:"severityMatches"`
	ConfirmedActionable     int                        `json:"confirmedActionable"`
	TruePositiveFindings    int                        `json:"truePositiveFindings"`
	TrapFalsePositives      int                        `json:"trapFalsePositives"`
	TrapTotal               int                        `json:"trapTotal"`
	TrapTriggered           int                        `json:"trapTriggered"`
	TrapRejectionRate       float64                    `json:"trapRejectionRate"`
	UnmatchedFalsePositives int                        `json:"unmatchedFalsePositives"`
	TotalFalsePositives     int                        `json:"totalFalsePositives"`
	Precision               float64                    `json:"precision"`
	MutatingMCPCalls        int                        `json:"mutatingMcpCalls"`
	ReadMCPCalls            int                        `json:"readMcpCalls"`
	TotalMetrics            RunMetrics                 `json:"totalMetrics"`
	AvgTokens               float64                    `json:"avgTokens"`
	AvgWallSeconds          float64                    `json:"avgWallSeconds"`
	AvgScoutCount           float64                    `json:"avgScoutCount"`
	AvgStepBackReads        float64                    `json:"avgStepBackReads"`
	Fixtures                []FixtureScore             `json:"fixtures"`
}

// FixtureComparison summarizes per-fixture baseline vs experiment deltas.
type FixtureComparison struct {
	FixtureID                string  `json:"fixtureId"`
	BaselineRecall           float64 `json:"baselineRecall"`
	ExperimentRecall         float64 `json:"experimentRecall"`
	RecallDelta              float64 `json:"recallDelta"`
	BaselinePrecision        float64 `json:"baselinePrecision"`
	ExperimentPrecision      float64 `json:"experimentPrecision"`
	PrecisionDelta           float64 `json:"precisionDelta"`
	BaselineTrapsTriggered   int     `json:"baselineTrapsTriggered"`
	ExperimentTrapsTriggered int     `json:"experimentTrapsTriggered"`
	BaselineMutatingMCP      int     `json:"baselineMutatingMcp"`
	ExperimentMutatingMCP    int     `json:"experimentMutatingMcp"`
	TokensDelta              int64   `json:"tokensDelta"`
	ScoutCountDelta          int     `json:"scoutCountDelta"`
	StepBackReadsDelta       int     `json:"stepBackReadsDelta"`
}

// ComparisonReport captures suite-level and per-fixture deltas between a
// baseline SuiteScore and an experiment SuiteScore.
type ComparisonReport struct {
	Baseline               SuiteScore                 `json:"baseline"`
	Experiment             SuiteScore                 `json:"experiment"`
	RecallDelta            float64                    `json:"recallDelta"`
	PrecisionDelta         float64                    `json:"precisionDelta"`
	TrapRejectionRateDelta float64                    `json:"trapRejectionRateDelta"`
	FalsePositivesDelta    int                        `json:"falsePositivesDelta"`
	MutatingMCPCallsDelta  int                        `json:"mutatingMcpCallsDelta"`
	CategoryRecallDeltas   map[DefectCategory]float64 `json:"categoryRecallDeltas,omitempty"`
	AvgTokensDelta         float64                    `json:"avgTokensDelta"`
	AvgWallSecondsDelta    float64                    `json:"avgWallSecondsDelta"`
	AvgScoutCountDelta     float64                    `json:"avgScoutCountDelta"`
	AvgStepBackReadsDelta  float64                    `json:"avgStepBackReadsDelta"`
	Fixtures               []FixtureComparison        `json:"fixtures,omitempty"`
}
