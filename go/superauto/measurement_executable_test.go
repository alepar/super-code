package superauto

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alepar/super/wf"
)

// Missing CLI derivation previously sent direct external drivers to a
// nonexistent workspace installation. Inspect the actual RunStarted params.
func TestMeasurementExecutableBinding(t *testing.T) {
	t.Parallel()
	ws := gitRepo(t, "main")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	params, code, stderr := derive(t, ws, EntrySuperCode, "goal=measure", "suite-command=true")
	if code != 0 {
		t.Fatalf("%s: %d %s", EntrySuperCode, code, stderr)
	}
	if got := params["measurementExecutable"]; got != exe || !filepath.IsAbs(got) {
		t.Errorf("%s executable=%q, want current executable %q", EntrySuperCode, got, exe)
	}
}

// Assess's status snapshot runs no binary: its incoming edge carries the
// engine's wf.status_snapshot effect writing {records}/status.json with
// predecessors, and names no measurementExecutable param.
func TestReportStatusSnapshotIsTheEnginesEffect(t *testing.T) {
	t.Parallel()
	v := wf.Inspect(SuperCode())
	seen := false
	for _, s := range v.States {
		for _, e := range s.Edges {
			if e.To != "Assess" {
				continue
			}
			for _, eff := range e.Effects {
				if strings.Contains(eff, "wf.status_snapshot") && strings.Contains(eff, StatusSnapshotPath) {
					seen = true
				}
				if strings.Contains(eff, measurementExecutableParam) {
					t.Errorf("%s -> Assess effect names measurementExecutable: %s", s.Name, eff)
				}
			}
		}
	}
	if !seen {
		t.Fatal("no wf/status_snapshot effect leading into Assess")
	}
}

// The executable is runtime data: changing its location must not alter the
// definition or turn one slug into two runs. Resume must retain the first path.
func TestMeasurementExecutableDefinitionIdentity(t *testing.T) {
	t.Parallel()
	for _, makeDef := range []func() *wf.Def{SuperCode} {
		first, second := makeDef(), makeDef()
		if first.Hash() != second.Hash() {
			t.Fatal("unstable definition hash")
		}
		j := wf.MemJournal()
		e := wf.NewEngine(j, wf.NewAdapters(), wf.EngineOptions{Defs: []*wf.Def{first}})
		params := map[string]string{"slug": "measure", "measurementExecutable": "/external one/super"}
		id, err := e.Run(first, params, nil)
		if err != nil {
			t.Fatal(err)
		}
		params["measurementExecutable"] = "/external two/super"
		resumed := wf.NewEngine(j, wf.NewAdapters(), wf.EngineOptions{Defs: []*wf.Def{second}})
		got, err := resumed.Run(second, params, nil)
		if err != nil || got != id {
			t.Fatalf("resume=%s err=%v, original=%s", got, err, id)
		}
		unlock, err := j.Lock(id)
		if err != nil {
			t.Fatal(err)
		}
		records, err := j.Records(id)
		unlock()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(records[0].Data), "/external one/super") || strings.Contains(string(records[0].Data), "/external two/super") {
			t.Fatalf("resume overwrote executable: %s", records[0].Data)
		}
		// A concrete workspace path here would bypass the persisted binding.
		if strings.Contains(first.Render(), "{workspace}/.super-code/bin/super-code") {
			t.Fatal("measurement still assumes workspace installation")
		}
	}
}

// A shipped executable inside the workspace must be durable-relative so a
// snapshot fork can resolve it against its own workspace.
func TestOwnedMeasurementExecutableStoredRelative(t *testing.T) {
	t.Parallel()
	ws := gitRepo(t, "main")
	exe := filepath.Join(ws, ".super-code", "bin", "super-code")
	params, code, stderr := derive(t, ws, EntrySuperCode, "goal=measure", "suite-command=true", "measurementExecutable="+exe)
	if code != 0 {
		t.Fatalf("derive: %d %s", code, stderr)
	}
	if got := params[measurementExecutableParam]; got != ".super-code/bin/super-code" {
		t.Fatalf("owned executable persisted as %q, want workspace-relative path", got)
	}
}
