package superauto

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alepar/super/form"
	"github.com/alepar/super/fsx"
	"github.com/alepar/super/git"
	"github.com/alepar/super/shell"
	"github.com/alepar/super/wf"
)

// ---- Pure contract and dossier tests ----

func TestParseResearchModeAndCaps(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]ResearchMode{
		"":        ResearchModeRoast,
		"on":      ResearchModeRoast,
		" on ":    ResearchModeRoast,
		"roast":   ResearchModeRoast,
		" roast ": ResearchModeRoast,
		"off":     ResearchModeOff,
	} {
		if got, err := ParseResearchMode(in); err != nil || got != want {
			t.Errorf("ParseResearchMode(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, retired := range []string{"triage", "hybrid"} {
		if _, err := ParseResearchMode(retired); err == nil || !strings.Contains(err.Error(), "--param orient=standard|deep") {
			t.Errorf("ParseResearchMode(%q) err = %v, want retired error pointing to --param orient=standard|deep", retired, err)
		}
		ref := researchPreflight().Run(wf.PreflightContext{Params: map[string]string{DesignResearchParam: retired}})
		if ref == nil || !strings.Contains(ref.Remedy, "--param orient=standard|deep") {
			t.Errorf("researchPreflight(%q) = %+v, want remedy pointing to --param orient=standard|deep", retired, ref)
		}
	}
	if _, err := ParseResearchMode("deep"); err == nil {
		t.Error("ParseResearchMode(deep) accepted")
	}
	if _, err := parseCap(SpikeCapParam, "7", DefaultSpikeCap, maxSpikeCap); err == nil {
		t.Error("spike-cap 7 accepted")
	}

	var bothOff preflightInfo
	applyResearch(&bothOff, "off", "3", "1", "demo")
	if bothOff.ResearchMode != "" || bothOff.ResearchDossierPath != "" || bothOff.ResearchCap != 0 {
		t.Errorf("orient=off + design-research=off must leave research fields empty: %+v", bothOff)
	}

	orientOnly := preflightInfo{WorktreePath: ".worktrees/super-code/demo", OrientEnabled: true}
	applyResearch(&orientOnly, "off", "", "", "demo")
	if orientOnly.ResearchMode != "" || orientOnly.ResearchDossierPath != ".worktrees/super-code/demo/docs/super-code/specs/demo/research-dossier.md" {
		t.Errorf("orient=on + design-research=off must set ResearchDossierPath: %+v", orientOnly)
	}

	on := preflightInfo{WorktreePath: ".worktrees/super-code/demo"}
	applyResearch(&on, "on", "", "", "demo")
	if on.ResearchMode != "roast" || on.ResearchCap != 5 || on.SpikeCap != 2 {
		t.Errorf("on defaults: %+v", on)
	}
	if on.ResearchDossierPath != ".worktrees/super-code/demo/docs/super-code/specs/demo/research-dossier.md" {
		t.Errorf("dossier path = %q", on.ResearchDossierPath)
	}
	if got := roastSpikeBudget(preflightInfo{ResearchMode: "roast", SpikeCap: 2}, 1); got != 1 {
		t.Errorf("roast arm budget after 1 round-1 roast spike = %d, want 1", got)
	}
	if got := roastSpikeBudget(preflightInfo{ResearchMode: "", SpikeCap: 2}, 0); got != 0 {
		t.Errorf("off arm roast budget = %d, want 0", got)
	}
}

func TestCheckResearchItemsEnforcesCapsAndFields(t *testing.T) {
	t.Parallel()
	spike := exampleResearchItem()
	spike.ID, spike.Kind, spike.Trigger = "R2", ResearchSpike, TriggerRuntimeSpike
	srcDisc := ResearchItem{
		ID: "R3", Kind: ResearchSourceDiscovery, Trigger: TriggerReusableAsset,
		Question: "Is there an internal rate-limiter package?", CheapestCheck: "Query org-catalog MCP.", KillCriteria: "No matching package.",
	}
	if err := checkResearchItems([]ResearchItem{exampleResearchItem(), spike, srcDisc}, 5, 2); err != nil {
		t.Fatalf("valid orient items refused: %v", err)
	}
	cases := []struct {
		name           string
		items          []ResearchItem
		items_, spikes int
		want           string
	}{
		{"nil", nil, 5, 2, "items is required"},
		{"empty ok", []ResearchItem{}, 5, 2, ""},
		{"over item cap", []ResearchItem{exampleResearchItem(), spike}, 1, 2, "cap is 1"},
		{"over spike cap", []ResearchItem{exampleResearchItem(), spike}, 5, 0, "spikes, the cap is 0"},
		{"vague", []ResearchItem{{ID: "R1", Kind: ResearchDocsVerify, Trigger: TriggerDomainPriorArt, Question: "best practices?"}}, 5, 2, "cheapestCheck is required"},
		{"bad trigger", []ResearchItem{{ID: "R1", Kind: ResearchDocsVerify, Trigger: "curiosity", Question: "q", CheapestCheck: "c", KillCriteria: "k"}}, 5, 2, "trigger must be"},
		{"duplicate", []ResearchItem{exampleResearchItem(), exampleResearchItem()}, 5, 2, "duplicate id"},
	}
	for _, tc := range cases {
		err := checkResearchItems(tc.items, tc.items_, tc.spikes)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: unexpected error %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: error %v, want containing %q", tc.name, err, tc.want)
		}
	}
}

func TestCheckResearchFindingEvidenceRules(t *testing.T) {
	t.Parallel()
	ok := exampleResearchFinding()
	if err := checkResearchFinding(ok, false); err != nil {
		t.Fatalf("valid finding refused: %v", err)
	}
	noCite := ok
	noCite.Citations = nil
	if err := checkResearchFinding(noCite, false); err == nil || !strings.Contains(err.Error(), "citation") {
		t.Errorf("verified finding without citations: %v", err)
	}
	incon := ResearchFinding{ID: "R1", Kind: ResearchSpike, Status: ResearchInconclusive, Conclusion: "probe could not run"}
	if err := checkResearchFinding(incon, false); err != nil {
		t.Errorf("inconclusive spike needs no evidence: %v", err)
	}
	spike := ok
	spike.Kind = ResearchSpike
	if err := checkResearchFinding(spike, true); err == nil || !strings.Contains(err.Error(), "spikeCommand") {
		t.Errorf("spike without command: %v", err)
	}
	spike.SpikeCommand = "go run ./probe"
	if err := checkResearchFinding(spike, false); err == nil || !strings.Contains(err.Error(), "SPIKE_LOG_PATH") {
		t.Errorf("spike without observed log: %v", err)
	}
	if err := checkResearchFinding(spike, true); err != nil {
		t.Errorf("spike with command and log refused: %v", err)
	}
	// A judge seat may record docs-verify research but a spike only with budget.
	if err := checkSeatResearch(spike, RoastSeat{Name: "ground", ResearchMode: "roast"}); err == nil {
		t.Error("seat without spike budget accepted a spike")
	}
	if err := checkSeatResearch(spike, RoastSeat{Name: "ground", ResearchMode: "roast", SpikeAllowed: true}); err != nil {
		t.Errorf("seat with budget refused spike: %v", err)
	}
	if err := checkSeatResearch(ok, RoastSeat{Name: "ground"}); err == nil {
		t.Error("seat outside a research run accepted research")
	}
}

func TestDossierCompileAndMergeAreDeterministic(t *testing.T) {
	t.Parallel()
	items := []ResearchItem{
		exampleResearchItem(),
		{ID: "R2", Kind: ResearchSpike, Trigger: TriggerRuntimeSpike, Question: "Does reconnect replay?", CheapestCheck: "probe", KillCriteria: "duplicates"},
		{ID: "R3", Kind: ResearchAlternatives, Trigger: TriggerExternalChoice, Question: "Which lib?", CheapestCheck: "docs", KillCriteria: "none fit"},
	}
	doc, _ := json.Marshal(exampleResearchFinding())
	res := wf.GraphResult{
		Completed: []wf.SettledNode{{ID: "R1", Template: "orient-scout-forked", Result: doc}},
		Failed:    []wf.SettledNode{{ID: "R2", Template: "orient-spike", Class: wf.Blocked}},
		// R3 was dropped: it must still appear as inconclusive.
	}
	d := compileDossier(items, res)
	d.Version = 2
	d.Orientation = &OrientationSummary{
		Summary:           "Reuse pkg/retry and respect RFC-07.",
		SourcesSurveyed:   []SourceSurveyEntry{{Source: "org-catalog", Used: true, Reason: "Found pkg/retry."}},
		ReusableParts:     []string{"pkg/retry backoff helper [R1]"},
		PriorDesigns:      []string{"RFC-07 idempotency envelope"},
		DesignCorrections: []string{"Avoid unbounded reconnect buffers."},
		OpenGaps:          []string{"Metrics server unreachable."},
		WavesCompleted:    1,
		StopReason:        "scope-settled",
	}
	if len(d.Items) != 3 || d.Items[0].ID != "R1" || d.Items[1].ID != "R2" || d.Items[2].ID != "R3" {
		t.Fatalf("compiled items = %+v", d.Items)
	}
	if d.Items[1].Status != ResearchInconclusive || d.Items[1].Kind != ResearchSpike || d.Items[1].Limitations == "" {
		t.Errorf("failed spike must become inconclusive with limitations: %+v", d.Items[1])
	}
	if d.Items[2].Status != ResearchInconclusive || d.Items[2].Question != "Which lib?" {
		t.Errorf("dropped item must become inconclusive: %+v", d.Items[2])
	}
	a, b := dossierOut(d, 3), dossierOut(d, 3)
	if a.DossierJSON != b.DossierJSON || a.DossierMD != b.DossierMD {
		t.Error("dossier rendering is not deterministic")
	}
	for _, want := range []string{
		"# Orientation & Research Dossier",
		"## Orientation Summary",
		"### Reusable Services, Libraries & Prior Art",
		"### Prior Designs & Institutional Context",
		"### Design Guidance & Pitfalls",
		"### Sources Surveyed",
		"### Open Gaps & Zero-Hit Searches",
		"## Research Findings Ledger",
		"## [R1] docs-verify — verified (orient)",
	} {
		if !strings.Contains(a.DossierMD, want) {
			t.Errorf("rendered dossier missing %q:\n%s", want, a.DossierMD)
		}
	}

	roast := []ResearchFinding{{ID: "R1", Kind: ResearchSpike, Status: ResearchRefuted, Conclusion: "replay duplicates input", SpikeCommand: "probe"}}
	m := mergeDossier(d, roast)
	if m.Version != 2 || m.SourceStage != "merged" || m.Orientation == nil || m.Orientation.Summary != d.Orientation.Summary || len(m.Items) != 4 || m.Items[3].ID != "R4" || m.Items[3].Source != "roast" {
		t.Errorf("merged = %+v", m)
	}
	if only := mergeDossier(ResearchDossier{}, roast); only.Version != 1 || only.SourceStage != "roast" || only.Items[0].ID != "R1" {
		t.Errorf("roast-only merge = %+v", only)
	}
	if out := dossierOut(m, 1); out.Spikes != 1 || out.Added != 1 || !out.HasContent {
		t.Errorf("merge out spikes=%d added=%d hasContent=%v", out.Spikes, out.Added, out.HasContent)
	}
}

func TestSpikeAllowanceTakesTopRankedSpikes(t *testing.T) {
	t.Parallel()
	judged := []RoastFinding{
		{ID: "F1"},
		{ID: "F2", RoastScoutFinding: RoastScoutFinding{Spike: "Question: a"}},
		{ID: "F3", RoastScoutFinding: RoastScoutFinding{Spike: "Question: b"}},
		{ID: "F4", RoastScoutFinding: RoastScoutFinding{Spike: "Question: c"}},
	}
	got := spikeAllowance(judged, 2)
	if !got["F2"] || !got["F3"] || got["F4"] || got["F1"] {
		t.Errorf("allowance = %v", got)
	}
	if len(spikeAllowance(judged, 0)) != 0 {
		t.Error("zero budget allowed a spike")
	}
	if spikeSeat(RoastPlan{Mode: ModeDesign, SingleJudge: true}) != "ground-and-refute" || spikeSeat(RoastPlan{Mode: ModeDesign}) != "reproduce" {
		t.Error("spike seat selection")
	}
}

func TestAttachResearchDossierPointsWorkersNextToSpec(t *testing.T) {
	t.Parallel()
	sp := form.MustParse[form.RepoPath]("docs/super-code/specs/demo/demo-design.md")
	plan := DesignPlan{SpecPath: &sp, Summary: "s", Tasks: []TaskSpec{{ID: "T1", Title: "t", Goal: "g", Paths: []form.Of[form.RepoPath]{form.MustParse[form.RepoPath]("a.go")}}}}
	spec := buildInitialTaskGraph(plan, "demo", ".worktrees/super-code/demo", "super-code/demo", strings.Repeat("a", 40), "go test ./...", "")
	attachResearchDossier(&spec, plan, false)
	if in := spec.Nodes[0].Input.(TaskWorkerInput); in.ResearchDossier != "" {
		t.Errorf("off run attached dossier %q", in.ResearchDossier)
	}
	attachResearchDossier(&spec, plan, true)
	if in := spec.Nodes[0].Input.(TaskWorkerInput); in.ResearchDossier != "docs/super-code/specs/demo/research-dossier.md" {
		t.Errorf("dossier = %q", in.ResearchDossier)
	}
	if got := researchDossierInWorktree(".worktrees/super-code/demo-task-t1", "docs/super-code/specs/demo/research-dossier.md"); got != ".worktrees/super-code/demo-task-t1/docs/super-code/specs/demo/research-dossier.md" {
		t.Errorf("in worktree = %q", got)
	}
}

// ---- Engine-driven routing tests (SuperCode) ----

type researchRun struct {
	t        *testing.T
	repo     string
	x        wf.Executor
	run      wf.RunID
	records  string
	visits   map[string]int
	handed   dispatches
	prompts  map[string][]string
	inputs   map[string][]map[string]string
	handlers map[string]func(in wf.Instruction) (json.RawMessage, bool)
}

const researchSpecRel = "docs/super-code/specs/research-demo/spec.md"

func passThroughOrientScopeJSON() json.RawMessage {
	raw, _ := json.Marshal(OrientScopeOut{
		SourcesSurveyed: []SourceSurveyEntry{{Source: "repo docs", Used: true, Reason: "Checked local docs; no external prior art needed."}},
		Threads:         []ResearchItem{},
		QuickSummary: &OrientationSummary{
			Summary:         "Self-contained repository change; proceed directly to Design.",
			SourcesSurveyed: []SourceSurveyEntry{{Source: "repo docs", Used: true, Reason: "Checked local docs."}},
			WavesCompleted:  0,
			StopReason:      "scope-settled",
		},
		Rationale: "Self-contained repository change.",
	})
	return raw
}

func newResearchRun(t *testing.T, mode string, extra map[string]string) *researchRun {
	t.Helper()
	repo := preflightReadyRepo(t, "main")
	reg := wf.NewAdapters()
	for _, rt := range []wf.AdapterRuntime{fsx.Runtime(fsx.Config{}), shell.Runtime(shell.Config{}), git.Runtime(git.Config{})} {
		if err := reg.Register(rt); err != nil {
			t.Fatal(err)
		}
	}
	d := SuperCode()
	stateDir := filepath.Join(t.TempDir(), "state")
	runDir := func(r wf.RunID) string { return filepath.Join(stateDir, "runs", string(r)) }
	x := wf.NewEngine(wf.FileJournal(stateDir), reg, wf.EngineOptions{
		Defs: []*wf.Def{d}, Assets: skillsRootDir(t), Harness: "claude", Workspace: repo, RunDir: runDir,
	})
	params := map[string]string{
		"slug": "research-demo", "base": "main", "repo": ".", "goal": "Add a --quiet flag.",
		"design-mode": "autonomous", "design-roast": "standard",
		OrientParam: string(DepthOff), DesignResearchParam: mode,
		"suite-command": "true",
	}
	for k, v := range extra {
		params[k] = v
	}
	run, err := x.Run(d, params, Options{Autonomous: true})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return &researchRun{t: t, repo: repo, x: x, run: run, records: filepath.Join(runDir(run), "records"),
		visits: map[string]int{}, handed: dispatches{}, prompts: map[string][]string{}, inputs: map[string][]map[string]string{},
		handlers: map[string]func(in wf.Instruction) (json.RawMessage, bool){}}
}

func (r *researchRun) worktree() string {
	return filepath.Join(r.repo, ".worktrees", "super-code", "research-demo")
}

func stateKey(state string) string {
	if i := strings.LastIndex(state, "/"); i >= 0 {
		return state[i+1:]
	}
	return state
}

// drive answers every agent instruction until the run ends; handlers keyed by
// the bare state name override the defaults. A handler returning ok=false has
// already settled the instruction itself (for example by failing it).
func (r *researchRun) drive() wf.Instruction {
	t := r.t
	t.Helper()
	t1 := trimTaskSpec(t, "T1", "Add quiet flag", "Implement --quiet", "cmd/flag.go")
	for range 256 {
		ins, err := r.x.Next(r.run, "")
		if err != nil {
			t.Fatalf("next: %v", err)
		}
		for _, in := range ins {
			if in.Kind == wf.InstructionEnded {
				return in
			}
			if in.Kind == wf.InstructionRecovery {
				if err := r.x.(*wf.Engine).Recover(r.run, in.Name, wf.RecoveryGiveUp); err != nil {
					t.Fatalf("recover %s: %v", in.State, err)
				}
				continue
			}
			if in.Kind == wf.InstructionHumanGate {
				if err := r.x.Answer(r.run, in.State, "coordinator"); err != nil {
					t.Fatalf("answer %s: %v", in.State, err)
				}
				continue
			}
			if in.Kind != wf.InstructionAgent {
				t.Fatalf("unexpected instruction kind=%v state=%s brief=%s", in.Kind, in.State, in.Brief)
			}
			key := stateKey(in.State)
			r.visits[key]++
			r.handed[key] = append(r.handed[key], in.Dispatch)
			r.prompts[key] = append(r.prompts[key], in.Prompt)
			r.inputs[key] = append(r.inputs[key], in.Inputs)
			if in.State == "SpecOracle" {
				return wf.Instruction{Kind: wf.InstructionEnded, State: "Done", Outcome: wf.Success}
			}
			var out json.RawMessage
			if h, ok := r.handlers[key]; ok {
				var submit bool
				if out, submit = h(in); !submit {
					continue
				}
			} else {
				out = r.defaultAnswer(in, key, t1)
			}
			sub, err := r.x.Submit(r.run, wf.Submission{Token: in.Token, Output: out})
			if err != nil || len(sub.Refusal) > 0 {
				t.Fatalf("submit %s: err=%v refusal=%v", in.State, err, sub.Refusal)
			}
		}
	}
	t.Fatal("run did not end")
	return wf.Instruction{}
}

func writeVoteDocs(in wf.Instruction) {
	for _, f := range strings.Fields(in.Prompt) {
		f = strings.Trim(f, "`.,:;()[]\"'")
		if filepath.IsAbs(f) && strings.HasSuffix(f, "/vote.md") {
			_ = os.MkdirAll(filepath.Dir(f), 0o755)
			_ = os.WriteFile(f, []byte("## Command\nprobe\n## Output\nok\n"), 0o644)
		}
	}
}

func (r *researchRun) defaultAnswer(in wf.Instruction, key string, t1 TaskSpec) json.RawMessage {
	t := r.t
	switch key {
	case "OrientScope":
		return passThroughOrientScopeJSON()
	case "OrientSynthesize":
		out, _ := json.Marshal(OrientSynthesizeOut{
			Action:  "done",
			Summary: exampleOrientationSummary("scope-settled"),
		})
		return out
	case "Design", "DesignRefine":
		return trimPlanJSON(t, researchSpecRel, strings.ToLower(key), []TaskSpec{t1})
	case "DesignStepBack":
		out, _ := json.Marshal(designStepBackAdvice{Diagnosis: "root cause", Guidance: "update spec"})
		return out
	case "DesignTrim":
		return passThroughDesignTrim(t, in)
	case "RoastExplore":
		out, _ := json.Marshal(RoastExploreOut{Loaded: true, FilesRead: []string{"spec.md"}})
		return out
	case "RoastScoutRun", "RoastScoutRunOther":
		out, _ := json.Marshal(RoastScoutAnswer{Findings: []RoastScoutFinding{}})
		return out
	case "RoastDedupe":
		var pool []struct {
			ID int `json:"id"`
		}
		_ = json.Unmarshal([]byte(in.Inputs["FINDINGS_JSON"]), &pool)
		groups := []RoastDedupeGroup{}
		for i, p := range pool {
			groups = append(groups, RoastDedupeGroup{IDs: []int{p.ID}, SuggestedSeverity: SeverityShouldFix, Rank: i + 1})
		}
		out, _ := json.Marshal(RoastDedupeGroups{Groups: groups})
		return out
	case "RoastSeatJudge":
		writeVoteDocs(in)
		out, _ := json.Marshal(RoastSeatAnswer{Verdict: "REJECT", Severity: SeverityFYI, Evidence: "premise holds"})
		return out
	case "RoastReport":
		out, _ := json.Marshal(RoastReportResult{Verdict: RoastHeadlineVerdict("clean"), Qualifiers: []string{}, Confirmed: []ReportFinding{}, Rejected: []string{"F1"}, Nits: []string{}, Escalations: []string{}, SeatAgreement: "1/1"})
		return out
	}
	t.Fatalf("no answer for agent state %s", in.State)
	return nil
}

func (r *researchRun) fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func (r *researchRun) gitClean(dir string) bool {
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	return err == nil && strings.TrimSpace(string(out)) == ""
}

func (r *researchRun) spikeDirs() []string {
	m, _ := filepath.Glob(filepath.Join(r.repo, ".worktrees", "super-code", "*-spike-*"))
	out, _ := exec.Command("git", "-C", r.repo, "worktree", "list", "--porcelain").Output()
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "-spike-") {
			m = append(m, line)
		}
	}
	return m
}

func (r *researchRun) readDossier() ResearchDossier {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.records, ResearchDossierJSONPath))
	if err != nil {
		r.t.Fatalf("read dossier.json: %v", err)
	}
	var d ResearchDossier
	if err := json.Unmarshal(raw, &d); err != nil {
		r.t.Fatal(err)
	}
	return d
}

func requireSuccess(t *testing.T, end wf.Instruction) {
	t.Helper()
	if end.State != "Done" || end.Outcome != wf.Success {
		t.Fatalf("ended state=%s outcome=%s cause=%s", end.State, end.Outcome, end.Cause)
	}
}

func spikeItem(id string) ResearchItem {
	return ResearchItem{ID: id, Kind: ResearchSpike, Trigger: TriggerRuntimeSpike, Question: "Does the flag parse?", CheapestCheck: "run a probe", KillCriteria: "parse error"}
}

func absIn(repo, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(repo, p)
}

// TestResearchOffKeepsBaselinePath: orient=off + design-research=off visits no
// orient/research state, gives no agent a dossier path, and writes no dossier.
func TestResearchOffKeepsBaselinePath(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "off", map[string]string{OrientParam: string(DepthOff)})
	requireSuccess(t, r.drive())
	if r.visits["OrientScope"] != 0 {
		t.Error("orient=off visited OrientScope")
	}
	for state, ins := range r.inputs {
		for _, in := range ins {
			if _, ok := in["RESEARCH_DOSSIER_PATH"]; ok {
				t.Errorf("off gave %s a RESEARCH_DOSSIER_PATH", state)
			}
			if _, ok := in["RESEARCH_MODE"]; ok {
				t.Errorf("off gave %s a RESEARCH_MODE", state)
			}
		}
	}
	if r.fileExists(filepath.Join(r.records, ResearchDossierJSONPath)) {
		t.Error("off wrote a dossier")
	}
	if r.visits["RoastScoutRun"] == 0 {
		t.Error("off skipped the design roast")
	}
}

// TestOrientGraphCompilesDossierAndCleansSpikes: one scout item and one spike
// succeed in orient=standard; the spike worktree exists while the worker runs
// and is removed afterwards; the v2 dossier is written, committed, and handed
// to Design and DesignTrim.
func TestOrientGraphCompilesDossierAndCleansSpikes(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "off", map[string]string{OrientParam: string(DepthStandard)})
	r.handlers["OrientScope"] = func(wf.Instruction) (json.RawMessage, bool) {
		out, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "cli reference", Used: true, Reason: "Checked CLI docs."}},
			Threads:         []ResearchItem{exampleResearchItem(), spikeItem("R2")},
			Rationale:       "External CLI contract and flag spike.",
		})
		return out, true
	}
	r.handlers["OrientScoutWorker"] = func(wf.Instruction) (json.RawMessage, bool) {
		out, _ := json.Marshal(exampleResearchFinding())
		return out, true
	}
	sawWorktree := false
	r.handlers["OrientSpikeWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		wt := absIn(r.repo, in.Inputs["SPIKE_WORKTREE"])
		if _, err := os.Stat(filepath.Join(wt, ".git")); err == nil {
			sawWorktree = true
		}
		log := absIn(r.repo, in.Inputs["SPIKE_LOG_PATH"])
		_ = os.MkdirAll(filepath.Dir(log), 0o755)
		_ = os.WriteFile(log, []byte("$ go run ./probe\nok\n"), 0o644)
		f := ResearchFinding{ID: "R2", Kind: ResearchSpike, Status: ResearchVerified, Conclusion: "flag parses",
			DesignImplications: []string{"keep flag parsing in main"}, SpikeCommand: "go run ./probe", SpikeArtifact: log,
			Citations: []ResearchCitation{{Source: "go run ./probe", Quote: "ok"}}}
		out, _ := json.Marshal(f)
		return out, true
	}
	requireSuccess(t, r.drive())
	if !sawWorktree {
		t.Error("spike worker ran without its detached worktree")
	}
	if dirs := r.spikeDirs(); len(dirs) != 0 {
		t.Errorf("spike worktree left behind: %v", dirs)
	}
	d := r.readDossier()
	if d.Version != 2 || d.SourceStage != "orient" || len(d.Items) != 2 || d.Items[1].Status != ResearchVerified {
		t.Errorf("dossier = %+v", d)
	}
	committed := filepath.Join(r.worktree(), researchDossierRel("research-demo"))
	if !r.fileExists(committed) || !r.gitClean(r.worktree()) {
		t.Error("dossier not committed cleanly in the integration worktree")
	}
	for _, state := range []string{"Design", "DesignTrim"} {
		if len(r.inputs[state]) == 0 || r.inputs[state][0]["RESEARCH_DOSSIER_PATH"] == "" {
			t.Errorf("%s did not receive RESEARCH_DOSSIER_PATH", state)
		}
	}
	if !strings.Contains(r.prompts["DesignTrim"][0], "load-bearing") {
		t.Error("DesignTrim prompt lacks the dossier guidance")
	}
}

// TestOrientSpikeCleanupOnWorkerFailure: a spike worker that fails still
// removes its worktree, and the item becomes inconclusive; the design run
// continues.
func TestOrientSpikeCleanupOnWorkerFailure(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "off", map[string]string{OrientParam: string(DepthStandard)})
	r.handlers["OrientScope"] = func(wf.Instruction) (json.RawMessage, bool) {
		out, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "local probe", Used: true, Reason: "Needs runtime probe."}},
			Threads:         []ResearchItem{spikeItem("R1")},
			Rationale:       "Run probe.",
		})
		return out, true
	}
	sawWorktree := false
	r.handlers["OrientSpikeWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		if _, err := os.Stat(filepath.Join(absIn(r.repo, in.Inputs["SPIKE_WORKTREE"]), ".git")); err == nil {
			sawWorktree = true
		}
		_ = os.WriteFile(filepath.Join(absIn(r.repo, in.Inputs["SPIKE_WORKTREE"]), "probe.go"), []byte("package main\n"), 0o644)
		if _, err := r.x.(*wf.Engine).FailedAs(r.run, in.Name, "probe crashed", wf.FailBlocked); err != nil {
			t.Fatalf("FailedAs: %v", err)
		}
		return nil, false
	}
	requireSuccess(t, r.drive())
	if !sawWorktree {
		t.Error("spike worker ran without its detached worktree")
	}
	if dirs := r.spikeDirs(); len(dirs) != 0 {
		t.Errorf("spike worktree left behind after failure: %v", dirs)
	}
	d := r.readDossier()
	if len(d.Items) != 1 || d.Items[0].Status != ResearchInconclusive || d.Items[0].Limitations == "" {
		t.Errorf("failed spike dossier = %+v", d.Items)
	}
	if r.visits["Design"] != 1 {
		t.Error("design did not run after a failed spike")
	}
	if !r.gitClean(r.worktree()) {
		t.Error("integration worktree dirty")
	}
}

func roastSpikeScout(in wf.Instruction) (json.RawMessage, bool) {
	out, _ := json.Marshal(RoastScoutAnswer{Findings: []RoastScoutFinding{{
		Claim: "The spec assumes --quiet is accepted by the CLI parser", Location: "spec.md: Flags",
		Category: "feasibility", External: true, Evidence: "No doc or probe cited.",
		Kind: "UNVERIFIED-ASSUMPTION", Spike: "Question: does the parser accept --quiet? / Cheapest test: run it / Kill criteria: error",
	}}})
	return out, true
}

func seatWithResearch(t *testing.T) func(wf.Instruction) (json.RawMessage, bool) {
	return func(in wf.Instruction) (json.RawMessage, bool) {
		writeVoteDocs(in)
		ans := RoastSeatAnswer{Verdict: "REJECT", Severity: SeverityFYI, Evidence: "probe shows the parser accepts --quiet"}
		if strings.Contains(in.Prompt, "This seat has a counter-spike budget for this finding.") {
			ans.Research = &ResearchFinding{ID: "R1", Kind: ResearchSpike, Status: ResearchVerified, Conclusion: "parser accepts --quiet",
				DesignImplications: []string{"no custom parsing needed"}, SpikeCommand: "go run ./probe --quiet",
				Citations: []ResearchCitation{{Source: "go run ./probe --quiet", Quote: "ok"}}}
		}
		out, _ := json.Marshal(ans)
		return out, true
	}
}

// TestResearchRoastArmRecordsCounterSpike: orient=off + design-research=roast;
// the scout raises an unverified assumption with a spike, the judge seat gets
// the counter-spike budget, and DossierMerge writes and commits a roast dossier.
func TestResearchRoastArmRecordsCounterSpike(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "roast", map[string]string{OrientParam: string(DepthOff)})
	r.handlers["RoastScoutRun"] = roastSpikeScout
	r.handlers["RoastSeatJudge"] = seatWithResearch(t)
	requireSuccess(t, r.drive())
	if r.visits["OrientScope"] != 0 {
		t.Error("orient=off ran OrientScope")
	}
	if !strings.Contains(r.prompts["RoastScoutRun"][0], "UNVERIFIED-ASSUMPTION") || !strings.Contains(r.prompts["RoastScoutRun"][0], "Research mode") {
		t.Error("roast arm scout prompt lacks research guidance")
	}
	if !strings.Contains(strings.Join(r.prompts["RoastSeatJudge"], "\n"), "counter-spike budget") {
		t.Error("judge seat got no counter-spike budget")
	}
	d := r.readDossier()
	if d.SourceStage != "roast" || len(d.Items) != 2 || d.Items[0].Kind != ResearchSpike || d.Items[0].Source != "roast" || d.Items[0].SpikeArtifact == "" || !strings.Contains(d.Items[0].Question, "--quiet") {
		t.Errorf("roast dossier = %+v", d)
	}
	if !r.fileExists(filepath.Join(r.worktree(), researchDossierRel("research-demo"))) || !r.gitClean(r.worktree()) {
		t.Error("roast dossier not committed cleanly")
	}
}

// TestOrientAndRoastMergeIntoSingleDossier: orient=standard + design-research=on
// merges orient findings + OrientationSummary with roast counter-spikes.
func TestOrientAndRoastMergeIntoSingleDossier(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "on", map[string]string{OrientParam: string(DepthStandard)})
	r.handlers["OrientScope"] = func(wf.Instruction) (json.RawMessage, bool) {
		out, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "cli docs", Used: true, Reason: "Checked CLI contract."}},
			Threads:         []ResearchItem{exampleResearchItem()},
			Rationale:       "Verify CLI flag contract.",
		})
		return out, true
	}
	r.handlers["OrientScoutWorker"] = func(wf.Instruction) (json.RawMessage, bool) {
		out, _ := json.Marshal(exampleResearchFinding())
		return out, true
	}
	r.handlers["RoastScoutRun"] = roastSpikeScout
	r.handlers["RoastSeatJudge"] = seatWithResearch(t)
	requireSuccess(t, r.drive())
	if !strings.Contains(r.prompts["RoastScoutRun"][0], "Settled research items") {
		t.Error("roast scouts did not get the orient dossier index")
	}
	d := r.readDossier()
	if d.Version != 2 || d.Orientation == nil || d.SourceStage != "merged" || len(d.Items) != 3 || d.Items[0].Source != "orient" || d.Items[1].ID != "R2" || d.Items[1].Source != "roast" || d.Items[2].ID != "R3" {
		t.Errorf("merged dossier = %+v", d)
	}
	if !r.gitClean(r.worktree()) || len(r.spikeDirs()) != 0 {
		t.Error("worktree dirty or spike dirs left")
	}
}

func TestDesignRoastResearchInputsIncludeOrientationIndex(t *testing.T) {
	t.Parallel()
	base := RoastInput{Mode: ModeDesign}
	pf := preflightInfo{ResearchMode: "roast", SpikeCap: 2, ResearchDossierPath: "x/research-dossier.md"}
	pre := dossierOut(ResearchDossier{
		Version:     2,
		SourceStage: "orient",
		Orientation: &OrientationSummary{
			Summary:       "Use shared rate-limiter.",
			ReusableParts: []string{"pkg/ratelimit token bucket"},
			PriorDesigns:  []string{"ADR-11 rate limits"},
			StopReason:    "scope-settled",
		},
		Items: []ResearchFinding{exampleResearchFinding()},
	}, 1)
	in := researchRoastInput(base, pf, pre)
	if in.ResearchMode != "roast" || in.ResearchDossier == nil || in.SpikeCap != 2 || in.ResearchDossierPath == "" {
		t.Errorf("roast input = %+v", in)
	}
	got := renderDossierIndex(in.ResearchDossier)
	for _, want := range []string{"[Reusable] pkg/ratelimit token bucket", "[Prior design] ADR-11 rate limits", "[R1] docs-verify, verified"} {
		if !strings.Contains(got, want) {
			t.Errorf("renderDossierIndex = %q, missing %q", got, want)
		}
	}
}

func TestRoastRefutedResearchForcesDesignRefine(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "roast", map[string]string{OrientParam: string(DepthOff)})
	if err := os.WriteFile(filepath.Join(r.repo, ".gitignore"), []byte("docs/super-code\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", ".gitignore"}, {"commit", "-q", "-m", "ignore specs dir"}} {
		if out, err := exec.Command("git", append([]string{"-C", r.repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	r.handlers["RoastScoutRun"] = roastSpikeScout
	r.handlers["RoastDedupe"] = func(in wf.Instruction) (json.RawMessage, bool) {
		var pool []struct {
			ID int `json:"id"`
		}
		_ = json.Unmarshal([]byte(in.Inputs["FINDINGS_JSON"]), &pool)
		groups := []RoastDedupeGroup{}
		for i, p := range pool {
			groups = append(groups, RoastDedupeGroup{IDs: []int{p.ID}, SuggestedSeverity: SeverityShouldFix, Rank: i + 1})
		}
		out, _ := json.Marshal(RoastDedupeGroups{Groups: groups})
		return out, true
	}
	r.handlers["RoastSeatJudge"] = func(in wf.Instruction) (json.RawMessage, bool) {
		writeVoteDocs(in)
		ans := RoastSeatAnswer{Verdict: "REJECT", Severity: SeverityFYI, Evidence: "flag rejected by probe"}
		if strings.Contains(in.Prompt, "This seat has a counter-spike budget for this finding.") {
			ans.Research = &ResearchFinding{
				ID:                 "R1",
				Kind:               ResearchSpike,
				Status:             ResearchRefuted,
				Conclusion:         "tool --quiet does not exist",
				DesignImplications: []string{"remove --quiet from spec"},
				Citations:          []ResearchCitation{{Source: "tool --help", Quote: "unknown flag: --quiet"}},
				SpikeCommand:       "tool --quiet",
			}
		}
		out, _ := json.Marshal(ans)
		return out, true
	}
	requireSuccess(t, r.drive())
	if len(r.prompts["DesignRefine"]) == 0 {
		t.Fatalf("expected DesignRefine to run when roast research is refuted; visits=%v", r.visits)
	}
	if !strings.Contains(r.prompts["DesignRefine"][0], "Refuted research assumptions") || !strings.Contains(r.prompts["DesignRefine"][0], "tool --quiet does not exist") {
		t.Errorf("DesignRefine prompt missing refuted research summary:\n%s", r.prompts["DesignRefine"][0])
	}
	if !r.fileExists(filepath.Join(r.worktree(), researchDossierRel("research-demo"))) || !r.gitClean(r.worktree()) {
		t.Error("roast dossier not committed cleanly despite .gitignore")
	}
}

func TestCommitDossierScriptRestoresCleanWorktreeOnHookFailure(t *testing.T) {
	t.Parallel()
	repo := preflightReadyRepo(t, "main")
	rel := researchDossierRel("hook-demo")
	full := filepath.Join(repo, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}

	hookPath := filepath.Join(repo, ".git", "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(hookPath), 0o755); err != nil {
		t.Fatal(err)
	}
	installRejectHook := func() {
		t.Helper()
		if err := os.WriteFile(hookPath, []byte("#!/usr/bin/env bash\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	assertClean := func() {
		t.Helper()
		out, err := exec.Command("git", "-C", repo, "status", "--porcelain").CombinedOutput()
		if err != nil {
			t.Fatalf("git status: %v: %s", err, out)
		}
		if strings.TrimSpace(string(out)) != "" {
			t.Fatalf("expected clean worktree, got git status --porcelain:\n%s", out)
		}
	}

	// 1. New untracked dossier file + rejecting pre-commit hook: exits non-zero, removes file, leaves worktree clean.
	installRejectHook()
	if err := os.WriteFile(full, []byte("# Initial Dossier\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("bash", "-c", commitDossierScript, "research-dossier-commit", repo, rel).Run(); err == nil {
		t.Fatal("expected commitDossierScript to exit non-zero when pre-commit hook rejects")
	}
	if _, err := os.Stat(full); !os.IsNotExist(err) {
		t.Errorf("expected untracked dossier file to be removed on failed commit, stat err = %v", err)
	}
	assertClean()

	// 2. Commit v1 cleanly once hook is removed, then re-enable rejecting hook for an update:
	//    exits non-zero, restores committed v1 content, and leaves worktree clean.
	if err := os.Remove(hookPath); err != nil {
		t.Fatal(err)
	}
	v1 := "# Committed Dossier v1\n"
	if err := os.WriteFile(full, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", "-c", commitDossierScript, "research-dossier-commit", repo, rel).CombinedOutput(); err != nil {
		t.Fatalf("commit v1 failed: %v: %s", err, out)
	}
	assertClean()

	installRejectHook()
	if err := os.WriteFile(full, []byte("# Uncommitted Dossier v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("bash", "-c", commitDossierScript, "research-dossier-commit", repo, rel).Run(); err == nil {
		t.Fatal("expected commitDossierScript update to exit non-zero when pre-commit hook rejects")
	}
	gotBytes, err := os.ReadFile(full)
	if err != nil {
		t.Fatalf("expected committed v1 dossier to remain after failed update: %v", err)
	}
	if string(gotBytes) != v1 {
		t.Errorf("dossier content after failed update = %q, want %q", string(gotBytes), v1)
	}
	assertClean()
}
