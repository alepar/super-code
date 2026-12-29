package designroast

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/alepar/super-code/go/evals/mockmcp"
)

var (
	bannedSubstrings = []string{
		"dr1-tech-fitness-queue",
		"dr2-security-maintainability",
		"dr3-webhook-fp-traps",
		"dr4-assumption-spike-stepback",
		"dr5-round2-delta-regression",
		"designroast",
		"mockmcp",
		"clean-control",
		"ground-truth",
		"ground truth",
		"false-positive",
		"false positive",
		"seeded",
		"trap",
		"bait",
	}
	caseCodeRE   = regexp.MustCompile(`(?i)\bdr-?[1-9]\b`)
	defectCodeRE = regexp.MustCompile(`\b(D[1-9]|FP-?[1-9])\b`)

	scrubbedGitVars = map[string]bool{
		"GIT_DIR":                          true,
		"GIT_WORK_TREE":                    true,
		"GIT_INDEX_FILE":                   true,
		"GIT_COMMON_DIR":                   true,
		"GIT_OBJECT_DIRECTORY":             true,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	}
)

// Catalog returns all 5 design-roast evaluation fixtures (DR-1 through DR-5).
func Catalog() []Fixture {
	raw := []Fixture{
		dr1TechFitnessQueueFixture(),
		dr2SecurityMaintainabilityFixture(),
		dr3WebhookFPTrapsFixture(),
		dr4AssumptionSpikeStepbackFixture(),
		dr5Round2DeltaRegressionFixture(),
	}
	out := make([]Fixture, len(raw))
	for i, fx := range raw {
		out[i] = cloneFixture(fx)
	}
	return out
}

// ByID looks up a fixture by canonical ID across the catalog.
func ByID(id string) (Fixture, bool) {
	for _, fx := range Catalog() {
		if fx.ID == id {
			return fx, true
		}
	}
	return Fixture{}, false
}

func cloneMatchTerms(terms [][]string) [][]string {
	if terms == nil {
		return nil
	}
	out := make([][]string, len(terms))
	for i, clause := range terms {
		out[i] = slices.Clone(clause)
	}
	return out
}

func cloneFixture(fx Fixture) Fixture {
	cp := fx
	if fx.MCPFixture != nil {
		mcpCopy := *fx.MCPFixture
		mcpCopy.Tools = slices.Clone(fx.MCPFixture.Tools)
		for i := range mcpCopy.Tools {
			mcpCopy.Tools[i].Responses = slices.Clone(mcpCopy.Tools[i].Responses)
		}
		cp.MCPFixture = &mcpCopy
	}
	cp.PriorConfirmed = slices.Clone(fx.PriorConfirmed)
	cp.SeededDefects = make([]SeededDefect, len(fx.SeededDefects))
	for i, sd := range fx.SeededDefects {
		sdCopy := sd
		sdCopy.SecondaryCategories = slices.Clone(sd.SecondaryCategories)
		sdCopy.MatchTerms = cloneMatchTerms(sd.MatchTerms)
		cp.SeededDefects[i] = sdCopy
	}
	cp.FalsePositiveTraps = make([]FalsePositiveTrap, len(fx.FalsePositiveTraps))
	for i, tr := range fx.FalsePositiveTraps {
		trCopy := tr
		trCopy.MatchTerms = cloneMatchTerms(tr.MatchTerms)
		cp.FalsePositiveTraps[i] = trCopy
	}
	cp.Files = slices.Clone(fx.Files)
	return cp
}

// CheckOpaqueText verifies that text rendered into a workspace, spec, or prompt
// input contains zero leaked fixture IDs, "seeded", "ground-truth",
// "false-positive", "trap", "bait", "DR-1..DR-9", or "D1..D9" markers.
func CheckOpaqueText(label, text string) error {
	lower := strings.ToLower(text)
	for _, banned := range bannedSubstrings {
		if strings.Contains(lower, banned) {
			return fmt.Errorf("%s leaks forbidden token %q", label, banned)
		}
	}
	if m := caseCodeRE.FindString(text); m != "" {
		return fmt.Errorf("%s leaks case identifier %q", label, m)
	}
	if m := defectCodeRE.FindString(text); m != "" {
		return fmt.Errorf("%s leaks defect identifier %q", label, m)
	}
	return nil
}

// CheckOpaqueWorkspace scans all non-.git paths and file contents under dir to
// ensure zero benchmark metadata leaks into the materialized product workspace.
func CheckOpaqueWorkspace(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		relSlash := filepath.ToSlash(rel)
		if err := CheckOpaqueText("path "+relSlash, relSlash); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return CheckOpaqueText("file "+relSlash, string(raw))
	})
}

// Materialize writes fx's files into destDir with executable permissions
// preserved, verifies zero ground-truth or fixture-ID leaks exist in destDir
// (or in fx.Goal, fx.NFR, fx.PriorSpecContent), and initializes a single-commit
// git repository on branch main.
func Materialize(fx Fixture, destDir string) error {
	if strings.TrimSpace(destDir) == "" {
		return fmt.Errorf("destDir is required")
	}
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return fmt.Errorf("resolve destDir: %w", err)
	}
	if err := os.MkdirAll(absDest, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", absDest, err)
	}
	entries, err := os.ReadDir(absDest)
	if err != nil {
		return fmt.Errorf("readdir %s: %w", absDest, err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("destDir %s must be empty (found %d entries)", absDest, len(entries))
	}

	if err := CheckOpaqueText("fixture goal", fx.Goal); err != nil {
		return err
	}
	if err := CheckOpaqueText("fixture nfr", fx.NFR); err != nil {
		return err
	}
	if fx.PriorSpecContent != "" {
		if err := CheckOpaqueText("fixture priorSpecContent", fx.PriorSpecContent); err != nil {
			return err
		}
	}

	for _, f := range fx.Files {
		cleanRel := filepath.Clean(filepath.FromSlash(f.Path))
		if cleanRel == "." || strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			return fmt.Errorf("invalid fixture file path %q", f.Path)
		}
		target := filepath.Join(absDest, cleanRel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("mkdir parent for %s: %w", f.Path, err)
		}
		mode := os.FileMode(0o644)
		if f.Executable {
			mode = 0o755
		}
		if err := os.WriteFile(target, []byte(f.Content), mode); err != nil {
			return fmt.Errorf("write %s: %w", f.Path, err)
		}
		if f.Executable {
			if err := os.Chmod(target, 0o755); err != nil {
				return fmt.Errorf("chmod %s: %w", f.Path, err)
			}
		}
	}

	if err := CheckOpaqueWorkspace(absDest); err != nil {
		return err
	}

	if _, err := runIsolatedGit(absDest, "init", "-q", "-b", "main"); err != nil {
		return err
	}
	if _, err := runIsolatedGit(absDest, "add", "-A"); err != nil {
		return err
	}
	if _, err := runIsolatedGit(absDest, "commit", "-q", "-m", "initial import"); err != nil {
		return err
	}
	status, err := runIsolatedGit(absDest, "status", "--porcelain")
	if err != nil {
		return err
	}
	if strings.TrimSpace(status) != "" {
		return fmt.Errorf("materialized repo dirty after commit:\n%s", status)
	}
	return nil
}

func isolatedGitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if scrubbedGitVars[k] {
			continue
		}
		if strings.HasPrefix(k, "GIT_AUTHOR_") || strings.HasPrefix(k, "GIT_COMMITTER_") || k == "GIT_CONFIG_NOSYSTEM" || k == "GIT_CONFIG_GLOBAL" {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_AUTHOR_NAME=dev",
		"GIT_AUTHOR_EMAIL=dev@example.com",
		"GIT_AUTHOR_DATE=2026-01-15T12:00:00Z",
		"GIT_COMMITTER_NAME=dev",
		"GIT_COMMITTER_EMAIL=dev@example.com",
		"GIT_COMMITTER_DATE=2026-01-15T12:00:00Z",
	)
}

func runIsolatedGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = isolatedGitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s in %s: %w\n%s", strings.Join(args, " "), dir, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

var _ *mockmcp.Fixture
