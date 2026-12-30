package superauto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super/form"
	"github.com/alepar/super/wf"
)

const (
	elevatedTestSpec   = "docs/super-code/specs/research-demo/research-demo-design-elevated.md"
	elevatedTestDetail = "R2: Design elevation: --quiet still prints one closing line, a single dot per file."
)

// elevateBasePlan is what Design returns in these tests: one requirement, one task.
func elevateBasePlan(t *testing.T) DesignPlan {
	t.Helper()
	sp := form.MustParse[form.RepoPath](researchSpecRel)
	return DesignPlan{
		SpecPath:             &sp,
		Summary:              "authored",
		RequirementChecklist: []RequirementItem{{ID: "R1", Text: "--quiet suppresses banners"}},
		Tasks:                []TaskSpec{trimTaskSpec(t, "T1", "Add quiet flag", "Implement --quiet", "app.txt")},
	}
}

// elevatedPlan is that plan after the elevate-design step.
func elevatedPlan(t *testing.T) DesignPlan {
	t.Helper()
	p := elevateBasePlan(t)
	sp := form.MustParse[form.RepoPath](elevatedTestSpec)
	id, text, _ := strings.Cut(elevatedTestDetail, ": ")
	p.SpecPath, p.Summary = &sp, "with design elevations"
	p.RequirementChecklist = append(p.RequirementChecklist, RequirementItem{ID: id, Text: text})
	p.Tasks[0].Goal += " and the closing line"
	return p
}

func sampleElevateProposal(lens string) ElevateProposal {
	return ElevateProposal{
		Name:          "Closing dot (" + lens + ")",
		UserSees:      "With --quiet, one closing line of dots confirms how many files ran.",
		WhyProduct:    "Preserves quiet scripting while proving the batch ran.",
		Specification: "On exit 0 under --quiet, print a single line with one '.' per processed file to stderr.",
		BuildCost:     "Fits inside T1.",
	}
}

func lensFromInstruction(t *testing.T, in wf.Instruction) string {
	t.Helper()
	for _, lens := range elevateDesignLenses {
		if strings.Contains(in.Child, "["+lens+"]") || strings.Contains(in.Name, "["+lens+"]") {
			return lens
		}
	}
	t.Fatalf("could not identify lens from instruction child=%q name=%q", in.Child, in.Name)
	return ""
}

// readLensSections extracts {{#section lens-...}} bodies directly from
// skills/super-code/elevate-design-lenses.tmpl.md so tests assert zero drift
// between the shared partials and rendered prompts.
func readLensSections(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(skillsRootDir(t), "super-code", "elevate-design-lenses.tmpl.md"))
	if err != nil {
		t.Fatalf("read elevate-design-lenses.tmpl.md: %v", err)
	}
	sections := map[string]string{}
	text := string(raw)
	for _, lens := range elevateDesignLenses {
		tag := "{{#section lens-" + lens + "}}\n"
		_, after, ok := strings.Cut(text, tag)
		if !ok {
			t.Fatalf("missing %s in elevate-design-lenses.tmpl.md", tag)
		}
		body, _, ok := strings.Cut(after, "\n{{/section}}")
		if !ok {
			t.Fatalf("unclosed %s in elevate-design-lenses.tmpl.md", tag)
		}
		trimmed := strings.TrimSpace(body)
		if trimmed == "" {
			t.Fatalf("empty %s in elevate-design-lenses.tmpl.md", tag)
		}
		sections[lens] = trimmed
	}
	return sections
}

func newElevateRun(t *testing.T, params map[string]string) *researchRun {
	t.Helper()
	r := newResearchRun(t, "off", params)
	r.handlers["Design"] = func(wf.Instruction) (json.RawMessage, bool) {
		commitInWorktree(t, r.worktree(), researchSpecRel, "# Spec\n", "add spec")
		return mustJSON(t, elevateBasePlan(t)), true
	}
	r.handlers["TaskWorker"] = func(in wf.Instruction) (json.RawMessage, bool) {
		sha := commitInWorktree(t, filepath.Join(r.repo, strings.TrimSpace(in.Inputs["WORKTREE"])), "app.txt", "ok\n", "task")
		return mustJSON(t, TaskWorkerOutput{Head: sha, TestsPassed: true, Summary: "done"}), true
	}
	r.handlers["ProductCritique"] = func(wf.Instruction) (json.RawMessage, bool) {
		return mustJSON(t, ProductCritiqueOutput{Verdict: "pass", Summary: "Ran the CLI with --quiet and read its output.", Defects: []ProductDefect{}}), true
	}
	return r
}

func (r *researchRun) acceptElevateStandard() {
	r.handlers["ElevateLensRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
		lens := lensFromInstruction(r.t, in)
		return mustJSON(r.t, ElevateProposalResult{
			Proposals: []ElevateProposal{sampleElevateProposal(lens)},
		}), true
	}
	r.handlers["ElevateDesignApply"] = func(wf.Instruction) (json.RawMessage, bool) {
		commitInWorktree(r.t, r.worktree(), elevatedTestSpec, "# Spec\n\n## Closing line\n", "add design elevations")
		plan := elevatedPlan(r.t)
		return mustJSON(r.t, ElevateDesignResult{Plan: &plan}), true
	}
}

func (r *researchRun) acceptElevateQuick() {
	r.handlers["ElevateDesignQuick"] = func(wf.Instruction) (json.RawMessage, bool) {
		commitInWorktree(r.t, r.worktree(), elevatedTestSpec, "# Spec\n\n## Closing line\n", "add design elevations (quick)")
		plan := elevatedPlan(r.t)
		return mustJSON(r.t, ElevateDesignResult{Plan: &plan}), true
	}
}

func TestElevateDesignParam(t *testing.T) {
	t.Parallel()

	valid := map[string]ElevateDesignConfig{
		"":         {Depth: DepthOff, Enabled: false, Quick: false},
		"off":      {Depth: DepthOff, Enabled: false, Quick: false},
		" off ":    {Depth: DepthOff, Enabled: false, Quick: false},
		"quick":    {Depth: DepthQuick, Enabled: true, Quick: true},
		"standard": {Depth: DepthStandard, Enabled: true, Quick: false},
		"on":       {Depth: DepthStandard, Enabled: true, Quick: false},
		" on ":     {Depth: DepthStandard, Enabled: true, Quick: false},
		"deep":     {Depth: DepthDeep, Enabled: true, Quick: false},
	}
	for raw, want := range valid {
		got, err := ParseElevateDesign(raw)
		if err != nil || got != want {
			t.Errorf("ParseElevateDesign(%q) = %+v, %v; want %+v, nil", raw, got, err, want)
		}
	}
	for _, bad := range []string{"yes", "true", "1", "turbo"} {
		if _, err := ParseElevateDesign(bad); err == nil {
			t.Errorf("ParseElevateDesign(%q) succeeded, want error", bad)
		}
		ref := elevateDesignPreflight().Run(wf.PreflightContext{Params: map[string]string{ElevateDesignParam: bad}})
		if ref == nil || !strings.Contains(ref.Remedy, "elevate-design=off|on|quick|standard|deep") {
			t.Errorf("preflight(%q) = %+v, want refusal with remedy", bad, ref)
		}
	}

	type combo struct {
		param, depth string
		want         ElevateDesignConfig
	}
	combos := []combo{
		// Unset or off stays off regardless of depth (never auto-enabled by depth=deep).
		{"", "", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
		{"", "quick", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
		{"", "standard", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
		{"", "deep", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
		{"off", "", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
		{"off", "quick", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
		{"off", "standard", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
		{"off", "deep", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
		// "on" follows --param depth (standard when unset).
		{"on", "", ElevateDesignConfig{Depth: DepthStandard, Enabled: true, Quick: false}},
		{"on", "quick", ElevateDesignConfig{Depth: DepthQuick, Enabled: true, Quick: true}},
		{"on", "standard", ElevateDesignConfig{Depth: DepthStandard, Enabled: true, Quick: false}},
		{"on", "deep", ElevateDesignConfig{Depth: DepthDeep, Enabled: true, Quick: false}},
		// Explicit quick always runs quick mode regardless of depth.
		{"quick", "", ElevateDesignConfig{Depth: DepthQuick, Enabled: true, Quick: true}},
		{"quick", "quick", ElevateDesignConfig{Depth: DepthQuick, Enabled: true, Quick: true}},
		{"quick", "standard", ElevateDesignConfig{Depth: DepthQuick, Enabled: true, Quick: true}},
		{"quick", "deep", ElevateDesignConfig{Depth: DepthQuick, Enabled: true, Quick: true}},
		// Explicit standard/deep always runs 3-session top-model mode regardless of depth.
		{"standard", "", ElevateDesignConfig{Depth: DepthStandard, Enabled: true, Quick: false}},
		{"standard", "quick", ElevateDesignConfig{Depth: DepthStandard, Enabled: true, Quick: false}},
		{"standard", "standard", ElevateDesignConfig{Depth: DepthStandard, Enabled: true, Quick: false}},
		{"standard", "deep", ElevateDesignConfig{Depth: DepthStandard, Enabled: true, Quick: false}},
		{"deep", "", ElevateDesignConfig{Depth: DepthDeep, Enabled: true, Quick: false}},
		{"deep", "quick", ElevateDesignConfig{Depth: DepthDeep, Enabled: true, Quick: false}},
		{"deep", "standard", ElevateDesignConfig{Depth: DepthDeep, Enabled: true, Quick: false}},
		{"deep", "deep", ElevateDesignConfig{Depth: DepthDeep, Enabled: true, Quick: false}},
		// Malformed fallback (adopted run) defaults to off.
		{"bogus", "deep", ElevateDesignConfig{Depth: DepthOff, Enabled: false}},
	}
	for _, tc := range combos {
		if got := resolveElevateDesign(tc.param, tc.depth); got != tc.want {
			t.Errorf("resolveElevateDesign(%q, %q) = %+v, want %+v", tc.param, tc.depth, got, tc.want)
		}
	}

	reg := registration(t, EntrySuperCode)
	i := slices.IndexFunc(reg.Params, func(p wf.ParamSpec) bool { return p.Name == ElevateDesignParam })
	if i < 0 || reg.Params[i].Value != "off" {
		t.Fatalf("supercode does not declare %s with default off", ElevateDesignParam)
	}
	if reg.Params[i].Derive != nil {
		t.Fatalf("supercode %s must not set Derive (must stay opt-in default off when depth=deep)", ElevateDesignParam)
	}
}

// TestElevateDesignOffAddsNothing: with elevate-design=off (and also depth=deep
// without elevate-design), zero elevation states run, DesignTrim keeps its exact
// v0.21.0 tuned wording, and no prompt mentions elevation or signature details.
func TestElevateDesignOffAddsNothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		params map[string]string
	}{
		{"default-off", nil},
		{"depth-deep-alone", map[string]string{
			DepthParam:           string(DepthDeep),
			OrientParam:          string(DepthOff),
			DesignRoastParam:     string(DepthQuick),
			CodeRoastParam:       string(DepthOff),
			SpecOracleParam:      string(DepthOff),
			ProductCritiqueParam: string(DepthOff),
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newElevateRun(t, tc.params)
			requireSuccess(t, r.drive())
			for _, st := range []string{"ElevateLensRun", "ElevateDesignApply", "ElevateDesignQuick"} {
				if r.visits[st] != 0 {
					t.Errorf("%s visits = %d, want 0", st, r.visits[st])
				}
			}
			if r.visits["DesignTrim"] != 1 {
				t.Errorf("DesignTrim visits = %d, want 1", r.visits["DesignTrim"])
			}
			for _, want := range []string{
				"from three sources only:\n   - the original user goal above,\n   - any stated NFRs above, and\n",
				"would still satisfy the goal, stated NFRs, and named repository\n   invariants, remove it",
				"no support in `GOAL` or `NFR`, record",
			} {
				if !strings.Contains(r.prompts["DesignTrim"][0], want) {
					t.Errorf("DesignTrim prompt lacks its v0.21.0 tuned wording %q with elevate-design off", want)
				}
			}
			checkoutRoot := filepath.Dir(skillsRootDir(t))
			for state, prompts := range r.prompts {
				for _, p := range prompts {
					clean := strings.ReplaceAll(p, checkoutRoot, "<repo>")
					low := strings.ToLower(clean)
					if strings.Contains(low, "design elevation") ||
						strings.Contains(low, "elevate-design") ||
						strings.Contains(clean, "DESIGN_ELEVATIONS") ||
						strings.Contains(low, "signature detail") ||
						strings.Contains(clean, "SIGNATURE_DETAILS") {
						t.Errorf("%s prompt mentions design elevation / signature details with elevate-design off", state)
					}
				}
			}
		})
	}
}

// TestElevateDesignStandardDeepFlow: elevate-design=on (with deep design roast)
// runs 3 parallel read-only ElevateLensRun sessions at TierTop + ElevateDesignApply
// at TierStrong, passes proposals from all 3 lenses and exact `Design elevation: `
// tag, and carries elevations through trim, round-1 and round-2 roast, step-back,
// refine, SpecOracle, and ProductCritique. Also verifies explicit standard overrides depth=quick.
func TestElevateDesignStandardDeepFlow(t *testing.T) {
	t.Parallel()
	lensWordings := readLensSections(t)

	r := newElevateRun(t, map[string]string{
		ElevateDesignParam:   "on",
		DepthParam:           string(DepthDeep),
		OrientParam:          string(DepthOff),
		DesignRoastParam:     string(DepthDeep),
		CodeRoastParam:       string(DepthOff),
		ProductCritiqueParam: string(DepthQuick),
	})
	seenLensPrompts := map[string]string{}
	r.handlers["ElevateLensRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
		lens := lensFromInstruction(t, in)
		seenLensPrompts[lens] = in.Prompt
		return mustJSON(t, ElevateProposalResult{
			Proposals: []ElevateProposal{sampleElevateProposal(lens)},
		}), true
	}
	r.handlers["ElevateDesignApply"] = func(wf.Instruction) (json.RawMessage, bool) {
		commitInWorktree(t, r.worktree(), elevatedTestSpec, "# Spec\n\n## Closing line\n", "add design elevations")
		plan := elevatedPlan(t)
		return mustJSON(t, ElevateDesignResult{Plan: &plan}), true
	}
	const simplified = elevateDesignTag + "--quiet prints one closing dot."
	scouted := false
	r.handlers["RoastScoutRun"] = func(wf.Instruction) (json.RawMessage, bool) {
		findings := []RoastScoutFinding{}
		if !scouted {
			scouted = true
			findings = append(findings, RoastScoutFinding{
				Claim: "Closing line stream unspecified", Location: elevatedTestSpec + ":3",
				Paths:    []form.Of[form.RepoPath]{form.MustParse[form.RepoPath](elevatedTestSpec)},
				Category: "completeness", Evidence: "no stream named", Kind: "GAP",
			})
		}
		return mustJSON(t, RoastScoutAnswer{Findings: findings}), true
	}
	r.handlers["RoastSeatJudge"] = func(in wf.Instruction) (json.RawMessage, bool) {
		writeVoteDocs(in)
		return mustJSON(t, RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, Evidence: "confirmed"}), true
	}
	r.handlers["DesignRefine"] = func(wf.Instruction) (json.RawMessage, bool) {
		plan := elevatedPlan(t)
		plan.Summary = "refined"
		plan.RequirementChecklist[1].Text = simplified
		return mustJSON(t, plan), true
	}
	requireSuccess(t, r.drive())

	if r.visits["ElevateLensRun"] != 3 || r.visits["ElevateDesignApply"] != 1 || r.visits["ElevateDesignQuick"] != 0 {
		t.Fatalf("visits ElevateLensRun=%d ElevateDesignApply=%d ElevateDesignQuick=%d, want 3, 1, 0",
			r.visits["ElevateLensRun"], r.visits["ElevateDesignApply"], r.visits["ElevateDesignQuick"])
	}
	for i, disp := range r.handed["ElevateLensRun"] {
		if disp.Tier != wf.TierTop {
			t.Errorf("ElevateLensRun[%d] tier = %q, want %q", i, disp.Tier, wf.TierTop)
		}
		if disp.Writable {
			t.Errorf("ElevateLensRun[%d] must be read-only (Writable=false)", i)
		}
	}
	if disp := r.handed["ElevateDesignApply"][0]; disp.Tier != wf.TierStrong || !disp.Writable {
		t.Errorf("ElevateDesignApply dispatch = %+v, want TierStrong and Writable=true", disp)
	}

	// Each lens session gets its own lens wording and not the other two.
	for _, lens := range elevateDesignLenses {
		p, ok := seenLensPrompts[lens]
		if !ok {
			t.Errorf("missing ElevateLensRun visit for lens %q", lens)
			continue
		}
		if !strings.Contains(p, lensWordings[lens]) {
			t.Errorf("lens %q prompt lacks its partial wording from elevate-design-lenses.tmpl.md", lens)
		}
		for _, other := range elevateDesignLenses {
			if other != lens && strings.Contains(p, lensWordings[other]) {
				t.Errorf("lens %q prompt unexpectedly contains wording of lens %q", lens, other)
			}
		}
	}

	// ElevateDesignApply receives proposals from all 3 lenses and exact `Design elevation: ` tag (no double backticks).
	applyPrompt := r.prompts["ElevateDesignApply"][0]
	for _, want := range []string{
		"### Lens: signature",
		"Closing dot (signature)",
		"### Lens: opportunities",
		"Closing dot (opportunities)",
		"### Lens: first-real-use",
		"Closing dot (first-real-use)",
		"`" + elevateDesignTag + "`",
	} {
		if !strings.Contains(applyPrompt, want) {
			t.Errorf("ElevateDesignApply prompt lacks %q", want)
		}
	}
	if strings.Contains(applyPrompt, "``"+elevateDesignTag) {
		t.Errorf("ElevateDesignApply prompt rendered double backticks around %q", elevateDesignTag)
	}
	if got := r.inputs["ElevateDesignApply"][0]["SPEC_PATH"]; !strings.HasSuffix(got, researchSpecRel) {
		t.Errorf("ElevateDesignApply reads %q, want Design's spec %s", got, researchSpecRel)
	}

	// Elevations survive trim, reach round-1 and round-2 RoastScoutRun, DesignStepBack, DesignRefine, SpecOracle, and ProductCritique.
	_, detail, _ := strings.Cut(elevatedTestDetail, ": ")
	for _, state := range []string{"DesignTrim", "RoastScoutRun", "DesignStepBack", "DesignRefine"} {
		if len(r.prompts[state]) == 0 {
			t.Errorf("%s did not run", state)
			continue
		}
		if !strings.Contains(r.prompts[state][0], detail) {
			t.Errorf("%s prompt does not carry the design elevation", state)
		}
		if p := strings.Join(r.prompts[state], "\n"); !strings.Contains(p, "The user asked for these by turning on elevate-design") &&
			!strings.Contains(p, "The user also asked for these design elevations") {
			t.Errorf("%s prompt does not say the user asked for the elevations", state)
		}
	}
	if p := r.prompts["DesignTrim"][0]; !strings.Contains(p, "   - the design elevations above,") ||
		!strings.Contains(p, "A design elevation counts as a goal sentence here.") {
		t.Error("DesignTrim's steps do not count design elevations as a requirement source")
	}
	if p := r.prompts["DesignStepBack"][0]; !strings.Contains(p, "advise\ndropping one only when it conflicts with the goal or a stated NFR (never emit\n`requirementConflict` over a design elevation)") {
		t.Errorf("DesignStepBack prompt lacks conflict-drop guidance:\n%s", p)
	}
	if p := r.prompts["DesignRefine"][0]; !strings.Contains(p, "or when it conflicts with the goal or a\nstated NFR (never emit `requirementConflict` over a design elevation — drop the conflicting\nelevation and explain why in `summary`)") {
		t.Errorf("DesignRefine prompt lacks conflict-drop guidance:\n%s", p)
	}
	if got := r.inputs["DesignTrim"][0]["SPEC_PATH"]; !strings.HasSuffix(got, elevatedTestSpec) {
		t.Errorf("DesignTrim reviews %q, want the elevated spec %s", got, elevatedTestSpec)
	}

	// Round-2 scout sees only the refined wording.
	scouts := r.prompts["RoastScoutRun"]
	if last := scouts[len(scouts)-1]; !strings.Contains(last, simplified) || strings.Contains(last, detail) {
		t.Errorf("round-2 scout: new wording=%v, old wording=%v; want only the new", strings.Contains(last, simplified), strings.Contains(last, detail))
	}
	if got := r.inputs["SpecOracle"][0]["REQUIREMENT_CHECKLIST"]; !strings.Contains(got, simplified) {
		t.Errorf("SpecOracle checklist lacks the refined elevation:\n%s", got)
	}
	if low := strings.ToLower(strings.ReplaceAll(r.prompts["Design"][0], filepath.Dir(skillsRootDir(t)), "<repo>")); strings.Contains(low, "design elevation") || strings.Contains(low, "elevate-design") {
		t.Error("Design authoring prompt mentions design elevations")
	}

	// Explicit elevate-design=standard overrides depth=quick, runs the 3-lens flow, and delivers to ProductCritique.
	rOverride := newElevateRun(t, map[string]string{
		ElevateDesignParam:   "standard",
		DepthParam:           string(DepthQuick),
		DesignRoastParam:     string(DepthOff),
		CodeRoastParam:       string(DepthOff),
		SpecOracleParam:      string(DepthOff),
		ProductCritiqueParam: string(DepthQuick),
	})
	rOverride.acceptElevateStandard()
	endOverride := rOverride.drive()
	if endOverride.State != "Done" {
		t.Fatalf("rOverride ended in %s: %s", endOverride.State, endOverride.Cause)
	}
	if rOverride.visits["ElevateLensRun"] != 3 || rOverride.visits["ElevateDesignApply"] != 1 || rOverride.visits["ElevateDesignQuick"] != 0 {
		t.Errorf("explicit standard with depth=quick: Lens=%d Apply=%d Quick=%d, want 3, 1, 0",
			rOverride.visits["ElevateLensRun"], rOverride.visits["ElevateDesignApply"], rOverride.visits["ElevateDesignQuick"])
	}
	if got := rOverride.inputs["ProductCritique"][0]["REQUIREMENT_CHECKLIST"]; !strings.Contains(got, elevatedTestDetail) {
		t.Errorf("ProductCritique checklist lacks the elevation:\n%s", got)
	}
}

// TestElevateDesignQuickFlow: elevate-design=quick (even with depth=deep) AND
// elevate-design=on with depth=quick both run ONLY ElevateDesignQuick at TierStrong,
// and its single prompt contains all three lens wordings from elevate-design-lenses.tmpl.md.
func TestElevateDesignQuickFlow(t *testing.T) {
	t.Parallel()
	lensWordings := readLensSections(t)

	cases := []struct {
		name   string
		params map[string]string
	}{
		{"explicit-quick-overrides-deep", map[string]string{
			ElevateDesignParam:   "quick",
			DepthParam:           string(DepthDeep),
			OrientParam:          string(DepthOff),
			DesignRoastParam:     string(DepthOff),
			CodeRoastParam:       string(DepthOff),
			ProductCritiqueParam: string(DepthOff),
		}},
		{"on-follows-depth-quick", map[string]string{
			ElevateDesignParam:   "on",
			DepthParam:           string(DepthQuick),
			DesignRoastParam:     string(DepthOff),
			CodeRoastParam:       string(DepthOff),
			ProductCritiqueParam: string(DepthOff),
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newElevateRun(t, tc.params)
			r.acceptElevateQuick()
			requireSuccess(t, r.drive())

			if r.visits["ElevateDesignQuick"] != 1 || r.visits["ElevateLensRun"] != 0 || r.visits["ElevateDesignApply"] != 0 {
				t.Fatalf("visits Quick=%d Lens=%d Apply=%d, want 1, 0, 0",
					r.visits["ElevateDesignQuick"], r.visits["ElevateLensRun"], r.visits["ElevateDesignApply"])
			}
			if disp := r.handed["ElevateDesignQuick"][0]; disp.Tier != wf.TierStrong || !disp.Writable {
				t.Errorf("ElevateDesignQuick dispatch = %+v, want TierStrong and Writable=true", disp)
			}
			quickPrompt := r.prompts["ElevateDesignQuick"][0]
			for _, lens := range elevateDesignLenses {
				if !strings.Contains(quickPrompt, lensWordings[lens]) {
					t.Errorf("ElevateDesignQuick prompt lacks %q partial wording from elevate-design-lenses.tmpl.md", lens)
				}
			}
			if !strings.Contains(quickPrompt, "`"+elevateDesignTag+"`") {
				t.Errorf("ElevateDesignQuick prompt lacks exact inline tag `%s`", elevateDesignTag)
			}
			if strings.Contains(quickPrompt, "``"+elevateDesignTag) {
				t.Errorf("ElevateDesignQuick prompt rendered double backticks around %q", elevateDesignTag)
			}
			if got := r.inputs["DesignTrim"][0]["SPEC_PATH"]; !strings.HasSuffix(got, elevatedTestSpec) {
				t.Errorf("DesignTrim reviews %q, want %s", got, elevatedTestSpec)
			}
		})
	}
}

func TestKeptElevatedDesign(t *testing.T) {
	t.Parallel()
	design, authored, plan := elevateBasePlan(t), elevatedPlan(t), elevatedPlan(t)
	authored.RequirementChecklist = append(authored.RequirementChecklist,
		RequirementItem{ID: "R3", Text: elevateDesignTag + "dropped later"},
		RequirementItem{ID: "R4", Text: elevateDesignTag + "dropped and id reused"},
	)
	plan.RequirementChecklist[1].Text = elevateDesignTag + "reworded"
	plan.RequirementChecklist = append(plan.RequirementChecklist,
		RequirementItem{ID: "R4", Text: "Exit 2 on invalid flag"},
		RequirementItem{ID: "R5", Text: "added by refine"},
	)
	if got, want := keptElevatedDesign(design, authored, plan), "R2: "+elevateDesignTag+"reworded"; got != want {
		t.Errorf("keptElevatedDesign = %q, want %q", got, want)
	}
	dropped := droppedRequirements(design, authored, plan.RequirementChecklist)
	wantDropped := []RequirementItem{
		{ID: "R3", Text: elevateDesignTag + "dropped later"},
		{ID: "R4", Text: elevateDesignTag + "dropped and id reused"},
	}
	if !slices.Equal(dropped, wantDropped) {
		t.Errorf("droppedRequirements = %+v, want %+v", dropped, wantDropped)
	}
	if got := keptElevatedDesign(design, design, design); got != "" {
		t.Errorf("step off: got %q, want nothing", got)
	}
}

func TestElevateDesignReusedDroppedIDRecordedInAssess(t *testing.T) {
	t.Parallel()
	r := newElevateRun(t, map[string]string{
		ElevateDesignParam:   "quick",
		DesignRoastParam:     string(DepthDeep),
		CodeRoastParam:       string(DepthOff),
		SpecOracleParam:      string(DepthOff),
		ProductCritiqueParam: string(DepthQuick),
	})
	r.acceptElevateQuick()
	scouted := false
	r.handlers["RoastScoutRun"] = func(wf.Instruction) (json.RawMessage, bool) {
		findings := []RoastScoutFinding{}
		if !scouted {
			scouted = true
			findings = append(findings, RoastScoutFinding{
				Claim: "Closing line conflicts with strict zero-output NFR", Location: elevatedTestSpec + ":3",
				Paths:    []form.Of[form.RepoPath]{form.MustParse[form.RepoPath](elevatedTestSpec)},
				Category: "completeness", Evidence: "conflicts with NFR", Kind: "ISSUE",
			})
		}
		return mustJSON(t, RoastScoutAnswer{Findings: findings}), true
	}
	r.handlers["RoastSeatJudge"] = func(in wf.Instruction) (json.RawMessage, bool) {
		writeVoteDocs(in)
		return mustJSON(t, RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, Evidence: "confirmed"}), true
	}
	r.handlers["DesignRefine"] = func(wf.Instruction) (json.RawMessage, bool) {
		plan := elevatedPlan(t)
		plan.Summary = "dropped conflicting R2 elevation and reused R2 for exit code"
		// Reuse R2 for a non-elevation requirement!
		plan.RequirementChecklist[1] = RequirementItem{ID: "R2", Text: "Exit 2 on invalid flag"}
		return mustJSON(t, plan), true
	}
	end := r.drive()
	if end.State != "Done" {
		t.Fatalf("ended in %s: %s", end.State, end.Cause)
	}
	// Round-2 scout must not treat the reused R2 as a user-requested design elevation.
	scouts := r.prompts["RoastScoutRun"]
	if last := scouts[len(scouts)-1]; strings.Contains(last, "The user also asked for these design elevations") {
		t.Errorf("round-2 scout still lists reused R2 as a design elevation:\n%s", last)
	}
	stateDir := filepath.Dir(filepath.Dir(filepath.Dir(r.records)))
	facts, assess, report := readWave1Assessment(t, stateDir, r.run)
	if !assess.Ready {
		t.Errorf("not ready: %v", assess.Reasons)
	}
	if len(facts.DroppedRequirements) != 1 || facts.DroppedRequirements[0].ID != "R2" || !strings.HasPrefix(facts.DroppedRequirements[0].Text, elevateDesignTag) {
		t.Errorf("DroppedRequirements = %+v, want original R2 elevation", facts.DroppedRequirements)
	}
	if !strings.Contains(report, "### Dropped during design trim/refinement") || !strings.Contains(report, elevatedTestDetail) {
		t.Errorf("report lacks dropped original R2 elevation:\n%s", report)
	}
}

func TestElevateProposalCheckRefusals(t *testing.T) {
	t.Parallel()
	valid := sampleElevateProposal("signature")
	withField := func(edit func(*ElevateProposal)) ElevateProposalResult {
		p := valid
		edit(&p)
		return ElevateProposalResult{Proposals: []ElevateProposal{p}}
	}
	cases := []struct {
		name string
		out  ElevateProposalResult
		want string
	}{
		{"neither", ElevateProposalResult{}, "set proposals, or noneReason"},
		{"both", ElevateProposalResult{Proposals: []ElevateProposal{valid}, NoneReason: "nothing fits"}, "not both"},
		{"too-many", ElevateProposalResult{Proposals: []ElevateProposal{valid, valid, valid, valid}}, "proposals has 4 item(s); want 1 to 3"},
		{"blank-name", withField(func(p *ElevateProposal) { p.Name = " " }), "name is required"},
		{"blank-userSees", withField(func(p *ElevateProposal) { p.UserSees = "" }), "userSees is required"},
		{"blank-whyProduct", withField(func(p *ElevateProposal) { p.WhyProduct = "" }), "whyProduct is required"},
		{"blank-specification", withField(func(p *ElevateProposal) { p.Specification = "" }), "specification is required"},
		{"blank-buildCost", withField(func(p *ElevateProposal) { p.BuildCost = "" }), "buildCost is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newElevateRun(t, map[string]string{ElevateDesignParam: "standard", DesignRoastParam: string(DepthOff)})
			r.handlers["ElevateLensRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
				lens := lensFromInstruction(t, in)
				if lens == elevateLensSignature {
					sub, err := r.x.Submit(r.run, wf.Submission{Token: in.Token, Output: mustJSON(t, tc.out)})
					if err != nil || !strings.Contains(strings.Join(sub.Refusal, " "), tc.want) {
						t.Errorf("err=%v refusal=%v, want %q", err, sub.Refusal, tc.want)
					}
					return nil, false
				}
				return mustJSON(t, ElevateProposalResult{NoneReason: "none"}), true
			}
			requireSuccess(t, r.drive())
			if r.visits["ElevateDesignApply"] != 0 {
				t.Errorf("ElevateDesignApply visits = %d, want 0 when no lens succeeded with proposals", r.visits["ElevateDesignApply"])
			}
		})
	}
}

func TestElevateDesignCheckRefusals(t *testing.T) {
	t.Parallel()
	edit := func(f func(*DesignPlan)) ElevateDesignResult {
		p := elevatedPlan(t)
		f(&p)
		return ElevateDesignResult{Plan: &p}
	}
	both := edit(func(*DesignPlan) {})
	both.NoneReason = "nothing fits"
	conflictPlan := edit(func(p *DesignPlan) {
		p.RequirementConflict = &RequirementConflict{
			Requirements: []ConflictGuarantee{
				{Ref: "R1", Guarantee: "always quiet"},
				{Ref: "R2", Guarantee: "always loud"},
			},
			Condition:             "same invocation",
			SupportedCondition:    "separate flags",
			ExceptionalLimitation: "cannot satisfy both",
			DirectCheck:           "contradiction",
		}
	})
	cases := []struct {
		name string
		out  ElevateDesignResult
		want string
	}{
		{"neither", ElevateDesignResult{}, "set plan, or noneReason"},
		{"both", both, "not both"},
		{"noneReason-after-commit", ElevateDesignResult{NoneReason: "nothing fits"}, "noneReason requires no commits on the branch"},
		{"conflict", conflictPlan, "requirementConflict is not allowed"},
		{"prior-spec", edit(func(p *DesignPlan) { p.SpecPath = elevateBasePlan(t).SpecPath }), "must be the revised spec"},
		{"dropped-requirement", edit(func(p *DesignPlan) { p.RequirementChecklist = p.RequirementChecklist[1:] }), "R1: --quiet suppresses banners"},
		{"dropped-task", edit(func(p *DesignPlan) { p.Tasks[0].ID = "T9" }), `dropped prior task "T1"`},
		{"contract-task", edit(func(p *DesignPlan) { p.ContractTaskID = "T1" }), `contractTaskId "T1" must stay ""`},
		{"no-spec-file", edit(func(*DesignPlan) {}), "missing or empty"},
		{"untagged", edit(func(p *DesignPlan) { p.RequirementChecklist[1].Text = "Prints a closing line" }), "must start with"},
		{"none-added", edit(func(p *DesignPlan) { p.RequirementChecklist = p.RequirementChecklist[:1] }), "adds 0 requirement(s)"},
		{"too-many", edit(func(p *DesignPlan) {
			for _, id := range []string{"R3", "R4", "R5", "R6", "R7", "R8", "R9", "R10", "R11"} {
				p.RequirementChecklist = append(p.RequirementChecklist, RequirementItem{ID: id, Text: elevateDesignTag + id})
			}
		}), "adds 10 requirement(s); want 1 to 9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newElevateRun(t, map[string]string{ElevateDesignParam: "quick", DesignRoastParam: string(DepthOff)})
			r.handlers["ElevateDesignQuick"] = func(in wf.Instruction) (json.RawMessage, bool) {
				if tc.name != "no-spec-file" {
					commitInWorktree(t, r.worktree(), elevatedTestSpec, "# Spec\n", "add design elevations")
				}
				sub, err := r.x.Submit(r.run, wf.Submission{Token: in.Token, Output: mustJSON(t, tc.out)})
				if err != nil || !strings.Contains(strings.Join(sub.Refusal, " "), tc.want) {
					t.Errorf("err=%v refusal=%v, want %q", err, sub.Refusal, tc.want)
				}
				return nil, false
			}
			requireSuccess(t, r.drive())
			if got := r.inputs["DesignTrim"][0]["SPEC_PATH"]; !strings.HasSuffix(got, researchSpecRel) {
				t.Errorf("DesignTrim SPEC_PATH = %q, want the prior spec", got)
			}
			if got := r.inputs["SpecOracle"][0]["REQUIREMENT_CHECKLIST"]; got != "R1: --quiet suppresses banners" {
				t.Errorf("SpecOracle checklist = %q, want the prior plan's", got)
			}
			if _, err := os.Stat(filepath.Join(r.worktree(), elevatedTestSpec)); !os.IsNotExist(err) {
				t.Errorf("elevated spec %s still exists after refusal cleanup (err=%v)", elevatedTestSpec, err)
			}
		})
	}
}

func TestElevateDesignRequirementCapAndFullSkip(t *testing.T) {
	t.Parallel()

	makeBaseWithReqs := func(t *testing.T, n int) DesignPlan {
		t.Helper()
		p := elevateBasePlan(t)
		reqs := make([]RequirementItem, n)
		for i := range n {
			reqs[i] = RequirementItem{ID: "R" + itoa(i+1), Text: "req " + itoa(i+1)}
		}
		p.RequirementChecklist = reqs
		return p
	}

	t.Run("37-of-40-caps-at-3-and-refuses-4", func(t *testing.T) {
		t.Parallel()
		base37 := makeBaseWithReqs(t, 37)

		// Attempt adding 4 elevations -> refused because cap is 3.
		rRefuse := newElevateRun(t, map[string]string{ElevateDesignParam: "quick", DesignRoastParam: string(DepthOff)})
		rRefuse.handlers["Design"] = func(wf.Instruction) (json.RawMessage, bool) {
			commitInWorktree(t, rRefuse.worktree(), researchSpecRel, "# Spec\n", "add spec")
			return mustJSON(t, base37), true
		}
		rRefuse.handlers["ElevateDesignQuick"] = func(in wf.Instruction) (json.RawMessage, bool) {
			if !strings.Contains(in.Prompt, "add 1 to\n`3` requirements") && !strings.Contains(in.Prompt, "add 1 to `3` requirements") {
				t.Errorf("ElevateDesignQuick prompt lacks capped MAX_ELEVATIONS=3:\n%s", in.Prompt)
			}
			commitInWorktree(t, rRefuse.worktree(), elevatedTestSpec, "# Spec\n", "add 4 elevations")
			p := base37
			sp := form.MustParse[form.RepoPath](elevatedTestSpec)
			p.SpecPath = &sp
			for _, id := range []string{"R38", "R39", "R40", "R41"} {
				p.RequirementChecklist = append(p.RequirementChecklist, RequirementItem{ID: id, Text: elevateDesignTag + id})
			}
			sub, err := rRefuse.x.Submit(rRefuse.run, wf.Submission{Token: in.Token, Output: mustJSON(t, ElevateDesignResult{Plan: &p})})
			if err != nil || !strings.Contains(strings.Join(sub.Refusal, " "), "want 1 to 3") {
				t.Errorf("err=%v refusal=%v, want 'want 1 to 3'", err, sub.Refusal)
			}
			return nil, false
		}
		requireSuccess(t, rRefuse.drive())

		// Adding 3 elevations (reaching 40/40) -> accepted.
		rAccept := newElevateRun(t, map[string]string{ElevateDesignParam: "quick", DesignRoastParam: string(DepthOff)})
		rAccept.handlers["Design"] = func(wf.Instruction) (json.RawMessage, bool) {
			commitInWorktree(t, rAccept.worktree(), researchSpecRel, "# Spec\n", "add spec")
			return mustJSON(t, base37), true
		}
		rAccept.handlers["ElevateDesignQuick"] = func(wf.Instruction) (json.RawMessage, bool) {
			commitInWorktree(t, rAccept.worktree(), elevatedTestSpec, "# Spec\n", "add 3 elevations")
			p := base37
			sp := form.MustParse[form.RepoPath](elevatedTestSpec)
			p.SpecPath = &sp
			for _, id := range []string{"R38", "R39", "R40"} {
				p.RequirementChecklist = append(p.RequirementChecklist, RequirementItem{ID: id, Text: elevateDesignTag + id})
			}
			return mustJSON(t, ElevateDesignResult{Plan: &p}), true
		}
		requireSuccess(t, rAccept.drive())
		if got := rAccept.inputs["DesignTrim"][0]["SPEC_PATH"]; !strings.HasSuffix(got, elevatedTestSpec) {
			t.Errorf("DesignTrim SPEC_PATH = %q, want %s", got, elevatedTestSpec)
		}
	})

	t.Run("40-of-40-skips-elevate-design", func(t *testing.T) {
		t.Parallel()
		base40 := makeBaseWithReqs(t, 40)
		r := newElevateRun(t, map[string]string{
			ElevateDesignParam:   "on",
			DesignRoastParam:     string(DepthOff),
			CodeRoastParam:       string(DepthOff),
			SpecOracleParam:      string(DepthOff),
			ProductCritiqueParam: string(DepthQuick),
		})
		r.handlers["Design"] = func(wf.Instruction) (json.RawMessage, bool) {
			commitInWorktree(t, r.worktree(), researchSpecRel, "# Spec\n", "add spec")
			return mustJSON(t, base40), true
		}
		end := r.drive()
		if end.State != "Done" {
			t.Fatalf("ended in %s: %s", end.State, end.Cause)
		}
		for _, st := range []string{"ElevateLensRun", "ElevateDesignApply", "ElevateDesignQuick"} {
			if r.visits[st] != 0 {
				t.Errorf("%s visits = %d, want 0 when checklist is 40/40", st, r.visits[st])
			}
		}
		stateDir := filepath.Dir(filepath.Dir(filepath.Dir(r.records)))
		_, assess, report := readWave1Assessment(t, stateDir, r.run)
		if !assess.Ready {
			t.Errorf("not ready: %v", assess.Reasons)
		}
		if !strings.Contains(report, "[elevate-design] skipped: requirement checklist already has 40/40 items") {
			t.Errorf("report lacks full-checklist skip note:\n%s", report)
		}
	})
}

func dirtyAndFailBlocked(t *testing.T, r *researchRun, in wf.Instruction) {
	t.Helper()
	// Stray commit before failing, plus modified tracked file outside specs/<slug>/
	// and untracked files both inside and outside specs/<slug>/.
	commitInWorktree(t, r.worktree(), elevatedTestSpec, "# Stray committed copy\n", "stray elevated commit")
	for _, rel := range []string{
		researchSpecRel,
		"README.md",
		"docs/super-code/specs/research-demo/notes.md",
		"stray-root.txt",
	} {
		full := filepath.Join(r.worktree(), rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("half done\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.x.(*wf.Engine).FailedAs(r.run, in.Name, "spec file unreadable", wf.FailBlocked); err != nil {
		t.Fatal(err)
	}
}

func TestElevateDesignOutcomesAndPartialFailures(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name           string
		mode           string
		setup          func(t *testing.T, r *researchRun)
		added          bool
		skipApplyCheck bool
		wantReports    []string
		forbidReports  []string
	}{
		{
			name:        "all-3-lenses-succeed-and-apply-adds",
			mode:        "on",
			setup:       func(_ *testing.T, r *researchRun) { r.acceptElevateStandard() },
			added:       true,
			wantReports: []string{elevatedTestDetail},
		},
		{
			name: "1-lens-blocked-2-succeed-and-apply-adds",
			mode: "on",
			setup: func(t *testing.T, r *researchRun) {
				r.handlers["ElevateLensRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
					lens := lensFromInstruction(t, in)
					if lens == elevateLensOpportunities {
						if _, err := r.x.(*wf.Engine).FailedAs(r.run, in.Name, "lens timed out", wf.FailBlocked); err != nil {
							t.Fatal(err)
						}
						return nil, false
					}
					return mustJSON(t, ElevateProposalResult{
						Proposals: []ElevateProposal{sampleElevateProposal(lens)},
					}), true
				}
				r.handlers["ElevateDesignApply"] = func(wf.Instruction) (json.RawMessage, bool) {
					commitInWorktree(t, r.worktree(), elevatedTestSpec, "# Spec\n\n## Closing line\n", "add design elevations")
					plan := elevatedPlan(t)
					return mustJSON(t, ElevateDesignResult{Plan: &plan}), true
				}
			},
			added: true,
			wantReports: []string{
				elevatedTestDetail,
				"[elevate-design] lens failed: opportunities (continued with remaining lenses)",
			},
		},
		{
			name: "1-lens-blocked-and-apply-blocked",
			mode: "on",
			setup: func(t *testing.T, r *researchRun) {
				r.handlers["ElevateLensRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
					lens := lensFromInstruction(t, in)
					if lens == elevateLensOpportunities {
						if _, err := r.x.(*wf.Engine).FailedAs(r.run, in.Name, "lens timed out", wf.FailBlocked); err != nil {
							t.Fatal(err)
						}
						return nil, false
					}
					return mustJSON(t, ElevateProposalResult{
						Proposals: []ElevateProposal{sampleElevateProposal(lens)},
					}), true
				}
				r.handlers["ElevateDesignApply"] = func(in wf.Instruction) (json.RawMessage, bool) {
					dirtyAndFailBlocked(t, r, in)
					return nil, false
				}
			},
			added: false,
			wantReports: []string{
				"[elevate-design] lens failed: opportunities; apply failed (continued with prior plan)",
			},
			forbidReports: []string{
				"continued with remaining lenses",
			},
		},
		{
			name: "all-lenses-none-or-failed-skips-apply",
			mode: "on",
			setup: func(t *testing.T, r *researchRun) {
				r.handlers["ElevateLensRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
					lens := lensFromInstruction(t, in)
					if lens == elevateLensOpportunities {
						// Leave stray untracked and modified tracked files from a misbehaving lens.
						for _, rel := range []string{"README.md", "docs/super-code/specs/research-demo/notes.md", "stray-root.txt"} {
							full := filepath.Join(r.worktree(), rel)
							_ = os.MkdirAll(filepath.Dir(full), 0o755)
							_ = os.WriteFile(full, []byte("stray lens write\n"), 0o644)
						}
						if _, err := r.x.(*wf.Engine).FailedAs(r.run, in.Name, "lens crashed", wf.FailBlocked); err != nil {
							t.Fatal(err)
						}
						return nil, false
					}
					return mustJSON(t, ElevateProposalResult{NoneReason: "No user surface."}), true
				}
			},
			added:          false,
			skipApplyCheck: true,
			wantReports: []string{
				"[elevate-design] none added: signature: No user surface.; opportunities: failed; first-real-use: No user surface.",
			},
		},
		{
			name: "apply-returns-noneReason",
			mode: "on",
			setup: func(t *testing.T, r *researchRun) {
				r.handlers["ElevateLensRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
					lens := lensFromInstruction(t, in)
					return mustJSON(t, ElevateProposalResult{
						Proposals: []ElevateProposal{sampleElevateProposal(lens)},
					}), true
				}
				r.handlers["ElevateDesignApply"] = func(wf.Instruction) (json.RawMessage, bool) {
					return mustJSON(t, ElevateDesignResult{NoneReason: "All candidate proposals duplicate existing R1."}), true
				}
			},
			added:       false,
			wantReports: []string{"[elevate-design] none added: All candidate proposals duplicate existing R1."},
		},
		{
			name: "apply-blocked-midway-with-dirty-worktree",
			mode: "on",
			setup: func(t *testing.T, r *researchRun) {
				r.handlers["ElevateLensRun"] = func(in wf.Instruction) (json.RawMessage, bool) {
					lens := lensFromInstruction(t, in)
					return mustJSON(t, ElevateProposalResult{
						Proposals: []ElevateProposal{sampleElevateProposal(lens)},
					}), true
				}
				r.handlers["ElevateDesignApply"] = func(in wf.Instruction) (json.RawMessage, bool) {
					dirtyAndFailBlocked(t, r, in)
					return nil, false
				}
			},
			added:       false,
			wantReports: []string{"blocked: spec file unreadable (action: give up: elevate design apply blocked: continue with prior plan)"},
		},
		{
			name: "quick-blocked-midway-with-dirty-worktree",
			mode: "quick",
			setup: func(t *testing.T, r *researchRun) {
				r.handlers["ElevateDesignQuick"] = func(in wf.Instruction) (json.RawMessage, bool) {
					dirtyAndFailBlocked(t, r, in)
					return nil, false
				}
			},
			added:       false,
			wantReports: []string{"blocked: spec file unreadable (action: give up: elevate design quick blocked: continue with prior plan)"},
		},
		{
			name: "quick-returns-noneReason",
			mode: "quick",
			setup: func(t *testing.T, r *researchRun) {
				r.handlers["ElevateDesignQuick"] = func(wf.Instruction) (json.RawMessage, bool) {
					return mustJSON(t, ElevateDesignResult{NoneReason: "The change is internal."}), true
				}
			},
			added:       false,
			wantReports: []string{"[elevate-design] none added: The change is internal."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newElevateRun(t, map[string]string{
				ElevateDesignParam:   tc.mode,
				DesignRoastParam:     string(DepthOff),
				CodeRoastParam:       string(DepthOff),
				SpecOracleParam:      string(DepthOff),
				ProductCritiqueParam: string(DepthQuick),
			})
			tc.setup(t, r)
			end := r.drive()
			if end.State != "Done" {
				t.Fatalf("ended in %s: %s", end.State, end.Cause)
			}
			if tc.skipApplyCheck && r.visits["ElevateDesignApply"] != 0 {
				t.Errorf("ElevateDesignApply visits = %d, want 0", r.visits["ElevateDesignApply"])
			}
			stateDir := filepath.Dir(filepath.Dir(filepath.Dir(r.records)))
			_, assess, report := readWave1Assessment(t, stateDir, r.run)
			for _, want := range tc.wantReports {
				if !strings.Contains(report, want) {
					t.Errorf("report lacks %q:\n%s", want, report)
				}
			}
			for _, forbid := range tc.forbidReports {
				if strings.Contains(report, forbid) {
					t.Errorf("report unexpectedly contains %q:\n%s", forbid, report)
				}
			}
			if !assess.Ready {
				t.Errorf("not ready: %v", assess.Reasons)
			}
			for _, stray := range []string{"docs/super-code/specs/research-demo/notes.md", "stray-root.txt"} {
				if _, err := os.Stat(filepath.Join(r.worktree(), stray)); !os.IsNotExist(err) {
					t.Errorf("stray file %s survived cleanup (err=%v)", stray, err)
				}
			}
			if !tc.added {
				if _, err := os.Stat(filepath.Join(r.worktree(), elevatedTestSpec)); !os.IsNotExist(err) {
					t.Errorf("elevated spec %s survived failure/none cleanup (err=%v)", elevatedTestSpec, err)
				}
			}
			if got := strings.Contains(r.inputs["ProductCritique"][0]["REQUIREMENT_CHECKLIST"], elevatedTestDetail); got != tc.added {
				t.Errorf("ProductCritique got the elevation = %v, want %v", got, tc.added)
			}
			wantSpec := researchSpecRel
			if tc.added {
				wantSpec = elevatedTestSpec
			}
			if got := r.inputs["DesignTrim"][0]["SPEC_PATH"]; !strings.HasSuffix(got, wantSpec) {
				t.Errorf("DesignTrim SPEC_PATH = %q, want %s", got, wantSpec)
			}
		})
	}
}
