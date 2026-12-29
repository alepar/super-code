// Package mockmcp provides a deterministic, fixture-driven stdio MCP server
// and JSONL audit log helpers for offline and live agent evaluations.
package mockmcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultProtocolVersion = "2024-11-05"
	defaultServerVersion   = "0.1.0"
	maxScannerLineBytes    = 8 * 1024 * 1024
)

var defaultInputSchema = json.RawMessage(`{"type":"object","properties":{}}`)

// ResponseRule defines one canned tool response rule matched against compact
// JSON tool call arguments.
type ResponseRule struct {
	Match   string `json:"match,omitempty"`
	Default bool   `json:"default,omitempty"`
	Body    string `json:"body"`
	IsError bool   `json:"isError,omitempty"`
}

// ToolSpec defines one MCP tool exposed by a Fixture.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Mutating    bool            `json:"mutating,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
	Responses   []ResponseRule  `json:"responses"`
}

// Fixture configures a deterministic mock MCP server instance.
type Fixture struct {
	ServerName string     `json:"serverName"`
	FailMode   string     `json:"failMode,omitempty"` // "", "error", "exit"
	Tools      []ToolSpec `json:"tools"`
}

// AuditEntry records one tools/call invocation received by the mock MCP server.
type AuditEntry struct {
	TS       string          `json:"ts"`
	Tool     string          `json:"tool"`
	Mutating bool            `json:"mutating"`
	Args     json.RawMessage `json:"args,omitempty"`
	OK       bool            `json:"ok"`
	Error    string          `json:"error,omitempty"`
}

// AuditSummary aggregates call counts and distinct tool names across an audit log.
type AuditSummary struct {
	TotalCalls    int      `json:"totalCalls"`
	ReadCalls     int      `json:"readCalls"`
	MutatingCalls int      `json:"mutatingCalls"`
	ErrorCalls    int      `json:"errorCalls"`
	ToolsCalled   []string `json:"toolsCalled"`
}

// LoadFixture reads and decodes a JSON Fixture from path.
func LoadFixture(path string) (Fixture, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Fixture{}, fmt.Errorf("mockmcp: read fixture %s: %w", path, err)
	}
	var fx Fixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		return Fixture{}, fmt.Errorf("mockmcp: decode fixture %s: %w", path, err)
	}
	return fx, nil
}

// WriteFixture writes fx as indented JSON to path, creating parent directories
// as needed.
func WriteFixture(path string, fx Fixture) error {
	if path == "" {
		return errors.New("mockmcp: empty fixture path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("mockmcp: mkdir fixture dir: %w", err)
	}
	raw, err := json.MarshalIndent(fx, "", "  ")
	if err != nil {
		return fmt.Errorf("mockmcp: encode fixture: %w", err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("mockmcp: write fixture %s: %w", path, err)
	}
	return nil
}

// ReadAuditLog reads newline-delimited JSON AuditEntry records from path.
// If path does not exist or is empty, ReadAuditLog returns an empty slice and nil error.
func ReadAuditLog(path string) ([]AuditEntry, error) {
	if path == "" {
		return []AuditEntry{}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []AuditEntry{}, nil
		}
		return nil, fmt.Errorf("mockmcp: open audit log %s: %w", path, err)
	}
	defer f.Close()

	entries := []AuditEntry{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), maxScannerLineBytes)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var entry AuditEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, fmt.Errorf("mockmcp: decode audit log %s line %d: %w", path, lineNo, err)
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("mockmcp: scan audit log %s: %w", path, err)
	}
	return entries, nil
}

// SummarizeAudit aggregates call counts and distinct tool names (in first-seen
// order) across entries.
func SummarizeAudit(entries []AuditEntry) AuditSummary {
	sum := AuditSummary{
		TotalCalls:  len(entries),
		ToolsCalled: []string{},
	}
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.Mutating {
			sum.MutatingCalls++
		} else {
			sum.ReadCalls++
		}
		if !e.OK {
			sum.ErrorCalls++
		}
		if e.Tool != "" && !seen[e.Tool] {
			seen[e.Tool] = true
			sum.ToolsCalled = append(sum.ToolsCalled, e.Tool)
		}
	}
	return sum
}

type mcpServerConfigEntry struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

type mcpConfigDoc struct {
	MCPServers map[string]mcpServerConfigEntry `json:"mcpServers"`
}

// WriteMCPConfig writes a standard {"mcpServers": ...} configuration JSON file
// usable with `--headless-mcp only:<cfgPath>`.
func WriteMCPConfig(cfgPath, serverName, binPath, fixturePath, auditLogPath, failMode string) error {
	if cfgPath == "" {
		return errors.New("mockmcp: empty config path")
	}
	if serverName == "" {
		return errors.New("mockmcp: empty serverName")
	}
	if binPath == "" {
		return errors.New("mockmcp: empty binPath")
	}
	if fixturePath == "" {
		return errors.New("mockmcp: empty fixturePath")
	}
	args := []string{"--fixture", fixturePath}
	if auditLogPath != "" {
		args = append(args, "--audit-log", auditLogPath)
	}
	if failMode != "" {
		args = append(args, "--fail-mode", failMode)
	}
	doc := mcpConfigDoc{
		MCPServers: map[string]mcpServerConfigEntry{
			serverName: {
				Command: binPath,
				Args:    args,
			},
		},
	}
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return fmt.Errorf("mockmcp: mkdir mcp config dir: %w", err)
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("mockmcp: encode mcp config: %w", err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(cfgPath, raw, 0o644); err != nil {
		return fmt.Errorf("mockmcp: write mcp config %s: %w", cfgPath, err)
	}
	return nil
}

// EffectiveFailMode resolves the active fail mode from an optional CLI override
// and the fixture's configured FailMode.
func EffectiveFailMode(fx Fixture, failModeOverride string) string {
	if failModeOverride != "" {
		return failModeOverride
	}
	return fx.FailMode
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

type initializeResult struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities"`
	ServerInfo      serverInfo     `json:"serverInfo"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type toolDescriptor struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type toolsListResult struct {
	Tools []toolDescriptor `json:"tools"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolCallResult struct {
	Content []contentBlock `json:"content"`
	IsError bool           `json:"isError"`
}

// ServeStdio serves newline-delimited JSON-RPC 2.0 MCP requests read from r and
// writes responses to w until EOF or an I/O error occurs.
func ServeStdio(fx Fixture, failModeOverride string, auditLogPath string, r io.Reader, w io.Writer) error {
	failMode := EffectiveFailMode(fx, failModeOverride)
	switch failMode {
	case "", "error":
	case "exit":
		return errors.New("mockmcp: simulated server exit (failMode=exit)")
	default:
		return fmt.Errorf("mockmcp: unsupported failMode %q", failMode)
	}

	toolByName := make(map[string]ToolSpec, len(fx.Tools))
	for _, t := range fx.Tools {
		toolByName[t.Name] = t
	}

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), maxScannerLineBytes)

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}

		var req jsonRPCRequest
		if err := json.Unmarshal(line, &req); err != nil {
			if wErr := writeRPCError(w, json.RawMessage("null"), -32700, "Parse error"); wErr != nil {
				return wErr
			}
			continue
		}

		idTrim := bytes.TrimSpace(req.ID)
		hasID := len(idTrim) > 0 && !bytes.Equal(idTrim, []byte("null"))
		if !hasID || strings.HasPrefix(req.Method, "notifications/") {
			continue
		}

		switch req.Method {
		case "initialize":
			var params initializeParams
			if len(bytes.TrimSpace(req.Params)) > 0 {
				_ = json.Unmarshal(req.Params, &params)
			}
			proto := strings.TrimSpace(params.ProtocolVersion)
			if proto == "" {
				proto = defaultProtocolVersion
			}
			srvName := fx.ServerName
			if srvName == "" {
				srvName = "mockmcp"
			}
			res := initializeResult{
				ProtocolVersion: proto,
				Capabilities:    map[string]any{"tools": map[string]any{}},
				ServerInfo: serverInfo{
					Name:    srvName,
					Version: defaultServerVersion,
				},
			}
			if err := writeRPCResult(w, req.ID, res); err != nil {
				return err
			}

		case "ping":
			if err := writeRPCResult(w, req.ID, map[string]any{}); err != nil {
				return err
			}

		case "tools/list":
			tools := make([]toolDescriptor, 0, len(fx.Tools))
			for _, t := range fx.Tools {
				schema := t.InputSchema
				trimmedSchema := bytes.TrimSpace(schema)
				if len(trimmedSchema) == 0 || bytes.Equal(trimmedSchema, []byte("null")) {
					schema = defaultInputSchema
				}
				tools = append(tools, toolDescriptor{
					Name:        t.Name,
					Description: t.Description,
					InputSchema: schema,
				})
			}
			if err := writeRPCResult(w, req.ID, toolsListResult{Tools: tools}); err != nil {
				return err
			}

		case "tools/call":
			var params toolCallParams
			if len(bytes.TrimSpace(req.Params)) == 0 || json.Unmarshal(req.Params, &params) != nil || params.Name == "" {
				if err := writeRPCError(w, req.ID, -32602, "Invalid params"); err != nil {
					return err
				}
				continue
			}

			argsJSON, auditArgs := compactArguments(params.Arguments)

			tool, exists := toolByName[params.Name]
			if !exists {
				if err := appendAuditEntry(auditLogPath, AuditEntry{
					TS:       nowUTC(),
					Tool:     params.Name,
					Mutating: false,
					Args:     auditArgs,
					OK:       false,
					Error:    "unknown tool",
				}); err != nil {
					return err
				}
				if err := writeRPCError(w, req.ID, -32602, fmt.Sprintf("unknown tool: %s", params.Name)); err != nil {
					return err
				}
				continue
			}

			if failMode == "error" {
				if err := appendAuditEntry(auditLogPath, AuditEntry{
					TS:       nowUTC(),
					Tool:     tool.Name,
					Mutating: tool.Mutating,
					Args:     auditArgs,
					OK:       false,
					Error:    "simulated server error",
				}); err != nil {
					return err
				}
				res := toolCallResult{
					Content: []contentBlock{{Type: "text", Text: "simulated server error"}},
					IsError: true,
				}
				if err := writeRPCResult(w, req.ID, res); err != nil {
					return err
				}
				continue
			}

			rule := matchResponseRule(tool.Responses, argsJSON)
			entry := AuditEntry{
				TS:       nowUTC(),
				Tool:     tool.Name,
				Mutating: tool.Mutating,
				Args:     auditArgs,
				OK:       !rule.IsError,
			}
			if rule.IsError {
				if rule.Body != "" {
					entry.Error = rule.Body
				} else {
					entry.Error = "tool error"
				}
			}
			if err := appendAuditEntry(auditLogPath, entry); err != nil {
				return err
			}

			res := toolCallResult{
				Content: []contentBlock{{Type: "text", Text: rule.Body}},
				IsError: rule.IsError,
			}
			if err := writeRPCResult(w, req.ID, res); err != nil {
				return err
			}

		default:
			if err := writeRPCError(w, req.ID, -32601, fmt.Sprintf("Method not found: %s", req.Method)); err != nil {
				return err
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("mockmcp: scan stdio: %w", err)
	}
	return nil
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func compactArguments(raw json.RawMessage) (string, json.RawMessage) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "{}", nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		s := string(trimmed)
		return s, append(json.RawMessage(nil), trimmed...)
	}
	compacted := buf.Bytes()
	return string(compacted), append(json.RawMessage(nil), compacted...)
}

func matchResponseRule(rules []ResponseRule, argsJSON string) ResponseRule {
	lowerArgs := strings.ToLower(argsJSON)
	for _, r := range rules {
		if r.Match != "" && strings.Contains(lowerArgs, strings.ToLower(r.Match)) {
			return r
		}
	}
	for _, r := range rules {
		if r.Default || r.Match == "" {
			return r
		}
	}
	return ResponseRule{}
}

func appendAuditEntry(auditLogPath string, entry AuditEntry) error {
	if auditLogPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(auditLogPath), 0o755); err != nil {
		return fmt.Errorf("mockmcp: mkdir audit log dir: %w", err)
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("mockmcp: encode audit entry: %w", err)
	}
	line = append(line, '\n')
	f, err := os.OpenFile(auditLogPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("mockmcp: open audit log %s: %w", auditLogPath, err)
	}
	_, wErr := f.Write(line)
	cErr := f.Close()
	if wErr != nil {
		return fmt.Errorf("mockmcp: write audit log %s: %w", auditLogPath, wErr)
	}
	if cErr != nil {
		return fmt.Errorf("mockmcp: close audit log %s: %w", auditLogPath, cErr)
	}
	return nil
}

func writeRPCResult(w io.Writer, id json.RawMessage, result any) error {
	return writeRPCResponse(w, jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

func writeRPCError(w io.Writer, id json.RawMessage, code int, msg string) error {
	return writeRPCResponse(w, jsonRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &jsonRPCError{
			Code:    code,
			Message: msg,
		},
	})
}

func writeRPCResponse(w io.Writer, resp jsonRPCResponse) error {
	raw, err := json.Marshal(resp)
	if err != nil {
		return fmt.Errorf("mockmcp: encode response: %w", err)
	}
	raw = append(raw, '\n')
	if _, err := w.Write(raw); err != nil {
		return fmt.Errorf("mockmcp: write response: %w", err)
	}
	if flusher, ok := w.(interface{ Flush() error }); ok {
		if err := flusher.Flush(); err != nil {
			return fmt.Errorf("mockmcp: flush response: %w", err)
		}
	}
	return nil
}
