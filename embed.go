// Package supercode holds the compile-time assets and version metadata for the
// super-code binary, keeping every build self-contained and immune to checkout
// drift after compilation.
package supercode

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed package.json
var packageJSON []byte

// Version is the semantic version embedded from package.json at compile time so
// runs record the binary's own version regardless of external checkouts.
var Version = mustVersion(packageJSON)

// AssetsFS holds the runtime prompt templates, critique hazard cards, helper
// scripts, and driver SKILL.md files embedded at compile time so workflow runs
// and installs never depend on a live source checkout.
//
//go:embed skills/scratch.tmpl.md
//go:embed skills/super-code/*.tmpl.md
//go:embed skills/super-code/critique-profiles/*.md
//go:embed skills/super-code/scripts/handoff
//go:embed skills/super-code/scripts/stop-run-processes
//go:embed skills/super-code/SKILL.md
//go:embed skills/super-roast/*.tmpl.md
//go:embed skills/super-roast/SKILL.md
var AssetsFS embed.FS

func mustVersion(raw []byte) string {
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		panic(fmt.Sprintf("supercode: malformed embedded package.json: %v", err))
	}
	v := strings.TrimSpace(pkg.Version)
	if v == "" {
		panic("supercode: embedded package.json has empty version")
	}
	return v
}
