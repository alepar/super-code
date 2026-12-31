package supercode

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"
)

func TestEmbeddedVersionMatchesManifests(t *testing.T) {
	t.Parallel()
	if Version == "" {
		t.Fatal("Version is empty")
	}
	for _, rel := range []string{
		".claude-plugin/plugin.json",
		".codex-plugin/plugin.json",
		"package.json",
	} {
		raw, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		var manifest struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("unmarshal %s: %v", rel, err)
		}
		if manifest.Version != Version {
			t.Errorf("%s version = %q, want embedded Version %q", rel, manifest.Version, Version)
		}
	}
}

func TestMustVersionPanicsOnInvalidInput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"malformed JSON", "{not-json"},
		{"missing version", `{"name":"super-code"}`},
		{"whitespace version", `{"version":"   "}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("mustVersion(%q) did not panic", tc.raw)
				}
			}()
			_ = mustVersion([]byte(tc.raw))
		})
	}
}

func TestAssetsFSContainsExactRuntimeSubset(t *testing.T) {
	t.Parallel()
	want := []string{
		"skills/scratch.tmpl.md",
		"skills/super-code/SKILL.md",
		"skills/super-code/critique-profiles/agent-skill.md",
		"skills/super-code/critique-profiles/cli.md",
		"skills/super-code/critique-profiles/docs.md",
		"skills/super-code/critique-profiles/library-sdk.md",
		"skills/super-code/critique-profiles/tui.md",
		"skills/super-code/critique-profiles/web-pwa.md",
		"skills/super-code/design-prompt.tmpl.md",
		"skills/super-code/design-step-back-prompt.tmpl.md",
		"skills/super-code/elevate-design-lenses.tmpl.md",
		"skills/super-code/elevate-design-prompt.tmpl.md",
		"skills/super-code/orient-prompt.tmpl.md",
		"skills/super-code/product-critique-prompt.tmpl.md",
		"skills/super-code/rebase-fix-prompt.tmpl.md",
		"skills/super-code/scripts/handoff",
		"skills/super-code/scripts/stop-run-processes",
		"skills/super-code/spec-explore-prompt.tmpl.md",
		"skills/super-code/spec-oracle-adjudicate-prompt.tmpl.md",
		"skills/super-code/spec-oracle-prompt.tmpl.md",
		"skills/super-code/step-back-prompt.tmpl.md",
		"skills/super-code/task-recover-prompt.tmpl.md",
		"skills/super-code/task-worker-prompt.tmpl.md",
		"skills/super-code/test-bound.tmpl.md",
		"skills/super-code/verify-recover-prompt.tmpl.md",
		"skills/super-roast/SKILL.md",
		"skills/super-roast/decline-judge-prompt.tmpl.md",
		"skills/super-roast/dedupe-prompt.tmpl.md",
		"skills/super-roast/explore-prompt.tmpl.md",
		"skills/super-roast/identity-judge-prompt.tmpl.md",
		"skills/super-roast/judge-seat-common.tmpl.md",
		"skills/super-roast/judge-seat-prompts.tmpl.md",
		"skills/super-roast/scout-prompt.tmpl.md",
		"skills/super-roast/test-diff-audit-prompt.tmpl.md",
	}
	slices.Sort(want)

	for _, rel := range want {
		raw, err := fs.ReadFile(AssetsFS, rel)
		if err != nil {
			t.Errorf("ReadFile(%s): %v", rel, err)
			continue
		}
		if len(raw) == 0 {
			t.Errorf("embedded %s is empty", rel)
		}
	}

	var got []string
	err := fs.WalkDir(AssetsFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		got = append(got, p)
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir(AssetsFS): %v", err)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("AssetsFS files:\ngot  %v\nwant %v", got, want)
	}

	excluded := []string{
		"package.json",
		"skills/super-code/MAINTENANCE.md",
		"skills/super-code/agents/openai.yaml",
		"skills/super-code/coordinator-card.md",
		"skills/super-code/scripts/assembled-size",
		"skills/super-code/scripts/context-preflight",
		"skills/super-code/scripts/import-trees",
		"skills/super-code/scripts/remove-task-worktree",
		"skills/super-code/scripts/run-marker",
		"skills/super-code/scripts/super-code",
		"skills/super-code/task-coverage.md",
		"skills/super-code/trigger-micro-test.md",
		"skills/super-roast/agents/openai.yaml",
		"skills/super-roast/lens-rosters.md",
		"skills/super-roast/super-roast-workflow.md",
	}
	for _, rel := range excluded {
		if _, err := fs.Stat(AssetsFS, rel); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("AssetsFS unexpectedly contains excluded file %s (err=%v)", rel, err)
		}
	}
}
