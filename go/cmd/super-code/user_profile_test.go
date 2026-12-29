package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/wf"
)

// The user's profiles come from the first of super-code's own file, the shared
// one and the legacy one, used whole: by `profiles`, by a run, by the child
// placement runDefaults reads from that same profile, and by a successor run.
// The wiring is config()'s; a one-state definition stands in for the supercode
// entry so that its run can end.
func TestUserProfileFilePrecedence(t *testing.T) {
	files := []string{"super/super-code/profiles.toml", "super/profiles.toml", "super-workflow/profiles.toml"}
	names := []string{"own", "shared", "legacy"}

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

	bin := t.TempDir()
	writeHerdrThreads(t, bin, doctorMessaging)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(seatNameVar, "boss")

	for first := range files {
		for _, root := range []string{"XDG_CONFIG_HOME", "HOME"} {
			t.Run(names[first]+" under "+root, func(t *testing.T) {
				home := t.TempDir()
				configDir := home
				t.Setenv(root, home)
				if root == "HOME" {
					t.Setenv("XDG_CONFIG_HOME", "")
					configDir = filepath.Join(home, ".config")
				}
				// Only the file in force drops the herdr variables, so a placement
				// read from one after it is another placement.
				for i := first; i < len(files); i++ {
					body := fmt.Sprintf("default = %q\n[profiles.%s]\n", names[i], names[i])
					if i == first {
						body += fmt.Sprintf("[profiles.%s.headless]\nenv_drop = [\"HERDR_*\"]\n", names[i])
					}
					path := filepath.Join(configDir, files[i])
					if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(body), 0o644)); err != nil {
						t.Fatal(err)
					}
				}
				want := filepath.Join(configDir, files[first])
				ws, state := t.TempDir(), filepath.Join(t.TempDir(), "state")
				call := func(wantCode int, args ...string) (stdout, stderr string) {
					t.Helper()
					var out, er bytes.Buffer
					if code := cli(cfg, args, &out, &er); code != wantCode {
						t.Fatalf("%v exited %d, want %d: %s%s", args, code, wantCode, out.String(), er.String())
					}
					return strings.TrimSpace(out.String()), er.String()
				}

				listed, _ := call(0, "profiles", "--workspace", ws, "--json")
				var cat wf.ProfileCatalog
				if err := json.Unmarshal([]byte(listed), &cat); err != nil {
					t.Fatalf("%v\n%s", err, listed)
				}
				if len(cat.Searched) == 0 || cat.Searched[0] != (wf.ProfileSource{Kind: "user", Path: want, Exists: true}) ||
					cat.Default != names[first] || len(cat.Profiles) != 1 || cat.Profiles[0].Name != names[first] {
					t.Errorf("profiles lists %+v, want only %q of %s", cat, names[first], want)
				}

				run := func(more ...string) string {
					t.Helper()
					id, notes := call(0, append([]string{"run", superauto.EntrySuperCode, "--workspace", ws, "--state-dir", state, "--param", "slug=x", "--harness", "claude"}, more...)...)
					if note := fmt.Sprintf("using profile %q (user: %s)", names[first], want); !strings.Contains(notes, note) {
						t.Errorf("run %v said %q, want %q", more, notes, note)
					}
					recs, err := wf.ReadJournal(state, wf.RunID(id))
					if err != nil || len(recs) == 0 {
						t.Fatalf("reading the journal of %s: %v", id, err)
					}
					var started wf.RunStartedData
					if err := json.Unmarshal(recs[0].Data, &started); err != nil {
						t.Fatal(err)
					}
					if h := started.Headless; h == nil || h.HandleEnv != seatNameVar || len(h.EnvSet) != 0 || !slices.Contains(h.EnvDrop, "HERDR_*") {
						t.Errorf("run %v stored %+v, want the named placement with the profile's drop", more, h)
					}
					return id
				}
				ended := run()
				call(7, "wf", "next", "--state-dir", state, "0") // the run ends
				if id := run("--profile", names[first]); id == ended {
					t.Errorf("run on the ended run %s attached it, want a successor", ended)
				}
				// The files after the one in force are not merged in.
				for _, ignored := range names[first+1:] {
					if _, refusal := call(2, "run", superauto.EntrySuperCode, "--workspace", ws, "--state-dir", state, "--param", "slug=y", "--harness", "claude", "--profile", ignored); !strings.Contains(refusal, "unknown profile") {
						t.Errorf("--profile %s: %q, want it unknown", ignored, refusal)
					}
				}
			})
		}
	}
}

// Every profile of the shipped example starts a run of every entry. The
// settings are supercode's: its runs get the routing, params and headless
// children the profile describes, and a standalone superroast, whose
// definition has none of those labels and params, keeps its own defaults.
func TestExampleProfilesStartEveryEntry(t *testing.T) {
	example, err := filepath.Abs(filepath.Join("..", "..", "..", "docs", "profiles.example.toml"))
	if err != nil {
		t.Fatal(err)
	}
	code, listed, stderr := runSuperCLI("profiles", "--profile-file", example, "--json")
	if code != 0 {
		t.Fatalf("profiles exited %d: %s", code, stderr)
	}
	var cat wf.ProfileCatalog
	if err := json.Unmarshal([]byte(listed), &cat); err != nil {
		t.Fatalf("%v\n%s", err, listed)
	}
	if len(cat.Profiles) == 0 {
		t.Fatal("the example has no profiles")
	}
	_, routing, err := wf.ParseModelMapSpec(
		"@design.harness=agy", "@design=gemini-4-neon-high",
		"@roast-design.harness=claude", "@roast-design=claude-fable-5-2",
		"@roast-code.harness=codex", "@roast-code=gpt-6.2-sol",
		"@critique.harness=codex", "@critique=gpt-6.3-astra",
		"@code.harness=agy", "@code=gemini-4-carbon-high",
	)
	if err != nil {
		t.Fatal(err)
	}
	profileParams := []string{"design-roast", "code-roast", "product-critique"}

	for _, p := range cat.Profiles {
		for _, reg := range superauto.Registrations() {
			entry := reg.Def.Name()
			t.Run(p.Name+"/"+entry, func(t *testing.T) {
				state := filepath.Join(t.TempDir(), "state")
				args := []string{"run", entry, "--profile-file", example, "--profile", p.Name,
					"--workspace", gitRepo(t, false), "--state-dir", state, "--harness", "claude"}
				for _, kv := range entryRunParams[entry] {
					args = append(args, "--param", kv)
				}
				code, id, stderr := runSuperCLI(args...)
				if code != 0 {
					t.Fatalf("run exited %d: %s", code, stderr)
				}
				recs, err := wf.ReadJournal(state, wf.RunID(strings.TrimSpace(id)))
				if err != nil || len(recs) == 0 {
					t.Fatalf("reading the journal of %s: %v", id, err)
				}
				var started wf.RunStartedData
				if err := json.Unmarshal(recs[0].Data, &started); err != nil {
					t.Fatal(err)
				}
				if started.Profile != p.Name {
					t.Errorf("the run records profile %q, want %q", started.Profile, p.Name)
				}
				var wantRules []wf.LabelRule
				wantAll := ""
				if entry == superauto.EntrySuperCode {
					wantRules, wantAll = routing, "agy"
				}
				if !slices.Equal(started.LabelRules, wantRules) {
					t.Errorf("label rules %+v, want %+v", started.LabelRules, wantRules)
				}
				all := ""
				if started.Headless != nil {
					all = started.Headless.All
				}
				if all != wantAll {
					t.Errorf("headless harness %q, want %q", all, wantAll)
				}
				for _, name := range profileParams {
					if got := slices.Contains(started.Given, name); got != (entry == superauto.EntrySuperCode) {
						t.Errorf("param %s given: %t (%q)", name, got, started.Params[name])
					}
				}
			})
		}
	}
}
