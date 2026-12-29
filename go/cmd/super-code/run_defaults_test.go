package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alepar/super/wf"
)

// stateDirVar is one of the variables a child reaches herdr-threads by.
const stateDirVar = "HERDR_THREADS_STATE_DIR"

// writeHerdrThreads puts a stand-in herdr-threads in dir that runs body for
// `doctor --json` and fails for any other command.
func writeHerdrThreads(t *testing.T, dir, body string) {
	t.Helper()
	script := "#!/bin/sh\n[ \"$*\" = 'doctor --json' ] || exit 64\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "herdr-threads"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// The doctor answers of the released herdr-threads, which lists no
// capabilities, and of one that enrolls children.
const (
	doctorReleased  = `echo '{"doctor":{"daemon":{"software_version":"5.0.0"}}}'`
	doctorMessaging = `echo '{"doctor":{"daemon":{"capabilities":["session.messaging_v1"]}}}'`
)

// rdStart is rdStartWith the released herdr-threads.
func rdStart(t *testing.T, env map[string]string, more ...string) (cfg wf.MainConfig, state string, run wf.RunID, childEnv string) {
	t.Helper()
	return rdStartWith(t, doctorReleased, env, more...)
}

// rdStartWith starts a run of a definition with one codex-family agent
// through the binary's own entry point, with a stand-in herdr-threads whose
// doctor runs doctor and a stand-in codex on PATH that answers every command
// with success and, as a child, leaves the herdr variables it was started
// with in the file rdStartWith names last.
func rdStartWith(t *testing.T, doctor string, env map[string]string, more ...string) (cfg wf.MainConfig, state string, run wf.RunID, childEnv string) {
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
	// The stand-in finds the file beside itself and writes only the herdr
	// variables that are set, never the rest of what it inherited.
	var script strings.Builder
	script.WriteString("#!/bin/sh\n[ \"$1\" = exec ] || exit 0\nout=$(dirname \"$0\")/child-env\n{\n")
	for _, name := range []string{paneVar, terminalVar, terminalSocketVar, seatNameVar, continuityVar, childVar, childLabelVar, stateDirVar} {
		fmt.Fprintf(&script, "[ \"${%[1]s+x}\" ] && echo \"%[1]s=$%[1]s\"\n", name)
	}
	script.WriteString(":\n} > \"$out.part\" && mv -f \"$out.part\" \"$out\"\n")
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	writeHerdrThreads(t, bin, doctor)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// A coordinator session of the harness the run names: the engine checks
	// the child's harness when that session first asks for work.
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "rd-coordinator")
	for _, k := range []string{paneVar, terminalVar, seatNameVar, continuityVar, childVar} {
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

// Under herdr-threads every headless child gets a seat variable and loses
// the coordinator's pane and terminal identity: by default, when the caller
// names the same variable itself, and when it names another, with the
// caller's own drops kept. Outside herdr nothing of the kind is added.
func TestRunSeatsChildrenUnderHerdr(t *testing.T) {
	herdr := map[string]string{paneVar: "p1"}
	for name, c := range map[string]struct {
		env    map[string]string
		more   []string
		handle string
		drops  []string
	}{
		"default":                         {herdr, nil, seatNameVar, []string{paneVar, terminalVar, seatNameVar, continuityVar}},
		"a terminal alone":                {map[string]string{terminalVar: "t1"}, nil, seatNameVar, []string{paneVar, terminalVar, seatNameVar, continuityVar}},
		"same variable":                   {herdr, []string{"--child-handle-env=" + seatNameVar}, seatNameVar, []string{paneVar, terminalVar, seatNameVar, continuityVar}},
		"another variable":                {herdr, []string{"--child-handle-env", "MY_SEAT", "--child-env-drop", "EXTRA"}, "MY_SEAT", []string{paneVar, terminalVar, seatNameVar, continuityVar, "EXTRA"}},
		"a named coordinator, own handle": {map[string]string{seatNameVar: "coordinator"}, []string{"--child-handle-env", "MY_SEAT"}, "MY_SEAT", []string{paneVar, terminalVar, seatNameVar, continuityVar}},
		"outside herdr":                   {nil, nil, "", nil},
		"outside, own drops":              {nil, []string{"--child-env-drop", "EXTRA"}, "", []string{"EXTRA"}},
	} {
		cfg, _ := rdRun(t, c.env, append([]string{"--subscription-only=false"}, c.more...)...)
		if cfg == nil {
			cfg = &wf.HeadlessConfig{}
		}
		if cfg.HandleEnv != c.handle || !slices.Equal(cfg.EnvDrop, c.drops) {
			t.Errorf("%s: handle variable %q and drops %q, want %q and %q", name, cfg.HandleEnv, cfg.EnvDrop, c.handle, c.drops)
		}
	}
}

// The environment a child is actually started with, under a coordinator
// that herdr-threads knows by pane, terminal, name and continuity key: a
// seat name of the child's own, the one the journal records for it, and
// none of the coordinator's four identities. What a child needs to reach
// herdr-threads is left alone.
func TestHerdrChildEnvironment(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the stand-in codex is a shell script and the supervisor reads /proc")
	}
	t.Setenv(stateDirVar, "/rd/state")
	cfg, state, run, envFile := rdStart(t, map[string]string{paneVar: "p1", terminalVar: "t1", seatNameVar: "coordinator", continuityVar: "k1"}, "--subscription-only=false")
	got, handle := rdSpawn(t, cfg, state, run, envFile)
	if handle == "" || handle == "coordinator" || got[seatNameVar] != handle {
		t.Errorf("the child's seat name is %q, the journal's handle %q", got[seatNameVar], handle)
	}
	for _, gone := range []string{paneVar, terminalVar, continuityVar} {
		if v, ok := got[gone]; ok {
			t.Errorf("the child kept the coordinator's %s=%s", gone, v)
		}
	}
	if got[stateDirVar] != "/rd/state" {
		t.Errorf("the child lost %s: %q", stateDirVar, got[stateDirVar])
	}
}

// rdSpawn starts the child of a run rdStart began and returns the herdr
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

// The in-seat placement through the real engine: the child is started in the
// coordinator's own pane, terminal and seat, with a label of its own and
// neither the coordinator's label nor its continuity key, marked as a child
// in a named seat and unmarked in an ordinary pane or terminal; and the run
// records that placement. A herdr-threads without the capability, and a caller
// who opts out, get a named seat from the same engine.
func TestHerdrChildStaysInSeat(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the stand-in codex is a shell script and the supervisor reads /proc")
	}
	if !engineSetsChildEnv() {
		t.Skip("this engine's run has no --child-env-set")
	}
	const (
		seatDrops  = `"EnvDrop":["HERDR_THREADS_CHILD_LABEL","HERDR_THREADS_CONTINUITY_KEY"]`
		namedDrops = `"EnvDrop":["HERDR_PANE_ID","HC_TERMINAL_ID","HERDR_THREADS_SEAT_NAME","HERDR_THREADS_CONTINUITY_KEY"]`
		label      = `"HandleEnv":"HERDR_THREADS_CHILD_LABEL"`
		seatName   = `"HandleEnv":"HERDR_THREADS_SEAT_NAME"`
	)
	pane := map[string]string{paneVar: "p1", terminalVar: "t1"}
	seat := map[string]string{paneVar: "p1", terminalVar: "t1", seatNameVar: "coordinator"}
	terminal := map[string]string{terminalVar: "t1"}
	mark := []string{"--child-env-set", "HERDR_THREADS_CHILD=1"}
	inPane := `{` + seatDrops + `,` + label + `}`
	marked := `{` + seatDrops + `,"EnvSet":{"HERDR_THREADS_CHILD":"1"},` + label + `}`
	// <handle> stands for the handle the journal records. The named placement
	// leaves a label the coordinator inherited alone.
	for name, c := range map[string]struct {
		doctor  string
		env     map[string]string
		ambient string // the coordinator's own childVar
		more    []string
		want    map[string]string
		stored  string
	}{
		"ordinary pane": {doctorMessaging, pane, "", nil,
			map[string]string{paneVar: "p1", terminalVar: "t1", childLabelVar: "<handle>"}, inPane},
		"ordinary pane under a marked coordinator": {doctorMessaging, pane, "1", nil,
			map[string]string{paneVar: "p1", terminalVar: "t1", childVar: "1", childLabelVar: "<handle>"}, inPane},
		"ordinary pane marked by the caller": {doctorMessaging, pane, "", mark,
			map[string]string{paneVar: "p1", terminalVar: "t1", childVar: "1", childLabelVar: "<handle>"}, marked},
		"named seat": {doctorMessaging, seat, "", nil,
			map[string]string{paneVar: "p1", terminalVar: "t1", seatNameVar: "coordinator", childVar: "1", childLabelVar: "<handle>"}, marked},
		"named seat marked by the caller": {doctorMessaging, seat, "", mark,
			map[string]string{paneVar: "p1", terminalVar: "t1", seatNameVar: "coordinator", childVar: "1", childLabelVar: "<handle>"}, marked},
		"terminal alone": {doctorMessaging, terminal, "", nil,
			map[string]string{terminalVar: "t1", childLabelVar: "<handle>"}, inPane},
		"the caller opts out": {doctorMessaging, pane, "", []string{"--child-env-set", "HERDR_THREADS_CHILD=0"},
			map[string]string{seatNameVar: "<handle>", childVar: "0", childLabelVar: "coordinator-label"}, `{` + namedDrops + `,"EnvSet":{"HERDR_THREADS_CHILD":"0"},` + seatName + `}`},
		"capability absent": {doctorReleased, seat, "", nil,
			map[string]string{seatNameVar: "<handle>", childLabelVar: "coordinator-label"}, `{` + namedDrops + `,` + seatName + `}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(stateDirVar, "/rd/state")
			t.Setenv(terminalSocketVar, "/rd/hc.sock")
			t.Setenv(childLabelVar, "coordinator-label")
			env := maps.Clone(c.env)
			env[continuityVar], env[childVar] = "k1", c.ambient
			cfg, state, run, envFile := rdStartWith(t, c.doctor, env, append([]string{"--subscription-only=false"}, c.more...)...)
			got, handle := rdSpawn(t, cfg, state, run, envFile)
			if handle == "" {
				t.Fatal("the journal records no handle")
			}
			want := map[string]string{stateDirVar: "/rd/state", terminalSocketVar: "/rd/hc.sock"}
			for k, v := range c.want {
				want[k] = strings.ReplaceAll(v, "<handle>", handle)
			}
			if !maps.Equal(got, want) {
				t.Errorf("the child was started with %v, want %v", got, want)
			}
			// Read as JSON: an engine without the flag has no EnvSet field.
			recs, err := wf.ReadJournal(state, run)
			if err != nil {
				t.Fatal(err)
			}
			var started struct{ Headless map[string]any }
			var stored map[string]any
			if err := errors.Join(json.Unmarshal(recs[0].Data, &started), json.Unmarshal([]byte(c.stored), &stored)); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(started.Headless, stored) {
				t.Errorf("the run stored %v, want %v", started.Headless, stored)
			}
		})
	}
}

// Only run is given defaults, after its entry.
func TestRunDefaultsPlacement(t *testing.T) {
	none := func(string) string { return "" }
	for name, c := range map[string]struct{ args, want []string }{
		"entry":           {[]string{"run", "supercode", "--param", "goal=x"}, []string{"run", "supercode", "--subscription-only", "--param", "goal=x"}},
		"no entry":        {[]string{"run", "--param", "goal=x"}, []string{"run", "--subscription-only", "--param", "goal=x"}},
		"another command": {[]string{"wf", "next"}, []string{"wf", "next"}},
		"nothing":         {nil, nil},
	} {
		if got := runDefaults(c.args, none, wf.MainConfig{}); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Where a headless child sits under herdr-threads: in the coordinator's own
// seat only when a seat is inherited, the engine can set a child's
// environment, herdr-threads advertises the capability and the caller does
// not place children itself; in a named seat of its own in every other case.
// It is marked as a child only where herdr-threads needs that, and
// herdr-threads is asked only when the rest already holds.
func TestRunDefaultsPlacesHerdrChildren(t *testing.T) {
	inSeat := []string{"--child-handle-env", "HERDR_THREADS_CHILD_LABEL",
		"--child-env-drop", "HERDR_THREADS_CHILD_LABEL", "--child-env-drop", "HERDR_THREADS_CONTINUITY_KEY"}
	marked := append([]string{"--child-env-set", "HERDR_THREADS_CHILD=1"}, inSeat...)
	named := []string{"--child-handle-env", "HERDR_THREADS_SEAT_NAME", "--child-env-drop", "HERDR_PANE_ID", "--child-env-drop", "HC_TERMINAL_ID",
		"--child-env-drop", "HERDR_THREADS_SEAT_NAME", "--child-env-drop", "HERDR_THREADS_CONTINUITY_KEY"}
	engine, herdr := engineSetsChildEnv, herdrSeatsChildren
	t.Cleanup(func() { engineSetsChildEnv, herdrSeatsChildren = engine, herdr })

	check := func(name string, env map[string]string, engineOK, herdrOK bool, more, want []string, wantAsked bool) {
		t.Helper()
		asked := false
		engineSetsChildEnv = func() bool { return engineOK }
		herdrSeatsChildren = func() bool { asked = true; return herdrOK }
		got := runDefaults(append([]string{"run", "supercode"}, more...), func(k string) string { return env[k] }, wf.MainConfig{})
		if want := slices.Concat([]string{"run", "supercode", "--subscription-only"}, want, more); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		if asked != wantAsked {
			t.Errorf("%s: herdr-threads asked: %v, want %v", name, asked, wantAsked)
		}
	}
	const hermesVar, claudeVar = "HERMES_SESSION_ID", "CLAUDECODE"
	for name, c := range map[string]struct {
		env  map[string]string
		more []string
		want []string // where both sides support it; nil outside herdr
	}{
		"outside herdr":                     {nil, nil, nil},
		"a pane":                            {map[string]string{paneVar: "p1"}, nil, inSeat},
		"a pane and its terminal":           {map[string]string{paneVar: "p1", terminalVar: "t1"}, nil, inSeat},
		"a pane, a child itself":            {map[string]string{paneVar: "p1", childVar: "1"}, nil, inSeat},
		"a pane, Claude":                    {map[string]string{paneVar: "p1", claudeVar: "1"}, nil, inSeat},
		"a pane, --harness codex":           {map[string]string{paneVar: "p1"}, []string{"--harness", "codex"}, inSeat},
		"a pane, --param harness=hermes":    {map[string]string{paneVar: "p1"}, []string{"--param", "harness=hermes"}, inSeat},
		"a pane, --headless codex":          {map[string]string{paneVar: "p1"}, []string{"--headless", "codex"}, inSeat},
		"a pane, Hermes":                    {map[string]string{paneVar: "p1", hermesVar: "h1"}, nil, marked},
		"a pane, Hermes run as generic":     {map[string]string{paneVar: "p1", hermesVar: "h1"}, []string{"--harness", "generic"}, marked},
		"a pane, another harness in Hermes": {map[string]string{paneVar: "p1", hermesVar: "h1", claudeVar: "1"}, nil, marked},
		"a pane, --harness hermes":          {map[string]string{paneVar: "p1"}, []string{"--harness", "hermes"}, marked},
		"a pane, --harness=Hermes":          {map[string]string{paneVar: "p1"}, []string{"--harness=Hermes"}, marked},
		"a name":                            {map[string]string{seatNameVar: "boss"}, nil, marked},
		"a name in a pane":                  {map[string]string{seatNameVar: "boss", paneVar: "p1"}, nil, marked},
		"a terminal alone":                  {map[string]string{terminalVar: "t1"}, nil, inSeat},
		"a terminal, Hermes":                {map[string]string{terminalVar: "t1", hermesVar: "h1"}, nil, marked},
	} {
		for _, engineOK := range []bool{false, true} {
			for _, herdrOK := range []bool{false, true} {
				want := c.want
				if want != nil && !(engineOK && herdrOK) {
					want = named
				}
				check(fmt.Sprintf("%s, engine %v, herdr-threads %v", name, engineOK, herdrOK), c.env, engineOK, herdrOK, c.more, want, c.want != nil && engineOK)
			}
		}
	}

	// The caller's own placement flags, in a seat that is not marked and in
	// one that is.
	for seat, c := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"pane": {map[string]string{paneVar: "p1"}, inSeat},
		"name": {map[string]string{seatNameVar: "boss"}, marked},
	} {
		for _, more := range [][]string{
			{"--child-handle-env", seatNameVar},
			{"--child-handle-env=MY_SEAT"},
			{"-child-handle-env", "MY_SEAT"},
			{"--child-env-drop", paneVar},
			{"--child-env-drop", terminalVar},
			{"--child-env-drop=" + terminalSocketVar},
			{"--child-env-drop", "HERDR_THREADS_*"},
			{"--child-env-set", "HERDR_THREADS_CHILD=0"},
			{"--child-env-set=HERDR_THREADS_CHILD="},
			{"--child-env-set", "HERDR_THREADS_CHILD_LABEL=mine"},
			{"--child-handle-env", "HERDR_THREADS_CHILD_LABEL", "--child-handle-env", "MY_SEAT"},
			{"--child-env-set", "HERDR_THREADS_CHILD=1", "--child-handle-env", "MY_SEAT"},
			{"--child-env-drop", paneVar, "--child-env-set=HERDR_THREADS_CHILD=1"},
		} {
			check(fmt.Sprintf("%s, the caller's %q", seat, more), c.env, true, true, more, named, false)
		}
		for _, more := range [][]string{
			{"--child-env-drop", "EXTRA"},
			{"--child-env-drop", "HERDR_THREADS_CONT*"},
			{"--child-handle-env", "HERDR_THREADS_CHILD_LABEL"},
			{"--child-handle-env", "MY_SEAT", "--child-handle-env", "HERDR_THREADS_CHILD_LABEL"}, // the last is in force
			{"--child-env-set", "OTHER=1"},
			{"--child-env-set=HERDR_THREADS_CHILDREN=0"},
			// The value of another flag is not a flag.
			{"--param", "goal=child-handle-env"},
			{"--assets", "--child-handle-env=MY_SEAT"},
			{"--assets", "--child-env-set=HERDR_THREADS_CHILD=1"},
		} {
			check(fmt.Sprintf("%s, the caller's %q", seat, more), c.env, true, true, more, c.want, true)
		}
		// The caller marks the children: no second mark of ours, and the named
		// seats still where the placement is not supported.
		for _, more := range [][]string{
			{"--child-env-set", "HERDR_THREADS_CHILD=1"},
			{"--child-env-set=HERDR_THREADS_CHILD=1"},
			{"-child-env-set", "HERDR_THREADS_CHILD=1"},
			{"--snapshots", "--child-env-set=HERDR_THREADS_CHILD=1"},
		} {
			check(fmt.Sprintf("%s, the caller's %q", seat, more), c.env, true, true, more, inSeat, true)
			check(fmt.Sprintf("%s, the caller's %q, no capability", seat, more), c.env, true, false, more, named, true)
		}
	}
}

// A call for help starts no run: it gets no defaults, and herdr-threads is not
// asked.
func TestRunDefaultsLeaveHelpAlone(t *testing.T) {
	engine, herdr := engineSetsChildEnv, herdrSeatsChildren
	t.Cleanup(func() { engineSetsChildEnv, herdrSeatsChildren = engine, herdr })
	engineSetsChildEnv = func() bool { return true }
	herdrSeatsChildren = func() bool { t.Error("herdr-threads was asked"); return true }
	for _, args := range [][]string{
		{"run", "supercode", "--help"},
		{"run", "supercode", "--param", "goal=x", "-h"},
		{"run", "-help"},
	} {
		if got := runDefaults(args, func(string) string { return "set" }, wf.MainConfig{}); !slices.Equal(got, args) {
			t.Errorf("%q became %q", args, got)
		}
	}
}

// The profile a run resolves places children as the caller's flags do, and
// those flags are over it.
func TestRunDefaultsReadTheProfile(t *testing.T) {
	engine, herdr := engineSetsChildEnv, herdrSeatsChildren
	t.Cleanup(func() { engineSetsChildEnv, herdrSeatsChildren = engine, herdr })
	engineSetsChildEnv = func() bool { return true }
	herdrSeatsChildren = func() bool { return true }

	label := []string{"--child-handle-env", childLabelVar, "--child-env-drop", childLabelVar, "--child-env-drop", continuityVar}
	marked := append([]string{"--child-env-set", childVar + "=1"}, label...)
	drops := []string{"--child-env-drop", paneVar, "--child-env-drop", terminalVar, "--child-env-drop", seatNameVar, "--child-env-drop", continuityVar}
	named := append([]string{"--child-handle-env", seatNameVar}, drops...)
	for body, c := range map[string]struct {
		more []string
		want []string
	}{
		`env_drop = ["HERDR_*"]`:                       {nil, named},
		`env_drop = ["HERDR_THREADS_CHILD"]`:           {nil, named},
		`env_drop = ["HERDR_PANE_ID"]`:                 {nil, named},
		`env_drop = ["EXTRA"]`:                         {nil, marked},
		`env_set = { HERDR_THREADS_CHILD = "0" }`:      {nil, named},
		`env_set = { HERDR_THREADS_CHILD = "1" }`:      {nil, label},
		`env_set = { HERDR_THREADS_CHILD_LABEL = "" }`: {nil, named},
		`env_set = { OTHER = "1" }`:                    {nil, marked},
		`handle_env = "HERDR_THREADS_CHILD_LABEL"`:     {nil, marked},
		`handle_env = "MY_SEAT"`:                       {nil, drops}, // the profile's own variable stays in force
		`handle_env = "OTHER_SEAT"`:                    {[]string{"--child-handle-env", childLabelVar}, marked},
		`env_set = { HERDR_THREADS_CHILD = "no" }`:     {[]string{"--child-env-set", childVar + "=1"}, label},
		`env_drop = ["HC_TERMINAL_ID"]`:                {[]string{"--child-env-drop", "EXTRA"}, named}, // drops add up
	} {
		file := filepath.Join(t.TempDir(), "profiles.toml")
		if err := os.WriteFile(file, []byte("default = \"x\"\n[profiles.x.headless]\n"+body+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		more := append([]string{"--profile-file", file}, c.more...)
		got := runDefaults(append([]string{"run", "supercode"}, more...), func(k string) string { return map[string]string{seatNameVar: "boss"}[k] }, wf.MainConfig{})
		if want := slices.Concat([]string{"run", "supercode", "--subscription-only"}, c.want, more); !slices.Equal(got, want) {
			t.Errorf("%s with %q: %q, want %q", body, c.more, got, want)
		}
	}

	// Which profile: the user's file, then the workspace's, the one --profile
	// names, with the entry's own layer, and none when it is turned off.
	home, ws := t.TempDir(), t.TempDir()
	const own = "[profiles.own.headless]\nenv_drop = [\"HERDR_*\"]\n"
	for path, body := range map[string]string{
		filepath.Join(home, "super", "profiles.toml"): own + "[profiles.entry.workflows.supercode.headless]\nenv_drop = [\"HERDR_*\"]\n",
		filepath.Join(ws, ".x", "profiles.toml"):      "default = \"repo\"\n[profiles.repo.headless]\nenv_drop = [\"HERDR_*\"]\n",
	} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(body), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		entry string
		more  []string
		want  []string
	}{
		{"supercode", nil, marked},
		{"supercode", []string{"--profile", "own"}, named},
		{"supercode", []string{"--profile=entry"}, named},
		{"superroast", []string{"--profile=entry"}, marked},
		{"supercode", []string{"--workspace", ws}, named},
		{"supercode", []string{"--workspace", ws, "--no-profile"}, marked},
		{"supercode", []string{"--workspace", ws, "--no-profile=false"}, named},
		{"supercode", []string{"--workspace", ws, "--profile", "none"}, marked},
		{"supercode", []string{"--profile", "absent"}, marked}, // the engine reports it
	} {
		env := map[string]string{seatNameVar: "boss", "XDG_CONFIG_HOME": home}
		got := runDefaults(append([]string{"run", c.entry}, c.more...), func(k string) string { return env[k] }, wf.MainConfig{RepoProfilePath: ".x/profiles.toml"})
		if want := slices.Concat([]string{"run", c.entry, "--subscription-only"}, c.want, c.more); !slices.Equal(got, want) {
			t.Errorf("%s %q: %q, want %q", c.entry, c.more, got, want)
		}
	}
}

// Through the binary's own entry point, from a subdirectory of the worktree
// that holds the profile: a drop rule over childVar leaves the run startable
// from a named seat, with the named placement.
func TestRunStartsUnderAProfileThatDropsHerdr(t *testing.T) {
	cfg, _, _, _ := rdStartWith(t, doctorMessaging, map[string]string{seatNameVar: "boss"})
	cfg.RepoProfilePath = ".super-code/profiles.toml"
	repo, state := t.TempDir(), filepath.Join(t.TempDir(), "state")
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	sub := filepath.Join(repo, "docs")
	profile := "default = \"x\"\n[profiles.x.headless]\nenv_drop = [\"HERDR_*\"]\n"
	if err := errors.Join(os.Mkdir(sub, 0o755), os.Mkdir(filepath.Join(repo, ".super-code"), 0o755),
		os.WriteFile(filepath.Join(repo, cfg.RepoProfilePath), []byte(profile), 0o644)); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	var out, er bytes.Buffer
	if code := cli(cfg, []string{"run", "rd", "--run-id", "r2", "--state-dir", state, "--harness", "claude"}, &out, &er); code != 0 {
		t.Fatalf("run exited %d: %s", code, er.String())
	}
	recs, err := wf.ReadJournal(state, "r2")
	if err != nil || len(recs) == 0 {
		t.Fatalf("reading the journal: %v", err)
	}
	var started wf.RunStartedData
	if err := json.Unmarshal(recs[0].Data, &started); err != nil {
		t.Fatal(err)
	}
	if h := started.Headless; h == nil || h.HandleEnv != seatNameVar || len(h.EnvSet) != 0 || !slices.Contains(h.EnvDrop, "HERDR_*") || !slices.Contains(h.EnvDrop, paneVar) {
		t.Errorf("the run stored %+v, want the named placement with the profile's drop", h)
	}
}

// The capability is the exact string at /doctor/daemon/capabilities of a
// doctor call that succeeds in time; everything else is the capability absent.
func TestHerdrAdvertises(t *testing.T) {
	const has = `{"doctor":{"daemon":{"software_version":"6.0.0","capabilities":["other_v1","session.messaging_v1"]}}}`
	answer := func(doc string) string { return "cat <<'EOF'\n" + doc + "\nEOF" }
	for name, c := range map[string]struct {
		body string
		want bool
	}{
		"advertised":         {answer(has), true},
		"no list (v5.0.0)":   {answer(`{"doctor":{"daemon":{"software_version":"5.0.0"}}}`), false},
		"another capability": {answer(`{"doctor":{"daemon":{"capabilities":["session.messaging_v10"]}}}`), false},
		"empty list":         {answer(`{"doctor":{"daemon":{"capabilities":[]}}}`), false},
		"another place":      {answer(`{"capabilities":["session.messaging_v1"],"doctor":{"capabilities":["session.messaging_v1"],"daemon":{}}}`), false},
		"not a list":         {answer(`{"doctor":{"daemon":{"capabilities":"session.messaging_v1"}}}`), false},
		"not all strings":    {answer(`{"doctor":{"daemon":{"capabilities":["session.messaging_v1",1]}}}`), false},
		"no daemon":          {answer(`{"doctor":{"daemon":null}}`), false},
		"not JSON":           {answer("daemon unreachable"), false},
		"a failure":          {answer(has) + "\nexit 1", false},
	} {
		dir := t.TempDir()
		writeHerdrThreads(t, dir, c.body)
		t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
		if got := herdrAdvertises(messagingCapability, 20*time.Second); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}

	dir := t.TempDir()
	writeHerdrThreads(t, dir, answer(has)+"\nsleep 30")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	start := time.Now()
	if herdrAdvertises(messagingCapability, 200*time.Millisecond) || time.Since(start) > 15*time.Second {
		t.Errorf("a doctor that hangs was waited for (%v) or believed", time.Since(start))
	}
	t.Setenv("PATH", t.TempDir())
	if herdrAdvertises(messagingCapability, 20*time.Second) {
		t.Error("no herdr-threads on PATH advertises the capability")
	}
}
