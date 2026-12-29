package superauto

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super/form"
	"github.com/alepar/super/wf"
)

// designRoastTiers and codeRoastTiers are the tier of each agent of the roast
// graph: a design roast scouts at top and does the rest at strong; a code
// roast explores and scouts at strong and groups and checks at standard.
var (
	designRoastTiers = map[string]wf.Tier{
		"RoastExplore": wf.TierStrong, "RoastScoutRun": wf.TierTop, "RoastScoutRunOther": wf.TierTop,
		"RoastDedupe": wf.TierStrong, "RoastSeatJudge": wf.TierStrong, "RoastIdentityJudge": wf.TierStrong,
		"RoastJudgeExplore": wf.TierStrong, "RoastJudgeFileExplore": wf.TierStrong, // PR only
	}
	codeRoastTiers = map[string]wf.Tier{
		"RoastExplore": wf.TierStrong, "RoastScoutRun": wf.TierStrong, "RoastScoutRunOther": wf.TierStrong,
		"RoastDedupe": wf.TierStandard, "RoastSeatJudge": wf.TierStandard, "RoastIdentityJudge": wf.TierStandard,
		"RoastJudgeExplore": wf.TierStandard, "RoastJudgeFileExplore": wf.TierStandard,
	}
)

// agentTiers is the tier each agent state of v declares, by its path of state
// and template names.
func agentTiers(v wf.DefView) map[string]wf.Tier {
	out := map[string]wf.Tier{}
	var walk func(v wf.DefView, prefix string)
	walk = func(v wf.DefView, prefix string) {
		children := map[string]wf.DefView{}
		for _, ch := range v.Children {
			children[ch.Name] = ch
		}
		for _, s := range v.States {
			p := prefix + "/" + s.Name
			if s.Kind == "agent" {
				for _, tok := range strings.Fields(s.Dispatch) {
					if tier, ok := strings.CutPrefix(tok, "tier="); ok {
						out[p] = wf.Tier(tier)
					}
				}
			}
			if ch, ok := children[s.Child]; ok {
				walk(ch, p)
			}
			for tmpl, name := range s.Templates {
				walk(children[name], p+"/"+tmpl)
			}
		}
	}
	walk(v, v.Name)
	return out
}

func TestRoastTiersPerMode(t *testing.T) {
	t.Parallel()
	for _, e := range []struct {
		def    *wf.Def
		design []string // the states that run a design roast
		code   []string
	}{
		{SuperCode(), []string{"DesignRoast", "DesignRoastResearch"},
			[]string{"PostTaskEval/roast-code", "PostTaskEval/roast-code-mcp", "RoastCode", "RoastCodeMCP", "FinalFixRoast", "FinalFixRoastMCP"}},
		{SuperRoast(), []string{"RoastRunDesign"}, []string{"RoastRun", "RoastRunMCP"}},
	} {
		entry, tiers := e.def.Name(), agentTiers(wf.Inspect(e.def))
		checked := map[string]bool{}
		for _, side := range []struct {
			roots []string
			want  map[string]wf.Tier
		}{{e.design, designRoastTiers}, {e.code, codeRoastTiers}} {
			for _, root := range side.roots {
				seen := map[string]bool{}
				for path, got := range tiers {
					leaf := stateKey(path)
					if !strings.HasPrefix(path, entry+"/"+root+"/") {
						continue
					}
					checked[path], seen[leaf] = true, true
					if want := side.want[leaf]; got != want {
						t.Errorf("%s runs at %q, want %q", path, got, want)
					}
				}
				if got, want := slices.Sorted(maps.Keys(seen)), slices.Sorted(maps.Keys(side.want)); !slices.Equal(got, want) {
					t.Errorf("%s/%s has roast agents %v, want %v", entry, root, got, want)
				}
			}
		}
		for path := range tiers {
			if _, roast := designRoastTiers[stateKey(path)]; roast && !checked[path] {
				t.Errorf("%s is a roast agent of neither mode", path)
			}
		}
	}

	// Beside the design roast: only its step-back is one of its steps.
	tiers := agentTiers(wf.Inspect(SuperCode()))
	for state, want := range map[string]wf.Tier{
		"DesignStepBack": wf.TierStrong,
		"Design":         wf.TierTop, "DesignRefine": wf.TierTop, "DesignTrim": wf.TierStandard,
		"OrientScope": wf.TierTop, "OrientSynthesize": wf.TierTop, "ProductCritiqueVerify": wf.TierTop,
	} {
		if got := tiers["supercode/"+state]; got != want {
			t.Errorf("%s runs at %q, want %q", state, got, want)
		}
	}
}

// dispatches are the hints units were handed out with, by bare state name.
type dispatches map[string][]wf.DispatchHints

// check wants every unit of states handed out at its tier in tiers, on the
// claude model of that tier.
func (d dispatches) check(t *testing.T, tiers map[string]wf.Tier, states ...string) {
	t.Helper()
	for _, state := range states {
		if len(d[state]) == 0 {
			t.Errorf("no %s was handed out", state)
		}
		tier := tiers[state]
		model := map[wf.Tier]string{wf.TierStandard: "sonnet", wf.TierStrong: "opus", wf.TierTop: "fable"}[tier]
		for _, h := range d[state] {
			if h.Tier != tier || h.Model != model {
				t.Errorf("%s was handed out at %s on %s, want %s on %s", state, h.Tier, h.Model, tier, model)
			}
		}
	}
}

// A panel's graph nodes set tiers of their own, over the judges' declared
// ones, so the tiers are checked on the units handed out too.
// Split votes bring in the refute seat, and a second round the identity judge.
// (TestStandaloneSuperRoastParityParamsAndMCPRouting does it for superroast.)
func TestSupercodeDesignRoastDispatchesItsTiers(t *testing.T) {
	t.Parallel()
	isolate(t)
	r := newResearchRun(t, "on", map[string]string{DesignRoastParam: string(DepthDeep)})
	r.handlers["Design"] = func(wf.Instruction) (json.RawMessage, bool) {
		_ = commitInWorktree(t, r.worktree(), researchSpecRel, "# Spec\nNo timeout.\n", "add spec")
		return trimPlanJSON(t, researchSpecRel, "v1", []TaskSpec{trimTaskSpec(t, "T1", "Add flag", "Implement --quiet", "cmd/flag.go")}), true
	}
	r.handlers["RoastScoutRun"] = func(wf.Instruction) (json.RawMessage, bool) {
		out, _ := json.Marshal(RoastScoutAnswer{Findings: []RoastScoutFinding{{
			Claim: "Missing timeout contract", Location: researchSpecRel + ":2", Category: "completeness", Evidence: "no timeout", Kind: "GAP",
			Paths: []form.Of[form.RepoPath]{form.MustParse[form.RepoPath](researchSpecRel)},
		}}})
		return out, true
	}
	r.handlers["RoastDedupe"] = func(in wf.Instruction) (json.RawMessage, bool) {
		var pool []RoastDedupeFinding
		var prior []RoastLedgerCandidate
		_ = json.Unmarshal([]byte(in.Inputs["FINDINGS_JSON"]), &pool)
		_ = json.Unmarshal([]byte(in.Inputs["LEDGER_CANDIDATES_JSON"]), &prior)
		g := RoastDedupeGroup{SuggestedSeverity: SeverityShouldFix, Rank: 1}
		for _, f := range pool {
			g.IDs = append(g.IDs, f.ID)
		}
		if len(prior) > 0 {
			g.LedgerID = &prior[0].ID
		}
		out, _ := json.Marshal(RoastDedupeGroups{Groups: []RoastDedupeGroup{g}})
		return out, true
	}
	seats := map[string]bool{}
	r.handlers["RoastSeatJudge"] = func(in wf.Instruction) (json.RawMessage, bool) {
		writeVoteDocs(in)
		var seat RoastSeatFindingPayload
		_ = json.Unmarshal([]byte(in.Inputs["FINDING_JSON"]), &seat)
		seats[seat.Name] = true
		vote := RoastSeatAnswer{Verdict: "CONFIRM", Severity: SeverityShouldFix, Evidence: "no timeout"}
		if seat.Name == "reproduce" {
			vote = RoastSeatAnswer{Verdict: "REJECT", Severity: SeverityFYI, Evidence: "holds"}
		}
		out, _ := json.Marshal(vote)
		return out, true
	}
	r.handlers["RoastIdentityJudge"] = func(wf.Instruction) (json.RawMessage, bool) {
		return json.RawMessage(`{"sameDefect":"yes"}`), true
	}
	r.drive()

	if len(seats) != 3 {
		t.Errorf("seats %v ran, want ground, reproduce and refute", seats)
	}
	r.handed.check(t, designRoastTiers, "RoastExplore", "RoastScoutRun", "RoastDedupe", "RoastSeatJudge", "RoastIdentityJudge")
	r.handed.check(t, map[string]wf.Tier{"DesignStepBack": wf.TierStrong, "DesignRefine": wf.TierTop}, "DesignStepBack", "DesignRefine")
}

// The identity judge follows its panel's mode; in a code roast it stays at standard.
func TestIdentityJudgeTierFollowsMode(t *testing.T) {
	t.Parallel()
	for mode, tiers := range map[RoastMode]map[string]wf.Tier{ModeDesign: designRoastTiers, ModePR: codeRoastTiers} {
		want := tiers["RoastIdentityJudge"]
		delta := emitIdentityDelta("F1", PanelGraphMeta{Mode: mode}, RoastFinding{ID: "F1"}, RoastLedgerCandidate{}, nil)
		if got := delta.Nodes[0].Tier; got != want {
			t.Errorf("%s identity node tier %q, want %q", mode, got, want)
		}
	}
}
