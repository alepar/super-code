package superauto

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super/form"
	"github.com/alepar/super/wf"
)

func TestSpwUjpu_DesignAndDesignRefineRefuseDirtyWorktree(t *testing.T) {
	t.Parallel()
	isolate(t)

	repo := preflightReadyRepo(t, "main")
	def := SuperCode()
	x, _ := newWave1Engine(t, def, repo)
	slug := "ujpu-design-dirty"

	runID, err := x.Run(def, map[string]string{
		"goal":               "Ship app.txt",
		"slug":               slug,
		"base":               "main",
		"repo":               ".",
		DesignRoastParam:     string(DepthQuick),
		ProductCritiqueParam: string(DepthOff),
		CodeRoastParam:       string(DepthOff),
		SpecOracleParam:      string(DepthOff),
		"suite-command":      "true",
	}, Options{Autonomous: true, SkipProductCritique: true, SkipCodeRoast: true, SkipSpecOracle: true})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	intWT := filepath.Join(repo, ".worktrees/super-code", slug)
	specRel := "docs/super-code/specs/" + slug + "/design.md"
	var sawDesignRefusal, sawRefineRefusal, scoutSent bool

	for range 180 {
		ins, err := x.Next(runID, "")
		if err != nil {
			t.Fatalf("next: %v", err)
		}
		if len(ins) == 0 {
			continue
		}
		if ins[0].Kind == wf.InstructionEnded {
			break
		}
		for _, in := range ins {
			switch in.Kind {
			case wf.InstructionHumanGate:
				if err := x.Answer(runID, in.State, "coordinator"); err != nil {
					t.Fatalf("answer gate %s: %v", in.State, err)
				}
			case wf.InstructionAgent:
				switch {
				case in.State == "OrientScope":
					if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: passThroughOrientScopeJSON()}); err != nil {
						t.Fatalf("submit OrientScope: %v", err)
					}
				case in.State == "Design":
					specAbs := filepath.Join(intWT, specRel)
					if err := os.MkdirAll(filepath.Dir(specAbs), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(specAbs, []byte("# Spec v1\n"), 0o644); err != nil {
						t.Fatal(err)
					}
					raw, _ := json.Marshal(map[string]any{
						"specPath": specRel,
						"summary":  "Ship app.txt",
						"tasks":    []map[string]any{{"id": "T1", "title": "t1", "goal": "g1", "paths": []string{"app.txt"}}},
					})
					if !sawDesignRefusal {
						sub, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
						if err != nil {
							t.Fatalf("submit dirty Design: %v", err)
						}
						if len(sub.Refusal) == 0 || !strings.Contains(strings.Join(sub.Refusal, " "), "clean-worktree") {
							t.Fatalf("expected clean-worktree refusal on dirty Design, got %+v", sub)
						}
						sawDesignRefusal = true
						continue
					}
					_ = commitReviewFile(t, intWT, specRel, "# Spec v1\n", "commit initial spec")
					sub, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
					if err != nil || len(sub.Refusal) > 0 {
						t.Fatalf("submit clean Design: err=%v refusal=%v", err, sub.Refusal)
					}
				case in.State == "DesignTrim":
					if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: passThroughDesignTrim(t, in)}); err != nil {
						t.Fatalf("submit DesignTrim: %v", err)
					}
				case strings.HasSuffix(in.State, "RoastExplore"):
					if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: json.RawMessage(`{"loaded":true,"filesRead":["design.md"]}`)}); err != nil {
						t.Fatalf("submit RoastExplore: %v", err)
					}
				case strings.HasSuffix(in.State, "RoastScoutRun"):
					var raw json.RawMessage
					if !scoutSent {
						scoutSent = true
						raw = json.RawMessage(`{"findings":[{"claim":"missing detail","location":"` + specRel + `:1","paths":["` + specRel + `"],"category":"completeness","external":false,"evidence":"v1 omits detail"}]}`)
					} else {
						raw = json.RawMessage(`{"findings":[]}`)
					}
					if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
						t.Fatalf("submit RoastScoutRun: %v", err)
					}
				case strings.HasSuffix(in.State, "RoastDedupe"):
					if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: json.RawMessage(`{"groups":[{"ids":[1],"suggestedSeverity":"Blocking","rank":1}]}`)}); err != nil {
						t.Fatalf("submit RoastDedupe: %v", err)
					}
				case strings.HasSuffix(in.State, "RoastReport"):
					raw := json.RawMessage(`{"verdict":"Blocking","qualifiers":[],"confirmed":[{"severity":"Blocking","location":"` + specRel + `:1","claim":"missing detail","evidence":"v1 omits detail"}],"rejected":[],"nits":[],"escalations":[],"seatAgreement":"not available"}`)
					if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
						t.Fatalf("submit RoastReport: %v", err)
					}
				case in.State == "DesignRefine":
					// Reproduce superauto-b7c932622674: leave modified spec uncommitted first.
					specAbs := filepath.Join(intWT, specRel)
					if err := os.WriteFile(specAbs, []byte("# Spec v2 (uncommitted)\n"), 0o644); err != nil {
						t.Fatal(err)
					}
					raw, _ := json.Marshal(map[string]any{
						"specPath": specRel,
						"summary":  "Refined spec",
						"tasks":    []map[string]any{{"id": "T1", "title": "t1", "goal": "g1", "paths": []string{"app.txt"}}},
					})
					if !sawRefineRefusal {
						sub, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
						if err != nil {
							t.Fatalf("submit dirty DesignRefine: %v", err)
						}
						joined := strings.Join(sub.Refusal, " ")
						if len(sub.Refusal) == 0 || !strings.Contains(joined, "clean-worktree") || !strings.Contains(joined, specRel) {
							t.Fatalf("expected clean-worktree refusal naming %s on dirty DesignRefine, got %+v", specRel, sub)
						}
						sawRefineRefusal = true
						continue
					}
					_ = commitReviewFile(t, intWT, specRel, "# Spec v2 (committed)\n", "commit refined spec")
					sub, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
					if err != nil || len(sub.Refusal) > 0 {
						t.Fatalf("submit clean DesignRefine: err=%v refusal=%v", err, sub.Refusal)
					}
				case strings.HasSuffix(in.State, "TaskWorker"):
					tw := filepath.Join(repo, strings.TrimSpace(in.Inputs["WORKTREE"]))
					head := commitReviewFile(t, tw, "app.txt", "ok\n", "add app.txt")
					raw, _ := json.Marshal(TaskWorkerOutput{Head: head, TestsPassed: true, Summary: "done"})
					if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
						t.Fatalf("submit TaskWorker: %v", err)
					}
				default:
					t.Fatalf("unexpected state %q", in.State)
				}
			}
		}
	}

	if !sawDesignRefusal {
		t.Errorf("expected Design dirty-worktree submission refusal")
	}
	if !sawRefineRefusal {
		t.Errorf("expected DesignRefine dirty-worktree submission refusal")
	}
}

func TestSpwUjpu_VerifyRecoverRefusesDirtyWorktree(t *testing.T) {
	t.Parallel()
	isolate(t)

	repo := preflightReadyRepo(t, "main")
	def := SuperCode()
	x, stateDir := newWave1Engine(t, def, repo)
	slug := "ujpu-recover-dirty"

	runID, err := x.Run(def, map[string]string{
		"goal":               "Ship app.go",
		"slug":               slug,
		"base":               "main",
		"repo":               ".",
		DesignRoastParam:     string(DepthOff),
		ProductCritiqueParam: string(DepthOff),
		CodeRoastParam:       string(DepthOff),
		SpecOracleParam:      string(DepthOff),
		"suite-command":      "grep -q PASS_TOKEN app.go",
	}, Options{Autonomous: true, SkipPlanRoast: true, SkipProductCritique: true, SkipCodeRoast: true, SkipSpecOracle: true})
	if err != nil {
		t.Fatal(err)
	}

	intWT := filepath.Join(repo, ".worktrees/super-code", slug)
	var ended, sawRecoverRefusal bool
	var endOutcome wf.Outcome

	for range 160 {
		ins, err := x.Next(runID, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(ins) == 0 {
			continue
		}
		if ins[0].Kind == wf.InstructionEnded {
			ended = true
			endOutcome = ins[0].Outcome
			break
		}
		for _, in := range ins {
			switch in.Kind {
			case wf.InstructionHumanGate:
				_ = x.Answer(runID, in.State, "coordinator")
			case wf.InstructionAgent:
				switch {
				case in.State == "OrientScope":
					_, _ = x.Submit(runID, wf.Submission{Token: in.Token, Output: passThroughOrientScopeJSON()})
				case in.State == "Design":
					specRel := "docs/super-code/specs/" + slug + "/design.md"
					_ = commitReviewFile(t, intWT, specRel, "# Spec\n", "add spec")
					raw, _ := json.Marshal(map[string]any{
						"specPath": specRel,
						"summary":  "Ship app.go",
						"tasks":    []map[string]any{{"id": "T1", "title": "t1", "goal": "g1", "paths": []string{"app.go"}}},
					})
					_, _ = x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
				case in.State == "DesignTrim":
					_, _ = x.Submit(runID, wf.Submission{Token: in.Token, Output: passThroughDesignTrim(t, in)})
				case strings.HasSuffix(in.State, "TaskWorker"):
					tw := filepath.Join(repo, strings.TrimSpace(in.Inputs["WORKTREE"]))
					head := commitReviewFile(t, tw, "app.go", "package app\n", "add app.go")
					raw, _ := json.Marshal(TaskWorkerOutput{Head: head, TestsPassed: true, Summary: "done"})
					_, _ = x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
				case in.State == "VerifyRecover":
					stray := filepath.Join(intWT, "stray-debug.tmp")
					if !sawRecoverRefusal {
						head := commitReviewFile(t, intWT, "app.go", "package app\n// PASS_TOKEN\n", "fix app.go")
						if err := os.WriteFile(stray, []byte("leftover\n"), 0o644); err != nil {
							t.Fatal(err)
						}
						raw, _ := json.Marshal(VerifyRecoverOutput{Head: head, TestsPassed: true, Summary: "fixed"})
						sub, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
						if err != nil {
							t.Fatalf("submit dirty VerifyRecover: %v", err)
						}
						joined := strings.Join(sub.Refusal, " ")
						if len(sub.Refusal) == 0 || !strings.Contains(joined, "clean-worktree") || !strings.Contains(joined, "stray-debug.tmp") {
							t.Fatalf("expected clean-worktree refusal naming stray-debug.tmp, got %+v", sub)
						}
						sawRecoverRefusal = true
						continue
					}
					if err := os.Remove(stray); err != nil {
						t.Fatal(err)
					}
					head := testGitCmd(t, intWT, "rev-parse", "HEAD")
					raw, _ := json.Marshal(VerifyRecoverOutput{Head: head, TestsPassed: true, Summary: "fixed and cleaned"})
					sub, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
					if err != nil || len(sub.Refusal) > 0 {
						t.Fatalf("submit clean VerifyRecover: err=%v refusal=%v", err, sub.Refusal)
					}
				default:
					t.Fatalf("unexpected state %q", in.State)
				}
			}
		}
	}

	if !sawRecoverRefusal {
		t.Fatalf("expected VerifyRecover dirty-worktree refusal")
	}
	facts, assess, _ := readWave1Assessment(t, stateDir, runID)
	if !ended || endOutcome != wf.Success || !assess.Ready || !facts.SuiteGreen {
		t.Fatalf("expected clean recovery to pass VerifySuite and end Success/Ready: ended=%v outcome=%v ready=%v suiteGreen=%v reasons=%v",
			ended, endOutcome, assess.Ready, facts.SuiteGreen, assess.Reasons)
	}
}

func TestSpwUjpu_VerifySuiteFailsFastWhenAlreadyDirty(t *testing.T) {
	t.Parallel()
	isolate(t)

	t.Run("verifySuiteScript_skips_command_when_worktree_dirty", func(t *testing.T) {
		t.Parallel()
		c := newScriptRepo(t)
		c.write("docs/spec-trim-1.md", "uncommitted spec\n")
		marker := filepath.Join(t.TempDir(), "suite-actually-ran")
		receiptPath := filepath.Join(t.TempDir(), "records", "suite-receipt.json")

		cmd := exec.Command("bash", "-c", verifySuiteScript, "verify-suite", fmt.Sprintf("touch %q && exit 0", marker), receiptPath)
		cmd.Dir = c.dir
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected non-zero exit on dirty worktree, got 0\n%s", string(out))
		}
		if _, statErr := os.Stat(marker); statErr == nil {
			t.Fatalf("suite command must NOT run when worktree is already dirty (marker %s was created)", marker)
		}
		if !strings.Contains(string(out), "refused to run on dirty or invalid worktree") || !strings.Contains(string(out), "docs/spec-trim-1.md") {
			t.Errorf("expected refusal message naming docs/spec-trim-1.md in output:\n%s", string(out))
		}
		rawReceipt, err := os.ReadFile(receiptPath)
		if err != nil {
			t.Fatalf("read receipt: %v", err)
		}
		rr, err := ParseSuiteReceiptFile(string(rawReceipt))
		if err != nil {
			t.Fatalf("parse receipt file: %v", err)
		}
		m, err := ParseSuiteReceipt(rr)
		if err != nil {
			t.Fatalf("parse measurement: %v", err)
		}
		if m.Status != "invalid" || m.Before.Client.Clean || m.DurationMs != 0 || !isSuitePreDirty(rr) {
			t.Fatalf("unexpected measurement: %+v (isSuitePreDirty=%v)", m, isSuitePreDirty(rr))
		}
	})

	t.Run("workflow_routes_pre_dirty_verify_suite_directly_to_assess_invalid", func(t *testing.T) {
		t.Parallel()
		repo := preflightReadyRepo(t, "main")
		def := SuperCode()
		x, stateDir := newWave1Engine(t, def, repo)
		slug := "ujpu-predirty-suite"
		marker := filepath.Join(t.TempDir(), "suite-should-not-run")

		runID, err := x.Run(def, map[string]string{
			"goal":               "Ship app.txt",
			"slug":               slug,
			"base":               "main",
			"repo":               ".",
			DesignRoastParam:     string(DepthOff),
			ProductCritiqueParam: string(DepthOff),
			CodeRoastParam:       string(DepthOff),
			SpecOracleParam:      string(DepthOff),
			"suite-command":      fmt.Sprintf("touch %q && exit 0", marker),
		}, Options{Autonomous: true, SkipPlanRoast: true, SkipProductCritique: true, SkipCodeRoast: true, SkipSpecOracle: true})
		if err != nil {
			t.Fatal(err)
		}

		intWT := filepath.Join(repo, ".worktrees/super-code", slug)
		var ended bool
		var endOutcome wf.Outcome
		for range 160 {
			ins, err := x.Next(runID, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(ins) == 0 {
				continue
			}
			if ins[0].Kind == wf.InstructionEnded {
				ended = true
				endOutcome = ins[0].Outcome
				break
			}
			for _, in := range ins {
				switch in.Kind {
				case wf.InstructionHumanGate:
					_ = x.Answer(runID, in.State, "coordinator")
				case wf.InstructionAgent:
					switch {
					case in.State == "OrientScope":
						_, _ = x.Submit(runID, wf.Submission{Token: in.Token, Output: passThroughOrientScopeJSON()})
					case in.State == "Design":
						specRel := "docs/super-code/specs/" + slug + "/design.md"
						_ = commitReviewFile(t, intWT, specRel, "# Spec\n", "add spec")
						raw, _ := json.Marshal(map[string]any{
							"specPath": specRel,
							"summary":  "Ship app.txt",
							"tasks":    []map[string]any{{"id": "T1", "title": "t1", "goal": "g1", "paths": []string{"app.txt"}}},
						})
						_, _ = x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
					case in.State == "DesignTrim":
						_, _ = x.Submit(runID, wf.Submission{Token: in.Token, Output: passThroughDesignTrim(t, in)})
					case strings.HasSuffix(in.State, "TaskWorker"):
						tw := filepath.Join(repo, strings.TrimSpace(in.Inputs["WORKTREE"]))
						head := commitReviewFile(t, tw, "app.txt", "ok\n", "add app.txt")
						// Simulate an untracked file left in the integration worktree before VerifySuite.
						if err := os.WriteFile(filepath.Join(intWT, "uncommitted-spec.md"), []byte("dirty\n"), 0o644); err != nil {
							t.Fatal(err)
						}
						raw, _ := json.Marshal(TaskWorkerOutput{Head: head, TestsPassed: true, Summary: "done"})
						_, _ = x.Submit(runID, wf.Submission{Token: in.Token, Output: raw})
					case in.State == "VerifyRecover":
						t.Fatalf("VerifyRecover must NOT be invoked when VerifySuite fails fast on a pre-dirty worktree")
					default:
						t.Fatalf("unexpected state %q", in.State)
					}
				}
			}
		}

		if _, statErr := os.Stat(marker); statErr == nil {
			t.Fatalf("suite command must NOT have executed on pre-dirty worktree")
		}
		if !ended || endOutcome != wf.Partial {
			t.Fatalf("ended=%v outcome=%v, want true / Partial", ended, endOutcome)
		}
		facts, assess, _ := readWave1Assessment(t, stateDir, runID)
		if facts.SuiteGreen || assess.Ready || !strings.Contains(facts.SuiteError, "measurement invalid") || !strings.Contains(facts.SuiteError, "uncommitted-spec.md") {
			t.Errorf("expected invalid measurement naming uncommitted-spec.md, got SuiteGreen=%v Ready=%v SuiteError=%q",
				facts.SuiteGreen, assess.Ready, facts.SuiteError)
		}
	})
}

func TestSpw4vud_LineRegionSeparationAvoidsHubTransitiveExplosion(t *testing.T) {
	t.Parallel()
	pAuth := form.MustParse[form.RepoPath]("internal/auth/auth.go")
	pBill := form.MustParse[form.RepoPath]("internal/billing/bill.go")
	pHub := form.MustParse[form.RepoPath]("internal/server/hub.go")

	findings := []ReportFinding{
		{
			FindingID: "F1",
			Severity:  SeverityBlocking,
			Location:  "internal/server/hub.go:15",
			Paths:     []form.Of[form.RepoPath]{pAuth, pHub},
			Lines: []FindingLines{
				{Path: pAuth, Start: 10, End: 25},
				{Path: pHub, Start: 12, End: 22},
			},
			Claim:    "auth wiring bug",
			Evidence: "ev1",
		},
		{
			FindingID: "F2",
			Severity:  SeverityBlocking,
			Location:  "internal/server/hub.go:35",
			Paths:     []form.Of[form.RepoPath]{pHub},
			Lines:     []FindingLines{{Path: pHub, Start: 35, End: 45}},
			Claim:     "nearby auth middleware bug",
			Evidence:  "ev2",
		},
		{
			FindingID: "F3",
			Severity:  SeverityShouldFix,
			Location:  "internal/server/hub.go:310",
			Paths:     []form.Of[form.RepoPath]{pBill, pHub},
			Lines: []FindingLines{
				{Path: pBill, Start: 50, End: 70},
				{Path: pHub, Start: 305, End: 320},
			},
			Claim:    "billing handler bug",
			Evidence: "ev3",
		},
	}

	groups, byIdx := assignFixGroups(findings, 1)
	if len(groups) != 2 {
		t.Fatalf("groups = %d, want 2 (auth+nearby hub bundled, distant billing+hub parallel); got %+v", len(groups), groups)
	}
	if len(groups[0].Findings) != 2 || len(groups[1].Findings) != 1 {
		t.Fatalf("group sizes = [%d, %d], want [2, 1]", len(groups[0].Findings), len(groups[1].Findings))
	}
	if len(groups[0].After) != 0 || len(groups[1].After) != 0 {
		t.Fatalf("non-conflicting line regions must run in parallel with no After edges: g0=%v g1=%v", groups[0].After, groups[1].After)
	}
	if byIdx[0] != groups[0].TaskID || byIdx[1] != groups[0].TaskID || byIdx[2] != groups[1].TaskID {
		t.Errorf("unexpected byIdx mapping: %v", byIdx)
	}
}

func TestSpw4vud_Caps30FindingTransitiveChainIntoBalancedLogicallyCloseBatches(t *testing.T) {
	t.Parallel()
	pkgs := []string{"auth", "billing", "config", "gateway", "cli"}
	pHub := form.MustParse[form.RepoPath]("internal/hub.go")

	// Construct 30 findings across 5 packages transitively linked via hub.go (no line ranges),
	// plus 1 disjoint finding and 4 disjoint findings in a separate package — mirroring the
	// 30 / 1 / 4 lopsided pattern from superauto-b7c932622674.
	var findings []ReportFinding
	for _, pkg := range pkgs {
		pFile := form.MustParse[form.RepoPath](fmt.Sprintf("internal/%s/service.go", pkg))
		for i := range 6 {
			paths := []form.Of[form.RepoPath]{pFile}
			if i == 0 {
				// One finding per package also touches hub.go, transitively gluing all 30.
				paths = append(paths, pHub)
			}
			findings = append(findings, ReportFinding{
				FindingID: fmt.Sprintf("F-%s-%d", pkg, i+1),
				Severity:  SeverityBlocking,
				Location:  fmt.Sprintf("internal/%s/service.go:%d", pkg, (i+1)*10),
				Paths:     paths,
				Claim:     fmt.Sprintf("%s defect %d", pkg, i+1),
				Evidence:  "ev",
			})
		}
	}
	pSolo := form.MustParse[form.RepoPath]("cmd/solo/main.go")
	findings = append(findings, ReportFinding{
		FindingID: "F-solo",
		Severity:  SeverityShouldFix,
		Location:  "cmd/solo/main.go:1",
		Paths:     []form.Of[form.RepoPath]{pSolo},
		Claim:     "solo defect",
		Evidence:  "ev",
	})
	pQuad := form.MustParse[form.RepoPath]("pkg/quad/quad.go")
	for i := range 4 {
		findings = append(findings, ReportFinding{
			FindingID: fmt.Sprintf("F-quad-%d", i+1),
			Severity:  SeverityShouldFix,
			Location:  fmt.Sprintf("pkg/quad/quad.go:%d", i+1),
			Paths:     []form.Of[form.RepoPath]{pQuad},
			Claim:     fmt.Sprintf("quad defect %d", i+1),
			Evidence:  "ev",
		})
	}

	groups, byIdx := assignFixGroups(findings, 1)
	if len(groups) != 7 {
		t.Fatalf("groups = %d, want 7 (5 capped batches of 6 + 1 solo + 1 quad); got %+v", len(groups), groups)
	}
	for _, g := range groups {
		if len(g.Findings) == 0 || len(g.Findings) > MaxFixBatchSize {
			t.Errorf("group %s has %d findings, want 1..%d", g.TaskID, len(g.Findings), MaxFixBatchSize)
		}
	}
	// First 5 groups come from the 30-finding component: each should be a cohesive package batch of 6!
	for i := range 5 {
		g := groups[i]
		if len(g.Findings) != 6 {
			t.Errorf("hub component group[%d] (%s) has %d findings, want 6", i, g.TaskID, len(g.Findings))
		}
		var pkgFile string
		for _, f := range g.Findings {
			for _, p := range f.Paths {
				ps := p.String()
				if ps == "internal/hub.go" {
					continue
				}
				if pkgFile == "" {
					pkgFile = ps
				} else if ps != pkgFile {
					t.Errorf("group %s mixed unrelated package files %q and %q; want logical closeness", g.TaskID, pkgFile, ps)
				}
			}
		}
	}
	// Each of the 5 hub-touching batches shares internal/hub.go -> transitive-reduced chain of 4 edges,
	// while solo and quad batches have zero After edges (run in parallel with fix-r1-1).
	spec := groupFindingsIntoFixTasks(findings, 1, "", "demo", "spec.md", "wt", "br", strings.Repeat("a", 40), "true", "")
	wantEdges := []wf.EdgeSpec{
		{After: "fix-r1-1", Node: "fix-r1-2"},
		{After: "fix-r1-2", Node: "fix-r1-3"},
		{After: "fix-r1-3", Node: "fix-r1-4"},
		{After: "fix-r1-4", Node: "fix-r1-5"},
	}
	if !slices.Equal(spec.Edges, wantEdges) {
		t.Fatalf("spec.Edges = %+v, want minimal chain %+v", spec.Edges, wantEdges)
	}
	if len(groups[5].After) != 0 || len(groups[6].After) != 0 {
		t.Errorf("disjoint solo/quad batches should have no After edges: g5=%v g6=%v", groups[5].After, groups[6].After)
	}
	if len(byIdx) != len(findings) {
		t.Errorf("len(byIdx) = %d, want %d", len(byIdx), len(findings))
	}
	planText := formatFixTasksPlan(groups)
	if !strings.Contains(planText, "after: fix-r1-1") || strings.Contains(planText, "fix-r1-6 (paths: cmd/solo/main.go; after:") {
		t.Errorf("unexpected formatFixTasksPlan:\n%s", planText)
	}
}

func TestSpw4vud_BalancedSplitsBlockingPriorityAndPathlessGrouping(t *testing.T) {
	t.Parallel()
	pFile := form.MustParse[form.RepoPath]("core.go")

	// 7 findings on one file -> balanced 4 + 3 (never 6 + 1), Blocking batch first.
	var seven []ReportFinding
	for i := range 7 {
		sev := SeverityShouldFix
		if i >= 4 {
			sev = SeverityBlocking
		}
		seven = append(seven, ReportFinding{
			FindingID: fmt.Sprintf("S%d", i+1),
			Severity:  sev,
			Location:  fmt.Sprintf("core.go:%d", i+1),
			Paths:     []form.Of[form.RepoPath]{pFile},
			Claim:     fmt.Sprintf("c%d", i+1),
			Evidence:  "ev",
		})
	}
	g7, _ := assignFixGroups(seven, 1)
	if len(g7) != 2 || len(g7[0].Findings) != 4 || len(g7[1].Findings) != 3 {
		t.Fatalf("7 findings split = %v, want balanced [4, 3]", []int{len(g7[0].Findings), len(g7[1].Findings)})
	}
	// Blocking findings should be prioritized into the first serialized batch.
	b0, b1 := 0, 0
	for _, f := range g7[0].Findings {
		if f.Severity == SeverityBlocking {
			b0++
		}
	}
	for _, f := range g7[1].Findings {
		if f.Severity == SeverityBlocking {
			b1++
		}
	}
	if b0 < b1 {
		t.Errorf("expected first batch to have >= Blocking findings than second, got b0=%d b1=%d", b0, b1)
	}

	// 13 findings on one file -> balanced 5 + 4 + 4 with transitive-reduced chain (no redundant 1->3 edge).
	var thirteen []ReportFinding
	for i := range 13 {
		thirteen = append(thirteen, ReportFinding{
			FindingID: fmt.Sprintf("T%d", i+1),
			Severity:  SeverityBlocking,
			Location:  fmt.Sprintf("core.go:%d", i+1),
			Paths:     []form.Of[form.RepoPath]{pFile},
			Claim:     fmt.Sprintf("c%d", i+1),
			Evidence:  "ev",
		})
	}
	g13, _ := assignFixGroups(thirteen, 2)
	if len(g13) != 3 || len(g13[0].Findings) != 5 || len(g13[1].Findings) != 4 || len(g13[2].Findings) != 4 {
		t.Fatalf("13 findings split = %d groups, want 3 balanced groups [5, 4, 4]", len(g13))
	}
	if len(g13[0].After) != 0 || !slices.Equal(g13[1].After, []string{"fix-r2-1"}) || !slices.Equal(g13[2].After, []string{"fix-r2-2"}) {
		t.Fatalf("13 findings After chains = [%v, %v, %v], want [[], [fix-r2-1], [fix-r2-2]]", g13[0].After, g13[1].After, g13[2].After)
	}

	// 10 pathless findings grouped by Location area -> balanced 5 + 5, serialized.
	var pathless []ReportFinding
	for i := range 5 {
		pathless = append(pathless, ReportFinding{
			FindingID: fmt.Sprintf("PA%d", i+1),
			Severity:  SeverityBlocking,
			Location:  "CLI flags",
			Claim:     fmt.Sprintf("cli %d", i+1),
			Evidence:  "ev",
		})
	}
	for i := range 5 {
		pathless = append(pathless, ReportFinding{
			FindingID: fmt.Sprintf("PB%d", i+1),
			Severity:  SeverityBlocking,
			Location:  "Output formatting",
			Claim:     fmt.Sprintf("fmt %d", i+1),
			Evidence:  "ev",
		})
	}
	gp, _ := assignFixGroups(pathless, 1)
	if len(gp) != 2 || len(gp[0].Findings) != 5 || len(gp[1].Findings) != 5 {
		t.Fatalf("10 pathless findings split = %d groups, want 2 balanced groups [5, 5]", len(gp))
	}
	if !slices.Equal(gp[1].After, []string{"fix-r1-1"}) {
		t.Fatalf("pathless split batches should serialize: gp[1].After = %v", gp[1].After)
	}
	for _, f := range gp[0].Findings {
		if f.Location != gp[0].Findings[0].Location {
			t.Errorf("pathless batch 0 mixed areas %q and %q", gp[0].Findings[0].Location, f.Location)
		}
	}
}

func TestSpw4vud_OverflowPreservesBatchCapAttributionBoundsAndConflictOrder(t *testing.T) {
	t.Parallel()
	makeFinding := func(id, file string, sev RoastSeverity) ReportFinding {
		return ReportFinding{
			FindingID: id,
			Severity:  sev,
			Location:  file + ":1",
			Paths:     []form.Of[form.RepoPath]{form.MustParse[form.RepoPath](file)},
			Claim:     id,
			Evidence:  "ev",
		}
	}

	t.Run("full_group_not_exceeded_by_overflow", func(t *testing.T) {
		t.Parallel()
		var findings []ReportFinding
		for i := range MaxFixBatchSize {
			findings = append(findings, makeFinding(fmt.Sprintf("H%d", i+1), "pkg/hub.go", SeverityBlocking))
		}
		for i := range MaxJudgeCap {
			findings = append(findings, makeFinding(fmt.Sprintf("D%d", i+1), fmt.Sprintf("pkg/isolated-%03d.go", i), SeverityShouldFix))
		}
		groups, byIdx := assignFixGroups(findings, 1)
		if len(groups) != MaxJudgeCap {
			t.Fatalf("len(groups) = %d, want %d", len(groups), MaxJudgeCap)
		}
		if len(byIdx) != len(findings) {
			t.Fatalf("mapped %d of %d findings", len(byIdx), len(findings))
		}
		for _, g := range groups {
			if len(g.Findings) == 0 || len(g.Findings) > MaxFixBatchSize {
				t.Fatalf("%s has %d findings after overflow; cap is %d", g.TaskID, len(g.Findings), MaxFixBatchSize)
			}
		}
		if len(groups[0].Findings) != MaxFixBatchSize || !slices.Equal(groups[0].Paths, []string{"pkg/hub.go"}) {
			t.Fatalf("full hub group mutated by overflow: %+v", groups[0])
		}
	})

	t.Run("conflicting_overflow_batch_splits_and_preserves_after_order", func(t *testing.T) {
		t.Parallel()
		var findings []ReportFinding
		for i := range MaxJudgeCap - 1 {
			findings = append(findings, makeFinding(fmt.Sprintf("D%d", i+1), fmt.Sprintf("pkg/d-%03d.go", i), SeverityShouldFix))
		}
		// 12 findings on shared.go split into 2 batches of 6: batch 1 takes slot 99, batch 2 overflows
		// and must pack into spare-capacity groups without exceeding MaxFixBatchSize while serializing
		// every shared.go-touching group via After edges.
		for i := range 2 * MaxFixBatchSize {
			findings = append(findings, makeFinding(fmt.Sprintf("S%d", i+1), "pkg/shared.go", SeverityBlocking))
		}
		groups, byIdx := assignFixGroups(findings, 2)
		if len(groups) != MaxJudgeCap {
			t.Fatalf("len(groups) = %d, want %d", len(groups), MaxJudgeCap)
		}
		if len(byIdx) != len(findings) {
			t.Fatalf("mapped %d of %d findings", len(byIdx), len(findings))
		}
		var sharedTaskIDs []string
		byTaskID := make(map[string]fixGroup, len(groups))
		for _, g := range groups {
			byTaskID[g.TaskID] = g
			if len(g.Findings) == 0 || len(g.Findings) > MaxFixBatchSize {
				t.Fatalf("%s has %d findings; cap is %d", g.TaskID, len(g.Findings), MaxFixBatchSize)
			}
			if slices.Contains(g.Paths, "pkg/shared.go") {
				sharedTaskIDs = append(sharedTaskIDs, g.TaskID)
			}
		}
		if len(sharedTaskIDs) < 2 {
			t.Fatalf("expected >= 2 groups touching pkg/shared.go, got %v", sharedTaskIDs)
		}
		for i := 1; i < len(sharedTaskIDs); i++ {
			cur := byTaskID[sharedTaskIDs[i]]
			if !slices.Contains(cur.After, sharedTaskIDs[i-1]) {
				t.Fatalf("shared.go group %s missing After %s; got After=%v (all shared groups=%v)",
					cur.TaskID, sharedTaskIDs[i-1], cur.After, sharedTaskIDs)
			}
		}
		spec := groupFindingsIntoFixTasks(findings, 2, "", "demo", "spec.md", "wt", "br", strings.Repeat("a", 40), "true", "")
		if len(spec.Nodes) != MaxJudgeCap {
			t.Fatalf("GraphSpec nodes = %d, want %d", len(spec.Nodes), MaxJudgeCap)
		}
		if len(spec.Edges) != len(sharedTaskIDs)-1 {
			t.Fatalf("GraphSpec edges = %+v, want %d minimal chain edges", spec.Edges, len(sharedTaskIDs)-1)
		}
	})

	t.Run("supported_input_ceiling_600_disjoint_and_mixed", func(t *testing.T) {
		t.Parallel()
		ceiling := MaxJudgeCap * MaxFixBatchSize

		// 600 disjoint single-file findings -> 100 groups of exactly 6 findings each.
		var disjoint []ReportFinding
		for i := range ceiling {
			disjoint = append(disjoint, makeFinding(fmt.Sprintf("C%d", i+1), fmt.Sprintf("pkg/c-%03d.go", i), SeverityShouldFix))
		}
		gDisjoint, byDisjoint := assignFixGroups(disjoint, 1)
		if len(gDisjoint) != MaxJudgeCap || len(byDisjoint) != ceiling {
			t.Fatalf("disjoint ceiling: groups=%d mapped=%d, want %d / %d", len(gDisjoint), len(byDisjoint), MaxJudgeCap, ceiling)
		}
		for _, g := range gDisjoint {
			if len(g.Findings) != MaxFixBatchSize {
				t.Fatalf("disjoint ceiling %s has %d findings, want %d", g.TaskID, len(g.Findings), MaxFixBatchSize)
			}
		}

		// 99 full 6-finding hub batches + 6 singletons = 600 findings (105 initial groups).
		var mixed []ReportFinding
		for h := range MaxJudgeCap - 1 {
			for j := range MaxFixBatchSize {
				mixed = append(mixed, makeFinding(fmt.Sprintf("H%d-%d", h, j), fmt.Sprintf("hub/h-%02d.go", h), SeverityBlocking))
			}
		}
		for s := range MaxFixBatchSize {
			mixed = append(mixed, makeFinding(fmt.Sprintf("S%d", s), fmt.Sprintf("solo/s-%d.go", s), SeverityShouldFix))
		}
		gMixed, byMixed := assignFixGroups(mixed, 1)
		if len(gMixed) != MaxJudgeCap || len(byMixed) != ceiling {
			t.Fatalf("mixed ceiling: groups=%d mapped=%d, want %d / %d", len(gMixed), len(byMixed), MaxJudgeCap, ceiling)
		}
		for _, g := range gMixed {
			if len(g.Findings) != MaxFixBatchSize {
				t.Fatalf("mixed ceiling %s has %d findings, want %d", g.TaskID, len(g.Findings), MaxFixBatchSize)
			}
		}
	})

	t.Run("above_capacity_never_exceeds_batch_cap_and_retains_deferred_findings", func(t *testing.T) {
		t.Parallel()
		ceiling := MaxJudgeCap * MaxFixBatchSize

		// Accepted ProductCritique output with 601 findings (1 over 100x6 per-round capacity),
		// including a late Blocking finding that must be prioritized into the scheduled budget.
		output := ProductCritiqueOutput{
			Verdict: "revise",
			Summary: "Confirmed missing behavior across separate components.",
		}
		for i := range ceiling + 1 {
			p := form.MustParse[form.RepoPath](fmt.Sprintf("pkg/component-%03d.go", i))
			sev := SeverityShouldFix
			if i == ceiling {
				sev = SeverityBlocking
			}
			output.Defects = append(output.Defects, ProductDefect{
				Severity:    sev,
				Area:        p.String(),
				Observed:    "Command reports a valid item missing.",
				Expected:    "Command returns the requested item.",
				FixGuidance: "Use the resolved item key.",
				Paths:       []form.Of[form.RepoPath]{p},
			})
		}
		if err := ValidateProductCritique(output, ""); err != nil {
			t.Fatalf("ValidateProductCritique: %v", err)
		}
		findings := mergePostTaskFindings(nil, nil, output.Defects, TestDiffAuditOutput{})
		groups, byIdx := assignFixGroups(findings, 1)
		if len(groups) != MaxJudgeCap {
			t.Fatalf("len(groups) = %d, want %d", len(groups), MaxJudgeCap)
		}
		if len(byIdx) != ceiling {
			t.Fatalf("scheduled findings = %d, want %d (1 deferred)", len(byIdx), ceiling)
		}
		if byIdx[ceiling] == "" {
			t.Fatalf("late Blocking finding at index %d was deferred instead of prioritized into scheduled budget", ceiling)
		}
		var landedIDs []string
		for _, g := range groups {
			if len(g.Findings) > MaxFixBatchSize {
				t.Fatalf("%s has %d findings; cap is %d", g.TaskID, len(g.Findings), MaxFixBatchSize)
			}
			landedIDs = append(landedIDs, g.TaskID)
		}

		// When all 100 scheduled batches land, evaluateFixRound retains the deferred finding
		// explicitly in CarryOverFindings rather than silently dropping it.
		post := evaluateFixRound(
			1,
			findings,
			taskGraphSummary{Landed: len(landedIDs), LandedTaskIDs: landedIDs},
			FixReproVerifyOut{},
			declineJudgePrepOut{},
			wf.MapResult[string, DeclineJudgeResult]{},
			fixPostRouteOut{},
		)
		if post.AddressedBlocking != 1 || post.AddressedShouldFix != ceiling-1 {
			t.Fatalf("addressed = (%d Blocking, %d Should-fix), want (1, %d)", post.AddressedBlocking, post.AddressedShouldFix, ceiling-1)
		}
		if len(post.CarryOverFindings) != 1 {
			t.Fatalf("CarryOverFindings = %d, want 1 explicitly retained deferred finding", len(post.CarryOverFindings))
		}
		if !strings.Contains(post.CarryOverFindings[0].Claim, "deferred: FixTasks round capacity") {
			t.Errorf("deferred finding missing explicit capacity note: %q", post.CarryOverFindings[0].Claim)
		}
	})
}
