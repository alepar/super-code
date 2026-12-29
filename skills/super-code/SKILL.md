---
name: super-code
description: Use when running a feature from raw idea or vision to finished, reviewed code through this plugin's skills/super-code/scripts/super-code workflow launcher (entry supercode), which auto-builds and caches the super-code binary with the pinned super engine on first use. Not for standalone design or PR review without building code (use super-roast). Live run state (design, design roast, runtime task DAG via wf.SpawnGraph, code roast, product critique and spec oracle) lives in SQLite run.db; bd is edge-only (reading an optional input issue/epic and marking finish artifacts). Runs unattended in this repo and its worktrees, merging into the base branch or pushing only when chosen at finish.
---

# super-code (workflow binary)

## What this run does
Repository edits and git writes stay in this repo and its worktrees. Default runs (`orient=standard`, `design-roast=standard`, `design-research=on`) may also query public web search and whatever MCP servers the session exposes (in orient, design, design-roast, step-back, `deep` code-roast, and product-critique steps; headless task, recovery, verification, and spec-oracle children run with `MCPNone`, while in-session subagents inherit whatever MCP tools the host session has — read-only external use is enforced by prompt rule, not sandbox). `design-research=off` disables roast-time counter-spikes and research records only (judges may still verify external docs). `--headless-mcp none` disables MCPs for headless children only. The launcher `<plugin-root>/skills/super-code/scripts/super-code` auto-builds and caches the `super-code` binary with the pinned `super` engine version on first use. `next` can block for minutes while units work; run each printed line verbatim (a `cd` to the run root, then the plain command — no loops, command substitution, variable expansion or shell -c). Live run state (design plan, runtime task DAG via `wf.SpawnGraph`, integration merges, per-finding roast panels, product critique and spec oracle) lives in SQLite `run.db`; `bd` is strictly edge-only (reading an optional input issue/epic and marking finish artifacts) and never mutated mid-run. Units use the harness's subagent tool, the printed `wf prompt`, `validate`, `done` and `failed` lines, git on the run branch and task worktrees, and the project's build and tests. The run pushes or merges into base only when the person chooses Open PR or Merge at finish. Leave permissions, settings and other agent CLIs alone except the `spawn` command `next` prints.

## Done and stops
The run is done when `next` prints its ended line (exit 7). When a handback exists, that line is followed by `handback:`, `records:` and `report:` lines (see Follow next), which you relay. Until then, keep running `next` and doing what it prints; the printed steps are pre-approved, so act on them without asking. The workflow decides when a phase or the run is over, not you: an unconverged roast, open design findings, a slow or costly round or a long context never ends the run. After compaction, run `next` again. While units are ready, start their children before anything else and never end your turn in their place.

Stop for a person only when `next` explicitly requires one (a gate, manual verification, a retry-or-stop halt, or the finish step's Merge or Open PR choice), or before an action ruled out above.

## When to use
- A goal, vision or idea should become designed, adversarially roasted, decomposed into a `wf.SpawnGraph` task DAG, implemented in parallel worktrees, code-roasted, product-critiqued, oracle-checked and finished.
- Not for standalone adversarial review of an existing design doc, branch or PR without building code: use super-roast.

## Start
Run from the repo root (`<plugin-root>` is the directory above `skills/super-code`). The goal is inline text or `@<path>` to a file:

    <plugin-root>/skills/super-code/scripts/super-code run supercode --state-dir .super-code/state/supercode \
      --workspace . --param goal=@<idea file> --param suite-command='<test command>'

Each single-quoted `--param` value is one shell word: write every `'` inside it as `'\''`. The slug, run tag, base (current branch) and tools are derived. Set optional `--param build-command='<build command>'` (recommended, e.g. `go build ./...`) so every integration merge is built and red merges are caught. Optional `--param bead-id=<id>` or `--param epic=<id>` binds an input tracker issue at the run edges. If another seat handed you this task through herdr-threads (a handoff message carrying the task), also pass `--param coordinator=<seat> --param coordinatorSource='handoff from <seat>'` with that sender's seat, so the finished branch goes to that seat for merging; an ordinary greeting or chat supplies none, so otherwise pass neither.

## Options
- `--param k=v` overrides defaults; `<plugin-root>/skills/super-code/scripts/super-code run --help supercode` lists every param, default and source.
- `--param design-mode=autonomous|interactive` (default `autonomous`; `interactive` pauses at `DesignGate`). `--param orient=off|quick|standard|deep` (pre-design orientation and prior-art discovery; inherits `depth`, default `standard`), `--param design-roast=off|quick|standard|deep` (default `standard`), `--param code-roast=off|quick|standard|deep` (default `quick`), `--param product-critique=off|quick|standard|deep` (default `standard`), and `--param depth=quick|standard|deep` (sets unset phases).
- `--param design-research=on|off` (default `on`; roast-time counter-spikes and research records when `design-roast` runs judging), `--param spike-cap=<0..6>` (overrides both orient and roast spike caps; `0` disables spikes; unset uses orient depth default `2`/`4` and roast default `2`), `--param research-cap=<0..12>` (overrides orient items per wave; unset uses `5`/`6`), `--param min-severity=blocking|should-fix|nit` (default `should-fix`), `--param judge-cap=<1..100>` (default `100`), `--param parallel=<1..64>` (default `2*CPUs`, min `4`), `--param nfr='<text or @path>'`.
- Models & profiles: `<plugin-root>/skills/super-code/scripts/super-code models supercode` (`--json`) lists tiers, `@<label>` tags, covered states and harness model discovery; `<plugin-root>/skills/super-code/scripts/super-code profiles` (`--json`) lists TOML profiles from the user file `~/.config/super/super-code/profiles.toml` (else the shared `~/.config/super/profiles.toml`, else legacy `~/.config/super-workflow/profiles.toml`; the first that exists is used whole) and `.super-code/profiles.toml` (`--profile <name>`, `--profile-file <path>`, `--no-profile`; see `docs/profiles.example.toml`). Repeatable `--model-map` accepts tier keys and ordered `@<label>=<model>`, `@<label>.effort=<effort>`, `@<label>.harness=<harness>` rules; quote covered states and confirm if broader than requested.
- `--options <file>` (JSON) overrides option defaults; `"scouts": "both"` also runs roast scouts on the other model family via the printed `spawn` command. Pass `--assets <abs path>` only when overriding the launcher's bundled assets.

## Follow next
Run `<plugin-root>/skills/super-code/scripts/super-code next --state-dir .super-code/state/supercode` and follow its bootstrap verbatim. If a harness or provider concurrency cap `<k>` applies, pass `--children <k>` on every `next`. Start offered children before anything else. When `next` requires a person, relay the request and choices and wait for their reply — never answer a human gate yourself. Settle verification assigned to you and route review tradeoffs through finding handling. When the run emits a handback (`handback.md` in the run's `records/` directory), relay it whole as your final report to the person, ending with its `records:` and `report:` lines.

## Harness notes
- The engine resolves each child's session, agent ID and transcript from its claim token; never pass `--session`, `--agent` or `--transcript`. Spawn each child with the printed `Agent(...)` call unchanged (`subagent_type: general-purpose` on Claude Code; none on Codex).
- On Codex, unattended coordinators use `approval_policy = "never"` in `workspace-write`, whose writable roots must cover worktrees, `.super-code`, git dirs, the bd store, Go caches and `TMPDIR` (checked at `write-roots` preflight).
- In `--headless` runs, pass `--headless-skip-mcp-check` (or `skip_mcp_check = true` in profiles) when ambient unauthenticated or pending MCP servers block startup, or `--headless-mcp none|only:<config.json>` to isolate MCP access.

## Resume
After an interruption, compaction or crash, run the same `next --state-dir .super-code/state/supercode` command and follow its bootstrap. Never start a different run in an occupied state dir; for an ended run, use its printed `resume` line to start a successor.

## Where state lives
- Status, usage & headless: `<plugin-root>/skills/super-code/scripts/super-code wf status --state-dir .super-code/state/supercode` (`--json`), `wf usage --run-id <id> [--json]`, or `--headless` (`wf tail` / `wf drive`).
- Live run state & journal (`run.db`): `.super-code/state/supercode/runs/<run id>/`.
- Worktree & branch: `.worktrees/super-code/<slug>` on branch `super-code/<slug>`; spec at `docs/super-code/specs/<slug>/` in that worktree.
- Reports (`report.md`, `handback.md`, `assessment.json`, `roast-*.md`) and coordinator notes (`{records}/coordinator/`): the run's `records/` directory beside its journal, never in a harness scratchpad.
