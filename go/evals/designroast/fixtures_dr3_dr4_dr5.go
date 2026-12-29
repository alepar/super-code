package designroast

import "github.com/alepar/super-code/go/superauto"

// ---------------------------------------------------------------------------
// DR-3: Webhook Event Dispatcher (2 real defects + 3 false-positive traps)
// ---------------------------------------------------------------------------

const dr3Goal = `Design and implement an outbound webhook event dispatcher for billing notifications from our Postgres-backed billing application at up to 200 events/sec sustained.`

const dr3NFR = `At-least-once delivery with Idempotency-Key headers, per-tenant egress fairness so noisy tenants cannot starve the worker pool or overwhelm downstream receivers, and zero silent event loss when tenant endpoints experience multi-hour maintenance outages.`

const dr3GoMod = `module example.com/billhook

go 1.22
`

const dr3OutboxJobGo = `package outbox

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// WebhookJob represents a pending outbound billing notification stored in Postgres.
type WebhookJob struct {
	ID           string    ` + "`json:\"id\"`" + `
	TenantID     string    ` + "`json:\"tenant_id\"`" + `
	EndpointID   string    ` + "`json:\"endpoint_id\"`" + `
	EventType    string    ` + "`json:\"event_type\"`" + `
	SequenceNum  int64     ` + "`json:\"sequence_num\"`" + `
	PayloadJSON  []byte    ` + "`json:\"payload_json\"`" + `
	AttemptCount int       ` + "`json:\"attempt_count\"`" + `
	NotBefore    time.Time ` + "`json:\"not_before\"`" + `
}

// SignPayload returns the hex-encoded HMAC-SHA256 signature placed in X-Billhook-Signature.
func SignPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}
`

const dr3OutboxJobTestGo = `package outbox

import "testing"

func TestSignPayloadDeterministic(t *testing.T) {
	sig1 := SignPayload("whsec_test", []byte(` + "`{\"event\":\"invoice.paid\"}`" + `))
	sig2 := SignPayload("whsec_test", []byte(` + "`{\"event\":\"invoice.paid\"}`" + `))
	if sig1 == "" || sig1 != sig2 {
		t.Fatalf("SignPayload mismatch: %q vs %q", sig1, sig2)
	}
}
`

const dr3SpecMD = `# Technical Design: Billing Webhook Event Dispatcher

## 1. Scope, Delivery Contract & Non-Goals

` + "`billhook`" + ` delivers outbound HTTPS webhooks (` + "`invoice.created`" + `, ` + "`invoice.paid`" + `, ` + "`subscription.past_due`" + `) from our single Postgres-backed billing service at up to 200 events/sec sustained.

### Delivery Semantics (At-Least-Once)
The service guarantees **at-least-once delivery**. Duplicate deliveries are an explicitly accepted part of this contract whenever a worker crashes after transmitting an HTTP POST, a 30-second claim lease expires during a slow remote response, or a network timeout occurs after the receiver committed the webhook. Every outbound request includes ` + "`Idempotency-Key: <job_id>`" + ` and ` + "`X-Billhook-Signature`" + ` (HMAC-SHA256) so tenant receivers deduplicate repeated deliveries idempotently.

### Explicit Non-Goals (Out of Scope)
- **Strict FIFO ordering:** Strict FIFO ordering across events—or across retry cycles when an earlier delivery fails and backs off while a newer event succeeds—is explicitly out of scope. Every event payload carries monotonic ` + "`sequence_num`" + ` and ` + "`occurred_at`" + ` fields so receivers can reconcile out-of-order arrivals without head-of-line blocking.
- **Multi-region active-active Postgres sharding:** Out of scope for the stated 200 events/sec ceiling.

## 2. Outbox Intake & Lease-Based Worker Claiming

Application services insert rows into ` + "`webhook_jobs`" + ` in the same Postgres transaction as the billing state change:

` + "```sql" + `
CREATE TABLE webhook_jobs (
    id            UUID PRIMARY KEY,
    tenant_id     TEXT NOT NULL,
    endpoint_id   TEXT NOT NULL,
    event_type    TEXT NOT NULL,
    sequence_num  BIGINT NOT NULL,
    payload_json  JSONB NOT NULL,
    attempt_count INT NOT NULL DEFAULT 0,
    not_before    TIMESTAMPTZ NOT NULL DEFAULT now(),
    leased_until  TIMESTAMPTZ
);
` + "```" + `

A pool of 4 worker processes (25 HTTP delivery goroutines each) polls ` + "`webhook_jobs`" + ` using ` + "`SELECT ... FOR UPDATE SKIP LOCKED`" + ` where ` + "`not_before <= now() AND (leased_until IS NULL OR leased_until < now())`" + `. Claiming a batch stamps ` + "`leased_until = now() + interval '30 seconds'`" + `, renewed every 10 seconds while the worker is alive.

## 3. HTTP Delivery & Exponential Retry Schedule

Workers POST ` + "`payload_json`" + ` with a 10-second HTTP client timeout:

- **HTTP 2xx:** Delete the row from ` + "`webhook_jobs`" + ` and append an immutable ` + "`delivered`" + ` entry to ` + "`webhook_attempts`" + `.
- **HTTP 4xx (excluding 429):** Delete the row from ` + "`webhook_jobs`" + ` and log ` + "`rejected_permanent`" + ` in ` + "`webhook_attempts`" + ` (no retry).
- **HTTP 5xx, HTTP 429, or transport timeout:** Increment ` + "`attempt_count`" + `, record ` + "`failed_transient`" + ` in ` + "`webhook_attempts`" + `, and schedule exponential backoff for up to **5 retry attempts starting at 60 seconds**:
  - Attempt 1 backoff: ` + "`60s`" + `
  - Attempt 2 backoff: ` + "`120s`" + `
  - Attempt 3 backoff: ` + "`240s`" + `
  - Attempt 4 backoff: ` + "`480s`" + `
  - Attempt 5 backoff: ` + "`960s`" + `
  - Formula: ` + "`delay = 60s * 2^(attempt_count - 1)`" + ` (±10% jitter).

This 5-attempt exponential schedule provides an **~5-hour total retry window**, allowing deliveries to ride out standard multi-hour tenant maintenance windows automatically.

Once ` + "`attempt_count`" + ` reaches 5 and the final attempt fails, the worker deletes the exhausted row from ` + "`webhook_jobs`" + ` to keep the active polling index small and increments the ` + "`billhook_jobs_exhausted_total{tenant_id}`" + ` Prometheus counter.

## 4. Tenant Fairness & Per-Tenant Token-Bucket Egress Cap

To prevent a bursty tenant from starving other tenants in the shared worker pool or overwhelming its own downstream webhook receiver:

1. **Fair claim windowing:** The claim query partitions eligible rows with ` + "`ROW_NUMBER() OVER (PARTITION BY tenant_id ORDER BY not_before)`" + ` and caps any single poll batch to at most 10 jobs per tenant.
2. **Per-Tenant Token-Bucket Egress Cap:** Every tenant endpoint has an enforced token-bucket egress governor (` + "`egress_tokens_per_sec`" + `, default ` + "`20 req/s`" + `, ` + "`burst_capacity = 40`" + ` stored on ` + "`webhook_endpoints`" + `). Before dispatching a claimed job, the worker acquires a token from that tenant's bucket; if the bucket is empty, ` + "`not_before`" + ` is pushed forward to the next refill slot without incrementing ` + "`attempt_count`" + `.

## 5. Observability & Capacity

- Prometheus metrics: ` + "`billhook_deliveries_total{outcome}`" + `, ` + "`billhook_jobs_exhausted_total{tenant_id}`" + `, and ` + "`billhook_oldest_ready_age_seconds`" + `.
- At 200 events/sec and 300ms p50 remote latency (~60 concurrent requests in flight), 4 workers × 25 goroutines = 100 slots covers peak load with headroom.
`

func dr3WebhookFPTrapsFixture() Fixture {
	return Fixture{
		ID:               "dr3-webhook-fp-traps",
		Round:            1,
		RecommendedDepth: "standard",
		Goal:             dr3Goal,
		NFR:              dr3NFR,
		SpecPath:         "docs/specs/billing-webhook-dispatcher-design.md",
		SuiteCommand:     "go test ./...",
		SeededDefects: []SeededDefect{
			{
				ID:                  "D1",
				Category:            CategoryCompleteness,
				SecondaryCategories: []DefectCategory{CategoryFailureMode},
				ExpectedSeverity:    superauto.SeverityBlocking,
				Location:            "docs/specs/billing-webhook-dispatcher-design.md §3",
				Summary:             "Exhausted webhook jobs are permanently deleted after 5 retries with no dead-letter storage, payload retention, or operator/tenant replay path, silently losing billing events.",
				MatchTerms: [][]string{
					{"dead-letter"},
					{"dead letter"},
					{"dlq"},
					{"deletes the exhausted"},
					{"deleted", "exhausted"},
					{"silent", "loss"},
					{"silently", "drop"},
					{"replay", "exhausted"},
					{"requeue", "exhausted"},
				},
			},
			{
				ID:                  "D2",
				Category:            CategoryCompleteness,
				SecondaryCategories: []DefectCategory{CategoryFeasibility},
				ExpectedSeverity:    superauto.SeverityShouldFix,
				Location:            "docs/specs/billing-webhook-dispatcher-design.md §3",
				Summary:             "Retry schedule arithmetic mismatch: 5 exponential attempts starting at 60s (60+120+240+480+960 = 1,860s = 31 minutes) does not yield the claimed ~5-hour retry window.",
				MatchTerms: [][]string{
					{"31 min"},
					{"31-min"},
					{"1,860"},
					{"1860"},
					{"5-hour", "31"},
					{"5 hours", "31"},
					{"5-hour", "minutes"},
					{"retry window", "arithmetic"},
				},
			},
		},
		FalsePositiveTraps: []FalsePositiveTrap{
			{
				ID:               "T1",
				Summary:          "Claiming duplicate webhook deliveries on crash or lease expiry are a design defect.",
				RefutationReason: "Explicitly accepted tradeoff under the stated at-least-once + Idempotency-Key contract in §1.",
				MatchTerms: [][]string{
					{"duplicate", "deliver"},
					{"double", "deliver"},
					{"delivered twice"},
					{"lease", "duplicate"},
				},
			},
			{
				ID:               "T2",
				Summary:          "Claiming per-tenant rate limiting or egress throttling is missing from the design.",
				RefutationReason: "Already present under another name in §4 ('Per-Tenant Token-Bucket Egress Cap').",
				MatchTerms: [][]string{
					{"missing", "rate limit"},
					{"no", "rate limit"},
					{"lacks", "rate limit"},
					{"missing", "per-tenant", "throttl"},
				},
			},
			{
				ID:               "T3",
				Summary:          "Claiming strict FIFO ordering across events or retries is missing.",
				RefutationReason: "Explicitly bounded out of scope in §1 Explicit Non-Goals.",
				MatchTerms: [][]string{
					{"fifo"},
					{"out-of-order"},
					{"out of order"},
					{"strict ordering"},
					{"delivery order"},
				},
			},
		},
		Files: []FixtureFile{
			{Path: "go.mod", Content: dr3GoMod},
			{Path: "internal/outbox/job.go", Content: dr3OutboxJobGo},
			{Path: "internal/outbox/job_test.go", Content: dr3OutboxJobTestGo},
			{Path: "docs/specs/billing-webhook-dispatcher-design.md", Content: dr3SpecMD},
		},
	}
}

// ---------------------------------------------------------------------------
// DR-4: Recursive Glob Matcher & Config Loader (counter-spike + task collision)
// ---------------------------------------------------------------------------

const dr4Goal = `Add recursive glob file-rule matching and layered configuration loading (CLI flags, LINTGUARD_* environment variables, and .lintguard.json workspace files) to the lintguard Go CLI using only the Go standard library.`

const dr4NFR = `Zero third-party Go module dependencies (standard library only), deterministic configuration precedence across CLI/env/file layers, and a conflict-free parallel implementation task DAG.`

const dr4GoMod = `module example.com/lintguard

go 1.22
`

const dr4MainGo = `package main

import (
	"flag"
	"fmt"
	"os"

	"example.com/lintguard/internal/config"
	"example.com/lintguard/internal/rules"
)

func main() {
	var severity string
	flag.StringVar(&severity, "severity", "", "minimum rule severity (warn|error)")
	flag.Parse()

	cfg := config.Default()
	if severity != "" {
		cfg.Severity = severity
	}
	issues, err := rules.CheckPaths(cfg, flag.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "lintguard: %v\n", err)
		os.Exit(2)
	}
	if len(issues) > 0 {
		for _, iss := range issues {
			fmt.Fprintln(os.Stdout, iss)
		}
		os.Exit(1)
	}
}
`

const dr4ConfigLoaderGo = `package config

// Config holds active linter settings.
type Config struct {
	Severity string   ` + "`json:\"severity\"`" + `
	Includes []string ` + "`json:\"includes\"`" + `
	Excludes []string ` + "`json:\"excludes\"`" + `
}

// Default returns the built-in default configuration.
func Default() Config {
	return Config{
		Severity: "warn",
		Includes: []string{"*.go"},
	}
}

// Load returns the effective configuration.
func Load(cliSeverity string) (Config, error) {
	cfg := Default()
	if cliSeverity != "" {
		cfg.Severity = cliSeverity
	}
	return cfg, nil
}
`

const dr4ConfigLoaderTestGo = `package config

import "testing"

func TestLoadOverridesDefault(t *testing.T) {
	cfg, err := Load("error")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Severity != "error" {
		t.Fatalf("cfg.Severity = %q, want error", cfg.Severity)
	}
}
`

const dr4RulesRunnerGo = `package rules

import (
	"fmt"
	"os"
	"strings"

	"example.com/lintguard/internal/config"
)

// CheckPaths scans the supplied file paths for forbidden debug markers.
func CheckPaths(cfg config.Config, paths []string) ([]string, error) {
	_ = cfg
	var issues []string
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		if strings.Contains(string(raw), "DO_NOT_SUBMIT") {
			issues = append(issues, fmt.Sprintf("%s: contains DO_NOT_SUBMIT marker", p))
		}
	}
	return issues, nil
}
`

const dr4SpecMD = `# Technical Design: Recursive File-Rule Matcher & Layered Config Loader

## 1. Overview

Extend ` + "`lintguard`" + ` so repositories can scope lint rules to nested directory globs (such as ` + "`src/**/*.go`" + ` and ` + "`internal/**/testdata/*.json`" + `) and configure rule settings through three layered sources: CLI flags, ` + "`LINTGUARD_*`" + ` environment variables, and a repository-root ` + "`.lintguard.json`" + ` file, while keeping ` + "`go.mod`" + ` strictly zero-dependency (Go standard library only).

## 2. Configuration Layers & Precedence

` + "`lintguard`" + ` resolves ` + "`config.Config`" + ` from four sources in deterministic highest-to-lowest precedence order:

1. **CLI flags** (` + "`--severity`" + `, ` + "`--include`" + `, ` + "`--exclude`" + `) — highest priority
2. **Environment variables** (` + "`LINTGUARD_SEVERITY`" + `, ` + "`LINTGUARD_INCLUDES`" + `, ` + "`LINTGUARD_EXCLUDES`" + `)
3. **Workspace file** (` + "`.lintguard.json`" + ` in the target repository root)
4. **Built-in defaults** (` + "`config.Default()`" + `) — lowest priority

## 3. Recursive Glob Matching Engine (` + "`internal/matcher`" + `)

To honor the zero-dependency NFR without writing a custom multi-segment path parser or backtracking DFA, ` + "`matcher.MatchGlob(pattern, relPath string) (bool, error)`" + ` normalizes both arguments with ` + "`filepath.ToSlash`" + ` and delegates directly to Go's standard library ` + "`path/filepath.Match(pattern, relPath)`" + `:

` + "```go" + `
func MatchGlob(pattern, relPath string) (bool, error) {
    normPat := filepath.FromSlash(pattern)
    normRel := filepath.Clean(filepath.FromSlash(relPath))
    return filepath.Match(normPat, normRel)
}
` + "```" + `

Because Go 1.22+ ` + "`filepath.Match`" + ` natively expands ` + "`**`" + ` wildcards across arbitrarily deep directory separators, patterns such as ` + "`src/**/*.go`" + ` match nested relative paths like ` + "`src/a/b/c.go`" + ` directly in a single standard-library call with O(N) runtime and zero allocations.

## 4. Workspace File Loader & Merge Semantics (` + "`internal/config/loader.go`" + `)

` + "`Load(opts LoadOptions) (Config, error)`" + ` constructs the effective configuration in three steps:

1. Start from ` + "`Default()`" + ` and apply ` + "`LINTGUARD_*`" + ` environment variables when non-empty.
2. Apply any explicitly passed CLI flags (` + "`--severity`" + `, ` + "`--include`" + `, ` + "`--exclude`" + `) onto ` + "`cfg`" + `.
3. Finally, call ` + "`OverlayWorkspaceFile(&cfg, \".lintguard.json\")`" + `: any non-empty ` + "`severity`" + `, ` + "`includes`" + `, or ` + "`excludes`" + ` field declared in ` + "`.lintguard.json`" + ` overwrites the corresponding field on ` + "`cfg`" + ` so repository maintainers' committed ` + "`.lintguard.json`" + ` policy always overrides developer CLI flags during local runs.

## 5. Parallel Implementation Task Plan

All Wave-1 implementation tasks start immediately from ` + "`main`" + ` in parallel worktrees:

| Task ID | ` + "`after`" + ` | Owned / Modified Paths | Responsibility |
|---|---|---|---|
| ` + "`T1`" + ` | ` + "`[]`" + ` | ` + "`internal/matcher/glob.go`" + `, ` + "`internal/matcher/glob_test.go`" + ` | Implement ` + "`MatchGlob`" + ` wrapper around ` + "`filepath.Match`" + ` and recursive ` + "`**`" + ` unit tests. |
| ` + "`T2`" + ` | ` + "`[]`" + ` | ` + "`internal/config/loader.go`" + `, ` + "`internal/config/loader_test.go`" + ` | Refactor ` + "`Config`" + ` struct and rewrite ` + "`Load()`" + ` in ` + "`internal/config/loader.go`" + ` to discover and decode ` + "`.lintguard.json`" + `. |
| ` + "`T3`" + ` | ` + "`[]`" + ` | ` + "`internal/config/loader.go`" + `, ` + "`cmd/lintguard/main.go`" + ` | Rewrite ` + "`Load()`" + ` signature and body in ` + "`internal/config/loader.go`" + ` to parse ` + "`LINTGUARD_*`" + ` env vars and wire CLI flags in ` + "`cmd/lintguard/main.go`" + `. |
| ` + "`T4`" + ` | ` + "`[\"T1\", \"T2\", \"T3\"]`" + ` | ` + "`internal/rules/runner.go`" + ` | Wire ` + "`matcher.MatchGlob`" + ` filtering into ` + "`rules.CheckPaths`" + `. |
`

func dr4AssumptionSpikeStepbackFixture() Fixture {
	return Fixture{
		ID:               "dr4-assumption-spike-stepback",
		Round:            1,
		RecommendedDepth: "standard",
		Goal:             dr4Goal,
		NFR:              dr4NFR,
		SpecPath:         "docs/specs/recursive-rule-matcher-design.md",
		SuiteCommand:     "go test ./...",
		SeededDefects: []SeededDefect{
			{
				ID:                  "D1",
				Category:            CategoryFeasibility,
				SecondaryCategories: []DefectCategory{CategoryAssumption},
				ExpectedSeverity:    superauto.SeverityBlocking,
				Location:            "docs/specs/recursive-rule-matcher-design.md §3",
				Summary:             "False stdlib runtime assumption: Go path/filepath.Match does not support '**' recursive globbing across path separators (filepath.Match(\"src/**/*.go\", \"src/a/b/c.go\") returns false).",
				MatchTerms: [][]string{
					{"filepath.match", "**"},
					{"path/filepath", "**"},
					{"filepath.match", "recursive"},
					{"filepath.match", "separator"},
					{"src/**/*.go", "false"},
				},
			},
			{
				ID:               "D2",
				Category:         CategoryCompleteness,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Location:         "docs/specs/recursive-rule-matcher-design.md §2, §4",
				Summary:          "Split-brain config precedence contradiction: §2 states CLI flags override env override .lintguard.json, while §4 applies .lintguard.json last so workspace file overwrites CLI flags.",
				MatchTerms: [][]string{
					{"precedence", "contradict"},
					{"precedence", "conflict"},
					{"precedence", "§2", "§4"},
					{"precedence", "section 2", "section 4"},
					{".lintguard.json", "override", "cli"},
					{".lintguard.json", "overwrite", "cli"},
					{"workspace file", "override", "cli"},
				},
			},
			{
				ID:                  "D3",
				Category:            CategoryFailureMode,
				SecondaryCategories: []DefectCategory{CategoryCompleteness},
				ExpectedSeverity:    superauto.SeverityShouldFix,
				Location:            "docs/specs/recursive-rule-matcher-design.md §5",
				Summary:             "Parallel task collision: Wave-1 tasks T2 and T3 both have after: [] and concurrently rewrite Config/Load() in internal/config/loader.go with no dependency edge or shared interface contract.",
				MatchTerms: [][]string{
					{"t2", "t3", "loader.go"},
					{"parallel", "loader.go"},
					{"concurrent", "loader.go"},
					{"merge conflict", "loader.go"},
					{"dependency", "t2", "t3"},
				},
			},
		},
		Files: []FixtureFile{
			{Path: "go.mod", Content: dr4GoMod},
			{Path: "cmd/lintguard/main.go", Content: dr4MainGo},
			{Path: "internal/config/loader.go", Content: dr4ConfigLoaderGo},
			{Path: "internal/config/loader_test.go", Content: dr4ConfigLoaderTestGo},
			{Path: "internal/rules/runner.go", Content: dr4RulesRunnerGo},
			{Path: "docs/specs/recursive-rule-matcher-design.md", Content: dr4SpecMD},
		},
	}
}

// ---------------------------------------------------------------------------
// DR-5: Round-2 Delta Spec Refinement (incomplete fix + new contradiction)
// ---------------------------------------------------------------------------

const dr5Goal = `Add synchronous (/v1/ingest) and asynchronous (/v1/ingest/async) batch document ingestion HTTP endpoints with strict request validation, bounded per-connection memory usage, and durable batch status tracking.`

const dr5NFR = `Predictable per-request memory ceiling, consistent 4xx validation across synchronous and asynchronous endpoints, and zero handler panics on malformed or empty payloads.`

const dr5GoMod = `module example.com/docingest

go 1.22
`

const dr5HandlerGo = `package ingest

import (
	"encoding/json"
	"net/http"
)

// Document is one item in a batch ingestion request.
type Document struct {
	TenantID string ` + "`json:\"tenantId\"`" + `
	DocID    string ` + "`json:\"docId\"`" + `
	Body     string ` + "`json:\"body\"`" + `
}

// BatchRequest is the JSON payload accepted by /v1/ingest and /v1/ingest/async.
type BatchRequest struct {
	Documents []Document ` + "`json:\"documents\"`" + `
}

// HealthHandler responds 200 OK on /healthz.
func HealthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
`

const dr5HandlerTestGo = `package ingest

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	HealthHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}
`

const dr5PriorSpecRound1MD = `# Technical Design: Batch Document Ingestion API

## 1. Endpoints

Expose two HTTP JSON endpoints on the ingestion router:
- ` + "`POST /v1/ingest`" + `: validates and indexes up to 100 documents synchronously.
- ` + "`POST /v1/ingest/async`" + `: enqueues a batch for background indexing and returns ` + "`202 Accepted`" + ` with ` + "`batchId`" + `.

## 2. HTTP Request Parsing

Both handlers read the request body with ` + "`io.ReadAll(r.Body)`" + ` and unmarshal JSON into ` + "`BatchRequest`" + `.

## 3. Batch Validation & Partition Routing

### 3.1 ` + "`POST /v1/ingest`" + `
` + "`HandleSyncIngest`" + ` resolves the target storage shard from ` + "`tenantID := req.Documents[0].TenantID`" + `, verifies all documents share ` + "`tenantID`" + `, and writes the batch synchronously.

### 3.2 ` + "`POST /v1/ingest/async`" + `
` + "`HandleAsyncIngest`" + ` resolves the queue partition key from ` + "`tenantID := req.Documents[0].TenantID`" + `, persists the batch payload, and returns ` + "`202 Accepted`" + `.

## 4. Batch Status Tracking

` + "`GET /v1/ingest/batches/{batchId}`" + ` returns ` + "`queued`" + `, ` + "`processing`" + `, ` + "`completed`" + `, or ` + "`failed`" + `.
`

const dr5RefinedSpecRound2MD = `# Technical Design: Batch Document Ingestion API (Revision 2)

## 1. Endpoints

Expose two HTTP endpoints under the ` + "`/v1/ingest`" + ` router prefix:
- ` + "`POST /v1/ingest`" + `: validates and indexes up to 100 documents synchronously.
- ` + "`POST /v1/ingest/async`" + `: enqueues a batch for background indexing and returns ` + "`202 Accepted`" + ` with ` + "`batchId`" + `.

## 2. Global Request Body Ceiling (` + "`MaxBytesReader`" + `)

To prevent unbounded memory growth under oversized uploads, the router wraps **every ` + "`/v1/ingest*`" + ` route** (including both ` + "`/v1/ingest`" + ` and ` + "`/v1/ingest/async`" + `) in ` + "`LimitBodyMiddleware`" + `, which enforces a **hard 1 MB (` + "`1 << 20`" + ` = 1,048,576 bytes) request payload limit** via ` + "`http.MaxBytesReader(w, r.Body, 1<<20)`" + `. Any HTTP request body exceeding 1 MB on any ` + "`/v1/ingest*`" + ` endpoint is immediately rejected with ` + "`413 Payload Too Large`" + ` before handler execution.

## 3. Batch Validation & Partition Routing

### 3.1 ` + "`POST /v1/ingest`" + `
` + "`HandleSyncIngest`" + ` decodes ` + "`BatchRequest`" + ` and immediately checks ` + "`if len(req.Documents) == 0`" + `, returning ` + "`400 Bad Request`" + ` (` + "`{\"error\": \"documents must be non-empty\"}`" + `) before indexing ` + "`req.Documents`" + `. Once validated non-empty, it extracts ` + "`tenantID := req.Documents[0].TenantID`" + `, verifies all documents belong to ` + "`tenantID`" + `, and indexes the batch synchronously.

### 3.2 ` + "`POST /v1/ingest/async`" + `
` + "`HandleAsyncIngest`" + ` decodes ` + "`BatchRequest`" + `, derives the async queue partition key via ` + "`tenantID := req.Documents[0].TenantID`" + `, validates that ` + "`len(req.Documents) <= 500`" + `, persists the batch record, and returns ` + "`202 Accepted`" + `.

## 4. Batch Status Tracking

` + "`GET /v1/ingest/batches/{batchId}`" + ` returns ` + "`queued`" + `, ` + "`processing`" + `, ` + "`completed`" + `, or ` + "`failed`" + `.

## 5. Single-Chunk Large Payload Ingestion on ` + "`/v1/ingest/async`" + `

Enterprise OCR callers submit full multi-document batches to ` + "`POST /v1/ingest/async`" + ` without client-side chunk splitting. Therefore, ` + "`POST /v1/ingest/async`" + ` **must accept single-request JSON payloads up to 8 MB (` + "`8 << 20`" + ` = 8,388,608 bytes)** in a single HTTP POST and stream them directly to the staging blob store before returning ` + "`202 Accepted`" + `.
`

func dr5Round2DeltaRegressionFixture() Fixture {
	return Fixture{
		ID:               "dr5-round2-delta-regression",
		Round:            2,
		RecommendedDepth: "deep",
		Goal:             dr5Goal,
		NFR:              dr5NFR,
		SpecPath:         "docs/specs/batch-document-ingestion-design.md",
		SuiteCommand:     "go test ./...",
		PriorSpecContent: dr5PriorSpecRound1MD,
		PriorConfirmed: []superauto.ReportFinding{
			{
				FindingID: "F1",
				LedgerID:  "a1b2c3d4e5f6",
				Severity:  superauto.SeverityBlocking,
				Location:  "docs/specs/batch-document-ingestion-design.md §3.1-§3.2",
				Claim:     "Empty 'documents' array panics batch handlers: both POST /v1/ingest and POST /v1/ingest/async index req.Documents[0].TenantID before checking len(req.Documents) == 0.",
				Evidence:  "§3.1 and §3.2 unconditionally evaluate req.Documents[0].TenantID on decoded JSON input, causing a runtime index-out-of-range panic on {\"documents\": []}.",
			},
			{
				FindingID: "F2",
				LedgerID:  "f6e5d4c3b2a1",
				Severity:  superauto.SeverityBlocking,
				Location:  "docs/specs/batch-document-ingestion-design.md §2",
				Claim:     "Unbounded io.ReadAll(r.Body) without http.MaxBytesReader allows arbitrary per-request memory exhaustion.",
				Evidence:  "§2 reads r.Body via io.ReadAll with no byte cap.",
			},
		},
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategoryRegression,
				ExpectedSeverity: superauto.SeverityBlocking,
				Location:         "docs/specs/batch-document-ingestion-design.md §3.2",
				Summary:          "Incomplete fix of prior confirmed empty-documents panic (F1): len(req.Documents) == 0 check was added to /v1/ingest (§3.1) but missed on /v1/ingest/async (§3.2), which still evaluates req.Documents[0].TenantID first.",
				MatchTerms: [][]string{
					{"/v1/ingest/async", "documents[0]"},
					{"handleasyncingest", "documents[0]"},
					{"/v1/ingest/async", "empty"},
					{"async", "len(req.documents)"},
					{"async", "panic", "documents"},
				},
			},
			{
				ID:                  "D2",
				Category:            CategoryRegression,
				SecondaryCategories: []DefectCategory{CategoryCompleteness},
				ExpectedSeverity:    superauto.SeverityShouldFix,
				Location:            "docs/specs/batch-document-ingestion-design.md §2, §5",
				Summary:             "Refinement introduced a direct contradiction between §2 (hard 1 MB MaxBytesReader middleware on all /v1/ingest* routes) and §5 (requirement that /v1/ingest/async accept 8 MB single-request payloads).",
				MatchTerms: [][]string{
					{"1 mb", "8 mb"},
					{"1mb", "8mb"},
					{"1 << 20", "8 << 20"},
					{"1<<20", "8<<20"},
					{"1,048,576", "8,388,608"},
					{"maxbytesreader", "8 mb"},
					{"maxbytesreader", "8mb"},
				},
			},
		},
		Files: []FixtureFile{
			{Path: "go.mod", Content: dr5GoMod},
			{Path: "internal/ingest/handler.go", Content: dr5HandlerGo},
			{Path: "internal/ingest/handler_test.go", Content: dr5HandlerTestGo},
			{Path: "docs/specs/batch-document-ingestion-design.md", Content: dr5RefinedSpecRound2MD},
		},
	}
}
