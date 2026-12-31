package main

import (
	"slices"
	"strings"
)

// runDefaults is args with this workflow's one default for `run` placed ahead
// of the caller's own flags, which the engine parses after it:
// --subscription-only, so that a headless child is billed to the login the
// person already has, never to a metered key in the environment. The caller
// turns it off with --subscription-only=false. Any other command, and a call
// for help, is returned as given.
func runDefaults(args []string) []string {
	if len(args) == 0 || args[0] != "run" || slices.ContainsFunc(args, func(a string) bool {
		return a == "-h" || a == "-help" || a == "--help" // anywhere, as the engine reads it
	}) {
		return args
	}
	// After the entry when one is named first (`run <entry> --flag ...`).
	at := 1
	if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		at = 2
	}
	return slices.Insert(slices.Clone(args), at, "--subscription-only")
}
