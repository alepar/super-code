// Command designroast-eval prepares opaque design-roast evaluation workspaces,
// scores recorded RoastReportResult runs against ground-truth fixtures and MCP
// audit logs, and compares baseline vs experiment SuiteScores.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/alepar/super-code/go/evals/designroast"
	"github.com/alepar/super-code/go/evals/mockmcp"
	"github.com/alepar/super-code/go/superauto"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "prepare":
		return runPrepare(args[1:], stdout, stderr)
	case "score":
		return runScore(args[1:], stdout, stderr)
	case "compare":
		return runCompare(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "designroast-eval: unknown subcommand %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  designroast-eval prepare --out <dir> [--depth <quick|standard|deep>] [--harness <name>] [--mockmcp-bin <path>] [--super-code-bin <path>]")
	fmt.Fprintln(w, "  designroast-eval score --results <path>")
	fmt.Fprintln(w, "  designroast-eval compare --baseline <score.json> --experiment <score.json> [--markdown]")
}

func runPrepare(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("prepare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var outDir, depth, harness, mockMCPBin, superCodeBin string
	fs.StringVar(&outDir, "out", "", "Output root directory for workspaces, mcp, prior, and manifest.json")
	fs.StringVar(&depth, "depth", "standard", "Roast depth: quick, standard, or deep")
	fs.StringVar(&harness, "harness", "claude", "Headless harness name emitted in suggestedArgs")
	fs.StringVar(&mockMCPBin, "mockmcp-bin", "", "Optional path to built mockmcp binary")
	fs.StringVar(&superCodeBin, "super-code-bin", "", "Optional path to built super-code binary")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "designroast-eval prepare: unexpected positional argument %q\n", fs.Arg(0))
		return 2
	}
	manifest, err := designroast.PrepareSuite(designroast.PrepareOptions{
		OutDir:       outDir,
		Depth:        depth,
		Harness:      harness,
		MockMCPBin:   mockMCPBin,
		SuperCodeBin: superCodeBin,
	})
	if err != nil {
		fmt.Fprintf(stderr, "designroast-eval prepare: %v\n", err)
		return 1
	}
	summary := struct {
		Depth        string `json:"depth"`
		MockMCPBin   string `json:"mockMcpBin"`
		SuperCodeBin string `json:"superCodeBin"`
		ManifestPath string `json:"manifestPath"`
		Workspaces   int    `json:"workspaces"`
	}{
		Depth:        manifest.Depth,
		MockMCPBin:   manifest.MockMCPBin,
		SuperCodeBin: manifest.SuperCodeBin,
		ManifestPath: manifest.ManifestPath,
		Workspaces:   len(manifest.Entries),
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(summary)
	return 0
}

type recordedRunItem struct {
	FixtureID    string                       `json:"fixtureId"`
	Report       superauto.RoastReportResult  `json:"report"`
	Judgments    *[]designroast.MatchJudgment `json:"judgments,omitempty"`
	AuditLogPath string                       `json:"auditLogPath,omitempty"`
	Metrics      designroast.RunMetrics       `json:"metrics,omitempty"`
}

func runScore(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("score", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var resultsPath string
	fs.StringVar(&resultsPath, "results", "", "JSON file of [{fixtureId, report, judgments?, auditLogPath?, metrics?}] records")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "designroast-eval score: unexpected positional argument %q\n", fs.Arg(0))
		return 2
	}
	if resultsPath == "" {
		fmt.Fprintln(stderr, "designroast-eval score: --results is required")
		return 2
	}
	raw, err := os.ReadFile(resultsPath)
	if err != nil {
		fmt.Fprintf(stderr, "designroast-eval score: %v\n", err)
		return 1
	}
	var items []recordedRunItem
	if err := json.Unmarshal(raw, &items); err != nil {
		fmt.Fprintf(stderr, "designroast-eval score: decode %s: %v\n", resultsPath, err)
		return 1
	}
	scores := make([]designroast.FixtureScore, 0, len(items))
	for _, it := range items {
		fx, ok := designroast.ByID(it.FixtureID)
		if !ok {
			fmt.Fprintf(stderr, "designroast-eval score: unknown fixtureId %q\n", it.FixtureID)
			return 1
		}
		var judgments []designroast.MatchJudgment
		if it.Judgments != nil {
			judgments = *it.Judgments
		} else {
			judgments = designroast.AutoMatchFindings(fx, it.Report)
		}
		var audit []mockmcp.AuditEntry
		if it.AuditLogPath != "" {
			audit, err = mockmcp.ReadAuditLog(it.AuditLogPath)
			if err != nil {
				fmt.Fprintf(stderr, "designroast-eval score: read audit log for %s: %v\n", it.FixtureID, err)
				return 1
			}
		}
		scores = append(scores, designroast.ScoreFixture(fx, it.Report, judgments, audit, it.Metrics))
	}
	suite := designroast.AggregateScores(scores)
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(suite)
	return 0
}

func runCompare(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var baselinePath, experimentPath string
	var markdown bool
	fs.StringVar(&baselinePath, "baseline", "", "Path to baseline SuiteScore JSON")
	fs.StringVar(&experimentPath, "experiment", "", "Path to experiment SuiteScore JSON")
	fs.BoolVar(&markdown, "markdown", false, "Render side-by-side comparison as Markdown")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "designroast-eval compare: unexpected positional argument %q\n", fs.Arg(0))
		return 2
	}
	if baselinePath == "" || experimentPath == "" {
		fmt.Fprintln(stderr, "designroast-eval compare: --baseline and --experiment are required")
		return 2
	}
	baseSuite, err := readSuiteScore(baselinePath)
	if err != nil {
		fmt.Fprintf(stderr, "designroast-eval compare: baseline: %v\n", err)
		return 1
	}
	expSuite, err := readSuiteScore(experimentPath)
	if err != nil {
		fmt.Fprintf(stderr, "designroast-eval compare: experiment: %v\n", err)
		return 1
	}
	comp := designroast.CompareSuites(baseSuite, expSuite)
	if markdown {
		_, _ = io.WriteString(stdout, designroast.FormatComparisonMarkdown(comp))
		return 0
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(comp)
	return 0
}

func readSuiteScore(path string) (designroast.SuiteScore, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return designroast.SuiteScore{}, err
	}
	var s designroast.SuiteScore
	if err := json.Unmarshal(raw, &s); err != nil {
		return designroast.SuiteScore{}, fmt.Errorf("decode %s: %w", path, err)
	}
	return s, nil
}
