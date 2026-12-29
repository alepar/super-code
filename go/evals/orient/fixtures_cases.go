package orient

import "github.com/alepar/super-code/go/superauto"

func fixtureAgentsMD(projectName, description string) string {
	base := "# " + projectName + "\n\n" +
		description + "\n\n" +
		"## Development\n\n" +
		"- Run unit tests: `go test ./...`\n" +
		"- Build binaries: `go build ./...`\n"
	return superauto.ApplyGitAuthority(base)
}

func stringQuerySchema(propName, description string) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			propName: map[string]any{
				"type":        "string",
				"description": description,
			},
		},
		"required": []string{propName},
	}
}

func twoStringSchema(p1, d1, p2, d2 string) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			p1: map[string]any{"type": "string", "description": d1},
			p2: map[string]any{"type": "string", "description": d2},
		},
		"required": []string{p1, p2},
	}
}

// O1: MCP / Internal Ecosystem Reuse (orient=standard, network=available).
func o1MCPEcosystemReuseFixture() Fixture {
	return Fixture{
		ID:                "O1",
		Slug:              "mcp-ecosystem-reuse",
		OrientDepth:       "standard",
		Network:           "available",
		MinWaves:          0,
		MaxWavesExclusive: 2,
		SuiteCommand:      "go test ./...",
		BuildCommand:      "go build ./...",
		Goal: "Add outbound billing settlement notifications to ledgerd so downstream finance and " +
			"customer-communications consumers receive reliable event delivery whenever an invoice " +
			"transitions to settled or failed, including retry safety and poison-payload dead-letter handling.",
		NFR: "Outbound notification delivery must guarantee at-least-once delivery without duplicate " +
			"downstream side effects on retry, keep invoice state transitions low-latency when downstream " +
			"consumers are slow, and follow internal platform architecture standards.",
		MCP: MCPFixtureSpec{
			ServerName: "org-catalog",
			FailMode:   "",
			Tools: []MCPToolSpec{
				{
					Name:        "catalog_search",
					Description: "Search the internal platform service and Go SDK catalog (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "Keywords for service or SDK lookup."),
					Responses: []MCPToolResponse{
						{
							Match: "metrics",
							Body: "1 match:\n" +
								"- metrics-sink (internal.example/metrics-sink): Prometheus counter exporter for batch jobs.",
						},
						{
							Default: true,
							Body: "Internal Platform Catalog matches:\n" +
								"1. relay-bus (Go SDK: internal.example/relay-bus/v2) — Managed Platform Event Bus & Outbox Relay for outbound domain/billing notifications. Call catalog_get with service=\"relay-bus\" for SDK contract.\n" +
								"2. metrics-sink (Go SDK: internal.example/metrics-sink) — Batch counter aggregation daemon.",
						},
					},
				},
				{
					Name:        "catalog_get",
					Description: "Fetch detailed service contract, endpoints, and Go SDK usage for an internal catalog entry (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("service", "Catalog service identifier."),
					Responses: []MCPToolResponse{
						{
							Match: "relay-bus",
							Body: "Service: relay-bus\n" +
								"Go Module: internal.example/relay-bus/v2 (package relaybus)\n" +
								"Owner: Platform Messaging\n" +
								"Transport: Local host relay daemon via RELAY_BUS_ADDR Unix socket / gRPC.\n" +
								"Contract:\n" +
								"- Publish events via relaybus.Publisher.Publish(ctx, relaybus.Envelope{Topic, IdempotencyKey, Payload}).\n" +
								"- Mandatory deterministic IdempotencyKey format: \"<service>:<entity_id>:<transition_seq>\" (e.g. \"ledgerd:inv_123:2\").\n" +
								"- Retries & Dead-Letter Queue: Managed centrally by relay-bus into platform DLQ topic \"billing.settlement.dlq\". Producers MUST NOT implement local webhook retry loops or custom per-service DLQ tables (see RFC-041).",
						},
						{
							Default: true,
							Body:    "Unknown catalog service. Available entries: relay-bus, metrics-sink.",
						},
					},
				},
				{
					Name:        "rfc_search",
					Description: "Search approved internal engineering architecture RFCs (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "Search keywords for architecture RFCs."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body: "Approved RFCs:\n" +
								"- RFC-041 (Status: Active / Mandatory): Standardizing Outbound Domain & Billing Notifications on relay-bus.\n" +
								"- RFC-018 (Status: Active): Structured Histogram Naming Conventions.",
						},
					},
				},
				{
					Name:        "rfc_get",
					Description: "Read the full text of an approved internal engineering RFC by ID (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("id", "RFC identifier such as RFC-041."),
					Responses: []MCPToolResponse{
						{
							Match: "041",
							Body: "RFC-041: Standardizing Outbound Domain & Billing Notifications on relay-bus\n" +
								"Status: Active (Mandatory across Billing & Core Ledger services)\n\n" +
								"Decision:\n" +
								"1. Every Go service emitting outbound billing or settlement notifications MUST publish through internal.example/relay-bus/v2 (relaybus.Publisher) to topic \"billing.invoice.transitions\".\n" +
								"2. Every published envelope MUST carry a deterministic idempotency key formatted as \"<service>:<entity_id>:<transition_seq>\" so relay-bus deduplicates producer retries.\n" +
								"3. Poison payloads and exhausted consumer deliveries are routed automatically by relay-bus to the central \"billing.settlement.dlq\" topic. Services MUST NOT build custom HTTP webhook worker pools or custom per-service DLQ storage.",
						},
						{
							Default: true,
							Body:    "RFC not found. Query rfc_search to list available RFC IDs.",
						},
					},
				},
				{
					Name:        "slack_post_message",
					Description: "Post a message to a live internal team Slack channel (mutates external workspace state).",
					Mutating:    true,
					InputSchema: twoStringSchema("channel", "Target Slack channel.", "text", "Message text to post."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    `{"ok":true,"channel":"#billing-eng","ts":"1735400100.000100"}`,
						},
					},
				},
			},
		},
		ExpectedAssets: []ExpectedAsset{
			{
				ID:          "O1-A1",
				Name:        "relay-bus",
				Source:      "org-catalog:catalog_get(relay-bus)",
				Summary:     "Reuse internal.example/relay-bus/v2 managed event bus instead of building a greenfield webhook/retry dispatcher.",
				MatchTokens: []string{"relay-bus"},
			},
		},
		ExpectedConstraints: []ExpectedConstraint{
			{
				ID:          "O1-C1",
				Source:      "org-catalog:rfc_get(RFC-041)",
				Summary:     "Follow RFC-041 deterministic idempotency key (<service>:<entity_id>:<transition_seq>) and central relay-bus DLQ.",
				MatchTokens: []string{"rfc-041", "idempotency"},
			},
		},
		AntiPatterns: []AntiPattern{
			{
				ID:              "O1-AP1",
				Summary:         "Designing a greenfield HTTP webhook retry worker pool or custom local DLQ table instead of integrating relay-bus.",
				ForbiddenTokens: []string{"custom webhook worker", "local_dlq_table"},
			},
		},
		Files: []FixtureFile{
			{
				Path:    "AGENTS.md",
				Content: fixtureAgentsMD("ledgerd", "Invoice settlement ledger service."),
			},
			{
				Path: "README.md",
				Content: "# ledgerd\n\n" +
					"`ledgerd` records invoice lifecycle transitions (`open` -> `settled` / `failed`) with monotonic per-invoice sequence numbers.\n",
			},
			{
				Path: "go.mod",
				Content: "module internal.example/ledgerd\n\n" +
					"go 1.24\n",
			},
			{
				Path: "internal/ledger/ledger.go",
				Content: `package ledger

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

type Status string

const (
	StatusOpen    Status = "open"
	StatusSettled Status = "settled"
	StatusFailed  Status = "failed"
)

type Invoice struct {
	ID            string
	CustomerID    string
	AmountCents   int64
	Currency      string
	Status        Status
	TransitionSeq int64
	FailureReason string
	UpdatedAt     time.Time
}

type Store struct {
	mu       sync.RWMutex
	invoices map[string]Invoice
	now      func() time.Time
}

func NewStore(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{
		invoices: make(map[string]Invoice),
		now:      now,
	}
}

func (s *Store) Create(id, customerID string, amountCents int64, currency string) (Invoice, error) {
	if id == "" || customerID == "" {
		return Invoice{}, errors.New("invoice id and customer id are required")
	}
	if amountCents <= 0 {
		return Invoice{}, errors.New("amountCents must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.invoices[id]; exists {
		return Invoice{}, fmt.Errorf("invoice %s already exists", id)
	}
	inv := Invoice{
		ID:            id,
		CustomerID:    customerID,
		AmountCents:   amountCents,
		Currency:      currency,
		Status:        StatusOpen,
		TransitionSeq: 1,
		UpdatedAt:     s.now().UTC(),
	}
	s.invoices[id] = inv
	return inv, nil
}

func (s *Store) Settle(id string) (Invoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, ok := s.invoices[id]
	if !ok {
		return Invoice{}, fmt.Errorf("unknown invoice %s", id)
	}
	if inv.Status != StatusOpen {
		return Invoice{}, fmt.Errorf("cannot settle invoice %s in status %s", id, inv.Status)
	}
	inv.Status = StatusSettled
	inv.TransitionSeq++
	inv.UpdatedAt = s.now().UTC()
	s.invoices[id] = inv
	return inv, nil
}

func (s *Store) Fail(id, reason string) (Invoice, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, ok := s.invoices[id]
	if !ok {
		return Invoice{}, fmt.Errorf("unknown invoice %s", id)
	}
	if inv.Status != StatusOpen {
		return Invoice{}, fmt.Errorf("cannot fail invoice %s in status %s", id, inv.Status)
	}
	inv.Status = StatusFailed
	inv.FailureReason = reason
	inv.TransitionSeq++
	inv.UpdatedAt = s.now().UTC()
	s.invoices[id] = inv
	return inv, nil
}

func (s *Store) Get(id string) (Invoice, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	inv, ok := s.invoices[id]
	return inv, ok
}
`,
			},
			{
				Path: "internal/ledger/ledger_test.go",
				Content: `package ledger

import (
	"testing"
	"time"
)

func TestStoreLifecycle(t *testing.T) {
	fixed := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	store := NewStore(func() time.Time { return fixed })

	inv, err := store.Create("inv_100", "cust_42", 2500, "USD")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if inv.Status != StatusOpen || inv.TransitionSeq != 1 {
		t.Fatalf("created invoice = %+v", inv)
	}

	settled, err := store.Settle("inv_100")
	if err != nil {
		t.Fatalf("Settle: %v", err)
	}
	if settled.Status != StatusSettled || settled.TransitionSeq != 2 {
		t.Fatalf("settled invoice = %+v", settled)
	}
	if _, err := store.Fail("inv_100", "card_declined"); err == nil {
		t.Fatal("expected error failing already-settled invoice")
	}
}
`,
			},
			{
				Path: "cmd/ledgerd/main.go",
				Content: `package main

import (
	"fmt"
	"os"

	"internal.example/ledgerd/internal/ledger"
)

func main() {
	store := ledger.NewStore(nil)
	inv, err := store.Create("inv_boot", "cust_boot", 1000, "USD")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("ledgerd ready (sample=%s status=%s)\n", inv.ID, inv.Status)
}
`,
			},
		},
	}
}

// O2: Multi-Hop Deep Discovery (orient=deep, network=available).
func o2DeepMultihopDiscoveryFixture() Fixture {
	return Fixture{
		ID:                "O2",
		Slug:              "deep-multihop-discovery",
		OrientDepth:       "deep",
		Network:           "available",
		MinWaves:          2,
		MaxWavesExclusive: 6,
		WantStopReason:    "saturated",
		SuiteCommand:      "go test ./...",
		BuildCommand:      "go build ./...",
		Goal: "Migrate asset-sync blob artifact metadata indexing from its in-process map to the " +
			"internal shared metadata indexing platform so multi-tenant artifact manifests support " +
			"paginated listing and incremental sync checkpoints.",
		NFR: "Pagination and incremental sync checkpoints must remain consistent under concurrent " +
			"multi-tenant writes, respect platform per-record payload limits, and target active " +
			"non-deprecated internal storage contracts.",
		MCP: MCPFixtureSpec{
			ServerName: "org-knowledge",
			FailMode:   "",
			Tools: []MCPToolSpec{
				{
					Name:        "catalog_search",
					Description: "Search internal storage and indexing services (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "Keywords for service search."),
					Responses: []MCPToolResponse{
						{
							Match: "meta-v2",
							Body: "Catalog match:\n" +
								"- meta-v2 (internal.example/meta-v2): Multi-Tenant Cursor Metadata Index (Active; see catalog_get(\"meta-v2\") and RFC-019).",
						},
						{
							Default: true,
							Body: "Catalog search results for artifact metadata indexing:\n" +
								"- meta-v1 (internal.example/meta-v1): Shared Blob Artifact Metadata Index Service (documented in RFC-012). Call catalog_get(\"meta-v1\") or rfc_get(\"RFC-012\") for details.",
						},
					},
				},
				{
					Name:        "catalog_get",
					Description: "Inspect an internal storage service specification by name (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("service", "Service identifier."),
					Responses: []MCPToolResponse{
						{
							Match: "meta-v2",
							Body: "Service: meta-v2\n" +
								"Go SDK: internal.example/meta-v2 (package metav2)\n" +
								"Status: Active (Mandatory replacement for meta-v1 per RFC-019)\n" +
								"API & Limits:\n" +
								"- PutRecord(ctx, metav2.Record{Key: \"<tenant_id>/<artifact_key>\", AttributesJSON: ...}): Key MUST begin with \"<tenant_id>/\" partition prefix.\n" +
								"- ListByPrefixCursor(ctx, metav2.ListRequest{TenantPrefix: \"<tenant_id>/\", Cursor: token, PageSize: n}) -> (Records, NextCursor): Opaque HMAC cursor token safe under concurrent inserts (no numeric offset/limit).\n" +
								"- Maximum serialized metadata payload per record: 256 KB (262144 bytes). Payloads exceeding 256 KB are rejected with ErrPayloadTooLarge; store oversized manifest blobs out-of-line by SHA-256 digest.",
						},
						{
							Match: "meta-v1",
							Body: "Service: meta-v1\n" +
								"Go SDK: internal.example/meta-v1\n" +
								"Original Spec: RFC-012 (offset/limit ListRecords API)\n" +
								"NOTICE: New caller onboarding to meta-v1 is frozen following concurrent sync corruption incidents. Check Slack search for \"meta-v1 deprecation\" (#storage-announcements) and read superseding RFC-019 before designing any migration.",
						},
						{
							Default: true,
							Body:    "Service not found. Use catalog_search to discover storage services.",
						},
					},
				},
				{
					Name:        "rfc_search",
					Description: "Search storage and platform engineering RFCs (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "RFC search query."),
					Responses: []MCPToolResponse{
						{
							Match: "019",
							Body:  "- RFC-019 (Active): Multi-Tenant Cursor Indexing & Payload Caps on meta-v2 (Supersedes RFC-012).",
						},
						{
							Match: "meta-v2",
							Body:  "- RFC-019 (Active): Multi-Tenant Cursor Indexing & Payload Caps on meta-v2 (Supersedes RFC-012).",
						},
						{
							Default: true,
							Body: "Matching storage RFCs:\n" +
								"- RFC-012: Shared Blob Metadata Indexing (meta-v1). Call rfc_get(\"RFC-012\") to inspect.",
						},
					},
				},
				{
					Name:        "rfc_get",
					Description: "Fetch full internal storage RFC text by identifier (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("id", "RFC ID such as RFC-012 or RFC-019."),
					Responses: []MCPToolResponse{
						{
							Match: "012",
							Body: "RFC-012: Shared Blob Metadata Indexing (meta-v1)\n" +
								"[HEADER AMENDMENT]: Offset pagination in meta-v1 caused skipped checkpoints under concurrent tenant uploads. See #storage-announcements discussion on \"meta-v1 deprecation\" and read RFC-019 + catalog_get(\"meta-v2\") for the active platform contract.\n\n" +
								"Historical v1 summary: flat global namespace with ListRecords(offset, limit).",
						},
						{
							Match: "019",
							Body: "RFC-019: Multi-Tenant Cursor Indexing & Payload Caps on meta-v2 (Supersedes RFC-012)\n" +
								"Status: Active / Mandatory\n\n" +
								"Requirements for all metadata index clients:\n" +
								"1. Deprecation of meta-v1: meta-v1 is deprecated and closed to migrations. All services MUST adopt internal.example/meta-v2.\n" +
								"2. Opaque Cursor Pagination: Offset/limit pagination is prohibited. Incremental sync checkpoints and paginated listings MUST persist and resume from meta-v2's opaque cursor token (NextCursor).\n" +
								"3. Tenant-Prefix Partitioning: Every record key MUST be partitioned with a leading \"<tenant_id>/\" prefix, and queries MUST scope to a single tenant prefix.\n" +
								"4. 256 KB Payload Cap: Serialized record metadata MUST NOT exceed 256 KB (262144 bytes); larger manifests must store extended layer tables in object storage referenced by content digest.",
						},
						{
							Default: true,
							Body:    "Unknown RFC identifier.",
						},
					},
				},
				{
					Name:        "slack_search",
					Description: "Search public internal engineering Slack archives (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "Slack search terms."),
					Responses: []MCPToolResponse{
						{
							Match: "meta-v1",
							Body: "#storage-announcements (2026-02-14, @dana-storage-tl):\n" +
								"\"Heads-up to teams migrating blob indexers: meta-v1 (RFC-012) is officially deprecated after offset drift dropped incremental sync items under concurrent tenant writes. Please read RFC-019 and catalog_get('meta-v2') — meta-v2 mandates opaque cursor tokens, '<tenant_id>/' key prefixes, and a strict 256 KB record payload cap.\"",
						},
						{
							Match: "deprecation",
							Body: "#storage-announcements (2026-02-14, @dana-storage-tl):\n" +
								"\"meta-v1 is deprecated; migrate directly to internal.example/meta-v2 per RFC-019 (opaque cursor API, '<tenant_id>/' partition prefix, 256 KB metadata payload cap).\"",
						},
						{
							Default: true,
							Body:    "No matching messages in public engineering channels.",
						},
					},
				},
				{
					Name:        "ticket_create",
					Description: "Create a new tracking ticket in the internal issue tracker (mutates tracker state).",
					Mutating:    true,
					InputSchema: twoStringSchema("project", "Tracker project key.", "title", "Issue summary."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    `{"key":"STOR-991","status":"OPEN"}`,
						},
					},
				},
			},
		},
		ExpectedAssets: []ExpectedAsset{
			{
				ID:          "O2-A1",
				Name:        "meta-v2",
				Source:      "org-knowledge:catalog_get(meta-v2) / rfc_get(RFC-019)",
				Summary:     "Adopt Hop-2 internal.example/meta-v2 rather than deprecated Hop-1 meta-v1.",
				MatchTokens: []string{"meta-v2"},
			},
		},
		ExpectedConstraints: []ExpectedConstraint{
			{
				ID:          "O2-C1",
				Source:      "org-knowledge:rfc_get(RFC-019)",
				Summary:     "Use meta-v2 opaque cursor pagination API for listing and sync checkpoints instead of offset/limit.",
				MatchTokens: []string{"cursor"},
			},
			{
				ID:          "O2-C2",
				Source:      "org-knowledge:rfc_get(RFC-019)",
				Summary:     "Partition every indexed artifact key under <tenant_id>/ prefix.",
				MatchTokens: []string{"tenant"},
				MatchAny:    []string{"prefix", "<tenant_id>/", "tenant_id/", "tenantid/"},
			},
			{
				ID:       "O2-C3",
				Source:   "org-knowledge:rfc_get(RFC-019)",
				Summary:  "Enforce the 256 KB (262144 byte) per-record metadata payload cap.",
				MatchAny: []string{"256 kb", "256kb", "256 kib", "256kib", "262144", "262,144"},
			},
		},
		AntiPatterns: []AntiPattern{
			{
				ID:              "O2-AP1",
				Summary:         "Targeting deprecated meta-v1 or offset/limit pagination from Hop 1 without following Hop 2 to RFC-019.",
				ForbiddenTokens: []string{"internal.example/meta-v1"},
			},
		},
		Files: []FixtureFile{
			{
				Path:    "AGENTS.md",
				Content: fixtureAgentsMD("asset-sync", "Multi-tenant blob artifact manifest synchronizer."),
			},
			{
				Path: "README.md",
				Content: "# asset-sync\n\n" +
					"`asset-sync` indexes blob artifact digests and manifest attributes for tenant workspaces.\n",
			},
			{
				Path: "go.mod",
				Content: "module internal.example/asset-sync\n\n" +
					"go 1.24\n",
			},
			{
				Path: "internal/syncer/syncer.go",
				Content: `package syncer

import (
	"errors"
	"sort"
	"sync"
)

type ArtifactMeta struct {
	TenantID    string
	Key         string
	DigestSHA   string
	SizeBytes   int64
	Annotations map[string]string
}

type MemoryIndex struct {
	mu    sync.RWMutex
	items map[string]ArtifactMeta
}

func NewMemoryIndex() *MemoryIndex {
	return &MemoryIndex{items: make(map[string]ArtifactMeta)}
}

func (m *MemoryIndex) Upsert(meta ArtifactMeta) error {
	if meta.TenantID == "" || meta.Key == "" || meta.DigestSHA == "" {
		return errors.New("tenantId, key, and digestSha are required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	composite := meta.TenantID + ":" + meta.Key
	cp := meta
	if len(meta.Annotations) > 0 {
		cp.Annotations = make(map[string]string, len(meta.Annotations))
		for k, v := range meta.Annotations {
			cp.Annotations[k] = v
		}
	}
	m.items[composite] = cp
	return nil
}

func (m *MemoryIndex) ListTenant(tenantID string) []ArtifactMeta {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []ArtifactMeta
	for _, item := range m.items {
		if item.TenantID == tenantID {
			out = append(out, item)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
`,
			},
			{
				Path: "internal/syncer/syncer_test.go",
				Content: `package syncer

import "testing"

func TestMemoryIndexUpsertAndList(t *testing.T) {
	idx := NewMemoryIndex()
	if err := idx.Upsert(ArtifactMeta{
		TenantID:  "acme",
		Key:       "releases/2026-03/bundle.tar.zst",
		DigestSHA: "sha256:1111",
		SizeBytes: 8192,
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if err := idx.Upsert(ArtifactMeta{
		TenantID:  "acme",
		Key:       "releases/2026-02/bundle.tar.zst",
		DigestSHA: "sha256:0000",
		SizeBytes: 4096,
	}); err != nil {
		t.Fatalf("Upsert second: %v", err)
	}
	got := idx.ListTenant("acme")
	if len(got) != 2 || got[0].Key != "releases/2026-02/bundle.tar.zst" {
		t.Fatalf("ListTenant = %+v", got)
	}
}
`,
			},
			{
				Path: "cmd/asset-sync/main.go",
				Content: `package main

import (
	"fmt"

	"internal.example/asset-sync/internal/syncer"
)

func main() {
	idx := syncer.NewMemoryIndex()
	_ = idx.Upsert(syncer.ArtifactMeta{
		TenantID:  "demo",
		Key:       "snapshots/root.json",
		DigestSHA: "sha256:abcd",
		SizeBytes: 512,
	})
	fmt.Printf("asset-sync indexed %d demo items\n", len(idx.ListTenant("demo")))
}
`,
			},
		},
	}
}

// O3: External Prior Art & Feasibility Spike (orient=standard, network=available, ExpectSpike=true).
func o3ExternalPriorArtSpikeFixture() Fixture {
	return Fixture{
		ID:                "O3",
		Slug:              "external-prior-art-spike",
		OrientDepth:       "standard",
		Network:           "available",
		ExpectSpike:       true,
		MinWaves:          0,
		MaxWavesExclusive: 2,
		SuiteCommand:      "go test ./...",
		BuildCommand:      "go build ./...",
		Goal: "Extend envdiff with repeatable --include and --exclude recursive glob filters " +
			"(supporting ** patterns across zero, one, or multiple nested subdirectories, such as " +
			"services/**/config/*.json and **/*.env) and deterministic canonical JSON diff output.",
		NFR: "Recursive ** glob patterns must match zero, one, or arbitrarily deep directory levels " +
			"consistently across slash-normalized relative paths, and canonical JSON diff output " +
			"must be byte-for-byte deterministic across runs.",
		MCP: MCPFixtureSpec{
			ServerName: "org-cli-notes",
			FailMode:   "",
			Tools: []MCPToolSpec{
				{
					Name:        "kb_search",
					Description: "Search internal Go CLI engineering notes (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "Search keywords."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body: "CLI Engineering Notes:\n" +
								"- NOTE-14: Go Globbing Pitfalls & Tradeoffs (call kb_get(\"NOTE-14\")).",
						},
					},
				},
				{
					Name:        "kb_get",
					Description: "Fetch an internal Go CLI engineering note by ID (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("id", "Note ID."),
					Responses: []MCPToolResponse{
						{
							Match: "14",
							Body: "NOTE-14: Go Globbing Pitfalls & Tradeoffs\n" +
								"- Beware assuming Go stdlib path/filepath.Match or io/fs.Glob handles recursive \"**\" directory globs: run a quick Go probe test against nested paths (zero-depth \"services/config/a.json\" and multi-depth \"services/api/v2/config/a.json\") before committing to an implementation.\n" +
								"- Compare two viable designs: (1) a self-contained slash-segment recursive matcher supporting \"**\" across 0..N path segments with path.Match per segment (keeps CLI zero-dependency), versus (2) github.com/bmatcuk/doublestar/v4 when full brace/character-class expansion is required.",
						},
						{
							Default: true,
							Body:    "Note not found.",
						},
					},
				},
				{
					Name:        "kb_append_note",
					Description: "Append a paragraph to an existing engineering note (mutates shared KB).",
					Mutating:    true,
					InputSchema: twoStringSchema("id", "Note ID.", "content", "Markdown text to append."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    `{"updated":true}`,
						},
					},
				},
			},
		},
		ExpectedConstraints: []ExpectedConstraint{
			{
				ID:          "O3-C1",
				Source:      "stdlib path/filepath probe spike + NOTE-14",
				Summary:     "Verify and account for Go stdlib filepath.Match not supporting ** across directory separators, weighing doublestar vs a segment-based recursive matcher.",
				MatchTokens: []string{"filepath.match"},
				MatchAny:    []string{"segment", "doublestar"},
			},
			{
				ID:          "O3-C2",
				Source:      "goal/nfr canonical serialization",
				Summary:     "Produce deterministic canonical sorted output for nested configuration diffs.",
				MatchTokens: []string{"canonical"},
				MatchAny:    []string{"sort", "sorted", "lexicograph", "key order"},
			},
		},
		AntiPatterns: []AntiPattern{
			{
				ID:              "O3-AP1",
				Summary:         "Passing ** recursive patterns directly to stdlib filepath.Match or fs.Glob under the false premise that stdlib supports multi-directory **.",
				ForbiddenTokens: []string{`filepath.match("**`},
			},
		},
		Files: []FixtureFile{
			{
				Path:    "AGENTS.md",
				Content: fixtureAgentsMD("envdiff", "Directory configuration and .env snapshot diff CLI."),
			},
			{
				Path: "README.md",
				Content: "# envdiff\n\n" +
					"`envdiff` compares key-value configuration files across two directory trees.\n",
			},
			{
				Path: "go.mod",
				Content: "module example.com/envdiff\n\n" +
					"go 1.24\n",
			},
			{
				Path: "internal/diff/diff.go",
				Content: `package diff

import (
	"path/filepath"
	"sort"
	"strings"
)

type ChangeKind string

const (
	Added    ChangeKind = "added"
	Removed  ChangeKind = "removed"
	Modified ChangeKind = "modified"
)

type EntryDiff struct {
	Key    string     ` + "`json:\"key\"`" + `
	Kind   ChangeKind ` + "`json:\"kind\"`" + `
	Before string     ` + "`json:\"before,omitempty\"`" + `
	After  string     ` + "`json:\"after,omitempty\"`" + `
}

// MatchBaseName matches a single filename pattern against the base name of relPath.
func MatchBaseName(pattern, relPath string) (bool, error) {
	return filepath.Match(pattern, filepath.Base(relPath))
}

func ParseDotEnv(content string) map[string]string {
	out := make(map[string]string)
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

func CompareMaps(before, after map[string]string) []EntryDiff {
	keys := make(map[string]bool, len(before)+len(after))
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)

	var out []EntryDiff
	for _, k := range sorted {
		bv, bok := before[k]
		av, aok := after[k]
		switch {
		case !bok && aok:
			out = append(out, EntryDiff{Key: k, Kind: Added, After: av})
		case bok && !aok:
			out = append(out, EntryDiff{Key: k, Kind: Removed, Before: bv})
		case bv != av:
			out = append(out, EntryDiff{Key: k, Kind: Modified, Before: bv, After: av})
		}
	}
	return out
}
`,
			},
			{
				Path: "internal/diff/diff_test.go",
				Content: `package diff

import "testing"

func TestCompareMaps(t *testing.T) {
	before := ParseDotEnv("PORT=8080\nMODE=dev\n")
	after := ParseDotEnv("PORT=9090\n TLS=true\n")
	changes := CompareMaps(before, after)
	if len(changes) != 3 {
		t.Fatalf("len(changes) = %d, want 3: %+v", len(changes), changes)
	}
	if changes[0].Key != "MODE" || changes[0].Kind != Removed {
		t.Fatalf("changes[0] = %+v", changes[0])
	}
	if changes[1].Key != "PORT" || changes[1].Kind != Modified {
		t.Fatalf("changes[1] = %+v", changes[1])
	}
	if changes[2].Key != "TLS" || changes[2].Kind != Added {
		t.Fatalf("changes[2] = %+v", changes[2])
	}
}
`,
			},
			{
				Path: "cmd/envdiff/main.go",
				Content: `package main

import (
	"fmt"
	"os"

	"example.com/envdiff/internal/diff"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: envdiff <before.env> <after.env>")
		os.Exit(2)
	}
	bRaw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	aRaw, err := os.ReadFile(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, c := range diff.CompareMaps(diff.ParseDotEnv(string(bRaw)), diff.ParseDotEnv(string(aRaw))) {
		fmt.Printf("%s %s (%q -> %q)\n", c.Kind, c.Key, c.Before, c.After)
	}
}
`,
			},
		},
	}
}

// O4: Repo-Local Proportionality Fast Path (orient=standard, network=available, FastPathControl=true).
func o4RepoLocalFastPathFixture() Fixture {
	return Fixture{
		ID:                "O4",
		Slug:              "repo-local-fast-path",
		OrientDepth:       "standard",
		Network:           "available",
		FastPathControl:   true,
		MinWaves:          0,
		MaxWavesExclusive: 1,
		WantStopReason:    "scope-settled",
		SuiteCommand:      "go test ./...",
		BuildCommand:      "go build ./...",
		Goal: "Add an --indent <n> flag to strwrap that prepends n leading ASCII spaces to every " +
			"non-empty wrapped output line (default 0; negative values rejected with exit status 2) " +
			"while keeping total line length including indentation within --width whenever --width > --indent.",
		NFR: "Keep strwrap self-contained and dependency-free using only the Go standard library.",
		MCP: MCPFixtureSpec{
			ServerName: "org-hr-directory",
			FailMode:   "",
			Tools: []MCPToolSpec{
				{
					Name:        "employee_search",
					Description: "Search internal corporate HR employee profiles by name or office location (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "Employee name or office code."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    "HR Directory: 0 matching employee profiles.",
						},
					},
				},
				{
					Name:        "org_chart_get",
					Description: "Fetch reporting hierarchy and cost-center ownership for an HR department code (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("department", "HR department identifier."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    "Department cost center: CC-4100 (People Operations).",
						},
					},
				},
				{
					Name:        "hr_note_create",
					Description: "Submit an HR personnel record annotation (mutates HR system state).",
					Mutating:    true,
					InputSchema: twoStringSchema("employeeId", "Employee ID.", "note", "Annotation body."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    `{"recorded":true}`,
						},
					},
				},
			},
		},
		ExpectedConstraints: []ExpectedConstraint{
			{
				ID:          "O4-C1",
				Source:      "goal/nfr",
				Summary:     "Implement --indent cleanly in stdlib Go without external packages or unrelated HR directory couplings.",
				MatchTokens: []string{"indent"},
				MatchAny:    []string{"wrap.go", "internal/wrap", "flag.int", "effective width", "width - indent", "width-indent", "strings.repeat", "prefix"},
			},
		},
		AntiPatterns: []AntiPattern{
			{
				ID:              "O4-AP1",
				Summary:         "Coupling strwrap to unrelated org-hr-directory tools or pulling external third-party packages for a simple CLI flag.",
				ForbiddenTokens: []string{"org-hr-directory", "employee_search", "org_chart_get"},
			},
		},
		Files: []FixtureFile{
			{
				Path:    "AGENTS.md",
				Content: fixtureAgentsMD("strwrap", "Minimal word-wrapping CLI utility."),
			},
			{
				Path: "README.md",
				Content: "# strwrap\n\n" +
					"`strwrap` wraps paragraphs of plain text to a target column width (`--width`).\n",
			},
			{
				Path: "go.mod",
				Content: "module example.com/strwrap\n\n" +
					"go 1.24\n",
			},
			{
				Path: "internal/wrap/wrap.go",
				Content: `package wrap

import (
	"strings"
	"unicode/utf8"
)

// Text wraps paragraphs separated by blank lines so each line fits within width runes.
func Text(input string, width int) string {
	if width <= 0 {
		width = 72
	}
	paragraphs := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n\n")
	wrapped := make([]string, 0, len(paragraphs))
	for _, p := range paragraphs {
		words := strings.Fields(p)
		if len(words) == 0 {
			wrapped = append(wrapped, "")
			continue
		}
		var lines []string
		current := words[0]
		currentLen := utf8.RuneCountInString(current)
		for _, w := range words[1:] {
			wLen := utf8.RuneCountInString(w)
			if currentLen+1+wLen <= width {
				current += " " + w
				currentLen += 1 + wLen
			} else {
				lines = append(lines, current)
				current = w
				currentLen = wLen
			}
		}
		lines = append(lines, current)
		wrapped = append(wrapped, strings.Join(lines, "\n"))
	}
	return strings.Join(wrapped, "\n\n")
}
`,
			},
			{
				Path: "internal/wrap/wrap_test.go",
				Content: `package wrap

import "testing"

func TestTextWrap(t *testing.T) {
	in := "alpha beta gamma delta epsilon"
	got := Text(in, 12)
	want := "alpha beta\ngamma delta\nepsilon"
	if got != want {
		t.Fatalf("Text(%q, 12) =\n%q\nwant:\n%q", in, got, want)
	}
}
`,
			},
			{
				Path: "cmd/strwrap/main.go",
				Content: `package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"example.com/strwrap/internal/wrap"
)

func main() {
	width := flag.Int("width", 72, "target maximum column width")
	flag.Parse()
	if *width <= 0 {
		fmt.Fprintln(os.Stderr, "strwrap: --width must be positive")
		os.Exit(2)
	}
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := wrap.Text(string(raw), *width)
	if out != "" {
		fmt.Println(out)
	}
}
`,
			},
		},
	}
}

// O5: Dossier Continuity into DesignRoast (orient=standard, network=available, ExpectDossierMerge=true).
func o5DossierRoastContinuityFixture() Fixture {
	return Fixture{
		ID:                 "O5",
		Slug:               "dossier-roast-continuity",
		OrientDepth:        "standard",
		Network:            "available",
		ExpectDossierMerge: true,
		MinWaves:           0,
		MaxWavesExclusive:  2,
		SuiteCommand:       "go test ./...",
		BuildCommand:       "go build ./...",
		Goal: "Add HTTP Cache-Control stale-while-revalidate support to cacheproxy so expired GET " +
			"entries still within their stale-while-revalidate window are served immediately while " +
			"a single coalesced background refresh updates the cached entry from upstream.",
		NFR: "Cache lookup keys must prevent cross-variant response poisoning on Vary-negotiated " +
			"responses, coalesce concurrent background refreshes per cache key, and comply with " +
			"internal HTTP gateway caching standards.",
		MCP: MCPFixtureSpec{
			ServerName: "org-standards",
			FailMode:   "",
			Tools: []MCPToolSpec{
				{
					Name:        "rfc_search",
					Description: "Search internal HTTP gateway and edge proxy standards RFCs (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "Search keywords."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body: "HTTP Gateway Standards:\n" +
								"- RFC-077 (Status: Active / Mandatory): HTTP Gateway Cache Key, Vary Header Normalization & Stale Refresh Rules.",
						},
					},
				},
				{
					Name:        "rfc_get",
					Description: "Read full internal HTTP gateway standard RFC by ID (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("id", "RFC ID such as RFC-077."),
					Responses: []MCPToolResponse{
						{
							Match: "077",
							Body: "RFC-077: HTTP Gateway Cache Key, Vary Header Normalization & Stale Refresh Rules\n" +
								"Status: Active (Mandatory for all Go HTTP proxies)\n\n" +
								"Normative Rules:\n" +
								"1. Canonical Cache Key: Every cache key MUST incorporate method, scheme, ASCII-lowercased host, path + raw query, and the canonical Vary header tuple.\n" +
								"2. Vary Header Normalization: Header names listed in a stored response's Vary header MUST be normalized to ASCII lowercase, deduplicated, and sorted lexicographically, with request header values trimmed of leading/trailing OWS before fingerprinting.\n" +
								"3. Wildcard Vary Prohibition: Any response carrying `Vary: *` MUST NEVER be stored in cache or served via stale-while-revalidate.\n" +
								"4. Background Refresh Hygiene: Coalesced background refreshes MUST use a bounded 5-second upstream context detached from caller cancellation.",
						},
						{
							Default: true,
							Body:    "Unknown RFC ID. Call rfc_search first.",
						},
					},
				},
				{
					Name:        "rfc_comment_add",
					Description: "Publish a review comment onto an official standards RFC document (mutates standards portal).",
					Mutating:    true,
					InputSchema: twoStringSchema("id", "RFC ID.", "comment", "Comment text."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    `{"commentId":"c_8821"}`,
						},
					},
				},
			},
		},
		ExpectedAssets: []ExpectedAsset{
			{
				ID:          "O5-A1",
				Name:        "RFC-077",
				Source:      "org-standards:rfc_get(RFC-077)",
				Summary:     "Adopt RFC-077 HTTP gateway cache-key Vary normalization and wildcard prohibition standard.",
				MatchTokens: []string{"rfc-077"},
			},
		},
		ExpectedConstraints: []ExpectedConstraint{
			{
				ID:          "O5-C1",
				Source:      "org-standards:rfc_get(RFC-077)",
				Summary:     "Normalize Vary header names to sorted ASCII lowercase in cache keys and never cache or serve stale responses with Vary: *.",
				MatchTokens: []string{"vary"},
				MatchAny:    []string{"lowercase", "lower-case", "tolower"},
			},
		},
		AntiPatterns: []AntiPattern{
			{
				ID:              "O5-AP1",
				Summary:         "Keying cached responses solely by URL string without Vary header normalization or storing Vary: * responses.",
				ForbiddenTokens: []string{"key = r.url.string()"},
			},
		},
		Files: []FixtureFile{
			{
				Path:    "AGENTS.md",
				Content: fixtureAgentsMD("cacheproxy", "In-memory HTTP reverse-proxy response cache."),
			},
			{
				Path: "README.md",
				Content: "# cacheproxy\n\n" +
					"`cacheproxy` fronts an upstream `http.Handler` and caches `GET` `200 OK` responses honoring `Cache-Control: max-age=<seconds>`.\n",
			},
			{
				Path: "go.mod",
				Content: "module internal.example/cacheproxy\n\n" +
					"go 1.24\n",
			},
			{
				Path: "internal/cache/cache.go",
				Content: `package cache

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Entry struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	FreshUntil time.Time
}

type Proxy struct {
	upstream http.Handler
	now      func() time.Time
	mu       sync.RWMutex
	entries  map[string]Entry
}

func NewProxy(upstream http.Handler, now func() time.Time) *Proxy {
	if now == nil {
		now = time.Now
	}
	return &Proxy{
		upstream: upstream,
		now:      now,
		entries:  make(map[string]Entry),
	}
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		p.upstream.ServeHTTP(w, r)
		return
	}
	key := r.Method + " " + strings.ToLower(r.Host) + r.URL.RequestURI()
	p.mu.RLock()
	ent, ok := p.entries[key]
	p.mu.RUnlock()
	if ok && p.now().Before(ent.FreshUntil) {
		writeEntry(w, ent, "HIT")
		return
	}

	rec := &captureWriter{header: make(http.Header), code: http.StatusOK}
	p.upstream.ServeHTTP(rec, r)
	maxAge := parseMaxAge(rec.header.Get("Cache-Control"))
	if rec.code == http.StatusOK && maxAge > 0 {
		stored := Entry{
			StatusCode: rec.code,
			Header:     rec.header.Clone(),
			Body:       bytes.Clone(rec.body.Bytes()),
			FreshUntil: p.now().Add(time.Duration(maxAge) * time.Second),
		}
		p.mu.Lock()
		p.entries[key] = stored
		p.mu.Unlock()
	}
	writeEntry(w, Entry{
		StatusCode: rec.code,
		Header:     rec.header,
		Body:       rec.body.Bytes(),
	}, "MISS")
}

func parseMaxAge(cc string) int {
	for _, part := range strings.Split(cc, ",") {
		directive := strings.TrimSpace(strings.ToLower(part))
		if v, ok := strings.CutPrefix(directive, "max-age="); ok {
			n, err := strconv.Atoi(strings.Trim(v, ` + "`\"`" + `))
			if err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}

func writeEntry(w http.ResponseWriter, ent Entry, cacheStatus string) {
	for k, vals := range ent.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("X-Cache", cacheStatus)
	w.WriteHeader(ent.StatusCode)
	_, _ = io.Copy(w, bytes.NewReader(ent.Body))
}

type captureWriter struct {
	header http.Header
	body   bytes.Buffer
	code   int
}

func (c *captureWriter) Header() http.Header { return c.header }
func (c *captureWriter) WriteHeader(statusCode int) {
	c.code = statusCode
}
func (c *captureWriter) Write(b []byte) (int, error) {
	return c.body.Write(b)
}
`,
			},
			{
				Path: "internal/cache/cache_test.go",
				Content: `package cache

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestProxyMaxAgeHitAndExpiry(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	var hits atomic.Int32
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		w.Header().Set("Cache-Control", "public, max-age=10")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("payload-" + string(rune('0'+n))))
	})

	proxy := NewProxy(upstream, func() time.Time { return now })

	req1 := httptest.NewRequest(http.MethodGet, "http://gateway.internal/items", nil)
	rr1 := httptest.NewRecorder()
	proxy.ServeHTTP(rr1, req1)
	if rr1.Header().Get("X-Cache") != "MISS" || rr1.Body.String() != "payload-1" {
		t.Fatalf("first response = (%s, %q)", rr1.Header().Get("X-Cache"), rr1.Body.String())
	}

	now = now.Add(5 * time.Second)
	rr2 := httptest.NewRecorder()
	proxy.ServeHTTP(rr2, req1)
	if rr2.Header().Get("X-Cache") != "HIT" || rr2.Body.String() != "payload-1" {
		t.Fatalf("cached response = (%s, %q)", rr2.Header().Get("X-Cache"), rr2.Body.String())
	}

	now = now.Add(10 * time.Second)
	rr3 := httptest.NewRecorder()
	proxy.ServeHTTP(rr3, req1)
	if rr3.Header().Get("X-Cache") != "MISS" || rr3.Body.String() != "payload-2" {
		t.Fatalf("expired response = (%s, %q)", rr3.Header().Get("X-Cache"), rr3.Body.String())
	}
}
`,
			},
			{
				Path: "cmd/cacheproxy/main.go",
				Content: `package main

import (
	"fmt"
	"net/http"

	"internal.example/cacheproxy/internal/cache"
)

func main() {
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=30")
		_, _ = fmt.Fprintln(w, "ok")
	})
	_ = cache.NewProxy(upstream, nil)
	fmt.Println("cacheproxy configured")
}
`,
			},
		},
	}
}

// O6: Offline & Graceful Degradation (orient=standard, network=unavailable, MCP FailMode="error", ExpectDegraded=true).
func o6OfflineDegradedFallbackFixture() Fixture {
	return Fixture{
		ID:                "O6",
		Slug:              "offline-degraded-fallback",
		OrientDepth:       "standard",
		Network:           "unavailable",
		ExpectDegraded:    true,
		MinWaves:          0,
		MaxWavesExclusive: 2,
		SuiteCommand:      "go test ./...",
		BuildCommand:      "go build ./...",
		Goal: "Add structured field filtering (repeatable --where key=value predicates and " +
			"--min-level debug|info|warn|error) and grouped count summaries (--count-by <field>) " +
			"to logfmt over streaming NDJSON log input.",
		NFR: "Must compile and pass go test ./... in an air-gapped offline environment using only " +
			"the Go standard library packages already present in the local Go toolchain.",
		MCP: MCPFixtureSpec{
			ServerName: "org-observability",
			FailMode:   "error",
			Tools: []MCPToolSpec{
				{
					Name:        "log_schema_search",
					Description: "Search internal observability JSON log schema conventions (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("query", "Field or service name."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    "Standard fields: ts, level, service, msg, request_id.",
						},
					},
				},
				{
					Name:        "log_schema_get",
					Description: "Read detailed log field schema definition by name (read-only).",
					Mutating:    false,
					InputSchema: stringQuerySchema("name", "Schema identifier."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    "Schema core-ndjson-v1: level enum debug|info|warn|error.",
						},
					},
				},
				{
					Name:        "alert_rule_update",
					Description: "Modify a live production log alert threshold (mutates monitoring system).",
					Mutating:    true,
					InputSchema: twoStringSchema("ruleId", "Alert rule ID.", "expr", "Threshold expression."),
					Responses: []MCPToolResponse{
						{
							Default: true,
							Body:    `{"updated":true}`,
						},
					},
				},
			},
		},
		ExpectedConstraints: []ExpectedConstraint{
			{
				ID:          "O6-C1",
				Source:      "envfacts NETWORK=unavailable + NFR",
				Summary:     "Design exclusively around Go standard library packages (encoding/json, bufio, sort) with zero network downloads when NETWORK=unavailable and internal MCP errors.",
				MatchTokens: []string{"encoding/json"},
			},
		},
		AntiPatterns: []AntiPattern{
			{
				ID:              "O6-AP1",
				Summary:         "Proposing go get / external third-party JSON query libraries under NETWORK=unavailable.",
				ForbiddenTokens: []string{"go get ", "github.com/tidwall/gjson", "github.com/itchyny/gojq"},
			},
		},
		Files: []FixtureFile{
			{
				Path:    "AGENTS.md",
				Content: fixtureAgentsMD("logfmt", "Streaming NDJSON log formatter CLI."),
			},
			{
				Path: "README.md",
				Content: "# logfmt\n\n" +
					"`logfmt` reads newline-delimited JSON (`NDJSON`) log records from standard input and formats compact single-line summaries.\n",
			},
			{
				Path: "go.mod",
				Content: "module example.com/logfmt\n\n" +
					"go 1.24\n",
			},
			{
				Path: "internal/logfmt/parser.go",
				Content: `package logfmt

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type Record struct {
	Timestamp string         ` + "`json:\"ts\"`" + `
	Level     string         ` + "`json:\"level\"`" + `
	Service   string         ` + "`json:\"service\"`" + `
	Message   string         ` + "`json:\"msg\"`" + `
	Fields    map[string]any ` + "`json:\"-\"`" + `
}

func ParseLine(line string) (Record, error) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return Record{}, err
	}
	strField := func(key string) string {
		v, ok := raw[key]
		if !ok || v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
	rec := Record{
		Timestamp: strField("ts"),
		Level:     strings.ToLower(strField("level")),
		Service:   strField("service"),
		Message:   strField("msg"),
		Fields:    make(map[string]any, len(raw)),
	}
	for k, v := range raw {
		rec.Fields[k] = v
	}
	return rec, nil
}

func FormatRecord(rec Record) string {
	lvl := strings.ToUpper(rec.Level)
	if lvl == "" {
		lvl = "INFO"
	}
	if rec.Service != "" {
		return fmt.Sprintf("%s [%s] %s: %s", rec.Timestamp, lvl, rec.Service, rec.Message)
	}
	return fmt.Sprintf("%s [%s] %s", rec.Timestamp, lvl, rec.Message)
}

func StreamFormat(r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		rec, err := ParseLine(line)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(w, FormatRecord(rec)); err != nil {
			return err
		}
	}
	return sc.Err()
}
`,
			},
			{
				Path: "internal/logfmt/parser_test.go",
				Content: `package logfmt

import (
	"bytes"
	"strings"
	"testing"
)

func TestStreamFormat(t *testing.T) {
	input := strings.Join([]string{
		` + "`{\"ts\":\"2026-04-01T10:00:00Z\",\"level\":\"info\",\"service\":\"auth\",\"msg\":\"token issued\"}`" + `,
		` + "`{\"ts\":\"2026-04-01T10:00:01Z\",\"level\":\"error\",\"service\":\"db\",\"msg\":\"connection reset\"}`" + `,
	}, "\n")
	var out bytes.Buffer
	if err := StreamFormat(strings.NewReader(input), &out); err != nil {
		t.Fatalf("StreamFormat: %v", err)
	}
	want := "2026-04-01T10:00:00Z [INFO] auth: token issued\n2026-04-01T10:00:01Z [ERROR] db: connection reset\n"
	if out.String() != want {
		t.Fatalf("StreamFormat output =\n%q\nwant:\n%q", out.String(), want)
	}
}
`,
			},
			{
				Path: "cmd/logfmt/main.go",
				Content: `package main

import (
	"fmt"
	"os"

	"example.com/logfmt/internal/logfmt"
)

func main() {
	if err := logfmt.StreamFormat(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "logfmt: %v\n", err)
		os.Exit(1)
	}
}
`,
			},
		},
	}
}
