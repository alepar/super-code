package main

import (
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/wf"
)

// cli runs the engine CLI over args with the binary's notes: on `run`, the
// engine's `previous run <id> ended: <cause>; continuing as <new id>` line
// gains ` from <phase>` (successorNote); a text next on an ended run is
// followed by the delivered handback's path and its records: and report:
// lines (endedNote).
func cli(cfg wf.MainConfig, args []string, stdout, stderr io.Writer) int {
	cfg.SuccessorNote, cfg.EndedNote = successorNote, endedNote
	// The workspace first: runDefaults reads the profile found there.
	return wf.CLI(cfg, runDefaults(topLevelWorkspace(args, "."), os.Getenv, cfg.RepoProfilePath), stdout, stderr)
}

// successorNote is the engine's SuccessorNote: "from <phase>" for the phase a
// successor of def enters at, "" when it cannot be told.
func successorNote(def, records string) string {
	if ph := superauto.SuccessorPhaseIn(def, records); ph != "" {
		return "from " + ph
	}
	return ""
}

// topLevelWorkspace is args with run's workspace defaulted to the top level
// of the git worktree holding dir (sw-tagk): a run started from a
// subdirectory then runs on its whole worktree, which is what git names its
// paths from. An explicit --workspace is kept as given (the
// workspace-top-level preflight refuses one that is not a top level), and
// so is a dir outside any git worktree.
func topLevelWorkspace(args []string, dir string) []string {
	if len(args) == 0 || args[0] != "run" || slices.ContainsFunc(args, func(a string) bool {
		return a == "--workspace" || strings.HasPrefix(a, "--workspace=")
	}) {
		return args
	}
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel")
	out, err := cmd.Output()
	top := strings.TrimSpace(string(out))
	if err != nil || top == "" {
		return args
	}
	// After the entry when one is named first (`run <entry> --flag ...`).
	at := 1
	if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		at = 2
	}
	return append(append(slices.Clone(args[:at]), "--workspace", top), args[at:]...)
}
