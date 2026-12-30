package superauto

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alepar/super/git"
	"github.com/alepar/super/wf"
	"github.com/alepar/super/wftest"
)

func canonicalTestLabels(labels ...string) []string {
	if len(labels) == 0 {
		return nil
	}
	out := slices.Clone(labels)
	slices.Sort(out)
	return slices.Clip(slices.Compact(out))
}

func collectAgentEffectiveLabels(v wf.DefView) map[string][]string {
	out := map[string][]string{}
	var walk func(def wf.DefView, prefix string, inherited []string)
	walk = func(def wf.DefView, prefix string, inherited []string) {
		defLabels := append(slices.Clone(inherited), def.Labels...)
		childrenByName := make(map[string]wf.DefView, len(def.Children))
		for _, ch := range def.Children {
			childrenByName[ch.Name] = ch
		}
		for _, sv := range def.States {
			statePath := prefix + "/" + sv.Name
			stateLabels := append(slices.Clone(defLabels), sv.Labels...)
			switch sv.Kind {
			case "agent":
				out[statePath] = canonicalTestLabels(stateLabels...)
			case "sub", "map":
				if ch, ok := childrenByName[sv.Child]; ok {
					walk(ch, statePath, stateLabels)
				}
			case "spawn_graph":
				for tmpl, childName := range sv.Templates {
					if ch, ok := childrenByName[childName]; ok {
						walk(ch, statePath+"/"+tmpl, stateLabels)
					}
				}
			}
		}
	}
	walk(v, v.Name, nil)
	return out
}

func TestUsageLabelsLintAndEffectiveIntersections(t *testing.T) {
	t.Parallel()

	entries := []struct {
		name          string
		def           *wf.Def
		wantAllLabels []string
		want          map[string][]string
	}{
		{
			name:          EntrySuperCode,
			def:           SuperCode(),
			wantAllLabels: []string{"code", "critique", "dedupe", "design", "explore", "judge", "oracle", "orient", "roast", "scout", "verify"},
			want: map[string][]string{
				"supercode/OrientScope": {"design", "orient"},
				"supercode/OrientGraph/orient-scout-forked/OrientScoutWorker":           {"design", "orient"},
				"supercode/OrientGraph/orient-scout/OrientScoutWorker":                  {"design", "orient"},
				"supercode/OrientGraph/orient-spike/OrientSpikeWorker":                  {"design", "orient"},
				"supercode/OrientSynthesize":                                            {"design", "orient"},
				"supercode/Design":                                                      {"design"},
				"supercode/ElevateDesignPropose/ElevateLensRun":                         {"design"},
				"supercode/ElevateDesignApply":                                          {"design"},
				"supercode/ElevateDesignQuick":                                          {"design"},
				"supercode/DesignTrim":                                                  {"design"},
				"supercode/DesignStepBack":                                              {"design", "roast"},
				"supercode/DesignRefine":                                                {"design"},
				"supercode/DesignRoast/RoastExplore":                                    {"design", "explore", "roast"},
				"supercode/DesignRoast/RoastScouts/RoastScoutRun":                       {"design", "roast", "scout"},
				"supercode/DesignRoast/RoastScouts/RoastScoutRunOther":                  {"design", "roast", "scout"},
				"supercode/DesignRoast/RoastDedupe":                                     {"dedupe", "design", "roast"},
				"supercode/DesignRoast/RoastJudgeExplore":                               {"design", "explore", "roast"},
				"supercode/DesignRoast/RoastPanels/judge-seat/RoastSeatJudge":           {"design", "judge", "roast"},
				"supercode/DesignRoast/RoastPanels/judge-seat-pr/RoastSeatJudge":        {"design", "judge", "roast"},
				"supercode/DesignRoast/RoastPanels/judge-cluster/RoastJudgeFileExplore": {"design", "explore", "roast"},
				"supercode/DesignRoast/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge":                           {"design", "judge", "roast"},
				"supercode/DesignRoast/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":                             {"design", "judge", "roast"},
				"supercode/DesignRoast/RoastPanels/identity-judge/RoastIdentityJudge":                                                              {"design", "judge", "roast"},
				"supercode/DesignRoastResearch/RoastExplore":                                                                                       {"design", "explore", "roast"},
				"supercode/DesignRoastResearch/RoastScouts/RoastScoutRun":                                                                          {"design", "roast", "scout"},
				"supercode/DesignRoastResearch/RoastScouts/RoastScoutRunOther":                                                                     {"design", "roast", "scout"},
				"supercode/DesignRoastResearch/RoastDedupe":                                                                                        {"dedupe", "design", "roast"},
				"supercode/DesignRoastResearch/RoastJudgeExplore":                                                                                  {"design", "explore", "roast"},
				"supercode/DesignRoastResearch/RoastPanels/judge-seat/RoastSeatJudge":                                                              {"design", "judge", "roast"},
				"supercode/DesignRoastResearch/RoastPanels/judge-seat-pr/RoastSeatJudge":                                                           {"design", "judge", "roast"},
				"supercode/DesignRoastResearch/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                                    {"design", "explore", "roast"},
				"supercode/DesignRoastResearch/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge":                   {"design", "judge", "roast"},
				"supercode/DesignRoastResearch/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":                     {"design", "judge", "roast"},
				"supercode/DesignRoastResearch/RoastPanels/identity-judge/RoastIdentityJudge":                                                      {"design", "judge", "roast"},
				"supercode/ContractTask/TaskWorker":                                                                                                {"code"},
				"supercode/ContractTask/TaskRecover":                                                                                               {"code"},
				"supercode/ContractLand/RebaseFix":                                                                                                 {"code"},
				"supercode/SpecOracle":                                                                                                             {"code", "oracle"},
				"supercode/SpecExplore":                                                                                                            {"code", "explore"},
				"supercode/TaskGraph/task-worker/TaskWorker":                                                                                       {"code"},
				"supercode/TaskGraph/task-worker/TaskRecover":                                                                                      {"code"},
				"supercode/TaskGraph/task-worker-forked/TaskWorker":                                                                                {"code"},
				"supercode/TaskGraph/task-worker-forked/TaskRecover":                                                                               {"code"},
				"supercode/TaskGraph/land-task/RebaseFix":                                                                                          {"code"},
				"supercode/PostTaskEval/spec-oracle-eval/SpecOracleAdjudicate":                                                                     {"code", "oracle"},
				"supercode/PostTaskEval/product-critique/ProductCritique":                                                                          {"critique"},
				"supercode/PostTaskEval/test-diff-audit/TestDiffAudit":                                                                             {"code", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastExplore":                                                                         {"code", "explore", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastScouts/RoastScoutRun":                                                            {"code", "roast", "scout"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastScouts/RoastScoutRunOther":                                                       {"code", "roast", "scout"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastDedupe":                                                                          {"code", "dedupe", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastJudgeExplore":                                                                    {"code", "explore", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastPanels/judge-seat/RoastSeatJudge":                                                {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastPanels/judge-seat-pr/RoastSeatJudge":                                             {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                      {"code", "explore", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge":     {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":       {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code/RoastCode/RoastPanels/identity-judge/RoastIdentityJudge":                                        {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastExplore":                                                                     {"code", "explore", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastScouts/RoastScoutRun":                                                        {"code", "roast", "scout"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastScouts/RoastScoutRunOther":                                                   {"code", "roast", "scout"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastDedupe":                                                                      {"code", "dedupe", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastJudgeExplore":                                                                {"code", "explore", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastPanels/judge-seat/RoastSeatJudge":                                            {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastPanels/judge-seat-pr/RoastSeatJudge":                                         {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                  {"code", "explore", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge": {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":   {"code", "judge", "roast"},
				"supercode/PostTaskEval/roast-code-mcp/RoastCode/RoastPanels/identity-judge/RoastIdentityJudge":                                    {"code", "judge", "roast"},
				"supercode/ProductCritiqueVerify":                                                                                                  {"critique"},
				"supercode/RoastCode/RoastExplore":                                                                                                 {"code", "explore", "roast"},
				"supercode/RoastCode/RoastScouts/RoastScoutRun":                                                                                    {"code", "roast", "scout"},
				"supercode/RoastCode/RoastScouts/RoastScoutRunOther":                                                                               {"code", "roast", "scout"},
				"supercode/RoastCode/RoastDedupe":                                                                                                  {"code", "dedupe", "roast"},
				"supercode/RoastCode/RoastJudgeExplore":                                                                                            {"code", "explore", "roast"},
				"supercode/RoastCode/RoastPanels/judge-seat/RoastSeatJudge":                                                                        {"code", "judge", "roast"},
				"supercode/RoastCode/RoastPanels/judge-seat-pr/RoastSeatJudge":                                                                     {"code", "judge", "roast"},
				"supercode/RoastCode/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                                              {"code", "explore", "roast"},
				"supercode/RoastCode/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge":                             {"code", "judge", "roast"},
				"supercode/RoastCode/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":                               {"code", "judge", "roast"},
				"supercode/RoastCode/RoastPanels/identity-judge/RoastIdentityJudge":                                                                {"code", "judge", "roast"},
				"supercode/RoastCodeMCP/RoastExplore":                                                                                              {"code", "explore", "roast"},
				"supercode/RoastCodeMCP/RoastScouts/RoastScoutRun":                                                                                 {"code", "roast", "scout"},
				"supercode/RoastCodeMCP/RoastScouts/RoastScoutRunOther":                                                                            {"code", "roast", "scout"},
				"supercode/RoastCodeMCP/RoastDedupe":                                                                                               {"code", "dedupe", "roast"},
				"supercode/RoastCodeMCP/RoastJudgeExplore":                                                                                         {"code", "explore", "roast"},
				"supercode/RoastCodeMCP/RoastPanels/judge-seat/RoastSeatJudge":                                                                     {"code", "judge", "roast"},
				"supercode/RoastCodeMCP/RoastPanels/judge-seat-pr/RoastSeatJudge":                                                                  {"code", "judge", "roast"},
				"supercode/RoastCodeMCP/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                                           {"code", "explore", "roast"},
				"supercode/RoastCodeMCP/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge":                          {"code", "judge", "roast"},
				"supercode/RoastCodeMCP/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":                            {"code", "judge", "roast"},
				"supercode/RoastCodeMCP/RoastPanels/identity-judge/RoastIdentityJudge":                                                             {"code", "judge", "roast"},
				"supercode/StepBack":                                                                                          {"code"},
				"supercode/FixTasks/task-worker/TaskWorker":                                                                   {"code"},
				"supercode/FixTasks/task-worker/TaskRecover":                                                                  {"code"},
				"supercode/FixTasks/land-task/RebaseFix":                                                                      {"code"},
				"supercode/DeclineJudge/DeclineJudgeRun":                                                                      {"code", "judge", "roast"},
				"supercode/FinalFixRoast/RoastExplore":                                                                        {"code", "explore", "roast"},
				"supercode/FinalFixRoast/RoastScouts/RoastScoutRun":                                                           {"code", "roast", "scout"},
				"supercode/FinalFixRoast/RoastScouts/RoastScoutRunOther":                                                      {"code", "roast", "scout"},
				"supercode/FinalFixRoast/RoastDedupe":                                                                         {"code", "dedupe", "roast"},
				"supercode/FinalFixRoast/RoastJudgeExplore":                                                                   {"code", "explore", "roast"},
				"supercode/FinalFixRoast/RoastPanels/judge-seat/RoastSeatJudge":                                               {"code", "judge", "roast"},
				"supercode/FinalFixRoast/RoastPanels/judge-seat-pr/RoastSeatJudge":                                            {"code", "judge", "roast"},
				"supercode/FinalFixRoast/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                     {"code", "explore", "roast"},
				"supercode/FinalFixRoast/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge":    {"code", "judge", "roast"},
				"supercode/FinalFixRoast/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":      {"code", "judge", "roast"},
				"supercode/FinalFixRoast/RoastPanels/identity-judge/RoastIdentityJudge":                                       {"code", "judge", "roast"},
				"supercode/FinalFixRoastMCP/RoastExplore":                                                                     {"code", "explore", "roast"},
				"supercode/FinalFixRoastMCP/RoastScouts/RoastScoutRun":                                                        {"code", "roast", "scout"},
				"supercode/FinalFixRoastMCP/RoastScouts/RoastScoutRunOther":                                                   {"code", "roast", "scout"},
				"supercode/FinalFixRoastMCP/RoastDedupe":                                                                      {"code", "dedupe", "roast"},
				"supercode/FinalFixRoastMCP/RoastJudgeExplore":                                                                {"code", "explore", "roast"},
				"supercode/FinalFixRoastMCP/RoastPanels/judge-seat/RoastSeatJudge":                                            {"code", "judge", "roast"},
				"supercode/FinalFixRoastMCP/RoastPanels/judge-seat-pr/RoastSeatJudge":                                         {"code", "judge", "roast"},
				"supercode/FinalFixRoastMCP/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                  {"code", "explore", "roast"},
				"supercode/FinalFixRoastMCP/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge": {"code", "judge", "roast"},
				"supercode/FinalFixRoastMCP/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":   {"code", "judge", "roast"},
				"supercode/FinalFixRoastMCP/RoastPanels/identity-judge/RoastIdentityJudge":                                    {"code", "judge", "roast"},
				"supercode/VerifyRecover":                                                                                     {"code", "verify"},
			},
		},
		{
			name:          EntrySuperRoast,
			def:           SuperRoast(),
			wantAllLabels: []string{"code", "dedupe", "design", "explore", "judge", "roast", "scout"},
			want: map[string][]string{
				"superroast/RoastRun/RoastExplore":                                                                           {"code", "explore", "roast"},
				"superroast/RoastRun/RoastScouts/RoastScoutRun":                                                              {"code", "roast", "scout"},
				"superroast/RoastRun/RoastScouts/RoastScoutRunOther":                                                         {"code", "roast", "scout"},
				"superroast/RoastRun/RoastDedupe":                                                                            {"code", "dedupe", "roast"},
				"superroast/RoastRun/RoastJudgeExplore":                                                                      {"code", "explore", "roast"},
				"superroast/RoastRun/RoastPanels/judge-seat/RoastSeatJudge":                                                  {"code", "judge", "roast"},
				"superroast/RoastRun/RoastPanels/judge-seat-pr/RoastSeatJudge":                                               {"code", "judge", "roast"},
				"superroast/RoastRun/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                        {"code", "explore", "roast"},
				"superroast/RoastRun/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge":       {"code", "judge", "roast"},
				"superroast/RoastRun/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":         {"code", "judge", "roast"},
				"superroast/RoastRun/RoastPanels/identity-judge/RoastIdentityJudge":                                          {"code", "judge", "roast"},
				"superroast/RoastRunMCP/RoastExplore":                                                                        {"code", "explore", "roast"},
				"superroast/RoastRunMCP/RoastScouts/RoastScoutRun":                                                           {"code", "roast", "scout"},
				"superroast/RoastRunMCP/RoastScouts/RoastScoutRunOther":                                                      {"code", "roast", "scout"},
				"superroast/RoastRunMCP/RoastDedupe":                                                                         {"code", "dedupe", "roast"},
				"superroast/RoastRunMCP/RoastJudgeExplore":                                                                   {"code", "explore", "roast"},
				"superroast/RoastRunMCP/RoastPanels/judge-seat/RoastSeatJudge":                                               {"code", "judge", "roast"},
				"superroast/RoastRunMCP/RoastPanels/judge-seat-pr/RoastSeatJudge":                                            {"code", "judge", "roast"},
				"superroast/RoastRunMCP/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                     {"code", "explore", "roast"},
				"superroast/RoastRunMCP/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge":    {"code", "judge", "roast"},
				"superroast/RoastRunMCP/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":      {"code", "judge", "roast"},
				"superroast/RoastRunMCP/RoastPanels/identity-judge/RoastIdentityJudge":                                       {"code", "judge", "roast"},
				"superroast/RoastRunDesign/RoastExplore":                                                                     {"design", "explore", "roast"},
				"superroast/RoastRunDesign/RoastScouts/RoastScoutRun":                                                        {"design", "roast", "scout"},
				"superroast/RoastRunDesign/RoastScouts/RoastScoutRunOther":                                                   {"design", "roast", "scout"},
				"superroast/RoastRunDesign/RoastDedupe":                                                                      {"dedupe", "design", "roast"},
				"superroast/RoastRunDesign/RoastJudgeExplore":                                                                {"design", "explore", "roast"},
				"superroast/RoastRunDesign/RoastPanels/judge-seat/RoastSeatJudge":                                            {"design", "judge", "roast"},
				"superroast/RoastRunDesign/RoastPanels/judge-seat-pr/RoastSeatJudge":                                         {"design", "judge", "roast"},
				"superroast/RoastRunDesign/RoastPanels/judge-cluster/RoastJudgeFileExplore":                                  {"design", "explore", "roast"},
				"superroast/RoastRunDesign/RoastPanels/judge-cluster/RoastClusterPanels/judge-seat-clustered/RoastSeatJudge": {"design", "judge", "roast"},
				"superroast/RoastRunDesign/RoastPanels/judge-cluster/RoastClusterPanels/identity-judge/RoastIdentityJudge":   {"design", "judge", "roast"},
				"superroast/RoastRunDesign/RoastPanels/identity-judge/RoastIdentityJudge":                                    {"design", "judge", "roast"},
			},
		},
	}

	for _, tc := range entries {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if errs := tc.def.Lint(); len(errs) > 0 {
				t.Fatalf("%s Def.Lint() errors: %v", tc.name, errs)
			}
			got := collectAgentEffectiveLabels(wf.Inspect(tc.def))
			if len(got) == 0 {
				t.Fatalf("%s inspected zero agent states", tc.name)
			}
			var distinct []string
			for path, labels := range got {
				if len(labels) == 0 {
					t.Errorf("%s agent state %s has empty effective labels", tc.name, path)
				}
				if strings.HasSuffix(path, "/RoastJudgeFileExplore") && slices.Contains(labels, "judge") {
					t.Errorf("%s %s inherited unexpected \"judge\" label: %v", tc.name, path, labels)
				}
				distinct = append(distinct, labels...)
			}
			distinct = canonicalTestLabels(distinct...)
			if !slices.Equal(distinct, tc.wantAllLabels) {
				t.Errorf("%s distinct labels = %v, want %v", tc.name, distinct, tc.wantAllLabels)
			}
			for path, wantLabels := range tc.want {
				actual, ok := got[path]
				if !ok {
					t.Errorf("%s missing expected agent path %s", tc.name, path)
					continue
				}
				if !slices.Equal(actual, wantLabels) {
					t.Errorf("%s %s effective labels = %v, want %v", tc.name, path, actual, wantLabels)
				}
			}
			for path := range got {
				if _, ok := tc.want[path]; !ok {
					t.Errorf("%s inspected unexpected agent path %s (labels=%v)", tc.name, path, got[path])
				}
			}
		})
	}
}

func writeTestPiTranscript(t *testing.T, path string, inTok, outTok, crTok, cwTok, reasonTok int, cost float64) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	entry := map[string]any{
		"type": "message",
		"message": map[string]any{
			"role":          "assistant",
			"responseModel": "claude-opus-4-6",
			"usage": map[string]any{
				"input":      inTok,
				"output":     outTok,
				"cacheRead":  crTok,
				"cacheWrite": cwTok,
				"reasoning":  reasonTok,
				"cost":       map[string]any{"total": cost},
			},
		},
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestUsageLabelsOfflineSummaryAndRender(t *testing.T) {
	t.Parallel()
	isolate(t)

	w := wftest.NewWorld()
	wftest.Set(w, git.RevParse(".", "HEAD"), "1111111111111111111111111111111111111111")
	wftest.Set(w, git.MergeBase(".", "main", "HEAD"), "0000000000000000000000000000000000000000")

	reg := wf.NewAdapters()
	if err := reg.Register(w); err != nil {
		t.Fatal(err)
	}

	stateDir := filepath.Join(t.TempDir(), "state")
	transcriptDir := t.TempDir()
	def := SuperRoast()
	e := wf.NewEngine(wf.FileJournal(stateDir), reg, wf.EngineOptions{
		Defs:      []*wf.Def{def},
		Assets:    skillsRootDir(t),
		Harness:   "claude",
		Workspace: t.TempDir(),
		StateRoot: stateDir,
		RunDir:    func(r wf.RunID) string { return filepath.Join(stateDir, "runs", string(r)) },
	}).(*wf.Engine)

	runID, err := e.Run(def, map[string]string{
		"mode":   "pr",
		"target": "HEAD",
		"slug":   "usage-roast",
		"base":   "main",
		"repo":   ".",
		"depth":  "standard",
	}, Options{Scouts: ScoutsSame})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	var (
		endRes wf.NextResult
		ended  bool
	)
	seenStates := map[string]int{}
	for step := range 24 {
		nr, err := e.NextWait(runID, 4, wf.Coordinator{}, time.Second)
		if err != nil {
			t.Fatalf("NextWait step %d: %v", step, err)
		}
		if len(nr.Instructions) == 1 && nr.Instructions[0].Kind == wf.InstructionEnded {
			endRes = nr
			ended = true
			break
		}
		if len(nr.Instructions) == 0 {
			t.Fatalf("NextWait step %d returned no instructions and did not end: %+v", step, nr)
		}
		for _, ins := range nr.Instructions {
			if ins.Kind != wf.InstructionAgent {
				t.Fatalf("unexpected instruction kind %q for state %q: %+v", ins.Kind, ins.State, ins)
			}
			baseState := ins.State[strings.LastIndex(ins.State, "/")+1:]
			seenStates[baseState]++
			var (
				txPath string
				out    any
			)
			switch baseState {
			case "RoastExplore":
				txPath = writeTestPiTranscript(t, filepath.Join(transcriptDir, ins.Name+".jsonl"), 500, 100, 1000, 100, 0, 0.03)
				out = RoastExploreOut{Loaded: true, FilesRead: []string{"pkg/cfg.go"}}
			case "RoastScoutRun":
				txPath = writeTestPiTranscript(t, filepath.Join(transcriptDir, ins.Name+".jsonl"), 1000, 200, 5000, 300, 100, 0.10)
				out = RoastScoutAnswer{
					Findings: []RoastScoutFinding{
						{
							Claim:    "nil pointer dereference on empty config",
							Location: "pkg/cfg.go:42",
							Category: "bugs",
							Evidence: "cfg is dereferenced before nil check",
							Kind:     RoastScoutKind("ISSUE"),
						},
					},
				}
			case "RoastDedupe":
				txPath = writeTestPiTranscript(t, filepath.Join(transcriptDir, ins.Name+".jsonl"), 800, 150, 2000, 100, 50, 0.05)
				out = RoastDedupeGroups{
					Groups: []RoastDedupeGroup{
						{
							IDs:               []int{1},
							SuggestedSeverity: SeverityBlocking,
							Rank:              1,
							MergedClaim:       "nil pointer dereference on empty config",
						},
					},
				}
			case "RoastSeatJudge":
				txPath = writeTestPiTranscript(t, filepath.Join(transcriptDir, ins.Name+".jsonl"), 2000, 400, 8000, 500, 200, 0.25)
				full, err := e.Next(runID, ins.Child)
				if err != nil {
					t.Fatalf("Next(%s): %v", ins.Child, err)
				}
				for _, fi := range full {
					writeAllocatedVoteMD(t, fi)
				}
				out = RoastSeatAnswer{
					Verdict:  RoastSeatVerdict("CONFIRM"),
					Severity: SeverityBlocking,
					Evidence: "confirmed nil deref at pkg/cfg.go:42",
				}
			case "RoastReport":
				txPath = writeTestPiTranscript(t, filepath.Join(transcriptDir, ins.Name+".jsonl"), 600, 100, 1000, 100, 0, 0.04)
				out = RoastReportResult{
					Verdict:       RoastHeadlineVerdict(SeverityBlocking),
					Qualifiers:    []string{},
					Confirmed:     []ReportFinding{{FindingID: "F1", Severity: SeverityBlocking, Claim: "nil pointer dereference on empty config", Location: "pkg/cfg.go:42", Evidence: "confirmed nil deref at pkg/cfg.go:42"}},
					Rejected:      []string{},
					Nits:          []string{},
					Escalations:   []string{},
					SeatAgreement: "1/1 confirmed",
				}
			default:
				t.Fatalf("unexpected agent state %q", ins.State)
			}
			if _, err := e.StartedNote(runID, ins.Name, wf.Claim{
				Harness:    "pi",
				Agent:      "agent-" + ins.Name,
				Transcript: txPath,
			}); err != nil {
				t.Fatalf("StartedNote(%s): %v", ins.Name, err)
			}
			raw, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.Done(runID, ins.Name, wf.Submission{Output: raw}); err != nil {
				t.Fatalf("Done(%s): %v", ins.Name, err)
			}
		}
	}
	if !ended {
		t.Fatalf("run did not end; seen states = %v", seenStates)
	}
	for _, st := range []string{"RoastExplore", "RoastScoutRun", "RoastDedupe", "RoastSeatJudge"} {
		if seenStates[st] == 0 {
			t.Fatalf("expected state %s to execute, seen = %v", st, seenStates)
		}
	}

	scouts := seenStates["RoastScoutRun"]
	wantScoutIn := int64(scouts) * 1000
	wantTotalUnits := scouts + 3 // explore + scouts + dedupe + judge (RoastReportBuild is deterministic compute)
	wantTotalIn := wantScoutIn + 500 + 800 + 2000
	wantTotalCost := fmt.Sprintf("$%.2f", float64(scouts)*0.10+0.03+0.05+0.25)

	renderedEnd := wf.RenderNext(endRes, "claude", func(v string, a ...string) string { return v })
	for _, want := range []string{
		"  Usage by label:\n",
		"    LABEL",
		"    judge",
		"    roast ",
		"    scout",
		"    TOTAL",
		wantTotalCost,
	} {
		if !strings.Contains(renderedEnd, want) {
			t.Errorf("RenderNext missing %q:\n%s", want, renderedEnd)
		}
	}

	rep, err := e.Usage(runID)
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	byLabel := map[string]wf.LabelUsage{}
	for _, row := range rep.ByLabel {
		byLabel[row.Label] = row
	}
	for _, lbl := range []string{"code", "judge", "roast", "scout"} {
		if _, ok := byLabel[lbl]; !ok {
			t.Fatalf("UsageReport.ByLabel missing %q: %+v", lbl, rep.ByLabel)
		}
	}
	if byLabel["code"].InputTokens != wantTotalIn || byLabel["code"].UnitCount != wantTotalUnits {
		t.Errorf("code usage = %+v, want %d input tokens / %d units", byLabel["code"], wantTotalIn, wantTotalUnits)
	}
	if byLabel["scout"].InputTokens != wantScoutIn || byLabel["scout"].UnitCount != scouts {
		t.Errorf("scout usage = %+v, want %d input tokens / %d units", byLabel["scout"], wantScoutIn, scouts)
	}
	if byLabel["judge"].InputTokens != 2000 || byLabel["judge"].UnitCount != 1 {
		t.Errorf("judge usage = %+v, want 2000 input tokens / 1 unit", byLabel["judge"])
	}
	if byLabel["roast"].InputTokens != wantTotalIn || byLabel["roast"].UnitCount != wantTotalUnits {
		t.Errorf("roast usage = %+v, want %d input tokens / %d units", byLabel["roast"], wantTotalIn, wantTotalUnits)
	}
	if rep.Total.InputTokens != wantTotalIn || rep.Total.UnitCount != wantTotalUnits {
		t.Errorf("total usage = %+v, want %d input tokens / %d units", rep.Total, wantTotalIn, wantTotalUnits)
	}

	renderedUsage := wf.RenderUsage(rep)
	for _, want := range []string{"LABEL", "judge", "roast", "scout", "TOTAL", wantTotalCost} {
		if !strings.Contains(renderedUsage, want) {
			t.Errorf("RenderUsage missing %q:\n%s", want, renderedUsage)
		}
	}
}
