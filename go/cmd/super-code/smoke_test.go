package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	supercode "github.com/alepar/super-code"
	"github.com/alepar/super/wf"
)

// superRun runs the built binary with HOME and every XDG dir under home, so
// nothing it starts touches the real home directory.
func superRun(t *testing.T, bin, home, dir string, args ...string) (stdout, stderr string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+home+"/c", "XDG_DATA_HOME="+home+"/d",
		"XDG_STATE_HOME="+home+"/s", "XDG_CACHE_HOME="+home+"/ca")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %s: %v\nstdout:\n%s\nstderr:\n%s", bin, strings.Join(args, " "), err, out.String(), errb.String())
	}
	return out.String(), errb.String()
}

// TestConfigurationSmoke is the shipped path end to end: a plain `go build` of
// cmd/super-code, `super-code install` with no --skills-root, embedded runtime
// assets (no --skills-root on eval tinycalc prepare), and an offline supercode
// start whose first agent state binds the embedded orient prompt.
func TestConfigurationSmoke(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the super binary")
	}
	for _, tool := range []string{"git", "bd"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH", tool)
		}
	}
	// setup's binary is the plain `go build` of this package, and TestMain
	// already isolated the process environment.
	bin := setup(t)
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}

	// Install with no --skills-root: the drivers come from embedded AssetsFS.
	repo := filepath.Join(tmp, "repo")
	superRun(t, bin, home, tmp, "run", "--help", "supercode") // the binary starts at all
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	superRun(t, bin, home, tmp, "install", "--into", repo)
	for _, d := range driverSkills {
		want, err := fs.ReadFile(supercode.AssetsFS, "skills/"+d.Skill+"/SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range skillDirs {
			got, err := os.ReadFile(filepath.Join(repo, dir, d.Skill, "SKILL.md"))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s/%s/SKILL.md differs from embedded skills/%s/SKILL.md", dir, d.Skill, d.Skill)
			}
		}
	}
	ignore, err := os.ReadFile(filepath.Join(repo, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(ignore), "\n")
	for _, entry := range []string{".super-code/bin/", ".super-code/assets/", ".super-code/state/", ".worktrees/"} {
		if !slices.Contains(lines, entry) {
			t.Errorf(".gitignore lacks %q:\n%s", entry, ignore)
		}
	}

	// The CLI exposes the asset override separately from run parameters.
	help, _ := superRun(t, bin, home, tmp, "run", "--help", "supercode")
	if !strings.Contains(help, "-assets") {
		t.Fatalf("run help lacks --assets override:\n%s", help)
	}
	if regexp.MustCompile(`(?m)^\s*skillsRoot\s+`).MatchString(help) {
		t.Fatalf("run help still lists skillsRoot as a parameter:\n%s", help)
	}

	// An offline supercode start: the first agent state binds the embedded
	// orient prompt with no --skills-root needed.
	evalDir := filepath.Join(tmp, "eval")
	superRun(t, bin, home, tmp, "eval", "tinycalc", "prepare", "--super-bin", bin, "--dir", evalDir)
	state := evalDir + ".state"
	next, _ := superRun(t, bin, home, evalDir, "wf", "next", "--state-dir", state, "1", "--json")
	var offers []wf.Instruction
	if err := json.Unmarshal([]byte(next), &offers); err != nil || len(offers) != 1 {
		t.Fatalf("handout: %s %v", next, err)
	}
	const unit = "OrientScope#1"
	if !strings.Contains(next, `"state": "OrientScope"`) || !strings.Contains(next, unit) {
		t.Fatalf("the first agent state is not OrientScope:\n%s", next)
	}
	// The models verb names the flag, the tiers, the labels and the harness discovery hints.
	if out, _ := superRun(t, bin, home, tmp, "models", "supercode"); !strings.Contains(out, "--model-map <entry>[,<entry>...] (repeatable)") || !strings.Contains(out, "  standard ") || !strings.Contains(out, "@verify") || !strings.Contains(out, "Model discovery by harness:") {
		t.Errorf("super-code models supercode:\n%s", out)
	}
	superRun(t, bin, home, evalDir, "wf", "dev", "started", "--state-dir", state, unit,
		"--harness", "smoke", "--session", "s1", "--agent", "a1", "--transcript", filepath.Join(tmp, "transcript"))
	// The full rendered prompt (--json); the child is shown one page under
	// 2 KB that names the body file holding it (E1).
	fetched, _ := superRun(t, bin, home, evalDir, "wf", "prompt", "--state-dir", state, "--claim", handedClaim(t, offers[0]), "--json")
	var fetch wf.PromptFetch
	if err := json.Unmarshal([]byte(fetched), &fetch); err != nil {
		t.Fatalf("wf prompt --json: %v\n%s", err, fetched)
	}
	prompt := fetch.Prompt
	if len(fetch.Delivered) > 2048 || !strings.Contains(fetch.Delivered, "/prompt.md\n") {
		t.Errorf("wf prompt did not deliver one page naming the body file (%d bytes):\n%s", len(fetch.Delivered), fetch.Delivered)
	}

	const promptFile = "skills/super-code/orient-prompt.tmpl.md"
	raw, err := fs.ReadFile(supercode.AssetsFS, promptFile)
	if err != nil {
		t.Fatalf("the embedded prompt is missing: %v", err)
	}
	// The template's scope section opening line appears in the bound prompt.
	const wantHeading = "# Pre-design orientation & prior-art discovery (`OrientScope`)"
	if !strings.Contains(string(raw), wantHeading) {
		t.Fatalf("unexpected opening of %s:\n%s", promptFile, string(raw))
	}
	prompt = strings.TrimPrefix(prompt, wf.RulesForAnyAgent+"\n\n")
	if !strings.Contains(prompt, wantHeading) {
		t.Errorf("the bound prompt does not carry %q from %s:\n%.400s", wantHeading, promptFile, prompt)
	}
}
