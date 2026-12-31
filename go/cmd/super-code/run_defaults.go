package main

import (
	"cmp"
	"context"
	"encoding/json"
	"iter"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alepar/super/harness"
	"github.com/alepar/super/wf"
)

// The herdr-threads names: the variable a process is seated by, and the
// identities of the coordinator's own pane and terminal. A child keeps them
// only where herdr-threads can tell it from the coordinator
// (messagingCapability); otherwise it would speak from the coordinator's seat.
const (
	seatNameVar       = "HERDR_THREADS_SEAT_NAME"
	paneVar           = "HERDR_PANE_ID"
	terminalVar       = "HC_TERMINAL_ID"
	terminalSocketVar = "HC_TERMINAL_SOCKET"
	// continuityVar carries the coordinator's seat across its own session
	// changes; presented by a child it would claim that seat.
	continuityVar = "HERDR_THREADS_CONTINUITY_KEY"
	// childVar=1 marks a process as a child of the seat it sits in, for the
	// seats where herdr-threads does not see that itself (needsMark).
	// childLabelVar is the name a child is shown by, marked or not.
	childVar      = "HERDR_THREADS_CHILD"
	childLabelVar = "HERDR_THREADS_CHILD_LABEL"
)

// messagingCapability is what a herdr-threads that enrolls a second process in
// a seat as its child, and honors childVar, advertises.
const messagingCapability = "session.messaging_v1"

// runDefaults is args with this workflow's defaults for `run` placed ahead
// of the caller's own flags, which the engine parses after them:
//
//   - --subscription-only: a headless child is billed to the login the
//     person already has, never to a metered key in the environment. The
//     caller turns it off with --subscription-only=false.
//   - under herdr-threads (env names a pane, a terminal or a seat), where
//     its daemon and the engine both support it: each headless child stays in
//     the coordinator's pane, terminal or named seat, labelled by the handle
//     the engine mints and shows in status. The coordinator's continuity key
//     and own label are dropped. herdr-threads enrolls it there as a child by
//     itself, except where needsMark says to mark it with childVar=1.
//   - under herdr-threads where either does not (for example a version before
//     v6.0.0, which is unsupported, or a daemon that is absent or mismatched):
//     each headless child loses the coordinator's pane, terminal, named seat
//     and continuity key, so it cannot speak as the coordinator, and gets no
//     seat in their place (the sockets it reaches herdr by are kept).
//   - under herdr-threads, for a caller who places children another way: the
//     same identities are dropped, beside any drops of the caller's, and each
//     headless child gets a seat of its own, named by its handle. The caller's
//     own handle variable, by --child-handle-env or by profile, replaces that
//     one. (The engine sets the handle after it scrubs, so the default handle
//     still arrives.)
//
// A flag of the caller's comes later and is the one in force. The caller's
// flags, and the profile the run resolves (cfg names the files and holds the
// built-ins it is looked up in), are read only for how they place children
// (callerPlacement): one who sets childVar=1 itself gets no second setting of
// it, which the engine would refuse. Any other command, and a call for help, is
// returned as given.
func runDefaults(args []string, env func(string) string, cfg wf.MainConfig) []string {
	if len(args) == 0 || args[0] != "run" || slices.ContainsFunc(args, func(a string) bool {
		return a == "-h" || a == "-help" || a == "--help" // anywhere, as the engine reads it
	}) {
		return args
	}
	add := []string{"--subscription-only"}
	if env(paneVar) != "" || env(terminalVar) != "" || env(seatNameVar) != "" {
		profile := profileHeadless(args, env, cfg)
		own, marked := callerPlacement(args, profile)
		dropSeat := []string{"--child-env-drop", paneVar, "--child-env-drop", terminalVar, "--child-env-drop", seatNameVar, "--child-env-drop", continuityVar}
		switch {
		case own:
			if profile.HandleEnv == "" { // a flag of ours would override it
				add = append(add, "--child-handle-env", seatNameVar)
			}
			add = append(add, dropSeat...)
		// herdr-threads is asked last: it is the one check that starts a process.
		case engineSetsChildEnv() && herdrSeatsChildren():
			if !marked && needsMark(args, env) {
				add = append(add, "--child-env-set", childVar+"=1")
			}
			add = append(add, "--child-handle-env", childLabelVar, "--child-env-drop", childLabelVar, "--child-env-drop", continuityVar)
		default:
			add = append(add, dropSeat...)
		}
	}
	// After the entry when one is named first (`run <entry> --flag ...`).
	at := 1
	if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
		at = 2
	}
	return append(append(slices.Clone(args[:at]), add...), args[at:]...)
}

// needsMark is true where herdr-threads cannot tell a detached child from a
// new top-level agent by itself, so the child must carry childVar=1:
//
//   - a named seat, where an unmarked second process is refused as
//     seat_name_in_use;
//   - a Hermes coordinator, whose one process spans seats, so an unrelated
//     process in its pane is enrolled as top-level. Interim: read from
//     herdr-threads' source, pending evidence from a live run.
//
// In any other pane or terminal it sees the coordinator is alive and enrolls
// the child under it; a childVar the coordinator inherited is left as it is.
func needsMark(args []string, env func(string) string) bool {
	if env(seatNameVar) != "" {
		return true
	}
	// The coordinator's harness as the engine finds it, --harness or the
	// environment. Either one naming Hermes is enough: --harness generic is
	// accepted inside a Hermes session.
	const hermes = "hermes"
	if harness.Detect(env) == hermes {
		return true
	}
	for name, v := range callerFlags(args) {
		if name == "harness" && harness.Canonical(v) == hermes {
			return true
		}
	}
	return false
}

// callerPlacement reads how the caller places children: their profile's
// headless settings with their own flags over them, merged as the engine
// merges them (the last handle variable and childVar are in force, drops add
// up). own is true when they ask for anything but a child in the
// coordinator's seat: another handle variable than childLabelVar, a childVar
// other than 1, a label of their own, or a drop of a variable such a child may
// need. marked is true when they set childVar.
func callerPlacement(args []string, profile wf.HeadlessConfig) (own, marked bool) {
	handle, drops := cmp.Or(profile.HandleEnv, childLabelVar), slices.Clone(profile.EnvDrop)
	mark, marked := profile.EnvSet[childVar]
	_, labelled := profile.EnvSet[childLabelVar]
	for name, v := range callerFlags(args) {
		switch name {
		case "child-handle-env":
			handle = v
		case "child-env-set":
			switch k, val, _ := strings.Cut(v, "="); k {
			case childVar:
				mark, marked = val, true
			case childLabelVar:
				labelled = true
			}
		case "child-env-drop":
			drops = append(drops, v)
		}
	}
	dropped := slices.ContainsFunc(drops, func(v string) bool {
		prefix, wild := strings.CutSuffix(v, "*")
		return slices.ContainsFunc([]string{paneVar, terminalVar, terminalSocketVar, seatNameVar, childVar}, func(k string) bool {
			return k == v || wild && strings.HasPrefix(k, prefix)
		})
	})
	return handle != childLabelVar || marked && mark != "1" || labelled || dropped, marked
}

// profileHeadless is the headless settings of the profile the engine will
// resolve for this run, zero when there is none. A profile that does not
// resolve is left for the engine to report.
func profileHeadless(args []string, env func(string) string, cfg wf.MainConfig) wf.HeadlessConfig {
	var name, file, workspace string
	for flag, v := range callerFlags(args) {
		switch flag {
		case "profile":
			name = v
		case "profile-file":
			file = v
		case "workspace":
			workspace = v
		case "no-profile":
			if off, err := strconv.ParseBool(cmp.Or(v, "true")); err == nil && off {
				return wf.HeadlessConfig{}
			}
		}
	}
	if len(args) < 2 {
		return wf.HeadlessConfig{}
	}
	p, err := wf.ResolveProfile(name, args[1], wf.ProfileLookupOptions{
		ProfileFile: file, UserProfilePath: cfg.UserProfilePath,
		Workspace: cmp.Or(workspace, "."), RepoProfilePath: cfg.RepoProfilePath, Env: env,
		BuiltinProfiles: cfg.BuiltinProfiles, BuiltinProfilesOrigin: cmp.Or(cfg.BuiltinProfilesOrigin, cfg.Binary),
	})
	if err != nil || p == nil || p.Headless == nil {
		return wf.HeadlessConfig{}
	}
	return *p.Headless
}

// callerFlags yields the name and value of each flag in run's args ("" for a
// flag given none). A flag's value is skipped, never read as a flag.
func callerFlags(args []string) iter.Seq2[string, string] {
	return func(yield func(name, value string) bool) {
		for i := 1; i < len(args); i++ {
			if !strings.HasPrefix(args[i], "-") {
				continue
			}
			name, v, ok := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
			if _, takes := runFlag(name); !ok && (takes || strings.HasPrefix(name, "child-")) && i+1 < len(args) {
				i++
				v = args[i]
			}
			if !yield(name, v) {
				return
			}
		}
	}
}

// runFlag looks --name up in the engine's own table of run's flags: whether
// it is there, and whether it takes a value.
func runFlag(name string) (known, takesValue bool) {
	for _, c := range wf.Subcommands {
		if c.Name != "run" {
			continue
		}
		for _, f := range c.Flags {
			if n, _, value := strings.Cut(f, " "); n == "--"+name {
				return true, value
			}
		}
	}
	return false, false
}

// engineSetsChildEnv is true when the engine's run takes --child-env-set (a
// variable for tests).
var engineSetsChildEnv = func() bool {
	known, _ := runFlag("child-env-set")
	return known
}

// herdrSeatsChildren is true when the local herdr-threads daemon advertises
// messagingCapability (a variable for tests).
var herdrSeatsChildren = func() bool { return herdrAdvertises(messagingCapability, 10*time.Second) }

// herdrAdvertises reads /doctor/daemon/capabilities of `herdr-threads doctor
// --json`, an array of strings. No CLI, no answer within the timeout, a
// failure or any other shape is a capability not advertised.
func herdrAdvertises(capability string, timeout time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "herdr-threads", "doctor", "--json")
	cmd.WaitDelay = time.Second // a grandchild may hold the pipe open
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	var report struct {
		Doctor struct {
			Daemon struct {
				Capabilities []string `json:"capabilities"`
			} `json:"daemon"`
		} `json:"doctor"`
	}
	return json.Unmarshal(out, &report) == nil && slices.Contains(report.Doctor.Daemon.Capabilities, capability)
}
