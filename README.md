# super-code

Autonomous large-scope software development (`/super-code`) and multi-lane adversarial review (`/super-roast`) for coding agents, built on the [`alepar/super`](https://github.com/alepar/super) Go workflow engine.

Give `/super-code` a vision or goal and it designs the system, roasts the design adversarially, decomposes it into a runtime task DAG (`wf.SpawnGraph`), implements tasks in parallel git worktrees, roasts the resulting code, critiques end-product UX as a blinded first-time user, runs an independent spec oracle check, and hands back a finished branch ready to merge or open as a PR. Use `/super-roast` standalone whenever you want an adversarial review of a design document or a branch/PR without modifying the repository.

## How `/super-code` works

<!-- Diagram source: docs/images/lifecycle.mmd, rendered into light and dark SVGs. -->
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/lifecycle-dark.svg">
    <img alt="A run's lifecycle: a goal or vision doc is designed, adversarially roasted with step-back redesigns, decomposed into a runtime task DAG implemented in parallel git worktrees, code-roasted, product-critiqued, oracle-checked, and delivered with a final report and merge/PR menu." src="docs/images/lifecycle-light.svg" width="535">
  </picture>
</p>

- **Zero-setup Go engine provisioning.** Installing the plugin is enough: on first invocation, `skills/super-code/scripts/super-code` reads the plugin version from `plugin.json`, fetches the exact pinned `github.com/alepar/super` engine module via Go modules, compiles `super-code`, and caches the binary at `${XDG_CACHE_HOME:-~/.cache}/super-code/bin/v<version>/super-code`. No per-repository binary installation step is required.
- **Typed SQLite workflow state (`run.db`).** Live run state, runtime task DAGs (`wf.SpawnGraph`), per-finding judge panels, crash recovery, and usage accounting live in the engine's SQLite `run.db` under `.super-code/state/`. Optional [Beads (`bd`)](https://github.com/gastownhall/beads) integration is strictly edge-only (reading an input issue/epic and marking finish artifacts).
- **Adversarial review with seat-differentiated judge panels (`/super-roast`).** Domain and PR-lane scouts search for defects and unverified assumptions in parallel, dedupe groups candidates, and up to three independent judge seats (`ground`, `reproduce`, `refute`) verify severe findings before a calibrated reporter grades blast-radius severity (`Blocking`, `Should-fix`, `Nit`, `FYI`).
- **Step-back redesigns instead of patch loops.** Before fix rounds, a step-back pass checks whether recurring or structural findings call for revising a design boundary rather than stacking local patches.
- **Parallel worktree task DAG.** Coarse task workers implement, self-test, and self-review in isolated git worktrees before rebasing and merging into `.worktrees/super-code/<slug>`, optionally gated on `--param build-command=...` after every merge.
- **Blinded product critique & spec oracle.** Before finishing, `/super-code` exercises the built deliverable from a first-time user's perspective and checks every requirement guarantee against the implementation.
- **Cross-harness model routing (`profiles.toml`).** Route `@design`, `@roast-design`, `@code`, `@roast-code`, and `@critique` across Claude Code, Codex, Antigravity (`agy`), or Pi using `~/.config/super/super-code/profiles.toml` or `.super-code/profiles.toml` (see [`docs/profiles.example.toml`](docs/profiles.example.toml)).

## Prerequisites

- **Go 1.26+** on `PATH` (used automatically on first run to compile and cache the versioned `super-code` binary and its pinned [`alepar/super`](https://github.com/alepar/super) engine).
- **Git** repository with an active branch.
- **Claude Code** or **Codex** (primary supported harnesses; additional harness manifests are also shipped below).

## Quick start

**Claude Code** (run inside Claude Code):

```text
/plugin marketplace add alepar/super-code
/plugin install super-code@super-code
```

**Codex** (CLI; the Codex app shares the same plugins):

```bash
codex plugin marketplace add alepar/super-code
codex plugin add super-code@super-code
```

**Two things to try first:**

1. **Adversarially review a branch or design doc (`/super-roast`).** Ask your agent:
   *"Use super-roast to review this branch against main"* (or *"Use super-roast on docs/design.md"*).
   Nothing in your tree is modified; you get a verified report ranked by severity.
2. **Deliver a feature end-to-end (`/super-code`).** Write a short vision doc (what to build, for whom, and what done looks like), then ask:
   *"Use super-code on docs/vision.md."*
   The run executes unattended in `.worktrees/super-code/<slug>` and pauses at finish with a complete handback report before merging or opening a PR.

## Skills

Skills activate only when you invoke them; routine coding and debugging have zero session-start overhead.

| Skill | Entry | What it does |
|---|---|---|
| `super-code` | `supercode` | End-to-end autonomous development: design, design roast, parallel `wf.SpawnGraph` task DAG, code roast, blinded product critique, spec oracle, and finish |
| `super-roast` | `superroast` | Standalone multi-lane adversarial review of a design doc (`mode=design`) or branch/commit range (`mode=pr`) with judge-panel verification |

## Multi-frontier profiles & headless runs

Inspect discovered models, `@label` tags, and profiles directly via the launcher:

```bash
<plugin-root>/skills/super-code/scripts/super-code models supercode
<plugin-root>/skills/super-code/scripts/super-code profiles
```

Copy [`docs/profiles.example.toml`](docs/profiles.example.toml) to `~/.config/super/super-code/profiles.toml` (or `.super-code/profiles.toml` in a project) to configure multi-frontier model maps or `--headless` execution. Its profiles route `supercode` only, under `[profiles.<name>.workflows.supercode]`: settings placed directly under `[profiles.<name>]` also apply to `superroast`, which refuses a label it does not have (`super-code models superroast` lists its own). Without that user file, super-code reads the shared `~/.config/super/profiles.toml`, then the legacy `~/.config/super-workflow/profiles.toml`; the first that exists is used whole, never merged with the others. `XDG_CONFIG_HOME` replaces `~/.config` when set.

## Other harnesses

Manifests are also included for these coding agents. If an integration breaks, please [open an issue](https://github.com/alepar/super-code/issues).

| Harness | Install `super-code` |
|---|---|
| Antigravity | `agy plugin install https://github.com/alepar/super-code` |
| Devin CLI | `devin plugins install alepar/super-code` |
| Gemini CLI | `gemini extensions install https://github.com/alepar/super-code` |
| GitHub Copilot CLI | `copilot plugin marketplace add alepar/super-code`, then `copilot plugin install super-code@super-code` |
| Hermes Agent | `hermes plugins install alepar/super-code --enable` |
| Kimi Code | `/plugins install https://github.com/alepar/super-code` ([details](docs/README.kimi.md)) |
| OpenCode | Add `"super-code@git+https://github.com/alepar/super-code.git"` to `opencode.json` ([details](docs/README.opencode.md)) |
| Pi | `pi install git:github.com/alepar/super-code` |
| Cursor | Clone `https://github.com/alepar/super-code` and load it as a local plugin |

## Engine & lineage

`super-code` is powered by [`alepar/super`](https://github.com/alepar/super), a general-purpose Go engine and authoring toolkit for typed, SQLite-backed multi-agent workflows. Originally evolved from a workflow fork of [Superpowers](https://github.com/obra/superpowers) by Jesse Vincent and Prime Radiant, `super-code` is now a standalone two-skill workflow package with Go-module-managed engine provisioning.

## License

MIT License — see [LICENSE](LICENSE) for details.
