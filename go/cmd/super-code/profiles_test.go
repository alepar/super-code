package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/harness"
	"github.com/alepar/super/wf"
)

// The profile files a run reads, lowest layer first. The built-ins sit between
// sharedProject and ownUser.
const (
	sharedUser    = "$config/super/profiles.toml"
	sharedProject = "$repo/.super/profiles.toml"
	ownUser       = "$config/super/super-code/profiles.toml"
	ownProject    = "$repo/.super/super-code/profiles.toml"
)

// writeProfiles puts files under a user config directory of the test's own and
// the repository repo.
func writeProfiles(t *testing.T, repo string, files map[string]string) {
	t.Helper()
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	for path, body := range files {
		path = strings.NewReplacer("$config", config, "$repo", repo).Replace(path)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(body), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
}

// startUnder runs `super-code run <entry>` with those profile files and returns
// its exit code, what it said and what the run recorded.
func startUnder(t *testing.T, files map[string]string, entry string, flags ...string) (code int, stderr string, started wf.RunStartedData) {
	t.Helper()
	repo, state := gitRepo(t, false), filepath.Join(t.TempDir(), "state")
	writeProfiles(t, repo, files)
	args := []string{"run", entry, "--workspace", repo, "--state-dir", state, "--harness", "claude"}
	for _, kv := range entryRunParams[entry] {
		args = append(args, "--param", kv)
	}
	code, id, stderr := runSuperCLI(append(args, flags...)...)
	if code != 0 {
		return code, stderr, started
	}
	return code, stderr, startedData(t, state, id)
}

func startedData(t *testing.T, state, id string) (started wf.RunStartedData) {
	t.Helper()
	recs, err := wf.ReadJournal(state, wf.RunID(strings.TrimSpace(id)))
	if err != nil || len(recs) == 0 {
		t.Fatalf("reading the journal of %s: %v", id, err)
	}
	if err := json.Unmarshal(recs[0].Data, &started); err != nil {
		t.Fatal(err)
	}
	return started
}

// mustStart is startUnder for a run that has to start.
func mustStart(t *testing.T, files map[string]string, entry string, flags ...string) wf.RunStartedData {
	t.Helper()
	code, stderr, started := startUnder(t, files, entry, flags...)
	if code != 0 {
		t.Fatalf("run %s %q exited %d: %s", entry, flags, code, stderr)
	}
	if started.Headless == nil {
		started.Headless = &wf.HeadlessConfig{}
	}
	return started
}

// labelHarnesses is the harness each @label is routed to. A model in the rules
// fails the test: the built-ins leave models to the engine's tiers.
func labelHarnesses(t *testing.T, rules []wf.LabelRule) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, r := range rules {
		if r.Attr != wf.LabelRuleHarness {
			t.Errorf("rule %+v is not a harness route", r)
			continue
		}
		got[r.Label] = r.Value
	}
	return got
}

var multiFrontierRoutes = map[string]string{
	"design": "agy", "roast-design": "claude", "roast-code": "codex", "critique": "codex", "code": "agy",
}

func TestBuiltinProfilesAreValid(t *testing.T) {
	if err := wf.ValidateBuiltinProfiles(config()); err != nil {
		t.Fatal(err)
	}
}

// With no profile file at all a run has no profile: every agent is the
// coordinator's own subagent, on its tier's model. Under each built-in both
// entries start with what that profile promises, none of it in a superroast.
func TestEveryEntryStartsUnderEveryBuiltin(t *testing.T) {
	names := slices.Sorted(maps.Keys(builtinProfiles.Profiles))
	if want := []string{"multi-frontier", "multi-frontier-standard", "review"}; !slices.Equal(names, want) {
		t.Fatalf("built-ins %q, want %q", names, want)
	}
	deep := map[string]string{superauto.DesignRoastParam: "deep", superauto.CodeRoastParam: "quick", superauto.ProductCritiqueParam: "deep"}
	standard := map[string]string{superauto.DesignRoastParam: "standard", superauto.CodeRoastParam: "quick", superauto.ProductCritiqueParam: "standard"}
	for _, c := range []struct {
		flags   []string
		profile string
		routes  map[string]string // supercode's
		params  map[string]string // supercode's
		sandbox harness.HeadlessSandbox
	}{
		{nil, "", nil, nil, ""},
		{[]string{"--profile", "multi-frontier"}, "multi-frontier", multiFrontierRoutes, deep, ""},
		{[]string{"--profile", "multi-frontier-standard"}, "multi-frontier-standard", multiFrontierRoutes, standard, ""},
		{[]string{"--profile", "review"}, "review", nil, nil, harness.SandboxReadOnly},
		{[]string{"--no-profile"}, "", nil, nil, ""},
	} {
		for _, reg := range superauto.Registrations() {
			entry := reg.Def.Name()
			t.Run(entry+strings.Join(c.flags, " "), func(t *testing.T) {
				got := mustStart(t, nil, entry, c.flags...)
				if got.Profile != c.profile {
					t.Errorf("the run records profile %q, want %q", got.Profile, c.profile)
				}
				routes, params, all := c.routes, c.params, ""
				if entry != superauto.EntrySuperCode {
					routes, params = nil, nil
				}
				if len(routes) > 0 {
					all = "agy"
				}
				if h := labelHarnesses(t, got.LabelRules); !maps.Equal(h, routes) {
					t.Errorf("routes %v, want %v", h, routes)
				}
				if len(got.ModelMap) != 0 {
					t.Errorf("model map %v, want the tiers' own models", got.ModelMap)
				}
				for _, name := range []string{superauto.DesignRoastParam, superauto.CodeRoastParam, superauto.ProductCritiqueParam} {
					if given := slices.Contains(got.Given, name); given != (params != nil) || given && got.Params[name] != params[name] {
						t.Errorf("param %s = %q (given: %t), want %q", name, got.Params[name], given, params[name])
					}
				}
				h := got.Headless
				if h.All != all || h.Sandbox != c.sandbox || !h.SubscriptionOnly {
					t.Errorf("headless %q, sandbox %q, subscription-only %t; want %q, %q, true", h.All, h.Sandbox, h.SubscriptionOnly, all, c.sandbox)
				}
				for _, role := range []string{"code", "roast-code"} {
					if isolated := h.RoleTools[role].MCP.DisablesLoginHome(); isolated != (routes != nil) {
						t.Errorf("role %s without MCP: %t", role, isolated)
					}
				}
			})
		}
	}
}

// Each layer beats every one below it: engine preset, shared user, shared
// project, built-in, own user, own project, flags. judge-cap is set by every
// file and no built-in, design-roast by the built-in too, and the harness
// comes from the engine preset until a layer above names one. Every run names
// the built-in; the shared default still applies below it.
func TestProfileLayerOrder(t *testing.T) {
	layers := []struct {
		name, path, body string
		flags            []string
		// in force once this layer is added to those above it in this list
		cap, roast, codeHarness, roastHarness string
	}{
		{"built-in alone", "", "", nil, "100", "deep", "agy", ""},
		{"engine preset", sharedUser, "default = \"mine\"\n[profiles.mine]\nbase = \"codex\"\n", nil, "100", "deep", "agy", "codex"},
		{"shared user", sharedUser, "default = \"mine\"\n[profiles.mine]\nbase = \"codex\"\nparams = { judge-cap = \"2\" }\nworkflows.supercode.params = { design-roast = \"off\" }\nheadless = { harness = \"claude\" }\n",
			nil, "2", "deep", "agy", "claude"},
		{"shared project", sharedProject, "[profiles.mine]\nbase = \"mine\"\nparams = { judge-cap = \"3\" }\nworkflows.supercode.params = { design-roast = \"off\" }\nheadless = { harness = \"agy\" }\n",
			nil, "3", "deep", "agy", "agy"},
		{"own user", ownUser, "[profiles.multi-frontier]\nbase = \"multi-frontier\"\nparams = { judge-cap = \"4\" }\nworkflows.supercode.params = { design-roast = \"quick\" }\nheadless = { harness = \"claude\" }\n",
			nil, "4", "quick", "claude", "claude"},
		{"own project", ownProject, "[profiles.multi-frontier]\nbase = \"multi-frontier\"\nparams = { judge-cap = \"5\" }\nworkflows.supercode.params = { design-roast = \"standard\" }\nheadless = { harness = \"codex\" }\n",
			nil, "5", "standard", "codex", "codex"},
		{"flags", "", "", []string{"--param", "judge-cap=6", "--headless", "agy"}, "6", "standard", "agy", "agy"},
	}
	files := map[string]string{}
	for _, l := range layers {
		if l.path != "" {
			files[l.path] = l.body
		}
		t.Run(l.name, func(t *testing.T) {
			flags := append([]string{"--profile", "multi-frontier"}, l.flags...)
			code := mustStart(t, files, superauto.EntrySuperCode, flags...)
			if got := []string{code.Params["judge-cap"], code.Params[superauto.DesignRoastParam], code.Headless.All}; !slices.Equal(got, []string{l.cap, l.roast, l.codeHarness}) {
				t.Errorf("supercode: judge-cap, design-roast, harness = %q, want %q", got, []string{l.cap, l.roast, l.codeHarness})
			}
			if h := labelHarnesses(t, code.LabelRules); !maps.Equal(h, multiFrontierRoutes) {
				t.Errorf("routes %v, want the built-in's %v", h, multiFrontierRoutes)
			}
			roast := mustStart(t, files, superauto.EntrySuperRoast, flags...)
			if got := []string{roast.Params["judge-cap"], roast.Headless.All}; !slices.Equal(got, []string{l.cap, l.roastHarness}) {
				t.Errorf("superroast: judge-cap, harness = %q, want %q", got, []string{l.cap, l.roastHarness})
			}
		})
	}
}

// The sandbox cases of the layered-profile contract: a shared preference
// reaches a built-in that leaves sandbox unset and loses to one that sets it,
// and super-code's own files and the flags are above both.
func TestSandboxAcrossLayers(t *testing.T) {
	const shared = "default = \"mine\"\n[profiles.mine.headless]\nsandbox = \"off\"\n"
	const project = "[profiles.mine]\nbase = \"mine\"\nheadless = { sandbox = \"workspace-write\" }\n"
	overlay := func(profile, sandbox string) string {
		return "[profiles." + profile + "]\nbase = \"" + profile + "\"\nheadless = { sandbox = \"" + sandbox + "\" }\n"
	}
	multi, review := []string{"--profile", "multi-frontier"}, []string{"--profile", "review"}
	for name, c := range map[string]struct {
		files map[string]string
		flags []string
		want  harness.HeadlessSandbox
	}{
		"nobody sets it":                        {nil, multi, ""},
		"shared, no built-in":                   {map[string]string{sharedUser: shared}, nil, "off"},
		"shared, built-in unset":                {map[string]string{sharedUser: shared}, multi, "off"},
		"shared project over shared user":       {map[string]string{sharedUser: shared, sharedProject: project}, multi, "workspace-write"},
		"shared, built-in sets it":              {map[string]string{sharedUser: shared, sharedProject: project}, review, "read-only"},
		"own user over the built-in":            {map[string]string{sharedUser: shared, ownUser: overlay("review", "inherit")}, review, "inherit"},
		"own project over own user":             {map[string]string{ownUser: overlay("review", "inherit"), ownProject: overlay("review", "workspace-write")}, review, "workspace-write"},
		"own user over shared, on multi":        {map[string]string{sharedUser: shared, ownUser: overlay("multi-frontier", "inherit")}, multi, "inherit"},
		"flags over everything":                 {map[string]string{sharedUser: shared, ownProject: overlay("review", "inherit")}, append(review, "--headless-sandbox", "danger-full-access"), "danger-full-access"},
		"base none leaves the shared files out": {map[string]string{sharedUser: shared, ownUser: "default = \"alone\"\n[profiles.alone]\nbase = \"none\"\n"}, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := mustStart(t, c.files, superauto.EntrySuperCode, c.flags...)
			if got.Headless.Sandbox != c.want {
				t.Errorf("sandbox %q, want %q", got.Headless.Sandbox, c.want)
			}
			if named := slices.Contains(c.flags, "multi-frontier"); (got.Headless.All == "agy") != named {
				t.Errorf("headless harness %q, multi-frontier named: %t", got.Headless.All, named)
			}
		})
	}
}

// `profiles` lists the files in the order they apply, highest first, and no
// default; --show prints one entry's settings.
func TestProfilesVerbShowsLayersAndBuiltins(t *testing.T) {
	repo := t.TempDir()
	writeProfiles(t, repo, map[string]string{ownProject: "[profiles.review]\nbase = \"review\"\nheadless = { harness = \"claude\" }\n"})
	for _, verb := range [][]string{{"profiles"}, {"wf", "profiles"}} {
		code, out, stderr := runSuperCLI(append(verb, "--workspace", repo, "--json")...)
		if code != 0 {
			t.Fatalf("%q exited %d: %s", verb, code, stderr)
		}
		var cat wf.ProfileCatalog
		if err := json.Unmarshal([]byte(out), &cat); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if cat.Default != "" {
			t.Errorf("default %q from %q, want none", cat.Default, cat.DefaultSource)
		}
		var kinds []string
		for _, src := range cat.Searched {
			kinds = append(kinds, src.Kind)
			want := map[string]string{"workflow-project": "/.super/super-code/profiles.toml", "workflow-user": "/super/super-code/profiles.toml",
				"shared-project": "/.super/profiles.toml", "shared-user": "/super/profiles.toml"}[src.Kind]
			if !strings.HasSuffix(filepath.ToSlash(src.Path), want) || src.Kind == "workflow-builtin" && src.Origin != "super-code" {
				t.Errorf("source %+v, want path %q", src, want)
			}
		}
		if want := []string{"workflow-project", "workflow-user", "workflow-builtin", "shared-project", "shared-user", "engine-builtin"}; !slices.Equal(kinds, want) {
			t.Errorf("sources %q, want %q", kinds, want)
		}
	}
	code, out, stderr := runSuperCLI("profiles", "--workspace", repo, "--show", "review", "--workflow", superauto.EntrySuperRoast, "--json")
	var shown struct{ Headless struct{ All, Sandbox string } }
	if err := json.Unmarshal([]byte(out), &shown); code != 0 || err != nil {
		t.Fatalf("--show exited %d (%v): %s%s", code, err, out, stderr)
	}
	if shown.Headless.All != "claude" || shown.Headless.Sandbox != "read-only" {
		t.Errorf("--show review gives %+v, want the overlay's claude in the built-in's read-only", shown.Headless)
	}
}

// No built-in is a default, whatever else is configured: a user makes one theirs
// in super-code's own file, beside the shared default, and an existing copy of
// an older example there keeps replacing the built-in it is named after.
func TestFilesDecideTheDefault(t *testing.T) {
	const shared = "default = \"mine\"\n[profiles.mine.headless]\nsandbox = \"off\"\n"
	pinned := "default = \"multi-frontier\"\n[profiles.multi-frontier.workflows.supercode]\nmodel_map = [\"@design.harness=claude\", \"@design=opus\"]\n"
	for name, c := range map[string]struct {
		own     string
		profile string
		sandbox harness.HeadlessSandbox
		routes  int
	}{
		"the shared default alone":                     {"", "mine", "off", 0},
		"an overlay is not a default":                  {"[profiles.multi-frontier]\nbase = \"multi-frontier\"\n", "mine", "off", 0},
		"a built-in made the default":                  {"default = \"multi-frontier\"\n", "multi-frontier", "off", 5},
		"default none turns every profile off":         {"default = \"none\"\n", "", "", 0},
		"a copy without base shadows the built-in":     {pinned, "multi-frontier", "off", 2},
		"with base it is an overlay on the built-in's": {strings.Replace(pinned, "[", "[profiles.multi-frontier]\nbase = \"multi-frontier\"\n[", 1), "multi-frontier", "off", 6},
	} {
		t.Run(name, func(t *testing.T) {
			got := mustStart(t, map[string]string{sharedUser: shared, ownUser: c.own}, superauto.EntrySuperCode)
			if got.Profile != c.profile || got.Headless.Sandbox != c.sandbox || len(got.LabelRules) != c.routes {
				t.Errorf("profile %q, sandbox %q, rules %+v; want %q, %q and %d rules", got.Profile, got.Headless.Sandbox, got.LabelRules, c.profile, c.sandbox, c.routes)
			}
		})
	}
}

// The project file super-code read before and the super-workflow paths are not
// read any more: each holds a file no reader would accept.
func TestOldProfilePathsAreIgnored(t *testing.T) {
	const broken = "not toml"
	got := mustStart(t, map[string]string{
		"$repo/.super-code/profiles.toml":      broken,
		"$repo/.super-workflow/profiles.toml":  broken,
		"$config/super-workflow/profiles.toml": broken,
		"$config/super-code/profiles.toml":     broken,
		ownProject:                             "default = \"mine\"\n[profiles.mine]\nparams = { judge-cap = \"7\" }\n",
	}, superauto.EntrySuperCode)
	if got.Params["judge-cap"] != "7" {
		t.Errorf("judge-cap %q, want the new project file's 7", got.Params["judge-cap"])
	}
	// The old path is a real one: the same file at a path that is read is refused.
	if code, stderr, _ := startUnder(t, map[string]string{ownProject: broken}, superauto.EntrySuperCode); code != 2 {
		t.Errorf("a broken file at the project path exited %d, want 2: %s", code, stderr)
	}
}

// docs/profiles.example.toml copied whole to super-code's own user file: every
// profile in it starts every entry, on top of the built-in it names.
func TestExampleProfilesStartEveryEntry(t *testing.T) {
	path, err := filepath.Abs(filepath.Join("..", "..", "..", "docs", "profiles.example.toml"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	example, err := wf.ParseProfileFile(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	if example.Default != "" {
		t.Errorf("the example sets default %q: copying it whole would turn that on", example.Default)
	}
	routes := map[string]map[string]string{
		"multi-frontier":       multiFrontierRoutes,
		"multi-frontier-fable": multiFrontierRoutes,
		"multi-frontier-web":   multiFrontierRoutes,
		"claude-codex":         {"design": "claude", "roast-design": "codex", "roast-code": "codex", "critique": "codex", "code": "claude"},
	}
	if got, want := slices.Sorted(maps.Keys(example.Profiles)), slices.Sorted(maps.Keys(routes)); !slices.Equal(got, want) {
		t.Fatalf("the example has %q, want %q", got, want)
	}
	for name, want := range routes {
		for _, reg := range superauto.Registrations() {
			entry := reg.Def.Name()
			t.Run(name+"/"+entry, func(t *testing.T) {
				got := mustStart(t, map[string]string{ownUser: string(raw)}, entry, "--profile", name)
				if got.Profile != name {
					t.Errorf("the run records profile %q", got.Profile)
				}
				// The one model an example names, on no harness but the one that has it.
				rules := slices.DeleteFunc(got.LabelRules, func(r wf.LabelRule) bool {
					return name == "multi-frontier-fable" && r == (wf.LabelRule{Label: "roast-design", Attr: wf.LabelRuleModel, Value: "fable"})
				})
				routed := labelHarnesses(t, rules)
				if entry != superauto.EntrySuperCode {
					want = nil
				}
				if !maps.Equal(routed, want) {
					t.Errorf("routes %v, want %v", routed, want)
				}
			})
		}
	}
	// Named on the command line, the file still reaches the built-ins by base.
	if got := mustStart(t, nil, superauto.EntrySuperCode, "--profile-file", path, "--profile", "multi-frontier-web"); got.Headless.RoleTools["critique"].MinMCPTools["chrome-devtools"] != 1 || len(got.LabelRules) < len(multiFrontierRoutes) {
		t.Errorf("--profile-file resolved %+v, %+v", got.LabelRules, got.Headless)
	}
}

// Where runDefaults places children is read from the profile the engine then
// runs under, whichever layer it comes from: a built-in, one overridden from
// super-code's own file, one a shared file cannot override. A one-state
// definition stands in for the supercode entry so that its run can end.
func TestPlacementFollowsTheResolvedProfile(t *testing.T) {
	type (
		Start struct{}
		End   struct{}
	)
	d := wf.New(superauto.EntrySuperCode)
	slug := d.Param("slug")
	d.RunKey(slug)
	start := wf.NewCompute[Start, bool](d, func(wf.Ctx) (bool, error) { return true, nil })
	end := wf.NewTerminal[End](d, wf.Success)
	next := start.To(end, "done")
	start.Route(func(bool, wf.Ctx) wf.Edge[Start] { return next }, next)
	cfg := config()
	cfg.Defs = []wf.Registration{{Def: d}}
	// Children in seats of their own.
	cfg.BuiltinProfiles = wf.MustParseProfileFile("test", []byte("default = \"apart\"\n[profiles.apart.headless]\nenv_set = { "+childVar+" = \"0\" }\n"))

	bin := t.TempDir()
	writeHerdrThreads(t, bin, doctorMessaging)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(seatNameVar, "boss")

	const together = "headless = { env_set = { " + childVar + " = \"1\" } }\n"
	for name, c := range map[string]struct {
		files map[string]string
		flags []string
		want  string // the handle variable
	}{
		"built-in":            {nil, nil, seatNameVar},
		"shared under it":     {map[string]string{sharedUser: "default = \"mine\"\n[profiles.mine]\n" + together}, nil, seatNameVar},
		"own user over it":    {map[string]string{ownUser: "[profiles.apart]\nbase = \"apart\"\n" + together}, nil, childLabelVar},
		"own project over it": {map[string]string{ownProject: "[profiles.apart]\nbase = \"apart\"\n" + together}, nil, childLabelVar},
		"no profile":          {nil, []string{"--no-profile"}, childLabelVar},
	} {
		t.Run(name, func(t *testing.T) {
			ws, state := t.TempDir(), filepath.Join(t.TempDir(), "state")
			writeProfiles(t, ws, c.files)
			call := func(want int, args ...string) string {
				t.Helper()
				var out, er bytes.Buffer
				if code := cli(cfg, args, &out, &er); code != want {
					t.Fatalf("%v exited %d, want %d: %s%s", args, code, want, out.String(), er.String())
				}
				return strings.TrimSpace(out.String())
			}
			run := func(more ...string) string {
				t.Helper()
				id := call(0, slices.Concat([]string{"run", superauto.EntrySuperCode, "--workspace", ws, "--state-dir", state, "--param", "slug=x", "--harness", "claude"}, c.flags, more)...)
				if h := startedData(t, state, id).Headless; h == nil || h.HandleEnv != c.want {
					t.Errorf("run %q stored %+v, want handle variable %s", more, h, c.want)
				}
				return id
			}
			ended := run()
			call(7, "wf", "next", "--state-dir", state, "0") // the run ends
			if len(c.flags) == 0 {
				if id := run("--profile", "apart"); id == ended {
					t.Errorf("run on the ended run %s attached it, want a successor", ended)
				}
			}
		})
	}
}
