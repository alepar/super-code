package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/alepar/super-code/go/evals/evalenv"
	"github.com/alepar/super-code/go/evals/orient"
	"github.com/alepar/super-code/go/internal/testroot"
)

func TestCLI(t *testing.T) {
	testroot.RequireTools(t, "orient-eval CLI test", "git")
	evalenv.Isolate(t)

	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("orient-eval (no args) exit = %d, want 2", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("orient-eval --help exit = %d, want 0", code)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"unknown"}, &stdout, &stderr); code != 2 {
		t.Fatalf("orient-eval unknown exit = %d, want 2", code)
	}

	// Missing --out -> exit 2.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"prepare"}, &stdout, &stderr); code != 2 {
		t.Fatalf("orient-eval prepare without --out exit = %d, want 2", code)
	}

	// Invalid --arm -> exit 1.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"prepare", "--out", filepath.Join(t.TempDir(), "bad-arm"), "--arm", "bogus"}, &stdout, &stderr); code != 1 {
		t.Fatalf("orient-eval prepare --arm bogus exit = %d, want 1", code)
	}

	// Valid prepare with --fixtures subset and --mcp-bin.
	outDir := filepath.Join(t.TempDir(), "eval-out")
	mcpBin := "/opt/bin/mockmcp"
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{
		"prepare",
		"--out", outDir,
		"--arm", "experiment",
		"--mcp-bin", mcpBin,
		"--fixtures", "O1,O4,O6",
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("orient-eval prepare exit = %d, want 0 (stderr=%s)", code, stderr.String())
	}

	var prepSummary struct {
		Arm          string `json:"arm"`
		MCPBinary    string `json:"mcpBinary"`
		ManifestPath string `json:"manifestPath"`
		Workspaces   int    `json:"workspaces"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &prepSummary); err != nil {
		t.Fatalf("decode prepare stdout: %v\n%s", err, stdout.String())
	}
	if prepSummary.Arm != "experiment" || prepSummary.MCPBinary != mcpBin || prepSummary.Workspaces != 3 {
		t.Fatalf("prepare summary = %+v", prepSummary)
	}

	manifestRaw, err := os.ReadFile(prepSummary.ManifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest orient.EvalManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if len(manifest.Entries) != 3 || manifest.Entries[0].FixtureID != "O1" || manifest.Entries[1].FixtureID != "O4" || manifest.Entries[2].FixtureID != "O6" {
		t.Fatalf("unexpected manifest entries: %+v", manifest.Entries)
	}

	// Score subcommand: missing --results -> exit 2.
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"score"}, &stdout, &stderr); code != 2 {
		t.Fatalf("orient-eval score without --results exit = %d, want 2", code)
	}

	// Score subcommand: unknown fixtureId -> exit 1.
	badResultsPath := filepath.Join(t.TempDir(), "bad-results.json")
	_ = os.WriteFile(badResultsPath, []byte(`[{"fixtureId":"O99"}]`), 0o644)
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"score", "--results", badResultsPath}, &stdout, &stderr); code != 1 {
		t.Fatalf("orient-eval score unknown fixture exit = %d, want 1", code)
	}

	// Score subcommand: valid baseline + experiment records -> exit 0 and valid SuiteScore JSON.
	resultsPath := filepath.Join(t.TempDir(), "results.json")
	dossierJSON := json.RawMessage(`{
		"version": 2,
		"sourceStage": "orient",
		"orientation": {
			"summary": "No external services relevant; strwrap --indent is self-contained stdlib work.",
			"sourcesSurveyed": [{"source": "org-hr-directory", "used": false, "reason": "HR directory unrelated to CLI text wrapping"}],
			"wavesCompleted": 0,
			"stopReason": "scope-settled"
		},
		"items": []
	}`)
	records := []orient.OrientRunRecord{
		{
			FixtureID:     "O4",
			Arm:           "experiment",
			SpecText:      "Add --indent flag using Go stdlib flag and strings.Repeat.",
			DossierJSON:   dossierJSON,
			RunSucceeded:  true,
			ReachedDesign: true,
		},
	}
	recBytes, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(resultsPath, recBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"score", "--results", resultsPath}, &stdout, &stderr); code != 0 {
		t.Fatalf("orient-eval score exit = %d, want 0 (stderr=%s)", code, stderr.String())
	}
	var suite orient.SuiteScore
	if err := json.Unmarshal(stdout.Bytes(), &suite); err != nil {
		t.Fatalf("decode score stdout: %v\n%s", err, stdout.String())
	}
	if suite.TotalFixtures != 1 || suite.FastPathFixtures != 1 || suite.FastPathOKCount != 1 {
		t.Fatalf("unexpected SuiteScore: %+v", suite)
	}
}
