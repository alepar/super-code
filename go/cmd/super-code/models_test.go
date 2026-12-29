package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/wf"
)

func runSuperCLI(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = cli(config(), args, &out, &errb)
	return code, out.String(), errb.String()
}

func defByName(t *testing.T, entry string) *wf.Def {
	t.Helper()
	for _, r := range superauto.Registrations() {
		if r.Def.Name() == entry {
			return r.Def
		}
	}
	t.Fatalf("unknown registration %q", entry)
	return nil
}

// super models <entry> delegates to wf.RenderModelsHelp / wf.InspectModels so
// operators and driver skills get the repeatable --model-map grammar, per-tier
// steps, every @<label> tag with its covered agent states, and per-harness
// model discovery commands.
func TestModelsVerbListsTiersLabelsAndDiscovery(t *testing.T) {
	code, out, errText := runSuperCLI("models", superauto.EntrySuperCode)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errText)
	}
	for _, want := range []string{
		"--model-map <entry>[,<entry>...] (repeatable)",
		"@<label>=<model>",
		"@<label>.effort=<effort>",
		"@<label>.harness=<harness>",
		"tiers supercode uses, and the steps each runs:",
		"  light    TestDiffAudit\n",
		"  standard DesignTrim, RoastDedupe, RoastIdentityJudge, RoastJudgeExplore, RoastJudgeFileExplore, RoastSeatJudge, SpecOracle\n",
		"  strong   DeclineJudgeRun, DesignStepBack, RebaseFix, RoastExplore, RoastScoutRun, RoastScoutRunOther, SpecExplore, SpecOracleAdjudicate, StepBack, TaskRecover, TaskWorker, VerifyRecover\n",
		"  top      Design, DesignRefine, OrientScope, OrientScoutWorker, OrientSpikeWorker, OrientSynthesize, ProductCritique, ProductCritiqueVerify\n",
		"labels supercode uses, and the agent states each covers:",
		"@verify",
		"Model discovery by harness:",
		"agy models",
		"codex debug models",
		"opus, sonnet, haiku, opusplan, default",
		"pi --list-models",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("super models supercode lacks %q:\n%s", want, out)
		}
	}

	superCodeModels := wf.InspectModels(defByName(t, superauto.EntrySuperCode))
	if !slices.Contains(superCodeModels.Tiers[wf.TierStrong], "TaskWorker") ||
		!slices.Contains(superCodeModels.Tiers[wf.TierStandard], "RoastDedupe") {
		t.Errorf("supercode tiers: %v", superCodeModels.Tiers)
	}
	wantTop := []string{"Design", "DesignRefine", "OrientScope", "OrientScoutWorker", "OrientSpikeWorker", "OrientSynthesize", "ProductCritique", "ProductCritiqueVerify"}
	if !slices.Equal(superCodeModels.Tiers[wf.TierTop], wantTop) {
		t.Errorf("supercode top tier = %v, want %v", superCodeModels.Tiers[wf.TierTop], wantTop)
	}

	// supercode text + --json + wf models parity.
	codeDef := defByName(t, superauto.EntrySuperCode)
	for _, args := range [][]string{
		{"models", superauto.EntrySuperCode},
		{"models"},
		{"wf", "models", superauto.EntrySuperCode},
	} {
		c, got, er := runSuperCLI(args...)
		if c != 0 || got != wf.RenderModelsHelp(codeDef) {
			t.Fatalf("%v = (%d, len=%d, stderr=%q), want RenderModelsHelp(supercode)", args, c, len(got), er)
		}
	}

	for _, args := range [][]string{
		{"models", superauto.EntrySuperCode, "--json"},
		{"models", "--json", superauto.EntrySuperCode},
		{"wf", "models", superauto.EntrySuperCode, "--json"},
	} {
		c, got, er := runSuperCLI(args...)
		if c != 0 {
			t.Fatalf("%v exit %d: %s", args, c, er)
		}
		var parsed wf.DefModels
		if err := json.Unmarshal([]byte(got), &parsed); err != nil {
			t.Fatalf("%v invalid JSON: %v\n%s", args, err, got)
		}
		want := wf.InspectModels(codeDef)
		if !reflect.DeepEqual(parsed, want) {
			t.Fatalf("%v JSON = %+v, want %+v", args, parsed, want)
		}
		labelsByName := map[string][]string{}
		for _, row := range parsed.Labels {
			labelsByName[row.Label] = row.States
		}
		for _, majorLabel := range []string{
			"design", "orient", "roast-design",
			"code", "oracle", "critique", "roast-code", "verify",
		} {
			if len(labelsByName[majorLabel]) == 0 {
				t.Errorf("supercode missing major phase label @%s in %v", majorLabel, parsed.Labels)
			}
		}
		if !slices.Equal(labelsByName["verify"], []string{"VerifyRecover"}) {
			t.Errorf("supercode @verify states = %v, want [VerifyRecover]", labelsByName["verify"])
		}
	}

	// Help lists models once (not shadowed/duplicated under client subcommands).
	hCode, hOut, hErr := runSuperCLI("--help")
	if hCode != 0 {
		t.Fatalf("--help exit %d: %s", hCode, hErr)
	}
	if strings.Contains(hOut, "models   (client subcommand)") {
		t.Errorf("--help duplicates models as a client subcommand:\n%s", hOut)
	}

	for _, args := range [][]string{
		{"models", "nosuch"},
		{"models", "--help"},
		{"models", superauto.EntrySuperCode, "extra"},
	} {
		c, _, er := runSuperCLI(args...)
		if c != 2 || len(er) == 0 {
			t.Errorf("%v: exit %d, stderr %q", args, c, er)
		}
	}
}

func TestModelsListsEntrySpecificSteps(t *testing.T) {
	cases := []struct {
		entry      string
		wantDesign bool
		wantWorker bool
		wantVerify bool
	}{
		{superauto.EntrySuperCode, true, true, true},
		{superauto.EntrySuperRoast, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.entry, func(t *testing.T) {
			code, out, errText := runSuperCLI("models", tc.entry)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, errText)
			}
			if has := strings.Contains(out, "Design"); has != tc.wantDesign {
				t.Errorf("Design listed for %s: %t, want %t\n%s", tc.entry, has, tc.wantDesign, out)
			}
			if has := strings.Contains(out, "TaskWorker"); has != tc.wantWorker {
				t.Errorf("TaskWorker listed for %s: %t, want %t\n%s", tc.entry, has, tc.wantWorker, out)
			}
			if has := strings.Contains(out, "@verify"); has != tc.wantVerify {
				t.Errorf("@verify listed for %s: %t, want %t\n%s", tc.entry, has, tc.wantVerify, out)
			}
			if !strings.Contains(out, "Model discovery by harness:") {
				t.Errorf("Model discovery section missing for %s:\n%s", tc.entry, out)
			}
		})
	}
}

func TestProfilesVerbParsesExampleTomlAndDiscoversRepoProfilePath(t *testing.T) {
	examplePath, err := filepath.Abs(filepath.Join("..", "..", "..", "docs", "profiles.example.toml"))
	if err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"profiles", "--profile-file", examplePath, "--json"},
		{"wf", "profiles", "--profile-file", examplePath, "--json"},
	} {
		code, out, errText := runSuperCLI(args...)
		if code != 0 {
			t.Fatalf("%v exit %d: %s", args, code, errText)
		}
		var cat wf.ProfileCatalog
		if err := json.Unmarshal([]byte(out), &cat); err != nil {
			t.Fatalf("%v invalid ProfileCatalog JSON: %v\n%s", args, err, out)
		}
		if cat.Default != "multi-frontier" {
			t.Errorf("cat.Default = %q, want \"multi-frontier\"", cat.Default)
		}
		byName := map[string]wf.ProfileSummary{}
		for _, p := range cat.Profiles {
			byName[p.Name] = p
		}
		if !byName["multi-frontier"].ActiveDefault {
			t.Errorf("multi-frontier is not the active default: %+v", cat.Profiles)
		}
		for _, name := range []string{"multi-frontier", "multi-frontier-web", "multi-frontier-standard"} {
			p, ok := byName[name]
			if !ok {
				t.Fatalf("missing %s profile in %+v", name, cat.Profiles)
			}
			// The summary counts only the settings that apply to every entry.
			if !slices.Equal(p.Workflows, []string{superauto.EntrySuperCode}) || p.HeadlessHarness != "" || p.ModelMapCount != 0 || p.ParamCount != 0 {
				t.Errorf("%s is not scoped to supercode: %+v", name, p)
			}
		}
	}

	// Text rendering also succeeds cleanly.
	tCode, tOut, tErr := runSuperCLI("profiles", "--profile-file", examplePath)
	if tCode != 0 || !strings.Contains(tOut, "multi-frontier") || !strings.Contains(tOut, "multi-frontier-web") || !strings.Contains(tOut, "multi-frontier-standard") {
		t.Fatalf("profiles text = (%d, %q, stderr=%q)", tCode, tOut, tErr)
	}

	// Resolve all three profiles against supercode to guard label names, params, and headless schema against drift.
	codeLabels := map[string]bool{}
	for _, row := range wf.InspectModels(defByName(t, superauto.EntrySuperCode)).Labels {
		codeLabels[row.Label] = true
	}
	for _, profName := range []string{"multi-frontier", "multi-frontier-web", "multi-frontier-standard"} {
		rp, err := wf.ResolveProfile(profName, superauto.EntrySuperCode, wf.ProfileLookupOptions{
			ProfileFile: examplePath,
		})
		if err != nil {
			t.Fatalf("ResolveProfile(%q): %v", profName, err)
		}
		if rp == nil || len(rp.LabelRules) == 0 {
			t.Fatalf("ResolveProfile(%q) returned empty rules: %+v", profName, rp)
		}
		for _, rule := range rp.LabelRules {
			if !codeLabels[rule.Label] {
				t.Errorf("profile %q references unknown supercode label @%s", profName, rule.Label)
			}
		}
	}

	// Verify MainConfig.RepoProfilePath = ".super-code/profiles.toml" is discovered in workspaces.
	ws := t.TempDir()
	repoProfile := filepath.Join(ws, ".super-code", "profiles.toml")
	if err := os.MkdirAll(filepath.Dir(repoProfile), 0o755); err != nil {
		t.Fatal(err)
	}
	rawExample, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(repoProfile, rawExample, 0o644); err != nil {
		t.Fatal(err)
	}
	wsCode, wsOut, wsErr := runSuperCLI("profiles", "--workspace", ws, "--json")
	if wsCode != 0 {
		t.Fatalf("profiles --workspace exit %d: %s", wsCode, wsErr)
	}
	var wsCat wf.ProfileCatalog
	if err := json.Unmarshal([]byte(wsOut), &wsCat); err != nil {
		t.Fatalf("unmarshal workspace ProfileCatalog: %v\n%s", err, wsOut)
	}
	foundRepoSource := false
	for _, src := range wsCat.Searched {
		if src.Kind == "repo" {
			foundRepoSource = src.Exists && strings.HasSuffix(filepath.ToSlash(src.Path), "/.super-code/profiles.toml")
		}
		if src.Kind == "user" && src.Exists {
			t.Errorf("expected isolated XDG_CONFIG_HOME in tests (no user profiles.toml loaded), got %+v", src)
		}
	}
	if !foundRepoSource {
		t.Errorf("expected repo source at .super-code/profiles.toml to exist, searched=%+v", wsCat.Searched)
	}
}
