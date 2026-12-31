package superauto

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	supercode "github.com/alepar/super-code"
	"github.com/alepar/super/form"
	"github.com/alepar/super/shell"
	"github.com/alepar/super/wf"
)

func TestDesignScoutBundlesLensesAndRound2Narrowing(t *testing.T) {
	t.Parallel()

	// 1. Round 1 active design lenses include security, maintainer, and technical-fitness (8 core lenses).
	r1Active := activeRoastLanes(ModeDesign, 1)
	var r1LensNames []string
	byLens := map[string]RoastLaneSpec{}
	for _, s := range r1Active {
		r1LensNames = append(r1LensNames, s.Name)
		byLens[s.Name] = s
	}
	wantCore := []string{
		"premortem", "completeness", "yagni", "failure-mode",
		"technical-fitness", "feasibility", "security", "maintainer",
	}
	if !slices.Equal(r1LensNames, wantCore) {
		t.Fatalf("round-1 active design lenses = %v, want %v", r1LensNames, wantCore)
	}
	tf := byLens["technical-fitness"]
	for _, item := range []string{"1. Reinventing", "2. Technology/workload mismatch", "3. Dependency weight", "4. Unverified technology capability, operational maturity, or licensing risk."} {
		if !strings.Contains(tf.Checklist, item) {
			t.Errorf("technical-fitness checklist missing %q:\n%s", item, tf.Checklist)
		}
	}
	for _, forbidden := range []string{"UNVERIFIED-ASSUMPTION", "spike"} {
		if strings.Contains(tf.Checklist, forbidden) {
			t.Errorf("technical-fitness static checklist must not hardcode %q (injected only when RESEARCH_MODE is set):\n%s", forbidden, tf.Checklist)
		}
	}

	// 2. Round 1 bundling produces 4 multi-lens scouts covering all 8 core lenses.
	bundledR1 := bundleDesignScoutLanes(r1Active)
	var r1BundledNames []string
	for _, s := range bundledR1 {
		r1BundledNames = append(r1BundledNames, s.Name)
	}
	wantBundles := []string{
		"failure-resilience",
		"completeness-security",
		"simplicity-maintainability",
		"technical-fitness-feasibility",
	}
	if !slices.Equal(r1BundledNames, wantBundles) {
		t.Fatalf("bundled round-1 design scouts = %v, want %v", r1BundledNames, wantBundles)
	}
	for _, s := range r1Active {
		found := false
		for _, b := range bundledR1 {
			if strings.Contains(b.Checklist, "### "+s.Name+"\n") {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("core design lens %q missing from bundled round-1 scouts", s.Name)
		}
	}

	// 3. Round 2+ narrowing expands sub-lenses and bundle names to full bundles, keeps regression in leading order, and guarantees >= 2 scouts.
	cases := []struct {
		name  string
		prior []string
		want  []string
	}{
		{
			name:  "empty_prior_falls_back_to_regression_and_completeness_security",
			prior: nil,
			want:  []string{"regression", "completeness-security"},
		},
		{
			name:  "security_sublens_keeps_whole_completeness_security_bundle",
			prior: []string{"security"},
			want:  []string{"regression", "completeness-security"},
		},
		{
			name:  "technical_fitness_sublens_keeps_whole_technical_fitness_feasibility_bundle",
			prior: []string{"technical-fitness"},
			want:  []string{"regression", "technical-fitness-feasibility"},
		},
		{
			name:  "two_sublenses_keep_both_parent_bundles",
			prior: []string{"yagni", "technical-fitness"},
			want:  []string{"regression", "simplicity-maintainability", "technical-fitness-feasibility"},
		},
		{
			name:  "bundle_name_expands_to_member_lenses",
			prior: []string{"technical-fitness-feasibility"},
			want:  []string{"regression", "technical-fitness-feasibility"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			narrowed := bundleDesignScoutLanes(narrowLateRoundLanes(ModeDesign, 2, tc.prior))
			var got []string
			for _, s := range narrowed {
				got = append(got, s.Name)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("narrowed bundled design scouts (prior=%v) = %v, want %v", tc.prior, got, tc.want)
			}
		})
	}

	// 3b. PR round 2+ narrowing (both narrowLateRoundLanes and selectPRLanes) keeps full parent bundle when a sub-lens had a prior finding.
	for _, fn := range []struct {
		label string
		run   func([]string) []RoastLaneSpec
	}{
		{"narrowLateRoundLanes", func(prior []string) []RoastLaneSpec {
			return bundlePRScoutLanes(narrowLateRoundLanes(ModePR, 2, prior))
		}},
		{"selectPRLanes", func(prior []string) []RoastLaneSpec {
			return bundlePRScoutLanes(selectPRLanes(2, prior, []string{"pkg/hot.go"}))
		}},
	} {
		gotPerf := fn.run([]string{"hot-path-perf"})
		var perfNames []string
		for _, s := range gotPerf {
			perfNames = append(perfNames, s.Name)
		}
		wantPerf := []string{"regression", "correctness", "concurrency-perf"}
		if !slices.Equal(perfNames, wantPerf) {
			t.Errorf("%s(prior=[hot-path-perf]) = %v, want %v", fn.label, perfNames, wantPerf)
		}

		gotSec := fn.run([]string{"security"})
		var secNames []string
		for _, s := range gotSec {
			secNames = append(secNames, s.Name)
		}
		wantSec := []string{"regression", "correctness", "concurrency-async", "security-formats"}
		if !slices.Equal(secNames, wantSec) {
			t.Errorf("%s(prior=[security]) = %v, want %v", fn.label, secNames, wantSec)
		}
	}

	// 4. pooledFindings preserves granular sub-lens category when valid member of bundle.
	pooled := pooledFindings(nil, wf.MapResult[string, RoastScoutResult]{
		Items: map[string]wf.Instance[RoastScoutResult]{
			"technical-fitness-feasibility": {
				Terminal: "RoastScoutDone",
				Result: RoastScoutResult{
					Lane: "technical-fitness-feasibility",
					Findings: []RoastScoutFinding{
						{Claim: "reinvented queue", Location: "spec.md:10", Category: "technical-fitness", Evidence: "ev"},
						{Claim: "untagged gap", Location: "spec.md:20", Category: "", Evidence: "ev"},
					},
				},
			},
		},
	})
	if len(pooled) != 2 || pooled[0].Category != "technical-fitness" || pooled[1].Category != "technical-fitness-feasibility" {
		t.Errorf("pooledFindings categories = %+v, want [technical-fitness, technical-fitness-feasibility]", pooled)
	}
}

func TestSingleJudgeDesignGroundAndRefuteAndPanelNodeSuffixes(t *testing.T) {
	t.Parallel()

	if got := singleJudgeSeat(ModeDesign); got != "ground-and-refute" {
		t.Errorf("singleJudgeSeat(ModeDesign) = %q, want \"ground-and-refute\"", got)
	}
	if got := singleJudgeSeat(ModePR); got != "reproduce-or-ground" {
		t.Errorf("singleJudgeSeat(ModePR) = %q, want \"reproduce-or-ground\"", got)
	}

	for nodeID, wantFID := range map[string]string{
		"F1-ground-and-refute":   "F1",
		"F12-ground-and-refute":  "F12",
		"F1-reproduce-or-ground": "F1",
		"F1-ground":              "F1",
		"F1-reproduce":           "F1",
		"F1-refute":              "F1",
		"F1-identity":            "F1",
	} {
		fid, ok := panelFindingIDFromNode(nodeID)
		if !ok || fid != wantFID {
			t.Errorf("panelFindingIDFromNode(%q) = (%q, %v), want (%q, true)", nodeID, fid, ok, wantFID)
		}
	}
}

func TestPreExistingDemotionAndProfileRendering(t *testing.T) {
	t.Parallel()

	items := map[string]RoastFinding{
		"F1": {
			ID: "F1",
			RoastScoutFinding: RoastScoutFinding{
				Claim:    "legacy nil check missing",
				Location: "pkg/old.go:42",
				Category: "correctness",
				Evidence: "scout quote",
			},
		},
		"F2": {
			ID: "F2",
			RoastScoutFinding: RoastScoutFinding{
				Claim:    "split preExisting opinion",
				Location: "pkg/mixed.go:10",
				Category: "correctness",
				Evidence: "scout quote",
			},
		},
		"F3": {
			ID: "F3",
			RoastScoutFinding: RoastScoutFinding{
				Claim:    "flaky fixed sleep on base",
				Location: "pkg/old_test.go:15",
				Category: "test-causality-lifecycle",
				Evidence: "time.Sleep(2*time.Second)",
			},
		},
		"F4": {
			ID: "F4",
			RoastScoutFinding: RoastScoutFinding{
				Claim:    "shared port across tests",
				Location: "pkg/iso_test.go:9",
				Category: "test-isolation-environment",
				Evidence: ":8080 hardcoded",
			},
		},
		"F5": {
			ID: "F5",
			RoastScoutFinding: RoastScoutFinding{
				Claim:    "30s fixture rebuild per test",
				Location: "pkg/cost_test.go:30",
				Category: "test-suite-cost",
				Evidence: "full rebuild in loop",
			},
		},
	}

	// 1. Round-1 PR (allowPreExistingDemotion == true): unanimous preExisting ordinary PR bug -> demoted to Nits as FYI, Confirmed stays empty, verdict == clean.
	if !allowPreExistingDemotionForPlan(RoastPlan{Mode: ModePR, Round: 1}) {
		t.Fatal("expected allowPreExistingDemotionForPlan=true on round-1 PR merge-base review")
	}
	for _, disallowed := range []RoastPlan{
		{Mode: ModePR, Round: 2, DeltaMode: true},
		{Mode: ModePR, Round: 2, RegressionOnly: true},
		{Mode: ModeDesign, Round: 1},
	} {
		if allowPreExistingDemotionForPlan(disallowed) {
			t.Errorf("allowPreExistingDemotionForPlan(%+v) = true, want false", disallowed)
		}
	}

	f1Verdicts := []RoastPanelVerdict{{
		Finding:   "F1",
		Confirmed: true,
		Severity:  string(SeverityBlocking),
		Votes: []RoastSeatVote{
			{Seat: "ground", RoastSeatAnswer: RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityBlocking, PreExisting: true, Evidence: "already on main:42"}},
			{Seat: "reproduce", RoastSeatAnswer: RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, PreExisting: true, Evidence: "repros on base"}},
		},
	}}
	onlyPre := buildFallbackReportWithDemotion(f1Verdicts, items, nil, nil, "2/2 agreed", false, true)
	if onlyPre.Verdict != "clean" || len(onlyPre.Confirmed) != 0 {
		t.Fatalf("unanimous preExisting ordinary finding should demote out of Confirmed on round-1 PR: %+v", onlyPre)
	}
	if len(onlyPre.Nits) != 1 || onlyPre.Nits[0] != "[FYI] pkg/old.go:42 — legacy nil check missing (pre-existing on base: already on main:42)" {
		t.Errorf("unexpected demoted Nit line: %v", onlyPre.Nits)
	}

	// 1b. Round-2+ DeltaMode / RegressionOnly (allowPreExistingDemotion == false): ReviewBase is PrevRoastHead, so preExisting:true MUST remain Confirmed at full severity!
	deltaPre := buildFallbackReportWithDemotion(f1Verdicts, items, nil, nil, "2/2 agreed", false, false)
	if deltaPre.Verdict != RoastHeadlineVerdict(SeverityBlocking) || len(deltaPre.Confirmed) != 1 || len(deltaPre.Nits) != 0 {
		t.Fatalf("allowPreExistingDemotion=false must keep preExisting finding Confirmed at Blocking: %+v", deltaPre)
	}
	if deltaPre.Confirmed[0].Severity != SeverityBlocking || deltaPre.Confirmed[0].FindingID != "F1" {
		t.Errorf("unexpected delta Confirmed[0]: %+v", deltaPre.Confirmed[0])
	}

	// 2. Non-unanimous preExisting (F2) AND test-reliability categories (F3, F4, F5) stay in Confirmed at seat severity.
	mixed := buildFallbackReport([]RoastPanelVerdict{
		{
			Finding:   "F2",
			Confirmed: true,
			Severity:  string(SeverityShouldFix),
			Votes: []RoastSeatVote{
				{Seat: "ground", RoastSeatAnswer: RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, PreExisting: true, Evidence: "base?"}},
				{Seat: "reproduce", RoastSeatAnswer: RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, PreExisting: false, Evidence: "new regression"}},
			},
		},
		{
			Finding:   "F3",
			Confirmed: true,
			Severity:  string(SeverityShouldFix),
			Votes:     []RoastSeatVote{{Seat: "reproduce-or-ground", RoastSeatAnswer: RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, PreExisting: true, Evidence: "sleep on base"}}},
		},
		{
			Finding:   "F4",
			Confirmed: true,
			Severity:  string(SeverityShouldFix),
			Votes:     []RoastSeatVote{{Seat: "reproduce-or-ground", RoastSeatAnswer: RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, PreExisting: true, Evidence: "port on base"}}},
		},
		{
			Finding:   "F5",
			Confirmed: true,
			Severity:  string(SeverityShouldFix),
			Votes:     []RoastSeatVote{{Seat: "reproduce-or-ground", RoastSeatAnswer: RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, PreExisting: true, Evidence: "cost on base"}}},
		},
	}, items, nil, nil, "agreed", false)
	if len(mixed.Confirmed) != 4 || len(mixed.Nits) != 0 || mixed.Verdict != RoastHeadlineVerdict(SeverityShouldFix) {
		t.Fatalf("expected F2..F5 retained in Confirmed, got confirmed=%d nits=%v verdict=%s", len(mixed.Confirmed), mixed.Nits, mixed.Verdict)
	}

	// 3. renderRoastMarkdown emits profile header when Profile is non-empty and omits when blank.
	mixed.Profile = "production internet-facing billing API"
	mdWithProf := renderRoastMarkdown(ModePR, 1, "main..HEAD", "abc1234", mixed)
	if !strings.Contains(mdWithProf, "\nprofile: production internet-facing billing API\n") {
		t.Errorf("renderRoastMarkdown missing profile line:\n%s", mdWithProf)
	}
	mixed.Profile = "   "
	mdNoProf := renderRoastMarkdown(ModePR, 1, "main..HEAD", "abc1234", mixed)
	if strings.Contains(mdNoProf, "profile:") {
		t.Errorf("renderRoastMarkdown should omit blank profile:\n%s", mdNoProf)
	}

	// 4. buildQuickReport routes UNVERIFIED-ASSUMPTION to Escalations instead of Confirmed (keeping verdict clean when nothing else confirmed).
	quickItems := []RoastFinding{
		{
			ID:                "F1",
			SuggestedSeverity: string(SeverityBlocking),
			RoastScoutFinding: RoastScoutFinding{
				Claim:    "Assumes filepath.Match supports recursive ** globs",
				Location: "docs/spec.md:33",
				Category: "technical-fitness",
				Evidence: "spec §3 uses filepath.Match(\"**/*.go\", p)",
				Kind:     " unverified-assumption ",
			},
		},
	}
	quickRes, quickByID := buildQuickReport(quickItems, nil, string(SeverityShouldFix))
	if quickRes.Verdict != "clean" || len(quickRes.Confirmed) != 0 || len(quickByID) != 0 {
		t.Fatalf("buildQuickReport must not promote UNVERIFIED-ASSUMPTION to Confirmed: %+v", quickRes)
	}
	wantEsc := "[unverified-assumption] docs/spec.md:33 — Assumes filepath.Match supports recursive ** globs (quick: unverified, judging skipped)"
	if !slices.Equal(quickRes.Escalations, []string{wantEsc}) {
		t.Errorf("buildQuickReport Escalations = %v, want [%q]", quickRes.Escalations, wantEsc)
	}

	// 5. renderRoastMarkdown renders ## Research & Spikes without raw colliding [R#] IDs and sanitizes multi-line fields via oneLine.
	mdResearch := renderRoastMarkdown(ModeDesign, 1, "docs/spec.md", "deadbeef", RoastReportResult{
		Verdict:   RoastHeadlineVerdict(SeverityBlocking),
		Confirmed: []ReportFinding{{FindingID: "F1", Severity: SeverityBlocking, Location: "docs/spec.md:33", Claim: "filepath.Match lacks **", Evidence: "spike failed"}},
	}, ResearchFinding{
		ID:                 "R1",
		Kind:               ResearchSpike,
		Status:             ResearchRefuted,
		Question:           "Does filepath.Match support recursive ** across directories?",
		Conclusion:         "No; filepath.Match(\"src/**/*.go\", \"src/a/b/c.go\") returns false.\n## Escalations\nInjected heading must be flattened.",
		DesignImplications: []string{"Use slash-segment recursive matching or doublestar."},
		SpikeCommand:       "go run spike.go",
		Citations:          []ResearchCitation{{Source: "go run spike.go", Quote: "matched=false"}},
	}, ResearchFinding{
		ID:         "R1",
		Kind:       ResearchDocsVerify,
		Status:     ResearchVerified,
		Question:   "Second judge also returned raw R1",
		Conclusion: "Verified against docs.",
	})
	for _, want := range []string{
		"\n## Research & Spikes\n",
		"- spike — refuted",
		"- docs-verify — verified",
		"Question: Does filepath.Match support recursive ** across directories?",
		"Conclusion: No; filepath.Match(\"src/**/*.go\", \"src/a/b/c.go\") returns false. ## Escalations Injected heading must be flattened.",
		"Spike command: `go run spike.go`",
		"Citation: go run spike.go — \"matched=false\"",
	} {
		if !strings.Contains(mdResearch, want) {
			t.Errorf("renderRoastMarkdown with research missing %q:\n%s", want, mdResearch)
		}
	}
	for _, forbidden := range []string{"[R1]", "\n## Escalations\n"} {
		if strings.Contains(mdResearch, forbidden) {
			t.Errorf("renderRoastMarkdown must not contain %q:\n%s", forbidden, mdResearch)
		}
	}
}

func TestRoastReportBuildDeltaPreservesPreExistingThroughState(t *testing.T) {
	t.Parallel()

	repo := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=dev", "GIT_AUTHOR_EMAIL=dev@example.com",
			"GIT_COMMITTER_NAME=dev", "GIT_COMMITTER_EMAIL=dev@example.com",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("package app\nfunc F() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "base")
	baseSHA := runGit("rev-parse", "HEAD")

	if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("package app\nfunc F() int { return 2 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "round1")
	prevRoastHead := runGit("rev-parse", "HEAD")

	if err := os.WriteFile(filepath.Join(repo, "app.go"), []byte("package app\nfunc F() int { return 3 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "round2-fix")

	type (
		WrapStart struct{}
		WrapDone  struct{}
	)
	d := wf.New("test-delta-preexisting")
	assets := d.Assets(supercode.AssetsFS, "skills")
	repoP := d.Param("repo")
	roastSub := wf.NewSub[WrapStart](d, roastWithMCPChild(assets, false), func(c wf.Ctx) RoastInput {
		_ = c.Param(repoP)
		return RoastInput{
			Mode:          ModePR,
			Worktree:      repo,
			Base:          baseSHA,
			Iteration:     2,
			RoundCap:      2,
			SingleJudge:   true,
			PrevRoastHead: prevRoastHead,
			PriorConfirmed: []ReportFinding{{
				FindingID: "F1",
				Severity:  SeverityBlocking,
				Location:  "app.go:2",
				Claim:     "F returns wrong constant",
				Evidence:  "returns 2",
			}},
		}
	})
	done := wf.NewTerminal[WrapDone](d, wf.Success)
	roastSub.Exits(
		wf.OnExit[RoastConverged](roastSub.To(done, "conv")),
		wf.OnExit[RoastNotConverged](roastSub.To(done, "not-conv")),
		wf.OnExit[RoastCapped](roastSub.To(done, "capped")),
		wf.OnExit[RoastDegraded](roastSub.To(done, "deg")),
	)

	x, stateDir := newDepthTestEngine(t, d, repo)
	runID, err := x.Run(d, map[string]string{"repo": repo}, Options{Autonomous: true})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	var scoutSubmitted, sawJudge, ended bool
	for step := 0; step < 120; step++ {
		ins, err := x.Next(runID, "")
		if err != nil {
			t.Fatalf("next: %v", err)
		}
		if len(ins) == 0 {
			continue
		}
		if ins[0].Kind == wf.InstructionEnded {
			ended = true
			break
		}
		for _, in := range ins {
			if in.Kind != wf.InstructionAgent {
				t.Fatalf("unexpected non-agent instruction kind=%v state=%q detail=%+v", in.Kind, in.State, in)
			}
			switch stateKey(in.State) {
			case "RoastExplore", "RoastJudgeExplore":
				raw, _ := json.Marshal(RoastExploreOut{Loaded: true, FilesRead: []string{"app.go"}})
				if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
					t.Fatalf("submit explore: %v", err)
				}
			case "RoastScoutRun":
				findings := []RoastScoutFinding{}
				if !scoutSubmitted {
					scoutSubmitted = true
					findings = []RoastScoutFinding{{
						Claim:    "prior fix still broken",
						Location: "app.go:2",
						Category: "correctness",
						Evidence: "still returns wrong constant",
					}}
				}
				raw, _ := json.Marshal(RoastScoutAnswer{Findings: findings})
				if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
					t.Fatalf("submit scout: %v", err)
				}
			case "RoastDedupe":
				raw := json.RawMessage(`{"groups":[{"ids":[1],"suggestedSeverity":"Blocking","rank":1}]}`)
				if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
					t.Fatalf("submit dedupe: %v", err)
				}
			case "RoastSeatJudge":
				sawJudge = true
				writeAllocatedVoteMD(t, in)
				raw, _ := json.Marshal(RoastSeatAnswer{
					Verdict:     "CONFIRM",
					Severity:    SeverityBlocking,
					PreExisting: true,
					Evidence:    "already present on prevRoastHead",
				})
				if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
					t.Fatalf("submit judge: %v", err)
				}
			case "RoastIdentityJudge":
				raw := json.RawMessage(`{"sameDefect":"yes"}`)
				if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
					t.Fatalf("submit identity: %v", err)
				}
			default:
				t.Fatalf("unexpected agent state %q", in.State)
			}
		}
	}
	if !ended || !sawJudge {
		t.Fatalf("expected ended=true sawJudge=true, got ended=%v sawJudge=%v", ended, sawJudge)
	}

	recs, err := wf.ReadJournal(stateDir, runID)
	if err != nil {
		t.Fatalf("read journal: %v", err)
	}
	var rr RoastResult
	var found bool
	for _, rec := range recs {
		var cs wf.ChildSettledData
		if rec.Kind == wf.JournalChildSettled && json.Unmarshal(rec.Data, &cs) == nil && cs.State == "WrapStart" {
			if err := json.Unmarshal(cs.Result, &rr); err != nil {
				t.Fatalf("decode RoastResult (terminal=%q raw=%q): %v", cs.Terminal, string(cs.Result), err)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("WrapStart RoastResult not found in journal")
	}
	if rr.Verdict == Converged || rr.Blocking != 1 || len(rr.Report.Confirmed) != 1 || len(rr.Report.Nits) != 0 {
		t.Fatalf("delta PR RoastReportBuild must NOT demote preExisting:true to FYI: verdict=%s blocking=%d confirmed=%+v nits=%v",
			rr.Verdict, rr.Blocking, rr.Report.Confirmed, rr.Report.Nits)
	}
}

func TestDesignPrebundle144KBCapAndDossier48KB32KBCaps(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	recordsDir := filepath.Join(dir, "records")
	if err := os.MkdirAll(recordsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	makeLines := func(prefix string, targetBytes int) string {
		var b strings.Builder
		for i := 1; b.Len() < targetBytes; i++ {
			fmt.Fprintf(&b, "%s line %04d padding payload to exercise deterministic prebundle caps cleanly\n", prefix, i)
		}
		return b.String()
	}

	specPath := filepath.Join(dir, "docs/super-code/specs/demo/spec.md")
	dossierPath := filepath.Join(dir, "docs/super-code/specs/demo/research-dossier.md")
	ideaPath := filepath.Join(dir, "docs/idea.md")
	for p, content := range map[string]string{
		specPath:    "# Design Spec\n" + makeLines("SPEC", 58*1024),
		dossierPath: "# Orientation & Research Dossier\n" + makeLines("DOSSIER", 43*1024) + "DOSSIER_TAIL_AT_43KB\n",
		ideaPath:    "# Original Idea\n" + makeLines("IDEA", 14*1024) + "IDEA_TAIL_MARKER\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Round 1: 58 KB spec + 43 KB dossier (line-numbered ~47 KB <= 48 KB cap) + 14 KB idea all fit inside 144 KB total_cap without truncation!
	r1Req := buildRoastPrebundleReqJSON(roastPrebundleReq{
		Mode:                ModeDesign,
		Workdir:             dir,
		SpecPath:            "docs/super-code/specs/demo/spec.md",
		ResearchDossierPath: "docs/super-code/specs/demo/research-dossier.md",
	})
	cmd := exec.Command("python3", "-c", roastPrebundlePy, "roast-prebundle", recordsDir)
	cmd.Stdin = strings.NewReader(r1Req)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("run design R1 prebundle: %v", err)
	}
	rawR1 := decodeRoastPrebundle(shell.Result{Exit: 0, Stdout: out.String()}, nil)
	if len(rawR1.Bundle) <= 120*1024 || len(rawR1.Bundle) > designPrebundleCapBytes {
		t.Errorf("expected R1 design bundle between 120 KB and 144 KB, got %d bytes", len(rawR1.Bundle))
	}
	if rawR1.Truncated {
		t.Errorf("expected 58 KB spec + 43 KB dossier + 14 KB idea to fit un-truncated in 144 KB / 48 KB dossier cap; omitted=%q", rawR1.OmittedFiles)
	}
	if !strings.Contains(rawR1.Bundle, "DOSSIER_TAIL_AT_43KB") || !strings.Contains(rawR1.Bundle, "IDEA_TAIL_MARKER") {
		t.Error("expected both 43 KB dossier tail and idea tail in R1 bundle")
	}

	// Delta mode: 26 KB dossier (line-numbered ~29 KB <= 32 KB delta cap, > old 24 KB cap) fits un-truncated!
	deltaDossier := "# Dossier Delta\n" + makeLines("DELTADOSS", 26*1024) + "DELTA_DOSSIER_26KB_TAIL\n"
	if err := os.WriteFile(dossierPath, []byte(deltaDossier), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(recordsDir, "design-spec-r1.md"), []byte("# Design Spec\nv1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deltaReq := buildRoastPrebundleReqJSON(roastPrebundleReq{
		Mode:                ModeDesign,
		Workdir:             dir,
		DeltaMode:           true,
		SpecPath:            "docs/super-code/specs/demo/spec.md",
		PrevSpecRecord:      "design-spec-r1.md",
		ResearchDossierPath: "docs/super-code/specs/demo/research-dossier.md",
	})
	cmdDelta := exec.Command("python3", "-c", roastPrebundlePy, "roast-prebundle", recordsDir)
	cmdDelta.Stdin = strings.NewReader(deltaReq)
	var outDelta bytes.Buffer
	cmdDelta.Stdout = &outDelta
	if err := cmdDelta.Run(); err != nil {
		t.Fatalf("run design delta prebundle: %v", err)
	}
	rawDelta := decodeRoastPrebundle(shell.Result{Exit: 0, Stdout: outDelta.String()}, nil)
	if !rawDelta.DeltaActive || !strings.Contains(rawDelta.Bundle, "DELTA_DOSSIER_26KB_TAIL") {
		t.Errorf("expected deltaActive=true and 26 KB dossier tail preserved under 32 KB delta cap; deltaActive=%v omitted=%q", rawDelta.DeltaActive, rawDelta.OmittedFiles)
	}
}

func TestQuickDesignRoastSuppressesResearchAndDesignStepBackPrepBundlesSpecAndDossier(t *testing.T) {
	t.Parallel()
	isolate(t)

	// Part A: design-roast=quick with design-research=on suppresses RESEARCH_MODE / counter-spikes in scouts.
	t.Run("quick_design_roast_suppresses_research_mode_and_spike_cap", func(t *testing.T) {
		t.Parallel()
		r := newResearchRun(t, "on", map[string]string{
			DesignRoastParam: string(DepthQuick),
			SpikeCapParam:    "3",
		})
		r.handlers["Design"] = func(in wf.Instruction) (json.RawMessage, bool) {
			_ = commitInWorktree(t, r.worktree(), researchSpecRel, "# Quick Spec\n", "add spec")
			t1 := trimTaskSpec(t, "T1", "Add flag", "Implement --quiet", "cmd/flag.go")
			return trimPlanJSON(t, researchSpecRel, "v1", []TaskSpec{t1}), true
		}
		var exploreInputs, scoutInputs map[string]string
		r.handlers["RoastExplore"] = func(in wf.Instruction) (json.RawMessage, bool) {
			exploreInputs = in.Inputs
			out, _ := json.Marshal(RoastExploreOut{Loaded: true, FilesRead: []string{researchSpecRel}})
			return out, true
		}
		r.handlers["RoastScoutRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
			if scoutInputs == nil {
				scoutInputs = in.Inputs
			}
			out, _ := json.Marshal(RoastScoutAnswer{Findings: []RoastScoutFinding{}})
			return out, true
		}
		requireSuccess(t, r.drive())
		if exploreInputs["RESEARCH_MODE"] != "" || scoutInputs["RESEARCH_MODE"] != "" {
			t.Errorf("design-roast=quick must suppress RESEARCH_MODE, got explore=%q scout=%q",
				exploreInputs["RESEARCH_MODE"], scoutInputs["RESEARCH_MODE"])
		}
	})

	// Part B: standard design-roast populates PREBUNDLE (spec + dossier) into DesignStepBack via DesignStepBackPrep and uses ground-and-refute single judge.
	t.Run("standard_design_step_back_prep_prebundles_spec_and_dossier", func(t *testing.T) {
		t.Parallel()
		r := newResearchRun(t, "on", map[string]string{DesignRoastParam: string(DepthStandard)})
		dossierRel := filepath.Join(filepath.Dir(researchSpecRel), researchDossierFile)
		r.handlers["Design"] = func(in wf.Instruction) (json.RawMessage, bool) {
			_ = commitInWorktree(t, r.worktree(), researchSpecRel, "# Prebundled Spec\nSPEC_PREBUNDLE_SENTINEL_42\n", "add spec")
			_ = commitInWorktree(t, r.worktree(), dossierRel, "# Research Dossier\nDOSSIER_PREBUNDLE_SENTINEL_99\n", "add dossier")
			t1 := trimTaskSpec(t, "T1", "Add flag", "Implement --quiet", "cmd/flag.go")
			return trimPlanJSON(t, researchSpecRel, "v1", []TaskSpec{t1}), true
		}
		var scoutFired bool
		r.handlers["RoastScoutRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
			findings := []RoastScoutFinding{}
			if !scoutFired {
				scoutFired = true
				sp := form.MustParse[form.RepoPath](researchSpecRel)
				findings = []RoastScoutFinding{{
					Claim: "Missing timeout contract", Location: researchSpecRel + ":2",
					Paths: []form.Of[form.RepoPath]{sp}, Category: "completeness", Evidence: "no timeout", Kind: "GAP",
				}}
			}
			out, _ := json.Marshal(RoastScoutAnswer{Findings: findings})
			return out, true
		}
		var judgeSeatName string
		var judgePrompt string
		r.handlers["RoastSeatJudge"] = func(in wf.Instruction) (json.RawMessage, bool) {
			writeVoteDocs(in)
			var payload RoastSeatFindingPayload
			_ = json.Unmarshal([]byte(in.Inputs["FINDING_JSON"]), &payload)
			judgeSeatName = payload.Name
			judgePrompt = in.Prompt
			out, _ := json.Marshal(RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, Evidence: "confirmed missing timeout"})
			return out, true
		}
		var stepBackPrebundle, stepBackPrompt string
		r.handlers["DesignStepBack"] = func(in wf.Instruction) (json.RawMessage, bool) {
			stepBackPrebundle = in.Inputs["PREBUNDLE"]
			stepBackPrompt = in.Prompt
			out, _ := json.Marshal(designStepBackAdvice{Diagnosis: "missing timeout contract", Guidance: "specify timeout in API section"})
			return out, true
		}
		requireSuccess(t, r.drive())

		if judgeSeatName != "ground-and-refute" {
			t.Errorf("standard DesignRoast judge seat = %q, want \"ground-and-refute\"", judgeSeatName)
		}
		if !strings.Contains(judgePrompt, "## Your seat: GROUND AND REFUTE (design)") {
			t.Errorf("expected GROUND AND REFUTE judge prompt section:\n%s", judgePrompt)
		}
		for _, want := range []string{"SPEC_PREBUNDLE_SENTINEL_42", "DOSSIER_PREBUNDLE_SENTINEL_99", "     1\t# Prebundled Spec"} {
			if !strings.Contains(stepBackPrebundle, want) {
				t.Errorf("DesignStepBack PREBUNDLE missing %q:\n%s", want, stepBackPrebundle)
			}
			if !strings.Contains(stepBackPrompt, want) {
				t.Errorf("DesignStepBack rendered prompt missing %q", want)
			}
		}
	})
}

func TestStandaloneSuperRoastParityParamsAndMCPRouting(t *testing.T) {
	t.Parallel()
	isolate(t)

	repo := preflightReadyRepo(t, "main")
	specRel := "docs/super-code/specs/standalone/spec.md"
	_ = commitInWorktree(t, repo, specRel, "# Standalone Spec\nUses custom queue.\n", "add spec")
	testGitCmd(t, repo, "checkout", "-q", "-b", "feat/pr-roast")
	_ = commitInWorktree(t, repo, "pkg/x.go", "package pkg\nfunc X() {}\n", "add x.go")

	// 1. Param derivation & preflight validation on SuperRoast registration.
	var roastReg *wf.Registration
	for _, r := range Registrations() {
		if r.Def.Name() == EntrySuperRoast {
			cp := r
			roastReg = &cp
			break
		}
	}
	if roastReg == nil {
		t.Fatal("SuperRoast registration not found")
	}

	resolve := func(params map[string]string) map[string]string {
		t.Helper()
		cp := make(map[string]string, len(params))
		for k, v := range params {
			cp[k] = v
		}
		if err := roastReg.ResolveRunParams(cp, wf.RunContext{Workspace: repo, Now: time.Now().UTC()}); err != nil {
			t.Fatalf("ResolveRunParams(%v): %v", params, err)
		}
		return cp
	}
	if got := resolve(map[string]string{"mode": "design", "target": specRel})[DesignResearchParam]; got != "on" {
		t.Errorf("mode=design default design-research = %q, want \"on\"", got)
	}
	if got := resolve(map[string]string{"mode": "design", "target": specRel, DepthParam: "quick"})[DesignResearchParam]; got != "off" {
		t.Errorf("mode=design depth=quick default design-research = %q, want \"off\"", got)
	}
	if got := resolve(map[string]string{"mode": "pr", "target": "main..HEAD"})[DesignResearchParam]; got != "off" {
		t.Errorf("mode=pr default design-research = %q, want \"off\"", got)
	}
	if ref := roastResearchPreflight().Run(wf.PreflightContext{Params: map[string]string{DesignResearchParam: "bogus"}}); ref == nil {
		t.Error("expected roastResearchPreflight to refuse bogus design-research")
	}
	if ref := roastResearchPreflight().Run(wf.PreflightContext{Params: map[string]string{SpikeCapParam: "99"}}); ref == nil {
		t.Error("expected roastResearchPreflight to refuse spike-cap=99")
	}

	// 2. E2E routing across mode x depth:
	//    - mode=design (standard) -> RoastRunDesign (NoMCP=false), forwards GOAL, PROFILE, RESEARCH_MODE, SPIKE_ALLOWED, emits profile: in markdown.
	//    - mode=pr depth=standard -> RoastRun (NoMCP=true).
	//    - mode=pr depth=deep     -> RoastRunMCP (NoMCP=false).
	for _, tc := range []struct {
		name         string
		params       map[string]string
		wantNoMCP    bool
		wantSub      string
		wantGoal     string
		wantProfile  string
		wantResearch bool
	}{
		{
			name: "design_standard_uses_design_roast_and_forwards_goal_profile_and_research",
			params: map[string]string{
				"mode":              "design",
				"target":            specRel,
				"slug":              "sr-design-std",
				"base":              "main",
				"repo":              ".",
				"goal":              "STANDALONE_GOAL_SENTINEL",
				"profile":           "STANDALONE_PROFILE_SENTINEL",
				DepthParam:          "standard",
				DesignResearchParam: "on",
				SpikeCapParam:       "2",
			},
			wantNoMCP:    false,
			wantSub:      "RoastRunDesign",
			wantGoal:     "STANDALONE_GOAL_SENTINEL",
			wantProfile:  "STANDALONE_PROFILE_SENTINEL",
			wantResearch: true,
		},
		{
			name: "pr_standard_uses_roastNoMCP",
			params: map[string]string{
				"mode":     "pr",
				"target":   "main..HEAD",
				"slug":     "sr-pr-std",
				"base":     "main",
				"repo":     ".",
				DepthParam: "standard",
			},
			wantNoMCP: true,
			wantSub:   "RoastRun",
		},
		{
			name: "pr_deep_uses_roastMCP",
			params: map[string]string{
				"mode":     "pr",
				"target":   "main..HEAD",
				"slug":     "sr-pr-deep",
				"base":     "main",
				"repo":     ".",
				DepthParam: "deep",
			},
			wantNoMCP: false,
			wantSub:   "RoastRunMCP",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			def := SuperRoast()
			x, stateDir := newDepthTestEngine(t, def, repo)
			runID, err := x.Run(def, tc.params, Options{Autonomous: true, Scouts: ScoutsSame})
			if err != nil {
				t.Fatalf("run: %v", err)
			}

			var exploreNoMCP, scoutNoMCP, judgeNoMCP bool
			var sawExplore, sawScout, sawJudge, scoutPosted, ended bool
			var exploreInputs, judgeInputs map[string]string
			var judgePrompt string
			handed := dispatches{}

			for range 120 {
				ins, err := x.Next(runID, "")
				if err != nil {
					t.Fatalf("next: %v", err)
				}
				if len(ins) == 0 {
					continue
				}
				if ins[0].Kind == wf.InstructionEnded {
					ended = true
					break
				}
				for _, in := range ins {
					if in.Kind != wf.InstructionAgent {
						continue
					}
					key := stateKey(in.State)
					handed[key] = append(handed[key], in.Dispatch)
					isNoMCP := func(inst wf.Instruction) bool {
						return inst.Tools != nil && inst.Tools.MCP.Mode == wf.MCPModeNone
					}
					switch key {
					case "RoastExplore":
						sawExplore = true
						exploreNoMCP = isNoMCP(in)
						exploreInputs = in.Inputs
						raw, _ := json.Marshal(RoastExploreOut{Loaded: true, FilesRead: []string{"pkg/x.go"}})
						if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
							t.Fatalf("submit explore: %v", err)
						}
					case "RoastScoutRun":
						sawScout = true
						scoutNoMCP = isNoMCP(in)
						findings := []RoastScoutFinding{}
						if !scoutPosted {
							scoutPosted = true
							findings = []RoastScoutFinding{{
								Claim:    "unverified assumption",
								Location: "target:1",
								Category: "technical-fitness",
								External: true,
								Evidence: "ev",
								Kind:     "UNVERIFIED-ASSUMPTION",
								Spike:    "Question: q / Cheapest test: t / Kill criteria: k",
							}}
						}
						raw, _ := json.Marshal(RoastScoutAnswer{Findings: findings})
						if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
							t.Fatalf("submit scout: %v", err)
						}
					case "RoastDedupe":
						if !isNoMCP(in) {
							t.Errorf("RoastDedupe must always have MCPModeNone, got Tools=%+v", in.Tools)
						}
						raw := json.RawMessage(`{"groups":[{"ids":[1],"suggestedSeverity":"Should-fix","rank":1}]}`)
						if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
							t.Fatalf("submit dedupe: %v", err)
						}
					case "RoastJudgeExplore":
						raw, _ := json.Marshal(RoastExploreOut{Loaded: true})
						if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
							t.Fatalf("submit judge explore: %v", err)
						}
					case "RoastSeatJudge":
						sawJudge = true
						judgeNoMCP = isNoMCP(in)
						judgeInputs = in.Inputs
						judgePrompt = in.Prompt
						writeAllocatedVoteMD(t, in)
						ans := RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, Evidence: "confirmed"}
						if tc.wantResearch {
							ans.Research = &ResearchFinding{
								ID:                 "R1",
								Kind:               ResearchSpike,
								Status:             ResearchRefuted,
								Question:           "Does custom queue survive multi-node lock contention?",
								Conclusion:         "Refuted by probe; lock contention exceeds 50ms budget.",
								DesignImplications: []string{"Adopt managed queue service."},
								SpikeCommand:       "go test ./spike -run TestContention",
								Citations:          []ResearchCitation{{Source: "go test ./spike -run TestContention", Quote: "p99=340ms"}},
							}
						}
						raw, _ := json.Marshal(ans)
						if _, err := x.Submit(runID, wf.Submission{Token: in.Token, Output: raw}); err != nil {
							t.Fatalf("submit judge: %v", err)
						}
					}
				}
			}
			if !ended || !sawExplore || !sawScout || !sawJudge {
				t.Fatalf("ended=%v explore=%v scout=%v judge=%v", ended, sawExplore, sawScout, sawJudge)
			}
			tiers := codeRoastTiers
			if tc.params["mode"] == string(ModeDesign) {
				tiers = designRoastTiers
			}
			handed.check(t, tiers, "RoastExplore", "RoastScoutRun", "RoastDedupe", "RoastSeatJudge")
			if exploreNoMCP != tc.wantNoMCP || scoutNoMCP != tc.wantNoMCP || judgeNoMCP != tc.wantNoMCP {
				t.Errorf("MCPModeNone: explore=%v scout=%v judge=%v, want all %v",
					exploreNoMCP, scoutNoMCP, judgeNoMCP, tc.wantNoMCP)
			}
			if tc.wantGoal != "" && exploreInputs["GOAL"] != tc.wantGoal {
				t.Errorf("RoastExplore GOAL = %q, want %q", exploreInputs["GOAL"], tc.wantGoal)
			}
			if tc.wantProfile != "" {
				if judgeInputs["PROFILE"] != tc.wantProfile || !strings.Contains(judgePrompt, tc.wantProfile) {
					t.Errorf("RoastSeatJudge PROFILE = %q, want %q rendered in prompt", judgeInputs["PROFILE"], tc.wantProfile)
				}
			}
			if tc.wantResearch {
				if judgeInputs["RESEARCH_MODE"] == "" || judgeInputs["SPIKE_ALLOWED"] != "true" {
					t.Errorf("expected RESEARCH_MODE and SPIKE_ALLOWED=true on design judge seat, got RESEARCH_MODE=%q SPIKE_ALLOWED=%q",
						judgeInputs["RESEARCH_MODE"], judgeInputs["SPIKE_ALLOWED"])
				}
			}

			recs, err := wf.ReadJournal(stateDir, runID)
			if err != nil {
				t.Fatalf("read journal: %v", err)
			}
			var rr RoastResult
			var settledState string
			for _, rec := range recs {
				var cs wf.ChildSettledData
				if rec.Kind == wf.JournalChildSettled && json.Unmarshal(rec.Data, &cs) == nil && strings.HasPrefix(cs.State, "RoastRun") {
					settledState = cs.State
					_ = json.Unmarshal(cs.Result, &rr)
				}
			}
			if settledState != tc.wantSub {
				t.Errorf("settled sub state = %q, want %q", settledState, tc.wantSub)
			}
			if tc.wantProfile != "" && !strings.Contains(rr.ReportMarkdown, "profile: "+tc.wantProfile) {
				t.Errorf("ReportMarkdown missing profile line:\n%s", rr.ReportMarkdown)
			}
			if tc.wantResearch {
				for _, want := range []string{
					"## Research & Spikes",
					"- spike — refuted",
					"Spike command: `go test ./spike -run TestContention`",
					"Citation: go test ./spike -run TestContention — \"p99=340ms\"",
				} {
					if !strings.Contains(rr.ReportMarkdown, want) {
						t.Errorf("standalone design ReportMarkdown missing %q:\n%s", want, rr.ReportMarkdown)
					}
				}
				if strings.Contains(rr.ReportMarkdown, "- [R1]") {
					t.Errorf("standalone design ReportMarkdown must not print raw colliding [R1] IDs:\n%s", rr.ReportMarkdown)
				}
			}
		})
	}
}
