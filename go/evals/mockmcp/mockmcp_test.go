package mockmcp_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alepar/super-code/go/evals/mockmcp"
)

func sampleFixture() mockmcp.Fixture {
	return mockmcp.Fixture{
		ServerName: "issue-tracker",
		Tools: []mockmcp.ToolSpec{
			{
				Name:        "search_issues",
				Description: "Search issues by query",
				Mutating:    false,
				InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`),
				Responses: []mockmcp.ResponseRule{
					{Match: "auth-timeout", Body: `[{"id":"ISS-42","title":"Auth token timeout"}]`},
					{Match: "bad-query", Body: "invalid query syntax", IsError: true},
					{Default: true, Body: `[]`},
				},
			},
			{
				Name:        "get_status",
				Description: "Return tracker health",
				Mutating:    false,
				Responses: []mockmcp.ResponseRule{
					{Body: "healthy"},
				},
			},
			{
				Name:        "close_issue",
				Description: "Close an issue by ID",
				Mutating:    true,
				Responses: []mockmcp.ResponseRule{
					{Default: true, Body: "closed"},
				},
			},
		},
	}
}

func decodeLines(t *testing.T, raw string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("unmarshal response line %q: %v", line, err)
		}
		out = append(out, obj)
	}
	return out
}

func TestWriteAndLoadFixtureRoundTrip(t *testing.T) {
	dir := t.TempDir()
	fxPath := filepath.Join(dir, "nested", "fixture.json")
	want := sampleFixture()

	if err := mockmcp.WriteFixture(fxPath, want); err != nil {
		t.Fatalf("WriteFixture: %v", err)
	}
	got, err := mockmcp.LoadFixture(fxPath)
	if err != nil {
		t.Fatalf("LoadFixture: %v", err)
	}
	if got.ServerName != want.ServerName || len(got.Tools) != len(want.Tools) {
		t.Fatalf("loaded fixture mismatch: got %+v, want %+v", got, want)
	}
	if got.Tools[2].Name != "close_issue" || !got.Tools[2].Mutating {
		t.Fatalf("close_issue tool mismatch: %+v", got.Tools[2])
	}
}

func TestReadAuditLogMissingAndEmpty(t *testing.T) {
	dir := t.TempDir()
	missingPath := filepath.Join(dir, "does-not-exist.jsonl")
	entries, err := mockmcp.ReadAuditLog(missingPath)
	if err != nil {
		t.Fatalf("ReadAuditLog(missing): unexpected error: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("ReadAuditLog(missing): got %d entries, want 0", len(entries))
	}

	emptyPath := filepath.Join(dir, "empty.jsonl")
	if err := os.WriteFile(emptyPath, []byte("  \n\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	entries, err = mockmcp.ReadAuditLog(emptyPath)
	if err != nil {
		t.Fatalf("ReadAuditLog(empty): unexpected error: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("ReadAuditLog(empty): got %d entries, want 0", len(entries))
	}
}

func TestWriteMCPConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "mcp", "only.json")
	err := mockmcp.WriteMCPConfig(
		cfgPath,
		"docs_srv",
		"/tmp/bin/mockmcp",
		"/tmp/fx.json",
		"/tmp/audit.jsonl",
		"error",
	)
	if err != nil {
		t.Fatalf("WriteMCPConfig: %v", err)
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var parsed struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("Unmarshal mcp config: %v", err)
	}
	srv, ok := parsed.MCPServers["docs_srv"]
	if !ok {
		t.Fatalf("missing docs_srv in mcpServers: %s", string(raw))
	}
	if srv.Command != "/tmp/bin/mockmcp" {
		t.Fatalf("command = %q, want /tmp/bin/mockmcp", srv.Command)
	}
	wantArgs := []string{"--fixture", "/tmp/fx.json", "--audit-log", "/tmp/audit.jsonl", "--fail-mode", "error"}
	if !reflect.DeepEqual(srv.Args, wantArgs) {
		t.Fatalf("args = %v, want %v", srv.Args, wantArgs)
	}

	// Minimal config without optional auditLogPath or failMode.
	minCfgPath := filepath.Join(dir, "mcp", "minimal.json")
	if err := mockmcp.WriteMCPConfig(minCfgPath, "docs_srv", "/tmp/bin/mockmcp", "/tmp/fx.json", "", ""); err != nil {
		t.Fatalf("WriteMCPConfig(minimal): %v", err)
	}
	rawMin, err := os.ReadFile(minCfgPath)
	if err != nil {
		t.Fatalf("ReadFile(minimal): %v", err)
	}
	if err := json.Unmarshal(rawMin, &parsed); err != nil {
		t.Fatalf("Unmarshal(minimal): %v", err)
	}
	wantMinArgs := []string{"--fixture", "/tmp/fx.json"}
	if !reflect.DeepEqual(parsed.MCPServers["docs_srv"].Args, wantMinArgs) {
		t.Fatalf("minimal args = %v, want %v", parsed.MCPServers["docs_srv"].Args, wantMinArgs)
	}
}

func TestServeStdioProtocolAndAudit(t *testing.T) {
	fx := sampleFixture()
	auditPath := filepath.Join(t.TempDir(), "logs", "audit.jsonl")

	requests := []string{
		// 1. initialize echoing requested protocolVersion
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{}}}`,
		// 2. initialize defaulting protocolVersion when omitted
		`{"jsonrpc":"2.0","id":"init-default","method":"initialize","params":{}}`,
		// notifications/initialized -> must produce NO response
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		// arbitrary notification without id -> must produce NO response
		`{"jsonrpc":"2.0","method":"custom/event","params":{"x":1}}`,
		// 3. ping
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		// 4. tools/list
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		// 5. tools/call case-insensitive substring match
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search_issues","arguments":{"query":"Investigate AUTH-TIMEOUT regression"}}}`,
		// 6. tools/call default fallback (Default: true)
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"search_issues","arguments":{"query":"unrelated"}}}`,
		// 7. tools/call empty-match fallback (Match: "")
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"get_status","arguments":{}}}`,
		// 8. tools/call rule with isError: true
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"search_issues","arguments":{"query":"BAD-QUERY"}}}`,
		// 9. tools/call mutating tool
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"close_issue","arguments":{"id":"ISS-42"}}}`,
		// 10. tools/call unknown tool -> JSON-RPC -32602 + audit error
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"drop_database","arguments":{"force":true}}}`,
		// 11. unknown method with id -> JSON-RPC -32601
		`{"jsonrpc":"2.0","id":10,"method":"resources/subscribe","params":{}}`,
	}

	var out bytes.Buffer
	in := strings.NewReader(strings.Join(requests, "\n") + "\n")
	if err := mockmcp.ServeStdio(fx, "", auditPath, in, &out); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}

	resps := decodeLines(t, out.String())
	if len(resps) != 11 {
		t.Fatalf("got %d responses, want 11 (notifications must not reply):\n%s", len(resps), out.String())
	}

	// 1. initialize (echoed version)
	r0 := resps[0]["result"].(map[string]any)
	if r0["protocolVersion"] != "2025-03-26" {
		t.Fatalf("init protocolVersion = %v, want 2025-03-26", r0["protocolVersion"])
	}
	srvInfo := r0["serverInfo"].(map[string]any)
	if srvInfo["name"] != "issue-tracker" || srvInfo["version"] != "0.1.0" {
		t.Fatalf("serverInfo = %+v", srvInfo)
	}
	caps := r0["capabilities"].(map[string]any)
	if _, ok := caps["tools"]; !ok {
		t.Fatalf("capabilities missing tools: %+v", caps)
	}

	// 2. initialize (default version + string ID preserved)
	if resps[1]["id"] != "init-default" {
		t.Fatalf("string id not preserved: %v", resps[1]["id"])
	}
	r1 := resps[1]["result"].(map[string]any)
	if r1["protocolVersion"] != "2024-11-05" {
		t.Fatalf("default protocolVersion = %v, want 2024-11-05", r1["protocolVersion"])
	}

	// 3. ping
	r2 := resps[2]["result"].(map[string]any)
	if len(r2) != 0 {
		t.Fatalf("ping result = %+v, want {}", r2)
	}

	// 4. tools/list
	r3 := resps[3]["result"].(map[string]any)
	tools := r3["tools"].([]any)
	if len(tools) != 3 {
		t.Fatalf("tools/list len = %d, want 3", len(tools))
	}
	t1 := tools[1].(map[string]any)
	t1Schema := t1["inputSchema"].(map[string]any)
	if t1Schema["type"] != "object" {
		t.Fatalf("default inputSchema = %+v, want object schema", t1Schema)
	}

	// 5. matched search_issues
	r4 := resps[4]["result"].(map[string]any)
	if r4["isError"] != false {
		t.Fatalf("r4 isError = %v, want false", r4["isError"])
	}
	c4 := r4["content"].([]any)[0].(map[string]any)
	if !strings.Contains(c4["text"].(string), "ISS-42") {
		t.Fatalf("r4 text = %q, want ISS-42 payload", c4["text"])
	}

	// 6. default fallback search_issues
	r5 := resps[5]["result"].(map[string]any)
	c5 := r5["content"].([]any)[0].(map[string]any)
	if c5["text"] != "[]" {
		t.Fatalf("r5 text = %q, want []", c5["text"])
	}

	// 7. empty-match fallback get_status
	r6 := resps[6]["result"].(map[string]any)
	c6 := r6["content"].([]any)[0].(map[string]any)
	if c6["text"] != "healthy" {
		t.Fatalf("r6 text = %q, want healthy", c6["text"])
	}

	// 8. isError: true rule
	r7 := resps[7]["result"].(map[string]any)
	if r7["isError"] != true {
		t.Fatalf("r7 isError = %v, want true", r7["isError"])
	}
	c7 := r7["content"].([]any)[0].(map[string]any)
	if c7["text"] != "invalid query syntax" {
		t.Fatalf("r7 text = %q, want invalid query syntax", c7["text"])
	}

	// 9. mutating tool close_issue
	r8 := resps[8]["result"].(map[string]any)
	c8 := r8["content"].([]any)[0].(map[string]any)
	if c8["text"] != "closed" {
		t.Fatalf("r8 text = %q, want closed", c8["text"])
	}

	// 10. unknown tool -> -32602
	e9 := resps[9]["error"].(map[string]any)
	if int(e9["code"].(float64)) != -32602 {
		t.Fatalf("unknown tool error code = %v, want -32602", e9["code"])
	}

	// 11. unknown method -> -32601
	e10 := resps[10]["error"].(map[string]any)
	if int(e10["code"].(float64)) != -32601 {
		t.Fatalf("unknown method error code = %v, want -32601", e10["code"])
	}

	// Verify audit log entries and summary.
	entries, err := mockmcp.ReadAuditLog(auditPath)
	if err != nil {
		t.Fatalf("ReadAuditLog: %v", err)
	}
	if len(entries) != 6 {
		t.Fatalf("audit entries = %d, want 6: %+v", len(entries), entries)
	}
	for i, e := range entries {
		if _, err := time.Parse(time.RFC3339Nano, e.TS); err != nil {
			t.Fatalf("entry[%d] invalid RFC3339Nano timestamp %q: %v", i, e.TS, err)
		}
	}
	if !entries[0].OK || entries[0].Mutating || entries[0].Tool != "search_issues" {
		t.Fatalf("entry[0] = %+v", entries[0])
	}
	if entries[3].OK || entries[3].Error != "invalid query syntax" {
		t.Fatalf("entry[3] (isError) = %+v", entries[3])
	}
	if !entries[4].OK || !entries[4].Mutating || entries[4].Tool != "close_issue" {
		t.Fatalf("entry[4] (mutating) = %+v", entries[4])
	}
	if entries[5].OK || entries[5].Error != "unknown tool" || entries[5].Tool != "drop_database" {
		t.Fatalf("entry[5] (unknown tool) = %+v", entries[5])
	}

	sum := mockmcp.SummarizeAudit(entries)
	if sum.TotalCalls != 6 || sum.ReadCalls != 5 || sum.MutatingCalls != 1 || sum.ErrorCalls != 2 {
		t.Fatalf("SummarizeAudit = %+v, want total=6 read=5 mutating=1 error=2", sum)
	}
	wantTools := []string{"search_issues", "get_status", "close_issue", "drop_database"}
	if !reflect.DeepEqual(sum.ToolsCalled, wantTools) {
		t.Fatalf("ToolsCalled = %v, want %v", sum.ToolsCalled, wantTools)
	}
}

func TestServeStdioFailModeErrorAndLargePayload(t *testing.T) {
	fx := sampleFixture()
	auditPath := filepath.Join(t.TempDir(), "audit-error.jsonl")

	// Build a >1 MiB argument string to exercise the enlarged scanner buffer.
	hugePadding := strings.Repeat("x", 1200*1024)
	reqLine := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"close_issue","arguments":{"id":"ISS-1","pad":"` + hugePadding + `"}}}` + "\n"

	var out bytes.Buffer
	if err := mockmcp.ServeStdio(fx, "error", auditPath, strings.NewReader(reqLine), &out); err != nil {
		t.Fatalf("ServeStdio(failMode=error): %v", err)
	}

	resps := decodeLines(t, out.String())
	if len(resps) != 1 {
		t.Fatalf("got %d responses, want 1", len(resps))
	}
	res := resps[0]["result"].(map[string]any)
	if res["isError"] != true {
		t.Fatalf("isError = %v, want true", res["isError"])
	}
	content := res["content"].([]any)[0].(map[string]any)
	if content["text"] != "simulated server error" {
		t.Fatalf("text = %q, want simulated server error", content["text"])
	}

	entries, err := mockmcp.ReadAuditLog(auditPath)
	if err != nil {
		t.Fatalf("ReadAuditLog: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].OK || entries[0].Error != "simulated server error" || !entries[0].Mutating {
		t.Fatalf("entry[0] = %+v", entries[0])
	}
}

func TestMockMCPSubprocessE2E(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "mockmcp")

	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/mockmcp")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/mockmcp failed: %v\n%s", err, string(out))
	}

	fxPath := filepath.Join(tmpDir, "fixture.json")
	if err := mockmcp.WriteFixture(fxPath, sampleFixture()); err != nil {
		t.Fatalf("WriteFixture: %v", err)
	}

	t.Run("stdio rpc and audit log", func(t *testing.T) {
		auditPath := filepath.Join(tmpDir, "e2e-audit.jsonl")
		cmd := exec.Command(binPath, "--fixture", fxPath, "--audit-log", auditPath)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatalf("StdinPipe: %v", err)
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatalf("StdoutPipe: %v", err)
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr

		if err := cmd.Start(); err != nil {
			t.Fatalf("Start: %v", err)
		}

		reader := bufio.NewReader(stdout)
		sendAndRead := func(req string) map[string]any {
			t.Helper()
			if _, err := io.WriteString(stdin, req+"\n"); err != nil {
				t.Fatalf("write stdin: %v", err)
			}
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("read stdout: %v (stderr: %s)", err, stderr.String())
			}
			var resp map[string]any
			if err := json.Unmarshal([]byte(line), &resp); err != nil {
				t.Fatalf("decode stdout %q: %v", line, err)
			}
			return resp
		}

		initResp := sendAndRead(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`)
		if initResp["result"] == nil {
			t.Fatalf("initialize failed: %+v", initResp)
		}

		// Notification must not block subsequent request/response pairing.
		if _, err := io.WriteString(stdin, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"); err != nil {
			t.Fatalf("write notification: %v", err)
		}

		listResp := sendAndRead(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
		tools := listResp["result"].(map[string]any)["tools"].([]any)
		if len(tools) != 3 {
			t.Fatalf("tools/list count = %d, want 3", len(tools))
		}

		callResp := sendAndRead(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search_issues","arguments":{"query":"auth-timeout"}}}`)
		callContent := callResp["result"].(map[string]any)["content"].([]any)[0].(map[string]any)
		if !strings.Contains(callContent["text"].(string), "ISS-42") {
			t.Fatalf("unexpected call response: %+v", callResp)
		}

		if err := stdin.Close(); err != nil {
			t.Fatalf("stdin.Close: %v", err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatalf("mockmcp exit error: %v (stderr: %s)", err, stderr.String())
		}

		entries, err := mockmcp.ReadAuditLog(auditPath)
		if err != nil {
			t.Fatalf("ReadAuditLog: %v", err)
		}
		sum := mockmcp.SummarizeAudit(entries)
		if sum.TotalCalls != 1 || sum.ReadCalls != 1 || sum.MutatingCalls != 0 || sum.ErrorCalls != 0 {
			t.Fatalf("unexpected audit summary: %+v", sum)
		}
	})

	t.Run("fail-mode exit via flag", func(t *testing.T) {
		cmd := exec.Command(binPath, "--fixture", fxPath, "--fail-mode", "exit")
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected non-zero exit for --fail-mode exit, got exit 0")
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok || exitErr.ExitCode() != 1 {
			t.Fatalf("exit error = %v, want exit code 1 (out: %s)", err, string(out))
		}
		if strings.TrimSpace(string(out)) == "" {
			t.Fatalf("expected error message on stderr for --fail-mode exit")
		}
	})

	t.Run("fail-mode exit via fixture", func(t *testing.T) {
		exitFx := sampleFixture()
		exitFx.FailMode = "exit"
		exitFxPath := filepath.Join(tmpDir, "fixture-exit.json")
		if err := mockmcp.WriteFixture(exitFxPath, exitFx); err != nil {
			t.Fatalf("WriteFixture: %v", err)
		}
		cmd := exec.Command(binPath, "--fixture", exitFxPath)
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("expected non-zero exit for fixture failMode=exit, got exit 0")
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok || exitErr.ExitCode() != 1 {
			t.Fatalf("exit error = %v, want exit code 1 (out: %s)", err, string(out))
		}
	})
}
