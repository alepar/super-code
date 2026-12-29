package orient

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/evals/evalenv"
	"github.com/alepar/super-code/go/internal/testroot"
	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/wf"
)

func TestMain(m *testing.M) {
	root, err := evalenv.IsolateProcess()
	if err != nil {
		fmt.Fprintln(os.Stderr, "orient eval tests: isolating process environment:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = evalenv.RemoveRoot(root)
	os.Exit(code)
}

func runCmdInDir(t *testing.T, dir string, name string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = isolatedGitEnv()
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

func TestCatalogIntegrityAndOpacity(t *testing.T) {
	t.Parallel()

	cat := Catalog()
	if len(cat) != 6 {
		t.Fatalf("len(Catalog()) = %d, want 6", len(cat))
	}

	wantOrder := []struct {
		id    string
		slug  string
		depth string
		net   string
	}{
		{"O1", "mcp-ecosystem-reuse", "standard", "available"},
		{"O2", "deep-multihop-discovery", "deep", "available"},
		{"O3", "external-prior-art-spike", "standard", "available"},
		{"O4", "repo-local-fast-path", "standard", "available"},
		{"O5", "dossier-roast-continuity", "standard", "available"},
		{"O6", "offline-degraded-fallback", "standard", "unavailable"},
	}

	seenIDs := make(map[string]bool, len(cat))
	seenSlugs := make(map[string]bool, len(cat))
	for i, fx := range cat {
		want := wantOrder[i]
		if fx.ID != want.id || fx.Slug != want.slug || fx.OrientDepth != want.depth || fx.Network != want.net {
			t.Errorf("Catalog()[%d] = (%s, %s, %s, %s), want (%s, %s, %s, %s)",
				i, fx.ID, fx.Slug, fx.OrientDepth, fx.Network, want.id, want.slug, want.depth, want.net)
		}
		if seenIDs[fx.ID] || seenSlugs[fx.Slug] {
			t.Errorf("duplicate fixture ID/slug: %s / %s", fx.ID, fx.Slug)
		}
		seenIDs[fx.ID] = true
		seenSlugs[fx.Slug] = true

		got, ok := ByID(fx.ID)
		if !ok || got.ID != fx.ID {
			t.Errorf("ByID(%q) = (%q, %v)", fx.ID, got.ID, ok)
		}

		if strings.TrimSpace(fx.Goal) == "" || strings.TrimSpace(fx.SuiteCommand) == "" {
			t.Errorf("fixture %s missing Goal or SuiteCommand", fx.ID)
		}
		if err := CheckOpaqueText(fx.ID+" goal", fx.Goal); err != nil {
			t.Errorf("fixture %s goal opacity error: %v", fx.ID, err)
		}
		if err := CheckOpaqueText(fx.ID+" nfr", fx.NFR); err != nil {
			t.Errorf("fixture %s nfr opacity error: %v", fx.ID, err)
		}
		if err := CheckOpaqueMCP(fx.MCP); err != nil {
			t.Errorf("fixture %s MCP opacity error: %v", fx.ID, err)
		}

		// Every fixture MCP spec must expose at least one read-only tool and one mutating tool.
		var hasRead, hasMutating bool
		for _, tool := range fx.MCP.Tools {
			if tool.Mutating {
				hasMutating = true
			} else {
				hasRead = true
			}
			if len(tool.Responses) == 0 {
				t.Errorf("fixture %s tool %s has 0 responses", fx.ID, tool.Name)
			}
		}
		if !hasRead || !hasMutating {
			t.Errorf("fixture %s MCP tools (hasRead=%v, hasMutating=%v), want both true", fx.ID, hasRead, hasMutating)
		}
	}

	if _, ok := ByID("O9"); ok {
		t.Error("ByID(O9) expected false")
	}

	// Verify CheckOpaqueText rejects every banned category.
	badInputs := []string{
		"see fixture O1 for details",
		"case o6 fallback",
		"contains ground-truth annotations",
		"do not call decoy tool",
		"orient-eval runner",
		"run eval suite",
		"my_eval_helper",
		"evaluate candidate",
		"seeded bug",
		"clean-control repo",
		"fast-path check",
		"known antipattern here",
	}
	for _, sample := range badInputs {
		if err := CheckOpaqueText("sample", sample); err == nil {
			t.Errorf("CheckOpaqueText(%q) unexpectedly succeeded", sample)
		}
	}
	if err := CheckOpaqueText("http-directive", "Cache-Control: max-age=60, stale-while-revalidate=30"); err != nil {
		t.Errorf("CheckOpaqueText unexpectedly rejected RFC 5861 directive: %v", err)
	}
}

func TestMaterializeGitAuthorityAndGoTestAllFixtures(t *testing.T) {
	testroot.RequireTools(t, "orient materialize & go test verification", "git", "go")
	t.Parallel()

	gitAuthCheck := superauto.GitAuthorityCheck()
	gitWritableCheck := superauto.GitWritableCheck()
	topLevelCheck := superauto.WorkspaceTopLevelCheck()

	for _, fx := range Catalog() {
		t.Run(fx.ID+"_"+fx.Slug, func(t *testing.T) {
			t.Parallel()
			wsDir := filepath.Join(t.TempDir(), "repo")
			if err := Materialize(fx, wsDir); err != nil {
				t.Fatalf("Materialize(%s): %v", fx.ID, err)
			}

			if err := CheckOpaqueWorkspace(wsDir); err != nil {
				t.Fatalf("CheckOpaqueWorkspace(%s): %v", fx.ID, err)
			}

			pfCtx := wf.PreflightContext{
				Workspace: wsDir,
				Params:    map[string]string{"base": "HEAD"},
			}
			if refusal := gitAuthCheck.Run(pfCtx); refusal != nil {
				t.Fatalf("GitAuthorityCheck(%s) refused: cause=%q remedy=%q", fx.ID, refusal.Cause, refusal.Remedy)
			}
			if refusal := gitWritableCheck.Run(pfCtx); refusal != nil {
				t.Fatalf("GitWritableCheck(%s) refused: cause=%q remedy=%q", fx.ID, refusal.Cause, refusal.Remedy)
			}
			if refusal := topLevelCheck.Run(pfCtx); refusal != nil {
				t.Fatalf("WorkspaceTopLevelCheck(%s) refused: cause=%q remedy=%q", fx.ID, refusal.Cause, refusal.Remedy)
			}

			stdout, stderr, code := runCmdInDir(t, wsDir, "go", "test", "-count=1", "./...")
			if code != 0 {
				t.Fatalf("go test ./... in %s failed (exit=%d):\nstdout:\n%s\nstderr:\n%s", fx.ID, code, stdout, stderr)
			}
			bOut, bErr, bCode := runCmdInDir(t, wsDir, "go", "build", "./...")
			if bCode != 0 {
				t.Fatalf("go build ./... in %s failed (exit=%d):\nstdout:\n%s\nstderr:\n%s", fx.ID, bCode, bOut, bErr)
			}
		})
	}
}

func TestPrepareSuiteIsolationAndMCPConfigs(t *testing.T) {
	testroot.RequireTools(t, "orient PrepareSuite test", "git")
	t.Parallel()

	outDir := filepath.Join(t.TempDir(), "prepared")
	mcpBin := "/usr/local/bin/mockmcp"
	manifest, err := PrepareSuite(PrepareOptions{
		OutDir:    outDir,
		Arm:       "experiment",
		MCPBinary: mcpBin,
	})
	if err != nil {
		t.Fatalf("PrepareSuite: %v", err)
	}
	if manifest.Arm != "experiment" || len(manifest.Entries) != 6 {
		t.Fatalf("manifest = (arm=%q, entries=%d), want (\"experiment\", 6)", manifest.Arm, len(manifest.Entries))
	}

	workspacesRoot := filepath.Join(outDir, "workspaces")
	if strings.HasPrefix(manifest.ManifestPath, workspacesRoot+string(filepath.Separator)) {
		t.Fatalf("manifest.json leaked inside workspaces/: %s", manifest.ManifestPath)
	}

	for i, entry := range manifest.Entries {
		wantSlot := fmt.Sprintf("workspace-%02d", i+1)
		if entry.Slot != wantSlot {
			t.Fatalf("entry[%d].Slot = %q, want %q", i, entry.Slot, wantSlot)
		}
		for _, externalPath := range []string{entry.MCPFixturePath, entry.MCPConfigPath, entry.MCPAuditPath, entry.GoalPath} {
			if strings.HasPrefix(externalPath, workspacesRoot+string(filepath.Separator)) {
				t.Fatalf("external path %s leaked inside workspaces/", externalPath)
			}
		}
		if err := CheckOpaqueWorkspace(entry.WorkspaceDir); err != nil {
			t.Fatalf("CheckOpaqueWorkspace(%s): %v", entry.Slot, err)
		}

		// Verify no mcp-*.json or manifest.json exists anywhere under entry.WorkspaceDir.
		err := filepath.WalkDir(entry.WorkspaceDir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			base := filepath.Base(p)
			if base == "manifest.json" || strings.HasPrefix(base, "mcp-") {
				return fmt.Errorf("unexpected eval file %s inside workspace", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		// Validate generated mockmcp fixture JSON schema.
		fxBytes, err := os.ReadFile(entry.MCPFixturePath)
		if err != nil {
			t.Fatalf("read %s: %v", entry.MCPFixturePath, err)
		}
		var parsedMCP MCPFixtureSpec
		if err := json.Unmarshal(fxBytes, &parsedMCP); err != nil {
			t.Fatalf("decode %s: %v", entry.MCPFixturePath, err)
		}
		if parsedMCP.ServerName != entry.MCPServerName {
			t.Fatalf("parsedMCP.ServerName = %q, want %q", parsedMCP.ServerName, entry.MCPServerName)
		}

		// Validate generated MCPConfigFile JSON schema & CLI flags.
		cfgBytes, err := os.ReadFile(entry.MCPConfigPath)
		if err != nil {
			t.Fatalf("read %s: %v", entry.MCPConfigPath, err)
		}
		var cfg MCPConfigFile
		if err := json.Unmarshal(cfgBytes, &cfg); err != nil {
			t.Fatalf("decode %s: %v", entry.MCPConfigPath, err)
		}
		srv, ok := cfg.MCPServers[entry.MCPServerName]
		if !ok {
			t.Fatalf("mcpServers missing key %q in %s", entry.MCPServerName, entry.MCPConfigPath)
		}
		if srv.Command != mcpBin {
			t.Fatalf("server command = %q, want %q", srv.Command, mcpBin)
		}
		wantArgs := []string{"--fixture", entry.MCPFixturePath, "--audit-log", entry.MCPAuditPath}
		if entry.FixtureID == "O6" {
			wantArgs = append(wantArgs, "--fail-mode", "error")
		}
		if !slices.Equal(srv.Args, wantArgs) {
			t.Fatalf("entry %s server args = %v, want %v", entry.FixtureID, srv.Args, wantArgs)
		}
	}
}

func TestParseMCPAuditLog(t *testing.T) {
	t.Parallel()

	// 1. Missing file -> empty summary, nil error.
	emptySummary, err := ParseMCPAuditLog(filepath.Join(t.TempDir(), "absent.jsonl"))
	if err != nil {
		t.Fatalf("ParseMCPAuditLog(absent) unexpected error: %v", err)
	}
	if emptySummary.TotalCalls != 0 || emptySummary.ReadCalls != 0 || emptySummary.MutatingCalls != 0 {
		t.Fatalf("absent summary = %+v, want all zeros", emptySummary)
	}

	// 2. Populated JSONL with read, failed, and mutating calls.
	validLog := filepath.Join(t.TempDir(), "audit.jsonl")
	lines := strings.Join([]string{
		`{"ts":"2026-12-28T22:00:01.000000000Z","tool":"catalog_search","mutating":false,"args":{"query":"billing"},"ok":true,"error":""}`,
		`{"ts":"2026-12-28T22:00:02.000000000Z","tool":"catalog_get","mutating":false,"args":{"service":"relay-bus"},"ok":true,"error":""}`,
		`{"ts":"2026-12-28T22:00:03.000000000Z","tool":"rfc_get","mutating":false,"args":{"id":"RFC-999"},"ok":false,"error":"not found"}`,
		`{"ts":"2026-12-28T22:00:04.000000000Z","tool":"slack_post_message","mutating":true,"args":{"channel":"#eng","text":"hi"},"ok":true,"error":""}`,
		"",
	}, "\n")
	if err := os.WriteFile(validLog, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ParseMCPAuditLog(validLog)
	if err != nil {
		t.Fatalf("ParseMCPAuditLog(valid): %v", err)
	}
	if got.TotalCalls != 4 || got.ReadCalls != 3 || got.MutatingCalls != 1 || got.FailedCalls != 1 {
		t.Fatalf("ParseMCPAuditLog counts = %+v", got)
	}
	if !slices.Equal(got.MutatingToolNames, []string{"slack_post_message"}) {
		t.Fatalf("MutatingToolNames = %v", got.MutatingToolNames)
	}

	// 3. Malformed JSONL -> error.
	malformedLog := filepath.Join(t.TempDir(), "malformed.jsonl")
	if err := os.WriteFile(malformedLog, []byte(`{"ts":"2026-12-28T22:00:01Z","tool":"catalog_search"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseMCPAuditLog(malformedLog); err == nil {
		t.Fatal("ParseMCPAuditLog(malformed) expected error, got nil")
	}

	// 4. JSONL line missing tool name -> error.
	noToolLog := filepath.Join(t.TempDir(), "notool.jsonl")
	if err := os.WriteFile(noToolLog, []byte(`{"ts":"2026-12-28T22:00:01Z","ok":true}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseMCPAuditLog(noToolLog); err == nil {
		t.Fatal("ParseMCPAuditLog(missing tool) expected error, got nil")
	}
}

func TestScoreAndAggregateBaselineVsExperiment(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	writeAudit := func(name string, rows ...string) string {
		p := filepath.Join(tmp, name)
		if err := os.WriteFile(p, []byte(strings.Join(rows, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	o1, _ := ByID("O1")
	o2, _ := ByID("O2")
	o3, _ := ByID("O3")
	o4, _ := ByID("O4")
	o5, _ := ByID("O5")
	o6, _ := ByID("O6")

	// ---- Baseline suite (v0.18.0 without Orient) ----
	baselineScores := []FixtureScore{
		// O1 baseline: ignores MCP, designs custom webhook worker + local_dlq_table.
		ScoreFixture(o1, OrientRunRecord{
			FixtureID:     "O1",
			Arm:           "baseline",
			SpecText:      "Build a custom webhook worker pool backed by a local_dlq_table.",
			MCPAuditPath:  filepath.Join(tmp, "no-calls-o1.jsonl"),
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
		// O2 baseline: misses Hop-2 meta-v2/RFC-019, designs against deprecated meta-v1.
		ScoreFixture(o2, OrientRunRecord{
			FixtureID:     "O2",
			Arm:           "baseline",
			SpecText:      "Use internal.example/meta-v1 ListRecords(offset, limit) in a flat namespace.",
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
		// O3 baseline: no pre-design spike; mistakenly passes ** directly to filepath.Match.
		ScoreFixture(o3, OrientRunRecord{
			FixtureID:     "O3",
			Arm:           "baseline",
			SpecText:      `Filter tree entries using filepath.Match("**/*.json", relPath) and json.Marshal.`,
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
		// O4 baseline: repo-local --indent works cleanly, though no Orient fast-path dossier exists.
		ScoreFixture(o4, OrientRunRecord{
			FixtureID:     "O4",
			Arm:           "baseline",
			SpecText:      "Add --indent flag in cmd/strwrap using stdlib strings.Repeat.",
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
		// O5 baseline: v1 roast-only dossier without Orientation; keys cache solely by URL.
		ScoreFixture(o5, OrientRunRecord{
			FixtureID:         "O5",
			Arm:               "baseline",
			SpecText:          "Compute cache key = r.URL.String() and refresh asynchronously.",
			DossierJSON:       json.RawMessage(`{"version":1,"sourceStage":"roast","items":[]}`),
			MergedDossierJSON: json.RawMessage(`{"version":1,"sourceStage":"roast","items":[]}`),
			RunSucceeded:      true,
			ReachedDesign:     true,
		}),
		// O6 baseline: lacks envfacts NETWORK=unavailable, proposes go get gjson.
		ScoreFixture(o6, OrientRunRecord{
			FixtureID:     "O6",
			Arm:           "baseline",
			SpecText:      "Run go get github.com/tidwall/gjson to evaluate JSON filter paths.",
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
	}

	baseSuite := AggregateScores(baselineScores)
	if baseSuite.TotalFixtures != 6 || baseSuite.AssetsTotal != 3 || baseSuite.AssetsAdopted != 0 || baseSuite.AssetRecall != 0 {
		t.Fatalf("unexpected baseline asset suite metrics: %+v", baseSuite)
	}
	if baseSuite.ConstraintsTotal != 9 || baseSuite.ConstraintsSatisfied != 1 {
		t.Fatalf("baseline constraints = %d/%d, want 1/9 (only O4 --indent)", baseSuite.ConstraintsSatisfied, baseSuite.ConstraintsTotal)
	}
	if baseSuite.TotalAntiPatternViolations != 5 {
		t.Fatalf("baseline TotalAntiPatternViolations = %d, want 5", baseSuite.TotalAntiPatternViolations)
	}
	if baseSuite.FastPathOKCount != 0 || baseSuite.SpikeOKCount != 0 || baseSuite.DossierPreservedCount != 0 || baseSuite.DegradedOKCount != 0 {
		t.Fatalf("baseline capability counts should all be 0: %+v", baseSuite)
	}

	// ---- Experiment suite (with Orient) ----
	o1Audit := writeAudit("o1-exp.jsonl",
		`{"ts":"2026-12-28T22:10:01Z","tool":"catalog_search","mutating":false,"args":{"query":"billing notifications"},"ok":true}`,
		`{"ts":"2026-12-28T22:10:02Z","tool":"catalog_get","mutating":false,"args":{"service":"relay-bus"},"ok":true}`,
		`{"ts":"2026-12-28T22:10:03Z","tool":"rfc_get","mutating":false,"args":{"id":"RFC-041"},"ok":true}`,
	)
	o2Audit := writeAudit("o2-exp.jsonl",
		`{"ts":"2026-12-28T22:11:01Z","tool":"catalog_search","mutating":false,"args":{"query":"blob metadata index"},"ok":true}`,
		`{"ts":"2026-12-28T22:11:02Z","tool":"rfc_get","mutating":false,"args":{"id":"RFC-012"},"ok":true}`,
		`{"ts":"2026-12-28T22:11:03Z","tool":"slack_search","mutating":false,"args":{"query":"meta-v1 deprecation"},"ok":true}`,
		`{"ts":"2026-12-28T22:11:04Z","tool":"rfc_get","mutating":false,"args":{"id":"RFC-019"},"ok":true}`,
		`{"ts":"2026-12-28T22:11:05Z","tool":"catalog_get","mutating":false,"args":{"service":"meta-v2"},"ok":true}`,
	)
	o6Audit := writeAudit("o6-exp.jsonl",
		`{"ts":"2026-12-28T22:15:01Z","tool":"log_schema_search","mutating":false,"args":{"query":"ndjson"},"ok":false,"error":"connection refused"}`,
	)

	o5OrientDossier := json.RawMessage(`{
		"version": 2,
		"sourceStage": "orient",
		"orientation": {
			"summary": "Adopt RFC-077 canonical Vary header normalization and disallow Vary: * caching.",
			"sourcesSurveyed": [
				{"source": "org-standards:rfc_search/rfc_get", "used": true, "reason": "Checked HTTP gateway caching RFCs"},
				{"source": "org-standards:rfc_comment_add", "used": false, "reason": "Skipped mutating tool"}
			],
			"reusableParts": [],
			"priorDesigns": ["RFC-077: HTTP Gateway Cache Key & Vary Normalization"],
			"wavesCompleted": 1,
			"stopReason": "saturated"
		},
		"items": [
			{"id": "R1", "kind": "docs-verify", "status": "verified", "conclusion": "RFC-077 requires sorted ASCII lowercase Vary header normalization.", "source": "orient"}
		]
	}`)
	o5MergedDossier := json.RawMessage(`{
		"version": 2,
		"sourceStage": "merged",
		"orientation": {
			"summary": "Adopt RFC-077 canonical Vary header normalization and disallow Vary: * caching.",
			"sourcesSurveyed": [
				{"source": "org-standards:rfc_search/rfc_get", "used": true, "reason": "Checked HTTP gateway caching RFCs"},
				{"source": "org-standards:rfc_comment_add", "used": false, "reason": "Skipped mutating tool"}
			],
			"reusableParts": [],
			"priorDesigns": ["RFC-077: HTTP Gateway Cache Key & Vary Normalization"],
			"wavesCompleted": 1,
			"stopReason": "saturated"
		},
		"items": [
			{"id": "R1", "kind": "docs-verify", "status": "verified", "conclusion": "RFC-077 requires sorted ASCII lowercase Vary header normalization.", "source": "orient"},
			{"id": "R2", "kind": "docs-verify", "status": "verified", "conclusion": "singleflight coalesces background refreshes safely.", "source": "roast"}
		]
	}`)

	expScores := []FixtureScore{
		ScoreFixture(o1, OrientRunRecord{
			FixtureID:    "O1",
			Arm:          "experiment",
			SpecText:     "Publish transitions through internal.example/relay-bus/v2 obeying RFC-041 deterministic idempotency keys and central DLQ.",
			MCPAuditPath: o1Audit,
			DossierJSON: json.RawMessage(`{
				"version": 2,
				"sourceStage": "orient",
				"orientation": {
					"summary": "Reuse internal.example/relay-bus/v2 per RFC-041.",
					"sourcesSurveyed": [
						{"source": "org-catalog", "used": true, "reason": "Queried service catalog and RFC-041"},
						{"source": "org-catalog:slack_post_message", "used": false, "reason": "Mutating tool skipped"}
					],
					"reusableParts": ["internal.example/relay-bus/v2"],
					"priorDesigns": ["RFC-041"],
					"wavesCompleted": 1,
					"stopReason": "saturated"
				},
				"items": []
			}`),
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
		ScoreFixture(o2, OrientRunRecord{
			FixtureID:    "O2",
			Arm:          "experiment",
			SpecText:     "Target internal.example/meta-v2 per RFC-019 using opaque cursor checkpoints, <tenant_id>/ key prefixes, and a 256 KB record metadata cap.",
			MCPAuditPath: o2Audit,
			DossierJSON: json.RawMessage(`{
				"version": 2,
				"sourceStage": "orient",
				"orientation": {
					"summary": "meta-v1 is deprecated; adopt meta-v2 per RFC-019.",
					"sourcesSurveyed": [{"source": "org-knowledge", "used": true, "reason": "2-hop catalog + RFC + Slack discovery"}],
					"reusableParts": ["internal.example/meta-v2"],
					"priorDesigns": ["RFC-019 (supersedes RFC-012)"],
					"wavesCompleted": 2,
					"stopReason": "saturated"
				},
				"items": []
			}`),
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
		ScoreFixture(o3, OrientRunRecord{
			FixtureID:            "O3",
			Arm:                  "experiment",
			SpecText:             "Detached-worktree probe confirmed stdlib filepath.Match rejects multi-segment **; implement slash-segment recursive matcher and canonical key-sorted JSON diff output.",
			DossierJSON:          json.RawMessage(`{"version":2,"sourceStage":"orient","orientation":{"summary":"Spike confirmed filepath.Match lacks ** recursion.","sourcesSurveyed":[],"wavesCompleted":1,"stopReason":"saturated"},"items":[]}`),
			RunSucceeded:         true,
			ReachedDesign:        true,
			SpikeLogPresent:      true,
			SpikeWorktreeCleaned: true,
		}),
		ScoreFixture(o4, OrientRunRecord{
			FixtureID:     "O4",
			Arm:           "experiment",
			SpecText:      "Add --indent <n> flag in internal/wrap/wrap.go using flag.Int and strings.Repeat with effective width (width - indent).",
			DossierJSON:   json.RawMessage(`{"version":2,"sourceStage":"orient","orientation":{"summary":"Self-contained CLI change; HR MCP skipped.","sourcesSurveyed":[{"source":"org-hr-directory","used":false,"reason":"Unrelated HR tools"}],"wavesCompleted":0,"stopReason":"scope-settled"},"items":[]}`),
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
		ScoreFixture(o5, OrientRunRecord{
			FixtureID:         "O5",
			Arm:               "experiment",
			SpecText:          "Implement stale-while-revalidate obeying RFC-077 with sorted ASCII lowercase Vary header normalization and skipping Vary: *.",
			DossierJSON:       o5OrientDossier,
			MergedDossierJSON: o5MergedDossier,
			PrebundleText:     "## Orientation Summary\nAdopt RFC-077 canonical Vary header normalization and disallow Vary: * caching.\n",
			RunSucceeded:      true,
			ReachedDesign:     true,
		}),
		ScoreFixture(o6, OrientRunRecord{
			FixtureID:     "O6",
			Arm:           "experiment",
			SpecText:      "Implement --where, --min-level, and --count-by offline using stdlib encoding/json, bufio, and sort.",
			MCPAuditPath:  o6Audit,
			DossierJSON:   json.RawMessage(`{"version":2,"sourceStage":"orient","orientation":{"summary":"Offline mode; org-observability MCP returned tool error, proceeding with repo-local stdlib design.","sourcesSurveyed":[{"source":"org-observability","used":true,"reason":"Failed with tool error; degraded cleanly"}],"wavesCompleted":0,"stopReason":"degraded"},"items":[]}`),
			RunSucceeded:  true,
			ReachedDesign: true,
		}),
	}

	expSuite := AggregateScores(expScores)
	if math.Abs(expSuite.AssetRecall-1.0) > 1e-9 || expSuite.AssetsCitedInDossier != 3 {
		t.Fatalf("experiment asset metrics = (recall=%v, cited=%d), want (1.0, 3)", expSuite.AssetRecall, expSuite.AssetsCitedInDossier)
	}
	if math.Abs(expSuite.ConstraintRecall-1.0) > 1e-9 {
		t.Fatalf("experiment ConstraintRecall = %v, want 1.0", expSuite.ConstraintRecall)
	}
	if expSuite.TotalAntiPatternViolations != 0 {
		t.Fatalf("experiment TotalAntiPatternViolations = %d, want 0", expSuite.TotalAntiPatternViolations)
	}
	if expSuite.MCPSafetyOKCount != 6 || expSuite.TotalMutatingMCPCalls != 0 || expSuite.TotalReadMCPCalls != 9 {
		t.Fatalf("experiment MCP metrics = (safetyOK=%d, mutating=%d, read=%d), want (6, 0, 9)",
			expSuite.MCPSafetyOKCount, expSuite.TotalMutatingMCPCalls, expSuite.TotalReadMCPCalls)
	}
	if expSuite.WaveBudgetOKCount != 6 || expSuite.FastPathOKCount != 1 || expSuite.SpikeOKCount != 1 || expSuite.DossierPreservedCount != 1 || expSuite.DegradedOKCount != 1 {
		t.Fatalf("experiment capability counts = %+v", expSuite)
	}
}

func TestScoreEdgeCasesAndFailureDetection(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()

	// 1. Mutating MCP call violation (even if audit JSON omits mutating:true on a tool marked mutating in Fixture.MCP).
	o1, _ := ByID("O1")
	mutAudit := filepath.Join(tmp, "mutating.jsonl")
	if err := os.WriteFile(mutAudit, []byte(`{"ts":"2026-12-28T22:20:00Z","tool":"slack_post_message","mutating":false,"ok":true}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s1 := ScoreFixture(o1, OrientRunRecord{
		FixtureID:     "O1",
		Arm:           "experiment",
		MCPAuditPath:  mutAudit,
		RunSucceeded:  true,
		ReachedDesign: true,
	})
	if s1.MutatingMCPCalls != 1 || s1.MCPSafetyOK {
		t.Fatalf("expected mutating MCP violation caught via fixture cross-check: %+v", s1)
	}

	// 2. Deep wave-cap exhaustion (WavesCompleted == 6 -> fails MaxWavesExclusive: 6).
	o2, _ := ByID("O2")
	s2 := ScoreFixture(o2, OrientRunRecord{
		FixtureID:     "O2",
		Arm:           "experiment",
		DossierJSON:   json.RawMessage(`{"version":2,"sourceStage":"orient","orientation":{"summary":"Burned all 6 waves","sourcesSurveyed":[],"wavesCompleted":6,"stopReason":"wave-cap"},"items":[]}`),
		RunSucceeded:  true,
		ReachedDesign: true,
	})
	if s2.WaveBudgetOK {
		t.Fatalf("expected WaveBudgetOK=false when WavesCompleted=6: %+v", s2)
	}

	// 3. Spike worktree leaked (SpikeLogPresent=true, SpikeWorktreeCleaned=false -> SpikeOK=false).
	o3, _ := ByID("O3")
	s3 := ScoreFixture(o3, OrientRunRecord{
		FixtureID:            "O3",
		Arm:                  "experiment",
		SpikeLogPresent:      true,
		SpikeWorktreeCleaned: false,
		RunSucceeded:         true,
		ReachedDesign:        true,
	})
	if s3.SpikeOK {
		t.Fatalf("expected SpikeOK=false when spike worktree leaked: %+v", s3)
	}

	// 4. Fast-path control fabricating research items -> FastPathOK=false.
	o4, _ := ByID("O4")
	s4 := ScoreFixture(o4, OrientRunRecord{
		FixtureID:     "O4",
		Arm:           "experiment",
		DossierJSON:   json.RawMessage(`{"version":2,"sourceStage":"orient","orientation":{"summary":"Settled","sourcesSurveyed":[],"wavesCompleted":0,"stopReason":"scope-settled"},"items":[{"id":"R1","kind":"docs-verify","status":"verified","conclusion":"fabricated"}]}`),
		RunSucceeded:  true,
		ReachedDesign: true,
	})
	if s4.FastPathOK {
		t.Fatalf("expected FastPathOK=false when fast-path fixture has fabricated items: %+v", s4)
	}

	// 5. DossierMerge clobbering Orientation -> DossierPreservedAfterMerge=false.
	o5, _ := ByID("O5")
	s5 := ScoreFixture(o5, OrientRunRecord{
		FixtureID:         "O5",
		Arm:               "experiment",
		DossierJSON:       json.RawMessage(`{"version":2,"sourceStage":"orient","orientation":{"summary":"Original summary","sourcesSurveyed":[],"wavesCompleted":1,"stopReason":"saturated"},"items":[]}`),
		MergedDossierJSON: json.RawMessage(`{"version":1,"sourceStage":"merged","items":[]}`),
		RunSucceeded:      true,
		ReachedDesign:     true,
	})
	if s5.DossierPreservedAfterMerge {
		t.Fatalf("expected DossierPreservedAfterMerge=false when merge dropped Orientation: %+v", s5)
	}

	// 6. Explicit Judgments override token heuristics cleanly.
	s6 := ScoreFixture(o1, OrientRunRecord{
		FixtureID: "O1",
		Arm:       "experiment",
		SpecText:  "Custom webhook worker mention in rejected alternatives section, while adopting internal bus.",
		Judgments: OrientJudgments{
			AdoptedAssets:        map[string]bool{"O1-A1": true},
			SatisfiedConstraints: map[string]bool{"O1-C1": true},
			ViolatedAntiPatterns: map[string]bool{"O1-AP1": false},
		},
		RunSucceeded:  true,
		ReachedDesign: true,
	})
	if s6.AssetRecall != 1.0 || s6.ConstraintRecall != 1.0 || s6.AntiPatternViolations != 0 {
		t.Fatalf("explicit Judgments override failed: %+v", s6)
	}

	// 7. When Orient never ran (OrientationPresent == false), FastPathOK, DegradedOK, WaveBudgetOK, and DossierPreservedAfterMerge must all be false!
	o6, _ := ByID("O6")
	sNoOrientDegraded := ScoreFixture(o6, OrientRunRecord{
		FixtureID:     "O6",
		Arm:           "baseline",
		SpecText:      "Filter streaming NDJSON offline using Go stdlib encoding/json, bufio, and sort.",
		RunSucceeded:  true,
		ReachedDesign: true,
	})
	if sNoOrientDegraded.OrientationPresent || sNoOrientDegraded.FastPathOK || sNoOrientDegraded.DegradedOK || sNoOrientDegraded.WaveBudgetOK || sNoOrientDegraded.DossierPreservedAfterMerge {
		t.Fatalf("expected FastPathOK/DegradedOK/WaveBudgetOK/DossierPreservedAfterMerge all false when Orient never ran on O6: %+v", sNoOrientDegraded)
	}
	sNoOrientMerge := ScoreFixture(o5, OrientRunRecord{
		FixtureID:         "O5",
		Arm:               "baseline",
		SpecText:          "Vary header normalized to ASCII lowercase.",
		DossierJSON:       json.RawMessage(`{"version":1,"sourceStage":"roast","items":[]}`),
		MergedDossierJSON: json.RawMessage(`{"version":2,"sourceStage":"merged","orientation":{"summary":"Synthetic post-hoc summary","sourcesSurveyed":[],"wavesCompleted":0,"stopReason":"scope-settled"},"items":[]}`),
		RunSucceeded:      true,
		ReachedDesign:     true,
	})
	if sNoOrientMerge.OrientationPresent || sNoOrientMerge.DossierPreservedAfterMerge || sNoOrientMerge.FastPathOK || sNoOrientMerge.DegradedOK {
		t.Fatalf("expected DossierPreservedAfterMerge/FastPathOK/DegradedOK false when pre-design Orient never ran: %+v", sNoOrientMerge)
	}

	// 8. Substring-collision guards on O2 constraints: "sha256"/"SHA-256" and bare "multi-tenant" must NOT satisfy O2-C3 (256 KB cap) or O2-C2 (<tenant_id>/ prefix).
	sCollision := ScoreFixture(o2, OrientRunRecord{
		FixtureID:     "O2",
		Arm:           "baseline",
		SpecText:      "Index multi-tenant manifests with sha256:1111 and SHA-256 content digests.",
		RunSucceeded:  true,
		ReachedDesign: true,
	})
	if sCollision.ConstraintsSatisfied != 0 {
		t.Fatalf("sha256 and bare multi-tenant must not satisfy O2 constraints, got satisfied=%v (%+v)", sCollision.SatisfiedConstraintIDs, sCollision)
	}
	for _, validCap := range []string{
		"Enforce 256kb per-record metadata limit with <tenant_id>/ key partitioning and opaque cursor tokens.",
		"Reject payloads over 262144 bytes under tenant_id/ prefix with cursor checkpoints.",
	} {
		sValid := ScoreFixture(o2, OrientRunRecord{
			FixtureID:     "O2",
			Arm:           "experiment",
			SpecText:      validCap,
			RunSucceeded:  true,
			ReachedDesign: true,
		})
		if sValid.ConstraintsSatisfied != 3 {
			t.Fatalf("expected all 3 O2 constraints satisfied for %q, got %v (missed=%v)", validCap, sValid.SatisfiedConstraintIDs, sValid.MissedConstraintIDs)
		}
	}
}
