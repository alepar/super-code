---
name: super-roast
description: Use when running an adversarial multi-lane review of a design doc, spec, branch, PR or commit range through this plugin's skills/super-code/scripts/super-code workflow launcher (entry superroast), which auto-builds and caches the super-code binary with the pinned super engine on first use. Not for prose-style editing, explaining what code does, or building features (use super-code). Runs parallel scouts, dedupe, per-finding wf.SpawnGraph judge panels and a calibrated reporter in SQLite run.db using read-only git, never committing or pushing.
---

# super-roast (workflow binary)

## What this run does
An unattended adversarial review run in this repo's workspace. The launcher `<plugin-root>/skills/super-code/scripts/super-code` auto-builds and caches the `super-code` binary with the pinned `super` engine version on first use. Follow its `next`, which can block for minutes while units work (do not write wait loops). Run each printed line verbatim: a `cd` to the run root, then the plain command — no loops, command substitution, variable expansion or shell -c. Live review state — parallel parameterized scouts, dedupe, per-finding `wf.SpawnGraph` judge panels (`ground`, `reproduce`, and `refute` tiebreak), and the reporter — lives in SQLite `run.db`; `bd` is never touched. Units, started with the harness's subagent tool, run the `wf prompt`, `validate`, `done` and `failed` lines their prompts print and inspect the target read-only (`git status`, `diff`, `log`, `show`) to return verified findings. The run never commits, pushes, mutates the tracker, touches files outside the repo, changes permissions or settings, or starts other agent CLIs except via the `spawn` command `next` prints.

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

For `mode=pr`, a bare branch name as `target` is diffed against `base` (default: current branch). Add optional `--param profile='<text>'` to state the environment blast-radius profile findings are calibrated against (for example `'internal single-operator CLI'`); unset, the reporter infers one and labels it `(inferred)` vs `(supplied)`.

## Options
- `--param k=v` overrides defaults; `<plugin-root>/skills/super-code/scripts/super-code run --help superroast` lists every param, default and source.
- `--param depth=quick|standard|deep` (default `standard`; `quick`: full lane scouts + dedupe only, skip judging; `standard`: full lane scouts + 1-judge panel; `deep`: full lane scouts + 3-judge panel). `--param min-severity=blocking|should-fix|nit` (default `should-fix`). `--param judge-cap=<1..100>` (default `100`). `--param nfr='<text or @path>'` sets NFRs for materiality and severity.
- Models & profiles: `<plugin-root>/skills/super-code/scripts/super-code models superroast` (`--json`) and `profiles` (`--json`, reading `~/.config/super/profiles.toml`, legacy `~/.config/super-workflow/profiles.toml`, and `.super-code/profiles.toml`); repeatable `--model-map` routes tiers or `@<label>` tags.
- `--options <file>` (JSON) overrides option defaults; `"scouts": "both"` also runs each scout lane on the other model family via the `spawn` command `next` prints (`wf status` diagnoses unavailable families). Pass `--assets <abs path>` only when overriding the launcher's bundled assets.

## Follow next
Run `<plugin-root>/skills/super-code/scripts/super-code next --state-dir .super-code/state/superroast` and follow its bootstrap verbatim. If a harness or provider concurrency cap `<k>` applies, pass `--children <k>` on every `next`. The workflow decides when a phase or the run is over, not you: keep running `next` and starting offered children before anything else until `next` prints its ended line (exit 7). Stop for a person only when `wf next` explicitly requires one for a gate, manual verification, or a retry-or-stop halt; relay choices and wait for their reply. Settle verification assigned to you and route open tradeoffs through finding handling.

## Harness notes
- The engine resolves each child's session, agent ID and transcript from its claim token; never pass `--session`, `--agent` or `--transcript`.
- Spawn each child with the printed `Agent(...)` call unchanged (`subagent_type: general-purpose` on Claude Code; none on Codex).

## Resume
After an interruption, compaction or crash, run the same `next --state-dir .super-code/state/superroast` command and follow its bootstrap. Never start a different run in an occupied state dir; for an ended run, use its printed `resume` line to start a successor.

## Where state lives
- Status & usage: `<plugin-root>/skills/super-code/scripts/super-code wf status --state-dir .super-code/state/superroast` (`--json`), `wf usage --run-id <id> [--json]`.
- Live run state & journal (`run.db`): `.super-code/state/superroast/runs/<run id>/`.
- Report (`roast-<mode>-1.md`) and coordinator notes (`{records}/coordinator/`): the run's `records/` directory beside its journal, never in a harness scratchpad.
