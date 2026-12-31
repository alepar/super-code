package superauto

import (
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super/wf"
)

// Assess's status snapshot runs no binary: its incoming edge carries the
// engine's wf.status_snapshot effect writing {records}/status.json with
// predecessors, and SuperCode declares no measurementExecutable param.
func TestReportStatusSnapshotIsTheEnginesEffect(t *testing.T) {
	t.Parallel()
	v := wf.Inspect(SuperCode())
	if slices.Contains(v.Params, "measurementExecutable") {
		t.Fatalf("SuperCode still declares dead measurementExecutable param: %v", v.Params)
	}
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
				if strings.Contains(eff, "measurementExecutable") {
					t.Errorf("%s -> Assess effect names measurementExecutable: %s", s.Name, eff)
				}
			}
		}
	}
	if !seen {
		t.Fatal("no wf/status_snapshot effect leading into Assess")
	}
}
