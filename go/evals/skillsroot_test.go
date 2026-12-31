// Package evals holds the contract tests of the skills root and run records.
package evals

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	supercode "github.com/alepar/super-code"
	"github.com/alepar/super-code/go/evals/evalenv"
	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/wf"
)

func embeddedSkillsFS(t *testing.T) fs.FS {
	t.Helper()
	sub, err := fs.Sub(supercode.AssetsFS, "skills")
	if err != nil {
		t.Fatalf("sub embedded skills fs: %v", err)
	}
	return sub
}

var (
	stubRoot       = absPath(filepath.Join("testdata", "skills"))
	rootToken      = "{assets}"
	assetPathRE    = regexp.MustCompile(regexp.QuoteMeta(rootToken) + `/[A-Za-z0-9_./-]+`)
	exitLineRE     = regexp.MustCompile(`(?i)exit`)
	scriptRunLimit = 30 * time.Second
)

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		panic(err)
	}
	return a
}

func scriptPath(root string, c superauto.ScriptContract) string {
	return strings.ReplaceAll(c.Argv[1], rootToken, root)
}

func label(c superauto.ScriptContract) string {
	if c.Mode == "" {
		return c.Name
	}
	return c.Name + " " + c.Mode
}

func cleanEnv(dir string, extra ...string) []string {
	_ = os.MkdirAll(filepath.Join(dir, "home"), 0o755)
	var env []string
	for _, kv := range evalenv.Build(os.Environ(), dir) {
		if strings.HasPrefix(kv, "STUB_EXIT_") || strings.HasPrefix(kv, "TMPDIR=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, append([]string{"TMPDIR=" + dir}, extra...)...)
}

func runScript(dir string, env []string, path string, args ...string) (stdout, stderr string, code int) {
	cmd := exec.Command("bash", append([]string{path}, args...)...)
	cmd.Dir = dir
	cmd.Env = env
	var o, e strings.Builder
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return o.String(), e.String(), 0
	case errors.As(err, &ee):
		return o.String(), e.String(), ee.ExitCode()
	default:
		return o.String(), e.String() + err.Error(), -1
	}
}

func eachState(v wf.DefView, visit func(def wf.DefView, s wf.StateView)) {
	for _, s := range v.States {
		visit(v, s)
	}
	for _, c := range v.Children {
		eachState(c, visit)
	}
}

func readAll(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

func mentionsExit(hay string, code int) bool {
	num := regexp.MustCompile(`\b` + strconv.Itoa(code) + `\b`)
	for _, line := range strings.Split(hay, "\n") {
		if exitLineRE.MatchString(line) && num.MatchString(line) {
			return true
		}
	}
	return false
}

// referencedAssetFiles extracts every {assets}/<rel> referenced in v.
func referencedAssetFiles(v wf.DefView) []string {
	seen := map[string]bool{}
	var out []string
	addText := func(s string) {
		for _, m := range assetPathRE.FindAllString(s, -1) {
			rel := strings.TrimPrefix(m, rootToken+"/")
			// Strip optional template section selector (#...)
			rel, _, _ = strings.Cut(rel, "#")
			if !seen[rel] {
				seen[rel] = true
				out = append(out, rel)
			}
		}
	}
	eachState(v, func(_ wf.DefView, s wf.StateView) {
		for _, a := range s.Argv {
			addText(a)
		}
		for _, p := range s.PromptCandidates {
			addText(p)
		}
		addText(s.Prompt)
		for _, e := range s.Edges {
			for _, eff := range e.Effects {
				addText(eff)
			}
		}
	})
	sort.Strings(out)
	return out
}

func probeExits(t *testing.T, root string) (problems []string, probes int) {
	for _, c := range superauto.ScriptContracts() {
		p := scriptPath(root, c)
		if _, err := os.Stat(p); err != nil {
			problems = append(problems, fmt.Sprintf("script %s: missing (%s)", label(c), p))
			continue
		}
		envName := "STUB_EXIT_" + strings.ToUpper(strings.ReplaceAll(c.Name, "-", "_"))
		for _, code := range c.Codes {
			probes++
			dir := t.TempDir()
			_, stderr, got := runScript(dir, cleanEnv(dir, envName+"="+strconv.Itoa(code)), p, c.Argv[2:]...)
			switch {
			case got != code:
				problems = append(problems, fmt.Sprintf("script %s: %s=%d exits %d, want %d", label(c), envName, code, got, code))
			case code != 0 && strings.TrimSpace(stderr) == "":
				problems = append(problems, fmt.Sprintf("script %s: forced exit %d printed nothing to stderr", label(c), code))
			}
		}
	}
	return problems, probes
}

func checkRootFS(t *testing.T, fsys fs.FS, rootDir string, execProbes bool) []string {
	t.Helper()
	var out []string
	v := wf.Inspect(superauto.SuperCode())
	assets := referencedAssetFiles(v)
	if len(assets) == 0 {
		out = append(out, "referencedAssetFiles returned empty")
	}
	for _, rel := range assets {
		raw, err := fs.ReadFile(fsys, rel)
		if err != nil {
			out = append(out, fmt.Sprintf("referenced asset %s: missing (%v)", rel, err))
			continue
		}
		if strings.Contains(rel, "/scripts/") && !strings.HasSuffix(rel, ".md") && !strings.HasSuffix(rel, ".json") {
			var cmd *exec.Cmd
			if rootDir != "" {
				cmd = exec.Command("bash", "-n", filepath.Join(rootDir, rel))
			} else {
				cmd = exec.Command("bash", "-n")
				cmd.Stdin = bytes.NewReader(raw)
			}
			if b, err := cmd.CombinedOutput(); err != nil {
				out = append(out, fmt.Sprintf("script %s: bash -n fails: %s", rel, strings.TrimSpace(string(b))))
			}
		}
	}
	if execProbes {
		p, _ := probeExits(t, rootDir)
		out = append(out, p...)
	} else {
		for _, c := range superauto.ScriptContracts() {
			rel := strings.TrimPrefix(c.Argv[1], rootToken+"/")
			raw, err := fs.ReadFile(fsys, rel)
			hay := string(raw)
			if err != nil || hay == "" {
				out = append(out, fmt.Sprintf("script %s: missing", label(c)))
				continue
			}
			for _, code := range c.Codes {
				if !mentionsExit(hay, code) {
					out = append(out, fmt.Sprintf("script %s: documented exit %d appears nowhere", label(c), code))
				}
			}
		}
	}
	out = append(out, fileProducerProblems(v, runFiles)...)
	sort.Strings(out)
	return out
}

func report(problems []string) string {
	return fmt.Sprintf("%d non-conforming item(s):\n  %s", len(problems), strings.Join(problems, "\n  "))
}

func TestSkillsRootContract(t *testing.T) {
	t.Run("stub", func(t *testing.T) {
		if p := checkRootFS(t, os.DirFS(stubRoot), stubRoot, true); len(p) > 0 {
			t.Error(report(p))
		}
	})
	t.Run("real", func(t *testing.T) {
		if p := checkRootFS(t, embeddedSkillsFS(t), "", false); len(p) > 0 {
			t.Error(report(p))
		}
	})
}

func TestStubExitCodesReachable(t *testing.T) {
	want := 0
	for _, c := range superauto.ScriptContracts() {
		want += len(c.Codes)
	}
	problems, probes := probeExits(t, stubRoot)
	if probes != want {
		t.Errorf("probed %d forced exits, contracts declare %d", probes, want)
	}
	if len(problems) > 0 {
		t.Error(report(problems))
	}
}

// TestStubTemplatesAreTheRealOnes verifies that every .tmpl.md file under the
// checked-in stub root is byte-identical to embedded supercode.AssetsFS/skills
// (including top-level scratch.tmpl.md and nested templates), and vice versa.
func TestStubTemplatesAreTheRealOnes(t *testing.T) {
	skillsFS := embeddedSkillsFS(t)
	var stubs []string
	err := filepath.WalkDir(stubRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".tmpl.md") {
			stubs = append(stubs, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(stubs) < 10 {
		t.Fatalf("expected at least 10 stub templates, got %d (%v)", len(stubs), stubs)
	}
	for _, stub := range stubs {
		rel, _ := filepath.Rel(stubRoot, stub)
		relSlash := filepath.ToSlash(rel)
		realRaw, err := fs.ReadFile(skillsFS, relSlash)
		if err != nil {
			t.Errorf("stub template %s missing from supercode.AssetsFS/skills: %v", relSlash, err)
			continue
		}
		if !bytes.Equal([]byte(readAll(stub)), realRaw) {
			t.Errorf("%s differs from embedded skills/%s: mirror skills/%s into testdata/skills", rel, relSlash, relSlash)
		}
	}
	err = fs.WalkDir(skillsFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".tmpl.md") {
			return err
		}
		stubPath := filepath.Join(stubRoot, filepath.FromSlash(p))
		if _, sErr := os.Stat(stubPath); sErr != nil {
			t.Errorf("embedded template skills/%s has no mirror at %s", p, stubPath)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestStubCritiqueProfilesAreTheRealOnes verifies that every .md surface hazard
// card under embedded supercode.AssetsFS/skills/super-code/critique-profiles/
// is <= 25 lines and mirrored byte-identically under
// testdata/skills/super-code/critique-profiles/ with no stray files.
func TestStubCritiqueProfilesAreTheRealOnes(t *testing.T) {
	skillsFS := embeddedSkillsFS(t)
	const realDir = "super-code/critique-profiles"
	stubDir := filepath.Join(stubRoot, "super-code", "critique-profiles")

	realEntries, err := fs.ReadDir(skillsFS, realDir)
	if err != nil {
		t.Fatalf("read embedded %s: %v", realDir, err)
	}
	stubEntries, err := os.ReadDir(stubDir)
	if err != nil {
		t.Fatalf("read %s: %v", stubDir, err)
	}

	wantCards := []string{"agent-skill.md", "cli.md", "docs.md", "library-sdk.md", "tui.md", "web-pwa.md"}
	var realNames, stubNames []string
	for _, e := range realEntries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			t.Errorf("unexpected non-.md entry in %s: %s", realDir, e.Name())
			continue
		}
		realNames = append(realNames, e.Name())
		raw, err := fs.ReadFile(skillsFS, realDir+"/"+e.Name())
		if err != nil {
			t.Fatalf("read embedded card %s: %v", e.Name(), err)
		}
		trimmed := strings.TrimSuffix(string(raw), "\n")
		lineCount := 0
		if trimmed != "" {
			lineCount = len(strings.Split(trimmed, "\n"))
		}
		if lineCount == 0 || lineCount > 25 {
			t.Errorf("card %s has %d lines, want 1..25", e.Name(), lineCount)
		}
		stubRaw, err := os.ReadFile(filepath.Join(stubDir, e.Name()))
		if err != nil {
			t.Errorf("missing stub mirror for %s: %v", e.Name(), err)
			continue
		}
		if !bytes.Equal(raw, stubRaw) {
			t.Errorf("stub card %s differs from embedded skills/super-code/critique-profiles/%s", e.Name(), e.Name())
		}
	}
	for _, e := range stubEntries {
		stubNames = append(stubNames, e.Name())
	}
	sort.Strings(realNames)
	sort.Strings(stubNames)
	if !slices.Equal(realNames, wantCards) {
		t.Errorf("real critique-profiles cards = %v, want %v", realNames, wantCards)
	}
	if !slices.Equal(stubNames, realNames) {
		t.Errorf("stub critique-profiles files = %v, want exact match with real %v (no stray files)", stubNames, realNames)
	}
}

// ---- required fields & output contract helpers ----

func requiredFields(t reflect.Type) []string { return fieldsOf(t, true) }

func fieldsOf(t reflect.Type, onlyRequired bool) []string {
	var out []string
	var walk func(t reflect.Type, seen map[reflect.Type]bool)
	walk = func(t reflect.Type, seen map[reflect.Type]bool) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			name, opts, _ := strings.Cut(tag, ",")
			if f.Anonymous && name == "" {
				et := f.Type
				if et.Kind() == reflect.Pointer {
					et = et.Elem()
				}
				if et.Kind() == reflect.Struct {
					walk(et, seen)
					continue
				}
			}
			if !f.IsExported() {
				continue
			}
			if name == "" {
				name = f.Name
			}
			o := strings.Split(opts, ",")
			optional := slices.Contains(o, "omitempty") || slices.Contains(o, "omitzero")
			if (!onlyRequired || !optional) && !slices.Contains(out, name) {
				out = append(out, name)
			}
			walk(f.Type, seen)
		}
	}
	walk(t, map[reflect.Type]bool{})
	return out
}

func TestRequiredFieldsWalksNesting(t *testing.T) {
	type inner struct {
		A string `json:"a"`
		B string `json:"b,omitempty"`
	}
	type emb struct {
		E string `json:"e"`
	}
	type outer struct {
		emb
		X     string  `json:"x"`
		Y     string  `json:"y,omitzero"`
		Items []inner `json:"items"`
		Skip  string  `json:"-"`
	}
	got := requiredFields(reflect.TypeFor[outer]())
	slices.Sort(got)
	if want := []string{"a", "e", "items", "x"}; !slices.Equal(got, want) {
		t.Errorf("requiredFields = %v, want %v", got, want)
	}
}

// ---- file producers ----

type runFile struct {
	path     string
	producer string
	via      string // "argv", "effect", "artifact", "agent"
	optional bool
	evidence string
	artifact string
}

var pathRE = regexp.MustCompile(`(?:\{records\}|docs/super-code/specs/\{slug\})/[A-Za-z0-9_./{}%#:*-]*[A-Za-z0-9_}*]`)

func neededPaths(v wf.DefView) map[string][]string {
	out := map[string][]string{}
	eachState(v, func(_ wf.DefView, s wf.StateView) {
		texts := append(append(slices.Clone(s.Observes), s.Argv...), s.Inputs...)
		for _, e := range s.Edges {
			texts = append(texts, e.Effects...)
		}
		for _, t := range texts {
			for _, p := range pathRE.FindAllString(t, -1) {
				if !slices.Contains(out[p], s.Path) {
					out[p] = append(out[p], s.Path)
				}
			}
		}
	})
	return out
}

func fileProducerProblems(v wf.DefView, table []runFile) []string {
	byPath := map[string]runFile{}
	for _, r := range table {
		byPath[r.path] = r
	}
	states := map[string]wf.StateView{}
	eachState(v, func(_ wf.DefView, s wf.StateView) { states[s.Path] = s })
	var out []string
	needed := neededPaths(v)
	for _, p := range sortedKeys(needed) {
		if _, ok := byPath[p]; !ok {
			out = append(out, fmt.Sprintf("file %s (state %s): no producer", p, needed[p][0]))
		}
	}
	for _, r := range table {
		if r.optional {
			continue
		}
		s, ok := states[r.producer]
		if !ok {
			out = append(out, fmt.Sprintf("file %s: producer %s does not write it (no such state)", r.path, r.producer))
			continue
		}
		if !writes(s, r) {
			out = append(out, fmt.Sprintf("file %s: producer %s does not write it", r.path, r.producer))
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func writes(s wf.StateView, r runFile) bool {
	want := r.path
	if r.evidence != "" {
		want = r.evidence
	}
	has := func(texts ...string) bool {
		for _, t := range texts {
			if strings.Contains(t, want) {
				return true
			}
		}
		return false
	}
	switch r.via {
	case "argv":
		return s.Kind == "command" && has(s.Argv...)
	case "effect":
		for _, e := range s.Edges {
			if has(e.Effects...) {
				return true
			}
		}
		return false
	case "artifact":
		return r.artifact != "" && slices.Contains(s.Produces, r.artifact)
	case "agent":
		if r.artifact != "" {
			return slices.Contains(s.Produces, r.artifact)
		}
		return s.Kind == "agent" && has(append(append(slices.Clone(s.Inputs), s.Produces...), s.Prompt)...)
	}
	return false
}

const (
	runDir = "{records}/"
	top    = "supercode/"
)

var runFiles = []runFile{
	{path: runDir + superauto.StatusSnapshotPath, producer: top + "VerifySuite", via: "effect", evidence: superauto.StatusSnapshotPath},
	{path: runDir + superauto.SuiteReceiptFile, producer: top + "VerifySuite", via: "argv"},
	{path: runDir + superauto.BaselineSuiteReceiptFile, producer: top + "BaselineSuite", via: "argv"},
	{path: runDir + superauto.ReportPath, producer: top + "Assess", via: "artifact", artifact: "report.md"},
	{path: runDir + superauto.AssessmentPath, producer: top + "Assess", via: "effect", evidence: superauto.AssessmentPath},
	{path: runDir + superauto.HandbackPath, producer: top + "Assess", via: "effect", evidence: superauto.HandbackPath},
	{path: runDir + superauto.DesignGateBriefPath, producer: top + "DesignExit", via: "effect", evidence: superauto.DesignGateBriefPath},
	{path: runDir + superauto.DesignFeedbackPath, optional: true},
	{path: superauto.ElevatedSpecPath, producer: top + "ElevateDesignApply", via: "agent", evidence: "ELEVATED_SPEC_PATH"},
	{path: superauto.ElevatedSpecPath, producer: top + "ElevateDesignQuick", via: "agent", evidence: "ELEVATED_SPEC_PATH"},
	{path: runDir + superauto.DesignTrimSpecPath, producer: top + "DesignTrim", via: "agent", evidence: "TRIM_SPEC_PATH"},
	{path: runDir + superauto.DesignSpecSnapshotPath, producer: top + "DesignRefinePrep", via: "effect", evidence: superauto.DesignSpecSnapshotPath},
	{path: runDir + superauto.LandInfraDiagPath, producer: top + "land-task/LandReset", via: "effect", evidence: superauto.LandInfraDiagPath},
	{path: runDir + superauto.SpecOracleDirPath, producer: top + "SpecOracle", via: "agent", evidence: "ORACLE_DIR"},
	{path: runDir + superauto.SpecOracleVisibleRootPath, producer: top + "SpecOracle", via: "agent", evidence: superauto.SpecOracleVisibleRootPath},
	{path: runDir + superauto.SpecOracleVisibleDirPath, producer: top + "SpecOracle", via: "agent", evidence: superauto.SpecOracleVisibleDirPath},
	{path: runDir + superauto.SpecOracleHeldOutDirPath, producer: top + "SpecOracle", via: "agent", evidence: superauto.SpecOracleHeldOutDirPath},
	{path: runDir + superauto.SpecOracleManifestPath, producer: top + "SpecOracleFreeze", via: "effect", evidence: superauto.SpecOracleManifestPath},
	{path: runDir + superauto.SpecOracleVisibleManifestPath, producer: top + "SpecOracleFreeze", via: "effect", evidence: superauto.SpecOracleVisibleManifestPath},
	{path: runDir + superauto.SpecOracleEvalPath, producer: top + "spec-oracle-eval/SpecOracleEval", via: "effect", evidence: superauto.SpecOracleEvalPath},
	{path: runDir + superauto.SpecOracleAdjudicatePath, producer: top + "spec-oracle-eval/SpecOracleAdjudicateRecord", via: "effect", evidence: superauto.SpecOracleAdjudicatePath},
	{path: runDir + superauto.SpecOracleFinalEvalPath, producer: top + "FinalAcceptanceReplay", via: "effect", evidence: superauto.SpecOracleFinalEvalPath},
	{path: runDir + superauto.CritiqueScenariosPath, producer: top + "PostTaskEvalMerge", via: "effect", evidence: superauto.CritiqueScenariosPath},
	{path: runDir + superauto.FixReproVerifyPath, producer: top + "FixReproVerify", via: "effect", evidence: superauto.FixReproVerifyPath},
	{path: runDir + "{mdPath}", producer: top + "super-roast/RoastFinalize", via: "effect", evidence: "{mdPath}"},
	{path: runDir + superauto.OrientStatePath, producer: top + "OrientWaveAccumulate", via: "effect", evidence: superauto.OrientStatePath},
	{path: runDir + superauto.OrientLedgerPath, producer: top + "OrientWaveAccumulate", via: "effect", evidence: superauto.OrientLedgerPath},
	{path: runDir + superauto.ResearchDossierJSONPath, producer: top + "OrientCompile", via: "effect", evidence: superauto.ResearchDossierJSONPath},
	{path: runDir + superauto.ResearchDossierMDPath, producer: top + "OrientCompile", via: "effect", evidence: superauto.ResearchDossierMDPath},
	{path: "docs/super-code/specs/{slug}/research-dossier.md", producer: top + "OrientCompile", via: "effect", evidence: "research-dossier.md"},
	{path: runDir + "orient/spikes/{spikeKey}.log", producer: top + "orient-spike/OrientSpikeWorker", via: "agent", evidence: "SPIKE_LOG_PATH"},
}

func TestRunFilesHaveProducers(t *testing.T) {
	if p := fileProducerProblems(wf.Inspect(superauto.SuperCode()), runFiles); len(p) > 0 {
		t.Error(report(p))
	}
}

func TestContractFailsOnUnproducedFile(t *testing.T) {
	view := wf.Inspect(superauto.SuperCode())
	if n := len(neededPaths(view)); n == 0 {
		t.Fatal("neededPaths returned 0 paths")
	}
	var without []runFile
	for _, r := range runFiles {
		if r.path != runDir+superauto.StatusSnapshotPath {
			without = append(without, r)
		}
	}
	got := strings.Join(fileProducerProblems(view, without), "\n")
	if !strings.Contains(got, "file "+runDir+superauto.StatusSnapshotPath) || !strings.Contains(got, "): no producer") {
		t.Errorf("a removed row was not reported:\n%s", got)
	}
	extra := wf.DefView{Name: "probe", States: []wf.StateView{{
		Path: "probe/Reader", Kind: "command",
		Observes: []string{`fsx.exists path="{records}/never-written.md"`},
	}}}
	if got := fileProducerProblems(extra, runFiles); len(got) == 0 || !strings.Contains(got[0], "never-written.md (state probe/Reader): no producer") {
		t.Errorf("synthetic unproduced read not reported: %q", got)
	}
}
