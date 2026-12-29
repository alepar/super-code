package superauto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alepar/super/wf"
)

func TestParseOrientResolveAndPreflight(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw  string
		want OrientConfig
	}{
		{"", OrientConfig{Depth: DepthStandard, Enabled: true, MaxWaves: 1, ItemCap: 5, SpikeCap: 2}},
		{"off", OrientConfig{Depth: DepthOff, Enabled: false, MaxWaves: 0, ItemCap: 0, SpikeCap: 0}},
		{" quick ", OrientConfig{Depth: DepthQuick, Enabled: false, MaxWaves: 0, ItemCap: 0, SpikeCap: 0}},
		{"standard", OrientConfig{Depth: DepthStandard, Enabled: true, MaxWaves: 1, ItemCap: 5, SpikeCap: 2}},
		{" deep ", OrientConfig{Depth: DepthDeep, Enabled: true, MaxWaves: 6, ItemCap: 6, SpikeCap: 4}},
	}
	for _, tc := range cases {
		got, err := ParseOrient(tc.raw)
		if err != nil {
			t.Fatalf("ParseOrient(%q) unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Errorf("ParseOrient(%q) = %+v, want %+v", tc.raw, got, tc.want)
		}
	}

	if _, err := ParseOrient("hybrid"); err == nil {
		t.Error("expected ParseOrient(\"hybrid\") to fail")
	}

	// Inheritance from --param depth when orient is unset.
	if got := resolveOrient("", "quick"); got.Enabled || got.Depth != DepthQuick {
		t.Errorf("resolveOrient(\"\", \"quick\") = %+v, want quick/disabled", got)
	}
	if got := resolveOrient("", "deep"); !got.Enabled || got.Depth != DepthDeep || got.MaxWaves != 6 || got.ItemCap != 6 || got.SpikeCap != 4 {
		t.Errorf("resolveOrient(\"\", \"deep\") = %+v, want deep (6 waves, 6 items, 4 spikes)", got)
	}
	// Explicit orient overrides --param depth.
	if got := resolveOrient("standard", "quick"); !got.Enabled || got.Depth != DepthStandard || got.MaxWaves != 1 {
		t.Errorf("resolveOrient(\"standard\", \"quick\") = %+v, want standard", got)
	}
	if got := resolveOrient("off", "deep"); got.Enabled || got.Depth != DepthOff {
		t.Errorf("resolveOrient(\"off\", \"deep\") = %+v, want off", got)
	}

	// Derive on orientParamSpec inherits DepthParam.
	if got, err := orientParamSpec.Derive(wf.RunContext{Params: map[string]string{DepthParam: "deep"}}); err != nil || got != "deep" {
		t.Errorf("orientParamSpec.Derive(depth=deep) = %q, %v; want \"deep\"", got, err)
	}
	if got, err := orientParamSpec.Derive(wf.RunContext{Params: map[string]string{}}); err != nil || got != "standard" {
		t.Errorf("orientParamSpec.Derive(empty) = %q, %v; want \"standard\"", got, err)
	}

	// Preflight refuses invalid values with clear remedy.
	pfCheck := orientPreflight()
	if ref := pfCheck.Run(wf.PreflightContext{Params: map[string]string{OrientParam: "turbo"}}); ref == nil || !strings.Contains(ref.Remedy, "orient=off|quick|standard|deep") {
		t.Errorf("orientPreflight(\"turbo\") = %+v, want refusal with remedy", ref)
	}
	if ref := pfCheck.Run(wf.PreflightContext{Params: map[string]string{OrientParam: "deep"}}); ref != nil {
		t.Errorf("orientPreflight(\"deep\") unexpected refusal: %+v", ref)
	}
}

func TestOrientScopeAndSynthesizeChecks(t *testing.T) {
	t.Parallel()

	validSummary := OrientationSummary{
		Summary:         "Reuse internal auth-gateway service [R1] and follow RFC-19.",
		SourcesSurveyed: []SourceSurveyEntry{{Source: "org-catalog MCP", Used: true, Reason: "Queried service registry."}},
		ReusableParts:   []string{"auth-gateway service [R1]"},
		PriorDesigns:    []string{"RFC-19 token validation [R1]"},
		WavesCompleted:  0,
		StopReason:      "scope-settled",
	}

	// 1. OrientScopeOut checks.
	if err := checkOrientScopeOut(OrientScopeOut{
		SourcesSurveyed: validSummary.SourcesSurveyed,
		Threads:         []ResearchItem{},
		QuickSummary:    &validSummary,
		Rationale:       "Settled directly in initial pass.",
	}, 5, 2); err != nil {
		t.Fatalf("valid fast-path OrientScopeOut refused: %v", err)
	}

	if err := checkOrientScopeOut(OrientScopeOut{
		SourcesSurveyed: validSummary.SourcesSurveyed,
		Threads:         []ResearchItem{},
		Rationale:       "Missing quickSummary.",
	}, 5, 2); err == nil || !strings.Contains(err.Error(), "quickSummary is required") {
		t.Errorf("fast-path without quickSummary = %v, want quickSummary error", err)
	}

	spikeFinding := exampleResearchFinding()
	spikeFinding.Kind = ResearchSpike
	if err := checkOrientScopeOut(OrientScopeOut{
		SourcesSurveyed: validSummary.SourcesSurveyed,
		DirectFindings:  []ResearchFinding{spikeFinding},
		Threads:         []ResearchItem{exampleResearchItem()},
		Rationale:       "Spike in directFindings.",
	}, 5, 2); err == nil || !strings.Contains(err.Error(), "spikes must be dispatched via threads") {
		t.Errorf("spike in directFindings = %v, want refusal", err)
	}

	if err := checkOrientScopeOut(OrientScopeOut{
		SourcesSurveyed: validSummary.SourcesSurveyed,
		Threads:         []ResearchItem{spikeItem("R1"), spikeItem("R2"), spikeItem("R3")},
		Rationale:       "Too many spikes.",
	}, 5, 2); err == nil || !strings.Contains(err.Error(), "spikes, the cap is 2") {
		t.Errorf("over spike cap = %v, want spike cap error", err)
	}

	// 2. OrientSynthesizeOut checks.
	// standard refuses continue.
	if err := checkOrientSynthesizeOut(OrientSynthesizeOut{
		Action:       "continue",
		Threads:      []ResearchItem{exampleResearchItem()},
		GapRationale: "want another wave",
	}, string(DepthStandard), 1, 1, 5, 2); err == nil || !strings.Contains(err.Error(), "only allowed when orient=deep") {
		t.Errorf("standard continue = %v, want refusal", err)
	}

	// deep allows continue while waveNum < maxWaves and within remaining spike cap.
	if err := checkOrientSynthesizeOut(OrientSynthesizeOut{
		Action: "continue",
		Threads: []ResearchItem{{
			ID: "R1", Kind: ResearchSourceDiscovery, Trigger: TriggerPriorDesign,
			Question: "What replaces deprecated RFC-12?", CheapestCheck: "Query RFC-19.", KillCriteria: "RFC-19 unrelated.",
		}},
		GapRationale: "RFC-12 is deprecated and points to RFC-19.",
	}, string(DepthDeep), 1, 6, 6, 2); err != nil {
		t.Errorf("valid deep continue refused: %v", err)
	}

	// deep refuses continue at waveNum >= maxWaves.
	if err := checkOrientSynthesizeOut(OrientSynthesizeOut{
		Action:       "continue",
		Threads:      []ResearchItem{exampleResearchItem()},
		GapRationale: "wave 7",
	}, string(DepthDeep), 6, 6, 6, 2); err == nil || !strings.Contains(err.Error(), "max waves reached") {
		t.Errorf("deep continue at maxWaves = %v, want max waves refusal", err)
	}

	// deep continue enforces remainingSpikes and non-empty gapRationale.
	if err := checkOrientSynthesizeOut(OrientSynthesizeOut{
		Action:       "continue",
		Threads:      []ResearchItem{spikeItem("R1"), spikeItem("R2")},
		GapRationale: "two spikes when 1 remains",
	}, string(DepthDeep), 2, 6, 6, 1); err == nil || !strings.Contains(err.Error(), "spikes, the cap is 1") {
		t.Errorf("deep continue over remainingSpikes = %v, want spike cap error", err)
	}
	if err := checkOrientSynthesizeOut(OrientSynthesizeOut{
		Action:  "continue",
		Threads: []ResearchItem{exampleResearchItem()},
	}, string(DepthDeep), 2, 6, 6, 1); err == nil || !strings.Contains(err.Error(), "gapRationale is required") {
		t.Errorf("deep continue without gapRationale = %v, want gapRationale error", err)
	}

	// done requires valid summary and stopReason.
	badReason := validSummary
	badReason.StopReason = "bored"
	if err := checkOrientSynthesizeOut(OrientSynthesizeOut{
		Action:  "done",
		Summary: &badReason,
	}, string(DepthDeep), 2, 6, 6, 2); err == nil || !strings.Contains(err.Error(), "stopReason") {
		t.Errorf("done with invalid stopReason = %v, want stopReason error", err)
	}
}

func TestMultiWaveAccumulationPreservesMonotonicIDsSpikesAndSources(t *testing.T) {
	t.Parallel()

	direct := exampleResearchFinding()
	direct.ID = "R99" // normalizeDirectFindings must renumber to R1
	direct.Kind = ResearchSourceDiscovery

	scopeOut := OrientScopeOut{
		SourcesSurveyed: []SourceSurveyEntry{
			{Source: "org-catalog MCP", Used: true, Reason: "Found Service A."},
			{Source: "slack MCP", Used: false, Reason: "Not needed in scope pass."},
		},
		DirectFindings: []ResearchFinding{direct},
		Rationale:      "Follow up across waves.",
	}

	st := initialOrientState(scopeOut)
	if st.NextID != 1 || len(st.Items) != 1 || st.Items[0].ID != "R1" || st.Items[0].Source != "orient" {
		t.Fatalf("initialOrientState = %+v, want R1 direct finding", st)
	}

	// Wave 1: 1 doc item + 1 spike -> must receive IDs R2, R3 and SpikesUsed=1.
	w1Raw := []ResearchItem{
		{ID: "R1", Kind: ResearchDocsVerify, Trigger: TriggerPriorDesign, Question: "Check RFC-12", CheapestCheck: "read RFC-12", KillCriteria: "deprecated"},
		spikeItem("R2"),
	}
	w1Threads, w1Spikes := prepareOrientWaveThreads(w1Raw, st.NextID, 6, 4)
	if w1Spikes != 1 || w1Threads[0].ID != "R2" || w1Threads[1].ID != "R3" {
		t.Fatalf("wave 1 threads = %+v (spikes=%d), want R2, R3 and 1 spike", w1Threads, w1Spikes)
	}
	f2 := exampleResearchFinding()
	f2.ID, f2.Question, f2.Conclusion = "R2", "Check RFC-12", "RFC-12 points to RFC-19"
	f3 := ResearchFinding{
		ID: "R3", Kind: ResearchSpike, Status: ResearchVerified, Question: w1Threads[1].Question,
		Conclusion: "probe passed", DesignImplications: []string{"ok"}, SpikeCommand: "go test ./probe",
		Citations: []ResearchCitation{{Source: "go test ./probe", Quote: "PASS"}},
	}
	st = accumulateOrientWave(st, 1, w1Threads, []ResearchFinding{f2, f3}, nil)
	if st.WavesCompleted != 1 || st.NextID != 3 || st.SpikesUsed != 1 || len(st.Items) != 3 {
		t.Fatalf("after wave 1 state = %+v", st)
	}

	// Wave 2: 2 items (1 alternatives + 1 spike) + additional source upgrading slack MCP to Used=true -> IDs R4, R5, SpikesUsed=2.
	w2Raw := []ResearchItem{
		{ID: "R1", Kind: ResearchAlternatives, Trigger: TriggerReusableAsset, Question: "Compare Service B vs C", CheapestCheck: "catalog", KillCriteria: "neither fits"},
		spikeItem("R2"),
	}
	w2Threads, w2Spikes := prepareOrientWaveThreads(w2Raw, st.NextID, 6, 4-st.SpikesUsed)
	if w2Spikes != 1 || w2Threads[0].ID != "R4" || w2Threads[1].ID != "R5" {
		t.Fatalf("wave 2 threads = %+v (spikes=%d), want R4, R5", w2Threads, w2Spikes)
	}
	f4 := exampleResearchFinding()
	f4.ID, f4.Kind, f4.Conclusion = "R4", ResearchAlternatives, "Service B fits NFRs"
	f5 := f3
	f5.ID = "R5"
	st = accumulateOrientWave(st, 2, w2Threads, []ResearchFinding{f4, f5}, []SourceSurveyEntry{
		{Source: "slack MCP", Used: true, Reason: "Checked #arch-decisions for RFC-19 rollout."},
		{Source: "adr-index", Used: true, Reason: "Read ADR-04."},
	})
	if st.WavesCompleted != 2 || st.NextID != 5 || st.SpikesUsed != 2 || len(st.Items) != 5 {
		t.Fatalf("after wave 2 state = %+v", st)
	}

	// Wave 3: 1 source-discovery item -> ID R6, all R1..R6 preserved monotonically!
	w3Raw := []ResearchItem{
		{ID: "R1", Kind: ResearchSourceDiscovery, Trigger: TriggerPriorDesign, Question: "Verify ADR-04 rate limit", CheapestCheck: "read ADR-04", KillCriteria: "< 100 rps"},
	}
	w3Threads, _ := prepareOrientWaveThreads(w3Raw, st.NextID, 6, 4-st.SpikesUsed)
	f6 := exampleResearchFinding()
	f6.ID, f6.Kind, f6.Conclusion = "R6", ResearchSourceDiscovery, "ADR-04 guarantees 5000 rps"
	st = accumulateOrientWave(st, 3, w3Threads, []ResearchFinding{f6}, nil)

	if st.WavesCompleted != 3 || st.NextID != 6 || st.SpikesUsed != 2 || len(st.Items) != 6 {
		t.Fatalf("after wave 3 state = %+v", st)
	}
	gotIDs := make([]string, len(st.Items))
	for i, it := range st.Items {
		gotIDs[i] = it.ID
		if it.Source != "orient" {
			t.Errorf("item %s Source = %q, want \"orient\"", it.ID, it.Source)
		}
	}
	wantIDs := []string{"R1", "R2", "R3", "R4", "R5", "R6"}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("accumulated IDs = %v, want %v", gotIDs, wantIDs)
	}
	if len(st.SourcesSurveyed) != 3 || !st.SourcesSurveyed[1].Used {
		t.Errorf("merged SourcesSurveyed = %+v, want 3 unique sources with slack MCP upgraded to Used=true", st.SourcesSurveyed)
	}
	ledger := renderOrientLedgerMD(st, "deep", 3, 6, 2)
	for _, needle := range []string{"Completed waves: 3 / 6", "### [R1]", "### [R6]", "ADR-04 guarantees 5000 rps", "**slack MCP** (used)"} {
		if !strings.Contains(ledger, needle) {
			t.Errorf("rendered ledger missing %q:\n%s", needle, ledger)
		}
	}
}

func TestOrientOffAndQuickSkipStraightToDesign(t *testing.T) {
	t.Parallel()
	for _, orientVal := range []string{"off", "quick"} {
		t.Run(orientVal, func(t *testing.T) {
			t.Parallel()
			r := newResearchRun(t, "off", map[string]string{
				OrientParam:      orientVal,
				DesignRoastParam: string(DepthOff),
			})
			requireSuccess(t, r.drive())
			for _, st := range []string{"OrientScope", "OrientScoutWorker", "OrientSpikeWorker", "OrientSynthesize"} {
				if r.visits[st] != 0 {
					t.Errorf("orient=%s visited %s (%d times)", orientVal, st, r.visits[st])
				}
			}
			if r.visits["Design"] != 1 {
				t.Errorf("orient=%s Design visits = %d, want 1", orientVal, r.visits["Design"])
			}
		})
	}
}

func TestOrientStandardFastPathCommitsDossierAndBindsEnvFacts(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "off", map[string]string{
		OrientParam:         string(DepthStandard),
		DesignRoastParam:    string(DepthOff),
		NetworkParam:        "unavailable",
		HostOSParam:         "linux",
		HostArchParam:       "amd64",
		ToolchainCacheParam: "writable",
		DevicesParam:        "local-sqlite",
		BuildParam:          "go build ./...",
	})
	var scopeIns wf.Instruction
	r.handlers["OrientScope"] = func(in wf.Instruction) (json.RawMessage, bool) {
		scopeIns = in
		out, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{
				{Source: "repo docs/plans", Used: true, Reason: "Checked prior plans; none overlap."},
				{Source: "web search", Used: false, Reason: "Skipped because NETWORK=unavailable."},
			},
			Threads: []ResearchItem{},
			QuickSummary: &OrientationSummary{
				Summary:         "Self-contained CLI flag change; offline build only.",
				SourcesSurveyed: []SourceSurveyEntry{{Source: "repo docs/plans", Used: true, Reason: "Checked prior plans."}},
				OpenGaps:        []string{"Public web skipped (NETWORK=unavailable)."},
				StopReason:      "scope-settled",
			},
			Rationale: "No external or org dependencies apply.",
		})
		return out, true
	}
	requireSuccess(t, r.drive())

	if r.visits["OrientScope"] != 1 || r.visits["OrientScoutWorker"] != 0 || r.visits["OrientSynthesize"] != 0 {
		t.Fatalf("fast-path visits = %v, want OrientScope=1 and 0 workers/synthesize", r.visits)
	}
	// Verify MCPModeInherit on OrientScope.
	if scopeIns.Tools != nil && (scopeIns.Tools.MCP.Mode == wf.MCPModeNone || scopeIns.Tools.MCP.Mode == wf.MCPModeDefault) {
		t.Errorf("OrientScope Tools.MCP.Mode = %q, want inherit (empty)", scopeIns.Tools.MCP.Mode)
	}

	// Verify envfacts + SuiteCommand + BuildCommand appear in BOTH OrientScope and Design prompts!
	for _, stateName := range []string{"OrientScope", "Design"} {
		if len(r.prompts[stateName]) == 0 {
			t.Fatalf("missing prompt for %s", stateName)
		}
		p := r.prompts[stateName][0]
		for _, want := range []string{"unavailable", "linux", "amd64", "writable", "local-sqlite", "go build ./..."} {
			if !strings.Contains(p, want) {
				t.Errorf("%s prompt missing env/command fact %q:\n%s", stateName, want, p)
			}
		}
	}

	// Even though design-research=off, OrientCompile wrote & committed research-dossier.md and Design received RESEARCH_DOSSIER_PATH!
	d := r.readDossier()
	if d.Version != 2 || d.SourceStage != "orient" || d.Orientation == nil || d.Orientation.WavesCompleted != 0 || d.Orientation.StopReason != "scope-settled" {
		t.Fatalf("fast-path dossier = %+v (orientation=%+v)", d, d.Orientation)
	}
	if len(d.Orientation.SourcesSurveyed) != 2 {
		t.Errorf("expected merged SourcesSurveyed (2 entries), got %+v", d.Orientation.SourcesSurveyed)
	}
	committedPath := filepath.Join(r.worktree(), researchDossierRel("research-demo"))
	if !r.fileExists(committedPath) || !r.gitClean(r.worktree()) {
		t.Errorf("research-dossier.md not committed cleanly at %s", committedPath)
	}
	if r.inputs["Design"][0]["RESEARCH_DOSSIER_PATH"] == "" {
		t.Error("Design did not receive RESEARCH_DOSSIER_PATH when orient=standard and design-research=off")
	}
}

func TestOrientDeepTwoWavesEarlySaturationForkMCPParityAndDossierMerge(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "on", map[string]string{
		OrientParam:      string(DepthDeep),
		DesignRoastParam: string(DepthStandard),
	})

	var (
		w1ScoutIns   wf.Instruction
		w2ScoutIns   wf.Instruction
		w1SpikeWT    string
		sawW1SpikeWT bool
	)

	r.handlers["OrientScope"] = func(in wf.Instruction) (json.RawMessage, bool) {
		direct := ResearchFinding{
			ID: "R1", Kind: ResearchSourceDiscovery, Status: ResearchVerified,
			Question: "Which internal catalog services exist?", Conclusion: "org-catalog lists token-svc v1 (RFC-12).",
			DesignImplications: []string{"Inspect RFC-12 before greenfield auth."},
			Citations:          []ResearchCitation{{Source: "mcp://org-catalog/services", Quote: "token-svc v1 (see RFC-12)"}},
		}
		out, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "org-catalog MCP", Used: true, Reason: "Listed internal services."}},
			DirectFindings:  []ResearchFinding{direct},
			Threads: []ResearchItem{
				{ID: "R1", Kind: ResearchDocsVerify, Trigger: TriggerPriorDesign, Question: "Read RFC-12 contract", CheapestCheck: "fetch RFC-12", KillCriteria: "RFC-12 deprecated"},
				spikeItem("R2"),
			},
			Rationale: "Verify RFC-12 and run CLI parser feasibility spike in Wave 1.",
		})
		return out, true
	}

	r.handlers["OrientScoutWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		itemID := in.Inputs["ITEM_ID"]
		switch itemID {
		case "R2": // Wave 1 (after R1 directFinding) -> orient-scout-forked!
			w1ScoutIns = in
			f := ResearchFinding{
				ID: "R2", Kind: ResearchDocsVerify, Status: ResearchRefuted,
				Question:           "Read RFC-12 contract",
				Conclusion:         "RFC-12 is deprecated and superseded by RFC-19 (token-svc v2).",
				DesignImplications: []string{"Do not target token-svc v1; inspect RFC-19 in Wave 2."},
				Citations:          []ResearchCitation{{Source: "mcp://org-knowledge/rfc-12", Quote: "Status: Deprecated; replaced by RFC-19"}},
			}
			out, _ := json.Marshal(f)
			return out, true
		case "R4": // Wave 2 -> unforked orient-scout with ORIENT_LEDGER_PATH!
			w2ScoutIns = in
			f := ResearchFinding{
				ID: "R4", Kind: ResearchSourceDiscovery, Status: ResearchVerified,
				Question:           "Verify RFC-19 token-svc v2 contract",
				Conclusion:         "RFC-19 specifies token-svc v2 gRPC CheckToken with Ed25519.",
				DesignImplications: []string{"Integrate token-svc v2 CheckToken per RFC-19."},
				Citations:          []ResearchCitation{{Source: "mcp://org-knowledge/rfc-19", Quote: "token-svc v2 CheckToken uses Ed25519"}},
			}
			out, _ := json.Marshal(f)
			return out, true
		default:
			t.Fatalf("unexpected OrientScoutWorker ITEM_ID=%q", itemID)
			return nil, false
		}
	}

	r.handlers["OrientSpikeWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		w1SpikeWT = in.Inputs["SPIKE_WORKTREE"]
		wtAbs := absIn(r.repo, w1SpikeWT)
		if _, err := os.Stat(filepath.Join(wtAbs, ".git")); err == nil {
			sawW1SpikeWT = true
		}
		logPath := absIn(r.repo, in.Inputs["SPIKE_LOG_PATH"])
		_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
		_ = os.WriteFile(logPath, []byte("$ go test ./...\nok\n"), 0o644)
		f := ResearchFinding{
			ID: in.Inputs["ITEM_ID"], Kind: ResearchSpike, Status: ResearchVerified,
			Question:           in.Inputs["QUESTION"],
			Conclusion:         "CLI flag probe passed cleanly.",
			DesignImplications: []string{"Standard flag parser works without custom lexer."},
			SpikeCommand:       "go test ./...",
			SpikeArtifact:      logPath,
			Citations:          []ResearchCitation{{Source: "go test ./...", Quote: "ok"}},
		}
		out, _ := json.Marshal(f)
		return out, true
	}

	synthCall := 0
	r.handlers["OrientSynthesize"] = func(in wf.Instruction) (json.RawMessage, bool) {
		synthCall++
		if synthCall == 1 {
			out, _ := json.Marshal(OrientSynthesizeOut{
				Action: "continue",
				Threads: []ResearchItem{{
					ID: "R1", Kind: ResearchSourceDiscovery, Trigger: TriggerPriorDesign,
					Question: "Verify RFC-19 token-svc v2 contract", CheapestCheck: "Read RFC-19", KillCriteria: "Incompatible with CLI",
				}},
				GapRationale:      "Wave 1 discovered RFC-12 is deprecated in favor of RFC-19; follow second-hop reference.",
				AdditionalSources: []SourceSurveyEntry{{Source: "org-knowledge MCP", Used: true, Reason: "Fetched RFC-12 and queued RFC-19."}},
			})
			return out, true
		}
		out, _ := json.Marshal(OrientSynthesizeOut{
			Action: "done",
			Summary: &OrientationSummary{
				Summary:           "Integrate token-svc v2 per RFC-19 [R4] and avoid deprecated v1 [R2].",
				SourcesSurveyed:   []SourceSurveyEntry{{Source: "org-catalog MCP", Used: true, Reason: "Cataloged token-svc."}},
				ReusableParts:     []string{"token-svc v2 CheckToken client [R4]"},
				PriorDesigns:      []string{"RFC-19 supersedes deprecated RFC-12 [R2, R4]"},
				DesignCorrections: []string{"Reject token-svc v1 endpoints; require Ed25519 verification [R4]."},
				OpenGaps:          []string{"No metrics MCP configured."},
				StopReason:        "saturated",
			},
		})
		return out, true
	}

	// DesignRoast adds 1 counter-spike finding to verify DossierMerge preserves Orientation verbatim and appends R5!
	r.handlers["RoastScoutRun"] = roastSpikeScout
	r.handlers["RoastSeatJudge"] = seatWithResearch(t)

	requireSuccess(t, r.drive())

	// 1. Early saturation after 2 waves (out of 6 max).
	if r.visits["OrientSynthesize"] != 2 {
		t.Fatalf("OrientSynthesize visits = %d, want 2 (early saturation exit)", r.visits["OrientSynthesize"])
	}
	// 2. Wave 1 scout used orient-scout-forked (ForkFrom=OrientScope) with MCPModeInherit; Wave 2 used unforked orient-scout with ORIENT_LEDGER_PATH!
	if !strings.Contains(w1ScoutIns.State, "orient-scout-forked/OrientScoutWorker") || w1ScoutIns.Dispatch.ForkFrom != "OrientScope" {
		t.Errorf("Wave 1 scout state=%q forkFrom=%q, want orient-scout-forked with ForkFrom=OrientScope", w1ScoutIns.State, w1ScoutIns.Dispatch.ForkFrom)
	}
	if w1ScoutIns.Tools != nil && (w1ScoutIns.Tools.MCP.Mode == wf.MCPModeNone || w1ScoutIns.Tools.MCP.Mode == wf.MCPModeDefault) {
		t.Errorf("Wave 1 orient-scout-forked Tools.MCP.Mode = %q, want inherit", w1ScoutIns.Tools.MCP.Mode)
	}
	if !strings.Contains(w2ScoutIns.State, "orient-scout/OrientScoutWorker") || w2ScoutIns.Dispatch.ForkFrom != "" {
		t.Errorf("Wave 2 scout state=%q forkFrom=%q, want unforked orient-scout", w2ScoutIns.State, w2ScoutIns.Dispatch.ForkFrom)
	}
	if w2ScoutIns.Inputs["ORIENT_LEDGER_PATH"] == "" {
		t.Error("Wave 2 orient-scout did not receive ORIENT_LEDGER_PATH")
	}
	// 3. Wave-scoped detached spike worktree existed during execution and was cleaned up.
	if !sawW1SpikeWT || !strings.Contains(w1SpikeWT, "-spike-w1-r3") {
		t.Errorf("sawW1SpikeWT=%v path=%q, want wave-scoped -spike-w1-r3 worktree", sawW1SpikeWT, w1SpikeWT)
	}
	if dirs := r.spikeDirs(); len(dirs) != 0 {
		t.Errorf("spike worktrees left behind: %v", dirs)
	}
	// 4. DesignRoast scouts saw ReusableParts & PriorDesigns in RESEARCH_INDEX.
	if len(r.prompts["RoastScoutRun"]) == 0 ||
		!strings.Contains(r.prompts["RoastScoutRun"][0], "[Reusable] token-svc v2") ||
		!strings.Contains(r.prompts["RoastScoutRun"][0], "[Prior design] RFC-19") {
		t.Errorf("DesignRoast scout prompt missing ReusableParts/PriorDesigns index:\n%s", r.prompts["RoastScoutRun"][0])
	}
	// 5. Final merged dossier preserves Version=2, Orientation verbatim, WavesCompleted=2, StopReason="saturated", and R1..R4 (orient) + R5.. (roast)!
	d := r.readDossier()
	if d.Version != 2 || d.SourceStage != "merged" || d.Orientation == nil {
		t.Fatalf("merged dossier = %+v", d)
	}
	if d.Orientation.WavesCompleted != 2 || d.Orientation.StopReason != "saturated" {
		t.Errorf("merged Orientation = %+v, want WavesCompleted=2 StopReason=saturated", d.Orientation)
	}
	if len(d.Orientation.ReusableParts) != 1 || d.Orientation.ReusableParts[0] != "token-svc v2 CheckToken client [R4]" {
		t.Errorf("merged ReusableParts = %v", d.Orientation.ReusableParts)
	}
	if len(d.Items) < 5 || d.Items[0].ID != "R1" || d.Items[3].ID != "R4" || d.Items[3].Source != "orient" || d.Items[4].ID != "R5" || d.Items[4].Source != "roast" {
		t.Errorf("merged dossier items = %+v, want R1..R4 (orient) followed by R5+ (roast)", d.Items)
	}
	// Verify Orientation Summary appears BEFORE Research Findings Ledger in committed research-dossier.md.
	committedMDBytes, err := os.ReadFile(filepath.Join(r.worktree(), researchDossierRel("research-demo")))
	if err != nil {
		t.Fatalf("read committed research-dossier.md: %v", err)
	}
	committedMD := string(committedMDBytes)
	idxOrient := strings.Index(committedMD, "## Orientation Summary")
	idxLedger := strings.Index(committedMD, "## Research Findings Ledger")
	if idxOrient < 0 || idxLedger < 0 || idxOrient >= idxLedger {
		t.Errorf("expected ## Orientation Summary before ## Research Findings Ledger:\n%s", committedMD)
	}
}

func TestOrientFailureDegradesGracefullyPreservingCollectedFindings(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "off", map[string]string{
		OrientParam:      string(DepthStandard),
		DesignRoastParam: string(DepthOff),
	})
	r.handlers["OrientScope"] = func(in wf.Instruction) (json.RawMessage, bool) {
		out, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "org-catalog MCP", Used: true, Reason: "Initial catalog check."}},
			DirectFindings:  []ResearchFinding{exampleResearchFinding()},
			Threads: []ResearchItem{{
				ID: "R1", Kind: ResearchDocsVerify, Trigger: TriggerExternalContract,
				Question: "Verify upstream rate limit", CheapestCheck: "Read API docs", KillCriteria: "< 10 rps",
			}},
			Rationale: "Check rate limit in Wave 1.",
		})
		return out, true
	}
	r.handlers["OrientScoutWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		f := exampleResearchFinding()
		f.ID = in.Inputs["ITEM_ID"]
		f.Conclusion = "Wave 1 verified 1000 rps rate limit."
		out, _ := json.Marshal(f)
		return out, true
	}
	r.handlers["OrientSynthesize"] = func(in wf.Instruction) (json.RawMessage, bool) {
		// Simulate OrientSynthesize failing/blocking after Wave 1 findings are accumulated!
		if _, err := r.x.(*wf.Engine).FailedAs(r.run, in.Name, "provider blocked during synthesis", wf.FailBlocked); err != nil {
			t.Fatalf("FailedAs OrientSynthesize: %v", err)
		}
		return nil, false
	}

	requireSuccess(t, r.drive())

	if r.visits["Design"] != 1 {
		t.Fatalf("Design visits = %d, want 1 after degraded OrientSynthesize", r.visits["Design"])
	}
	d := r.readDossier()
	if d.Version != 2 || d.SourceStage != "orient" || d.Orientation == nil || d.Orientation.StopReason != "degraded" {
		t.Fatalf("degraded dossier = %+v (orientation=%+v), want Version=2 StopReason=degraded", d, d.Orientation)
	}
	if d.Orientation.WavesCompleted != 1 || len(d.Items) != 2 || d.Items[0].ID != "R1" || d.Items[1].ID != "R2" {
		t.Errorf("degraded dossier lost Wave 1 or direct findings: WavesCompleted=%d Items=%+v", d.Orientation.WavesCompleted, d.Items)
	}
	if !r.fileExists(filepath.Join(r.worktree(), researchDossierRel("research-demo"))) || !r.gitClean(r.worktree()) {
		t.Error("degraded dossier not committed cleanly to integration worktree")
	}
}

// TestOrientSpikeCapZeroResearchCapAndOrientLabel verifies explicit research-cap
// and spike-cap=0 overrides alongside @orient model-map routing.
func TestOrientSpikeCapZeroResearchCapAndOrientLabel(t *testing.T) {
	t.Parallel()

	// 1. Verify ResolveRunParams preserves orient=deep defaults (itemCap=6, spikeCap=4) when
	//    research-cap and spike-cap are omitted, and passes explicit overrides cleanly.
	repo := preflightReadyRepo(t, "main")
	var codeReg *wf.Registration
	for i := range Registrations() {
		regs := Registrations()
		if regs[i].Def.Name() == EntrySuperCode {
			codeReg = &regs[i]
			break
		}
	}
	if codeReg == nil {
		t.Fatal("SuperCode registration not found")
	}
	if !strings.Contains(researchCapParamSpec.Source, "max orientation discovery items per wave") {
		t.Errorf("researchCapParamSpec.Source = %q, want orientation wave item cap description", researchCapParamSpec.Source)
	}

	pDeep := map[string]string{
		"goal":         "test caps",
		SuiteParam:     "true",
		OrientParam:    string(DepthDeep),
		"base":         "main",
		"repo":         ".",
		"skillVersion": "0.6.0",
		"design-mode":  "autonomous",
	}
	if err := codeReg.ResolveRunParams(pDeep, wf.RunContext{Workspace: repo, Assets: skillsRootDir(t), Now: time.Now().UTC()}); err != nil {
		t.Fatalf("ResolveRunParams: %v", err)
	}
	pfDeep := preflightInfo{OrientEnabled: true, OrientItemCap: 6, OrientSpikeCap: 4, WorktreePath: ".worktrees/super-code/demo"}
	applyResearch(&pfDeep, pDeep[DesignResearchParam], pDeep[ResearchCapParam], pDeep[SpikeCapParam], "demo")
	if pfDeep.OrientItemCap != 6 || pfDeep.OrientSpikeCap != 4 || pfDeep.SpikeCap != 2 {
		t.Errorf("omitted caps clobbered orient=deep defaults: %+v", pfDeep)
	}

	// Explicit spike-cap=0 and research-cap=3 override OrientSpikeCap, SpikeCap, roastSpikeBudget, and OrientItemCap.
	pfZero := preflightInfo{OrientEnabled: true, OrientItemCap: 6, OrientSpikeCap: 4, WorktreePath: ".worktrees/super-code/demo"}
	applyResearch(&pfZero, "on", "3", "0", "demo")
	if pfZero.OrientSpikeCap != 0 || pfZero.SpikeCap != 0 || roastSpikeBudget(pfZero, 0) != 0 {
		t.Errorf("spike-cap=0 did not disable orient + roast spikes: %+v (roastBudget=%d)", pfZero, roastSpikeBudget(pfZero, 0))
	}
	if pfZero.OrientItemCap != 3 {
		t.Errorf("research-cap=3 -> OrientItemCap = %d, want 3", pfZero.OrientItemCap)
	}

	// Explicit caps also apply to Orient when design-research=off.
	pfOrientOnly := preflightInfo{OrientEnabled: true, OrientItemCap: 5, OrientSpikeCap: 2, WorktreePath: ".worktrees/super-code/demo"}
	applyResearch(&pfOrientOnly, "off", "2", "0", "demo")
	if pfOrientOnly.OrientSpikeCap != 0 || pfOrientOnly.OrientItemCap != 2 {
		t.Errorf("orient with design-research=off ignored explicit caps: %+v", pfOrientOnly)
	}

	// 2. Engine E2E check: spike-cap=0 + research-cap=2 + @orient model-map label rule:
	//    - @orient model-map rule is accepted by SuperCode() and routes OrientScope & OrientScoutWorker
	//    - OrientScope gets ITEM_CAP=2 and SPIKE_CAP=0 (and refuses any spike thread)
	//    - DesignRoast judge seats get no counter-spike budget
	x, stateDir := newDepthTestEngine(t, SuperCode(), repo, "@orient=claude-sonnet-4-6")
	runDir := func(r wf.RunID) string { return filepath.Join(stateDir, "runs", string(r)) }
	runID, err := x.Run(SuperCode(), map[string]string{
		"slug":              "research-demo",
		"base":              "main",
		"repo":              ".",
		"goal":              "Add --quiet flag.",
		"design-mode":       "autonomous",
		OrientParam:         string(DepthStandard),
		DesignRoastParam:    string(DepthStandard),
		DesignResearchParam: "on",
		ResearchCapParam:    "2",
		SpikeCapParam:       "0",
		SuiteParam:          "true",
	}, Options{Autonomous: true})
	if err != nil {
		t.Fatalf("start run with @orient model-map: %v", err)
	}
	r := &researchRun{
		t: t, repo: repo, x: x, run: runID, records: filepath.Join(runDir(runID), "records"),
		visits: map[string]int{}, handed: dispatches{}, prompts: map[string][]string{}, inputs: map[string][]map[string]string{},
		handlers: map[string]func(in wf.Instruction) (json.RawMessage, bool){},
	}

	var scopeModel, scoutModel string
	var spikeRefused bool
	r.handlers["OrientScope"] = func(in wf.Instruction) (json.RawMessage, bool) {
		scopeModel = in.Dispatch.Model
		if in.Inputs["ITEM_CAP"] != "2" || in.Inputs["SPIKE_CAP"] != "0" {
			t.Errorf("OrientScope inputs ITEM_CAP=%q SPIKE_CAP=%q, want 2 and 0", in.Inputs["ITEM_CAP"], in.Inputs["SPIKE_CAP"])
		}
		if r.visits["OrientScope"] == 1 {
			// Attempt 1: submit a spike thread under spike-cap=0; engine check must refuse and advance to attempt 2.
			badOut, _ := json.Marshal(OrientScopeOut{
				SourcesSurveyed: []SourceSurveyEntry{{Source: "cli docs", Used: true, Reason: "Checked docs."}},
				Threads:         []ResearchItem{spikeItem("R1")},
				Rationale:       "Attempt spike under spike-cap=0.",
			})
			sub, subErr := r.x.Submit(r.run, wf.Submission{Token: in.Token, Output: badOut})
			if subErr == nil && len(sub.Refusal) > 0 && strings.Contains(strings.Join(sub.Refusal, " "), "cap is 0") {
				spikeRefused = true
			} else {
				t.Errorf("expected spike-cap=0 refusal on attempt 1, got err=%v refusal=%v", subErr, sub.Refusal)
			}
			return nil, false
		}
		// Attempt 2: submit 1 valid non-spike item within research-cap=2.
		goodOut, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "cli docs", Used: true, Reason: "Checked docs."}},
			Threads:         []ResearchItem{exampleResearchItem()},
			Rationale:       "Verify CLI docs within cap.",
		})
		return goodOut, true
	}
	r.handlers["OrientScoutWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		scoutModel = in.Dispatch.Model
		out, _ := json.Marshal(exampleResearchFinding())
		return out, true
	}
	r.handlers["RoastScoutRun"] = roastSpikeScout
	r.handlers["RoastSeatJudge"] = seatWithResearch(t)

	requireSuccess(t, r.drive())

	if !spikeRefused {
		t.Error("expected OrientScope check to refuse spike thread when spike-cap=0")
	}
	if scopeModel != "claude-sonnet-4-6" || scoutModel != "claude-sonnet-4-6" {
		t.Errorf("@orient model-map resolved OrientScope=%q OrientScoutWorker=%q, want claude-sonnet-4-6", scopeModel, scoutModel)
	}
	if strings.Contains(strings.Join(r.prompts["RoastSeatJudge"], "\n"), "This seat has a counter-spike budget for this finding.") {
		t.Error("DesignRoast judge seat received counter-spike budget despite spike-cap=0")
	}
}

func TestOrientWave1SeedsInitialLedgerAndBindsPathOnForkedScout(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "off", map[string]string{
		OrientParam:      string(DepthStandard),
		DesignRoastParam: string(DepthOff),
	})

	r.handlers["OrientScope"] = func(in wf.Instruction) (json.RawMessage, bool) {
		direct := ResearchFinding{
			ID: "R1", Kind: ResearchSourceDiscovery, Status: ResearchVerified,
			Question:           "Which internal auth catalog service exists?",
			Conclusion:         "auth-gateway v2 is registered in org-catalog.",
			DesignImplications: []string{"Reuse auth-gateway v2."},
			Citations:          []ResearchCitation{{Source: "mcp://org-catalog/auth", Quote: "auth-gateway v2 active"}},
		}
		out, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{
				{Source: "org-catalog MCP", Used: true, Reason: "Found auth-gateway v2."},
				{Source: "jira MCP", Used: false, Reason: "Ticket search unnecessary for protocol check."},
			},
			DirectFindings: []ResearchFinding{direct},
			Threads: []ResearchItem{{
				ID: "R1", Kind: ResearchDocsVerify, Trigger: TriggerExternalContract,
				Question: "Verify auth-gateway v2 gRPC timeout header", CheapestCheck: "Read auth-gateway proto", KillCriteria: "No deadline propagation",
			}},
			Rationale: "Verify gRPC deadline header in Wave 1.",
		})
		return out, true
	}

	var wave1LedgerPath, wave1LedgerContent string
	r.handlers["OrientScoutWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		wave1LedgerPath = in.Inputs["ORIENT_LEDGER_PATH"]
		if wave1LedgerPath != "" {
			if raw, err := os.ReadFile(absIn(r.repo, wave1LedgerPath)); err == nil {
				wave1LedgerContent = string(raw)
			} else {
				t.Errorf("reading ORIENT_LEDGER_PATH %q during Wave 1 scout: %v", wave1LedgerPath, err)
			}
		}
		f := exampleResearchFinding()
		f.ID = in.Inputs["ITEM_ID"]
		out, _ := json.Marshal(f)
		return out, true
	}

	requireSuccess(t, r.drive())

	if wave1LedgerPath == "" {
		t.Fatal("Wave 1 orient-scout-forked did not receive ORIENT_LEDGER_PATH input")
	}
	for _, want := range []string{
		"Completed waves: 0 / 1",
		"**org-catalog MCP** (used): Found auth-gateway v2.",
		"**jira MCP** (skipped): Ticket search unnecessary for protocol check.",
		"### [R1] source-discovery — verified",
		"auth-gateway v2 is registered in org-catalog.",
	} {
		if !strings.Contains(wave1LedgerContent, want) {
			t.Errorf("Wave 1 initial orient/ledger.md missing %q:\n%s", want, wave1LedgerContent)
		}
	}
}

func TestOrientFastPathRewritesRenumberedDirectFindingCitations(t *testing.T) {
	t.Parallel()

	f1 := ResearchFinding{
		ID: "R3", Kind: ResearchSourceDiscovery, Status: ResearchVerified,
		Question: "Check shared retry helper", Conclusion: "pkg/retry provides jittered backoff.",
		DesignImplications: []string{"Reuse pkg/retry."},
		Citations:          []ResearchCitation{{Source: "pkg/retry/retry.go:12", Quote: "func Backoff()"}},
	}
	f2 := ResearchFinding{
		ID: "R5", Kind: ResearchDocsVerify, Status: ResearchVerified,
		Question: "Check ADR-30 timeout policy", Conclusion: "ADR-30 mandates 5s client timeout.",
		DesignImplications: []string{"Cap timeout at 5s."},
		Citations:          []ResearchCitation{{Source: "docs/adr-30.md:8", Quote: "max timeout 5s"}},
	}
	scopeOut := OrientScopeOut{
		SourcesSurveyed: []SourceSurveyEntry{{Source: "repo docs", Used: true, Reason: "Read ADRs and pkg/retry."}},
		DirectFindings:  []ResearchFinding{f1, f2},
		Threads:         []ResearchItem{},
		QuickSummary: &OrientationSummary{
			Summary:           "Reuse pkg/retry [R3] and enforce the 5s timeout from ADR-30 [R5] (leave unrelated [R30] and [RFC-19] untouched).",
			SourcesSurveyed:   []SourceSurveyEntry{{Source: "repo docs", Used: true, Reason: "Read ADRs."}},
			ReusableParts:     []string{"pkg/retry jittered backoff [R3]", "combined guidance [R3, R5]"},
			PriorDesigns:      []string{"ADR-30 client timeout budget [R5]"},
			DesignCorrections: []string{"Do not invent custom backoff [R3] or exceed 5s [R5]."},
			OpenGaps:          []string{"Metrics sink for [R5] timeout alerts is out of scope."},
			StopReason:        "scope-settled",
		},
		Rationale: "Settled in OrientScope.",
	}

	d := buildCompiledOrientDossier(scopeOut, 0, OrientState{}, false, OrientSynthesizeOut{})
	if len(d.Items) != 2 || d.Items[0].ID != "R1" || d.Items[1].ID != "R2" {
		t.Fatalf("compiled items = %+v, want R1 and R2", d.Items)
	}
	o := d.Orientation
	if o == nil {
		t.Fatal("compiled OrientationSummary is nil")
	}
	if want := "Reuse pkg/retry [R1] and enforce the 5s timeout from ADR-30 [R2] (leave unrelated [R30] and [RFC-19] untouched)."; o.Summary != want {
		t.Errorf("Summary = %q, want %q", o.Summary, want)
	}
	if !slices.Equal(o.ReusableParts, []string{"pkg/retry jittered backoff [R1]", "combined guidance [R1, R2]"}) {
		t.Errorf("ReusableParts = %v", o.ReusableParts)
	}
	if !slices.Equal(o.PriorDesigns, []string{"ADR-30 client timeout budget [R2]"}) {
		t.Errorf("PriorDesigns = %v", o.PriorDesigns)
	}
	if !slices.Equal(o.DesignCorrections, []string{"Do not invent custom backoff [R1] or exceed 5s [R2]."}) {
		t.Errorf("DesignCorrections = %v", o.DesignCorrections)
	}
	if !slices.Equal(o.OpenGaps, []string{"Metrics sink for [R2] timeout alerts is out of scope."}) {
		t.Errorf("OpenGaps = %v", o.OpenGaps)
	}

	// Also verify single-pass chain safety (R2 -> R1, R3 -> R2 must not double-rewrite R3 -> R2 -> R1).
	c1, c2 := f1, f2
	c1.ID, c2.ID = "R2", "R3"
	chainScope := scopeOut
	chainScope.DirectFindings = []ResearchFinding{c1, c2}
	chainScope.QuickSummary = &OrientationSummary{
		Summary:         "First [R2], second [R3], both [R2, R3].",
		SourcesSurveyed: scopeOut.SourcesSurveyed,
		StopReason:      "scope-settled",
	}
	cd := buildCompiledOrientDossier(chainScope, 0, OrientState{}, false, OrientSynthesizeOut{})
	if want := "First [R1], second [R2], both [R1, R2]."; cd.Orientation.Summary != want {
		t.Errorf("chain rewrite Summary = %q, want %q", cd.Orientation.Summary, want)
	}
}

// Every wave a research-cap run may request must fit OrientGraph: over its node
// bound the engine refuses the whole graph and orientation compiles degraded.
func TestOrientWaveRunsEveryThreadAtMaxResearchCap(t *testing.T) {
	t.Parallel()
	r := newResearchRun(t, "off", map[string]string{
		OrientParam:      string(DepthDeep),
		DesignRoastParam: string(DepthOff),
		ResearchCapParam: strconv.Itoa(maxResearchCap),
	})
	fullWave := func() []ResearchItem {
		items := make([]ResearchItem, maxResearchCap)
		for i := range items {
			items[i] = exampleResearchItem()
			items[i].ID = "R" + strconv.Itoa(i+1)
		}
		return items
	}
	r.handlers["OrientScope"] = func(wf.Instruction) (json.RawMessage, bool) {
		out, _ := json.Marshal(OrientScopeOut{
			SourcesSurveyed: []SourceSurveyEntry{{Source: "cli docs", Used: true, Reason: "Checked docs."}},
			Threads:         fullWave(),
			Rationale:       "Every thread is load-bearing.",
		})
		return out, true
	}
	ran := map[string]int{}
	r.handlers["OrientScoutWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		ran[in.Inputs["ITEM_ID"]]++
		f := exampleResearchFinding()
		f.ID = in.Inputs["ITEM_ID"]
		out, _ := json.Marshal(f)
		return out, true
	}
	r.handlers["OrientSynthesize"] = func(wf.Instruction) (json.RawMessage, bool) {
		o := OrientSynthesizeOut{Action: "done", Summary: exampleOrientationSummary("saturated")}
		if r.visits["OrientSynthesize"] == 1 {
			o = OrientSynthesizeOut{Action: "continue", Threads: fullWave(), GapRationale: "Second full wave."}
		}
		out, _ := json.Marshal(o)
		return out, true
	}

	requireSuccess(t, r.drive())

	const want = 2 * maxResearchCap
	for i := 1; i <= want; i++ {
		if id := "R" + strconv.Itoa(i); ran[id] != 1 {
			t.Errorf("thread %s ran %d times, want 1", id, ran[id])
		}
	}
	d := r.readDossier()
	if d.Orientation == nil || d.Orientation.StopReason != "saturated" || d.Orientation.WavesCompleted != 2 {
		t.Fatalf("orientation = %+v, want 2 completed waves and stopReason saturated", d.Orientation)
	}
	if len(d.Items) != want {
		t.Errorf("dossier has %d findings, want %d", len(d.Items), want)
	}
}
