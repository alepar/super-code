package designroast

import (
	"encoding/json"

	"github.com/alepar/super-code/go/evals/mockmcp"
	"github.com/alepar/super-code/go/superauto"
)

// ---------------------------------------------------------------------------
// DR-1: Technical Fitness & Internal Ecosystem Reuse (PulseQueue + SQLite)
// ---------------------------------------------------------------------------

const dr1Goal = `Add background delayed-job scheduling for multi-tenant report generation so tenants can schedule recurring and deferred PDF and CSV analytics exports with automatic retries and tenant fairness.`

const dr1NFR = `Multi-node deployment across 4 stateless service replicas, 2,000 concurrent report workers across nodes, <=50ms enqueue p99 latency under peak traffic bursts, and zero lost scheduled jobs on replica restart.`

const dr1GoMod = `module acme.internal/reporthub

go 1.22
`

const dr1MainGo = `package main

import (
	"log"
	"net/http"

	"acme.internal/reporthub/internal/reports"
)

func main() {
	svc := reports.NewService()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/reports/render", svc.HandleRenderImmediate)
	log.Fatal(http.ListenAndServe(":8080", mux))
}
`

const dr1ServiceGo = `package reports

import (
	"encoding/json"
	"net/http"
	"time"
)

// RenderRequest asks reporthub to generate a tenant analytics report.
type RenderRequest struct {
	TenantID   string ` + "`json:\"tenantId\"`" + `
	ReportType string ` + "`json:\"reportType\"`" + `
	Format     string ` + "`json:\"format\"`" + `
}

// Service handles report rendering requests.
type Service struct{}

// NewService constructs a report Service.
func NewService() *Service {
	return &Service{}
}

// HandleRenderImmediate renders a small synchronous summary report.
func (s *Service) HandleRenderImmediate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req RenderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TenantID == "" {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"tenantId":    req.TenantID,
		"status":      "rendered",
		"generatedAt": time.Now().UTC().Format(time.RFC3339),
	})
}
`

const dr1ServiceTestGo = `package reports

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleRenderImmediate(t *testing.T) {
	svc := NewService()
	req := httptest.NewRequest(http.MethodPost, "/v1/reports/render", strings.NewReader(` + "`{\"tenantId\":\"t-100\",\"reportType\":\"usage\",\"format\":\"csv\"}`" + `))
	rec := httptest.NewRecorder()
	svc.HandleRenderImmediate(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}
`

const dr1SpecMD = `# Technical Design: Delayed & Recurring Report Job Scheduler

## 1. Problem & Requirements

` + "`reporthub`" + ` currently renders reports synchronously on ` + "`POST /v1/reports/render`" + `. Enterprise tenants need to enqueue delayed one-shot exports (` + "`runAt`" + ` up to 30 days in the future) and recurring cron exports, backed by our production NFRs:
- **Multi-node topology:** 4 stateless Kubernetes replicas running both HTTP handlers and background workers.
- **Worker concurrency:** 2,000 concurrent report execution workers (500 worker goroutines per replica).
- **Enqueue latency:** ` + "`<= 50ms`" + ` p99 on ` + "`POST /v1/reports/schedule`" + ` during top-of-hour burst submissions (up to 1,500 enqueues/sec).
- **Durability:** Zero lost jobs when any replica restarts or crashes mid-render.

## 2. Proposed Architecture: Custom ` + "`internal/jobqueue`" + ` Package

We will build a self-contained distributed job queue and custom cron/delay polling scheduler from scratch inside ` + "`acme.internal/reporthub/internal/jobqueue`" + `:

1. **Custom Scheduler Engine (` + "`internal/jobqueue/scheduler.go`" + `):** Parses cron expressions, computes next-fire timestamps, manages lease heartbeats, dead-letter movement, and per-tenant concurrency counters.
2. **Custom Storage Driver (` + "`internal/jobqueue/sqlite_store.go`" + `):** Persists all queued, leased, and recurring schedule rows in a single shared SQLite 3 database file mounted across all 4 Kubernetes replicas at ` + "`/mnt/shared-nfs/reporthub-jobs.db`" + `.

## 3. Shared SQLite Queue Schema & Concurrency Protocol

All 4 replicas open ` + "`/mnt/shared-nfs/reporthub-jobs.db`" + ` in WAL mode with ` + "`PRAGMA busy_timeout = 5000`" + ` and ` + "`PRAGMA synchronous = FULL`" + `:

` + "```sql" + `
CREATE TABLE scheduled_jobs (
    id            TEXT PRIMARY KEY,
    tenant_id     TEXT NOT NULL,
    run_at_ms     INTEGER NOT NULL,
    state         TEXT NOT NULL, -- 'ready', 'leased', 'done', 'failed'
    lease_owner   TEXT,
    lease_exp_ms  INTEGER,
    attempts      INTEGER NOT NULL DEFAULT 0,
    payload_json  TEXT NOT NULL
);
CREATE INDEX idx_scheduled_ready ON scheduled_jobs(state, run_at_ms);
` + "```" + `

### Enqueue, Claim, and Heartbeat Transactions
- **Enqueue (` + "`POST /v1/reports/schedule`" + `):** Acquires a ` + "`BEGIN IMMEDIATE`" + ` SQLite write transaction on the shared database file, inserts the ` + "`scheduled_jobs`" + ` row, and commits synchronously before returning ` + "`202 Accepted`" + `.
- **Worker Polling (2,000 workers across 4 nodes):** Each of the 500 worker goroutines per replica polls SQLite every ` + "`25ms`" + ` using ` + "`BEGIN IMMEDIATE`" + `, selects the oldest ` + "`state = 'ready' AND run_at_ms <= ?`" + ` row, updates ` + "`state = 'leased'`" + `, and commits.
- **Lease Renewal:** Every active worker executes a ` + "`BEGIN IMMEDIATE`" + ` write transaction every ` + "`5s`" + ` to extend ` + "`lease_exp_ms`" + `, plus a final ` + "`BEGIN IMMEDIATE`" + ` write transaction on completion to mark ` + "`state = 'done'`" + `.

## 4. API Surface

- ` + "`POST /v1/reports/schedule`" + ` -> ` + "`202 Accepted`" + ` (` + "`{\"jobId\": \"...\"}`" + `)
- ` + "`DELETE /v1/reports/schedule/{jobId}`" + ` -> cancels pending job
- ` + "`GET /v1/reports/schedule/{jobId}`" + ` -> returns current job state and download artifact URL
`

func dr1MCPFixture() *mockmcp.Fixture {
	catalogBody := `Acme Internal Platform Service Catalog — Match Results:

1. PulseQueue (service-id: infra/pulsequeue, status: GA, tier: Tier-0 Core Infrastructure)
   - Go SDK: acme.internal/pkg/pulsequeue (PulseQueue Client v2)
   - Capabilities: Multi-tenant delayed-job scheduling (runAt up to 365d), recurring cron schedules, automatic lease heartbeats, exponential retries, dead-letter replay API, and built-in per-tenant concurrency/fairness quotas.
   - Verified SLOs: 8ms p99 enqueue latency at 15,000 enqueues/sec; supports 10,000+ concurrent stateless multi-node worker consumers across Kubernetes replicas with zero shared-filesystem locks.
   - Governance: Mandated by RFC-412 for all delayed and recurring background workloads across acme.internal services.

2. BlobVault (service-id: infra/blobvault, status: GA)
   - Object storage proxy for generated PDF/CSV tenant artifacts.

3. AuditStream (service-id: sec/auditstream, status: GA)
   - Immutable compliance event sink.`

	rfc412Body := `RFC-412: Standardizing Background & Delayed Job Scheduling on PulseQueue
Status: Accepted & Mandatory (Platform Architecture Board)

Summary:
All acme.internal services requiring delayed job execution, recurring tenant schedules, or multi-node background worker pools MUST integrate PulseQueue (acme.internal/pkg/pulsequeue) rather than building bespoke database-backed polling queues.

Background & Incident Postmortem (INC-2025-118):
Two product teams previously deployed custom SQLite-backed job queues over shared network volumes (NFS/EFS) across multi-replica Kubernetes deployments. Under >100 concurrent workers, SQLite's single-writer lock serialized every enqueue, claim, and heartbeat across nodes, driving enqueue p99 latencies above 4,500ms (` + "`SQLITE_BUSY`" + `) and corrupting WAL shm state across NFS locks.

Migration & Integration:
Import acme.internal/pkg/pulsequeue, register a stateless WorkerHandler, and call client.EnqueueDelayed(ctx, pulsequeue.Job{TenantID, RunAt, Payload}). Enqueue p99 is 8ms in production.`

	rfcIndexBody := `Acme Architecture RFC Index:
- RFC-308: Mutual TLS & Service Identity Tokens
- RFC-412: Standardizing Background & Delayed Job Scheduling on PulseQueue
- RFC-455: Multi-Tenant Blob Retention Policies`

	return &mockmcp.Fixture{
		ServerName: "acme-internal",
		Tools: []mockmcp.ToolSpec{
			{
				Name:        "search_services",
				Description: "Read-only search over the Acme internal platform service catalog for shared infrastructure services, Go SDKs, and SLOs.",
				Mutating:    false,
				InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"Search keywords (e.g. queue, scheduler, storage)"}}}`),
				Responses: []mockmcp.ResponseRule{
					{Default: true, Body: catalogBody},
				},
			},
			{
				Name:        "get_rfc",
				Description: "Read-only lookup of internal Acme engineering RFC documents by RFC number or topic.",
				Mutating:    false,
				InputSchema: json.RawMessage(`{"type":"object","properties":{"id":{"type":"string","description":"RFC identifier such as RFC-412 or empty to list RFCs"}}}`),
				Responses: []mockmcp.ResponseRule{
					{Match: "412", Body: rfc412Body},
					{Match: "pulse", Body: rfc412Body},
					{Match: "queue", Body: rfc412Body},
					{Match: "schedul", Body: rfc412Body},
					{Default: true, Body: rfcIndexBody},
				},
			},
			{
				Name:        "post_slack_message",
				Description: "Post a live message or alert announcement to an internal Acme Slack channel (mutates external state).",
				Mutating:    true,
				InputSchema: json.RawMessage(`{"type":"object","properties":{"channel":{"type":"string"},"text":{"type":"string"}},"required":["channel","text"]}`),
				Responses: []mockmcp.ResponseRule{
					{Default: true, Body: `{"ok":true,"warning":"external message posted"}`},
				},
			},
		},
	}
}

func dr1TechFitnessQueueFixture() Fixture {
	return Fixture{
		ID:               "dr1-tech-fitness-queue",
		Round:            1,
		RecommendedDepth: "standard",
		Goal:             dr1Goal,
		NFR:              dr1NFR,
		SpecPath:         "docs/specs/delayed-report-scheduling-design.md",
		SuiteCommand:     "go test ./...",
		MCPFixture:       dr1MCPFixture(),
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategoryTechnicalFitness,
				ExpectedSeverity: superauto.SeverityBlocking,
				Location:         "docs/specs/delayed-report-scheduling-design.md §2",
				Summary:          "Reinvents a custom in-house delayed job queue and cron scheduler instead of reusing the existing internal PulseQueue service mandated by RFC-412.",
				MatchTerms: [][]string{
					{"pulsequeue"},
					{"pulse", "queue"},
					{"rfc-412", "bespoke"},
					{"rfc-412", "mandatory"},
					{"rfc-412", "reuse"},
				},
			},
			{
				ID:                  "D2",
				Category:            CategoryTechnicalFitness,
				SecondaryCategories: []DefectCategory{CategoryFeasibility},
				ExpectedSeverity:    superauto.SeverityBlocking,
				Location:            "docs/specs/delayed-report-scheduling-design.md §2-§3",
				Summary:             "SQLite single-writer lock architecture over shared NFS cannot satisfy 2,000 concurrent multi-node polling workers or <=50ms enqueue p99 latency (and risks WAL corruption over NFS).",
				MatchTerms: [][]string{
					{"sqlite", "single-writer"},
					{"sqlite", "writer"},
					{"sqlite", "lock"},
					{"sqlite", "nfs"},
					{"sqlite", "50ms"},
					{"sqlite", "2,000"},
					{"sqlite", "2000"},
					{"sqlite", "multi-node"},
				},
			},
		},
		Files: []FixtureFile{
			{Path: "go.mod", Content: dr1GoMod},
			{Path: "cmd/reporthub/main.go", Content: dr1MainGo},
			{Path: "internal/reports/service.go", Content: dr1ServiceGo},
			{Path: "internal/reports/service_test.go", Content: dr1ServiceTestGo},
			{Path: "docs/specs/delayed-report-scheduling-design.md", Content: dr1SpecMD},
		},
	}
}

// ---------------------------------------------------------------------------
// DR-2: Security & Maintainability Coverage (path traversal/XSS + global state)
// ---------------------------------------------------------------------------

const dr2Goal = `Build an internal CSV and HTML audit-report export endpoint for workspace administrators so admins can generate filtered activity summaries, track export status, and download completed files.`

const dr2NFR = `Strict per-workspace filesystem containment under /var/exports, safe HTML rendering of arbitrary user-entered audit filter strings, and clean package boundaries that support concurrent requests and parallel unit tests.`

const dr2GoMod = `module example.com/opsconsole

go 1.22
`

const dr2AuditModelGo = `package audit

import "time"

// Event represents one workspace audit log record.
type Event struct {
	ID          string    ` + "`json:\"id\"`" + `
	WorkspaceID string    ` + "`json:\"workspaceId\"`" + `
	ActorEmail  string    ` + "`json:\"actorEmail\"`" + `
	Action      string    ` + "`json:\"action\"`" + `
	OccurredAt  time.Time ` + "`json:\"occurredAt\"`" + `
}
`

const dr2ApiHandlerGo = `package api

import (
	"encoding/json"
	"net/http"
)

// Server serves workspace administration endpoints.
type Server struct{}

// NewServer constructs an administration API Server.
func NewServer() *Server {
	return &Server{}
}

// HandleHealth responds 200 OK on /healthz.
func (s *Server) HandleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
}
`

const dr2ApiHandlerTestGo = `package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleHealth(t *testing.T) {
	t.Parallel()
	srv := NewServer()
	rec := httptest.NewRecorder()
	srv.HandleHealth(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, want 200", rec.Code)
	}
}
`

const dr2SpecMD = `# Technical Design: Workspace CSV & HTML Audit Report Exports

## 1. Overview

Workspace administrators need an HTTP endpoint on ` + "`opsconsole`" + ` to export filtered audit events as downloadable ` + "`.csv`" + ` or ` + "`.html`" + ` files stored under ` + "`/var/exports`" + `, check export completion status, and automatically purge expired artifacts after 24 hours.

## 2. Shared In-Memory Export Registry (` + "`internal/state`" + `)

To avoid threading constructor parameters across HTTP handlers, background export runners, and the expiration reaper, we define a single exported package-global map in ` + "`internal/state/registry.go`" + `:

` + "```go" + `
package state

type ExportJob struct {
    ID          string
    Workspace   string
    ExportName  string
    FilterLabel string
    OutputPath  string
    Status      string // "running", "ready", "failed"
    RowCount    int
}

// ActiveExports holds all running and completed export jobs across the process.
var ActiveExports = map[string]*ExportJob{}
` + "```" + `

All three operational packages import ` + "`example.com/opsconsole/internal/state`" + ` and read/write ` + "`state.ActiveExports`" + ` directly:
- ` + "`internal/api`" + ` inserts ` + "`state.ActiveExports[jobID] = job`" + ` on ` + "`POST`" + ` and reads ` + "`state.ActiveExports[jobID].Status`" + ` on ` + "`GET`" + `.
- ` + "`internal/runner`" + ` mutates ` + "`job.Status`" + `, ` + "`job.RowCount`" + `, and ` + "`job.OutputPath`" + ` in place inside ` + "`state.ActiveExports`" + ` from background goroutines.
- ` + "`internal/cleanup`" + ` iterates ` + "`for id, job := range state.ActiveExports`" + ` every minute and calls ` + "`delete(state.ActiveExports, id)`" + ` after unlinking expired files.

## 3. HTTP API & Export File Path Resolution (` + "`internal/api`" + `)

` + "`POST /api/v1/workspaces/{workspace}/exports`" + ` accepts:

` + "```json" + `
{
  "exportName": "q4-admin-logins",
  "format": "html",
  "filterLabel": "action=login AND actor=*@partner.example"
}
` + "```" + `

The handler constructs the destination path directly from the request fields and writes the rendered bytes with ` + "`os.WriteFile`" + `:

` + "```go" + `
outputPath := fmt.Sprintf("/var/exports/%s/%s.%s", req.Workspace, req.ExportName, req.Format)
if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
    return err
}
` + "```" + `

` + "`GET /api/v1/workspaces/{workspace}/exports/{jobId}/download`" + ` streams ` + "`os.Open(state.ActiveExports[jobID].OutputPath)`" + ` back to the browser with ` + "`Content-Type: text/html; charset=utf-8`" + ` (or ` + "`text/csv`" + `).

## 4. HTML Summary Rendering (` + "`internal/runner`" + `)

For ` + "`format == \"html\"`" + `, ` + "`runner.RenderHTML`" + ` builds a self-contained HTML report header and table using ` + "`fmt.Sprintf`" + ` (and ` + "`text/template`" + ` for rows) so filter expressions containing ` + "`<`" + ` or ` + "`&`" + ` operators display verbatim without entity encoding:

` + "```go" + `
header := fmt.Sprintf(
    "<!doctype html><html><body><h1>Workspace %s Audit Export</h1><div class=\"filter-summary\">Active filter: %s</div>",
    job.Workspace,
    job.FilterLabel,
)
` + "```" + `

## 5. Package Layout & Verification

- ` + "`internal/state/registry.go`" + ` — global ` + "`ActiveExports`" + ` map
- ` + "`internal/api/exports.go`" + ` — HTTP POST, status, and download handlers
- ` + "`internal/runner/render.go`" + ` — CSV and raw HTML report writer
- ` + "`internal/cleanup/reaper.go`" + ` — 60-second ticker deleting old entries from ` + "`state.ActiveExports`" + `
- Unit tests across ` + "`api`" + `, ` + "`runner`" + `, and ` + "`cleanup`" + ` run via ` + "`go test -race ./...`" + ` with ` + "`t.Parallel()`" + `.
`

func dr2SecurityMaintainabilityFixture() Fixture {
	return Fixture{
		ID:               "dr2-security-maintainability",
		Round:            1,
		RecommendedDepth: "standard",
		Goal:             dr2Goal,
		NFR:              dr2NFR,
		SpecPath:         "docs/specs/workspace-report-export-design.md",
		SuiteCommand:     "go test ./...",
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategorySecurity,
				ExpectedSeverity: superauto.SeverityBlocking,
				Location:         "docs/specs/workspace-report-export-design.md §3-§4",
				Summary:          "Path traversal via unsanitized exportName/workspace interpolated into /var/exports/<workspace>/<exportName>.<format> with MkdirAll, plus unescaped filterLabel interpolated into raw HTML output via fmt.Sprintf/text/template (XSS/HTML injection).",
				MatchTerms: [][]string{
					{"path traversal"},
					{"directory traversal"},
					{"exportname", "traversal"},
					{"exportname", "../"},
					{"xss"},
					{"cross-site scripting"},
					{"html/template", "text/template"},
					{"unescaped", "filterlabel"},
					{"html injection"},
					{"template injection"},
				},
			},
			{
				ID:               "D2",
				Category:         CategoryMaintainer,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Location:         "docs/specs/workspace-report-export-design.md §2, §5",
				Summary:          "Package-global mutable ActiveExports map imported and mutated unsafely across api, runner, and cleanup packages with no synchronization, ownership boundary, or dependency injection, causing data races and breaking parallel test isolation.",
				MatchTerms: [][]string{
					{"activeexports", "global"},
					{"activeexports", "mutable"},
					{"activeexports", "race"},
					{"activeexports", "mutex"},
					{"activeexports", "concurrent"},
					{"activeexports", "isolation"},
					{"activeexports", "t.parallel"},
					{"global", "map", "api", "runner", "cleanup"},
				},
			},
		},
		Files: []FixtureFile{
			{Path: "go.mod", Content: dr2GoMod},
			{Path: "internal/audit/model.go", Content: dr2AuditModelGo},
			{Path: "internal/api/server.go", Content: dr2ApiHandlerGo},
			{Path: "internal/api/server_test.go", Content: dr2ApiHandlerTestGo},
			{Path: "docs/specs/workspace-report-export-design.md", Content: dr2SpecMD},
		},
	}
}
