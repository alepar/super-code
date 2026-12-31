package superauto

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alepar/super/shell"
	"github.com/alepar/super/wf"
)

func testIdentity(revision string) SuiteIdentity {
	return SuiteIdentity{Available: true, Client: SuiteRepository{Root: "/client", Revision: revision, Clean: true}, ArtifactDirectory: "/records"}
}

func receiptOf(t *testing.T, stdout string) shell.Result {
	t.Helper()
	b, err := json.Marshal(wf.RunResult{Stdout: stdout})
	if err != nil {
		t.Fatal(err)
	}
	return shell.Result{Stdout: string(b)}
}

func identityResult(t *testing.T, i SuiteIdentity) shell.Result {
	t.Helper()
	b, err := json.Marshal(i)
	if err != nil {
		t.Fatal(err)
	}
	return shell.Result{Stdout: string(b)}
}

func measurementLine(t *testing.T, m SuiteMeasurement) string {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return suiteMeasurementPrefix + string(b) + "\n"
}

// The measurement JSON carries durationMs and tip, and ParseSuiteReceipt returns
// them from the receipt's stdout: the last measurement line wins, whatever the
// suite printed before it.
func TestParseSuiteReceiptReadsDurationAndTip(t *testing.T) {
	t.Parallel()
	id := testIdentity("abc")
	want := SuiteMeasurement{Before: id, After: id, Command: "go test ./...", Exit: 0, Status: "pass", DurationMs: 91234, Tip: "abc"}
	stale := want
	stale.Tip, stale.DurationMs = "old", 1
	out := "ok  pkg 1.2s\n" + measurementLine(t, stale) + "more output\r\n" + strings.TrimSuffix(measurementLine(t, want), "\n") + "\r\n"
	got, err := ParseSuiteReceipt(wf.RunResult{Exit: 0, Stdout: out})
	if err != nil || got != want {
		t.Fatalf("parsed %+v (%v), want %+v", got, err, want)
	}
	if got.DurationMs != 91234 || got.Tip != "abc" {
		t.Errorf("durationMs %d tip %q lost", got.DurationMs, got.Tip)
	}
	for name, stdout := range map[string]string{"no line": "ok\n", "empty": "", "malformed": suiteMeasurementPrefix + "{not json\n", "wrong type": suiteMeasurementPrefix + `{"exit":"x"}` + "\n"} {
		if m, err := ParseSuiteReceipt(wf.RunResult{Stdout: stdout}); err == nil {
			t.Errorf("%s parsed as %+v", name, m)
		}
	}
}

func TestSuiteEvidence(t *testing.T) {
	t.Parallel()
	id := testIdentity("abc")
	pass := SuiteMeasurement{Before: id, After: id, Command: "t", Status: "pass", Tip: "abc"}
	moved := pass
	moved.After = testIdentity("def")
	dirty := pass
	dirty.Before.Client.Clean, dirty.After.Client.Clean = false, false
	fail := pass
	fail.Status, fail.Exit = "fail", 1
	timeout := pass
	timeout.Status, timeout.Exit = "unavailable", 124
	timedOutFail := pass
	timedOutFail.Status, timedOutFail.Exit = "fail", 124
	failZero := pass
	failZero.Status = "fail"
	for _, tc := range []struct {
		name            string
		m               SuiteMeasurement
		current         SuiteIdentity
		green, failed   bool
		receiptExit     int
		corruptIdentity bool
	}{
		{"pass at the current identity", pass, id, true, false, 0, false},
		{"pass, tree moved on", pass, testIdentity("def"), false, false, 0, false},
		{"pass, engine moved", pass, func() SuiteIdentity { i := id; i.Engine.Revision = "e2"; return i }(), false, false, 0, false},
		{"invalid: identity moved during the run", moved, testIdentity("def"), false, false, 0, false},
		{"dirty tree", dirty, dirty.After, false, false, 0, false},
		{"fail at the current identity", fail, id, false, true, 1, false},
		{"fail, tree moved on", fail, testIdentity("def"), false, false, 1, false},
		{"unavailable", timeout, id, false, false, 124, false},
		{"fail with a timeout exit", timedOutFail, id, false, false, 124, false},
		{"fail with exit zero", failZero, id, false, false, 0, false},
		{"unreadable current identity", pass, id, false, false, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := identityResult(t, tc.current)
			if tc.corruptIdentity {
				current = shell.Result{Stdout: "not json"}
			}
			e := NewSuiteEvidence(receiptOf(t, "out\n"+measurementLine(t, tc.m)), current)
			if e.Green() != tc.green || e.Failed() != tc.failed || e.Usable() != (tc.green || tc.failed) {
				t.Errorf("green=%v failed=%v usable=%v, want green=%v failed=%v: %+v", e.Green(), e.Failed(), e.Usable(), tc.green, tc.failed, e)
			}
		})
	}
	for name, receipt := range map[string]shell.Result{
		"missing receipt": {Exit: 1},
		"garbage":         {Stdout: "nope"},
		"no measurement":  receiptOf(t, "just output\n"),
	} {
		e := NewSuiteEvidence(receipt, identityResult(t, id))
		if e.Error == "" || e.Green() || e.Usable() {
			t.Errorf("%s: %+v, want an error and never green", name, e)
		}
	}
}

func TestPortableIdentityAndObserveSuiteReceiptFile(t *testing.T) {
	t.Parallel()
	raw := SuiteIdentity{
		Available:         true,
		Client:            SuiteRepository{Root: "/host/work/client", Revision: "abc123", Clean: true},
		Engine:            SuiteRepository{Root: "/host/work/engine", Revision: "def456", Clean: true},
		EngineTarget:      "/host/work/engine/api",
		ArtifactDirectory: "/host/state/runs/r1/records",
	}
	p := portableIdentity(raw)
	for _, root := range []string{p.Client.Root, p.Engine.Root, p.EngineTarget, p.ArtifactDirectory} {
		if !strings.HasPrefix(root, "sha256:") {
			t.Errorf("portableIdentity root %q lacks sha256: prefix", root)
		}
	}
	if portableIdentity(p) != p {
		t.Errorf("portableIdentity is not idempotent: %+v != %+v", portableIdentity(p), p)
	}

	m := SuiteMeasurement{Before: raw, After: raw, Command: "go test ./...", Exit: 1, Status: "fail", DurationMs: 450, Tip: "abc123"}
	run := wf.RunResult{
		Exit:   1,
		Stdout: "FAIL /host/work/client/pkg/foo_test.go:12\n" + measurementLine(t, m),
		Stderr: "artifact at /host/state/runs/r1/records/log.txt",
	}
	pr := portableReceipt(run)
	if strings.Contains(pr.Stdout, "/host/work/client") || strings.Contains(pr.Stderr, "/host/state/runs/r1/records") {
		t.Errorf("portableReceipt leaked raw host path: stdout=%q stderr=%q", pr.Stdout, pr.Stderr)
	}
	pm, err := ParseSuiteReceipt(pr)
	if err != nil || pm.Before != p || pm.After != p {
		t.Errorf("portableReceipt measurement = %+v (%v), want portable identity %+v", pm, err, p)
	}

	rawReceipt, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	sum := parseSuiteReceiptSummary(shell.Result{Exit: 0, Stdout: string(rawReceipt)}, nil)
	if !sum.Present || sum.Status != "fail" || sum.DurationMs != 450 || sum.Tip != "abc123" || !strings.Contains(sum.OutputTail, "foo_test.go") {
		t.Errorf("unexpected parseSuiteReceiptSummary: %+v", sum)
	}
	if empty := parseSuiteReceiptSummary(shell.Result{Exit: 0, Stdout: ""}, nil); empty.Present {
		t.Errorf("empty receipt marked present: %+v", empty)
	}
	_ = ObserveSuiteReceiptFile("{integrationWorktree}", SuiteReceiptFile)
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
