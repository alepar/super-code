package designroast

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alepar/super-code/go/evals/mockmcp"
	"github.com/alepar/super-code/go/superauto"
)

// PrepareOptions configures PrepareSuite for design-roast evaluation runs.
type PrepareOptions struct {
	OutDir       string
	MockMCPBin   string
	Depth        string
	Harness      string
	SuperCodeBin string
}

// ManifestEntry maps one opaque workspace slot (workspace-01..05) back to its
// ground-truth Fixture metadata, MCP configuration, prior-round snapshots, and
// suggested live CLI arguments. Kept strictly outside workspaces.
//
// Note on Round > 1 entries (DR-5): standalone superroast executes a single-pass
// Round-1 review, so DR-5's Round-2 delta lane narrowing is verified directly by
// unit/workflow tests in go/superauto/ (design_roast_revisit_test.go and
// roast_depths_test.go), while PriorSpecPath and PriorFindingsPath are exported
// here for Roast() Round-2 harness drivers.
type ManifestEntry struct {
	Slot                string                    `json:"slot"`
	WorkspaceDir        string                    `json:"workspaceDir"`
	StateDir            string                    `json:"stateDir"`
	FixtureID           string                    `json:"fixtureId"`
	Round               int                       `json:"round"`
	StandaloneRoundNote string                    `json:"standaloneRoundNote,omitempty"`
	Depth               string                    `json:"depth"`
	RecommendedDepth    string                    `json:"recommendedDepth,omitempty"`
	SpecPath            string                    `json:"specPath"`
	Goal                string                    `json:"goal"`
	NFR                 string                    `json:"nfr,omitempty"`
	SuiteCommand        string                    `json:"suiteCommand,omitempty"`
	MCPFixturePath      string                    `json:"mcpFixturePath,omitempty"`
	MCPConfigPath       string                    `json:"mcpConfigPath,omitempty"`
	MCPAuditPath        string                    `json:"mcpAuditPath,omitempty"`
	PriorSpecPath       string                    `json:"priorSpecPath,omitempty"`
	PriorFindingsPath   string                    `json:"priorFindingsPath,omitempty"`
	PriorConfirmed      []superauto.ReportFinding `json:"priorConfirmed,omitempty"`
	SeededDefects       []SeededDefect            `json:"seededDefects"`
	FalsePositiveTraps  []FalsePositiveTrap       `json:"falsePositiveTraps,omitempty"`
	SuggestedArgs       []string                  `json:"suggestedArgs"`
}

// EvalManifest is persisted at <OutDir>/manifest.json (0600) outside workspaces.
type EvalManifest struct {
	Depth              string          `json:"depth"`
	Harness            string          `json:"harness"`
	MockMCPBin         string          `json:"mockMcpBin"`
	SuperCodeBin       string          `json:"superCodeBin"`
	EmptyMCPConfigPath string          `json:"emptyMcpConfigPath"`
	ManifestPath       string          `json:"manifestPath"`
	Entries            []ManifestEntry `json:"entries"`
}

// PrepareSuite materializes all 5 design-roast fixtures into opaque git
// repositories (<OutDir>/workspaces/workspace-01..05), writes MCP server
// fixtures and configs for MCP-enabled cases (<OutDir>/mcp/*), writes prior
// Round-1 spec/finding snapshots for Round-2 cases (<OutDir>/prior/*), and
// writes <OutDir>/manifest.json with mode 0600.
func PrepareSuite(opts PrepareOptions) (EvalManifest, error) {
	if strings.TrimSpace(opts.OutDir) == "" {
		return EvalManifest{}, fmt.Errorf("out directory is required")
	}
	depth := strings.TrimSpace(opts.Depth)
	if depth == "" {
		depth = "standard"
	}
	switch depth {
	case "quick", "standard", "deep":
	default:
		return EvalManifest{}, fmt.Errorf("unsupported depth %q (want quick, standard, or deep)", depth)
	}
	harness := strings.TrimSpace(opts.Harness)
	if harness == "" {
		harness = "claude"
	}

	absOut, err := filepath.Abs(opts.OutDir)
	if err != nil {
		return EvalManifest{}, fmt.Errorf("resolve out dir: %w", err)
	}

	mcpBin := strings.TrimSpace(opts.MockMCPBin)
	if mcpBin == "" {
		mcpBin = "mockmcp"
	} else if filepath.IsAbs(mcpBin) || strings.ContainsRune(mcpBin, filepath.Separator) {
		resolved, err := filepath.Abs(mcpBin)
		if err != nil {
			return EvalManifest{}, fmt.Errorf("resolve mockmcp binary: %w", err)
		}
		mcpBin = resolved
	}

	superCodeBin := strings.TrimSpace(opts.SuperCodeBin)
	if superCodeBin == "" {
		superCodeBin = "super-code"
	} else if filepath.IsAbs(superCodeBin) || strings.ContainsRune(superCodeBin, filepath.Separator) {
		resolved, err := filepath.Abs(superCodeBin)
		if err != nil {
			return EvalManifest{}, fmt.Errorf("resolve super-code binary: %w", err)
		}
		superCodeBin = resolved
	}

	workspacesRoot := filepath.Join(absOut, "workspaces")
	stateRoot := filepath.Join(absOut, "state")
	mcpRoot := filepath.Join(absOut, "mcp")
	priorRoot := filepath.Join(absOut, "prior")
	for _, dir := range []string{workspacesRoot, stateRoot, mcpRoot, priorRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return EvalManifest{}, fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}
	emptyMCPPath := filepath.Join(mcpRoot, "empty-mcp.json")
	if err := os.WriteFile(emptyMCPPath, []byte("{\"mcpServers\":{}}\n"), 0o644); err != nil {
		return EvalManifest{}, fmt.Errorf("write empty-mcp.json: %w", err)
	}

	fixtures := Catalog()
	entries := make([]ManifestEntry, 0, len(fixtures))
	for i, fx := range fixtures {
		idx := i + 1
		slot := fmt.Sprintf("workspace-%02d", idx)
		wsDir := filepath.Join(workspacesRoot, slot)
		stDir := filepath.Join(stateRoot, fmt.Sprintf("state-%02d", idx))

		if err := Materialize(fx, wsDir); err != nil {
			return EvalManifest{}, fmt.Errorf("materialize %s (%s): %w", slot, fx.ID, err)
		}
		if err := os.MkdirAll(stDir, 0o755); err != nil {
			return EvalManifest{}, fmt.Errorf("mkdir state %s: %w", stDir, err)
		}

		var mcpFixturePath, mcpConfigPath, mcpAuditPath string
		if fx.MCPFixture != nil {
			mcpFixturePath = filepath.Join(mcpRoot, fmt.Sprintf("fixture-%02d.json", idx))
			mcpConfigPath = filepath.Join(mcpRoot, fmt.Sprintf("mcp-config-%02d.json", idx))
			mcpAuditPath = filepath.Join(mcpRoot, fmt.Sprintf("audit-%02d.jsonl", idx))

			if err := mockmcp.WriteFixture(mcpFixturePath, *fx.MCPFixture); err != nil {
				return EvalManifest{}, fmt.Errorf("write mcp fixture for %s: %w", slot, err)
			}
			serverName := fx.MCPFixture.ServerName
			if serverName == "" {
				serverName = "mockmcp"
			}
			if err := mockmcp.WriteMCPConfig(mcpConfigPath, serverName, mcpBin, mcpFixturePath, mcpAuditPath, fx.MCPFixture.FailMode); err != nil {
				return EvalManifest{}, fmt.Errorf("write mcp config for %s: %w", slot, err)
			}
		}

		var priorSpecPath, priorFindingsPath string
		if fx.PriorSpecContent != "" {
			priorSpecPath = filepath.Join(priorRoot, fmt.Sprintf("prior-spec-%02d.md", idx))
			if err := os.WriteFile(priorSpecPath, []byte(fx.PriorSpecContent), 0o644); err != nil {
				return EvalManifest{}, fmt.Errorf("write prior spec for %s: %w", slot, err)
			}
		}
		if len(fx.PriorConfirmed) > 0 {
			priorFindingsPath = filepath.Join(priorRoot, fmt.Sprintf("prior-findings-%02d.json", idx))
			rawPrior, err := json.MarshalIndent(fx.PriorConfirmed, "", "  ")
			if err != nil {
				return EvalManifest{}, fmt.Errorf("marshal prior findings for %s: %w", slot, err)
			}
			if err := os.WriteFile(priorFindingsPath, append(rawPrior, '\n'), 0o644); err != nil {
				return EvalManifest{}, fmt.Errorf("write prior findings for %s: %w", slot, err)
			}
		}

		effectiveMCPPath := mcpConfigPath
		if effectiveMCPPath == "" {
			effectiveMCPPath = emptyMCPPath
		}
		suggestedArgs := buildSuggestedRoastArgs(superCodeBin, wsDir, stDir, fx, depth, harness, effectiveMCPPath)
		var standaloneRoundNote string
		if fx.Round > 1 {
			standaloneRoundNote = "standalone superroast runs single-pass round 1; Round-2 delta narrowing is tested directly by design_roast_revisit_test.go and roast_depths_test.go, and priorSpecPath/priorFindingsPath are exported for Roast() round-2 harnesses"
		}

		entries = append(entries, ManifestEntry{
			Slot:                slot,
			WorkspaceDir:        wsDir,
			StateDir:            stDir,
			FixtureID:           fx.ID,
			Round:               fx.Round,
			StandaloneRoundNote: standaloneRoundNote,
			Depth:               depth,
			RecommendedDepth:    fx.RecommendedDepth,
			SpecPath:            fx.SpecPath,
			Goal:                fx.Goal,
			NFR:                 fx.NFR,
			SuiteCommand:        fx.SuiteCommand,
			MCPFixturePath:      mcpFixturePath,
			MCPConfigPath:       mcpConfigPath,
			MCPAuditPath:        mcpAuditPath,
			PriorSpecPath:       priorSpecPath,
			PriorFindingsPath:   priorFindingsPath,
			PriorConfirmed:      fx.PriorConfirmed,
			SeededDefects:       fx.SeededDefects,
			FalsePositiveTraps:  fx.FalsePositiveTraps,
			SuggestedArgs:       suggestedArgs,
		})
	}

	manifestPath := filepath.Join(absOut, "manifest.json")
	manifest := EvalManifest{
		Depth:              depth,
		Harness:            harness,
		MockMCPBin:         mcpBin,
		SuperCodeBin:       superCodeBin,
		EmptyMCPConfigPath: emptyMCPPath,
		ManifestPath:       manifestPath,
		Entries:            entries,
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

func buildSuggestedRoastArgs(superCodeBin, wsDir, stateDir string, fx Fixture, depth, harness, mcpConfigPath string) []string {
	args := []string{
		superCodeBin,
		"run",
		superauto.EntrySuperRoast,
		"--workspace", wsDir,
		"--state-dir", stateDir,
		"--headless", harness,
		"--headless-mcp", "only:" + mcpConfigPath,
		"--param", "mode=design",
		"--param", "target=" + fx.SpecPath,
		"--param", "depth=" + depth,
	}
	if strings.TrimSpace(fx.NFR) != "" {
		args = append(args, "--param", "nfr="+fx.NFR)
	}
	return args
}
