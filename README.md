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
- **Cross-harness routing when you ask for it.** A run stays on the harness you start it from. With `--profile multi-frontier`, Antigravity (`agy`) designs and codes, Claude Code roasts the design, and Codex roasts the code and critiques the product. Change any of it in a `profiles.toml` (see [Profiles](#profiles--headless-runs)).

## Prerequisites

- **Go 1.26+** on `PATH` (used automatically on first run to compile and cache the versioned `super-code` binary and its pinned [`alepar/super`](https://github.com/alepar/super) engine).
- **Git** repository with an active branch.
- **Claude Code** or **Codex** (primary supported harnesses; additional harness manifests are also shipped below).
- Only for `--profile multi-frontier`: the `agy` (1.6.0 or newer), `claude` and `codex` CLIs, each logged in with a subscription.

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

## Profiles & headless runs

A profile says which harness, models, parameters and sandbox a run uses. With none, every agent is a subagent of the session you run in, on the model its step's tier picks there. super-code ships three, and uses one only when you name it:

| Profile | What it does |
|---|---|
| `multi-frontier` | `/super-code`: `agy` designs and codes, `claude` deep-roasts the design, `codex` quick-roasts the code and deep-critiques the product. `/super-roast` keeps its own defaults |
| `multi-frontier-standard` | The same routing with a standard design roast and product critique |
| `review` | Headless children run in a read-only sandbox; meant for `/super-roast`. Codex children may not be able to report from it: under `codex sandbox -P :read-only` (Codex 0.179.0), the command a child reads its task with could not open the run's lock file. Not tried with a child the engine launched |

The built-ins name harnesses, not models: each step's tier picks the current model.

**Use one** for a run with `--profile multi-frontier`. To make it yours, set `default = "multi-frontier"` in `~/.config/super/super-code/profiles.toml`; `--no-profile` then turns it off for one run.

**What `multi-frontier` needs.** Every `/super-code` agent becomes a headless child of one of the three CLIs, so all three must be installed and logged in with a subscription (`--subscription-only=false`, on each run, allows any other login). A missing one does not stop the run from starting: it stops the first step sent to it, with the cause. From a Codex session, Codex must also be allowed to start those children outside its sandbox: the first step stops until you run the `super-code setup-codex-rules` command it prints. Unless a profile sets `sandbox`, headless children run unsandboxed and without permission prompts.

Inspect models, `@label` tags and profiles via the launcher:

```bash
<plugin-root>/skills/super-code/scripts/super-code models supercode
<plugin-root>/skills/super-code/scripts/super-code profiles
<plugin-root>/skills/super-code/scripts/super-code profiles --show multi-frontier --workflow supercode
```

**Your own settings.** Every file that exists is merged, field by field, each above the one before it:

1. `~/.config/super/profiles.toml`: yours, shared by every `super` workflow
2. `.super/profiles.toml`: the repository's, shared by every `super` workflow
3. super-code's built-in profiles
4. `~/.config/super/super-code/profiles.toml`: yours, for super-code
5. `.super/super-code/profiles.toml`: the repository's, for super-code
6. command-line flags

So `sandbox` set in the shared file reaches `multi-frontier`, which leaves it unset, and not `review`, which sets it. To change a built-in, write a small profile in one of super-code's own files that names it as its `base` (the shared files cannot see the built-ins):

```toml
# ~/.config/super/super-code/profiles.toml
[profiles.multi-frontier]
base = "multi-frontier"            # without base, this would replace the built-in

[profiles.multi-frontier.headless]
max_concurrent_forks = 4
```

[`docs/profiles.example.toml`](docs/profiles.example.toml) has more: a Claude and Codex pair, a browser for the critique, and model pins by tag combination. `@<label>[+<label>...]` rules match steps carrying every listed atomic tag (`design`, `code`, `critique`, `orient`, `roast`, `oracle`, `verify`, `explore`, `scout`, `dedupe`, `judge` — e.g. `@roast+design.harness=claude`, `@roast+code.harness=codex`, `@roast+design+scout=fable`); the matching rule with the most tags wins, breaking ties by list and layer order. Put workflow `@label` rules under `[profiles.<name>.workflows.supercode]` (or `.superroast`): a run refuses any tag or combination its entry does not declare (`super-code models superroast` lists its own). `XDG_CONFIG_HOME` replaces `~/.config` when set.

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
