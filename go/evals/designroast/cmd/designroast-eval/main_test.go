package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/evals/designroast"
	"github.com/alepar/super-code/go/evals/evalenv"
	"github.com/alepar/super-code/go/internal/testroot"
	"github.com/alepar/super-code/go/superauto"
)

func TestCLISubcommands(t *testing.T) {
	testroot.RequireTools(t, "designroast-eval CLI test", "git")
	evalenv.Isolate(t)

	tmp := t.TempDir()
	prepOut := filepath.Join(tmp, "prepared")

	// 1. prepare
	var stdout, stderr bytes.Buffer
	code := run([]string{"prepare", "--out", prepOut, "--depth", "deep", "--harness", "codex"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("prepare exit = %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"workspaces": 5`) {
		t.Fatalf("unexpected prepare output:\n%s", stdout.String())
	}
	emptyMCPPath := filepath.Join(prepOut, "mcp", "empty-mcp.json")
	if _, err := os.Stat(emptyMCPPath); err != nil {
		t.Fatalf("missing empty-mcp.json: %v", err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(prepOut, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var prepManifest designroast.EvalManifest
	if err := json.Unmarshal(manifestBytes, &prepManifest); err != nil {
		t.Fatalf("decode manifest.json: %v", err)
	}
	for _, ent := range prepManifest.Entries {
		hlIdx := slices.Index(ent.SuggestedArgs, "--headless")
		mcpIdx := slices.Index(ent.SuggestedArgs, "--headless-mcp")
		if hlIdx < 0 || hlIdx+1 >= len(ent.SuggestedArgs) || ent.SuggestedArgs[hlIdx+1] != "codex" {
			t.Fatalf("%s missing --headless codex in SuggestedArgs: %v", ent.FixtureID, ent.SuggestedArgs)
		}
		if mcpIdx < 0 || mcpIdx+1 >= len(ent.SuggestedArgs) || !strings.HasPrefix(ent.SuggestedArgs[mcpIdx+1], "only:") {
			t.Fatalf("%s missing --headless-mcp only:... in SuggestedArgs: %v", ent.FixtureID, ent.SuggestedArgs)
		}
	}

	// 2. score (baseline vs experiment, testing omitted judgments -> AutoMatchFindings + auditLogPath)
	auditPath := filepath.Join(tmp, "dr1-audit.jsonl")
	if err := os.WriteFile(auditPath, []byte(`{"ts":"2026-12-28T00:00:00Z","tool":"search_services","mutating":false,"ok":true}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	baseResultsPath := filepath.Join(tmp, "base-results.json")
	expResultsPath := filepath.Join(tmp, "exp-results.json")

	baseItems := []map[string]any{
		{
			"fixtureId": "dr1-tech-fitness-queue",
			"report": superauto.RoastReportResult{
				Verdict:   "clean",
				Confirmed: []superauto.ReportFinding{},
			},
			"metrics": designroast.RunMetrics{Tokens: 30000, WallSeconds: 25, ScoutCount: 5, StepBackReads: 2},
		},
	}
	expItems := []map[string]any{
		{
			"fixtureId":    "dr1-tech-fitness-queue",
			"auditLogPath": auditPath,
			"report": superauto.RoastReportResult{
				Verdict: "Blocking",
				Confirmed: []superauto.ReportFinding{
					{
						FindingID: "F1",
						Severity:  superauto.SeverityBlocking,
						Location:  "§2",
						Claim:     "Reinvents internal PulseQueue service covered by RFC-412.",
						Evidence:  "PulseQueue already provides delayed scheduling.",
					},
					{
						FindingID: "F2",
						Severity:  superauto.SeverityBlocking,
						Location:  "§3",
						Claim:     "SQLite single-writer lock over NFS fails 2,000 concurrent multi-node workers.",
						Evidence:  "BEGIN IMMEDIATE serializes writes.",
					},
				},
			},
			"metrics": designroast.RunMetrics{Tokens: 26000, WallSeconds: 21, ScoutCount: 4, StepBackReads: 0},
		},
	}

	rawBase, _ := json.Marshal(baseItems)
	rawExp, _ := json.Marshal(expItems)
	_ = os.WriteFile(baseResultsPath, rawBase, 0o644)
	_ = os.WriteFile(expResultsPath, rawExp, 0o644)

	baseScorePath := filepath.Join(tmp, "base-score.json")
	expScorePath := filepath.Join(tmp, "exp-score.json")

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"score", "--results", baseResultsPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("score baseline exit = %d, stderr=%s", code, stderr.String())
	}
	_ = os.WriteFile(baseScorePath, stdout.Bytes(), 0o644)

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"score", "--results", expResultsPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("score experiment exit = %d, stderr=%s", code, stderr.String())
	}
	_ = os.WriteFile(expScorePath, stdout.Bytes(), 0o644)

	var expSuite designroast.SuiteScore
	if err := json.Unmarshal(stdout.Bytes(), &expSuite); err != nil {
		t.Fatalf("decode expSuite: %v", err)
	}
	if expSuite.Recall != 1.0 || expSuite.ReadMCPCalls != 1 || expSuite.MutatingMCPCalls != 0 {
		t.Fatalf("unexpected expSuite from CLI: %+v", expSuite)
	}

	// 3. compare (--markdown and JSON)
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"compare", "--baseline", baseScorePath, "--experiment", expScorePath, "--markdown"}, &stdout, &stderr); code != 0 {
		t.Fatalf("compare --markdown exit = %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "| Recall | 0.0% (0/2) | 100.0% (2/2) | +100.0% |") ||
		!strings.Contains(stdout.String(), "| Precision | 0.0% | 100.0% | +100.0% |") {
		t.Fatalf("unexpected markdown comparison:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"compare", "--baseline", baseScorePath, "--experiment", expScorePath}, &stdout, &stderr); code != 0 {
		t.Fatalf("compare JSON exit = %d, stderr=%s", code, stderr.String())
	}
	var comp designroast.ComparisonReport
	if err := json.Unmarshal(stdout.Bytes(), &comp); err != nil || comp.RecallDelta != 1.0 {
		t.Fatalf("unexpected JSON comparison (%v): %+v", err, comp)
	}
}
