package critique

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	supercode "github.com/alepar/super-code"
	"github.com/alepar/super-code/go/superauto"
	"github.com/alepar/super/prompttmpl"
	"github.com/alepar/super/wf"
)

func productCritiqueSchema() prompttmpl.Schema {
	return prompttmpl.Schema{Inputs: map[string]prompttmpl.Field{
		"ROUND":                   {Type: &prompttmpl.Type{Kind: prompttmpl.Label}},
		"CRITIQUE_MODE":           {Type: &prompttmpl.Type{Kind: prompttmpl.Enum, Values: []string{"quick", "standard", "deep"}}},
		"GOAL":                    {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}},
		"NFR":                     {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}, Optional: true},
		"REQUIREMENT_CHECKLIST":   {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}, Optional: true},
		"WORKTREE":                {Type: &prompttmpl.Type{Kind: prompttmpl.Path}},
		"BRANCH":                  {Type: &prompttmpl.Type{Kind: prompttmpl.Branch}},
		"SPEC_PATH":               {Type: &prompttmpl.Type{Kind: prompttmpl.Path}},
		"SUITE_COMMAND":           {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}},
		"BUILD_COMMAND":           {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}, Optional: true},
		"PRIOR_SUMMARY":           {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}, Optional: true},
		"PRIOR_DEFECTS":           {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}, Optional: true},
		"PRIOR_FIX_SUMMARY":       {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}, Optional: true},
		"SCENARIO_REPLAY_RESULTS": {Type: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}, Optional: true},
		"CRITIQUE_PROFILES_DIR":   {Type: &prompttmpl.Type{Kind: prompttmpl.Path}, Optional: true},
		"lastRefusal":             {Type: &prompttmpl.Type{Kind: prompttmpl.List, Elem: &prompttmpl.Type{Kind: prompttmpl.UntrustedText}}, Optional: true},
		"MODEL_CLASS":             {Type: &prompttmpl.Type{Kind: prompttmpl.Enum, Values: []string{"compact", "standard"}}},
		"FORKED":                  {Type: &prompttmpl.Type{Kind: prompttmpl.Flag}},
		"SCRATCH":                 {Type: &prompttmpl.Type{Kind: prompttmpl.Path}},
	}}
}

// RenderOptions configures RenderPromptWithOptions.
// When SkillsDir is empty, templates and surface hazard cards are read from
// embedded supercode.AssetsFS.
type RenderOptions struct {
	SkillsDir           string
	CritiqueProfilesDir string
	Fixture             Fixture
	Worktree            string
	Scratch             string
	Mode                string
	DisableCards        bool
}

// RenderPrompt renders skillsDir/super-code/product-critique-prompt.tmpl.md for
// fx using prompttmpl and the real superauto ProductCritique schema and output
// contract.
func RenderPrompt(skillsDir string, fx Fixture, worktree, scratch, mode string) (string, error) {
	return RenderPromptWithOptions(RenderOptions{
		SkillsDir: skillsDir,
		Fixture:   fx,
		Worktree:  worktree,
		Scratch:   scratch,
		Mode:      mode,
	})
}

// RenderPromptWithOptions renders super-code/product-critique-prompt.tmpl.md
// from opts.SkillsDir (or embedded supercode.AssetsFS when empty) with optional
// surface hazard card ablation (DisableCards).
func RenderPromptWithOptions(opts RenderOptions) (string, error) {
	skillsDir := strings.TrimSpace(opts.SkillsDir)
	fx := opts.Fixture
	worktree := opts.Worktree
	scratch := opts.Scratch
	mode := opts.Mode

	switch mode {
	case "quick", "standard", "deep":
	default:
		return "", fmt.Errorf("unsupported critique mode %q (want quick, standard, or deep)", mode)
	}
	if strings.TrimSpace(worktree) == "" {
		return "", fmt.Errorf("worktree is required")
	}
	if strings.TrimSpace(scratch) == "" {
		return "", fmt.Errorf("scratch is required")
	}

	sources, err := loadCritiqueTemplates(skillsDir)
	if err != nil {
		return "", err
	}
	set, parseProbs := prompttmpl.Parse(sources)
	if len(parseProbs) > 0 {
		return "", fmt.Errorf("prompttmpl parse: %v", parseProbs)
	}
	schema := productCritiqueSchema()
	const entryFile = "super-code/product-critique-prompt.tmpl.md"
	prog, checkProbs := set.Check(prompttmpl.Entry{File: entryFile}, schema)
	if len(checkProbs) > 0 {
		return "", fmt.Errorf("prompttmpl check %s: %v", entryFile, checkProbs)
	}

	specRel := strings.TrimSpace(fx.SpecPath)
	if specRel == "" {
		specRel = "SPEC.md"
	}
	specPath := filepath.Join(worktree, specRel)

	suiteCmd := strings.TrimSpace(fx.SuiteCommand)
	if suiteCmd == "" {
		suiteCmd = "true"
	}

	vals := prompttmpl.Values{
		"ROUND":         mustJSON("1"),
		"CRITIQUE_MODE": mustJSON(mode),
		"GOAL":          mustJSON(fx.Goal),
		"WORKTREE":      mustJSON(worktree),
		"BRANCH":        mustJSON("main"),
		"SPEC_PATH":     mustJSON(specPath),
		"SUITE_COMMAND": mustJSON(suiteCmd),
		"MODEL_CLASS":   mustJSON("standard"),
		"FORKED":        mustJSON(false),
		"SCRATCH":       mustJSON(scratch),
	}
	if strings.TrimSpace(fx.NFR) != "" {
		vals["NFR"] = mustJSON(fx.NFR)
	}
	if strings.TrimSpace(fx.RequirementChecklist) != "" {
		vals["REQUIREMENT_CHECKLIST"] = mustJSON(fx.RequirementChecklist)
	}
	if strings.TrimSpace(fx.BuildCommand) != "" {
		vals["BUILD_COMMAND"] = mustJSON(fx.BuildCommand)
	}
	if !opts.DisableCards {
		switch {
		case strings.TrimSpace(opts.CritiqueProfilesDir) != "":
			vals["CRITIQUE_PROFILES_DIR"] = mustJSON(opts.CritiqueProfilesDir)
		case skillsDir != "":
			profilesDir := filepath.Join(skillsDir, "super-code", "critique-profiles")
			if info, err := os.Stat(profilesDir); err == nil && info.IsDir() {
				vals["CRITIQUE_PROFILES_DIR"] = mustJSON(profilesDir)
			}
		default:
			profilesDir := filepath.Join(scratch, "critique-profiles")
			if info, err := os.Stat(scratch); err == nil && info.IsDir() {
				if err := materializeEmbeddedCritiqueProfiles(profilesDir); err != nil {
					return "", err
				}
			}
			vals["CRITIQUE_PROFILES_DIR"] = mustJSON(profilesDir)
		}
	}

	res, err := prog.Render(vals, prompttmpl.Target{})
	if err != nil {
		return "", fmt.Errorf("prompttmpl render: %w", err)
	}

	contractSchema := wf.OutputSchemaFor[superauto.ProductCritiqueOutput](superauto.SuperCode())
	var out strings.Builder
	for _, part := range res.Parts {
		if part.Slot.Kind == 0 {
			out.WriteString(part.Text)
			continue
		}
		switch part.Slot.Kind {
		case prompttmpl.ContractSlot:
			out.WriteString("## Output Contract\n\nWrite JSON matching this contract.\n\n```json\n")
			out.Write(contractSchema)
			out.WriteString("\n```")
		case prompttmpl.InputsSlot:
			inputsBlock, err := formatUnusedInputs(schema, vals, res.UnusedInputs)
			if err != nil {
				return "", err
			}
			out.WriteString(inputsBlock)
		case prompttmpl.SubmissionSlot:
			fmt.Fprintf(&out, "## Submission\n\nWork in %s. Use paths under it for every file you read or exercise, place all temporary files and captures in %s, and leave `git status` in %s empty.\n\nReturn your final result as a single JSON object matching the Output Contract above.",
				worktree, scratch, worktree)
		}
	}
	rendered := out.String()
	if !strings.HasSuffix(rendered, "\n") {
		rendered += "\n"
	}
	return rendered, nil
}

func embeddedSkillsFS() (fs.FS, error) {
	return fs.Sub(supercode.AssetsFS, "skills")
}

func materializeEmbeddedCritiqueProfiles(dstDir string) error {
	skillsFS, err := embeddedSkillsFS()
	if err != nil {
		return fmt.Errorf("sub embedded skills fs: %w", err)
	}
	entries, err := fs.ReadDir(skillsFS, "super-code/critique-profiles")
	if err != nil {
		return fmt.Errorf("read embedded critique-profiles: %w", err)
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dstDir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := fs.ReadFile(skillsFS, path.Join("super-code/critique-profiles", e.Name()))
		if err != nil {
			return fmt.Errorf("read embedded profile %s: %w", e.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(dstDir, e.Name()), raw, 0o644); err != nil {
			return fmt.Errorf("write profile %s: %w", e.Name(), err)
		}
	}
	return nil
}

func loadCritiqueTemplates(skillsDir string) (map[string]string, error) {
	if strings.TrimSpace(skillsDir) == "" {
		skillsFS, err := embeddedSkillsFS()
		if err != nil {
			return nil, fmt.Errorf("sub embedded skills fs: %w", err)
		}
		return loadCritiqueTemplatesFS(skillsFS, "embedded supercode.AssetsFS/skills")
	}
	return loadCritiqueTemplatesFS(os.DirFS(skillsDir), skillsDir)
}

func loadCritiqueTemplatesFS(skillsFS fs.FS, label string) (map[string]string, error) {
	sources := make(map[string]string)
	scratchRaw, err := fs.ReadFile(skillsFS, "scratch.tmpl.md")
	if err != nil {
		return nil, fmt.Errorf("read scratch.tmpl.md: %w", err)
	}
	sources["scratch.tmpl.md"] = string(scratchRaw)

	err = fs.WalkDir(skillsFS, "super-code", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".tmpl.md") {
			return nil
		}
		raw, err := fs.ReadFile(skillsFS, p)
		if err != nil {
			return err
		}
		sources[p] = string(raw)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("load super-code templates: %w", err)
	}
	if _, ok := sources["super-code/product-critique-prompt.tmpl.md"]; !ok {
		return nil, fmt.Errorf("missing super-code/product-critique-prompt.tmpl.md under %s", label)
	}
	return sources, nil
}

func formatUnusedInputs(schema prompttmpl.Schema, vals prompttmpl.Values, names []string) (string, error) {
	var b strings.Builder
	for _, name := range names {
		field := schema.Inputs[name]
		if field.OmitFromInputs {
			continue
		}
		raw, ok := vals[name]
		if !ok {
			if field.Optional {
				continue
			}
			return "", fmt.Errorf("missing required unused input %q", name)
		}
		text, err := prompttmpl.FormatInput(field, raw)
		if err != nil {
			return "", fmt.Errorf("format input %q: %w", name, err)
		}
		if b.Len() == 0 {
			b.WriteString("## Inputs\n")
		}
		fmt.Fprintf(&b, "\n### %s\n\n%s\n", name, text)
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}
