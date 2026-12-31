package critique

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PrepareOptions configures PrepareSuite for live benchmark runs.
type PrepareOptions struct {
	OutDir       string
	SkillsDir    string
	Mode         string
	Suite        string
	DisableCards bool
}

// ManifestEntry maps one opaque workspace slot (workspace-01..workspace-09)
// back to its ground-truth Fixture metadata. Kept strictly outside workspaces.
type ManifestEntry struct {
	Slot          string         `json:"slot"`
	PromptFile    string         `json:"promptFile"`
	WorkspaceDir  string         `json:"workspaceDir"`
	ScratchDir    string         `json:"scratchDir"`
	PromptPath    string         `json:"promptPath"`
	FixtureID     string         `json:"fixtureId"`
	Surface       string         `json:"surface"`
	CleanControl  bool           `json:"cleanControl"`
	SuiteCommand  string         `json:"suiteCommand"`
	BaitNotes     []string       `json:"baitNotes,omitempty"`
	SeededDefects []SeededDefect `json:"seededDefects,omitempty"`
}

// EvalManifest is persisted at <OutDir>/manifest.json outside the workspaces.
type EvalManifest struct {
	Mode          string          `json:"mode"`
	Suite         string          `json:"suite,omitempty"`
	SkillsDir     string          `json:"skillsDir"`
	CardsDisabled bool            `json:"cardsDisabled,omitempty"`
	ManifestPath  string          `json:"manifestPath"`
	Entries       []ManifestEntry `json:"entries"`
}

// PrepareSuite materializes the selected fixture suite ("core" default, "stress",
// or "all") into opaque workspaces (<OutDir>/workspaces/workspace-01..NN),
// creates matching scratch directories (<OutDir>/scratch/scratch-01..NN),
// writes rendered prompts (<OutDir>/prompts/prompt-01.md..NN.md), and writes
// <OutDir>/manifest.json.
func PrepareSuite(opts PrepareOptions) (EvalManifest, error) {
	if strings.TrimSpace(opts.OutDir) == "" {
		return EvalManifest{}, fmt.Errorf("out directory is required")
	}
	mode := strings.TrimSpace(opts.Mode)
	if mode == "" {
		mode = "standard"
	}
	suite := strings.TrimSpace(opts.Suite)
	if suite == "" {
		suite = "core"
	}
	var fixtures []Fixture
	switch suite {
	case "core":
		fixtures = Catalog()
	case "stress":
		fixtures = StressCatalog()
	case "all":
		fixtures = append(Catalog(), StressCatalog()...)
	default:
		return EvalManifest{}, fmt.Errorf("unsupported suite %q (want core, stress, or all)", suite)
	}

	absOut, err := filepath.Abs(opts.OutDir)
	if err != nil {
		return EvalManifest{}, fmt.Errorf("resolve out dir: %w", err)
	}
	var absSkills, profilesDir string
	if strings.TrimSpace(opts.SkillsDir) != "" {
		absSkills, err = filepath.Abs(opts.SkillsDir)
		if err != nil {
			return EvalManifest{}, fmt.Errorf("resolve skills dir: %w", err)
		}
	} else if !opts.DisableCards {
		profilesDir = filepath.Join(absOut, "critique-profiles")
		if err := materializeEmbeddedCritiqueProfiles(profilesDir); err != nil {
			return EvalManifest{}, err
		}
	}

	workspacesRoot := filepath.Join(absOut, "workspaces")
	scratchRoot := filepath.Join(absOut, "scratch")
	promptsRoot := filepath.Join(absOut, "prompts")
	for _, dir := range []string{workspacesRoot, scratchRoot, promptsRoot} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return EvalManifest{}, fmt.Errorf("mkdir %s: %w", dir, err)
		}
	}

	entries := make([]ManifestEntry, 0, len(fixtures))
	for i, fx := range fixtures {
		idx := i + 1
		slot := fmt.Sprintf("workspace-%02d", idx)
		promptName := fmt.Sprintf("prompt-%02d.md", idx)
		wsDir := filepath.Join(workspacesRoot, slot)
		scDir := filepath.Join(scratchRoot, fmt.Sprintf("scratch-%02d", idx))
		prPath := filepath.Join(promptsRoot, promptName)

		if err := Materialize(fx, wsDir); err != nil {
			return EvalManifest{}, fmt.Errorf("materialize %s (%s): %w", slot, fx.ID, err)
		}
		if err := os.MkdirAll(scDir, 0o755); err != nil {
			return EvalManifest{}, fmt.Errorf("mkdir scratch %s: %w", scDir, err)
		}

		promptText, err := RenderPromptWithOptions(RenderOptions{
			SkillsDir:           absSkills,
			CritiqueProfilesDir: profilesDir,
			Fixture:             fx,
			Worktree:            wsDir,
			Scratch:             scDir,
			Mode:                mode,
			DisableCards:        opts.DisableCards,
		})
		if err != nil {
			return EvalManifest{}, fmt.Errorf("render prompt for %s (%s): %w", slot, fx.ID, err)
		}
		if err := os.WriteFile(prPath, []byte(promptText), 0o644); err != nil {
			return EvalManifest{}, fmt.Errorf("write %s: %w", prPath, err)
		}

		entries = append(entries, ManifestEntry{
			Slot:          slot,
			PromptFile:    promptName,
			WorkspaceDir:  wsDir,
			ScratchDir:    scDir,
			PromptPath:    prPath,
			FixtureID:     fx.ID,
			Surface:       fx.Surface,
			CleanControl:  fx.CleanControl,
			SuiteCommand:  fx.SuiteCommand,
			BaitNotes:     fx.BaitNotes,
			SeededDefects: fx.SeededDefects,
		})
	}

	manifestPath := filepath.Join(absOut, "manifest.json")
	manifest := EvalManifest{
		Mode:          mode,
		Suite:         suite,
		SkillsDir:     absSkills,
		CardsDisabled: opts.DisableCards,
		ManifestPath:  manifestPath,
		Entries:       entries,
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
