package critique

import (
	"strings"

	"github.com/alepar/superpowers-wf/go/superauto"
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
	default:
		return superauto.RoastSeverity(trimmed)
	}
}

func isActionableSeverity(s superauto.RoastSeverity) bool {
	norm := normalizeSeverity(s)
	return norm == superauto.SeverityBlocking || norm == superauto.SeverityShouldFix
}

// ScoreFixture evaluates a critic's ProductCritiqueOutput against fx's seeded
// ground-truth defects and clean-control expectations.
func ScoreFixture(fx Fixture, out superauto.ProductCritiqueOutput, judgments []MatchJudgment) FixtureScore {
	score := FixtureScore{
		FixtureID:    fx.ID,
		Surface:      fx.Surface,
		CleanControl: fx.CleanControl,
		Verdict:      strings.TrimSpace(out.Verdict),
	}

	if err := superauto.ValidateProductCritique(out, fx.SuiteCommand); err != nil {
		score.ContractValid = false
		score.ContractError = err.Error()
	} else {
		score.ContractValid = true
	}

	seededByID := make(map[string]SeededDefect, len(fx.SeededDefects))
	for _, sd := range fx.SeededDefects {
		seededByID[sd.ID] = sd
		if sd.IsActionable() {
			score.ActionableTotal++
		}
		if sd.Category == CategoryVisualBlocking {
			score.VisualBlockingTotal++
		}
	}

	judgmentByIdx := make(map[int]string, len(judgments))
	for _, j := range judgments {
		if j.CriticDefectIndex < 0 || j.CriticDefectIndex >= len(out.Defects) {
			continue
		}
		sid := strings.TrimSpace(j.SeededDefectID)
		if _, exists := seededByID[sid]; exists {
			judgmentByIdx[j.CriticDefectIndex] = sid
		}
	}

	// Track per-seeded-defect matches from critic findings.
	actionableMatched := make(map[string]bool, len(fx.SeededDefects))
	severityMatched := make(map[string]bool, len(fx.SeededDefects))
	markedBlocking := make(map[string]bool, len(fx.SeededDefects))
	nitEscalated := make(map[string]bool, len(fx.SeededDefects))

	hasActionableCriticFinding := false
	for i, d := range out.Defects {
		normSev := normalizeSeverity(d.Severity)
		actionable := isActionableSeverity(normSev)
		if actionable {
			hasActionableCriticFinding = true
		}

		sid := judgmentByIdx[i]
		if sid == "" {
			if actionable {
				score.ActionableFalsePositives++
			}
			continue
		}

		sd := seededByID[sid]
		if normSev == superauto.SeverityBlocking {
			markedBlocking[sid] = true
		}
		if sd.Category == CategoryVisualNit {
			if actionable {
				nitEscalated[sid] = true
			}
			continue
		}

		// Actionable seeded defect.
		if actionable {
			actionableMatched[sid] = true
			if normSev == normalizeSeverity(sd.ExpectedSeverity) {
				severityMatched[sid] = true
			}
		}
	}

	for _, sd := range fx.SeededDefects {
		switch {
		case sd.Category == CategoryVisualNit:
			if nitEscalated[sd.ID] {
				score.VisualNitEscalations++
			}
		default:
			if actionableMatched[sd.ID] {
				score.ActionableRecalled++
				score.RecalledDefectIDs = append(score.RecalledDefectIDs, sd.ID)
				if severityMatched[sd.ID] {
					score.SeverityMatches++
				}
			} else {
				score.MissedDefectIDs = append(score.MissedDefectIDs, sd.ID)
			}
			if sd.Category == CategoryVisualBlocking && !markedBlocking[sd.ID] {
				score.VisualBlockingMissed++
			}
		}
	}

	if score.ActionableTotal > 0 {
		score.Recall = float64(score.ActionableRecalled) / float64(score.ActionableTotal)
	}
	if fx.CleanControl {
		score.CleanControlFP = score.Verdict != "pass" || hasActionableCriticFinding
	}

	return score
}

// AggregateScores computes suite-level recall, false-positive, contract, and
// visual calibration metrics over per-fixture scores.
func AggregateScores(scores []FixtureScore) SuiteScore {
	suite := SuiteScore{
		TotalFixtures: len(scores),
		Fixtures:      make([]FixtureScore, len(scores)),
	}
	copy(suite.Fixtures, scores)

	for _, s := range scores {
		if s.CleanControl {
			suite.CleanControls++
			if s.CleanControlFP {
				suite.CleanControlFPs++
			}
		} else {
			suite.SeededFixtures++
		}
		if s.ContractValid {
			suite.ContractValidCount++
		} else {
			suite.ContractInvalidCount++
		}
		suite.ActionableTotal += s.ActionableTotal
		suite.ActionableRecalled += s.ActionableRecalled
		suite.SeverityMatches += s.SeverityMatches
		suite.ActionableFalsePositives += s.ActionableFalsePositives
		suite.VisualNitEscalations += s.VisualNitEscalations
		suite.VisualBlockingTotal += s.VisualBlockingTotal
		suite.VisualBlockingMissed += s.VisualBlockingMissed
	}

	if suite.ActionableTotal > 0 {
		suite.Recall = float64(suite.ActionableRecalled) / float64(suite.ActionableTotal)
	}
	if suite.CleanControls > 0 {
		suite.CleanControlFPRate = float64(suite.CleanControlFPs) / float64(suite.CleanControls)
	}
	return suite
}
