// Command orient-eval prepares opaque pre-design orientation evaluation
// workspaces alongside external mockmcp configurations and scores recorded
// baseline or experiment runs against ground-truth fixtures.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/alepar/super-code/go/evals/orient"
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
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "orient-eval: unknown subcommand %q\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  orient-eval prepare --out <dir> [--arm baseline|experiment] [--mcp-bin <path>] [--fixtures <comma-ids>]")
	fmt.Fprintln(w, "  orient-eval score --results <path>")
}

func runPrepare(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("prepare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var outDir, arm, mcpBin, fixturesCSV string
	fs.StringVar(&outDir, "out", "", "Output root directory for workspaces, mcp-fixtures, mcp-configs, mcp-audit, goals, and manifest.json")
	fs.StringVar(&arm, "arm", "baseline", "Evaluation arm: baseline or experiment")
	fs.StringVar(&mcpBin, "mcp-bin", "", "Optional path to mockmcp binary for generated mcp-config JSON files")
	fs.StringVar(&fixturesCSV, "fixtures", "", "Optional comma-separated subset of fixture IDs (e.g. O1,O2,O4)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "orient-eval prepare: unexpected positional argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(outDir) == "" {
		fmt.Fprintln(stderr, "orient-eval prepare: --out is required")
		return 2
	}

	var fixtureIDs []string
	if strings.TrimSpace(fixturesCSV) != "" {
		for _, part := range strings.Split(fixturesCSV, ",") {
			if id := strings.TrimSpace(part); id != "" {
				fixtureIDs = append(fixtureIDs, id)
			}
		}
		if len(fixtureIDs) == 0 {
			fmt.Fprintln(stderr, "orient-eval prepare: --fixtures contained no valid IDs")
			return 2
		}
	}

	manifest, err := orient.PrepareSuite(orient.PrepareOptions{
		OutDir:     outDir,
		Arm:        arm,
		MCPBinary:  mcpBin,
		FixtureIDs: fixtureIDs,
	})
	if err != nil {
		fmt.Fprintf(stderr, "orient-eval prepare: %v\n", err)
		return 1
	}

	summary := struct {
		Arm          string `json:"arm"`
		MCPBinary    string `json:"mcpBinary"`
		ManifestPath string `json:"manifestPath"`
		Workspaces   int    `json:"workspaces"`
	}{
		Arm:          manifest.Arm,
		MCPBinary:    manifest.MCPBinary,
		ManifestPath: manifest.ManifestPath,
		Workspaces:   len(manifest.Entries),
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(summary)
	return 0
}

func runScore(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("score", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var resultsPath string
	fs.StringVar(&resultsPath, "results", "", "JSON file of [OrientRunRecord] (or {\"records\": [...]}) results")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "orient-eval score: unexpected positional argument %q\n", fs.Arg(0))
		return 2
	}
	if strings.TrimSpace(resultsPath) == "" {
		fmt.Fprintln(stderr, "orient-eval score: --results is required")
		return 2
	}

	raw, err := os.ReadFile(resultsPath)
	if err != nil {
		fmt.Fprintf(stderr, "orient-eval score: %v\n", err)
		return 1
	}
	records, err := decodeRunRecords(raw)
	if err != nil {
		fmt.Fprintf(stderr, "orient-eval score: decode %s: %v\n", resultsPath, err)
		return 1
	}

	scores := make([]orient.FixtureScore, 0, len(records))
	for _, rec := range records {
		fx, ok := orient.ByID(rec.FixtureID)
		if !ok {
			fmt.Fprintf(stderr, "orient-eval score: unknown fixtureId %q\n", rec.FixtureID)
			return 1
		}
		scores = append(scores, orient.ScoreFixture(fx, rec))
	}

	suite := orient.AggregateScores(scores)
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(suite)
	return 0
}

func decodeRunRecords(raw []byte) ([]orient.OrientRunRecord, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("empty results JSON")
	}
	if trimmed[0] == '{' {
		var wrapper struct {
			Records []orient.OrientRunRecord `json:"records"`
		}
		if err := json.Unmarshal(trimmed, &wrapper); err != nil {
			return nil, err
		}
		if wrapper.Records == nil {
			return nil, fmt.Errorf("JSON object missing \"records\" array")
		}
		return wrapper.Records, nil
	}
	var records []orient.OrientRunRecord
	if err := json.Unmarshal(trimmed, &records); err != nil {
		return nil, err
	}
	return records, nil
}
