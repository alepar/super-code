// Command critique-eval prepares opaque multi-surface critique workspaces and
// scores recorded ProductCritique outputs against ground-truth fixtures.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/alepar/superpowers-wf/go/evals/critique"
	"github.com/alepar/superpowers-wf/go/superauto"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		printUsage(os.Stderr)
		return 2
	}
	switch args[0] {
	case "prepare":
		return runPrepare(args[1:])
	case "score":
		return runScore(args[1:])
	case "-h", "--help", "help":
		printUsage(os.Stdout)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "critique-eval: unknown subcommand %q\n", args[0])
		printUsage(os.Stderr)
		return 2
	}
}

func printUsage(w *os.File) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  critique-eval prepare --out <dir> --skills-dir <dir> [--mode <quick|standard|deep>] [--suite <core|stress|all>] [--no-cards]")
	fmt.Fprintln(w, "  critique-eval score --results <path>")
}

func runPrepare(args []string) int {
	defaultSkills := ""
	if bc, ok := superauto.Build(); ok {
		defaultSkills = bc.SkillsDir
	}
	fs := flag.NewFlagSet("prepare", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var outDir, skillsDir, mode, suite string
	var noCards bool
	fs.StringVar(&outDir, "out", "", "Output root directory for workspaces, prompts, scratch, and manifest.json")
	fs.StringVar(&skillsDir, "skills-dir", defaultSkills, "Path to skills directory containing scratch.tmpl.md and super-code/")
	fs.StringVar(&mode, "mode", "standard", "Critique mode: quick, standard, or deep")
	fs.StringVar(&suite, "suite", "core", "Fixture suite: core, stress, or all")
	fs.BoolVar(&noCards, "no-cards", false, "Omit CRITIQUE_PROFILES_DIR surface hazard cards (Prompt-Only ablation)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "critique-eval prepare: unexpected positional argument %q\n", fs.Arg(0))
		return 2
	}
	manifest, err := critique.PrepareSuite(critique.PrepareOptions{
		OutDir:       outDir,
		SkillsDir:    skillsDir,
		Mode:         mode,
		Suite:        suite,
		DisableCards: noCards,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "critique-eval prepare: %v\n", err)
		return 1
	}
	summary := struct {
		Mode          string `json:"mode"`
		Suite         string `json:"suite,omitempty"`
		CardsDisabled bool   `json:"cardsDisabled,omitempty"`
		ManifestPath  string `json:"manifestPath"`
		Workspaces    int    `json:"workspaces"`
	}{
		Mode:          manifest.Mode,
		Suite:         manifest.Suite,
		CardsDisabled: manifest.CardsDisabled,
		ManifestPath:  manifest.ManifestPath,
		Workspaces:    len(manifest.Entries),
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(summary)
	return 0
}

type recordedRunItem struct {
	FixtureID string                          `json:"fixtureId"`
	Output    superauto.ProductCritiqueOutput `json:"output"`
	Judgments []critique.MatchJudgment        `json:"judgments"`
}

func runScore(args []string) int {
	fs := flag.NewFlagSet("score", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var resultsPath string
	fs.StringVar(&resultsPath, "results", "", "JSON file of [{fixtureId, output, judgments}] records")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if resultsPath == "" {
		fmt.Fprintln(os.Stderr, "critique-eval score: --results is required")
		return 2
	}
	raw, err := os.ReadFile(resultsPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "critique-eval score: %v\n", err)
		return 1
	}
	var items []recordedRunItem
	if err := json.Unmarshal(raw, &items); err != nil {
		fmt.Fprintf(os.Stderr, "critique-eval score: decode %s: %v\n", resultsPath, err)
		return 1
	}
	scores := make([]critique.FixtureScore, 0, len(items))
	for _, it := range items {
		fx, ok := critique.ByID(it.FixtureID)
		if !ok {
			fmt.Fprintf(os.Stderr, "critique-eval score: unknown fixtureId %q\n", it.FixtureID)
			return 1
		}
		scores = append(scores, critique.ScoreFixture(fx, it.Output, it.Judgments))
	}
	suite := critique.AggregateScores(scores)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(suite)
	return 0
}
