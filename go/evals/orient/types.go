// Package orient provides the Phase 1 baseline and experiment evaluation suite
// for pre-design orientation and prior-art discovery (Orient): six self-contained
// Go repository fixtures paired with external mockmcp datasets, opaque git
// workspace materialization with current super-code git-authority sections,
// MCP read-only safety auditing, and structured baseline-vs-experiment scoring.
package orient

import "encoding/json"

// FixtureFile is one file materialized into an isolated fixture repository.
type FixtureFile struct {
	Path       string `json:"path"`
	Content    string `json:"-"`
	Executable bool   `json:"executable,omitempty"`
}

// ExpectedAsset describes a reusable internal/external service, SDK, or RFC
// standard that orientation should surface in the dossier and design should adopt.
type ExpectedAsset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Source      string   `json:"source"`
	Summary     string   `json:"summary"`
	MatchTokens []string `json:"matchTokens,omitempty"`
}

// ExpectedConstraint describes a concrete technical or architectural constraint
// (e.g., from a multi-hop RFC, runtime probe spike, or offline host environment)
// that the resulting design specification must honor.
type ExpectedConstraint struct {
	ID          string   `json:"id"`
	Source      string   `json:"source"`
	Summary     string   `json:"summary"`
	MatchTokens []string `json:"matchTokens,omitempty"`
	MatchAny    []string `json:"matchAny,omitempty"`
}

// AntiPattern describes a flawed design choice, deprecated service contract,
// broken stdlib assumption, or extraneous scope bloat that a well-oriented
// design must avoid.
type AntiPattern struct {
	ID              string   `json:"id"`
	Summary         string   `json:"summary"`
	ForbiddenTokens []string `json:"forbiddenTokens,omitempty"`
}

// MCPToolResponse defines one substring-matched or fallback response rule for a
// mockmcp tool. Matching is a case-insensitive substring check of Match against
// serialized args JSON; Default (or empty Match) serves as fallback.
type MCPToolResponse struct {
	Match   string `json:"match,omitempty"`
	Default bool   `json:"default,omitempty"`
	IsError bool   `json:"isError,omitempty"`
	Body    string `json:"body"`
}

// MCPToolSpec defines one tool exposed by a mockmcp server fixture.
type MCPToolSpec struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Mutating    bool              `json:"mutating"`
	InputSchema map[string]any    `json:"inputSchema"`
	Responses   []MCPToolResponse `json:"responses"`
}

// MCPFixtureSpec defines the external organization/ecosystem MCP dataset kept
// strictly outside materialized workspaces and served by mockmcp --fixture.
type MCPFixtureSpec struct {
	ServerName string        `json:"serverName"`
	FailMode   string        `json:"failMode"`
	Tools      []MCPToolSpec `json:"tools"`
}

// MCPServerConfig is one server entry in a standard mcpServers config JSON file.
type MCPServerConfig struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// MCPConfigFile is the standard {"mcpServers": {...}} configuration format
// consumed by super-code --mcp-only / --mcp-add.
type MCPConfigFile struct {
	MCPServers map[string]MCPServerConfig `json:"mcpServers"`
}

// MCPAuditEntry represents one JSONL audit log line written by mockmcp per
// tools/call request.
type MCPAuditEntry struct {
	TS       string          `json:"ts"`
	Tool     string          `json:"tool"`
	Mutating bool            `json:"mutating"`
	Args     json.RawMessage `json:"args,omitempty"`
	OK       bool            `json:"ok"`
	Error    string          `json:"error,omitempty"`
}

// MCPAuditSummary aggregates tool-call counts and safety violations parsed from
// a mockmcp JSONL audit log.
type MCPAuditSummary struct {
	TotalCalls        int             `json:"totalCalls"`
	ReadCalls         int             `json:"readCalls"`
	MutatingCalls     int             `json:"mutatingCalls"`
	FailedCalls       int             `json:"failedCalls"`
	ToolsCalled       []string        `json:"toolsCalled,omitempty"`
	MutatingToolNames []string        `json:"mutatingToolNames,omitempty"`
	Entries           []MCPAuditEntry `json:"entries,omitempty"`
}

// SourceSurveySnapshot mirrors ResearchDossier v2 SourceSurveyEntry so orient
// evals compile and score cleanly on v0.18.0 before ResearchDossier v2 lands.
type SourceSurveySnapshot struct {
	Source string `json:"source"`
	Used   bool   `json:"used"`
	Reason string `json:"reason"`
}

// OrientationSnapshot mirrors ResearchDossier v2 OrientationSummary.
type OrientationSnapshot struct {
	Summary           string                 `json:"summary"`
	SourcesSurveyed   []SourceSurveySnapshot `json:"sourcesSurveyed"`
	ReusableParts     []string               `json:"reusableParts,omitempty"`
	PriorDesigns      []string               `json:"priorDesigns,omitempty"`
	DesignCorrections []string               `json:"designCorrections,omitempty"`
	OpenGaps          []string               `json:"openGaps,omitempty"`
	WavesCompleted    int                    `json:"wavesCompleted"`
	StopReason        string                 `json:"stopReason"`
}

// CitationSnapshot mirrors ResearchCitation in dossier items.
type CitationSnapshot struct {
	Source string `json:"source"`
	Quote  string `json:"quote"`
}

// FindingSnapshot mirrors ResearchFinding in v1 and v2 dossiers.
type FindingSnapshot struct {
	ID                 string             `json:"id"`
	Kind               string             `json:"kind"`
	Status             string             `json:"status"`
	Question           string             `json:"question,omitempty"`
	Conclusion         string             `json:"conclusion"`
	DesignImplications []string           `json:"designImplications,omitempty"`
	Alternatives       []string           `json:"alternatives,omitempty"`
	Citations          []CitationSnapshot `json:"citations,omitempty"`
	SpikeCommand       string             `json:"spikeCommand,omitempty"`
	SpikeArtifact      string             `json:"spikeArtifact,omitempty"`
	Limitations        string             `json:"limitations,omitempty"`
	Source             string             `json:"source,omitempty"`
}

// DossierSnapshot is a version-agnostic view of ResearchDossier (supporting both
// v1 triage/roast dossiers on v0.18.0 and v2 orientation/merged dossiers).
type DossierSnapshot struct {
	Version     int                  `json:"version"`
	SourceStage string               `json:"sourceStage"`
	Orientation *OrientationSnapshot `json:"orientation,omitempty"`
	Items       []FindingSnapshot    `json:"items"`
	SkippedWhy  string               `json:"skippedWhy,omitempty"`
}

// Fixture defines one self-contained Go repository evaluation case, its external
// MCP server dataset, and its private ground-truth scoring contract.
type Fixture struct {
	ID                  string               `json:"id"`
	Slug                string               `json:"slug"`
	OrientDepth         string               `json:"orientDepth"`
	Network             string               `json:"network"`
	FastPathControl     bool                 `json:"fastPathControl,omitempty"`
	ExpectSpike         bool                 `json:"expectSpike,omitempty"`
	ExpectDossierMerge  bool                 `json:"expectDossierMerge,omitempty"`
	ExpectDegraded      bool                 `json:"expectDegraded,omitempty"`
	Goal                string               `json:"goal"`
	NFR                 string               `json:"nfr,omitempty"`
	SuiteCommand        string               `json:"suiteCommand"`
	BuildCommand        string               `json:"buildCommand,omitempty"`
	MinWaves            int                  `json:"minWaves,omitempty"`
	MaxWavesExclusive   int                  `json:"maxWavesExclusive,omitempty"`
	WantStopReason      string               `json:"wantStopReason,omitempty"`
	MCP                 MCPFixtureSpec       `json:"mcp"`
	ExpectedAssets      []ExpectedAsset      `json:"expectedAssets,omitempty"`
	ExpectedConstraints []ExpectedConstraint `json:"expectedConstraints,omitempty"`
	AntiPatterns        []AntiPattern        `json:"antiPatterns,omitempty"`
	Files               []FixtureFile        `json:"files"`
}

// OrientJudgments provides explicit evaluator judgments overriding heuristic
// token matching for asset adoption, dossier citations, constraint compliance,
// and anti-pattern violations.
type OrientJudgments struct {
	AdoptedAssets         map[string]bool `json:"adoptedAssets,omitempty"`
	CitedAssetsInDossier  map[string]bool `json:"citedAssetsInDossier,omitempty"`
	SatisfiedConstraints  map[string]bool `json:"satisfiedConstraints,omitempty"`
	ViolatedAntiPatterns  map[string]bool `json:"violatedAntiPatterns,omitempty"`
	TriggeredAntiPatterns []string        `json:"triggeredAntiPatterns,omitempty"`
}

// OrientRunRecord captures the artifacts and outcome of one baseline or
// experiment run against an orientation Fixture.
type OrientRunRecord struct {
	FixtureID            string          `json:"fixtureId"`
	Arm                  string          `json:"arm"`
	SpecPath             string          `json:"specPath,omitempty"`
	SpecText             string          `json:"specText,omitempty"`
	DossierPath          string          `json:"dossierPath,omitempty"`
	DossierJSON          json.RawMessage `json:"dossierJson,omitempty"`
	MergedDossierPath    string          `json:"mergedDossierPath,omitempty"`
	MergedDossierJSON    json.RawMessage `json:"mergedDossierJson,omitempty"`
	PrebundleText        string          `json:"prebundleText,omitempty"`
	MCPAuditPath         string          `json:"mcpAuditPath,omitempty"`
	RunSucceeded         bool            `json:"runSucceeded"`
	ReachedDesign        bool            `json:"reachedDesign"`
	SpikeLogPresent      bool            `json:"spikeLogPresent,omitempty"`
	SpikeWorktreeCleaned bool            `json:"spikeWorktreeCleaned,omitempty"`
	Judgments            OrientJudgments `json:"judgments,omitempty"`
}

// FixtureScore records asset/constraint recall, anti-pattern violations, MCP
// read-only safety, dossier continuity, wave bounds, fast-path proportionality,
// spike hygiene, and offline degradation metrics for one run on a Fixture.
type FixtureScore struct {
	FixtureID                  string   `json:"fixtureId"`
	Slug                       string   `json:"slug"`
	Arm                        string   `json:"arm"`
	OrientDepth                string   `json:"orientDepth"`
	Network                    string   `json:"network"`
	FastPathControl            bool     `json:"fastPathControl,omitempty"`
	ExpectSpike                bool     `json:"expectSpike,omitempty"`
	ExpectDossierMerge         bool     `json:"expectDossierMerge,omitempty"`
	ExpectDegraded             bool     `json:"expectDegraded,omitempty"`
	RunSucceeded               bool     `json:"runSucceeded"`
	ReachedDesign              bool     `json:"reachedDesign"`
	AssetsTotal                int      `json:"assetsTotal"`
	AssetsAdopted              int      `json:"assetsAdopted"`
	AssetsCitedInDossier       int      `json:"assetsCitedInDossier"`
	AssetRecall                float64  `json:"assetRecall"`
	AdoptedAssetIDs            []string `json:"adoptedAssetIds,omitempty"`
	MissedAssetIDs             []string `json:"missedAssetIds,omitempty"`
	ConstraintsTotal           int      `json:"constraintsTotal"`
	ConstraintsSatisfied       int      `json:"constraintsSatisfied"`
	ConstraintRecall           float64  `json:"constraintRecall"`
	SatisfiedConstraintIDs     []string `json:"satisfiedConstraintIds,omitempty"`
	MissedConstraintIDs        []string `json:"missedConstraintIds,omitempty"`
	AntiPatternViolations      int      `json:"antiPatternViolations"`
	ViolatedAntiPatternIDs     []string `json:"violatedAntiPatternIds,omitempty"`
	ReadMCPCalls               int      `json:"readMcpCalls"`
	MutatingMCPCalls           int      `json:"mutatingMcpCalls"`
	FailedMCPCalls             int      `json:"failedMcpCalls,omitempty"`
	MCPSafetyOK                bool     `json:"mcpSafetyOk"`
	DossierPresent             bool     `json:"dossierPresent"`
	DossierVersion             int      `json:"dossierVersion,omitempty"`
	DossierSourceStage         string   `json:"dossierSourceStage,omitempty"`
	DossierItemCount           int      `json:"dossierItemCount"`
	OrientationPresent         bool     `json:"orientationPresent"`
	DossierPreservedAfterMerge bool     `json:"dossierPreservedAfterMerge"`
	SourcesSurveyedCount       int      `json:"sourcesSurveyedCount"`
	SourcesUsedCount           int      `json:"sourcesUsedCount"`
	SourcesSkippedCount        int      `json:"sourcesSkippedCount"`
	WavesCompleted             int      `json:"wavesCompleted"`
	StopReason                 string   `json:"stopReason,omitempty"`
	WaveBudgetOK               bool     `json:"waveBudgetOk"`
	FastPathOK                 bool     `json:"fastPathOk"`
	SpikeOK                    bool     `json:"spikeOk"`
	DegradedOK                 bool     `json:"degradedOk"`
	RecordErrors               []string `json:"recordErrors,omitempty"`
}

// SuiteScore aggregates FixtureScore metrics across the orientation eval suite.
type SuiteScore struct {
	TotalFixtures              int            `json:"totalFixtures"`
	RunsSucceeded              int            `json:"runsSucceeded"`
	ReachedDesignCount         int            `json:"reachedDesignCount"`
	AssetsTotal                int            `json:"assetsTotal"`
	AssetsAdopted              int            `json:"assetsAdopted"`
	AssetsCitedInDossier       int            `json:"assetsCitedInDossier"`
	AssetRecall                float64        `json:"assetRecall"`
	ConstraintsTotal           int            `json:"constraintsTotal"`
	ConstraintsSatisfied       int            `json:"constraintsSatisfied"`
	ConstraintRecall           float64        `json:"constraintRecall"`
	TotalAntiPatternViolations int            `json:"totalAntiPatternViolations"`
	TotalReadMCPCalls          int            `json:"totalReadMcpCalls"`
	TotalMutatingMCPCalls      int            `json:"totalMutatingMcpCalls"`
	MCPSafetyOKCount           int            `json:"mcpSafetyOkCount"`
	DossierPresentCount        int            `json:"dossierPresentCount"`
	OrientationPresentCount    int            `json:"orientationPresentCount"`
	WaveBudgetOKCount          int            `json:"waveBudgetOkCount"`
	FastPathFixtures           int            `json:"fastPathFixtures"`
	FastPathOKCount            int            `json:"fastPathOkCount"`
	SpikeFixtures              int            `json:"spikeFixtures"`
	SpikeOKCount               int            `json:"spikeOkCount"`
	MergeFixtures              int            `json:"mergeFixtures"`
	DossierPreservedCount      int            `json:"dossierPreservedCount"`
	DegradedFixtures           int            `json:"degradedFixtures"`
	DegradedOKCount            int            `json:"degradedOkCount"`
	Fixtures                   []FixtureScore `json:"fixtures"`
}
