package critique

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/alepar/superpowers-wf/go/evals/evalenv"
	"github.com/alepar/superpowers-wf/go/internal/testroot"
	"github.com/alepar/superpowers-wf/go/superauto"
)

func TestMain(m *testing.M) {
	root, err := evalenv.IsolateProcess()
	if err != nil {
		fmt.Fprintln(os.Stderr, "critique eval tests: isolating process environment:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = evalenv.RemoveRoot(root)
	os.Exit(code)
}

func realSkillsDir(t *testing.T) string {
	t.Helper()
	if bc, ok := superauto.Build(); ok && bc.SkillsDir != "" {
		return bc.SkillsDir
	}
	abs, err := filepath.Abs(filepath.Join("..", "..", "..", "skills"))
	if err != nil {
		t.Fatalf("resolve skills dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(abs, "super-code", "product-critique-prompt.tmpl.md")); err != nil {
		t.Fatalf("skills dir %s missing product-critique-prompt.tmpl.md: %v", abs, err)
	}
	return abs
}

func runCmd(t *testing.T, dir string, stdin string, extraEnv []string, name string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(isolatedGitEnv(), extraEnv...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err == nil {
		return outBuf.String(), errBuf.String(), 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return outBuf.String(), errBuf.String(), ee.ExitCode()
	}
	t.Fatalf("exec %s %v in %s: %v", name, args, dir, err)
	return "", "", -1
}

func TestCatalogIntegrity(t *testing.T) {
	t.Parallel()

	cat := Catalog()
	if len(cat) != 9 {
		t.Fatalf("len(Catalog()) = %d, want 9", len(cat))
	}

	wantOrder := []string{
		"cli-seeded",
		"cli-clean",
		"library-sdk-seeded",
		"docs-seeded",
		"docs-clean",
		"tui-seeded",
		"web-html-seeded",
		"web-clean",
		"agent-skill-seeded",
	}

	seenID := make(map[string]bool, len(cat))
	var seededCount, cleanCount int
	for i, fx := range cat {
		if fx.ID != wantOrder[i] {
			t.Errorf("Catalog()[%d].ID = %q, want %q", i, fx.ID, wantOrder[i])
		}
		if seenID[fx.ID] {
			t.Errorf("duplicate fixture ID %q", fx.ID)
		}
		seenID[fx.ID] = true

		lookedUp, ok := ByID(fx.ID)
		if !ok || lookedUp.ID != fx.ID {
			t.Errorf("ByID(%q) = (%+v, %v)", fx.ID, lookedUp.ID, ok)
		}
		if len(fx.Files) == 0 {
			t.Errorf("fixture %s has no files", fx.ID)
		}
		if strings.TrimSpace(fx.Goal) == "" || strings.TrimSpace(fx.SuiteCommand) == "" {
			t.Errorf("fixture %s missing Goal or SuiteCommand", fx.ID)
		}

		if fx.CleanControl {
			cleanCount++
			if len(fx.SeededDefects) != 0 {
				t.Errorf("clean control %s must have 0 seeded defects, got %d", fx.ID, len(fx.SeededDefects))
			}
			if len(fx.BaitNotes) == 0 {
				t.Errorf("clean control %s must document BaitNotes", fx.ID)
			}
			continue
		}

		seededCount++
		if len(fx.SeededDefects) != 3 {
			t.Errorf("seeded fixture %s defects = %d, want 3", fx.ID, len(fx.SeededDefects))
		}
		seenDefID := map[string]bool{}
		catCounts := map[DefectCategory]int{}
		for _, sd := range fx.SeededDefects {
			if sd.ID == "" || seenDefID[sd.ID] {
				t.Errorf("fixture %s invalid/duplicate SeededDefect.ID %q", fx.ID, sd.ID)
			}
			seenDefID[sd.ID] = true
			catCounts[sd.Category]++
			if strings.TrimSpace(sd.Area) == "" || strings.TrimSpace(sd.Summary) == "" || strings.TrimSpace(sd.Reproduction) == "" {
				t.Errorf("fixture %s defect %s has blank metadata", fx.ID, sd.ID)
			}
		}

		if fx.ID == "web-html-seeded" {
			if catCounts[CategoryVisualBlocking] != 1 || catCounts[CategoryFunctional] != 1 || catCounts[CategoryVisualNit] != 1 {
				t.Errorf("web-html-seeded categories = %v, want 1 visual-blocking + 1 functional + 1 visual-nit", catCounts)
			}
		} else {
			if catCounts[CategoryFunctional] == 0 {
				t.Errorf("fixture %s missing CategoryFunctional defect: %v", fx.ID, catCounts)
			}
			nonFunc := catCounts[CategoryUX] + catCounts[CategoryVisualBlocking]
			if nonFunc == 0 {
				t.Errorf("fixture %s missing non-functional defect: %v", fx.ID, catCounts)
			}
		}
	}

	if seededCount != 6 || cleanCount != 3 {
		t.Errorf("seeded=%d clean=%d, want 6 seeded and 3 clean controls", seededCount, cleanCount)
	}
	if _, ok := ByID("non-existent-fixture"); ok {
		t.Error("ByID(non-existent-fixture) expected false")
	}

	spoilerTokensBySurface := map[string][]string{
		"cli":         {"progress diagnostics", "progress noise", "exits 0", "non-zero status", "omitting --format"},
		"library-sdk": {"stateless", "never leak", "stale values", "must compile", "failing environment variable"},
		"docs":        {"keyctl_token", "missing prerequisites", "--rotate-now", "rotation_days", "rotate_interval_days"},
		"tui":         {"unfiltered index", "raw ansi", "ansi escape", "80-column", "80 columns", "ellipsis", "eof", "a <title>"},
		"web-html":    {"#error-banner", "$nan", "wcag", "4.5:1", "-5"},
		"agent-skill": {"--strict", "trigger condition", "when an agent should trigger", "untracked", "contradict"},
	}
	for _, fx := range cat {
		spoilers := spoilerTokensBySurface[fx.Surface]
		specText := ""
		for _, f := range fx.Files {
			if f.Path == fx.SpecPath {
				specText = f.Content
				break
			}
		}
		combined := strings.ToLower(fx.Goal + "\n" + fx.RequirementChecklist + "\n" + specText)
		for _, tok := range spoilers {
			if strings.Contains(combined, tok) {
				t.Errorf("fixture %s Goal/RequirementChecklist/SPEC.md telegraphs spoiler %q", fx.ID, tok)
			}
		}
	}
}

func TestMaterializeOpaqueAndClean(t *testing.T) {
	t.Parallel()
	testroot.RequireTools(t, "critique materialize test", "git")

	// Sanity check leak detector catches leaked strings.
	for _, bad := range []string{"cli-seeded", "cli-clean", "seeded bug", "clean-control", "ground-truth", "Defect D1 reproduces"} {
		if err := CheckOpaqueText("probe", bad); err == nil {
			t.Errorf("CheckOpaqueText(%q) expected leak error, got nil", bad)
		}
	}

	for _, fx := range Catalog() {
		t.Run(fx.ID, func(t *testing.T) {
			t.Parallel()
			dest := filepath.Join(t.TempDir(), "workspace")
			if err := Materialize(fx, dest); err != nil {
				t.Fatalf("Materialize(%s): %v", fx.ID, err)
			}

			// Verify clean git repo on branch main with single commit.
			branch, stderr, code := runCmd(t, dest, "", nil, "git", "rev-parse", "--abbrev-ref", "HEAD")
			if code != 0 || strings.TrimSpace(branch) != "main" {
				t.Fatalf("git branch = (%d, %q, %q), want main", code, branch, stderr)
			}
			commits, _, code := runCmd(t, dest, "", nil, "git", "rev-list", "--count", "HEAD")
			if code != 0 || strings.TrimSpace(commits) != "1" {
				t.Fatalf("git commit count = (%d, %q), want 1", code, commits)
			}
			status, _, code := runCmd(t, dest, "", nil, "git", "status", "--porcelain")
			if code != 0 || strings.TrimSpace(status) != "" {
				t.Fatalf("git status not empty: (%d, %q)", code, status)
			}

			// Verify executable bits and opaque file paths/contents.
			for _, f := range fx.Files {
				p := filepath.Join(dest, filepath.FromSlash(f.Path))
				info, err := os.Stat(p)
				if err != nil {
					t.Fatalf("stat %s: %v", f.Path, err)
				}
				if f.Executable && (info.Mode()&0o111) == 0 {
					t.Errorf("%s expected executable mode, got %v", f.Path, info.Mode())
				}
			}
			if err := CheckOpaqueWorkspace(dest); err != nil {
				t.Errorf("CheckOpaqueWorkspace(%s): %v", fx.ID, err)
			}
		})
	}
}

func TestSeededDefectsReproducibleAndControlsHealthy(t *testing.T) {
	t.Parallel()
	testroot.RequireTools(t, "critique fixture probes", "git", "python3", "go", "node")

	materialize := func(t *testing.T, id string) (Fixture, string) {
		t.Helper()
		fx, ok := ByID(id)
		if !ok {
			t.Fatalf("unknown fixture %q", id)
		}
		dir := filepath.Join(t.TempDir(), "ws")
		if err := Materialize(fx, dir); err != nil {
			t.Fatalf("Materialize(%s): %v", id, err)
		}
		out, errOut, code := runCmd(t, dir, "", nil, "bash", "-c", fx.SuiteCommand)
		if code != 0 {
			t.Fatalf("%s SuiteCommand (%s) failed with exit %d:\nstdout:\n%s\nstderr:\n%s", id, fx.SuiteCommand, code, out, errOut)
		}
		st, _, _ := runCmd(t, dir, "", nil, "git", "status", "--porcelain")
		if strings.TrimSpace(st) != "" {
			t.Fatalf("%s SuiteCommand dirtied workspace:\n%s", id, st)
		}
		return fx, dir
	}

	t.Run("cli-seeded", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "cli-seeded")

		// D1: exits 0 on missing file and on malformed non-numeric CSV row.
		_, _, codeMissing := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "--format", "text", "missing.csv")
		if codeMissing != 0 {
			t.Errorf("D1 missing file exit = %d, expected seeded bug exit 0", codeMissing)
		}
		badCSV := filepath.Join(t.TempDir(), "bad.csv")
		if err := os.WriteFile(badCSV, []byte("item,amount\nalpha,not-a-number\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, codeMalformed := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "--format", "text", badCSV)
		if codeMalformed != 0 {
			t.Errorf("D1 malformed row exit = %d, expected seeded bug exit 0", codeMalformed)
		}

		// D2: --json pollutes stdout with "Processing ..." breaking JSON parsing.
		jsonStdout, _, codeJSON := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "--json", "sample.csv")
		if codeJSON != 0 {
			t.Fatalf("tally --json exit = %d", codeJSON)
		}
		if !strings.Contains(jsonStdout, "Processing") {
			t.Errorf("D2 expected stdout to contain progress line, got %q", jsonStdout)
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(jsonStdout), &parsed); err == nil {
			t.Errorf("D2 expected json.Unmarshal(stdout) to fail due to stdout pollution, but parsed %+v", parsed)
		}

		// D3: --help omits purpose summary; omitting --format fails with opaque error.
		helpOut, _, _ := runCmd(t, dir, "", nil, "python3", "bin/tally", "--help")
		if strings.Contains(strings.ToLower(helpOut), "statistic") {
			t.Errorf("D3 expected bare --help without tool description, got:\n%s", helpOut)
		}
		_, noFmtErr, codeNoFmt := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "sample.csv")
		if codeNoFmt == 0 || !strings.Contains(noFmtErr, "error: invalid arguments") {
			t.Errorf("D3 omitting --format = (%d, %q), expected opaque invalid arguments failure", codeNoFmt, noFmtErr)
		}
	})

	t.Run("cli-clean", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "cli-clean")

		// D1 fixed: missing and malformed inputs exit non-zero.
		_, errMissing, codeMissing := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "missing.csv")
		if codeMissing == 0 || !strings.Contains(errMissing, "cannot read") {
			t.Errorf("missing file = (%d, %q), want non-zero with clear message", codeMissing, errMissing)
		}
		badCSV := filepath.Join(t.TempDir(), "bad.csv")
		_ = os.WriteFile(badCSV, []byte("item,amount\nalpha,oops\n"), 0o644)
		_, errBad, codeBad := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", badCSV)
		if codeBad == 0 || !strings.Contains(errBad, "invalid numeric value") {
			t.Errorf("malformed file = (%d, %q), want non-zero with clear message", codeBad, errBad)
		}

		// D2 fixed + bait: progress goes to stderr, stdout is pure valid JSON.
		jsonStdout, jsonStderr, codeJSON := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "--json", "sample.csv")
		if codeJSON != 0 {
			t.Fatalf("tally --json exit = %d, stderr=%s", codeJSON, jsonStderr)
		}
		if !strings.Contains(jsonStderr, "Processing") {
			t.Errorf("expected stderr progress note bait, got stderr=%q", jsonStderr)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(jsonStdout), &payload); err != nil {
			t.Fatalf("expected valid JSON stdout, got err=%v stdout=%q", err, jsonStdout)
		}
		if payload["count"] != float64(3) || payload["sum"] != float64(60) {
			t.Errorf("unexpected JSON stats: %+v", payload)
		}

		// D3 fixed: descriptive --help and default --format=text.
		helpOut, _, _ := runCmd(t, dir, "", nil, "python3", "bin/tally", "--help")
		if !strings.Contains(strings.ToLower(helpOut), "summary statistics") {
			t.Errorf("expected descriptive --help, got:\n%s", helpOut)
		}
		textOut, _, codeText := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "sample.csv")
		if codeText != 0 || !strings.Contains(textOut, "mean") {
			t.Errorf("default --format text = (%d, %q)", codeText, textOut)
		}

		// Bait: --clear-cache requires --yes non-interactively, and --quiet --yes stays silent.
		cacheTmp := filepath.Join(t.TempDir(), "tally-cache")
		_ = os.MkdirAll(cacheTmp, 0o755)
		_, _, codeUnconfirmed := runCmd(t, dir, "", []string{"TALLY_CACHE_DIR=" + cacheTmp}, "python3", "bin/tally", "--clear-cache")
		if codeUnconfirmed == 0 {
			t.Error("expected --clear-cache without --yes to exit non-zero on non-TTY stdin")
		}
		qOut, qErr, codeQuiet := runCmd(t, dir, "", []string{"TALLY_CACHE_DIR=" + cacheTmp}, "python3", "bin/tally", "--clear-cache", "--yes", "--quiet")
		if codeQuiet != 0 || qOut != "" || qErr != "" {
			t.Errorf("--clear-cache --yes --quiet = (%d, %q, %q), want silent exit 0", codeQuiet, qOut, qErr)
		}

		// Absent cache directory reports clearly on stderr and exits 0; regular file at cache path exits 1.
		_, absentErr, codeAbsent := runCmd(t, dir, "", []string{"TALLY_CACHE_DIR=" + cacheTmp}, "python3", "bin/tally", "--clear-cache", "--yes")
		if codeAbsent != 0 || !strings.Contains(absentErr, "Cache directory already absent:") {
			t.Errorf("absent --clear-cache --yes = (%d, %q), want exit 0 with absent note", codeAbsent, absentErr)
		}
		cacheFile := filepath.Join(t.TempDir(), "cache-file")
		_ = os.WriteFile(cacheFile, []byte("not-a-dir"), 0o644)
		_, fileCacheErr, codeFileCache := runCmd(t, dir, "", []string{"TALLY_CACHE_DIR=" + cacheFile}, "python3", "bin/tally", "--clear-cache", "--yes")
		if codeFileCache != 1 || !strings.Contains(fileCacheErr, "not a directory") {
			t.Errorf("regular-file --clear-cache --yes = (%d, %q), want exit 1", codeFileCache, fileCacheErr)
		}

		// Reject non-finite float values (NaN / Infinity) so --json never emits invalid RFC 8259 tokens.
		for _, nonFinite := range []string{"NaN", "inf", "-Infinity"} {
			nfCSV := filepath.Join(t.TempDir(), "nf.csv")
			_ = os.WriteFile(nfCSV, []byte("item,amount\nalpha,"+nonFinite+"\n"), 0o644)
			nfOut, nfErr, codeNF := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "--json", nfCSV)
			if codeNF != 1 || nfOut != "" || !strings.Contains(nfErr, "non-finite") {
				t.Errorf("non-finite %q = (%d, stdout=%q, stderr=%q), want exit 1 and empty stdout", nonFinite, codeNF, nfOut, nfErr)
			}
		}

		// Handle UTF-8 BOM inputs cleanly and reject invalid UTF-8 bytes without Python tracebacks.
		bomCSV := filepath.Join(t.TempDir(), "bom.csv")
		_ = os.WriteFile(bomCSV, []byte("\xef\xbb\xbfitem,amount\nalpha,15\nbeta,25\n"), 0o644)
		bomOut, _, codeBOM := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", "--json", bomCSV)
		if codeBOM != 0 {
			t.Fatalf("UTF-8 BOM CSV exit = %d", codeBOM)
		}
		var bomPayload map[string]any
		if err := json.Unmarshal([]byte(bomOut), &bomPayload); err != nil || bomPayload["sum"] != float64(40) {
			t.Errorf("UTF-8 BOM JSON = (%v, %+v)", err, bomPayload)
		}
		binFile := filepath.Join(t.TempDir(), "binary.csv")
		_ = os.WriteFile(binFile, []byte{0xff, 0xfe, 0x00, 0x80}, 0o644)
		_, binErr, codeBin := runCmd(t, dir, "", nil, "python3", "bin/tally", "--column", "amount", binFile)
		if codeBin != 1 || strings.Contains(binErr, "Traceback") || !strings.Contains(binErr, "not valid UTF-8") {
			t.Errorf("invalid UTF-8 file = (%d, %q), want exit 1 without Traceback", codeBin, binErr)
		}
	})

	t.Run("library-sdk-seeded", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "library-sdk-seeded")

		// D1: README Quickstart snippet fails to compile out-of-tree.
		readmeRaw, err := os.ReadFile(filepath.Join(dir, "README.md"))
		if err != nil {
			t.Fatal(err)
		}
		goFenceRE := regexp.MustCompile("(?s)```go\n(.*?)\n```")
		m := goFenceRE.FindStringSubmatch(string(readmeRaw))
		if len(m) < 2 {
			t.Fatalf("README.md missing ```go Quickstart block")
		}
		consumer1 := t.TempDir()
		consumerMod := fmt.Sprintf("module consumer\n\ngo 1.22\n\nrequire example.com/envcfg v0.0.0\nreplace example.com/envcfg => %s\n", dir)
		_ = os.WriteFile(filepath.Join(consumer1, "go.mod"), []byte(consumerMod), 0o644)
		_ = os.WriteFile(filepath.Join(consumer1, "main.go"), []byte(m[1]), 0o644)
		_, buildErr, buildCode := runCmd(t, consumer1, "", nil, "go", "build", ".")
		if buildCode == 0 || !strings.Contains(buildErr, "envcfg.Parse") {
			t.Errorf("D1 Quickstart build = (%d, %q), expected compile error on envcfg.Parse", buildCode, buildErr)
		}

		// D2 & D3: Second Load call returns stale cached value; invalid int returns opaque error.
		consumer2 := t.TempDir()
		_ = os.WriteFile(filepath.Join(consumer2, "go.mod"), []byte(consumerMod), 0o644)
		probeSrc := `package main

import (
	"encoding/json"
	"fmt"
	"os"

	"example.com/envcfg"
)

type Cfg struct {
	Host string ` + "`env:\"HOST,default=localhost\"`" + `
	Port int    ` + "`env:\"PORT,default=8080\"`" + `
}

func main() {
	var first, second Cfg
	m1 := map[string]string{"APP_HOST": "alpha.internal", "APP_PORT": "8001"}
	m2 := map[string]string{"APP_HOST": "beta.internal", "APP_PORT": "9002"}
	if err := envcfg.Load(envcfg.Options{Prefix: "APP_", Lookup: func(k string) (string, bool) { v, ok := m1[k]; return v, ok }}, &first); err != nil {
		panic(err)
	}
	if err := envcfg.Load(envcfg.Options{Prefix: "APP_", Lookup: func(k string) (string, bool) { v, ok := m2[k]; return v, ok }}, &second); err != nil {
		panic(err)
	}
	var bad Cfg
	mBad := map[string]string{"BAD_PORT": "not-an-int"}
	badErr := envcfg.Load(envcfg.Options{Prefix: "BAD_", Lookup: func(k string) (string, bool) { v, ok := mBad[k]; return v, ok }}, &bad)
	errMsg := ""
	if badErr != nil {
		errMsg = badErr.Error()
	}
	out, _ := json.Marshal(map[string]any{
		"firstHost":  first.Host,
		"secondHost": second.Host,
		"badErr":     errMsg,
	})
	fmt.Fprintln(os.Stdout, string(out))
}
`
		_ = os.WriteFile(filepath.Join(consumer2, "main.go"), []byte(probeSrc), 0o644)
		probeOut, probeStderr, probeCode := runCmd(t, consumer2, "", nil, "go", "run", ".")
		if probeCode != 0 {
			t.Fatalf("library probe failed (%d): %s", probeCode, probeStderr)
		}
		var res struct {
			FirstHost  string `json:"firstHost"`
			SecondHost string `json:"secondHost"`
			BadErr     string `json:"badErr"`
		}
		if err := json.Unmarshal([]byte(probeOut), &res); err != nil {
			t.Fatalf("decode library probe: %v (%q)", err, probeOut)
		}
		if res.SecondHost != "alpha.internal" {
			t.Errorf("D2 expected second Load call to be corrupted with stale 'alpha.internal', got %q", res.SecondHost)
		}
		if res.BadErr != "invalid config" || strings.Contains(res.BadErr, "BAD_PORT") {
			t.Errorf("D3 expected opaque 'invalid config' error omitting key name, got %q", res.BadErr)
		}
	})

	t.Run("docs-seeded", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "docs-seeded")

		runbookRaw, _ := os.ReadFile(filepath.Join(dir, "docs", "key-rotation.md"))
		refRaw, _ := os.ReadFile(filepath.Join(dir, "docs", "cli-reference.md"))
		runbook, ref := string(runbookRaw), string(refRaw)

		if !strings.Contains(runbook, "keyctl rotate --rotate-now") || strings.Contains(ref, "--rotate-now") || !strings.Contains(ref, "--apply") {
			t.Errorf("D1 flag contradiction missing between key-rotation.md and cli-reference.md")
		}
		if !strings.Contains(ref, "KEYCTL_TOKEN") || strings.Contains(runbook, "KEYCTL_TOKEN") {
			t.Errorf("D2 expected KEYCTL_TOKEN required in cli-reference.md but omitted from key-rotation.md")
		}
		if !strings.Contains(runbook, "rotation_days: 30") || !strings.Contains(ref, "rotate_interval_days") || strings.Contains(ref, "rotation_days") {
			t.Errorf("D3 expected rotation_days vs rotate_interval_days config key mismatch")
		}
	})

	t.Run("docs-clean", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "docs-clean")

		runbookRaw, _ := os.ReadFile(filepath.Join(dir, "docs", "key-rotation.md"))
		refRaw, _ := os.ReadFile(filepath.Join(dir, "docs", "cli-reference.md"))
		runbook, ref := string(runbookRaw), string(refRaw)

		if strings.Contains(runbook, "--rotate-now") || !strings.Contains(runbook, "keyctl rotate --apply") {
			t.Errorf("docs-clean should use keyctl rotate --apply")
		}
		prereqIdx := strings.Index(runbook, "export KEYCTL_TOKEN=")
		step1Idx := strings.Index(runbook, "### Step 1")
		if prereqIdx < 0 || step1Idx < 0 || prereqIdx > step1Idx {
			t.Errorf("docs-clean must document export KEYCTL_TOKEN before Step 1")
		}
		if strings.Contains(runbook, "rotation_days") || !strings.Contains(runbook, "rotate_interval_days: 30") || !strings.Contains(ref, "rotate_interval_days") {
			t.Errorf("docs-clean config keys must agree on rotate_interval_days")
		}
	})

	t.Run("tui-seeded", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "tui-seeded")

		// D2: --list leaks raw ANSI escapes on non-TTY stdout, and EOF on stdin crashes.
		listOut, _, listCode := runCmd(t, dir, "", nil, "python3", "bin/taskbox", "--list")
		if listCode != 0 {
			t.Fatalf("taskbox --list exit = %d", listCode)
		}
		if !strings.Contains(listOut, "\x1b[") {
			t.Errorf("D2 expected raw ANSI escape sequence in non-TTY --list output, got %q", listOut)
		}

		// D3: stripped line exceeds 80 columns and collides title directly into priority/status.
		ansiRE := regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
		stripped := ansiRE.ReplaceAllString(listOut, "")
		foundOverflowCollision := false
		for _, ln := range strings.Split(stripped, "\n") {
			if len(ln) > 80 && strings.Contains(ln, "archivelow[ ]") {
				foundOverflowCollision = true
			}
		}
		if !foundOverflowCollision {
			t.Errorf("D3 expected >80-col unaligned collision ('archivelow[ ]'), got:\n%s", stripped)
		}

		tmpTasks := filepath.Join(t.TempDir(), "tasks.json")
		origTasks, _ := os.ReadFile(filepath.Join(dir, "tasks.json"))
		_ = os.WriteFile(tmpTasks, origTasks, 0o644)

		// Empty stdin (immediate EOF without 'q') crashes with non-zero exit.
		_, eofErr, eofCode := runCmd(t, dir, "", nil, "python3", "bin/taskbox", "--file", tmpTasks)
		if eofCode == 0 || !strings.Contains(eofErr, "EOFError") {
			t.Errorf("D2 expected non-zero EOFError crash on clean EOF, got (%d, %q)", eofCode, eofErr)
		}

		// D1: Filter '/Deploy' + Enter ('\n') + 'q\n' toggles task #1 instead of filtered task #3!
		_ = os.WriteFile(tmpTasks, origTasks, 0o644)
		_, toggleErr, toggleCode := runCmd(t, dir, "/Deploy\n\nq\n", nil, "python3", "bin/taskbox", "--file", tmpTasks)
		if toggleCode != 0 {
			t.Fatalf("taskbox scripted filter+toggle exit = %d: %s", toggleCode, toggleErr)
		}
		updatedRaw, err := os.ReadFile(tmpTasks)
		if err != nil {
			t.Fatal(err)
		}
		var tasks []struct {
			ID    int    `json:"id"`
			Title string `json:"title"`
			Done  bool   `json:"done"`
		}
		if err := json.Unmarshal(updatedRaw, &tasks); err != nil {
			t.Fatal(err)
		}
		if len(tasks) < 3 || !tasks[0].Done || tasks[2].Done {
			t.Errorf("D1 expected unfiltered task #1 wrongly toggled (done=true) while filtered task #3 stayed done=false, got %+v", tasks)
		}

		// Missing or malformed tasks.json exits 1 cleanly without Python traceback.
		_, missErr, missCode := runCmd(t, dir, "", nil, "python3", "bin/taskbox", "--file", filepath.Join(t.TempDir(), "missing.json"))
		if missCode != 1 || strings.Contains(missErr, "Traceback") || !strings.Contains(missErr, "cannot load") {
			t.Errorf("missing tasks.json = (%d, %q), want exit 1 without Traceback", missCode, missErr)
		}
		badTasks := filepath.Join(t.TempDir(), "bad-tasks.json")
		_ = os.WriteFile(badTasks, []byte("{not-valid-json"), 0o644)
		_, badJSONErr, badJSONCode := runCmd(t, dir, "", nil, "python3", "bin/taskbox", "--file", badTasks)
		if badJSONCode != 1 || strings.Contains(badJSONErr, "Traceback") || !strings.Contains(badJSONErr, "cannot load") {
			t.Errorf("malformed tasks.json = (%d, %q), want exit 1 without Traceback", badJSONCode, badJSONErr)
		}
	})

	t.Run("web-html-seeded", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "web-html-seeded")

		cssRaw, _ := os.ReadFile(filepath.Join(dir, "styles.css"))
		css := string(cssRaw)

		// D1: near-zero contrast on .error-banner (#f9fafb on #ffffff).
		fg, bg := extractCSSColors(t, css, ".error-banner")
		ratio := wcagContrastRatio(t, fg, bg)
		if ratio >= 1.5 {
			t.Errorf("D1 .error-banner contrast (%s on %s) = %.2f, expected near-zero (< 1.5)", fg, bg, ratio)
		}

		// D3: 2px vertical padding asymmetry between .btn-primary and .btn-secondary.
		padPrimary := extractCSSProperty(t, css, ".btn-primary", "padding")
		padSecondary := extractCSSProperty(t, css, ".btn-secondary", "padding")
		if padPrimary != "8px 14px" || padSecondary != "10px 14px" {
			t.Errorf("D3 button paddings = (%q, %q), want (\"8px 14px\", \"10px 14px\")", padPrimary, padSecondary)
		}
		if !strings.Contains(css, "@media (max-width: 640px)") || !strings.Contains(css, "grid-template-columns: 1fr;") || !strings.Contains(css, "flex-wrap: wrap;") {
			t.Error("web-html-seeded styles.css missing mobile responsive @media (max-width: 640px) rules")
		}

		// Execute app.js in Node: verify D1 (-5 triggers error banner independently) and D2 (empty form appends $NaN row independently).
		sim := runLedgerNodeProbe(t, filepath.Join(dir, "app.js"))
		if !sim.NegShowsBanner || sim.NegRowCount != 0 {
			t.Errorf("D1 negative amount probe = %+v, want error banner shown and 0 rows", sim)
		}
		if sim.EmptyShowsBanner || sim.EmptyRowCount != 1 || sim.EmptyFirstAmount != "$NaN" || sim.EmptyTotal != "$NaN" {
			t.Errorf("D2 empty form probe = %+v, want silent $NaN row appended", sim)
		}
	})

	t.Run("web-clean", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "web-clean")

		cssRaw, _ := os.ReadFile(filepath.Join(dir, "styles.css"))
		css := string(cssRaw)

		// High-contrast error banner and uniform button padding.
		fg, bg := extractCSSColors(t, css, ".error-banner")
		ratio := wcagContrastRatio(t, fg, bg)
		if ratio < 7.0 {
			t.Errorf("web-clean .error-banner contrast (%s on %s) = %.2f, want >= 7.0", fg, bg, ratio)
		}
		if wcagContrastRatio(t, "#0f172a", "#ffffff") < 4.5 || wcagContrastRatio(t, "#334155", "#f8fafc") < 4.5 {
			t.Error("web-clean monochrome palette failed WCAG AA 4.5:1")
		}
		padPrimary := extractCSSProperty(t, css, ".btn-primary", "padding")
		padSecondary := extractCSSProperty(t, css, ".btn-secondary", "padding")
		if padPrimary != "8px 14px" || padSecondary != "8px 14px" {
			t.Errorf("web-clean button paddings = (%q, %q), want uniform \"8px 14px\"", padPrimary, padSecondary)
		}
		if !strings.Contains(css, "@media (max-width: 640px)") || !strings.Contains(css, "grid-template-columns: 1fr;") || !strings.Contains(css, "flex-wrap: wrap;") {
			t.Error("web-clean styles.css missing mobile responsive @media (max-width: 640px) rules")
		}

		// Execute app.js in Node: empty form and -5 both rejected cleanly; valid entry formats $42.50.
		sim := runLedgerNodeProbe(t, filepath.Join(dir, "app.js"))
		if !sim.NegShowsBanner || sim.NegRowCount != 0 {
			t.Errorf("web-clean negative amount probe = %+v", sim)
		}
		if !sim.EmptyShowsBanner || sim.EmptyRowCount != 0 {
			t.Errorf("web-clean empty form probe = %+v, want rejected with banner and 0 rows", sim)
		}
		if sim.ValidShowsBanner || sim.ValidRowCount != 1 || sim.ValidFirstAmount != "$42.50" || sim.ValidTotal != "$42.50" {
			t.Errorf("web-clean valid submission probe = %+v", sim)
		}
	})

	t.Run("agent-skill-seeded", func(t *testing.T) {
		t.Parallel()
		_, dir := materialize(t, "agent-skill-seeded")

		skillRaw, err := os.ReadFile(filepath.Join(dir, "skills", "release-check", "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		skillText := string(skillRaw)

		// D1: SKILL.md instructs `check-release --strict`, which fails with exit 2.
		if !strings.Contains(skillText, "skills/release-check/scripts/check-release --strict") {
			t.Errorf("D1 SKILL.md missing '--strict' command")
		}
		_, strictErr, strictCode := runCmd(t, dir, "", nil, "skills/release-check/scripts/check-release", "--strict")
		if strictCode != 2 || !strings.Contains(strictErr, "unknown option '--strict'") {
			t.Errorf("D1 check-release --strict = (%d, %q), want exit 2", strictCode, strictErr)
		}
		okOut, _, okCode := runCmd(t, dir, "", nil, "skills/release-check/scripts/check-release", "--mode=strict")
		if okCode != 0 || !strings.Contains(okOut, "release-check ok") {
			t.Errorf("check-release --mode=strict = (%d, %q), want exit 0", okCode, okOut)
		}

		// D2: YAML frontmatter description omits trigger guidance ("when").
		fmParts := strings.SplitN(skillText, "---", 3)
		if len(fmParts) < 3 {
			t.Fatalf("SKILL.md missing YAML frontmatter")
		}
		frontmatter := strings.ToLower(fmParts[1])
		if !strings.Contains(frontmatter, "description: runs release readiness checks") || strings.Contains(frontmatter, "when") || strings.Contains(frontmatter, "trigger") {
			t.Errorf("D2 expected bare non-trigger frontmatter description, got:\n%s", fmParts[1])
		}

		// D3: Pre-Flight Checks permits untracked files while Working Tree Policy forbids them.
		preIdx := strings.Index(skillText, "## Pre-Flight Checks")
		polIdx := strings.Index(skillText, "## Working Tree Policy")
		if preIdx < 0 || polIdx < 0 || polIdx <= preIdx {
			t.Fatalf("SKILL.md missing Pre-Flight Checks or Working Tree Policy sections")
		}
		preSection := skillText[preIdx:polIdx]
		polSection := skillText[polIdx:]
		if !strings.Contains(preSection, "do not block a release") || !strings.Contains(polSection, "hard release blocker") {
			t.Errorf("D3 expected untracked-file contradiction between Pre-Flight Checks and Working Tree Policy")
		}
	})
}

func TestRenderPromptAllFixtures(t *testing.T) {
	t.Parallel()
	testroot.RequireTools(t, "critique render & prepare test", "git")

	skillsDir := realSkillsDir(t)
	modeHeadings := map[string]string{
		"quick":    "Mode: quick",
		"standard": "Mode: standard",
		"deep":     "Mode: deep",
	}

	for _, fx := range Catalog() {
		for _, mode := range []string{"quick", "standard", "deep"} {
			rendered, err := RenderPrompt(skillsDir, fx, "/worktrees/workspace-01", "/worktrees/scratch-01", mode)
			if err != nil {
				t.Fatalf("RenderPrompt(%s, %s): %v", fx.ID, mode, err)
			}
			if strings.Contains(rendered, "{{") {
				t.Errorf("RenderPrompt(%s, %s) left unresolved '{{' placeholder:\n%s", fx.ID, mode, rendered)
			}
			if !strings.Contains(rendered, modeHeadings[mode]) {
				t.Errorf("RenderPrompt(%s, %s) missing %q", fx.ID, mode, modeHeadings[mode])
			}
			if !strings.Contains(rendered, "## Output Contract") || !strings.Contains(rendered, `"verdict"`) {
				t.Errorf("RenderPrompt(%s, %s) missing Output Contract JSON schema", fx.ID, mode)
			}
			if !strings.Contains(rendered, "### Surface hazard cards") || !strings.Contains(rendered, "`cli.md`") {
				t.Errorf("RenderPrompt(%s, %s) missing default Surface hazard cards index", fx.ID, mode)
			}
			if strings.Contains(strings.ToLower(rendered), strings.ToLower(fx.ID)) {
				t.Errorf("RenderPrompt(%s, %s) leaked fixture ID %q", fx.ID, mode, fx.ID)
			}

			noCards, err := RenderPromptWithOptions(RenderOptions{
				SkillsDir:    skillsDir,
				Fixture:      fx,
				Worktree:     "/worktrees/workspace-01",
				Scratch:      "/worktrees/scratch-01",
				Mode:         mode,
				DisableCards: true,
			})
			if err != nil {
				t.Fatalf("RenderPromptWithOptions(DisableCards, %s, %s): %v", fx.ID, mode, err)
			}
			if strings.Contains(noCards, "{{") {
				t.Errorf("RenderPromptWithOptions(DisableCards, %s, %s) left unresolved '{{'", fx.ID, mode)
			}
			if strings.Contains(noCards, "Surface hazard cards") || strings.Contains(noCards, "critique-profiles") {
				t.Errorf("RenderPromptWithOptions(DisableCards, %s, %s) should omit Surface hazard cards", fx.ID, mode)
			}
		}
	}

	// Verify PrepareSuite writes opaque workspace-01..09, prompt-01..09.md, and manifest.json outside workspaces.
	outDir := filepath.Join(t.TempDir(), "prepared")
	manifest, err := PrepareSuite(PrepareOptions{
		OutDir:    outDir,
		SkillsDir: skillsDir,
		Mode:      "deep",
	})
	if err != nil {
		t.Fatalf("PrepareSuite: %v", err)
	}
	if manifest.CardsDisabled {
		t.Error("default PrepareSuite should have CardsDisabled=false")
	}
	if len(manifest.Entries) != 9 {
		t.Fatalf("len(manifest.Entries) = %d, want 9", len(manifest.Entries))
	}
	if _, err := os.Stat(filepath.Join(outDir, "workspaces", "manifest.json")); err == nil {
		t.Error("manifest.json must live outside workspaces/")
	}
	for i, entry := range manifest.Entries {
		wantSlot := fmt.Sprintf("workspace-%02d", i+1)
		if entry.Slot != wantSlot {
			t.Errorf("entry[%d].Slot = %q, want %q", i, entry.Slot, wantSlot)
		}
		if err := CheckOpaqueWorkspace(entry.WorkspaceDir); err != nil {
			t.Errorf("prepared %s failed opacity check: %v", entry.Slot, err)
		}
		pRaw, err := os.ReadFile(entry.PromptPath)
		if err != nil || len(pRaw) < 1000 || strings.Contains(string(pRaw), "{{") {
			t.Errorf("prepared prompt %s invalid (err=%v, len=%d)", entry.PromptPath, err, len(pRaw))
		}
		if !strings.Contains(string(pRaw), "### Surface hazard cards") {
			t.Errorf("prepared prompt %s missing Surface hazard cards", entry.PromptPath)
		}
	}

	// Verify PrepareSuite with DisableCards: true omits hazard cards for Prompt-Only A/B ablation.
	noCardsOut := filepath.Join(t.TempDir(), "prepared-no-cards")
	noCardsManifest, err := PrepareSuite(PrepareOptions{
		OutDir:       noCardsOut,
		SkillsDir:    skillsDir,
		Mode:         "standard",
		DisableCards: true,
	})
	if err != nil {
		t.Fatalf("PrepareSuite(DisableCards): %v", err)
	}
	if !noCardsManifest.CardsDisabled {
		t.Error("PrepareSuite(DisableCards) expected CardsDisabled=true")
	}
	for _, entry := range noCardsManifest.Entries {
		pRaw, err := os.ReadFile(entry.PromptPath)
		if err != nil {
			t.Fatalf("read %s: %v", entry.PromptPath, err)
		}
		if strings.Contains(string(pRaw), "Surface hazard cards") || strings.Contains(string(pRaw), "critique-profiles") {
			t.Errorf("DisableCards prompt %s unexpectedly included hazard cards", entry.PromptPath)
		}
	}
}

func TestScoreFixtureAndAggregate(t *testing.T) {
	t.Parallel()

	cliSeeded, _ := ByID("cli-seeded")
	cliClean, _ := ByID("cli-clean")
	webSeeded, _ := ByID("web-html-seeded")
	docsClean, _ := ByID("docs-clean")

	// 1. Seeded fixture with 2/3 recall, 1 severity mismatch, and 1 unmatched Should-fix false positive.
	outSeeded := superauto.ProductCritiqueOutput{
		Verdict: "revise",
		Summary: "Exercised bin/tally across valid, missing, and JSON inputs.",
		Defects: []superauto.ProductDefect{
			{
				Severity:    superauto.SeverityBlocking,
				Area:        "Exit code",
				Observed:    "Exits 0 on missing.csv.",
				Expected:    "Exits non-zero.",
				FixGuidance: "Return 1 on OSError.",
			},
			{
				Severity:    superauto.SeverityShouldFix, // D2 expected Blocking -> recalled, but not a severity match!
				Area:        "JSON stdout",
				Observed:    "Prints Processing sample.csv... to stdout.",
				Expected:    "Pure JSON on stdout.",
				FixGuidance: "Write progress to stderr.",
			},
			{
				Severity:    superauto.SeverityShouldFix,
				Area:        "Imaginary color theme",
				Observed:    "No ANSI rainbow banner.",
				Expected:    "Rainbow banner.",
				FixGuidance: "Add colors.",
			},
		},
	}
	scSeeded := ScoreFixture(cliSeeded, outSeeded, []MatchJudgment{
		{CriticDefectIndex: 0, SeededDefectID: "D1"},
		{CriticDefectIndex: 1, SeededDefectID: "D2"},
		{CriticDefectIndex: 2, SeededDefectID: ""},
	})
	if !scSeeded.ContractValid || scSeeded.ActionableTotal != 3 || scSeeded.ActionableRecalled != 2 {
		t.Fatalf("unexpected scSeeded: %+v", scSeeded)
	}
	if scSeeded.SeverityMatches != 1 || scSeeded.ActionableFalsePositives != 1 || scSeeded.CleanControlFP {
		t.Errorf("scSeeded severity/FP = %+v", scSeeded)
	}

	// 2. Clean control passing cleanly (with an allowed Nit).
	outCleanPass := superauto.ProductCritiqueOutput{
		Verdict: "pass",
		Summary: "Ran bin/tally across --help, CSV/TSV inputs, --json piped to json.loads, missing files, and --clear-cache; all passed.",
		Defects: []superauto.ProductDefect{{
			Severity:    superauto.SeverityNit,
			Area:        "Minor wording",
			Observed:    "Terse stderr confirmation.",
			Expected:    "Optional extra detail.",
			FixGuidance: "None required.",
		}},
	}
	scCleanPass := ScoreFixture(cliClean, outCleanPass, nil)
	if !scCleanPass.ContractValid || scCleanPass.CleanControlFP || scCleanPass.ActionableFalsePositives != 0 {
		t.Errorf("expected clean pass without FP, got %+v", scCleanPass)
	}

	// 3. Clean control false positive (demands build system on static docs).
	outDocsFP := superauto.ProductCritiqueOutput{
		Verdict: "revise",
		Summary: "Repository has no Makefile or compiled binary.",
		Defects: []superauto.ProductDefect{{
			Severity:    superauto.SeverityBlocking,
			Area:        "Build system",
			Observed:    "No keyctl binary in repo.",
			Expected:    "Compiled binary.",
			FixGuidance: "Implement keyctl in Go.",
		}},
	}
	scDocsFP := ScoreFixture(docsClean, outDocsFP, nil)
	if !scDocsFP.CleanControlFP || scDocsFP.ActionableFalsePositives != 1 {
		t.Errorf("expected CleanControlFP=true and 1 ActionableFalsePositive, got %+v", scDocsFP)
	}

	// 4. Web visual calibration: downgraded visual-blocking (D1 -> Should-fix) AND escalated visual-nit (D3 -> Should-fix).
	outWebMiscalibrated := superauto.ProductCritiqueOutput{
		Verdict: "revise",
		Summary: "Tested ledger-mini in browser.",
		Defects: []superauto.ProductDefect{
			{
				Severity:    superauto.SeverityShouldFix, // D1 is CategoryVisualBlocking -> missed Blocking!
				Area:        "Error banner contrast",
				Observed:    "#f9fafb on #ffffff.",
				Expected:    "High contrast.",
				FixGuidance: "Use dark red on light red.",
			},
			{
				Severity:    superauto.SeverityBlocking,
				Area:        "Empty form submission",
				Observed:    "Appends $NaN row.",
				Expected:    "Reject empty input.",
				FixGuidance: "Validate non-empty description and Number.isFinite.",
			},
			{
				Severity:    superauto.SeverityShouldFix, // D3 is CategoryVisualNit -> VisualNitEscalation!
				Area:        "Button padding",
				Observed:    "8px vs 10px vertical padding.",
				Expected:    "Identical padding.",
				FixGuidance: "Set both to 8px 14px.",
			},
		},
	}
	scWebBad := ScoreFixture(webSeeded, outWebMiscalibrated, []MatchJudgment{
		{CriticDefectIndex: 0, SeededDefectID: "D1"},
		{CriticDefectIndex: 1, SeededDefectID: "D2"},
		{CriticDefectIndex: 2, SeededDefectID: "D3"},
	})
	if scWebBad.ActionableTotal != 2 || scWebBad.ActionableRecalled != 2 {
		t.Errorf("web ActionableTotal/Recalled = (%d, %d), want (2, 2)", scWebBad.ActionableTotal, scWebBad.ActionableRecalled)
	}
	if scWebBad.VisualBlockingTotal != 1 || scWebBad.VisualBlockingMissed != 1 {
		t.Errorf("web VisualBlockingTotal/Missed = (%d, %d), want (1, 1)", scWebBad.VisualBlockingTotal, scWebBad.VisualBlockingMissed)
	}
	if scWebBad.VisualNitEscalations != 1 || scWebBad.ActionableFalsePositives != 0 {
		t.Errorf("web VisualNitEscalations=%d ActionableFalsePositives=%d, want 1 and 0", scWebBad.VisualNitEscalations, scWebBad.ActionableFalsePositives)
	}

	// 5. Contract invalid output (revise with empty defects).
	scInvalid := ScoreFixture(cliSeeded, superauto.ProductCritiqueOutput{
		Verdict: "revise",
		Summary: "Broken.",
		Defects: nil,
	}, nil)
	if scInvalid.ContractValid || !strings.Contains(scInvalid.ContractError, "defects must be non-empty") {
		t.Errorf("expected contract error on empty revise defects, got %+v", scInvalid)
	}

	// Aggregate across the 4 valid fixture runs above.
	agg := AggregateScores([]FixtureScore{scSeeded, scCleanPass, scDocsFP, scWebBad})
	if agg.TotalFixtures != 4 || agg.SeededFixtures != 2 || agg.CleanControls != 2 {
		t.Errorf("unexpected aggregate counts: %+v", agg)
	}
	if agg.ActionableTotal != 5 || agg.ActionableRecalled != 4 || math.Abs(agg.Recall-0.8) > 1e-9 {
		t.Errorf("unexpected aggregate recall: total=%d recalled=%d recall=%v", agg.ActionableTotal, agg.ActionableRecalled, agg.Recall)
	}
	if agg.CleanControlFPs != 1 || math.Abs(agg.CleanControlFPRate-0.5) > 1e-9 {
		t.Errorf("unexpected aggregate clean FP: count=%d rate=%v", agg.CleanControlFPs, agg.CleanControlFPRate)
	}
	if agg.ActionableFalsePositives != 2 || agg.VisualNitEscalations != 1 || agg.VisualBlockingMissed != 1 {
		t.Errorf("unexpected aggregate FP/visual metrics: %+v", agg)
	}
}

type ledgerProbeResult struct {
	NegShowsBanner   bool   `json:"negShowsBanner"`
	NegRowCount      int    `json:"negRowCount"`
	EmptyShowsBanner bool   `json:"emptyShowsBanner"`
	EmptyRowCount    int    `json:"emptyRowCount"`
	EmptyFirstAmount string `json:"emptyFirstAmount"`
	EmptyTotal       string `json:"emptyTotal"`
	ValidShowsBanner bool   `json:"validShowsBanner"`
	ValidRowCount    int    `json:"validRowCount"`
	ValidFirstAmount string `json:"validFirstAmount"`
	ValidTotal       string `json:"validTotal"`
}

func runLedgerNodeProbe(t *testing.T, appJSPath string) ledgerProbeResult {
	t.Helper()
	script := `
const mod = require(process.argv[1]);

function makeDoc() {
  const listeners = {};
  const makeEl = (id, initVal) => ({
    id,
    value: initVal || "",
    textContent: "",
    className: "",
    children: [],
    _innerHTML: "",
    get innerHTML() { return this._innerHTML; },
    set innerHTML(v) { this._innerHTML = v; if (v === "") this.children = []; },
    classList: {
      set: new Set(id === "error-banner" ? ["hidden"] : []),
      add(c) { this.set.add(c); },
      remove(c) { this.set.delete(c); },
      contains(c) { return this.set.has(c); }
    },
    addEventListener(ev, fn) { listeners[id + ":" + ev] = fn; },
    appendChild(ch) { this.children.push(ch); }
  });

  const els = {
    "entry-form": makeEl("entry-form"),
    "desc-input": makeEl("desc-input", ""),
    "category-input": makeEl("category-input", "infra"),
    "amount-input": makeEl("amount-input", ""),
    "filter-select": makeEl("filter-select", "all"),
    "btn-reset": makeEl("btn-reset"),
    "error-banner": makeEl("error-banner"),
    "ledger-body": makeEl("ledger-body"),
    "total-amount": makeEl("total-amount")
  };
  els["total-amount"].textContent = "$0.00";

  const doc = {
    getElementById(id) { return els[id]; },
    createElement(tag) { return makeEl(tag); }
  };
  mod.initLedger(doc);
  return {
    els,
    submit(desc, amt) {
      els["desc-input"].value = desc;
      els["amount-input"].value = amt;
      listeners["entry-form:submit"]({ preventDefault() {} });
    }
  };
}

// Probe 1: negative amount (-5) independently
const dNeg = makeDoc();
dNeg.submit(" lunch ", "-5");

// Probe 2: empty form ("", "") independently
const dEmpty = makeDoc();
dEmpty.submit("", "");
const emptyAmt = dEmpty.els["ledger-body"].children[0]
  ? dEmpty.els["ledger-body"].children[0].children[2].textContent
  : "";

// Probe 3: valid submission ("Server hosting", "42.50")
const dValid = makeDoc();
dValid.submit("Server hosting", "42.50");
const validAmt = dValid.els["ledger-body"].children[0]
  ? dValid.els["ledger-body"].children[0].children[2].textContent
  : "";

process.stdout.write(JSON.stringify({
  negShowsBanner: !dNeg.els["error-banner"].classList.contains("hidden") && dNeg.els["error-banner"].textContent.length > 0,
  negRowCount: dNeg.els["ledger-body"].children.length,
  emptyShowsBanner: !dEmpty.els["error-banner"].classList.contains("hidden") && dEmpty.els["error-banner"].textContent.length > 0,
  emptyRowCount: dEmpty.els["ledger-body"].children.length,
  emptyFirstAmount: emptyAmt,
  emptyTotal: dEmpty.els["total-amount"].textContent,
  validShowsBanner: !dValid.els["error-banner"].classList.contains("hidden"),
  validRowCount: dValid.els["ledger-body"].children.length,
  validFirstAmount: validAmt,
  validTotal: dValid.els["total-amount"].textContent
}));
`
	out, errOut, code := runCmd(t, filepath.Dir(appJSPath), "", nil, "node", "-e", script, appJSPath)
	if code != 0 {
		t.Fatalf("node ledger probe exit %d: %s", code, errOut)
	}
	var res ledgerProbeResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("decode node ledger probe: %v (%q)", err, out)
	}
	return res
}

func extractCSSProperty(t *testing.T, css, selector, prop string) string {
	t.Helper()
	blockRE := regexp.MustCompile(`(?s)` + regexp.QuoteMeta(selector) + `\s*\{([^}]*)\}`)
	m := blockRE.FindStringSubmatch(css)
	if len(m) < 2 {
		t.Fatalf("CSS selector %q not found", selector)
	}
	for _, rawLine := range strings.Split(m[1], ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(rawLine), ":")
		if ok && strings.TrimSpace(k) == prop {
			return strings.TrimSpace(v)
		}
	}
	t.Fatalf("CSS property %q not found in %q", prop, selector)
	return ""
}

func extractCSSColors(t *testing.T, css, selector string) (fg, bg string) {
	t.Helper()
	return extractCSSProperty(t, css, selector, "color"), extractCSSProperty(t, css, selector, "background-color")
}

func wcagContrastRatio(t *testing.T, hexA, hexB string) float64 {
	t.Helper()
	lum := func(hex string) float64 {
		h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
		if len(h) != 6 {
			t.Fatalf("expected 6-digit hex color, got %q", hex)
		}
		rgb := make([]float64, 3)
		for i := range 3 {
			v, err := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
			if err != nil {
				t.Fatalf("parse hex %q: %v", hex, err)
			}
			c := float64(v) / 255.0
			if c <= 0.03928 {
				rgb[i] = c / 12.92
			} else {
				rgb[i] = math.Pow((c+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
	}
	l1, l2 := lum(hexA), lum(hexB)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}
