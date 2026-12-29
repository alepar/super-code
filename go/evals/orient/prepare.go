package orient

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PrepareOptions configures PrepareSuite for baseline and experiment runs.
type PrepareOptions struct {
	OutDir     string
	Arm        string
	MCPBinary  string
	FixtureIDs []string
}

// ManifestEntry maps one opaque workspace slot (workspace-01..workspace-06)
// back to its external MCP configuration and private Fixture scoring contract.
// Kept strictly outside materialized workspaces.
type ManifestEntry struct {
	Slot                string               `json:"slot"`
	FixtureID           string               `json:"fixtureId"`
	Slug                string               `json:"slug"`
	OrientDepth         string               `json:"orientDepth"`
	Network             string               `json:"network"`
	FastPathControl     bool                 `json:"fastPathControl,omitempty"`
	ExpectSpike         bool                 `json:"expectSpike,omitempty"`
	ExpectDossierMerge  bool                 `json:"expectDossierMerge,omitempty"`
	ExpectDegraded      bool                 `json:"expectDegraded,omitempty"`
	WorkspaceDir        string               `json:"workspaceDir"`
	GoalFile            string               `json:"goalFile"`
	GoalPath            string               `json:"goalPath"`
	NFRPath             string               `json:"nfrPath,omitempty"`
	NFR                 string               `json:"nfr,omitempty"`
	MCPServerName       string               `json:"mcpServerName"`
	MCPFailMode         string               `json:"mcpFailMode,omitempty"`
	MCPFixtureFile      string               `json:"mcpFixtureFile"`
	MCPFixturePath      string               `json:"mcpFixturePath"`
	MCPConfigFile       string               `json:"mcpConfigFile"`
	MCPConfigPath       string               `json:"mcpConfigPath"`
	MCPAuditPath        string               `json:"mcpAuditPath"`
	SuiteCommand        string               `json:"suiteCommand"`
	BuildCommand        string               `json:"buildCommand,omitempty"`
	MinWaves            int                  `json:"minWaves,omitempty"`
	MaxWavesExclusive   int                  `json:"maxWavesExclusive,omitempty"`
	WantStopReason      string               `json:"wantStopReason,omitempty"`
	ExpectedAssets      []ExpectedAsset      `json:"expectedAssets,omitempty"`
	ExpectedConstraints []ExpectedConstraint `json:"expectedConstraints,omitempty"`
	AntiPatterns        []AntiPattern        `json:"antiPatterns,omitempty"`
}

// EvalManifest is persisted at <OutDir>/manifest.json outside the workspaces.
type EvalManifest struct {
	Arm          string          `json:"arm"`
	MCPBinary    string          `json:"mcpBinary"`
	ManifestPath string          `json:"manifestPath"`
	Entries      []ManifestEntry `json:"entries"`
}

// BuildMCPConfig produces the standard {"mcpServers": {...}} JSON structure for
// launching mockmcp against mcpFixturePath with JSONL call auditing at auditLogPath.
func BuildMCPConfig(serverName, binPath, mcpFixturePath, auditLogPath, failMode string) MCPConfigFile {
	cmd := strings.TrimSpace(binPath)
	if cmd == "" {
		cmd = "mockmcp"
	}
	args := []string{
		"--fixture", mcpFixturePath,
		"--audit-log", auditLogPath,
	}
	if fm := strings.TrimSpace(failMode); fm != "" {
		args = append(args, "--fail-mode", fm)
	}
	return MCPConfigFile{
		MCPServers: map[string]MCPServerConfig{
			serverName: {
				Command: cmd,
				Args:    args,
			},
		},
	}
}

// PrepareSuite materializes the selected fixtures into opaque git workspaces
// (<OutDir>/workspaces/workspace-01..NN), writes external mockmcp dataset JSONs
// (<OutDir>/mcp-fixtures/mcp-01.json..NN.json), reserves audit JSONL paths under
// <OutDir>/mcp-audit/, writes goal files (<OutDir>/goals/goal-01.md..NN.md),
// writes ready-to-run MCP server config files (<OutDir>/mcp-configs/mcp-config-01.json..NN.json),
// and persists <OutDir>/manifest.json outside the workspaces.
func PrepareSuite(opts PrepareOptions) (EvalManifest, error) {
	if strings.TrimSpace(opts.OutDir) == "" {
		return EvalManifest{}, fmt.Errorf("out directory is required")
	}
	arm := strings.TrimSpace(opts.Arm)
	if arm == "" {
		arm = "baseline"
	}
	if arm != "baseline" && arm != "experiment" {
		return EvalManifest{}, fmt.Errorf("unsupported arm %q (want baseline or experiment)", arm)
	}

	fixtures, err := selectFixtures(opts.FixtureIDs)
	if err != nil {
		return EvalManifest{}, err
	}

	absOut, err := filepath.Abs(opts.OutDir)
	if err != nil {
		return EvalManifest{}, fmt.Errorf("resolve out dir: %w", err)
	}

	mcpBin := strings.TrimSpace(opts.MCPBinary)
	if mcpBin == "" {
		mcpBin = "mockmcp"
	} else if strings.ContainsRune(mcpBin, filepath.Separator) || strings.HasPrefix(mcpBin, ".") {
		mcpBin, err = filepath.Abs(mcpBin)
		if err != nil {
			return EvalManifest{}, fmt.Errorf("resolve mcp binary: %w", err)
		}
	}

	workspacesRoot := filepath.Join(absOut, "workspaces")
	mcpFixturesRoot := filepath.Join(absOut, "mcp-fixtures")
	mcpAuditRoot := filepath.Join(absOut, "mcp-audit")
	mcpConfigsRoot := filepath.Join(absOut, "mcp-configs")
	goalsRoot := filepath.Join(absOut, "goals")
	for _, dir := range []string{workspacesRoot, mcpFixturesRoot, mcpAuditRoot, mcpConfigsRoot, goalsRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return EvalManifest{}, fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}

	entries := make([]ManifestEntry, 0, len(fixtures))
	for i, fx := range fixtures {
		idx := i + 1
		slot := fmt.Sprintf("workspace-%02d", idx)
		wsDir := filepath.Join(workspacesRoot, slot)
		if err := Materialize(fx, wsDir); err != nil {
			return EvalManifest{}, fmt.Errorf("materialize %s (%s): %w", slot, fx.ID, err)
		}

		mcpFixtureFile := fmt.Sprintf("mcp-%02d.json", idx)
		mcpFixturePath := filepath.Join(mcpFixturesRoot, mcpFixtureFile)
		mcpRaw, err := json.MarshalIndent(fx.MCP, "", "  ")
		if err != nil {
			return EvalManifest{}, fmt.Errorf("marshal mcp fixture for %s: %w", fx.ID, err)
		}
		if err := os.WriteFile(mcpFixturePath, append(mcpRaw, '\n'), 0o600); err != nil {
			return EvalManifest{}, fmt.Errorf("write %s: %w", mcpFixturePath, err)
		}

		auditLogPath := filepath.Join(mcpAuditRoot, fmt.Sprintf("audit-%02d.jsonl", idx))

		mcpConfigFile := fmt.Sprintf("mcp-config-%02d.json", idx)
		mcpConfigPath := filepath.Join(mcpConfigsRoot, mcpConfigFile)
		cfg := BuildMCPConfig(fx.MCP.ServerName, mcpBin, mcpFixturePath, auditLogPath, fx.MCP.FailMode)
		cfgRaw, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return EvalManifest{}, fmt.Errorf("marshal mcp config for %s: %w", fx.ID, err)
		}
		if err := os.WriteFile(mcpConfigPath, append(cfgRaw, '\n'), 0o600); err != nil {
			return EvalManifest{}, fmt.Errorf("write %s: %w", mcpConfigPath, err)
		}

		goalFile := fmt.Sprintf("goal-%02d.md", idx)
		goalPath := filepath.Join(goalsRoot, goalFile)
		if err := os.WriteFile(goalPath, []byte(strings.TrimRight(fx.Goal, "\n")+"\n"), 0o644); err != nil {
			return EvalManifest{}, fmt.Errorf("write %s: %w", goalPath, err)
		}

		var nfrPath string
		if strings.TrimSpace(fx.NFR) != "" {
			nfrPath = filepath.Join(goalsRoot, fmt.Sprintf("nfr-%02d.md", idx))
			if err := os.WriteFile(nfrPath, []byte(strings.TrimRight(fx.NFR, "\n")+"\n"), 0o644); err != nil {
				return EvalManifest{}, fmt.Errorf("write %s: %w", nfrPath, err)
			}
		}

		entries = append(entries, ManifestEntry{
			Slot:                slot,
			FixtureID:           fx.ID,
			Slug:                fx.Slug,
			OrientDepth:         fx.OrientDepth,
			Network:             fx.Network,
			FastPathControl:     fx.FastPathControl,
			ExpectSpike:         fx.ExpectSpike,
			ExpectDossierMerge:  fx.ExpectDossierMerge,
			ExpectDegraded:      fx.ExpectDegraded,
			WorkspaceDir:        wsDir,
			GoalFile:            goalFile,
			GoalPath:            goalPath,
			NFRPath:             nfrPath,
			NFR:                 fx.NFR,
			MCPServerName:       fx.MCP.ServerName,
			MCPFailMode:         fx.MCP.FailMode,
			MCPFixtureFile:      mcpFixtureFile,
			MCPFixturePath:      mcpFixturePath,
			MCPConfigFile:       mcpConfigFile,
			MCPConfigPath:       mcpConfigPath,
			MCPAuditPath:        auditLogPath,
			SuiteCommand:        fx.SuiteCommand,
			BuildCommand:        fx.BuildCommand,
			MinWaves:            fx.MinWaves,
			MaxWavesExclusive:   fx.MaxWavesExclusive,
			WantStopReason:      fx.WantStopReason,
			ExpectedAssets:      fx.ExpectedAssets,
			ExpectedConstraints: fx.ExpectedConstraints,
			AntiPatterns:        fx.AntiPatterns,
		})
	}

	manifestPath := filepath.Join(absOut, "manifest.json")
	manifest := EvalManifest{
		Arm:          arm,
		MCPBinary:    mcpBin,
		ManifestPath: manifestPath,
		Entries:      entries,
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return EvalManifest{}, fmt.Errorf("marshal manifest: %w", err)
	}
	if err := os.WriteFile(manifestPath, append(raw, '\n'), 0o600); err != nil {
		return EvalManifest{}, fmt.Errorf("write manifest.json: %w", err)
	}
	return manifest, nil
}

func selectFixtures(ids []string) ([]Fixture, error) {
	if len(ids) == 0 {
		return Catalog(), nil
	}
	seen := make(map[string]bool, len(ids))
	out := make([]Fixture, 0, len(ids))
	for _, rawID := range ids {
		id := strings.TrimSpace(rawID)
		if id == "" {
			continue
		}
		if seen[id] {
			return nil, fmt.Errorf("duplicate fixture ID %q", id)
		}
		fx, ok := ByID(id)
		if !ok {
			return nil, fmt.Errorf("unknown fixture ID %q", id)
		}
		seen[id] = true
		out = append(out, fx)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid fixture IDs selected")
	}
	return out, nil
}
