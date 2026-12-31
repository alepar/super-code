package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/evals/critique"
	"github.com/alepar/super-code/go/evals/evalenv"
	"github.com/alepar/super-code/go/internal/testroot"
	"github.com/alepar/super-code/go/superauto"
)

func TestCLI(t *testing.T) {
	testroot.RequireTools(t, "critique-eval CLI test", "git")
	evalenv.Isolate(t)

	skillsDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(t.TempDir(), "eval-out")
	if code := run([]string{"prepare", "--out", outDir, "--mode", "standard"}); code != 0 {
		t.Fatalf("critique-eval prepare (embedded default) exit = %d, want 0", code)
	}
	if _, err := os.Stat(filepath.Join(outDir, "manifest.json")); err != nil {
		t.Fatalf("missing manifest.json: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "critique-profiles", "cli.md")); err != nil {
		t.Fatalf("missing materialized critique-profiles/cli.md: %v", err)
	}
	promptWithCards, err := os.ReadFile(filepath.Join(outDir, "prompts", "prompt-01.md"))
	if err != nil || !strings.Contains(string(promptWithCards), "### Surface hazard cards") {
		t.Fatalf("default prepare prompt-01.md missing Surface hazard cards (err=%v)", err)
	}

	overrideDir := filepath.Join(t.TempDir(), "eval-override")
	if code := run([]string{"prepare", "--out", overrideDir, "--skills-dir", skillsDir, "--mode", "standard"}); code != 0 {
		t.Fatalf("critique-eval prepare --skills-dir exit = %d, want 0", code)
	}

	noCardsDir := filepath.Join(t.TempDir(), "eval-no-cards")
	if code := run([]string{"prepare", "--out", noCardsDir, "--skills-dir", skillsDir, "--mode", "standard", "--no-cards"}); code != 0 {
		t.Fatalf("critique-eval prepare --no-cards exit = %d, want 0", code)
	}
	promptNoCards, err := os.ReadFile(filepath.Join(noCardsDir, "prompts", "prompt-01.md"))
	if err != nil {
		t.Fatalf("read --no-cards prompt-01.md: %v", err)
	}
	if strings.Contains(string(promptNoCards), "Surface hazard cards") || strings.Contains(string(promptNoCards), "critique-profiles") {
		t.Fatalf("critique-eval prepare --no-cards unexpectedly included surface hazard cards")
	}

	stressDir := filepath.Join(t.TempDir(), "eval-stress")
	if code := run([]string{"prepare", "--out", stressDir, "--skills-dir", skillsDir, "--mode", "standard", "--suite", "stress"}); code != 0 {
		t.Fatalf("critique-eval prepare --suite stress exit = %d, want 0", code)
	}
	stressRaw, err := os.ReadFile(filepath.Join(stressDir, "manifest.json"))
	if err != nil {
		t.Fatalf("read stress manifest.json: %v", err)
	}
	var stressManifest critique.EvalManifest
	if err := json.Unmarshal(stressRaw, &stressManifest); err != nil {
		t.Fatalf("decode stress manifest.json: %v", err)
	}
	if stressManifest.Suite != "stress" || len(stressManifest.Entries) != 3 {
		t.Fatalf("stress manifest = (suite=%q, entries=%d), want (\"stress\", 3)", stressManifest.Suite, len(stressManifest.Entries))
	}

	resultsPath := filepath.Join(t.TempDir(), "results.json")
	sample := []recordedRunItem{{
		FixtureID: "cli-clean",
		Output: superauto.ProductCritiqueOutput{
			Verdict: "pass",
			Summary: "Verified bin/tally across valid CSV/TSV, --json, --help, and invalid input cases.",
			Defects: []superauto.ProductDefect{},
		},
		Judgments: []critique.MatchJudgment{},
	}}
	raw, _ := json.Marshal(sample)
	if err := os.WriteFile(resultsPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"score", "--results", resultsPath}); code != 0 {
		t.Fatalf("critique-eval score exit = %d, want 0", code)
	}
}
