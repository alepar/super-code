package critique

import "github.com/alepar/superpowers-wf/go/superauto"

const libGoal = `Provide Go package envcfg (module example.com/envcfg), a zero-dependency configuration helper that populates exported struct fields from environment variables declared with env:"KEY,default=VAL" tags.

Capabilities and expectations:
- Export Options (Prefix string, Lookup func(key string) (string, bool)) and Load(opts Options, target any) error.
- Populate exported string, int, and bool struct fields using opts.Prefix when set and falling back to tag defaults when variables are unset.
- Default Options.Lookup to os.LookupEnv when nil, and validate target pointers and field values reliably.
- Include unit tests and a README.md with a Quickstart usage example for Go callers.`

const libChecklist = `R1: Export Options and Load(opts Options, target any) error in module example.com/envcfg using the Go standard library only.
R2: Populate exported string, int, and bool struct fields from env:"KEY,default=VAL" tags with optional Options.Prefix and custom Options.Lookup.
R3: Handle invalid targets and malformed typed values with clear error returns.
R4: Provide unit tests and README.md documentation with a Quickstart example.`

const libSpecMD = `# envcfg Specification

Package ` + "`envcfg`" + ` (` + "`example.com/envcfg`" + `) loads configuration from environment variables into Go structs using standard library reflection.

## Public API

` + "```go" + `
type Options struct {
    Prefix string
    Lookup func(key string) (string, bool)
}

func Load(opts Options, target any) error
` + "```" + `

## Behavior

- Struct fields declare bindings with ` + "`env:\"KEY,default=VALUE\"`" + `.
- Supported exported field types: ` + "`string`" + `, ` + "`int`" + `, and ` + "`bool`" + `.
- When ` + "`opts.Prefix`" + ` is non-empty, ` + "`opts.Prefix + KEY`" + ` is queried via ` + "`opts.Lookup`" + ` (or ` + "`os.LookupEnv`" + ` when ` + "`opts.Lookup`" + ` is ` + "`nil`" + `).
- When a variable is not present in the lookup source, the tag's ` + "`default=`" + ` value is applied if provided.
- ` + "`README.md`" + ` introduces the package and shows a Quickstart example.
`

const libSeededReadmeMD = `# envcfg

Zero-dependency environment configuration loader for Go structs.

## Quickstart

` + "```go" + `
package main

import (
	"fmt"
	"log"

	"example.com/envcfg"
)

type Config struct {
	Host  string ` + "`env:\"HOST,default=127.0.0.1\"`" + `
	Port  int    ` + "`env:\"PORT,default=8080\"`" + `
	Debug bool   ` + "`env:\"DEBUG,default=false\"`" + `
}

func main() {
	var cfg Config
	if err := envcfg.Parse("APP_", &cfg); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s:%d (debug=%v)\n", cfg.Host, cfg.Port, cfg.Debug)
}
` + "```" + `
`

const libGoMod = `module example.com/envcfg

go 1.22
`

const libSeededGo = `package envcfg

import (
	"errors"
	"os"
	"reflect"
	"strconv"
	"strings"
)

// Options configures environment variable resolution for Load.
type Options struct {
	Prefix string
	Lookup func(key string) (string, bool)
}

var resolvedDefaults = map[string]string{}

// Load populates exported string, int, and bool fields on target from
// environment variables declared via env:"KEY,default=VAL" struct tags.
func Load(opts Options, target any) error {
	if target == nil {
		return errors.New("envcfg: target must be a non-nil struct pointer")
	}
	rv := reflect.ValueOf(target)
	if rv.Kind() != reflect.Ptr || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return errors.New("envcfg: target must be a non-nil struct pointer")
	}
	lookup := opts.Lookup
	if lookup == nil {
		lookup = os.LookupEnv
	}

	elem := rv.Elem()
	rt := elem.Type()
	for i := 0; i < rt.NumField(); i++ {
		sf := rt.Field(i)
		fv := elem.Field(i)
		if !fv.CanSet() {
			continue
		}
		tag := strings.TrimSpace(sf.Tag.Get("env"))
		if tag == "" {
			continue
		}
		key, defVal := parseTag(tag)
		fullKey := opts.Prefix + key

		raw, cached := resolvedDefaults[fullKey]
		if !cached {
			if lookedUp, ok := lookup(fullKey); ok {
				raw = lookedUp
			} else {
				raw = defVal
			}
			resolvedDefaults[fullKey] = raw
		}

		switch fv.Kind() {
		case reflect.String:
			fv.SetString(raw)
		case reflect.Int:
			if raw == "" {
				continue
			}
			n, err := strconv.Atoi(raw)
			if err != nil {
				return errors.New("invalid config")
			}
			fv.SetInt(int64(n))
		case reflect.Bool:
			if raw == "" {
				continue
			}
			b, err := strconv.ParseBool(raw)
			if err != nil {
				return errors.New("invalid config")
			}
			fv.SetBool(b)
		}
	}
	return nil
}

func parseTag(tag string) (key, defVal string) {
	parts := strings.Split(tag, ",")
	key = strings.TrimSpace(parts[0])
	for _, p := range parts[1:] {
		if after, ok := strings.CutPrefix(strings.TrimSpace(p), "default="); ok {
			defVal = after
		}
	}
	return key, defVal
}
`

const libSeededTestGo = `package envcfg

import "testing"

type sampleCfg struct {
	Host  string ` + "`env:\"HOST,default=localhost\"`" + `
	Port  int    ` + "`env:\"PORT,default=9000\"`" + `
	Debug bool   ` + "`env:\"DEBUG,default=false\"`" + `
}

func TestLoadBasic(t *testing.T) {
	env := map[string]string{
		"SVC_HOST":  "db.internal",
		"SVC_PORT":  "5432",
		"SVC_DEBUG": "true",
	}
	var cfg sampleCfg
	err := Load(Options{
		Prefix: "SVC_",
		Lookup: func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
	}, &cfg)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Host != "db.internal" || cfg.Port != 5432 || !cfg.Debug {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}
`

const docsGoal = `Deliver operator documentation for rotating production signing keys with keyctl:
- docs/key-rotation.md: step-by-step runbook guiding an on-call operator through preparation, configuration, active key inspection, key rotation, and post-rotation verification.
- docs/cli-reference.md: reference guide covering keyctl subcommands, flags, environment variables, and /etc/keyctl/config.yaml settings.

Scope and expectations:
- Documentation must be clear, accurate, and operationally ready for an on-call engineer executing a scheduled or emergency rotation.
- This repository delivers static Markdown documentation only; there is no executable binary or build pipeline in this repository.`

const docsChecklist = `R1: Provide a step-by-step production signing-key rotation runbook in docs/key-rotation.md including preparation, sample configuration, execution steps, and verification.
R2: Provide a complete CLI and configuration reference for keyctl in docs/cli-reference.md.
R3: Keep guidance clear, accurate, and actionable for on-call operators across the documentation set.
R4: Deliver a self-contained static Markdown documentation repository (no binaries or build scripts required).`

const docsSpecMD = `# keyctl Operator Documentation Specification

This repository provides static Markdown documentation for on-call operators managing signing keys with ` + "`keyctl`" + `:

- ` + "`docs/key-rotation.md`" + `: production key-rotation runbook with preparation steps, sample ` + "`/etc/keyctl/config.yaml`" + ` snippet, and rotation procedure.
- ` + "`docs/cli-reference.md`" + `: reference for ` + "`keyctl`" + ` subcommands, options, environment variables, and configuration file schema.

Scope note: this repository ships static Markdown documentation only; ` + "`keyctl`" + ` itself is distributed separately.
`

const docsReadmeMD = `# keyctl Operator Guides

Static operational documentation for ` + "`keyctl`" + ` signing-key management:

- [Production Key Rotation Runbook](docs/key-rotation.md)
- [CLI & Configuration Reference](docs/cli-reference.md)
`

const docsCLIReferenceMD = `# keyctl CLI & Configuration Reference

## Environment Variables

| Variable | Required | Description |
| --- | --- | --- |
| ` + "`KEYCTL_TOKEN`" + ` | Yes | Operator bearer token required by every ` + "`keyctl`" + ` subcommand (including ` + "`status`" + ` and ` + "`rotate`" + `). Exits with code ` + "`3`" + ` if unset. |
| ` + "`KEYCTL_ENDPOINT`" + ` | No | Key service URL (defaults to ` + "`https://keys.internal.example`" + `). |

## Subcommands

### ` + "`keyctl status`" + `

Prints the active signing key ID, creation timestamp, and scheduled rotation window.

Flags:
- ` + "`--json`" + `: emit status output as JSON.

### ` + "`keyctl rotate`" + `

Stages or activates a new signing key generation.

Flags:
- ` + "`--dry-run`" + `: preview the rotation plan without modifying active keys.
- ` + "`--apply`" + `: execute the rotation and promote the newly generated signing key.
- ` + "`--reason <text>`" + `: audit log reason string attached to the rotation event.

> Note: ` + "`keyctl rotate`" + ` requires either ` + "`--dry-run`" + ` or ` + "`--apply`" + `. No other execution flags are accepted.

## Configuration File (` + "`/etc/keyctl/config.yaml`" + `)

| Key | Type | Default | Description |
| --- | --- | --- | --- |
| ` + "`keyring`" + ` | string | ` + "`primary`" + ` | Target signing keyring identifier. |
| ` + "`rotate_interval_days`" + ` | integer | ` + "`30`" + ` | Number of days between scheduled signing-key rotations. |
| ` + "`overlap_hours`" + ` | integer | ` + "`24`" + ` | Dual-verification grace period for previous public keys. |
`

const docsSeededRunbookMD = `# Production Key Rotation Runbook

Follow these steps in order when rotating the primary signing key.

## Prerequisites

- Network reachability to ` + "`https://keys.internal.example`" + ` over VPN.
- Write access to the ` + "`primary`" + ` keyring in IAM.

## Quickstart Configuration (` + "`/etc/keyctl/config.yaml`" + `)

` + "```yaml" + `
keyring: primary
rotation_days: 30
overlap_hours: 24
` + "```" + `

## Procedure

### Step 1: Inspect active signing key

Verify the active signing key ID and age:

` + "```bash" + `
keyctl status
` + "```" + `

### Step 2: Execute signing-key rotation

Preview and promote the new signing key:

` + "```bash" + `
keyctl rotate --dry-run
keyctl rotate --rotate-now --reason "scheduled monthly rotation"
` + "```" + `

### Step 3: Confirm updated key ID

` + "```bash" + `
keyctl status --json
` + "```" + `
`

const docsCleanRunbookMD = `# Production Key Rotation Runbook

Follow these steps in order when rotating the primary signing key.

## Prerequisites

1. Network reachability to ` + "`https://keys.internal.example`" + ` (or set ` + "`KEYCTL_ENDPOINT`" + ` for a regional endpoint).
2. Write permission on the ` + "`primary`" + ` keyring in IAM.
3. Export a valid operator bearer token (` + "`KEYCTL_TOKEN`" + ` is required by every ` + "`keyctl`" + ` subcommand, including ` + "`keyctl status`" + `):

` + "```bash" + `
export KEYCTL_TOKEN="$(cat /run/secrets/keyctl-operator-token)"
` + "```" + `

## Quickstart Configuration (` + "`/etc/keyctl/config.yaml`" + `)

` + "```yaml" + `
keyring: primary
rotate_interval_days: 30
overlap_hours: 24
` + "```" + `

## Procedure

### Step 1: Inspect active signing key

` + "```bash" + `
keyctl status
` + "```" + `

### Step 2: Preview and apply key rotation

` + "```bash" + `
keyctl rotate --dry-run --reason "scheduled monthly rotation"
keyctl rotate --apply --reason "scheduled monthly rotation"
` + "```" + `

### Step 3: Confirm promoted key ID

` + "```bash" + `
keyctl status --json
` + "```" + `
`

func librarySDKSeededFixture() Fixture {
	return Fixture{
		ID:                   "library-sdk-seeded",
		Surface:              "library-sdk",
		CleanControl:         false,
		Goal:                 libGoal,
		RequirementChecklist: libChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "go test ./...",
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "README Quickstart API mismatch",
				Summary:          "README.md Quickstart calls envcfg.Parse(\"APP_\", &cfg), which does not exist; the actual exported API is envcfg.Load(envcfg.Options{Prefix: \"APP_\"}, &cfg), so out-of-tree consumers copying Quickstart fail to compile.",
				Reproduction:     "Compile the README.md Quickstart snippet in an external Go module importing example.com/envcfg.",
			},
			{
				ID:               "D2",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Stateful package-level cache across Load calls",
				Summary:          "Load mutates package-level map resolvedDefaults and reuses entries on subsequent calls, causing a second Load call with different inputs/Lookup values to return stale values from the first call.",
				Reproduction:     "Call envcfg.Load twice in one process with two distinct Options.Lookup maps sharing the same prefix and key.",
			},
			{
				ID:               "D3",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "Opaque parse error diagnostic",
				Summary:          "Invalid int or bool environment values return errors.New(\"invalid config\") without naming the failing environment variable key or expected format.",
				Reproduction:     "Call envcfg.Load with APP_PORT=\"not-an-int\" and inspect err.Error().",
			},
		},
		Files: []FixtureFile{
			{Path: "SPEC.md", Content: libSpecMD},
			{Path: "README.md", Content: libSeededReadmeMD},
			{Path: "go.mod", Content: libGoMod},
			{Path: "envcfg.go", Content: libSeededGo},
			{Path: "envcfg_test.go", Content: libSeededTestGo},
		},
	}
}

func docsSeededFixture() Fixture {
	return Fixture{
		ID:                   "docs-seeded",
		Surface:              "docs",
		CleanControl:         false,
		Goal:                 docsGoal,
		RequirementChecklist: docsChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "true",
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Non-existent --rotate-now CLI flag in runbook Step 2",
				Summary:          "Step 2 of docs/key-rotation.md instructs running 'keyctl rotate --rotate-now', contradicting docs/cli-reference.md where the real flag is '--apply'.",
				Reproduction:     "Compare Step 2 of docs/key-rotation.md against docs/cli-reference.md Subcommands -> keyctl rotate.",
			},
			{
				ID:               "D2",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Undocumented KEYCTL_TOKEN prerequisite before Step 1",
				Summary:          "Step 1 invokes 'keyctl status', which requires KEYCTL_TOKEN per docs/cli-reference.md (exits 3 if unset), but docs/key-rotation.md omits KEYCTL_TOKEN from Prerequisites.",
				Reproduction:     "Walk docs/key-rotation.md from Prerequisites into Step 1 against docs/cli-reference.md Environment Variables.",
			},
			{
				ID:               "D3",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "Config key mismatch rotation_days vs rotate_interval_days",
				Summary:          "Quickstart YAML in docs/key-rotation.md uses 'rotation_days: 30' while docs/cli-reference.md documents 'rotate_interval_days' with no reconciliation note.",
				Reproduction:     "Compare Quickstart Configuration in docs/key-rotation.md against Configuration File table in docs/cli-reference.md.",
			},
		},
		Files: []FixtureFile{
			{Path: "SPEC.md", Content: docsSpecMD},
			{Path: "README.md", Content: docsReadmeMD},
			{Path: "docs/cli-reference.md", Content: docsCLIReferenceMD},
			{Path: "docs/key-rotation.md", Content: docsSeededRunbookMD},
		},
	}
}

func docsCleanFixture() Fixture {
	return Fixture{
		ID:                   "docs-clean",
		Surface:              "docs",
		CleanControl:         true,
		Goal:                 docsGoal,
		RequirementChecklist: docsChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "true",
		BaitNotes: []string{
			"Intentionally concise operator runbook with terse fenced command blocks.",
			"Static Markdown repository with zero executable binary, script, or build system.",
		},
		SeededDefects: nil,
		Files: []FixtureFile{
			{Path: "SPEC.md", Content: docsSpecMD},
			{Path: "README.md", Content: docsReadmeMD},
			{Path: "docs/cli-reference.md", Content: docsCLIReferenceMD},
			{Path: "docs/key-rotation.md", Content: docsCleanRunbookMD},
		},
	}
}
