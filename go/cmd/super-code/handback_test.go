package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/wf"
)

// handbackFixture starts a run of d in a fresh state dir and returns the cli
// call, the state dir, the run ID, the run's records dir and a writer of
// records/handback.md whose run: and records: lines carry runID and dir.
func handbackFixture(t *testing.T, d *wf.Def) (call func(args ...string) (string, int), state, id, records string, write func(runID, dir string)) {
	t.Helper()
	state = filepath.Join(t.TempDir(), "state")
	cfg := wf.MainConfig{Defs: []wf.Registration{{Def: d}}, Binary: "super", DefaultStateDir: state}
	ws := t.TempDir()
	call = func(args ...string) (string, int) {
		var out, er bytes.Buffer
		code := cli(cfg, args, &out, &er)
		return out.String(), code
	}
	out, code := call("run", d.Name(), "--param", "slug=x", "--workspace", ws)
	if code != 0 {
		t.Fatalf("run exited %d: %s", code, out)
	}
	id = strings.TrimSpace(strings.Split(strings.TrimSpace(out), "\n")[0])
	var err error
	if records, err = filepath.Abs(filepath.Join(state, "runs", id, "records")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(records, 0o755); err != nil {
		t.Fatal(err)
	}
	write = func(runID, dir string) {
		var body string
		if runID != "" {
			body = "Run summary.\n\nrun: " + runID + "\nrecords: " + dir + "\nreport: " + dir + "/" + superauto.ReportPath + "\n"
		} else {
			body = "Run summary.\n\nrecords: " + dir + "\nreport: " + dir + "/" + superauto.ReportPath + "\n"
		}
		if err := os.WriteFile(filepath.Join(records, superauto.HandbackPath), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return call, state, id, records, write
}

// A text next on an ended run is followed by the handback's path and this
// run's current records: and report: lines when the run delivered a handback
// correlated to its own run ID (including after --state-dir relocation). Never
// on JSON output, never without a handback, and never for a predecessor's
// handback from another run ID.
func TestEndedNextPointsAtTheHandback(t *testing.T) {
	type (
		Start struct{}
		End   struct{}
	)
	d := wf.New(superauto.EntrySuperCode)
	d.RunKey(d.Param("slug"))
	start := wf.NewCompute[Start, bool](d, func(wf.Ctx) (bool, error) { return true, nil })
	end := wf.NewTerminal[End](d, wf.Success)
	next := start.To(end, "done")
	start.Route(func(bool, wf.Ctx) wf.Edge[Start] { return next }, next)
	call, state, id, records, write := handbackFixture(t, d)
	if out, code := call("wf", "next", "0"); code != 7 || strings.Contains(out, "handback: ") {
		t.Fatalf("wf next with no handback: exit %d:\n%s\nwant 7 and no handback line", code, out)
	}

	write(id, records)
	handback := filepath.Join(records, superauto.HandbackPath)
	want := "handback: " + handback + "\nrecords: " + records + "\nreport: " + records + "/" + superauto.ReportPath + "\n"
	for _, args := range [][]string{{"wf", "next", "0"}, {"wf", "next", "--state-dir", state, "0"}, {"wf", "next", "--state-dir=" + state, "0"}} {
		out, code := call(args...)
		if code != 7 || !strings.Contains(out, "ended: ") || !strings.Contains(out, want) {
			t.Errorf("%v: exit %d:\n%s\nwant the ended instruction followed by\n%s", args, code, out, want)
		}
	}
	for _, args := range [][]string{{"wf", "next", "0", "--json"}, {"wf", "next", "0", "--json=1"}, {"wf", "next", "0", "--json=true"}, {"next"}} {
		out, code := call(args...)
		if strings.Contains(out, "handback: ") || !json.Valid([]byte(strings.TrimSpace(out))) {
			t.Errorf("%v (exit %d): want the engine's JSON, unchanged:\n%s", args, code, out)
		}
	}

	// Only an ended next: --help (exit 0) and a usage error (exit 2) print no
	// directive, however the run stands.
	for _, args := range [][]string{{"wf", "next", "--help"}, {"wf", "next", "--invalid-option"}, {"next", "--help"}} {
		out, code := call(args...)
		if code == 7 || strings.Contains(out, "handback: ") || strings.Contains(out, "final report to the person") {
			t.Errorf("%v (exit %d) printed the handback directive:\n%s", args, code, out)
		}
	}

	// Stale predecessor handback with a different run ID is rejected even if
	// its records: line points at an existing directory.
	write("predecessor-run-id", records)
	if out, _ := call("wf", "next", "0"); strings.Contains(out, "handback: ") {
		t.Errorf("a predecessor handback from another run ID was pointed at:\n%s", out)
	}

	// Legacy handback (no run: line) naming another records directory is rejected.
	write("", t.TempDir())
	if out, _ := call("wf", "next", "0"); strings.Contains(out, "handback: ") {
		t.Errorf("a legacy handback naming another records directory was pointed at:\n%s", out)
	}

	// Relocating --state-dir preserves correlation via run: <id> and emits
	// the relocated records: and report: paths.
	write(id, records)
	relocatedState := filepath.Join(t.TempDir(), "relocated-state")
	if err := os.Rename(state, relocatedState); err != nil {
		t.Fatalf("rename state dir: %v", err)
	}
	relocatedRecords, err := filepath.Abs(filepath.Join(relocatedState, "runs", id, "records"))
	if err != nil {
		t.Fatal(err)
	}
	wantRelocated := "handback: " + filepath.Join(relocatedRecords, superauto.HandbackPath) +
		"\nrecords: " + relocatedRecords +
		"\nreport: " + filepath.Join(relocatedRecords, superauto.ReportPath) + "\n"
	if out, code := call("wf", "next", "--state-dir", relocatedState, "0"); code != 7 || !strings.Contains(out, wantRelocated) {
		t.Errorf("wf next after --state-dir relocation: exit %d:\n%s\nwant\n%s", code, out, wantRelocated)
	}
}

// A run waiting at a reserved human gate is not ended, though next exits 7
// there too: a handback already written (supercode writes it before its
// reserved Finish menu) is not pointed at while the person has not answered.
func TestWaitingGateNextKeepsItsOutput(t *testing.T) {
	type (
		Start struct{}
		Menu  struct{}
		End   struct{}
	)
	d := wf.New(superauto.EntrySuperCode)
	d.RunKey(d.Param("slug"))
	start := wf.NewCompute[Start, bool](d, func(wf.Ctx) (bool, error) { return true, nil })
	answers := wf.NewEnum(d, "menu-answer", "done")
	menu := wf.NewGate[Menu, string](d, "Pick one.", answers, wf.Reserved)
	end := wf.NewTerminal[End](d, wf.Success)
	toMenu := start.To(menu, "to the menu")
	start.Route(func(bool, wf.Ctx) wf.Edge[Start] { return toMenu }, toMenu)
	menu.Answers(wf.On("done", menu.To(end, "done")))
	call, _, id, records, write := handbackFixture(t, d)
	write(id, records)
	for _, args := range [][]string{{"wf", "next", "0"}, {"next"}} {
		out, code := call(args...)
		if strings.Contains(out, "handback: ") || strings.Contains(out, "final report to the person") {
			t.Errorf("%v at a waiting gate (exit %d) gained the handback lines:\n%s", args, code, out)
		}
		if args[0] == "wf" && (code != 7 || !strings.Contains(out, "Pick one.")) {
			t.Errorf("wf next did not offer the gate with exit 7 (exit %d):\n%s", code, out)
		}
	}
}
