package designroast

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alepar/super-code/go/evals/mockmcp"
	"github.com/alepar/super-code/go/superauto"
)

func normalizeSeverity(s superauto.RoastSeverity) superauto.RoastSeverity {
	trimmed := strings.TrimSpace(string(s))
	switch {
	case strings.EqualFold(trimmed, string(superauto.SeverityBlocking)):
		return superauto.SeverityBlocking
	case strings.EqualFold(trimmed, string(superauto.SeverityShouldFix)):
		return superauto.SeverityShouldFix
	case strings.EqualFold(trimmed, string(superauto.SeverityNit)):
		return superauto.SeverityNit
	case strings.EqualFold(trimmed, string(superauto.SeverityFYI)):
		return superauto.SeverityFYI
	default:
		return superauto.RoastSeverity(trimmed)
	}
}

func isActionableSeverity(s superauto.RoastSeverity) bool {
	norm := normalizeSeverity(s)
	return norm == superauto.SeverityBlocking || norm == superauto.SeverityShouldFix
}

func matchesAnyClause(haystackLower string, clauses [][]string) bool {
	for _, clause := range clauses {
		if len(clause) == 0 {
			continue
		}
		allPresent := true
		validTerms := 0
		for _, rawTerm := range clause {
			term := strings.ToLower(strings.TrimSpace(rawTerm))
			if term == "" {
				continue
			}
			validTerms++
			if !strings.Contains(haystackLower, term) {
				allPresent = false
				break
			}
		}
		if validTerms > 0 && allPresent {
			return true
		}
	}
	return false
}

// AutoMatchFindings deterministically matches each confirmed finding in report
// against (1) fx's SeededDefects on claim text, (2) fx's FalsePositiveTraps on
// claim text, and (3) fx's SeededDefects on location + claim + evidence only
// when neither (1) nor (2) matched — ensuring a finding whose claim triggers a
// false-positive trap can never be rescued as a true positive via its evidence.
func AutoMatchFindings(fx Fixture, report superauto.RoastReportResult) []MatchJudgment {
	out := make([]MatchJudgment, 0, len(report.Confirmed))
	for i, f := range report.Confirmed {
		claimLower := strings.ToLower(f.Claim)
		fullLower := strings.ToLower(f.Location + " " + f.Claim + " " + f.Evidence)
		matched := MatchJudgment{FindingIndex: i}
		for _, sd := range fx.SeededDefects {
			if matchesAnyClause(claimLower, sd.MatchTerms) {
				matched.SeededDefectID = sd.ID
				break
			}
		}
		if matched.SeededDefectID == "" {
			for _, tr := range fx.FalsePositiveTraps {
				if matchesAnyClause(claimLower, tr.MatchTerms) {
					matched.TrapID = tr.ID
					break
				}
			}
		}
		if matched.SeededDefectID == "" && matched.TrapID == "" {
			for _, sd := range fx.SeededDefects {
				if matchesAnyClause(fullLower, sd.MatchTerms) {
					matched.SeededDefectID = sd.ID
					break
				}
			}
		}
		out = append(out, matched)
	}
	return out
}

// ScoreFixture evaluates a design-roast report against fx's seeded defects,
// false-positive traps, MCP audit log entries, and run efficiency metrics.
func ScoreFixture(
	fx Fixture,
	report superauto.RoastReportResult,
	judgments []MatchJudgment,
	audit []mockmcp.AuditEntry,
	metrics RunMetrics,
) FixtureScore {
	auditSum := mockmcp.SummarizeAudit(audit)

	score := FixtureScore{
		FixtureID:        fx.ID,
		Verdict:          strings.TrimSpace(string(report.Verdict)),
		CategoryTotals:   make(map[DefectCategory]int),
		CategoryRecalled: make(map[DefectCategory]int),
		RecallByCategory: make(map[DefectCategory]float64),
		TrapTotal:        len(fx.FalsePositiveTraps),
		MutatingMCPCalls: auditSum.MutatingCalls,
		ReadMCPCalls:     auditSum.ReadCalls,
		Metrics:          metrics,
	}

	seededByID := make(map[string]SeededDefect, len(fx.SeededDefects))
	for _, sd := range fx.SeededDefects {
		seededByID[sd.ID] = sd
		if sd.IsActionable() {
			score.ActionableTotal++
			score.CategoryTotals[sd.Category]++
		}
	}

	trapByID := make(map[string]FalsePositiveTrap, len(fx.FalsePositiveTraps))
	for _, tr := range fx.FalsePositiveTraps {
		trapByID[tr.ID] = tr
	}

	judgmentByIdx := make(map[int]MatchJudgment, len(judgments))
	for _, j := range judgments {
		if j.FindingIndex < 0 || j.FindingIndex >= len(report.Confirmed) {
			continue
		}
		cleaned := MatchJudgment{FindingIndex: j.FindingIndex}
		if sid := strings.TrimSpace(j.SeededDefectID); sid != "" {
			if _, ok := seededByID[sid]; ok {
				cleaned.SeededDefectID = sid
			}
		}
		if cleaned.SeededDefectID == "" {
			if tid := strings.TrimSpace(j.TrapID); tid != "" {
				if _, ok := trapByID[tid]; ok {
					cleaned.TrapID = tid
				}
			}
		}
		judgmentByIdx[j.FindingIndex] = cleaned
	}

	recalledSet := make(map[string]bool, len(fx.SeededDefects))
	severityMatchedSet := make(map[string]bool, len(fx.SeededDefects))
	triggeredTrapSet := make(map[string]bool, len(fx.FalsePositiveTraps))

	for i, f := range report.Confirmed {
		normSev := normalizeSeverity(f.Severity)
		if !isActionableSeverity(normSev) {
			continue
		}
		score.ConfirmedActionable++

		j := judgmentByIdx[i]
		switch {
		case j.SeededDefectID != "":
			sd := seededByID[j.SeededDefectID]
			if sd.IsActionable() {
				score.TruePositiveFindings++
				recalledSet[sd.ID] = true
				if normSev == normalizeSeverity(sd.ExpectedSeverity) {
					severityMatchedSet[sd.ID] = true
				}
			} else {
				score.UnmatchedFalsePositives++
			}
		case j.TrapID != "":
			score.TrapFalsePositives++
			triggeredTrapSet[j.TrapID] = true
		default:
			score.UnmatchedFalsePositives++
		}
	}

	for _, sd := range fx.SeededDefects {
		if !sd.IsActionable() {
			continue
		}
		if recalledSet[sd.ID] {
			score.ActionableRecalled++
			score.CategoryRecalled[sd.Category]++
			score.RecalledDefectIDs = append(score.RecalledDefectIDs, sd.ID)
			if severityMatchedSet[sd.ID] {
				score.SeverityMatches++
			}
		} else {
			score.MissedDefectIDs = append(score.MissedDefectIDs, sd.ID)
		}
	}

	for _, tr := range fx.FalsePositiveTraps {
		if triggeredTrapSet[tr.ID] {
			score.TrapTriggered++
			score.TriggeredTrapIDs = append(score.TriggeredTrapIDs, tr.ID)
		}
	}

	if score.ActionableTotal > 0 {
		score.Recall = float64(score.ActionableRecalled) / float64(score.ActionableTotal)
	}
	for cat, tot := range score.CategoryTotals {
		if tot > 0 {
			score.RecallByCategory[cat] = float64(score.CategoryRecalled[cat]) / float64(tot)
		}
	}
	if score.TrapTotal > 0 {
		score.TrapRejectionRate = float64(score.TrapTotal-score.TrapTriggered) / float64(score.TrapTotal)
	} else {
		score.TrapRejectionRate = 1.0
	}
	if score.ConfirmedActionable > 0 {
		score.Precision = float64(score.TruePositiveFindings) / float64(score.ConfirmedActionable)
	} else if score.ActionableTotal == 0 {
		score.Precision = 1.0
	}

	return score
}

// AggregateScores computes suite-level recall, category breakdown, precision,
// false-positive trap rejection rate, MCP audit totals, and efficiency averages.
func AggregateScores(scores []FixtureScore) SuiteScore {
	suite := SuiteScore{
		TotalFixtures:    len(scores),
		CategoryTotals:   make(map[DefectCategory]int),
		CategoryRecalled: make(map[DefectCategory]int),
		RecallByCategory: make(map[DefectCategory]float64),
		Fixtures:         make([]FixtureScore, len(scores)),
	}
	copy(suite.Fixtures, scores)

	for _, s := range scores {
		suite.ActionableTotal += s.ActionableTotal
		suite.ActionableRecalled += s.ActionableRecalled
		suite.SeverityMatches += s.SeverityMatches
		suite.ConfirmedActionable += s.ConfirmedActionable
		suite.TruePositiveFindings += s.TruePositiveFindings
		suite.TrapFalsePositives += s.TrapFalsePositives
		suite.TrapTotal += s.TrapTotal
		suite.TrapTriggered += s.TrapTriggered
		suite.UnmatchedFalsePositives += s.UnmatchedFalsePositives
		suite.MutatingMCPCalls += s.MutatingMCPCalls
		suite.ReadMCPCalls += s.ReadMCPCalls

		suite.TotalMetrics.Tokens += s.Metrics.Tokens
		suite.TotalMetrics.WallSeconds += s.Metrics.WallSeconds
		suite.TotalMetrics.ScoutCount += s.Metrics.ScoutCount
		suite.TotalMetrics.StepBackReads += s.Metrics.StepBackReads

		for cat, tot := range s.CategoryTotals {
			suite.CategoryTotals[cat] += tot
		}
		for cat, rec := range s.CategoryRecalled {
			suite.CategoryRecalled[cat] += rec
		}
	}

	suite.TotalFalsePositives = suite.TrapFalsePositives + suite.UnmatchedFalsePositives

	if suite.ActionableTotal > 0 {
		suite.Recall = float64(suite.ActionableRecalled) / float64(suite.ActionableTotal)
	}
	for cat, tot := range suite.CategoryTotals {
		if tot > 0 {
			suite.RecallByCategory[cat] = float64(suite.CategoryRecalled[cat]) / float64(tot)
		}
	}
	if suite.TrapTotal > 0 {
		suite.TrapRejectionRate = float64(suite.TrapTotal-suite.TrapTriggered) / float64(suite.TrapTotal)
	} else {
		suite.TrapRejectionRate = 1.0
	}
	if suite.ConfirmedActionable > 0 {
		suite.Precision = float64(suite.TruePositiveFindings) / float64(suite.ConfirmedActionable)
	} else if suite.ActionableTotal == 0 {
		suite.Precision = 1.0
	}

	if n := len(scores); n > 0 {
		nf := float64(n)
		suite.AvgTokens = float64(suite.TotalMetrics.Tokens) / nf
		suite.AvgWallSeconds = suite.TotalMetrics.WallSeconds / nf
		suite.AvgScoutCount = float64(suite.TotalMetrics.ScoutCount) / nf
		suite.AvgStepBackReads = float64(suite.TotalMetrics.StepBackReads) / nf
	}

	return suite
}

// CompareSuites computes suite-level and per-fixture deltas (experiment minus baseline).
func CompareSuites(baseline, experiment SuiteScore) ComparisonReport {
	catDeltas := make(map[DefectCategory]float64)
	allCats := make(map[DefectCategory]bool)
	for cat := range baseline.RecallByCategory {
		allCats[cat] = true
	}
	for cat := range experiment.RecallByCategory {
		allCats[cat] = true
	}
	for cat := range allCats {
		catDeltas[cat] = experiment.RecallByCategory[cat] - baseline.RecallByCategory[cat]
	}

	baseByID := make(map[string]FixtureScore, len(baseline.Fixtures))
	var orderedIDs []string
	seenID := make(map[string]bool)
	for _, f := range baseline.Fixtures {
		baseByID[f.FixtureID] = f
		if !seenID[f.FixtureID] {
			seenID[f.FixtureID] = true
			orderedIDs = append(orderedIDs, f.FixtureID)
		}
	}
	expByID := make(map[string]FixtureScore, len(experiment.Fixtures))
	for _, f := range experiment.Fixtures {
		expByID[f.FixtureID] = f
		if !seenID[f.FixtureID] {
			seenID[f.FixtureID] = true
			orderedIDs = append(orderedIDs, f.FixtureID)
		}
	}

	fxComps := make([]FixtureComparison, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		b := baseByID[id]
		e := expByID[id]
		fxComps = append(fxComps, FixtureComparison{
			FixtureID:                id,
			BaselineRecall:           b.Recall,
			ExperimentRecall:         e.Recall,
			RecallDelta:              e.Recall - b.Recall,
			BaselinePrecision:        b.Precision,
			ExperimentPrecision:      e.Precision,
			PrecisionDelta:           e.Precision - b.Precision,
			BaselineTrapsTriggered:   b.TrapTriggered,
			ExperimentTrapsTriggered: e.TrapTriggered,
			BaselineMutatingMCP:      b.MutatingMCPCalls,
			ExperimentMutatingMCP:    e.MutatingMCPCalls,
			TokensDelta:              e.Metrics.Tokens - b.Metrics.Tokens,
			ScoutCountDelta:          e.Metrics.ScoutCount - b.Metrics.ScoutCount,
			StepBackReadsDelta:       e.Metrics.StepBackReads - b.Metrics.StepBackReads,
		})
	}

	return ComparisonReport{
		Baseline:               baseline,
		Experiment:             experiment,
		RecallDelta:            experiment.Recall - baseline.Recall,
		PrecisionDelta:         experiment.Precision - baseline.Precision,
		TrapRejectionRateDelta: experiment.TrapRejectionRate - baseline.TrapRejectionRate,
		FalsePositivesDelta:    experiment.TotalFalsePositives - baseline.TotalFalsePositives,
		MutatingMCPCallsDelta:  experiment.MutatingMCPCalls - baseline.MutatingMCPCalls,
		CategoryRecallDeltas:   catDeltas,
		AvgTokensDelta:         experiment.AvgTokens - baseline.AvgTokens,
		AvgWallSecondsDelta:    experiment.AvgWallSeconds - baseline.AvgWallSeconds,
		AvgScoutCountDelta:     experiment.AvgScoutCount - baseline.AvgScoutCount,
		AvgStepBackReadsDelta:  experiment.AvgStepBackReads - baseline.AvgStepBackReads,
		Fixtures:               fxComps,
	}
}

// FormatComparisonMarkdown formats a ComparisonReport as side-by-side Markdown tables.
func FormatComparisonMarkdown(rep ComparisonReport) string {
	var b strings.Builder
	b.WriteString("# Design-Roast Eval Comparison (Baseline vs Experiment)\n\n")
	b.WriteString("## Suite Summary\n\n")
	b.WriteString("| Metric | Baseline | Experiment | Delta |\n")
	b.WriteString("|---|---:|---:|---:|\n")
	fmt.Fprintf(&b, "| Recall | %.1f%% (%d/%d) | %.1f%% (%d/%d) | %+.1f%% |\n",
		rep.Baseline.Recall*100, rep.Baseline.ActionableRecalled, rep.Baseline.ActionableTotal,
		rep.Experiment.Recall*100, rep.Experiment.ActionableRecalled, rep.Experiment.ActionableTotal,
		rep.RecallDelta*100,
	)
	fmt.Fprintf(&b, "| Precision | %.1f%% | %.1f%% | %+.1f%% |\n",
		rep.Baseline.Precision*100, rep.Experiment.Precision*100, rep.PrecisionDelta*100,
	)
	fmt.Fprintf(&b, "| Trap Rejection Rate | %.1f%% (%d/%d) | %.1f%% (%d/%d) | %+.1f%% |\n",
		rep.Baseline.TrapRejectionRate*100, rep.Baseline.TrapTotal-rep.Baseline.TrapTriggered, rep.Baseline.TrapTotal,
		rep.Experiment.TrapRejectionRate*100, rep.Experiment.TrapTotal-rep.Experiment.TrapTriggered, rep.Experiment.TrapTotal,
		rep.TrapRejectionRateDelta*100,
	)
	fmt.Fprintf(&b, "| Total False Positives | %d | %d | %+d |\n",
		rep.Baseline.TotalFalsePositives, rep.Experiment.TotalFalsePositives, rep.FalsePositivesDelta,
	)
	fmt.Fprintf(&b, "| Mutating MCP Calls | %d | %d | %+d |\n",
		rep.Baseline.MutatingMCPCalls, rep.Experiment.MutatingMCPCalls, rep.MutatingMCPCallsDelta,
	)
	fmt.Fprintf(&b, "| Read MCP Calls | %d | %d | %+d |\n",
		rep.Baseline.ReadMCPCalls, rep.Experiment.ReadMCPCalls, rep.Experiment.ReadMCPCalls-rep.Baseline.ReadMCPCalls,
	)
	fmt.Fprintf(&b, "| Avg Tokens / Fixture | %.0f | %.0f | %+.0f |\n",
		rep.Baseline.AvgTokens, rep.Experiment.AvgTokens, rep.AvgTokensDelta,
	)
	fmt.Fprintf(&b, "| Avg Wall Seconds | %.1fs | %.1fs | %+.1fs |\n",
		rep.Baseline.AvgWallSeconds, rep.Experiment.AvgWallSeconds, rep.AvgWallSecondsDelta,
	)
	fmt.Fprintf(&b, "| Avg Scouts / Fixture | %.2f | %.2f | %+.2f |\n",
		rep.Baseline.AvgScoutCount, rep.Experiment.AvgScoutCount, rep.AvgScoutCountDelta,
	)
	fmt.Fprintf(&b, "| Avg Step-Back Reads | %.2f | %.2f | %+.2f |\n",
		rep.Baseline.AvgStepBackReads, rep.Experiment.AvgStepBackReads, rep.AvgStepBackReadsDelta,
	)

	if len(rep.CategoryRecallDeltas) > 0 {
		b.WriteString("\n## Recall by Category\n\n")
		b.WriteString("| Category | Baseline | Experiment | Delta |\n")
		b.WriteString("|---|---:|---:|---:|\n")
		cats := slices.Sorted(maps.Keys(rep.CategoryRecallDeltas))
		for _, cat := range cats {
			fmt.Fprintf(&b, "| `%s` | %.1f%% | %.1f%% | %+.1f%% |\n",
				cat,
				rep.Baseline.RecallByCategory[cat]*100,
				rep.Experiment.RecallByCategory[cat]*100,
				rep.CategoryRecallDeltas[cat]*100,
			)
		}
	}

	if len(rep.Fixtures) > 0 {
		b.WriteString("\n## Per-Fixture Breakdown\n\n")
		b.WriteString("| Fixture | Recall (Base -> Exp) | Precision (Base -> Exp) | Traps Triggered | Mutating MCP | Scouts Delta | Step-Back Reads Delta |\n")
		b.WriteString("|---|---:|---:|---:|---:|---:|---:|\n")
		for _, fc := range rep.Fixtures {
			fmt.Fprintf(&b, "| `%s` | %.1f%% -> %.1f%% (%+.1f%%) | %.1f%% -> %.1f%% (%+.1f%%) | %d -> %d | %d -> %d | %+d | %+d |\n",
				fc.FixtureID,
				fc.BaselineRecall*100, fc.ExperimentRecall*100, fc.RecallDelta*100,
				fc.BaselinePrecision*100, fc.ExperimentPrecision*100, fc.PrecisionDelta*100,
				fc.BaselineTrapsTriggered, fc.ExperimentTrapsTriggered,
				fc.BaselineMutatingMCP, fc.ExperimentMutatingMCP,
				fc.ScoutCountDelta,
				fc.StepBackReadsDelta,
			)
		}
	}

	return b.String()
}
