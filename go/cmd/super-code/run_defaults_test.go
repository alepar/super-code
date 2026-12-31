package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alepar/super/harness"
	"github.com/alepar/super/wf"
)

// herdrVars are the variables herdr-threads reads about the process it is in.
var herdrVars = []string{"HERDR_PANE_ID", "HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", "HERDR_THREADS_SEAT_NAME",
	"HERDR_THREADS_CONTINUITY_KEY", "HERDR_THREADS_CHILD", "HERDR_THREADS_CHILD_LABEL"}

// rdStart starts a run of a definition with one codex-family agent through the
// binary's own entry point, with env as the coordinator's herdr variables and a
// stand-in codex on PATH that answers every command with success and, as a
// child, leaves the placement variables it was started with in the file rdStart
// names last.
func rdStart(t *testing.T, env map[string]string, more ...string) (cfg wf.MainConfig, state string, run wf.RunID, childEnv string) {
	t.Helper()
	type (
		Ask struct{}
		End struct{}
		Out struct{ OK bool }
	)
	d := wf.New("rd")
	ask := wf.NewAgent[Ask, Out](d).Dispatch(wf.OnFamily("codex"))
	end := wf.NewTerminal[End](d, wf.Success)
	d.OnFailure(wf.Blocked, end)
	ask.Spec(wf.PromptText("Say ok."), wf.Retry[Ask](wf.Const(1), ask.To(end, "gave up")))
	done := ask.To(end, "asked")
	ask.Route(func(Out, wf.Ctx) wf.Edge[Ask] { return done }, done)

	bin := t.TempDir()
	childEnv = filepath.Join(bin, "child-env")
	// The stand-in finds the file beside itself and writes only those of the
	// placement variables that are set, never the rest of what it inherited.
	var script strings.Builder
	script.WriteString("#!/bin/sh\n[ \"$1\" = exec ] || exit 0\nout=$(dirname \"$0\")/child-env\n{\n")
	for _, name := range append(slices.Clone(herdrVars), harness.ParentVar, harness.HandleVar) {
		fmt.Fprintf(&script, "[ \"${%[1]s+x}\" ] && echo \"%[1]s=$%[1]s\"\n", name)
	}
	script.WriteString(":\n} > \"$out.part\" && mv -f \"$out.part\" \"$out\"\n")
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// A coordinator session of the harness the run names: the engine checks
	// the child's harness when that session first asks for work.
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "rd-coordinator")
	for _, k := range herdrVars {
		if t.Setenv(k, env[k]); env[k] == "" {
			os.Unsetenv(k) // t.Setenv restores it
		}
	}
	state, ws := filepath.Join(t.TempDir(), "state"), t.TempDir()
	cfg = wf.MainConfig{Defs: []wf.Registration{{Def: d}}, Binary: "super", DefaultStateDir: state}
	var out, er bytes.Buffer
	args := append([]string{"run", "rd", "--run-id", "r1", "--workspace", ws, "--harness", "claude"}, more...)
	if code := cli(cfg, args, &out, &er); code != 0 {
		t.Fatalf("%v exited %d: %s", args, code, er.String())
	}
	return cfg, state, wf.RunID(strings.TrimSpace(out.String())), childEnv
}

// rdRun starts such a run and returns what it recorded once its coordinator
// asked for work: its headless configuration and its journal as text.
func rdRun(t *testing.T, env map[string]string, more ...string) (*wf.HeadlessConfig, string) {
	t.Helper()
	cfg, state, run, _ := rdStart(t, env, more...)
	// The first next checks the child's harness before offering the unit.
	var next, nextErr bytes.Buffer
	if code := cli(cfg, []string{"wf", "next", "--run-id", string(run), "--timeout", "2s"}, &next, &nextErr); code != 0 {
		t.Fatalf("wf next exited %d: %s%s", code, next.String(), nextErr.String())
	}
	recs, err := wf.ReadJournal(state, run)
	if err != nil || len(recs) == 0 {
		t.Fatalf("reading the journal of %s: %v", run, err)
	}
	var started wf.RunStartedData
	if err := json.Unmarshal(recs[0].Data, &started); err != nil {
		t.Fatal(err)
	}
	var text bytes.Buffer
	for _, r := range recs {
		text.Write(r.Data)
		text.WriteByte('\n')
	}
	return started.Headless, text.String()
}

// super run keeps headless children on a subscription login unless told
// otherwise, and the refusal a run then meets names the way out that works
// under this binary: --subscription-only=false, which is honoured. A value
// of another flag that merely looks like the flag turns nothing off.
func TestRunIsSubscriptionOnlyUntilToldOtherwise(t *testing.T) {
	cfg, journal := rdRun(t, nil)
	if cfg == nil || !cfg.SubscriptionOnly {
		t.Fatalf("the run is not subscription-only by default: %+v", cfg)
	}
	// The stand-in codex proves no kind of login, so the child is refused.
	if !strings.Contains(journal, `"Available":false`) || !strings.Contains(journal, "--subscription-only=false") || strings.Contains(journal, "without --subscription-only") {
		t.Errorf("the refusal does not name --subscription-only=false as the way out:\n%s", journal)
	}
	if cfg, journal := rdRun(t, nil, "--subscription-only=false"); (cfg != nil && cfg.SubscriptionOnly) || strings.Contains(journal, `"Available":false`) {
		t.Errorf("--subscription-only=false was not honoured: %+v\n%s", cfg, journal)
	}
	// An assets directory whose name is the flag's spelling is a directory.
	t.Chdir(t.TempDir())
	if err := os.Mkdir("--subscription-only=false", 0o755); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := rdRun(t, nil, "--assets", "--subscription-only=false"); cfg == nil || !cfg.SubscriptionOnly {
		t.Errorf("the value of another flag turned the default off: %+v", cfg)
	}
}

// rdSpawn starts the child of a run rdStart began and returns the placement
// variables it was started with and the handle the journal records for it.
func rdSpawn(t *testing.T, cfg wf.MainConfig, state string, run wf.RunID, envFile string) (got map[string]string, handle string) {
	t.Helper()
	var next, er bytes.Buffer
	if code := cli(cfg, []string{"wf", "next", "1", "--json", "--run-id", string(run)}, &next, &er); code != 0 {
		t.Fatalf("wf next exited %d: %s%s", code, next.String(), er.String())
	}
	var ins []wf.Instruction
	if err := json.Unmarshal(next.Bytes(), &ins); err != nil || len(ins) != 1 || ins[0].Claim == "" {
		t.Fatalf("wf next offered no claimed unit: %v\n%s", err, next.String())
	}
	var out bytes.Buffer
	if code := cli(cfg, []string{"wf", "spawn", "--run-id", string(run), "--claim", ins[0].Claim}, &out, &er); code != 0 {
		t.Fatalf("wf spawn exited %d: %s%s", code, out.String(), er.String())
	}
	var raw []byte
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		var err error
		if raw, err = os.ReadFile(envFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the child never started: %v", err)
		}
	}
	got = map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			got[k] = v
		}
	}
	recs, err := wf.ReadJournal(state, run)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		var started wf.HeadlessStartedData
		if json.Unmarshal(r.Data, &started) == nil && started.Handle != "" {
			handle = started.Handle
		}
	}
	return got, handle
}

// Placing a child is the caller's: run adds nothing of its own, so a child
// starts with the coordinator's herdr variables as they are, the parent and
// handle the engine exports, by which herdr-threads places it, and whatever the
// caller's flags or profile change. HERDR_THREADS_CHILD=0 sets that one
// variable and no more. A caller who wants a seat per child names the seat
// variable as the handle variable: it then carries the exported handle, which
// is how herdr-threads tells a child's own seat from an inherited one.
func TestRunLeavesChildPlacementToTheCaller(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the stand-in codex is a shell script and the supervisor reads /proc")
	}
	coordinator := map[string]string{}
	for _, k := range herdrVars {
		coordinator[k] = "coordinator-" + strings.ToLower(k)
	}
	// <handle> stands for the handle the journal records.
	// The case names are part of the state path, which takes no comma.
	optOut := map[string]string{"HERDR_THREADS_CHILD": "0"}
	ownSeat := map[string]string{"HERDR_THREADS_SEAT_NAME": "<handle>"}
	for name, c := range map[string]struct {
		profile string
		flags   []string
		changed map[string]string
	}{
		"nothing asked":       {"", nil, nil},
		"opt-out by flag":     {"", []string{"--child-env-set", "HERDR_THREADS_CHILD=0"}, optOut},
		"opt-out by profile":  {`env_set = { HERDR_THREADS_CHILD = "0" }`, nil, optOut},
		"own seat by flags":   {"", []string{"--child-handle-env", "HERDR_THREADS_SEAT_NAME"}, ownSeat},
		"own seat by profile": {`handle_env = "HERDR_THREADS_SEAT_NAME"`, nil, ownSeat},
	} {
		t.Run(name, func(t *testing.T) {
			flags := append([]string{"--subscription-only=false"}, c.flags...)
			if c.profile != "" {
				file := filepath.Join(t.TempDir(), "profiles.toml")
				if err := os.WriteFile(file, []byte("default = \"x\"\n[profiles.x.headless]\n"+c.profile+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				flags = append(flags, "--profile-file", file)
			}
			cfg, state, run, envFile := rdStart(t, coordinator, flags...)
			got, handle := rdSpawn(t, cfg, state, run, envFile)
			if handle == "" {
				t.Fatal("the journal records no handle")
			}
			want := maps.Clone(coordinator)
			want[harness.ParentVar], want[harness.HandleVar] = "claude:rd-coordinator", handle
			for k, v := range c.changed {
				want[k] = strings.ReplaceAll(v, "<handle>", handle)
			}
			if !maps.Equal(got, want) {
				t.Errorf("the child was started with %v, want %v", got, want)
			}
		})
	}
}

// Only a run that starts is given the default, after its entry.
func TestRunDefaults(t *testing.T) {
	for name, c := range map[string]struct{ args, want []string }{
		"entry":           {[]string{"run", "supercode", "--param", "goal=x"}, []string{"run", "supercode", "--subscription-only", "--param", "goal=x"}},
		"no entry":        {[]string{"run", "--param", "goal=x"}, []string{"run", "--subscription-only", "--param", "goal=x"}},
		"another command": {[]string{"wf", "next"}, []string{"wf", "next"}},
		"nothing":         {nil, nil},
		"help":            {[]string{"run", "supercode", "--help"}, []string{"run", "supercode", "--help"}},
		"help, last":      {[]string{"run", "supercode", "--param", "goal=x", "-h"}, []string{"run", "supercode", "--param", "goal=x", "-h"}},
		"help, no entry":  {[]string{"run", "-help"}, []string{"run", "-help"}},
	} {
		if got := runDefaults(c.args); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
