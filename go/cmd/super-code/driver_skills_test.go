package main

// Owns: the structural contract of every driver SKILL.md (TestDriverSkills).
// Does not: assert coordinator prose; the binary owns the procedure.

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	supercode "github.com/alepar/super-code"
	"github.com/alepar/super-code/go/superauto"
)

// driverFrontmatter parses the name and description of a driver SKILL.md and
// fails on any other frontmatter key.
func driverFrontmatter(t *testing.T, raw string) (name, desc string) {
	t.Helper()
	body, ok := strings.CutPrefix(raw, "---\n")
	head, _, ok2 := strings.Cut(body, "\n---\n")
	if !ok || !ok2 {
		t.Fatalf("no frontmatter block:\n%s", raw)
	}
	for _, l := range strings.Split(head, "\n") {
		k, v, _ := strings.Cut(l, ": ")
		switch k {
		case "name":
			name = v
		case "description":
			desc = v
		default:
			t.Errorf("unexpected frontmatter line %q", l)
		}
	}
	return name, desc
}

// indentedBlocks is the text of the indented (code) lines of a SKILL.md.
func indentedBlocks(text string) string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "    ") {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

var superRunRe = regexp.MustCompile(`super-code run (?:--help )?([A-Za-z0-9_-]+)`)

func TestDriverSkills(t *testing.T) {
	repoSkillsDir := filepath.Join("..", "..", "..", "skills")
	registered := map[string]bool{}
	required := map[string][]string{} // entry -> Required param names
	for _, r := range superauto.Registrations() {
		registered[r.Def.Name()] = true
		for _, p := range r.Params {
			if p.Required {
				required[r.Def.Name()] = append(required[r.Def.Name()], p.Name)
			}
		}
	}
	for _, d := range driverSkills {
		t.Run(d.Skill, func(t *testing.T) {
			raw, err := fs.ReadFile(supercode.AssetsFS, "skills/"+d.Skill+"/SKILL.md")
			if err != nil {
				t.Fatal(err)
			}
			diskPath := filepath.Join(repoSkillsDir, d.Skill, "SKILL.md")
			onDisk, err := os.ReadFile(diskPath)
			if err != nil {
				t.Fatalf("read on-disk %s: %v", diskPath, err)
			}
			if !bytes.Equal(raw, onDisk) {
				t.Errorf("embedded skills/%s/SKILL.md differs from on-disk %s", d.Skill, diskPath)
			}
			text := string(raw)
			name, desc := driverFrontmatter(t, text)
			if name != d.Skill {
				t.Errorf("frontmatter name %q, want %q", name, d.Skill)
			}
			if len(desc) < 40 || len(desc) > 1024 || strings.Contains(desc, ": ") {
				t.Errorf("description of %d chars (want 40-1024) or contains ': ': %q", len(desc), desc)
			}
			if n := strings.Count(text, "\n"); n > 70 {
				t.Errorf("%d lines, want at most 70", n)
			}
			for _, want := range []string{
				"skills/super-code/scripts/super-code run " + d.Entry,
				"next --state-dir .super-code/state/" + d.Entry,
				"run --help " + d.Entry,
				"wf status",
				"runs/<run id>/",
				"## When to use",
				"## Resume",
			} {
				if !strings.Contains(text, want) {
					t.Errorf("lacks %q", want)
				}
			}
			if d.Entry == superauto.EntrySuperCode {
				if !strings.Contains(text, "## Done and stops") || !strings.Contains(text, "ended line (exit 7)") {
					t.Error("Done and stops must define completion by the ended line (exit 7)")
				}
				if !strings.Contains(text, "`"+superauto.HandbackPath+"`") {
					t.Errorf("does not point the coordinator at %s", superauto.HandbackPath)
				}
				if !strings.Contains(text, "--param "+superauto.CoordinatorParam+"=") ||
					!strings.Contains(text, "--param "+superauto.CoordinatorSourceParam+"=") {
					t.Errorf("lacks --param %s / --param %s handoff flags", superauto.CoordinatorParam, superauto.CoordinatorSourceParam)
				}
			}
			for _, p := range required[d.Entry] {
				if !strings.Contains(text, "--param "+p+"=") {
					t.Errorf("the run command lacks required --param %s=", p)
				}
			}
			if strings.Contains(indentedBlocks(text), "skillsRoot") {
				t.Error("a run block names skillsRoot")
			}
			for _, m := range superRunRe.FindAllStringSubmatch(text, -1) {
				if !registered[m[1]] {
					t.Errorf("`super-code run %s` names no registered entry", m[1])
				}
			}
			for _, bad := range []string{"SKILL.md", "§"} {
				if strings.Contains(text, bad) {
					t.Errorf("contains %q", bad)
				}
			}
		})
	}
}
