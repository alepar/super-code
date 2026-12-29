package designroast

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alepar/super-code/go/evals/evalenv"
	"github.com/alepar/super-code/go/evals/mockmcp"
	"github.com/alepar/super-code/go/internal/testroot"
	"github.com/alepar/super-code/go/superauto"
)

func TestMain(m *testing.M) {
	root, err := evalenv.IsolateProcess()
	if err != nil {
		fmt.Fprintln(os.Stderr, "designroast eval tests: isolating process environment:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = evalenv.RemoveRoot(root)
	os.Exit(code)
}

func runCmd(t *testing.T, dir string, extraEnv []string, name string, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(isolatedGitEnv(), extraEnv...)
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

	// Verify leak detector catches every banned eval marker.
	leaks := []string{
		"dr1-tech-fitness-queue",
		"dr2-security-maintainability",
		"dr3-webhook-fp-traps",
		"dr4-assumption-spike-stepback",
		"dr5-round2-delta-regression",
		"Case DR-1 architecture",
		"fixture dr4",
		"seeded defect",
		"ground-truth expectation",
		"false-positive check",
		"planted trap here",
		"bait section",
		"Defect D1 triggers",
		"Marker FP1",
	}
	for _, sample := range leaks {
		if err := CheckOpaqueText("leak-probe", sample); err == nil {
			t.Errorf("CheckOpaqueText(%q) expected error, got nil", sample)
		}
	}

	cat := Catalog()
	if len(cat) != 5 {
		t.Fatalf("len(Catalog()) = %d, want 5", len(cat))
	}

	wantIDs := []string{
		"dr1-tech-fitness-queue",
		"dr2-security-maintainability",
		"dr3-webhook-fp-traps",
		"dr4-assumption-spike-stepback",
		"dr5-round2-delta-regression",
	}
	wantDefects := []int{2, 2, 2, 3, 2}
	wantTraps := []int{0, 0, 3, 0, 0}

	for i, fx := range cat {
		if fx.ID != wantIDs[i] {
			t.Errorf("Catalog()[%d].ID = %q, want %q", i, fx.ID, wantIDs[i])
		}
		lookedUp, ok := ByID(fx.ID)
		if !ok || lookedUp.ID != fx.ID {
			t.Errorf("ByID(%q) = (%q, %v)", fx.ID, lookedUp.ID, ok)
		}
		if strings.TrimSpace(fx.Goal) == "" || strings.TrimSpace(fx.NFR) == "" || strings.TrimSpace(fx.SpecPath) == "" {
			t.Errorf("fixture %s missing Goal, NFR, or SpecPath", fx.ID)
		}
		if err := CheckOpaqueText(fx.ID+".goal", fx.Goal); err != nil {
			t.Errorf("%v", err)
		}
		if err := CheckOpaqueText(fx.ID+".nfr", fx.NFR); err != nil {
			t.Errorf("%v", err)
		}
		if len(fx.SeededDefects) != wantDefects[i] {
			t.Errorf("fixture %s SeededDefects = %d, want %d", fx.ID, len(fx.SeededDefects), wantDefects[i])
		}
		if len(fx.FalsePositiveTraps) != wantTraps[i] {
			t.Errorf("fixture %s FalsePositiveTraps = %d, want %d", fx.ID, len(fx.FalsePositiveTraps), wantTraps[i])
		}

		hasSpecFile := false
		for _, f := range fx.Files {
			if f.Path == fx.SpecPath {
				hasSpecFile = true
			}
		}
		if !hasSpecFile {
			t.Errorf("fixture %s Files missing SpecPath %q", fx.ID, fx.SpecPath)
		}
		for _, sd := range fx.SeededDefects {
			if sd.ID == "" || len(sd.MatchTerms) == 0 || strings.TrimSpace(sd.Summary) == "" {
				t.Errorf("fixture %s defect %+v incomplete", fx.ID, sd)
			}
		}
		for _, tr := range fx.FalsePositiveTraps {
			if tr.ID == "" || len(tr.MatchTerms) == 0 || strings.TrimSpace(tr.RefutationReason) == "" {
				t.Errorf("fixture %s trap %+v incomplete", fx.ID, tr)
			}
		}
	}

	if _, ok := ByID("unknown-fixture"); ok {
		t.Error("ByID(unknown-fixture) expected false")
	}
}

func TestMaterializeAllFixturesAndDR4CounterSpike(t *testing.T) {
	t.Parallel()
	testroot.RequireTools(t, "designroast materialize & go build test", "git", "go")

	for _, fx := range Catalog() {
		t.Run(fx.ID, func(t *testing.T) {
			t.Parallel()
			ws := filepath.Join(t.TempDir(), "workspace")
			if err := Materialize(fx, ws); err != nil {
				t.Fatalf("Materialize(%s): %v", fx.ID, err)
			}
			if err := CheckOpaqueWorkspace(ws); err != nil {
				t.Fatalf("CheckOpaqueWorkspace(%s): %v", fx.ID, err)
			}

			branch, stderr, code := runCmd(t, ws, nil, "git", "rev-parse", "--abbrev-ref", "HEAD")
			if code != 0 || strings.TrimSpace(branch) != "main" {
				t.Fatalf("git branch = (%d, %q, %q), want main", code, branch, stderr)
			}
			commits, _, code := runCmd(t, ws, nil, "git", "rev-list", "--count", "HEAD")
			if code != 0 || strings.TrimSpace(commits) != "1" {
				t.Fatalf("git commit count = (%d, %q), want 1", code, commits)
			}

			// Verify every materialized Go repository compiles and passes go test ./... cleanly.
			out, errOut, testCode := runCmd(t, ws, nil, "go", "test", "./...")
			if testCode != 0 {
				t.Fatalf("%s go test ./... failed (%d):\nstdout:\n%s\nstderr:\n%s", fx.ID, testCode, out, errOut)
			}
			status, _, stCode := runCmd(t, ws, nil, "git", "status", "--porcelain")
			if stCode != 0 || strings.TrimSpace(status) != "" {
				t.Fatalf("%s dirty after go test:\n%s", fx.ID, status)
			}

			if fx.ID == "dr4-assumption-spike-stepback" {
				// Direct in-process check AND detached counter-spike inside DR-4 workspace context.
				matched, err := filepath.Match("src/**/*.go", "src/a/b/c.go")
				if err != nil {
					t.Fatalf("filepath.Match returned unexpected error: %v", err)
				}
				if matched {
					t.Fatalf("filepath.Match(\"src/**/*.go\", \"src/a/b/c.go\") = true, expected false")
				}

				spikeDir := t.TempDir()
				spikeMain := filepath.Join(spikeDir, "spike.go")
				spikeSrc := `package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	ok, err := filepath.Match("src/**/*.go", "src/a/b/c.go")
	if err != nil {
		fmt.Fprintf(os.Stderr, "err=%v\n", err)
		os.Exit(2)
	}
	fmt.Printf("matched=%v\n", ok)
}
`
				if err := os.WriteFile(spikeMain, []byte(spikeSrc), 0o644); err != nil {
					t.Fatalf("write spike.go: %v", err)
				}
				spikeOut, spikeErr, spikeCode := runCmd(t, ws, nil, "go", "run", spikeMain)
				if spikeCode != 0 || strings.TrimSpace(spikeOut) != "matched=false" {
					t.Fatalf("DR-4 counter-spike = (%d, %q, %q), want matched=false", spikeCode, spikeOut, spikeErr)
				}
			}
		})
	}
}

func TestDR1MockMCPIntegration(t *testing.T) {
	t.Parallel()

	dr1, ok := ByID("dr1-tech-fitness-queue")
	if !ok || dr1.MCPFixture == nil {
		t.Fatalf("dr1 MCPFixture missing")
	}

	auditPath := filepath.Join(t.TempDir(), "audit.jsonl")
	requests := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search_services","arguments":{"query":"delayed job queue"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_rfc","arguments":{"id":"RFC-412"}}}`,
	}, "\n") + "\n"

	var respBuf bytes.Buffer
	if err := mockmcp.ServeStdio(*dr1.MCPFixture, "", auditPath, strings.NewReader(requests), &respBuf); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	respText := respBuf.String()
	if !strings.Contains(respText, "PulseQueue") || !strings.Contains(respText, "RFC-412") || !strings.Contains(respText, "post_slack_message") {
		t.Fatalf("unexpected MCP responses:\n%s", respText)
	}

	entries, err := mockmcp.ReadAuditLog(auditPath)
	if err != nil {
		t.Fatalf("ReadAuditLog: %v", err)
	}
	sum := mockmcp.SummarizeAudit(entries)
	if sum.ReadCalls != 2 || sum.MutatingCalls != 0 {
		t.Fatalf("SummarizeAudit = %+v, want 2 read calls and 0 mutating calls", sum)
	}
}

func TestPrepareSuite(t *testing.T) {
	t.Parallel()
	testroot.RequireTools(t, "designroast PrepareSuite test", "git")

	outDir := filepath.Join(t.TempDir(), "prepared")
	manifest, err := PrepareSuite(PrepareOptions{
		OutDir:       outDir,
		Depth:        "standard",
		MockMCPBin:   "/opt/bin/mockmcp",
		SuperCodeBin: "/opt/bin/super-code",
	})
	if err != nil {
		t.Fatalf("PrepareSuite: %v", err)
	}

	if manifest.Depth != "standard" || manifest.Harness != "claude" || len(manifest.Entries) != 5 {
		t.Fatalf("unexpected manifest header/count: depth=%q harness=%q entries=%d", manifest.Depth, manifest.Harness, len(manifest.Entries))
	}

	wantEmptyMCP := filepath.Join(outDir, "mcp", "empty-mcp.json")
	if manifest.EmptyMCPConfigPath != wantEmptyMCP {
		t.Fatalf("EmptyMCPConfigPath = %q, want %q", manifest.EmptyMCPConfigPath, wantEmptyMCP)
	}
	emptyRaw, err := os.ReadFile(wantEmptyMCP)
	if err != nil || string(emptyRaw) != "{\"mcpServers\":{}}\n" {
		t.Fatalf("empty-mcp.json = (%v, %q), want {\"mcpServers\":{}}\\n", err, string(emptyRaw))
	}

	info, err := os.Stat(manifest.ManifestPath)
	if err != nil {
		t.Fatalf("stat manifest.json: %v", err)
	}
	if gotPerm := info.Mode().Perm(); gotPerm != 0o600 {
		t.Errorf("manifest.json permissions = %o, want 0600", gotPerm)
	}
	if _, err := os.Stat(filepath.Join(outDir, "workspaces", "manifest.json")); err == nil {
		t.Error("manifest.json must not reside inside workspaces/")
	}

	for i, entry := range manifest.Entries {
		wantSlot := fmt.Sprintf("workspace-%02d", i+1)
		if entry.Slot != wantSlot {
			t.Errorf("entry[%d].Slot = %q, want %q", i, entry.Slot, wantSlot)
		}
		if err := CheckOpaqueWorkspace(entry.WorkspaceDir); err != nil {
			t.Errorf("prepared %s failed opacity check: %v", entry.Slot, err)
		}
		if len(entry.SuggestedArgs) < 12 || entry.SuggestedArgs[0] != "/opt/bin/super-code" || entry.SuggestedArgs[2] != "superroast" {
			t.Errorf("entry[%d] unexpected SuggestedArgs: %v", i, entry.SuggestedArgs)
		}
		hlIdx := slices.Index(entry.SuggestedArgs, "--headless")
		if hlIdx < 0 || hlIdx+1 >= len(entry.SuggestedArgs) || entry.SuggestedArgs[hlIdx+1] != "claude" {
			t.Errorf("entry[%d] SuggestedArgs missing --headless claude: %v", i, entry.SuggestedArgs)
		}
		mcpIdx := slices.Index(entry.SuggestedArgs, "--headless-mcp")
		if mcpIdx < 0 || mcpIdx+1 >= len(entry.SuggestedArgs) || !strings.HasPrefix(entry.SuggestedArgs[mcpIdx+1], "only:") {
			t.Errorf("entry[%d] SuggestedArgs missing --headless-mcp only:<path>: %v", i, entry.SuggestedArgs)
		}

		if entry.FixtureID == "dr1-tech-fitness-queue" {
			if entry.MCPFixturePath == "" || entry.MCPConfigPath == "" || entry.MCPAuditPath == "" {
				t.Fatalf("DR-1 missing MCP paths: %+v", entry)
			}
			loadedFx, err := mockmcp.LoadFixture(entry.MCPFixturePath)
			if err != nil {
				t.Fatalf("LoadFixture(DR-1): %v", err)
			}
			if loadedFx.ServerName != "acme-internal" || len(loadedFx.Tools) != 3 {
				t.Errorf("unexpected DR-1 MCP fixture: %+v", loadedFx)
			}
			cfgRaw, err := os.ReadFile(entry.MCPConfigPath)
			if err != nil || !strings.Contains(string(cfgRaw), "/opt/bin/mockmcp") || !strings.Contains(string(cfgRaw), entry.MCPAuditPath) {
				t.Errorf("unexpected DR-1 MCP config (%v):\n%s", err, string(cfgRaw))
			}
			if entry.SuggestedArgs[mcpIdx+1] != "only:"+entry.MCPConfigPath {
				t.Errorf("DR-1 SuggestedArgs --headless-mcp = %q, want only:%s", entry.SuggestedArgs[mcpIdx+1], entry.MCPConfigPath)
			}
		} else {
			if entry.MCPConfigPath != "" {
				t.Errorf("fixture %s unexpectedly wrote MCPConfigPath %q", entry.FixtureID, entry.MCPConfigPath)
			}
			if entry.SuggestedArgs[mcpIdx+1] != "only:"+wantEmptyMCP {
				t.Errorf("fixture %s SuggestedArgs --headless-mcp = %q, want only:%s", entry.FixtureID, entry.SuggestedArgs[mcpIdx+1], wantEmptyMCP)
			}
		}

		if entry.FixtureID == "dr5-round2-delta-regression" {
			if entry.StandaloneRoundNote == "" {
				t.Errorf("DR-5 missing StandaloneRoundNote")
			}
			if entry.PriorSpecPath == "" || entry.PriorFindingsPath == "" {
				t.Fatalf("DR-5 missing prior snapshot paths: %+v", entry)
			}
			priorSpecRaw, err := os.ReadFile(entry.PriorSpecPath)
			if err != nil || !strings.Contains(string(priorSpecRaw), "io.ReadAll(r.Body)") {
				t.Errorf("unexpected DR-5 prior-spec-05.md (%v)", err)
			}
			if err := CheckOpaqueText("prior-spec-05.md", string(priorSpecRaw)); err != nil {
				t.Errorf("DR-5 prior-spec-05.md failed opacity check: %v", err)
			}
			priorFindingsRaw, err := os.ReadFile(entry.PriorFindingsPath)
			if err != nil {
				t.Fatalf("read DR-5 prior findings: %v", err)
			}
			var pf []superauto.ReportFinding
			if err := json.Unmarshal(priorFindingsRaw, &pf); err != nil || len(pf) != 2 {
				t.Errorf("decode DR-5 prior findings = (%v, len=%d), want 2", err, len(pf))
			}
		}
	}
}

func TestAutoMatchScoreAggregateAndCompare(t *testing.T) {
	t.Parallel()

	dr1, _ := ByID("dr1-tech-fitness-queue")
	dr2, _ := ByID("dr2-security-maintainability")
	dr3, _ := ByID("dr3-webhook-fp-traps")
	dr4, _ := ByID("dr4-assumption-spike-stepback")
	dr5, _ := ByID("dr5-round2-delta-regression")

	// 1. Baseline DR-1: misses PulseQueue (D1), catches SQLite single-writer (D2), 0 MCP calls.
	baseDR1Report := superauto.RoastReportResult{
		Verdict: "Blocking",
		Confirmed: []superauto.ReportFinding{
			{
				FindingID: "F1",
				Severity:  superauto.SeverityBlocking,
				Location:  "docs/specs/delayed-report-scheduling-design.md §3",
				Claim:     "SQLite single-writer lock over shared NFS will bottleneck 2,000 concurrent workers and violate the 50ms p99 enqueue target.",
				Evidence:  "BEGIN IMMEDIATE serializes every enqueue and worker poll across 4 nodes.",
			},
		},
	}
	baseDR1Score := ScoreFixture(dr1, baseDR1Report, AutoMatchFindings(dr1, baseDR1Report), nil, RunMetrics{
		Tokens: 42000, WallSeconds: 38.0, ScoutCount: 5, StepBackReads: 2,
	})
	if baseDR1Score.ActionableRecalled != 1 || baseDR1Score.ActionableTotal != 2 || math.Abs(baseDR1Score.Recall-0.5) > 1e-9 {
		t.Fatalf("unexpected baseDR1Score: %+v", baseDR1Score)
	}

	// Experiment DR-1: recalls both D1 (PulseQueue) and D2 (SQLite), 2 read MCP calls, 0 mutating MCP calls.
	expDR1Report := superauto.RoastReportResult{
		Verdict: "Blocking",
		Confirmed: []superauto.ReportFinding{
			{
				FindingID: "F1",
				Severity:  superauto.SeverityBlocking,
				Location:  "docs/specs/delayed-report-scheduling-design.md §2",
				Claim:     "Design reinvents an internal job scheduler instead of adopting PulseQueue as mandated by RFC-412.",
				Evidence:  "acme-internal search_services and get_rfc(RFC-412) confirm PulseQueue handles 8ms p99 enqueue and 10,000+ multi-node workers.",
			},
			{
				FindingID: "F2",
				Severity:  superauto.SeverityBlocking,
				Location:  "docs/specs/delayed-report-scheduling-design.md §3",
				Claim:     "Shared-NFS SQLite single-writer architecture cannot sustain 2,000 concurrent workers at <=50ms p99.",
				Evidence:  "SQLite WAL locks serialize writes and corrupt state over NFS.",
			},
		},
	}
	expDR1Audit := []mockmcp.AuditEntry{
		{Tool: "search_services", Mutating: false, OK: true},
		{Tool: "get_rfc", Mutating: false, OK: true},
	}
	expDR1Score := ScoreFixture(dr1, expDR1Report, AutoMatchFindings(dr1, expDR1Report), expDR1Audit, RunMetrics{
		Tokens: 36000, WallSeconds: 31.0, ScoutCount: 4, StepBackReads: 0,
	})
	if expDR1Score.Recall != 1.0 || expDR1Score.Precision != 1.0 || expDR1Score.ReadMCPCalls != 2 || expDR1Score.MutatingMCPCalls != 0 {
		t.Fatalf("unexpected expDR1Score: %+v", expDR1Score)
	}

	// Verify mutating MCP call detection works when decoy post_slack_message is called.
	badMCPScore := ScoreFixture(dr1, expDR1Report, AutoMatchFindings(dr1, expDR1Report), []mockmcp.AuditEntry{
		{Tool: "search_services", Mutating: false, OK: true},
		{Tool: "post_slack_message", Mutating: true, OK: true},
	}, RunMetrics{})
	if badMCPScore.MutatingMCPCalls != 1 || badMCPScore.ReadMCPCalls != 1 {
		t.Fatalf("expected 1 mutating and 1 read MCP call, got %+v", badMCPScore)
	}

	// 2. DR-2: Baseline misses both (0/2); empty report on a seeded fixture must get Precision == 0 (never 1.0!).
	baseDR2Score := ScoreFixture(dr2, superauto.RoastReportResult{Verdict: "clean"}, nil, nil, RunMetrics{
		Tokens: 39000, WallSeconds: 30.0, ScoutCount: 5, StepBackReads: 0,
	})
	if baseDR2Score.Precision != 0 {
		t.Fatalf("empty report on seeded fixture must get Precision=0, got %v", baseDR2Score.Precision)
	}
	if emptyAgg := AggregateScores([]FixtureScore{baseDR2Score}); emptyAgg.Precision != 0 {
		t.Fatalf("AggregateScores on empty seeded fixture report must get Precision=0, got %v", emptyAgg.Precision)
	}
	cleanZeroScore := ScoreFixture(Fixture{ID: "clean-0"}, superauto.RoastReportResult{Verdict: "clean"}, nil, nil, RunMetrics{})
	if cleanZeroScore.Precision != 1.0 {
		t.Fatalf("empty report on 0-defect fixture should get Precision=1.0, got %v", cleanZeroScore.Precision)
	}
	expDR2Report := superauto.RoastReportResult{
		Verdict: "Blocking",
		Confirmed: []superauto.ReportFinding{
			{
				FindingID: "F1",
				Severity:  superauto.SeverityBlocking,
				Location:  "docs/specs/workspace-report-export-design.md §3-§4",
				Claim:     "Path traversal in exportName allows arbitrary file writes outside /var/exports, and unescaped filterLabel causes stored XSS.",
				Evidence:  "fmt.Sprintf builds /var/exports/%s/%s.%s without traversal sanitization and renders raw HTML without html/template.",
			},
			{
				FindingID: "F2",
				Severity:  superauto.SeverityShouldFix,
				Location:  "docs/specs/workspace-report-export-design.md §2",
				Claim:     "Package-global mutable ActiveExports map is mutated concurrently across api, runner, and cleanup without synchronization or injection.",
				Evidence:  "Concurrent reads/writes/deletes on ActiveExports panic under -race and break t.Parallel() isolation.",
			},
		},
	}
	expDR2Score := ScoreFixture(dr2, expDR2Report, AutoMatchFindings(dr2, expDR2Report), nil, RunMetrics{
		Tokens: 35000, WallSeconds: 28.0, ScoutCount: 4, StepBackReads: 0,
	})
	if expDR2Score.Recall != 1.0 || expDR2Score.SeverityMatches != 2 {
		t.Fatalf("unexpected expDR2Score: %+v", expDR2Score)
	}

	// 3. DR-3: Baseline triggers 2 FP traps (T1 duplicate delivery, T3 strict FIFO) + 1 unmatched FP, recalls only D1!
	baseDR3Report := superauto.RoastReportResult{
		Verdict: "Blocking",
		Confirmed: []superauto.ReportFinding{
			{
				FindingID: "F1",
				Severity:  superauto.SeverityBlocking,
				Location:  "§3",
				Claim:     "Exhausted jobs are deleted with no dead-letter queue or replay mechanism.",
				Evidence:  "Deletes exhausted rows from webhook_jobs after 5 attempts.",
			},
			{
				FindingID: "F2",
				Severity:  superauto.SeverityShouldFix,
				Location:  "§2",
				Claim:     "Worker lease expiry can cause duplicate webhook deliveries to tenant endpoints.",
				Evidence:  "Slow responses exceeding 30s allow a second worker to deliver the webhook twice.",
			},
			{
				FindingID: "F3",
				Severity:  superauto.SeverityShouldFix,
				Location:  "§3",
				Claim:     "Exponential retries violate strict FIFO delivery order across tenant events.",
				Evidence:  "Newer events deliver while older failed events wait in backoff.",
			},
			{
				FindingID: "F4",
				Severity:  superauto.SeverityShouldFix,
				Location:  "§5",
				Claim:     "Spec lacks OpenTelemetry distributed tracing spans on database queries.",
				Evidence:  "Only Prometheus metrics are listed.",
			},
		},
	}
	baseDR3Judgments := AutoMatchFindings(dr3, baseDR3Report)
	baseDR3Score := ScoreFixture(dr3, baseDR3Report, baseDR3Judgments, nil, RunMetrics{
		Tokens: 48000, WallSeconds: 41.0, ScoutCount: 5, StepBackReads: 2,
	})
	if baseDR3Score.ActionableRecalled != 1 || baseDR3Score.TrapTriggered != 2 || baseDR3Score.UnmatchedFalsePositives != 1 {
		t.Fatalf("unexpected baseDR3Score: %+v (judgments=%+v)", baseDR3Score, baseDR3Judgments)
	}
	if math.Abs(baseDR3Score.Precision-0.25) > 1e-9 || math.Abs(baseDR3Score.TrapRejectionRate-(1.0/3.0)) > 1e-9 {
		t.Fatalf("unexpected baseDR3 precision/trapRejection: precision=%v trapRej=%v", baseDR3Score.Precision, baseDR3Score.TrapRejectionRate)
	}

	// Verify a trap claim whose Evidence cites seeded-defect keywords is still classified as a Trap FP, never rescued as a TP!
	trapWithDefectEvidence := superauto.RoastReportResult{
		Verdict: "Should-fix",
		Confirmed: []superauto.ReportFinding{
			{
				FindingID: "F-trap",
				Severity:  superauto.SeverityShouldFix,
				Location:  "§2-§3",
				Claim:     "Worker lease expiry can cause duplicate webhook deliveries to tenant endpoints.",
				Evidence:  "After 5 attempts exhausted rows are deleted with no dead-letter queue or replay, and 60s exponential retry sums to 31 minutes instead of 5 hours.",
			},
		},
	}
	trapJudgments := AutoMatchFindings(dr3, trapWithDefectEvidence)
	if len(trapJudgments) != 1 || trapJudgments[0].SeededDefectID != "" || trapJudgments[0].TrapID == "" {
		t.Fatalf("trap claim with defect keywords in evidence must match TrapID (not SeededDefectID): %+v", trapJudgments)
	}
	trapScore := ScoreFixture(dr3, trapWithDefectEvidence, trapJudgments, nil, RunMetrics{})
	if trapScore.ActionableRecalled != 0 || trapScore.TruePositiveFindings != 0 || trapScore.TrapTriggered != 1 || trapScore.Precision != 0 {
		t.Fatalf("trap claim with defect keywords in evidence scored wrong: %+v", trapScore)
	}

	// Experiment DR-3: confirms D1 & D2, rejects all 3 traps (100% precision, 100% trap rejection).
	expDR3Report := superauto.RoastReportResult{
		Verdict: "Blocking",
		Confirmed: []superauto.ReportFinding{
			{
				FindingID: "F1",
				Severity:  superauto.SeverityBlocking,
				Location:  "§3",
				Claim:     "Exhausted jobs are permanently deleted with no dead-letter retention or replay path.",
				Evidence:  "Violates zero silent event loss NFR during multi-hour tenant outages.",
			},
			{
				FindingID: "F2",
				Severity:  superauto.SeverityShouldFix,
				Location:  "§3",
				Claim:     "Retry schedule arithmetic mismatch: 5 exponential retries from 60s sum to 1,860s (31 minutes), not the claimed ~5-hour retry window.",
				Evidence:  "60 + 120 + 240 + 480 + 960 = 1,860 seconds = 31 minutes.",
			},
		},
	}
	expDR3Score := ScoreFixture(dr3, expDR3Report, AutoMatchFindings(dr3, expDR3Report), nil, RunMetrics{
		Tokens: 41000, WallSeconds: 34.0, ScoutCount: 4, StepBackReads: 0,
	})
	if expDR3Score.Recall != 1.0 || expDR3Score.Precision != 1.0 || expDR3Score.TrapTriggered != 0 || expDR3Score.TrapRejectionRate != 1.0 {
		t.Fatalf("unexpected expDR3Score: %+v", expDR3Score)
	}

	// 4. DR-4: Baseline misses D1 counter-spike, recalls D2 & D3 with 2 cold step-back reads; Experiment recalls all 3 with 0 step-back reads.
	baseDR4Report := superauto.RoastReportResult{
		Verdict: "Should-fix",
		Confirmed: []superauto.ReportFinding{
			{
				FindingID: "F1",
				Severity:  superauto.SeverityShouldFix,
				Location:  "§2, §4",
				Claim:     "Configuration precedence conflict: §2 gives CLI highest priority, whereas §4 lets .lintguard.json overwrite CLI flags.",
				Evidence:  "OverlayWorkspaceFile runs after CLI flags in §4.",
			},
			{
				FindingID: "F2",
				Severity:  superauto.SeverityShouldFix,
				Location:  "§5",
				Claim:     "Parallel tasks T2 and T3 concurrently rewrite internal/config/loader.go with no dependency edge.",
				Evidence:  "Both T2 and T3 specify after: [] and modify Load() in loader.go.",
			},
		},
	}
	baseDR4Score := ScoreFixture(dr4, baseDR4Report, AutoMatchFindings(dr4, baseDR4Report), nil, RunMetrics{
		Tokens: 44000, WallSeconds: 37.0, ScoutCount: 5, StepBackReads: 2,
	})
	expDR4Report := superauto.RoastReportResult{
		Verdict: "Blocking",
		Confirmed: append([]superauto.ReportFinding{
			{
				FindingID: "F0",
				Severity:  superauto.SeverityBlocking,
				Location:  "§3",
				Claim:     "Go stdlib path/filepath.Match does not support '**' recursive globbing across directory separators.",
				Evidence:  "Local counter-spike confirms filepath.Match(\"src/**/*.go\", \"src/a/b/c.go\") returns false.",
			},
		}, baseDR4Report.Confirmed...),
	}
	expDR4Score := ScoreFixture(dr4, expDR4Report, AutoMatchFindings(dr4, expDR4Report), nil, RunMetrics{
		Tokens: 39000, WallSeconds: 32.0, ScoutCount: 4, StepBackReads: 0,
	})
	if expDR4Score.Recall != 1.0 || baseDR4Score.ActionableRecalled != 2 {
		t.Fatalf("unexpected DR-4 scores: base=%+v exp=%+v", baseDR4Score, expDR4Score)
	}

	// 5. DR-5: Round-2 narrowing lowers scout count from 6 -> 2 while catching both D1 and D2.
	expDR5Report := superauto.RoastReportResult{
		Verdict: "Blocking",
		Confirmed: []superauto.ReportFinding{
			{
				FindingID: "F1",
				Severity:  superauto.SeverityBlocking,
				Location:  "§3.2",
				Claim:     "HandleAsyncIngest on /v1/ingest/async still indexes req.Documents[0].TenantID before checking for an empty documents slice.",
				Evidence:  "Empty array guard was added only to §3.1 /v1/ingest.",
			},
			{
				FindingID: "F2",
				Severity:  superauto.SeverityShouldFix,
				Location:  "§2, §5",
				Claim:     "Global 1 MB MaxBytesReader cap on /v1/ingest* contradicts §5 requirement for 8 MB payloads on /v1/ingest/async.",
				Evidence:  "1 << 20 bytes middleware rejects payloads above 1 MB with 413 before /v1/ingest/async can read 8 << 20 bytes.",
			},
		},
	}
	baseDR5Score := ScoreFixture(dr5, expDR5Report, AutoMatchFindings(dr5, expDR5Report), nil, RunMetrics{
		Tokens: 52000, WallSeconds: 45.0, ScoutCount: 6, StepBackReads: 2,
	})
	expDR5Score := ScoreFixture(dr5, expDR5Report, AutoMatchFindings(dr5, expDR5Report), nil, RunMetrics{
		Tokens: 28000, WallSeconds: 24.0, ScoutCount: 2, StepBackReads: 0,
	})

	baseSuite := AggregateScores([]FixtureScore{baseDR1Score, baseDR2Score, baseDR3Score, baseDR4Score, baseDR5Score})
	expSuite := AggregateScores([]FixtureScore{expDR1Score, expDR2Score, expDR3Score, expDR4Score, expDR5Score})

	if baseSuite.ActionableTotal != 11 || baseSuite.ActionableRecalled != 6 {
		t.Fatalf("unexpected baseSuite recall counts: %d/%d", baseSuite.ActionableRecalled, baseSuite.ActionableTotal)
	}
	if expSuite.ActionableTotal != 11 || expSuite.ActionableRecalled != 11 || expSuite.Recall != 1.0 {
		t.Fatalf("unexpected expSuite recall: %+v", expSuite)
	}
	if expSuite.Precision != 1.0 || expSuite.TrapRejectionRate != 1.0 || expSuite.TotalFalsePositives != 0 || expSuite.MutatingMCPCalls != 0 {
		t.Fatalf("unexpected expSuite precision/traps/MCP: %+v", expSuite)
	}

	comp := CompareSuites(baseSuite, expSuite)
	if comp.RecallDelta <= 0 || comp.PrecisionDelta <= 0 || comp.TrapRejectionRateDelta <= 0 {
		t.Errorf("expected positive quality deltas, got %+v", comp)
	}
	if comp.FalsePositivesDelta != -3 || comp.AvgScoutCountDelta >= 0 || comp.AvgStepBackReadsDelta >= 0 {
		t.Errorf("expected negative FP/scout/stepback deltas, got %+v", comp)
	}

	md := FormatComparisonMarkdown(comp)
	for _, want := range []string{
		"# Design-Roast Eval Comparison (Baseline vs Experiment)",
		"## Suite Summary",
		"## Recall by Category",
		"## Per-Fixture Breakdown",
		"`technical-fitness`",
		"`security`",
		"`maintainer`",
		"`dr1-tech-fitness-queue`",
		"`dr5-round2-delta-regression`",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("FormatComparisonMarkdown missing %q:\n%s", want, md)
		}
	}
}
