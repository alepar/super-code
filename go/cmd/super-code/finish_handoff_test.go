package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/wf"
)

// A worker whose failure routes the run on to Finish leaves the hand-off to
// the coordinator: the worker's own `wf failed` never sends it, the
// coordinator's next does.
func TestFinishHandoffIsSentByTheCoordinator(t *testing.T) {
	if !engineSetsChildEnv() {
		t.Skip("this engine drives the run on inside a worker's `wf failed`; the release with --child-env-set defers it")
	}
	ws, state := t.TempDir(), filepath.Join(t.TempDir(), "state")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", ws}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("commit", "-q", "--allow-empty", "-m", "base")
	git("branch", "feature")
	tip := git("rev-parse", "HEAD")

	type (
		Work   struct{}
		Finish struct{}
		Done   struct{}
		Out    struct{ OK bool }
	)
	d := wf.New("finish-handoff")
	for _, p := range []string{superauto.CoordinatorParam, superauto.CoordinatorSourceParam, superauto.HandoffParam} {
		d.Param(p)
	}
	work := wf.NewAgent[Work, Out](d)
	finish := wf.NewSub[Finish](d, superauto.Finish(), func(wf.Ctx) superauto.FinishInput {
		return superauto.FinishInput{HandoffMsg: "ready to merge", Branch: "feature", BaseBranch: "main", WorktreePath: ".", Tip: tip}
	})
	done := wf.NewTerminal[Done](d, wf.Success)
	failed := work.To(finish, "worker failed")
	work.Spec(wf.PromptText("Say ok."), wf.Attempts(1, failed).OnClass(wf.Blocked, failed).GraphRecovery())
	work.Then(work.To(finish, "worked"))
	finish.Exits(
		wf.OnExit[superauto.FinishDone](finish.To(done, "finished")),
		wf.OnExit[superauto.FinishStalled](finish.To(done, "stalled")),
	)

	skills, err := filepath.Abs("../../../skills")
	if err != nil {
		t.Fatal(err)
	}
	cfg := wf.MainConfig{Defs: []wf.Registration{{Def: d}}, Adapters: registry(), Binary: "super", DefaultStateDir: state}
	call := func(args ...string) string {
		t.Helper()
		var out, er bytes.Buffer
		if code := cli(cfg, args, &out, &er); code != 0 && code != 7 { // 7: the run ended
			t.Fatalf("%v exited %d: %s%s", args, code, out.String(), er.String())
		}
		return out.String()
	}
	sent := filepath.Join(t.TempDir(), "sent")
	call("run", d.Name(), "--run-id", "r1", "--workspace", ws, "--harness", "claude", "--assets", skills,
		"--param", superauto.CoordinatorParam+"=boss", "--param", superauto.CoordinatorSourceParam+"=given: boss",
		"--param", superauto.HandoffParam+`={ echo "$SUPER_COORDINATOR"; cat; } >'`+sent+`'`)
	var ins []wf.Instruction
	if out := call("wf", "next", "1", "--json", "--run-id", "r1"); json.Unmarshal([]byte(out), &ins) != nil || len(ins) != 1 || ins[0].Claim == "" {
		t.Fatalf("wf next offered no claimed unit: %s", out)
	}
	call("wf", "prompt", "--run-id", "r1", "--claim", ins[0].Claim)
	call("wf", "failed", "--run-id", "r1", "--claim", ins[0].Claim, "--class", "blocked", "--reason", "no")
	if raw, err := os.ReadFile(sent); err == nil {
		t.Fatalf("the worker's wf failed sent the hand-off: %q", raw)
	}
	out := call("wf", "next", "--run-id", "r1", "--timeout", "30s")
	if raw, err := os.ReadFile(sent); err != nil || string(raw) != "boss\nready to merge" {
		t.Fatalf("the coordinator's next did not send the hand-off: %q, %v\n%s", raw, err, out)
	}
}
