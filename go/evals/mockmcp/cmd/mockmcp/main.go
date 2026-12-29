// Command mockmcp runs a deterministic stdio MCP fixture server for offline and
// live agent evaluations.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/alepar/super-code/go/evals/mockmcp"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("mockmcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var fixturePath, auditLogPath, failMode string
	fs.StringVar(&fixturePath, "fixture", "", "Path to JSON fixture file (required)")
	fs.StringVar(&auditLogPath, "audit-log", "", "Optional path to append JSONL audit entries")
	fs.StringVar(&failMode, "fail-mode", "", `Optional failure mode override: "", "error", or "exit"`)

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "mockmcp: unexpected positional argument %q\n", fs.Arg(0))
		return 2
	}
	if fixturePath == "" {
		fmt.Fprintln(os.Stderr, "mockmcp: --fixture is required")
		return 2
	}
	switch failMode {
	case "", "error", "exit":
	default:
		fmt.Fprintf(os.Stderr, "mockmcp: invalid --fail-mode %q (want \"\", \"error\", or \"exit\")\n", failMode)
		return 2
	}

	if failMode == "exit" {
		fmt.Fprintln(os.Stderr, "mockmcp: simulated immediate exit (--fail-mode=exit)")
		return 1
	}

	fx, err := mockmcp.LoadFixture(fixturePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}

	if mockmcp.EffectiveFailMode(fx, failMode) == "exit" {
		fmt.Fprintln(os.Stderr, "mockmcp: simulated immediate exit (fixture failMode=exit)")
		return 1
	}

	if err := mockmcp.ServeStdio(fx, failMode, auditLogPath, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	return 0
}
