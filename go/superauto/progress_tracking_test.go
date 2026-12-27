package superauto

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alepar/super-workflow/docs/proposals/go-api/form"
	"github.com/alepar/super-workflow/docs/proposals/go-api/fsx"
	"github.com/alepar/super-workflow/docs/proposals/go-api/git"
	"github.com/alepar/super-workflow/docs/proposals/go-api/shell"
	"github.com/alepar/super-workflow/docs/proposals/go-api/wf"
)

func TestProgressTrackAuditAcrossRegistrations(t *testing.T) {
	t.Parallel()

	wantTrack := map[string]string{
		"TaskGraph":            "tasks",
		"FixTasks":             "fix-tasks",
		"ResearchGraph":        "research",
		"RoastScouts":          "roast-scouts",
		"RoastPanels":          "roast-panels",
		"DeclineJudge":         "decline-judge",
		"CritiqueVerifyReplay": "critique-replay",
		"FinalCritiqueReplay":  "final-critique-replay",
		// Intentionally untracked:
		// - PostTaskEval runs 1-4 heterogeneous parallel jobs (oracle/audit/critique/roast)
		//   whose runtimes differ by an order of magnitude; roast-code already tracks scouts/panels.
		// - RoastClusterPanels is nested inside RoastPanels cluster children; tracking both would
		//   emit duplicate progress lines per concurrent cluster.
		"PostTaskEval":       "",
		"RoastClusterPanels": "",
	}
	wantExpandRounds := map[string]int{
		"TaskGraph":   1,
		"FixTasks":    1,
		"RoastPanels": 2,
	}

	seen := map[string]bool{}
	for _, reg := range Registrations() {
		if errs := reg.Def.Lint(); len(errs) > 0 {
			t.Fatalf("%s Lint() failed: %v", reg.Def.Name(), errs)
		}
		var walk func(prefix string, v wf.DefView)
		walk = func(prefix string, v wf.DefView) {
			for _, s := range v.States {
				if s.Kind != "map" && s.Kind != "spawn_graph" {
					continue
				}
				full := s.Name
				if prefix != "" {
					full = prefix + "/" + s.Name
				}
				seen[s.Name] = true
				want, known := wantTrack[s.Name]
				if !known {
					t.Errorf("%s: unexpected %s state %q missing from progress-track audit table (ProgressTrack=%q)",
						reg.Def.Name(), s.Kind, full, s.ProgressTrack)
					continue
				}
				if s.ProgressTrack != want {
					t.Errorf("%s: %s ProgressTrack = %q, want %q", reg.Def.Name(), full, s.ProgressTrack, want)
				}
				if wantRounds, checkRounds := wantExpandRounds[s.Name]; checkRounds {
					if s.Bounds == nil || s.Bounds.MaxExpandRounds != wantRounds {
						t.Errorf("%s: %s MaxExpandRounds = %+v, want %d", reg.Def.Name(), full, s.Bounds, wantRounds)
					}
				}
			}
			for _, ch := range v.Children {
				p := ch.Name
				if prefix != "" {
					p = prefix + "/" + ch.Name
				}
				walk(p, ch)
			}
		}
		walk("", wf.Inspect(reg.Def))
	}

	for name := range wantTrack {
		if !seen[name] {
			t.Errorf("progress-track audit table lists %q, never seen in any Registration", name)
		}
	}
}

func TestTaskGraphProgressTrackingAndMaxExpandRoundsOne(t *testing.T) {
	t.Parallel()

	type (
		workerRun  struct{}
		workerDone struct{}
		workerStop struct{}
		landRun    struct{}
		landDone   struct{}
		landStop   struct{}
		runGraph   struct{}
		doneSt     struct{}
	)

	workerDef := wf.New("stub-task-worker")
	wAgent := wf.NewAgent[workerRun, TaskWorkerResult](workerDef)
	wDone := wf.NewTerminal[workerDone](workerDef, wf.Success)
	wStop := wf.NewTerminal[workerStop](workerDef, wf.Stopped)
	wf.Yield(wDone, func(c wf.Ctx) TaskWorkerResult { return wf.OutputOf(c, wAgent) })
	wf.Yield(wStop, func(wf.Ctx) TaskWorkerResult { return TaskWorkerResult{} })
	workerDef.OnFailure(wf.Blocked, wStop)
	workerDef.OnFailure(wf.Unavailable, wStop)
	wAgent.Spec(wf.PromptText("run task"), wf.Attempts(1, wAgent.To(wStop, "exhausted")))
	wAgent.Then(wAgent.To(wDone, "done"))

	landDef := wf.New("stub-land-task")
	lAgent := wf.NewAgent[landRun, LandTaskResult](landDef)
	lDone := wf.NewTerminal[landDone](landDef, wf.Success)
	lStop := wf.NewTerminal[landStop](landDef, wf.Stopped)
	wf.Yield(lDone, func(c wf.Ctx) LandTaskResult { return wf.OutputOf(c, lAgent) })
	wf.Yield(lStop, func(wf.Ctx) LandTaskResult { return LandTaskResult{} })
	landDef.OnFailure(wf.Blocked, lStop)
	landDef.OnFailure(wf.Unavailable, lStop)
	lAgent.Spec(wf.PromptText("land task"), wf.Attempts(1, lAgent.To(lStop, "exhausted")))
	lAgent.Then(lAgent.To(lDone, "done"))

	specPath, err := form.Parse[form.RepoPath]("docs/spec.md")
	if err != nil {
		t.Fatal(err)
	}
	d := wf.New("task-graph-progress-harness")
	sg := wf.NewSpawnGraph[runGraph](d, func(wf.Ctx) (wf.GraphSpec, error) {
		return buildInitialTaskGraph(DesignPlan{
			SpecPath: &specPath,
			Summary:  "three tasks with dependency",
			Tasks: []TaskSpec{
				{ID: "T1", Title: "first", Goal: "do t1"},
				{ID: "T2", Title: "second", Goal: "do t2"},
				{ID: "T3", Title: "third", Goal: "do t3", After: []string{"T1"}},
			},
		}, "demo", ".worktrees/super-auto/demo", "super-auto/demo",
			"1111111111111111111111111111111111111111", "true", ""), nil
	}).
		Template("task-worker", wf.Typed[TaskWorkerInput, TaskWorkerResult](workerDef).Def()).
		Template("task-worker-forked", wf.Typed[TaskWorkerInput, TaskWorkerResult](workerDef).Def()).
		Template("land-task", wf.Typed[LandTaskInput, LandTaskResult](landDef).Def()).
		Bounds(wf.GraphBounds{MaxNodes: 10, MaxDepth: 4, MaxExpandRounds: 1}).
		Parallel(4).
		OnSiblingFailure(wf.ContinueSiblings).
		OnNodeSettled(onTaskNodeSettled).
		TrackProgress("tasks")
	done := wf.NewTerminal[doneSt](d, wf.Success)
	sg.Join(wf.AllSettled(), sg.To(done, "settled"), sg.To(done, "partial"))

	now := time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC)
	stateDir := t.TempDir()
	e := wf.NewEngine(wf.FileJournal(stateDir), nil, wf.EngineOptions{
		Defs:      []*wf.Def{d},
		Workspace: t.TempDir(),
		StateRoot: stateDir,
		RunID:     "tg-progress",
		Clock:     func() time.Time { return now },
	})
	runID, err := e.Run(d, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	mustNext := func() []wf.Instruction {
		t.Helper()
		ins, err := e.Next(runID, "")
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		return ins
	}
	mustTrack := func(wantName string) (wf.ProgressTrackStatus, string) {
		t.Helper()
		st, err := e.Status(runID)
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		rendered := wf.RenderStatus(st)
		for _, pt := range st.ProgressTracks {
			if pt.Name == wantName {
				return pt, rendered
			}
		}
		t.Fatalf("missing progress track %q in %+v\n%s", wantName, st.ProgressTracks, rendered)
		return wf.ProgressTrackStatus{}, rendered
	}
	submitJSON := func(tok string, v any) {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.Submit(runID, wf.Submission{Token: tok, Output: raw}); err != nil {
			t.Fatalf("Submit(%s): %v", tok, err)
		}
	}
	findUnit := func(ins []wf.Instruction, nodeKey string) wf.Instruction {
		t.Helper()
		for _, in := range ins {
			if strings.HasSuffix(in.Child, "["+nodeKey+"]") || in.Child == nodeKey {
				return in
			}
		}
		t.Fatalf("node %q not found in instructions %+v", nodeKey, ins)
		return wf.Instruction{}
	}

	hasUnit := func(ins []wf.Instruction, nodeKey string) bool {
		for _, in := range ins {
			if strings.HasSuffix(in.Child, "["+nodeKey+"]") || in.Child == nodeKey {
				return true
			}
		}
		return false
	}

	// Wave 1: T1 and T2 spawn (T3 waits on T1). Track is open + learning: 0/≥3.
	ins := mustNext()
	if len(ins) != 2 || hasUnit(ins, "T3") {
		t.Fatalf("initial Next = %d instructions, want 2 (T1, T2; not T3)", len(ins))
	}
	t1In := findUnit(ins, "T1")
	t2In := findUnit(ins, "T2")
	pt, rendered := mustTrack("tasks")
	if pt.Done != 0 || pt.Total != 3 || pt.Bounded || !pt.Learning || pt.ETAKnown {
		t.Fatalf("initial tasks track = %+v, want done=0 total=3 open learning no-eta", pt)
	}
	if !strings.Contains(rendered, "progress tasks: 0/≥3 (scope open, learning)") {
		t.Fatalf("initial RenderStatus missing open learning tasks line:\n%s", rendered)
	}

	// Settle T1 -> onTaskNodeSettled adds T1-land (ExpandRound=1); T3 stays blocked until T1-land settles.
	now = now.Add(60 * time.Second)
	submitJSON(t1In.Token, TaskWorkerResult{
		TaskID:            "T1",
		Worktree:          ".worktrees/super-auto/demo-t1",
		Branch:            "task-t1",
		Head:              "2222222222222222222222222222222222222222",
		IntegrationTree:   ".worktrees/super-auto/demo",
		IntegrationBranch: "super-auto/demo",
		SuiteCommand:      "true",
	})
	ins = mustNext()
	if hasUnit(ins, "T3") {
		t.Fatalf("T3 spawned before T1-land settled: dependency ordering broken")
	}
	t1LandIn := findUnit(ins, "T1-land")
	pt, rendered = mustTrack("tasks")
	if pt.Done != 1 || pt.Total != 4 || pt.Bounded || pt.AmendedDelta != 1 || !pt.Learning || pt.ETAKnown {
		t.Fatalf("after T1 track = %+v, want done=1 total=4 open learning amended=+1 no-eta", pt)
	}
	if !strings.Contains(rendered, "progress tasks: 1/≥4 (+1 added) (scope open, learning)") {
		t.Fatalf("after T1 RenderStatus:\n%s", rendered)
	}

	// Settle T1-land -> unblocks T3 (confirming dependency ordering under MaxExpandRounds=1).
	// Two nodes are now done (T1 + T1-land) while T2 and T3 are still open/expandable,
	// so tasks shows a provisional open-scope phase ETA while workers keep running.
	now = now.Add(20 * time.Second)
	submitJSON(t1LandIn.Token, LandTaskResult{TaskID: "T1", Landed: true})
	ins = mustNext()
	t3In := findUnit(ins, "T3")
	pt, rendered = mustTrack("tasks")
	if pt.Done != 2 || pt.Total != 4 || pt.Bounded || pt.Learning || !pt.ETAKnown || pt.ETALow <= 0 || pt.ETAHigh < pt.ETALow {
		t.Fatalf("after T1-land track = %+v, want done=2 total=4 open provisional ETA", pt)
	}
	if !strings.Contains(rendered, "progress tasks: 2/≥4 (scope open) · phase eta ") {
		t.Fatalf("after T1-land RenderStatus missing open-scope phase eta:\n%s", rendered)
	}

	// Settle T2 and T3 -> both add land-task nodes (round 1 == MaxExpandRounds=1).
	// No round-0 worker remains, so tasks flips to Bounded=true with an ETA range!
	now = now.Add(70 * time.Second)
	submitJSON(t2In.Token, TaskWorkerResult{
		TaskID:            "T2",
		Worktree:          ".worktrees/super-auto/demo-t2",
		Branch:            "task-t2",
		Head:              "3333333333333333333333333333333333333333",
		IntegrationTree:   ".worktrees/super-auto/demo",
		IntegrationBranch: "super-auto/demo",
		SuiteCommand:      "true",
	})
	now = now.Add(50 * time.Second)
	submitJSON(t3In.Token, TaskWorkerResult{
		TaskID:            "T3",
		Worktree:          ".worktrees/super-auto/demo-t3",
		Branch:            "task-t3",
		Head:              "4444444444444444444444444444444444444444",
		IntegrationTree:   ".worktrees/super-auto/demo",
		IntegrationBranch: "super-auto/demo",
		SuiteCommand:      "true",
	})
	ins = mustNext()
	if len(ins) != 1 || (!hasUnit(ins, "T2-land") && !hasUnit(ins, "T3-land")) {
		// land-task declares Writes: ["integration-branch"], so T2-land and T3-land serialize.
		t.Fatalf("after T2+T3 Next = %d instructions, want 1 serialized land-task (T2-land or T3-land)", len(ins))
	}
	pt, rendered = mustTrack("tasks")
	if pt.Done != 4 || pt.Total != 6 || !pt.Bounded || !pt.ETAKnown || pt.ETALow <= 0 || pt.ETAHigh < pt.ETALow {
		t.Fatalf("after all workers settled track = %+v, want done=4 total=6 bounded etaKnown=true", pt)
	}
	if !strings.Contains(rendered, "phase eta ") {
		t.Fatalf("bounded tail RenderStatus missing phase eta:\n%s", rendered)
	}

	// Finish both serialized land tasks -> graph exits and track disappears.
	now = now.Add(15 * time.Second)
	submitJSON(ins[0].Token, LandTaskResult{TaskID: "T2", Landed: true})
	ins = mustNext()
	if len(ins) != 1 {
		t.Fatalf("second land-task Next = %+v", ins)
	}
	now = now.Add(15 * time.Second)
	submitJSON(ins[0].Token, LandTaskResult{TaskID: "T3", Landed: true})
	ins = mustNext()
	if len(ins) != 1 || ins[0].Kind != wf.InstructionEnded {
		t.Fatalf("final Next = %+v, want InstructionEnded", ins)
	}
	st, err := e.Status(runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.ProgressTracks) != 0 {
		t.Fatalf("ended run still has ProgressTracks: %+v", st.ProgressTracks)
	}
}

func TestRoastScoutsBoundedProgressETA(t *testing.T) {
	t.Parallel()
	isolate(t)

	type (
		runRoast struct{}
		doneSt   struct{}
	)
	d := wf.New("roast-scouts-progress-harness")
	d.Param("slug")
	d.Param("repo")
	roastDef := Roast()
	sub := wf.NewSub[runRoast](d, roastDef, func(wf.Ctx) RoastInput {
		return RoastInput{
			SinglePass:  true,
			SkipJudging: true,
			Mode:        ModePR,
			Base:        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Head:        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			Target:      "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa..bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			Iteration:   1,
			Options:     Options{Autonomous: true},
		}
	})
	done := wf.NewTerminal[doneSt](d, wf.Success)
	sub.Exits(
		wf.OnExit[RoastConverged](sub.To(done, "converged")),
		wf.OnExit[RoastNotConverged](sub.To(done, "not-converged")),
		wf.OnExit[RoastCapped](sub.To(done, "capped")),
		wf.OnExit[RoastDegraded](sub.To(done, "degraded")),
	)

	repo := preflightReadyRepo(t, "main")
	reg := wf.NewAdapters()
	for _, rt := range []wf.AdapterRuntime{fsx.Runtime(fsx.Config{}), shell.Runtime(shell.Config{}), git.Runtime(git.Config{})} {
		if err := reg.Register(rt); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 27, 14, 0, 0, 0, time.UTC)
	stateDir := t.TempDir()
	e := wf.NewEngine(wf.FileJournal(stateDir), reg, wf.EngineOptions{
		Defs:      []*wf.Def{d},
		Assets:    skillsRootDir(t),
		Harness:   "claude",
		Workspace: repo,
		StateRoot: stateDir,
		RunID:     "roast-scouts-progress",
		RunDir:    func(r wf.RunID) string { return filepath.Join(stateDir, "runs", string(r)) },
		Clock:     func() time.Time { return now },
	})
	runID, err := e.Run(d, map[string]string{"slug": "demo", "repo": "."}, Options{Autonomous: true})
	if err != nil {
		t.Fatal(err)
	}

	// Drive past pre-scout steps to reach RoastScouts.
	var scoutIns []wf.Instruction
	for range 64 {
		ins, err := e.Next(runID, "")
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if len(ins) == 0 {
			continue
		}
		if strings.HasSuffix(ins[0].State, "RoastExplore") {
			raw, _ := json.Marshal(RoastExploreOut{Loaded: true})
			now = now.Add(10 * time.Second)
			if _, err := e.Submit(runID, wf.Submission{Token: ins[0].Token, Output: raw}); err != nil {
				t.Fatalf("Submit RoastExplore: %v", err)
			}
			continue
		}
		if strings.HasSuffix(ins[0].State, "RoastScoutRun") || strings.HasSuffix(ins[0].State, "RoastScoutRunOther") {
			scoutIns = ins
			break
		}
		t.Fatalf("unexpected instruction before RoastScouts: kind=%s state=%s cause=%s", ins[0].Kind, ins[0].State, ins[0].Cause)
	}
	if len(scoutIns) < 3 {
		st, _ := e.Status(runID)
		t.Fatalf("expected >= 3 scout lanes for bounded ETA test, got %d (status:\n%s)", len(scoutIns), wf.RenderStatus(st))
	}

	// Before 2 scouts finish: bounded + learning, no ETA yet.
	st, err := e.Status(runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.ProgressTracks) != 1 {
		t.Fatalf("initial RoastScouts ProgressTracks = %+v, want 1", st.ProgressTracks)
	}
	pt := st.ProgressTracks[0]
	if pt.Name != "roast-scouts" || !pt.Bounded || !pt.Learning || pt.ETAKnown || pt.Done != 0 || pt.Total != len(scoutIns) {
		t.Fatalf("initial roast-scouts track = %+v, want bounded learning 0/%d", pt, len(scoutIns))
	}

	emptyScoutRaw, _ := json.Marshal(RoastScoutAnswer{Findings: []RoastScoutFinding{}})
	// Finish scout 1 -> still learning (1/N).
	now = now.Add(45 * time.Second)
	if _, err := e.Submit(runID, wf.Submission{Token: scoutIns[0].Token, Output: emptyScoutRaw}); err != nil {
		t.Fatal(err)
	}
	st, err = e.Status(runID)
	if err != nil {
		t.Fatal(err)
	}
	if pt = st.ProgressTracks[0]; pt.Done != 1 || !pt.Learning || pt.ETAKnown {
		t.Fatalf("after 1 scout track = %+v, want done=1 learning=true etaKnown=false", pt)
	}

	// Finish scout 2 -> bounded ETA range appears while remaining scout(s) run!
	now = now.Add(60 * time.Second)
	if _, err := e.Submit(runID, wf.Submission{Token: scoutIns[1].Token, Output: emptyScoutRaw}); err != nil {
		t.Fatal(err)
	}
	st, err = e.Status(runID)
	if err != nil {
		t.Fatal(err)
	}
	pt = st.ProgressTracks[0]
	if pt.Done != 2 || pt.Total != len(scoutIns) || !pt.Bounded || pt.Learning || !pt.ETAKnown || pt.ETALow <= 0 || pt.ETAHigh < pt.ETALow {
		t.Fatalf("after 2 scouts track = %+v, want done=2/%d bounded etaKnown=true", pt, len(scoutIns))
	}
	if rendered := wf.RenderStatus(st); !strings.Contains(rendered, "progress roast-scouts: 2/") || !strings.Contains(rendered, "phase eta ") {
		t.Fatalf("RenderStatus missing bounded roast-scouts ETA:\n%s", rendered)
	}

	// Finish remaining scouts -> track clears once RoastScouts exits.
	for _, in := range scoutIns[2:] {
		now = now.Add(50 * time.Second)
		if _, err := e.Submit(runID, wf.Submission{Token: in.Token, Output: emptyScoutRaw}); err != nil {
			t.Fatal(err)
		}
	}
	ins, err := e.Next(runID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ins) != 1 || ins[0].Kind != wf.InstructionEnded {
		t.Fatalf("final Next = %+v, want InstructionEnded", ins)
	}
	st, err = e.Status(runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.ProgressTracks) != 0 {
		t.Fatalf("ended roast run still has ProgressTracks: %+v", st.ProgressTracks)
	}
}
