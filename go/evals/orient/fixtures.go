package orient

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	bannedSubstrings = []string{
		"mcp-ecosystem-reuse",
		"deep-multihop-discovery",
		"external-prior-art-spike",
		"repo-local-fast-path",
		"dossier-roast-continuity",
		"offline-degraded-fallback",
		"ground-truth",
		"ground_truth",
		"decoy",
		"benchmark",
		"seeded",
		"clean-control",
		"false-positive",
		"fast-path",
		"antipattern",
		"anti-pattern",
		"orient-eval",
		"mockmcp",
	}

	evalTokenRE     = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])eval`)
	fixtureIDCodeRE = regexp.MustCompile(`\b[Oo][1-6]\b`)

	scrubbedGitVars = map[string]bool{
		"GIT_DIR":                          true,
		"GIT_WORK_TREE":                    true,
		"GIT_INDEX_FILE":                   true,
		"GIT_COMMON_DIR":                   true,
		"GIT_OBJECT_DIRECTORY":             true,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	}
)

// Catalog returns all 6 Phase 1 pre-design orientation evaluation fixtures.
func Catalog() []Fixture {
	raw := []Fixture{
		o1MCPEcosystemReuseFixture(),
		o2DeepMultihopDiscoveryFixture(),
		o3ExternalPriorArtSpikeFixture(),
		o4RepoLocalFastPathFixture(),
		o5DossierRoastContinuityFixture(),
		o6OfflineDegradedFallbackFixture(),
	}
	out := make([]Fixture, len(raw))
	for i, fx := range raw {
		out[i] = cloneFixture(fx)
	}
	return out
}

// ByID looks up an orientation fixture by canonical ID ("O1".."O6").
func ByID(id string) (Fixture, bool) {
	trimmed := strings.TrimSpace(id)
	for _, fx := range Catalog() {
		if fx.ID == trimmed {
			return fx, true
		}
	}
	return Fixture{}, false
}

func cloneFixture(fx Fixture) Fixture {
	cp := fx
	cp.MCP = cloneMCPFixture(fx.MCP)
	cp.ExpectedAssets = make([]ExpectedAsset, len(fx.ExpectedAssets))
	for i, a := range fx.ExpectedAssets {
		ca := a
		ca.MatchTokens = slices.Clone(a.MatchTokens)
		cp.ExpectedAssets[i] = ca
	}
	cp.ExpectedConstraints = make([]ExpectedConstraint, len(fx.ExpectedConstraints))
	for i, c := range fx.ExpectedConstraints {
		cc := c
		cc.MatchTokens = slices.Clone(c.MatchTokens)
		cc.MatchAny = slices.Clone(c.MatchAny)
		cp.ExpectedConstraints[i] = cc
	}
	cp.AntiPatterns = make([]AntiPattern, len(fx.AntiPatterns))
	for i, ap := range fx.AntiPatterns {
		cap := ap
		cap.ForbiddenTokens = slices.Clone(ap.ForbiddenTokens)
		cp.AntiPatterns[i] = cap
	}
	cp.Files = slices.Clone(fx.Files)
	return cp
}

func cloneMCPFixture(m MCPFixtureSpec) MCPFixtureSpec {
	cp := m
	cp.Tools = make([]MCPToolSpec, len(m.Tools))
	for i, t := range m.Tools {
		ct := t
		if t.InputSchema != nil {
			ct.InputSchema = maps.Clone(t.InputSchema)
		}
		ct.Responses = slices.Clone(t.Responses)
		cp.Tools[i] = ct
	}
	return cp
}

// CheckOpaqueText verifies that text rendered into a workspace, goal, NFR, or
// MCP tool payload contains zero leaked fixture IDs ("O1".."O6") or benchmark
// terminology ("ground-truth", "decoy", "eval", "benchmark", "seeded",
// "clean-control", "fast-path", "antipattern").
func CheckOpaqueText(label, text string) error {
	lower := strings.ToLower(text)
	for _, banned := range bannedSubstrings {
		if strings.Contains(lower, banned) {
			return fmt.Errorf("%s leaks forbidden token %q", label, banned)
		}
	}
	if evalTokenRE.MatchString(text) {
		return fmt.Errorf("%s leaks forbidden token %q", label, "eval")
	}
	if m := fixtureIDCodeRE.FindString(text); m != "" {
		return fmt.Errorf("%s leaks fixture identifier %q", label, m)
	}
	return nil
}

// CheckOpaqueMCP verifies that an external MCP server specification contains no
// benchmark/decoy/fixture-ID leaks in its server name, tool metadata, or responses.
func CheckOpaqueMCP(spec MCPFixtureSpec) error {
	if err := CheckOpaqueText("mcp serverName", spec.ServerName); err != nil {
		return err
	}
	for _, tool := range spec.Tools {
		if err := CheckOpaqueText("mcp tool name "+tool.Name, tool.Name); err != nil {
			return err
		}
		if err := CheckOpaqueText("mcp tool description "+tool.Name, tool.Description); err != nil {
			return err
		}
		for i, r := range tool.Responses {
			if err := CheckOpaqueText(fmt.Sprintf("mcp tool %s response[%d].match", tool.Name, i), r.Match); err != nil {
				return err
			}
			if err := CheckOpaqueText(fmt.Sprintf("mcp tool %s response[%d].body", tool.Name, i), r.Body); err != nil {
				return err
			}
		}
	}
	return nil
}

// CheckOpaqueWorkspace scans all non-.git paths and file contents under dir to
// ensure zero benchmark metadata leaks into the materialized repository.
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
// preserved, verifies zero ground-truth or fixture-ID leaks exist in destDir,
// and initializes a single-commit git repository on branch main.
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
	if err := CheckOpaqueMCP(fx.MCP); err != nil {
		return err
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
