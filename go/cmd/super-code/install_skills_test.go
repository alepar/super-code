package main

// Owns: the guard that install manages ONLY the super-code and super-roast
// driver skills under each harness skills directory, plus .super-code/assets/
// and rules/git-authority, with no upstream superpowers/brainstorming dependencies.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/superauto"
)

// externalSkills are skill names the docs/prompts mention that install does not ship,
// each with why no step needs it.
var externalSkills = map[string]string{
	"deep-research": "named only to say a dispatched agent cannot use it",
}

// skillNameRe matches the forms that name a skill outright: a legacy plugin-qualified
// name, or a backticked name followed by "skill".
var skillNameRe = regexp.MustCompile("superpowers:([a-z][a-z0-9-]*)|`([a-z][a-z0-9-]*)` skill")

func TestInstallManagesOnlyDriverSkillsAndAssets(t *testing.T) {
	b, ok := superauto.Build()
	if !ok {
		t.Fatal("no build checkout: the skills are read from <checkout>/skills")
	}
	repo := t.TempDir()
	if _, err := installInto(repo, fakeExe(t), b.SkillsDir); err != nil {
		t.Fatal(err)
	}
	managed := map[string]bool{}
	for _, d := range driverSkills {
		managed[d.Skill] = true
		for _, dir := range skillDirs {
			raw, err := os.ReadFile(filepath.Join(repo, dir, d.Skill, "SKILL.md"))
			if err != nil {
				t.Errorf("%s/%s/SKILL.md is not installed: %v", dir, d.Skill, err)
				continue
			}
			if name, _ := driverFrontmatterName(string(raw)); name != d.Skill {
				t.Errorf("%s/%s/SKILL.md advertises the name %q, not %q", dir, d.Skill, name, d.Skill)
			}
		}
	}
	for _, dir := range skillDirs {
		entries, err := os.ReadDir(filepath.Join(repo, dir))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range entries {
			got = append(got, e.Name())
		}
		slices.Sort(got)
		if !slices.Equal(got, []string{"super-code", "super-roast"}) {
			t.Errorf("%s holds %v, want [super-code super-roast]", dir, got)
		}
	}
	invoking := map[string]string{}
	for _, dir := range skillDirs {
		_ = filepath.WalkDir(filepath.Join(repo, dir), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".md") {
				rel, _ := filepath.Rel(repo, p)
				invoking[rel] = p
			}
			return err
		})
	}
	for _, d := range driverSkills {
		matches, _ := filepath.Glob(filepath.Join(b.SkillsDir, d.Skill, "*prompt*.md"))
		for _, p := range append(matches, filepath.Join(b.SkillsDir, d.Skill, "SKILL.md")) {
			rel, _ := filepath.Rel(b.SkillsDir, p)
			invoking["skills root: "+rel] = p
		}
	}
	for shown, p := range invoking {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range skillNameRe.FindAllSubmatch(raw, -1) {
			switch n := string(m[2]); {
			case len(m[1]) > 0:
				t.Errorf("%s invokes legacy %s", shown, m[0])
			case !managed[n] && externalSkills[n] == "":
				t.Errorf("%s invokes uninstalled skill %q", shown, n)
			}
		}
	}
}

// driverFrontmatterName is the name a SKILL.md's frontmatter advertises.
func driverFrontmatterName(raw string) (string, bool) {
	body, ok := strings.CutPrefix(raw, "---\n")
	head, _, ok2 := strings.Cut(body, "\n---\n")
	if !ok || !ok2 {
		return "", false
	}
	for _, l := range strings.Split(head, "\n") {
		if v, ok := strings.CutPrefix(l, "name: "); ok {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}
