package superauto

// Owns: static and runtime enforcement that workflow definitions and packages
// are self-contained on embedded assets with zero live-checkout dependencies.

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	supercode "github.com/alepar/super-code"
	"github.com/alepar/super/fsx"
	"github.com/alepar/super/git"
	"github.com/alepar/super/shell"
	"github.com/alepar/super/wf"
	"github.com/alepar/super/wftest"
)

func TestNoCheckoutDeps(t *testing.T) {
	t.Parallel()
	wftest.CheckNoCheckoutDeps(
		t,
		"github.com/alepar/super-code",
		"github.com/alepar/super-code/go/cmd/super-code",
		"github.com/alepar/super-code/go/superauto",
		"github.com/alepar/super-code/go/internal/contain",
	)
}

func findSuperCodeAssetsInNonTestGo(t *testing.T, root string) []string {
	t.Helper()
	const forbidden = "SUPER_CODE_" + "ASSETS"
	var hits []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".worktrees", ".engine", ".super-code", "node_modules", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), forbidden) {
			rel, _ := filepath.Rel(root, p)
			hits = append(hits, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	slices.Sort(hits)
	return hits
}

func TestNoSuperCodeAssetsInNonTestGo(t *testing.T) {
	t.Parallel()
	if hits := findSuperCodeAssetsInNonTestGo(t, guardRepoRoot); len(hits) > 0 {
		t.Fatalf("non-test .go files must not reference SUPER_CODE_ASSETS: %v", hits)
	}
}

func TestNoSuperCodeAssetsInNonTestGoPlanted(t *testing.T) {
	t.Parallel()
	const forbidden = "SUPER_CODE_" + "ASSETS"
	planted := guardPlant(t, map[string]string{
		"embed.go":                   "package p\nconst x = \"" + forbidden + "\"\n",
		"go/superauto/bad.go":        "package superauto\n// " + forbidden + "\n",
		"go/superauto/ok_test.go":    "package superauto\nconst y = \"" + forbidden + "\"\n",
		"go/superauto/testdata/a.go": "package p\nconst z = \"" + forbidden + "\"\n",
	})
	got := findSuperCodeAssetsInNonTestGo(t, planted)
	want := []string{"embed.go", "go/superauto/bad.go"}
	if !slices.Equal(got, want) {
		t.Fatalf("planted hits = %v, want %v", got, want)
	}
}

func TestDefinitionsLintServedFromEmbeddedAssets(t *testing.T) {
	// Chdir into an empty temp directory to prove LintServed and asset
	// extraction have zero dependence on the working directory or checkout.
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	emptyDir := t.TempDir()
	if err := os.Chdir(emptyDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	for _, d := range []*wf.Def{SuperCode(), SuperRoast()} {
		if probs := d.LintServed(); len(probs) > 0 {
			var lines []string
			for _, p := range probs {
				lines = append(lines, p.Line())
			}
			t.Errorf("%s LintServed failed:\n%s", d.Name(), strings.Join(lines, "\n"))
		}
	}

	regs := Registrations()
	cfg := wf.MainConfig{Adapters: wf.NewAdapters(), Binary: "super-code", Defs: regs}
	for _, r := range regs {
		if probs := r.Def.LintServed(); len(probs) > 0 {
			t.Errorf("registration %s LintServed problems: %v", r.Def.Name(), probs)
		}
		for _, p := range r.Params {
			if p.Name == "skillsRoot" || p.Name == "assets" {
				t.Errorf("%s advertises asset root as parameter: %s", r.Def.Name(), p.Name)
			}
		}

		// Verify single *assetBundle per entry: `assets extract` extracts flat
		// with zero duplicate per-child bundle subdirectories.
		extractDir := filepath.Join(t.TempDir(), r.Def.Name())
		var out, er bytes.Buffer
		if code := wf.CLI(cfg, []string{"assets", "extract", "--def", r.Def.Name(), "--out", extractDir}, &out, &er); code != 0 {
			t.Fatalf("assets extract --def %s failed (%d): %s%s", r.Def.Name(), code, out.String(), er.String())
		}
		if _, err := os.Stat(filepath.Join(extractDir, "scratch.tmpl.md")); err != nil {
			t.Errorf("%s assets extract did not extract flat scratch.tmpl.md: %v", r.Def.Name(), err)
		}
		for _, unexpectedSub := range []string{r.Def.Name(), "finish", "super-roast-nomcp", "super-roast-design"} {
			if _, err := os.Stat(filepath.Join(extractDir, unexpectedSub)); err == nil {
				t.Errorf("%s assets extract created nested bundle subdir %q (multiple assetBundles declared)", r.Def.Name(), unexpectedSub)
			}
		}
	}
}

func TestSkillVersionAlwaysMatchesEmbeddedVersion(t *testing.T) {
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	for _, rc := range []wf.RunContext{
		{},
		{Assets: "/nonexistent/assets", Workspace: "/nonexistent/ws", Now: time.Now().UTC()},
	} {
		v, err := deriveSkillVersion(rc)
		if err != nil || v != supercode.Version {
			t.Fatalf("deriveSkillVersion(%+v) = %q, %v; want %q, nil", rc, v, err, supercode.Version)
		}
	}

	ws := gitRepo(t, "trunk")
	got, code, er := derive(t, ws, EntrySuperCode, "goal=g", "suite-command=c")
	if code != 0 {
		t.Fatalf("derive default: exit %d: %s", code, er)
	}
	if got["skillVersion"] != supercode.Version || got["pluginRef"] != "v"+supercode.Version || got["pluginRepo"] != DefaultPluginRepo {
		t.Fatalf("default asset metadata = %v; want embedded version %s", got, supercode.Version)
	}
	for _, key := range []string{"skillsRoot", "assets"} {
		if _, ok := got[key]; ok {
			t.Errorf("asset root journaled as param %s", key)
		}
	}

	// Even when CLI --assets override is passed (warning mode) with a bare dir,
	// skillVersion remains pinned to supercode.Version.
	overrideDir := skillsRootDir(t)
	state := t.TempDir()
	cfg := wf.MainConfig{Adapters: wf.NewAdapters(), Binary: "super-code", Defs: []wf.Registration{registration(t, EntrySuperCode)}}
	var outBuf, errBuf bytes.Buffer
	exitCode := wf.CLI(cfg, []string{
		"run", EntrySuperCode,
		"--state-dir", state,
		"--workspace", ws,
		"--harness", "claude",
		"--assets", overrideDir,
		"--param", "goal=g",
		"--param", "suite-command=c",
	}, &outBuf, &errBuf)
	if exitCode != 0 {
		t.Fatalf("run with --assets override failed (%d): %s", exitCode, errBuf.String())
	}
	runID := wf.RunID(strings.TrimSpace(outBuf.String()))
	records, err := wf.ReadJournal(state, runID)
	if err != nil || len(records) == 0 {
		t.Fatalf("read journal: %v", err)
	}
	var started wf.RunStartedData
	if err := json.Unmarshal(records[0].Data, &started); err != nil {
		t.Fatal(err)
	}
	if started.Params["skillVersion"] != supercode.Version || started.Params["pluginRef"] != "v"+supercode.Version {
		t.Fatalf("override asset metadata = %v; want embedded version %s", started.Params, supercode.Version)
	}
}

func TestMemAssetsStructuralHashIgnoresProseEdits(t *testing.T) {
	t.Parallel()
	buildSynthetic := func(body string) *wf.Def {
		type (
			Ask  struct{}
			Done struct{}
		)
		d := wf.New("synthetic-mem-assets")
		assets := wftest.MemAssets(d, map[string]string{
			"prompt.tmpl.md": body,
		})
		ask := wf.NewAgent[Ask, bool](d).Dispatch(wf.ModelTier(wf.TierLight))
		done := wf.NewTerminal[Done](d, wf.Success)
		edge := ask.To(done, "done")
		ask.Spec(
			tieredPromptTemplate("ask", assets.File("prompt.tmpl.md")),
			wf.Attempts(1, edge).OnClass(wf.Blocked, edge),
		)
		ask.Then(edge)
		return d
	}

	d1 := buildSynthetic("First wording of prompt using {{SCRATCH}}.\n")
	d2 := buildSynthetic("Updated wording of prompt using {{SCRATCH}}.\n")
	if ps := d1.Lint(); len(ps) > 0 {
		t.Fatalf("d1.Lint: %v", ps)
	}
	if ps := d2.Lint(); len(ps) > 0 {
		t.Fatalf("d2.Lint: %v", ps)
	}
	if d1.Hash() != d2.Hash() {
		t.Fatalf("structural Def.Hash() changed across raw asset prose edit: %s != %s", d1.Hash(), d2.Hash())
	}
	if wf.Inspect(d1).Assets["prompt.tmpl.md"] == wf.Inspect(d2).Assets["prompt.tmpl.md"] {
		t.Fatalf("expected asset content digest in DefView.Assets to change across prose edits")
	}
}

func TestEmbeddedAssetsMaterializeHandoffStopAndCritiqueCards(t *testing.T) {
	// Proves real runtime execution of materialized handoff, stop-run-processes,
	// and critique-profiles cards strictly under <RunDir>/assets/<digest>/ with
	// empty cwd and zero external checkout.
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	realAdapters := func() *wf.Adapters {
		a := wf.NewAdapters()
		for _, rt := range []wf.AdapterRuntime{
			fsx.Runtime(fsx.Config{}),
			shell.Runtime(shell.Config{}),
			git.Runtime(git.Config{}),
		} {
			if err := a.Register(rt); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}

	// 1. Materialized critique-profiles directory + all 6 hazard cards in ProductCritique prompt.
	t.Run("critique_profiles_materialized", func(t *testing.T) {
		type (
			Run                     struct{}
			Done                    struct{}
			PostProductCritiqueDone struct{}
		)
		d := wf.New("critique-mat-harness")
		assets := d.Assets(supercode.AssetsFS, "skills")
		child := wf.Typed[PostProductCritiqueInput, PostProductCritiqueResult](postProductCritiqueChild(assets))
		sub := wf.NewSub[Run](d, child, func(wf.Ctx) PostProductCritiqueInput {
			return PostProductCritiqueInput{
				CritiqueMode:        DepthStandard,
				Goal:                "verify materialized critique cards",
				IntegrationWorktree: ".worktrees/super-code/mat",
				IntegrationBranch:   "super-code/mat",
				SpecPath:            "docs/super-code/specs/mat/mat-design.md",
				FullSpecPath:        ".worktrees/super-code/mat/docs/super-code/specs/mat/mat-design.md",
				SuiteCommand:        "true",
			}
		})
		done := wf.NewTerminal[Done](d, wf.Success)
		sub.Exits(wf.OnExit[PostProductCritiqueDone](sub.To(done, "done")))

		ws := gitRepo(t, "main")
		runDir := t.TempDir()
		e := wf.NewEngine(wf.MemJournal(), realAdapters(), wf.EngineOptions{
			Defs:               []*wf.Def{d},
			Workspace:          ws,
			RunDir:             func(wf.RunID) string { return runDir },
			SkipModelDiscovery: true,
		})
		runID, err := e.Run(d, nil, nil)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		ins, err := e.Next(runID, "")
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if len(ins) != 1 || ins[0].Kind != wf.InstructionAgent {
			t.Fatalf("expected 1 agent instruction, got %+v", ins)
		}
		assetsBase := filepath.Join(runDir, "assets")
		if !strings.Contains(ins[0].Prompt, assetsBase) {
			t.Fatalf("ProductCritique prompt does not reference materialized <RunDir>/assets path %q", assetsBase)
		}
		entries, err := os.ReadDir(assetsBase)
		if err != nil || len(entries) != 1 {
			t.Fatalf("expected 1 content-addressed dir under %s, got %v (err=%v)", assetsBase, entries, err)
		}
		cardsDir := filepath.Join(assetsBase, entries[0].Name(), "super-code", "critique-profiles")
		di, err := os.Stat(cardsDir)
		if err != nil || !di.IsDir() {
			t.Fatalf("materialized critique-profiles dir missing: %v", err)
		}
		if perm := di.Mode().Perm(); perm != 0o700 {
			t.Errorf("critique-profiles dir perm = %04o, want 0700", perm)
		}
		for _, card := range []string{"agent-skill.md", "cli.md", "docs.md", "library-sdk.md", "tui.md", "web-pwa.md"} {
			gotBytes, err := os.ReadFile(filepath.Join(cardsDir, card))
			if err != nil {
				t.Fatalf("read materialized card %s: %v", card, err)
			}
			fi, err := os.Stat(filepath.Join(cardsDir, card))
			if err != nil {
				t.Fatal(err)
			}
			if perm := fi.Mode().Perm(); perm != 0o500 {
				t.Errorf("card %s perm = %04o, want 0500", card, perm)
			}
			wantBytes, err := fs.ReadFile(supercode.AssetsFS, "skills/super-code/critique-profiles/"+card)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotBytes, wantBytes) {
				t.Errorf("materialized card %s differs from embedded copy", card)
			}
		}
	})

	// 2. Real execution of materialized handoff and stop-run-processes scripts via Finish.
	t.Run("handoff_and_stop_run_processes_executed", func(t *testing.T) {
		ws := gitRepo(t, "main")
		wtRel := ".worktrees/super-code/mat-test"
		wtAbs := filepath.Join(ws, wtRel)
		if out, err := exec.Command("git", "-C", ws, "worktree", "add", "-b", "super-code/mat-test", wtAbs, "main").CombinedOutput(); err != nil {
			t.Fatalf("git worktree add: %v\n%s", err, out)
		}
		if err := os.WriteFile(filepath.Join(wtAbs, "feature.txt"), []byte("ok\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, argv := range [][]string{
			{"git", "-C", wtAbs, "add", "feature.txt"},
			{"git", "-C", wtAbs, "commit", "-m", "feat"},
		} {
			if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %v\n%s", argv, err, out)
			}
		}
		tipOut, err := exec.Command("git", "-C", wtAbs, "rev-parse", "HEAD").Output()
		if err != nil {
			t.Fatal(err)
		}
		tip := strings.TrimSpace(string(tipOut))

		buildWrapper := func(in FinishInput) *wf.Def {
			type (
				Run  struct{}
				Done struct{}
			)
			d := wf.New("finish-mat-harness")
			assets := d.Assets(supercode.AssetsFS, "skills")
			d.Param(CoordinatorParam)
			d.Param(CoordinatorSourceParam)
			d.Param(HandoffParam)
			fin := wf.NewSub[Run](d, finishChild(assets), func(wf.Ctx) FinishInput { return in })
			done := wf.NewTerminal[Done](d, wf.Success)
			fin.Exits(
				wf.OnExit[FinishDone](fin.To(done, "done")),
				wf.OnExit[FinishStalled](fin.To(done, "stalled")),
			)
			return d
		}

		// 2a: HandOff executes materialized bash <RunDir>/assets/<digest>/super-code/scripts/handoff
		captureFile := filepath.Join(t.TempDir(), "handoff-captured.txt")
		handoffMsg := "branch super-code/mat-test ready at " + tip + "\n"
		dHandoff := buildWrapper(FinishInput{
			Assessment:   ReadinessAssessment{Ready: true},
			HandoffMsg:   handoffMsg,
			Branch:       "super-code/mat-test",
			BaseBranch:   "main",
			WorktreePath: wtRel,
			Tip:          tip,
		})
		runDir1 := t.TempDir()
		e1 := wf.NewEngine(wf.MemJournal(), realAdapters(), wf.EngineOptions{
			Defs:               []*wf.Def{dHandoff},
			Workspace:          ws,
			RunDir:             func(wf.RunID) string { return runDir1 },
			SkipModelDiscovery: true,
		})
		id1, err := e1.Run(dHandoff, map[string]string{
			CoordinatorParam:       "coord-seat-1",
			CoordinatorSourceParam: "test",
			HandoffParam:           `printf '%s\n' "$SUPER_COORDINATOR" > ` + captureFile + ` && cat >> ` + captureFile,
		}, nil)
		if err != nil {
			t.Fatalf("handoff Run: %v", err)
		}
		ins1, err := e1.Next(id1, "")
		if err != nil {
			t.Fatalf("handoff Next: %v", err)
		}
		if len(ins1) != 1 || ins1[0].Kind != wf.InstructionEnded {
			t.Fatalf("handoff expected ended instruction, got %+v", ins1)
		}
		captured, err := os.ReadFile(captureFile)
		if err != nil {
			t.Fatalf("handoff did not write capture file: %v", err)
		}
		if got, want := string(captured), "coord-seat-1\n"+handoffMsg; got != want {
			t.Fatalf("captured handoff = %q, want %q", got, want)
		}

		// 2b: Discard executes materialized bash <RunDir>/assets/<digest>/super-code/scripts/stop-run-processes (+ --check)
		dDiscard := buildWrapper(FinishInput{
			Assessment:   ReadinessAssessment{Ready: true},
			HandoffMsg:   handoffMsg,
			Branch:       "super-code/mat-test",
			BaseBranch:   "main",
			WorktreePath: wtRel,
			Tip:          tip,
		})
		runDir2 := t.TempDir()
		j2 := wf.MemJournal()
		e2 := wf.NewEngine(j2, realAdapters(), wf.EngineOptions{
			Defs:               []*wf.Def{dDiscard},
			Workspace:          ws,
			RunDir:             func(wf.RunID) string { return runDir2 },
			SkipModelDiscovery: true,
		})
		id2, err := e2.Run(dDiscard, nil, nil)
		if err != nil {
			t.Fatalf("discard Run: %v", err)
		}
		ins2, err := e2.Next(id2, "")
		if err != nil || len(ins2) != 1 || ins2[0].Kind != wf.InstructionHumanGate {
			t.Fatalf("expected Menu gate, got %+v (err=%v)", ins2, err)
		}
		if err := e2.Answer(id2, ins2[0].State, string(MenuDiscard)); err != nil {
			t.Fatalf("Answer MenuDiscard: %v", err)
		}
		ins2, err = e2.Next(id2, "")
		if err != nil || len(ins2) != 1 || ins2[0].Kind != wf.InstructionHumanGate {
			t.Fatalf("expected ConfirmDiscard gate, got %+v (err=%v)", ins2, err)
		}
		if err := e2.Answer(id2, ins2[0].State, string(ConfirmTyped)); err != nil {
			t.Fatalf("Answer ConfirmTyped: %v", err)
		}
		ins2, err = e2.Next(id2, "")
		if err != nil {
			t.Fatalf("discard final Next: %v", err)
		}
		if len(ins2) != 1 || ins2[0].Kind != wf.InstructionEnded {
			t.Fatalf("discard expected ended instruction, got %+v", ins2)
		}
		entries, err := os.ReadDir(filepath.Join(runDir2, "assets"))
		if err != nil || len(entries) != 1 {
			t.Fatalf("expected 1 materialized assets dir under %s, got %v (err=%v)", runDir2, entries, err)
		}
		matScriptsDir := filepath.Join(runDir2, "assets", entries[0].Name(), "super-code", "scripts")
		for _, script := range []string{"handoff", "stop-run-processes"} {
			p := filepath.Join(matScriptsDir, script)
			fi, err := os.Stat(p)
			if err != nil {
				t.Fatalf("materialized script %s missing: %v", script, err)
			}
			if perm := fi.Mode().Perm(); perm != 0o500 {
				t.Errorf("materialized script %s perm = %04o, want 0500", script, perm)
			}
			gotBytes, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			wantBytes, err := fs.ReadFile(supercode.AssetsFS, "skills/super-code/scripts/"+script)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotBytes, wantBytes) {
				t.Errorf("materialized script %s differs from embedded copy", script)
			}
		}
		// Verify the journal recorded real execution of materialized stop-run-processes.
		// On host /proc it exits 0 (removing the worktree); in user-namespaced
		// containers where host /proc entries are unreadable it exits 4 (unknown)
		// and Finish safely skips worktree removal.
		unlock, err := j2.Lock(id2)
		if err != nil {
			t.Fatalf("lock discard journal: %v", err)
		}
		recs, err := j2.Records(id2)
		unlock()
		if err != nil {
			t.Fatalf("read discard journal: %v", err)
		}
		stopPath := filepath.Join(matScriptsDir, "stop-run-processes")
		sawStopExec := false
		for _, r := range recs {
			if strings.Contains(string(r.Data), stopPath) {
				sawStopExec = true
				break
			}
		}
		if !sawStopExec {
			t.Errorf("discard journal never recorded materialized stop-run-processes path %q", stopPath)
		}
	})
}
