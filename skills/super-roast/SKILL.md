---
name: super-roast
description: Use when running an adversarial multi-lane review of a design doc, spec, branch, PR or commit range through this plugin's skills/super-code/scripts/super-code workflow launcher (entry superroast), which auto-builds and caches the super-code binary with the pinned super engine on first use. Not for prose-style editing, explaining what code does, or building features (use super-code). Runs parallel scouts, dedupe, per-finding wf.SpawnGraph judge panels and a calibrated reporter in SQLite run.db using read-only git, never committing or pushing.
---

# super-roast (workflow binary)

## What this run does
An unattended adversarial review run in this repo's workspace. The launcher `<plugin-root>/skills/super-code/scripts/super-code` auto-builds and caches the `super-code` binary with the pinned `super` engine version on first use. Follow its `next`, which can block for minutes while units work (do not write wait loops). Run each printed line verbatim: a `cd` to the run root, then the plain command — no loops, command substitution, variable expansion or shell -c. Live review state — shared context prebundling/exploration, parallel multi-lens scouts, dedupe, per-finding `wf.SpawnGraph` judge panels (`ground-and-refute` or `reproduce-or-ground` in `standard`; `ground`, `reproduce`, and `refute` tiebreak in `deep`), and deterministic report assembly — lives in SQLite `run.db`; `bd` is never touched. Units, started with the harness's subagent tool, run the `wf prompt`, `validate`, `done` and `failed` lines their prompts print and inspect the target read-only (`git status`, `diff`, `log`, `show`, plus web doc verification and whatever MCP servers the session exposes on design roasts and `deep` PR roasts, constrained to read-only by prompt rule) to return verified findings. The run never commits, pushes, mutates the tracker, touches files outside the repo, changes permissions or settings, or starts other agent CLIs except via the `spawn` command `next` prints.

## When to use
- A design doc, spec or RFC needs an adversarial multi-lane review before implementation (`mode=design`).
- A change, branch or `<base>..<head>` range needs adversarial code review before merge (`mode=pr`).
- Not for prose-style review, explaining code, or implementing features (use super-code).

## Start
Run from the repo root (`<plugin-root>` is the directory above `skills/super-roast`), with one of:

    <plugin-root>/skills/super-code/scripts/super-code run superroast --state-dir .super-code/state/superroast \
      --workspace . --param mode=design --param target=<doc path>

    <plugin-root>/skills/super-code/scripts/super-code run superroast --state-dir .super-code/state/superroast \
      --workspace . --param mode=pr --param target=<base>..<head>

For `mode=pr`, a bare branch name as `target` is diffed against `base` (default: current branch). For `mode=design`, pass optional `--param goal='<text or @path>'` so `yagni` checks weigh proposed mechanisms against the original user goal. Add optional `--param profile='<text>'` (for example `'internal single-operator CLI'`) to calibrate judge blast-radius severity and record `profile:` in the report header.

## Options
- `--param k=v` overrides defaults; `<plugin-root>/skills/super-code/scripts/super-code run --help superroast` lists every param, default and source.
- `--param depth=quick|standard|deep` (default `standard`; `quick`: bundled multi-lens scouts + dedupe only, skip judging; `standard`: bundled scouts + 1-judge verification — `ground-and-refute` in design mode, `reproduce-or-ground` in PR mode; `deep`: bundled scouts + 3-seat 2-then-1 `ground`/`reproduce`/`refute` panel).
- `--param goal='<text>'` (or `@<path>`; design mode original user goal), `--param profile='<text>'` (calibrates judge blast-radius severity), `--param nfr='<text or @path>'` (NFRs for materiality and severity).
- `--param design-research=on|off` (default `on` when `mode=design` and `depth` is not `quick`, `off` otherwise; enables roast-time counter-spikes and research records — judges may still fetch external docs) and `--param spike-cap=N` (`0..6`, default `2`; `0` disables spikes).
- `--param min-severity=blocking|should-fix|nit` (default `should-fix`). `--param judge-cap=<1..100>` (default `100`).
- Models & profiles: `<plugin-root>/skills/super-code/scripts/super-code models superroast` (`--json`) and `profiles` (`--json`; `--show <name> --workflow superroast` prints what one sets). Profile files are merged, each above the one before: shared `~/.config/super/profiles.toml`, `.super/profiles.toml`, super-code's built-ins, then its own `~/.config/super/super-code/profiles.toml` and `.super/super-code/profiles.toml`; flags are above all. None is a default. The built-in `multi-frontier` sets nothing for `superroast`; `--profile review` runs headless children in a read-only sandbox, from which Codex children may not be able to report (seen only by running a child's command under `codex sandbox -P :read-only`, Codex 0.179.0, not with an engine-launched child). Repeatable `--model-map` routes tiers or `@<label>[+<label>...]` tag combinations (e.g. `@roast+design+scout=fable`, `@roast+code.harness=codex`; most tags wins, then order).
- `--options <file>` (JSON) overrides option defaults; `"scouts": "both"` also runs each scout lane on the other model family via the `spawn` command `next` prints (`wf status` diagnoses unavailable families). Runtime assets are embedded in the self-contained binary (`assets extract --out <dir>` extracts them; pass `--assets <dir>` only to override them in warning mode).

## Follow next
Run `<plugin-root>/skills/super-code/scripts/super-code next --state-dir .super-code/state/superroast` and follow its bootstrap verbatim. If a harness or provider concurrency cap `<k>` applies, pass `--children <k>` on every `next`. The workflow decides when a phase or the run is over, not you: keep running `next` and starting offered children before anything else until `next` prints its ended line (exit 7). Stop for a person only when `wf next` explicitly requires one for a gate, manual verification, or a retry-or-stop halt; relay choices and wait for their reply. Settle verification assigned to you and route open tradeoffs through finding handling.

## Harness notes
- The engine resolves each child's session, agent ID and transcript from its claim token; never pass `--session`, `--agent` or `--transcript`.
- Spawn each child with the printed `Agent(...)` call unchanged (`subagent_type: general-purpose` on Claude Code; none on Codex).
- `mode=design` (and `deep` `mode=pr`) exposes whatever MCP servers the session has (read-only external use is a prompt rule, not a sandbox). `--headless-mcp none` disables MCPs for headless children only (in-session runs inherit host session MCPs), but a Codex child still lists the account's connector apps (server `codex_apps`); in `--headless` runs, pass `--headless-skip-mcp-check` (or `skip_mcp_check = true` in profiles) when unauthenticated ambient MCP servers block startup.

## Resume
After an interruption, compaction or crash, run the same `next --state-dir .super-code/state/superroast` command and follow its bootstrap. Never start a different run in an occupied state dir; for an ended run, use its printed `resume` line to start a successor.

## Where state lives
- Status & usage: `<plugin-root>/skills/super-code/scripts/super-code wf status --state-dir .super-code/state/superroast` (`--json`), `wf usage --run-id <id> [--json]`.
- Live run state & journal (`run.db`): `.super-code/state/superroast/runs/<run id>/`.
- Report (`roast-<mode>-1.md`) and coordinator notes (`{records}/coordinator/`): the run's `records/` directory beside its journal, never in a harness scratchpad.
