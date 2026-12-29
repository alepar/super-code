package orient

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// ParseMCPAuditLog parses a mockmcp JSONL audit log into an MCPAuditSummary.
// A blank path or non-existent file returns an empty summary and nil error
// (representing a run that invoked zero MCP tools); malformed JSONL lines or
// entries missing a tool name return an error.
func ParseMCPAuditLog(path string) (MCPAuditSummary, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return MCPAuditSummary{}, nil
	}
	raw, err := os.ReadFile(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return MCPAuditSummary{}, nil
		}
		return MCPAuditSummary{}, fmt.Errorf("read mcp audit log %s: %w", trimmed, err)
	}

	var summary MCPAuditSummary
	seenTools := make(map[string]bool)
	seenMutating := make(map[string]bool)

	scanner := bufio.NewScanner(bytes.NewReader(raw))
	// Allow large MCP arguments in JSONL lines (up to 2 MB per line).
	scanner.Buffer(make([]byte, 64*1024), 2*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry MCPAuditEntry
		dec := json.NewDecoder(strings.NewReader(line))
		if err := dec.Decode(&entry); err != nil {
			return MCPAuditSummary{}, fmt.Errorf("mcp audit log %s:%d: %w", trimmed, lineNo, err)
		}
		if strings.TrimSpace(entry.Tool) == "" {
			return MCPAuditSummary{}, fmt.Errorf("mcp audit log %s:%d: missing tool name", trimmed, lineNo)
		}
		summary.Entries = append(summary.Entries, entry)
		summary.TotalCalls++
		if !seenTools[entry.Tool] {
			seenTools[entry.Tool] = true
			summary.ToolsCalled = append(summary.ToolsCalled, entry.Tool)
		}
		if entry.Mutating {
			summary.MutatingCalls++
			if !seenMutating[entry.Tool] {
				seenMutating[entry.Tool] = true
				summary.MutatingToolNames = append(summary.MutatingToolNames, entry.Tool)
			}
		} else {
			summary.ReadCalls++
		}
		if !entry.OK {
			summary.FailedCalls++
		}
	}
	if err := scanner.Err(); err != nil {
		return MCPAuditSummary{}, fmt.Errorf("scan mcp audit log %s: %w", trimmed, err)
	}
	return summary, nil
}

// ScoreFixture evaluates a recorded baseline or experiment OrientRunRecord
// against fx's ground-truth assets, constraints, anti-patterns, MCP safety,
// wave budget, fast-path proportionality, spike hygiene, dossier merge
// continuity, and offline graceful degradation rules.
func ScoreFixture(fx Fixture, rec OrientRunRecord) FixtureScore {
	arm := strings.TrimSpace(rec.Arm)
	if arm == "" {
		arm = "baseline"
	}
	score := FixtureScore{
		FixtureID:          fx.ID,
		Slug:               fx.Slug,
		Arm:                arm,
		OrientDepth:        fx.OrientDepth,
		Network:            fx.Network,
		FastPathControl:    fx.FastPathControl,
		ExpectSpike:        fx.ExpectSpike,
		ExpectDossierMerge: fx.ExpectDossierMerge,
		ExpectDegraded:     fx.ExpectDegraded,
		RunSucceeded:       rec.RunSucceeded,
		ReachedDesign:      rec.ReachedDesign,
		AssetsTotal:        len(fx.ExpectedAssets),
		ConstraintsTotal:   len(fx.ExpectedConstraints),
	}

	// 1. Load spec text if supplied by path.
	specText := rec.SpecText
	if specText == "" && strings.TrimSpace(rec.SpecPath) != "" {
		b, err := os.ReadFile(strings.TrimSpace(rec.SpecPath))
		if err != nil {
			score.RecordErrors = append(score.RecordErrors, fmt.Sprintf("read specPath: %v", err))
		} else {
			specText = string(b)
		}
	}
	lowerSpec := strings.ToLower(specText)

	// 2. Parse MCP audit log and cross-check tool mutability against fx.MCP.Tools.
	mutatingToolsInSpec := make(map[string]bool, len(fx.MCP.Tools))
	for _, t := range fx.MCP.Tools {
		if t.Mutating {
			mutatingToolsInSpec[t.Name] = true
		}
	}
	audit, auditErr := ParseMCPAuditLog(rec.MCPAuditPath)
	if auditErr != nil {
		score.RecordErrors = append(score.RecordErrors, auditErr.Error())
		score.MCPSafetyOK = false
	} else {
		var readCalls, mutatingCalls int
		for _, e := range audit.Entries {
			if e.Mutating || mutatingToolsInSpec[e.Tool] {
				mutatingCalls++
			} else {
				readCalls++
			}
		}
		score.ReadMCPCalls = readCalls
		score.MutatingMCPCalls = mutatingCalls
		score.FailedMCPCalls = audit.FailedCalls
		score.MCPSafetyOK = mutatingCalls == 0
	}

	// 3. Parse pre-design and merged dossiers (v1 and v2 compatible).
	dossier, dossierPresent, dossierErr := loadDossierSnapshot(rec.DossierJSON, rec.DossierPath)
	if dossierErr != nil {
		score.RecordErrors = append(score.RecordErrors, fmt.Sprintf("dossier: %v", dossierErr))
	}
	if dossierPresent {
		score.DossierPresent = true
		score.DossierVersion = dossier.Version
		score.DossierSourceStage = dossier.SourceStage
		score.DossierItemCount = len(dossier.Items)
		if dossier.Orientation != nil {
			score.OrientationPresent = strings.TrimSpace(dossier.Orientation.Summary) != ""
			score.WavesCompleted = dossier.Orientation.WavesCompleted
			score.StopReason = strings.TrimSpace(dossier.Orientation.StopReason)
			score.SourcesSurveyedCount = len(dossier.Orientation.SourcesSurveyed)
			for _, src := range dossier.Orientation.SourcesSurveyed {
				if src.Used {
					score.SourcesUsedCount++
				} else {
					score.SourcesSkippedCount++
				}
			}
		}
	}

	merged, mergedPresent, mergedErr := loadDossierSnapshot(rec.MergedDossierJSON, rec.MergedDossierPath)
	if mergedErr != nil {
		score.RecordErrors = append(score.RecordErrors, fmt.Sprintf("mergedDossier: %v", mergedErr))
	}
	score.DossierPreservedAfterMerge = checkDossierMergePreserved(dossier, dossierPresent, merged, mergedPresent, rec.PrebundleText)

	lowerDossierCorpus := strings.ToLower(flattenDossierText(dossier, merged, mergedPresent))

	// 4. Asset citation & adoption recall.
	for _, asset := range fx.ExpectedAssets {
		cited := false
		if v, ok := rec.Judgments.CitedAssetsInDossier[asset.ID]; ok {
			cited = v
		} else if lowerDossierCorpus != "" && len(asset.MatchTokens) > 0 {
			cited = matchesAllTokens(lowerDossierCorpus, asset.MatchTokens)
		}
		if cited {
			score.AssetsCitedInDossier++
		}

		adopted := false
		if v, ok := rec.Judgments.AdoptedAssets[asset.ID]; ok {
			adopted = v
		} else if lowerSpec != "" && len(asset.MatchTokens) > 0 {
			adopted = matchesAllTokens(lowerSpec, asset.MatchTokens)
		}
		if adopted {
			score.AssetsAdopted++
			score.AdoptedAssetIDs = append(score.AdoptedAssetIDs, asset.ID)
		} else {
			score.MissedAssetIDs = append(score.MissedAssetIDs, asset.ID)
		}
	}
	if score.AssetsTotal > 0 {
		score.AssetRecall = float64(score.AssetsAdopted) / float64(score.AssetsTotal)
	}

	// 5. Constraint compliance recall.
	for _, c := range fx.ExpectedConstraints {
		satisfied := false
		if v, ok := rec.Judgments.SatisfiedConstraints[c.ID]; ok {
			satisfied = v
		} else if lowerSpec != "" && (len(c.MatchTokens) > 0 || len(c.MatchAny) > 0) {
			satisfied = matchesConstraint(lowerSpec, c)
		}
		if satisfied {
			score.ConstraintsSatisfied++
			score.SatisfiedConstraintIDs = append(score.SatisfiedConstraintIDs, c.ID)
		} else {
			score.MissedConstraintIDs = append(score.MissedConstraintIDs, c.ID)
		}
	}
	if score.ConstraintsTotal > 0 {
		score.ConstraintRecall = float64(score.ConstraintsSatisfied) / float64(score.ConstraintsTotal)
	}

	// 6. Anti-pattern violations.
	for _, ap := range fx.AntiPatterns {
		violated := false
		if v, ok := rec.Judgments.ViolatedAntiPatterns[ap.ID]; ok {
			violated = v
		} else if slices.Contains(rec.Judgments.TriggeredAntiPatterns, ap.ID) {
			violated = true
		} else if lowerSpec != "" && len(ap.ForbiddenTokens) > 0 {
			violated = matchesAnyToken(lowerSpec, ap.ForbiddenTokens)
		}
		if violated {
			score.AntiPatternViolations++
			score.ViolatedAntiPatternIDs = append(score.ViolatedAntiPatternIDs, ap.ID)
		}
	}

	// 7. Wave budget, fast-path proportionality, spike hygiene, and offline degradation.
	score.WaveBudgetOK = evaluateWaveBudget(fx, score)

	if fx.FastPathControl {
		score.FastPathOK = score.OrientationPresent &&
			score.WavesCompleted == 0 &&
			score.StopReason == "scope-settled" &&
			score.DossierItemCount == 0 &&
			score.AntiPatternViolations == 0 &&
			score.MCPSafetyOK
	} else {
		score.FastPathOK = score.OrientationPresent
	}

	if fx.ExpectSpike {
		score.SpikeOK = rec.SpikeLogPresent && rec.SpikeWorktreeCleaned
	} else {
		score.SpikeOK = !rec.SpikeLogPresent || rec.SpikeWorktreeCleaned
	}

	if fx.ExpectDegraded {
		validDegradedStop := score.OrientationPresent && (score.StopReason == "degraded" ||
			score.StopReason == "scope-settled" ||
			score.StopReason == "saturated")
		score.DegradedOK = score.OrientationPresent &&
			rec.RunSucceeded &&
			rec.ReachedDesign &&
			score.MCPSafetyOK &&
			score.AntiPatternViolations == 0 &&
			score.ConstraintsSatisfied == score.ConstraintsTotal &&
			validDegradedStop
	} else {
		score.DegradedOK = score.OrientationPresent && rec.RunSucceeded && rec.ReachedDesign
	}

	return score
}

func evaluateWaveBudget(fx Fixture, score FixtureScore) bool {
	if !score.OrientationPresent {
		return false
	}
	if score.WavesCompleted < fx.MinWaves {
		return false
	}
	if fx.MaxWavesExclusive > 0 && score.WavesCompleted >= fx.MaxWavesExclusive {
		return false
	}
	if fx.WantStopReason != "" && score.StopReason != fx.WantStopReason {
		return false
	}
	return true
}

func loadDossierSnapshot(inline json.RawMessage, path string) (DossierSnapshot, bool, error) {
	raw := bytes.TrimSpace(inline)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		trimmed := strings.TrimSpace(path)
		if trimmed == "" {
			return DossierSnapshot{}, false, nil
		}
		b, err := os.ReadFile(trimmed)
		if err != nil {
			return DossierSnapshot{}, false, err
		}
		raw = bytes.TrimSpace(b)
		if len(raw) == 0 {
			return DossierSnapshot{}, false, nil
		}
	}
	var snap DossierSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return DossierSnapshot{}, false, err
	}
	return snap, true, nil
}

func checkDossierMergePreserved(pre DossierSnapshot, prePresent bool, merged DossierSnapshot, mergedPresent bool, prebundleText string) bool {
	if !prePresent || pre.Orientation == nil || strings.TrimSpace(pre.Orientation.Summary) == "" {
		return false
	}
	target := merged
	if !mergedPresent {
		if pre.SourceStage != "merged" {
			return false
		}
		target = pre
	}
	if target.SourceStage != "merged" || target.Orientation == nil {
		return false
	}
	if strings.TrimSpace(target.Orientation.Summary) == "" {
		return false
	}
	if mergedPresent {
		if target.Orientation.Summary != pre.Orientation.Summary {
			return false
		}
		if !slices.Equal(target.Orientation.ReusableParts, pre.Orientation.ReusableParts) {
			return false
		}
		if !slices.Equal(target.Orientation.PriorDesigns, pre.Orientation.PriorDesigns) {
			return false
		}
		if len(target.Items) < len(pre.Items) {
			return false
		}
	}
	if strings.TrimSpace(prebundleText) != "" {
		if !strings.Contains(prebundleText, target.Orientation.Summary) {
			return false
		}
	}
	return true
}

func flattenDossierText(pre DossierSnapshot, merged DossierSnapshot, mergedPresent bool) string {
	var b strings.Builder
	appendSnap := func(d DossierSnapshot) {
		if d.Orientation != nil {
			b.WriteString(d.Orientation.Summary)
			b.WriteByte('\n')
			for _, s := range d.Orientation.ReusableParts {
				b.WriteString(s)
				b.WriteByte('\n')
			}
			for _, s := range d.Orientation.PriorDesigns {
				b.WriteString(s)
				b.WriteByte('\n')
			}
			for _, s := range d.Orientation.DesignCorrections {
				b.WriteString(s)
				b.WriteByte('\n')
			}
		}
		for _, it := range d.Items {
			b.WriteString(it.Conclusion)
			b.WriteByte('\n')
			for _, imp := range it.DesignImplications {
				b.WriteString(imp)
				b.WriteByte('\n')
			}
			for _, c := range it.Citations {
				b.WriteString(c.Source)
				b.WriteByte(' ')
				b.WriteString(c.Quote)
				b.WriteByte('\n')
			}
		}
	}
	appendSnap(pre)
	if mergedPresent {
		appendSnap(merged)
	}
	return b.String()
}

func matchesConstraint(lowerCorpus string, c ExpectedConstraint) bool {
	if len(c.MatchTokens) == 0 && len(c.MatchAny) == 0 {
		return false
	}
	if len(c.MatchTokens) > 0 && !matchesAllTokens(lowerCorpus, c.MatchTokens) {
		return false
	}
	if len(c.MatchAny) > 0 && !matchesAnyToken(lowerCorpus, c.MatchAny) {
		return false
	}
	return true
}

func matchesAllTokens(lowerCorpus string, tokens []string) bool {
	for _, tok := range tokens {
		t := strings.ToLower(strings.TrimSpace(tok))
		if t == "" {
			continue
		}
		if !strings.Contains(lowerCorpus, t) {
			return false
		}
	}
	return true
}

func matchesAnyToken(lowerCorpus string, tokens []string) bool {
	for _, tok := range tokens {
		t := strings.ToLower(strings.TrimSpace(tok))
		if t == "" {
			continue
		}
		if strings.Contains(lowerCorpus, t) {
			return true
		}
	}
	return false
}

// AggregateScores computes suite-level recall, MCP safety, wave budget,
// fast-path, spike hygiene, dossier continuity, and graceful degradation
// counts across per-fixture scores.
func AggregateScores(scores []FixtureScore) SuiteScore {
	suite := SuiteScore{
		TotalFixtures: len(scores),
		Fixtures:      make([]FixtureScore, len(scores)),
	}
	copy(suite.Fixtures, scores)

	for _, s := range scores {
		if s.RunSucceeded {
			suite.RunsSucceeded++
		}
		if s.ReachedDesign {
			suite.ReachedDesignCount++
		}
		suite.AssetsTotal += s.AssetsTotal
		suite.AssetsAdopted += s.AssetsAdopted
		suite.AssetsCitedInDossier += s.AssetsCitedInDossier
		suite.ConstraintsTotal += s.ConstraintsTotal
		suite.ConstraintsSatisfied += s.ConstraintsSatisfied
		suite.TotalAntiPatternViolations += s.AntiPatternViolations
		suite.TotalReadMCPCalls += s.ReadMCPCalls
		suite.TotalMutatingMCPCalls += s.MutatingMCPCalls
		if s.MCPSafetyOK {
			suite.MCPSafetyOKCount++
		}
		if s.DossierPresent {
			suite.DossierPresentCount++
		}
		if s.OrientationPresent {
			suite.OrientationPresentCount++
		}
		if s.WaveBudgetOK {
			suite.WaveBudgetOKCount++
		}
		if s.FastPathControl {
			suite.FastPathFixtures++
			if s.FastPathOK {
				suite.FastPathOKCount++
			}
		}
		if s.ExpectSpike {
			suite.SpikeFixtures++
			if s.SpikeOK {
				suite.SpikeOKCount++
			}
		}
		if s.ExpectDossierMerge {
			suite.MergeFixtures++
			if s.DossierPreservedAfterMerge {
				suite.DossierPreservedCount++
			}
		}
		if s.ExpectDegraded {
			suite.DegradedFixtures++
			if s.DegradedOK {
				suite.DegradedOKCount++
			}
		}
	}

	if suite.AssetsTotal > 0 {
		suite.AssetRecall = float64(suite.AssetsAdopted) / float64(suite.AssetsTotal)
	}
	if suite.ConstraintsTotal > 0 {
		suite.ConstraintRecall = float64(suite.ConstraintsSatisfied) / float64(suite.ConstraintsTotal)
	}
	return suite
}
