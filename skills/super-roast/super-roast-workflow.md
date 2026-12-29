# super-roast Workflow (prebundle → explore → scouts → dedupe → verify → report)

Engine reference for `super-roast`'s dual-mode (`design` / `pr`) adversarial review
implemented in `go/superauto/` (`roast.go`, `roast_lanes.go`, `roast_bundle.go`,
`roast_facts.go`, `entries.go`).

## Pipeline (`DesignModeRoast` / `RoastWithMCP`)

| # | Stage | State(s) | Tier / Kind | Role |
|---|---|---|---|---|
| 1 | Context prebundle | `RoastExplorePrep` | Compute (`0` tokens) | Line-numbered (`nl -ba`) spec + research dossier (`ModeDesign`: `64 KB` spec + `48 KB` R1 / `32 KB` delta dossier, `144 KB` cap) or `git diff --stat` + spec + changed files + static audit (`ModePR`) |
| 2 | Shared exploration | `RoastExplore` | `TierStrong` agent | Loads shared review target once so forked scouts (and design judges) inherit the KV-cached prefix |
| 3 | Multi-lens scouts | `RoastScoutRun` (+ `RoastScoutRunOther` when `scouts="both"`) | Design `TierTop`, PR `TierStrong` (`ForkFrom(RoastExplore)`) | Design R1: 4 bundled scouts (`failure-resilience`, `completeness-security`, `simplicity-maintainability`, `technical-fitness-feasibility`); Design R2+: narrowed prior-finding bundles + `regression`. PR R1: 5 bundled scouts + diff-triggered lanes; PR R2+: narrowed lanes + `regression` |
| 4 | Dedupe | `RoastDedupe` | Design `TierStrong`, PR `TierStandard` (`wf.MCPNone()`) | Groups duplicate raw findings, assigns initial `suggestedSeverity`, matches prior ledger candidates, applies `min-severity` and `judge-cap` (skipped when raw findings are empty) |
| 5 | Verification panels | `RoastPanels` (`wf.SpawnGraph`: `RoastJudgeExplore` / `RoastJudgeFileExplore` in PR + `RoastSeatJudge` + `RoastIdentityJudge`) | Design `TierStrong`; PR `TierStandard`, with `refute` at `TierStrong` | `quick`: skipped (`SkipJudging: true`). `standard`: 1-judge verification (`design-ground-and-refute` or `pr-reproduce-or-ground`). `deep`: 3-seat 2-then-1 panel (`ground` + `reproduce`, then `refute` tiebreak when split across verdict or must-fix boundary) |
| 6 | Report assembly | `RoastReportBuild` → `RoastFinalize` | Compute (`0` tokens) | Deterministic aggregation of panel verdicts, report header (`# Super-Roast Report (<mode>, round <N>)`, `verdict:`, `target:`, `head:`, `profile:`, `qualifiers:`), `preExisting: true` → `FYI` demotion on round-1 merge-base PR reviews (`!DeltaMode && !RegressionOnly`), `## Research & Spikes` rendering and dossier merge, and `roast-<mode>-<round>.md` write |

Severity vocabulary throughout (the only one): **Blocking | Should-fix | Nit | FYI**.

## Verification seats by depth

- **`depth=quick`**: runs bundled scouts, `RoastDedupe`, and deterministic `quickReportOut`
  without judge panels (`SkipJudging: true`). When `SkipJudging` is true in design mode,
  roast-time `ResearchMode` and `SpikeCap` are suppressed so scouts do not queue counter-spikes
  that judging would skip.
- **`depth=standard` (default)**: dispatches one combined judge per candidate finding:
  - **Design mode (`design-ground-and-refute`)**: forks from `RoastExplore`, strictly grounds
    every load-bearing internal/external/MCP premise (and runs a bounded counter-spike in a
    detached scratch worktree when `SPIKE_ALLOWED` is granted), then applies all four refutation
    and materiality checks (`Present under another name`, `Within stated contract`,
    `Out of stated scope`, `Immaterial`), preserving the `yagni` goal-proportionality carve-out
    and the `technical-fitness` primary-evidence materiality rule.
  - **PR mode (`pr-reproduce-or-ground`)**: forks from `RoastJudgeExplore` (or
    `RoastJudgeFileExplore` for clusters with 3+ findings on the same file/package), attempts a
    dynamic reproducer first (populating `repro` when runnable from the worktree root), and falls
    back to strict code/caller/doc grounding.
- **`depth=deep`**: dispatches `ground` and `reproduce` in parallel first. Matching
  `CONFIRM`/`REJECT` verdicts whose severities stay on the same side of the must-fix
  (`Blocking`/`Should-fix`) line settle in 2 votes; otherwise `refute` (`design-refute` or
  `pr-refute`, with `priorVotes` and settled research context) breaks the tie. Two decisive
  votes settle the panel verdict; two confirming must-fix votes are required for must-fix
  severity.

## MCP policy and read-only boundaries

- **`DesignModeRoast()` (MCP enabled)**: used for **all design roasts** (`quick`, `standard`,
  `deep`), and **`RoastWithMCP(true)`** for **`deep` PR/code roasts** (both inside `SuperCode` and
  standalone `SuperRoast`). The two are one graph and differ only in the tiers above.
  `RoastExplore`, `RoastScoutRun`, `RoastScoutRunOther`, `RoastJudgeExplore`,
  `RoastJudgeFileExplore`, and `RoastSeatJudge` inherit session MCP tools so scouts and judges
  can query read-only org/ecosystem discovery servers (code search, internal RFCs/docs, service
  catalogs).
- **`RoastWithMCP(false)` (`wf.MCPNone()`)**: used for **`quick` and `standard` PR/code roasts**.
- **Mechanical states**: `RoastDedupe` and `RoastIdentityJudge` always run with `wf.MCPNone()`.
- **`ForkFrom` KV-cache parity**: every `ForkFrom` parent and child shares identical MCP
  configuration.
- **Hard side-effect rule**: every MCP-enabled roast prompt restricts MCP usage to
  read/search/get/list/inspect calls only — never sending messages, posting comments,
  creating/updating issues or docs, or mutating external state. Scouts and judges never edit
  the repository, commit, push, or touch `bd`.

## Standalone `superroast` parameters (`entries.go`)

- Required: `--param mode=design|pr`, `--param target=<doc path or branch/range>`.
- Calibration & proportionality:
  - `--param goal='<text or @path>'` (design mode): passes `GOAL` into scouts and judges so
    `yagni` evaluates whether proposed mechanisms are required by the original user goal, stated
    NFRs, or repo invariants.
  - `--param profile='<text>'`: passes `PROFILE` into `judge-seat-common.tmpl.md` to calibrate
    blast-radius severity (preserving `Blocking` floors for exploitable security flaws, real
    data loss, or core-purpose violations) and renders `profile:` in `roast-<mode>-<round>.md`.
  - `--param nfr='<text or @path>'`: supplies NFRs for materiality and severity calibration.
- Roast-time research (design mode):
  - `--param design-research=on|off` (default `on` when `mode=design` and `depth != quick`,
    `off` otherwise) and `--param spike-cap=<0..6>` (default `2`) enable `UNVERIFIED-ASSUMPTION`
    surfacing, `docs-verify` grounding, and detached-worktree counter-spikes.
- Depth & caps: `--param depth=quick|standard|deep` (default `standard`),
  `--param min-severity=blocking|should-fix|nit` (default `should-fix`),
  `--param judge-cap=<1..100>` (default `100`).

## Active prompt templates (`skills/super-roast/`)

| Template | Sections | Used by |
|---|---|---|
| `explore-prompt.tmpl.md` | `pr`, `pr-judge`, `pr-judge-file`, `design` | `RoastExplore`, `RoastJudgeExplore`, `RoastJudgeFileExplore` |
| `scout-prompt.tmpl.md` | `pr`, `design` | `RoastScoutRun`, `RoastScoutRunOther` |
| `dedupe-prompt.tmpl.md` | (root) | `RoastDedupe` |
| `judge-seat-prompts.tmpl.md` | `pr-reproduce`, `pr-reproduce-or-ground`, `pr-refute`, `pr-ground`, `design-reproduce`, `design-ground-and-refute`, `design-refute`, `design-ground` | `RoastSeatJudge` |
| `judge-seat-common.tmpl.md` | `head-shared`, `design-shared`, `research-shared`, `pr-shared`, `tail-shared`, `item-pr`, `item-design` | Partial includes for `judge-seat-prompts.tmpl.md` |
| `identity-judge-prompt.tmpl.md` | (root) | `RoastIdentityJudge` |
| `decline-judge-prompt.tmpl.md` | (root) | `DeclineJudgeRun` |
| `test-diff-audit-prompt.tmpl.md` | (root) | `TestDiffAudit` |

## Step 2 trigger micro-test (frontmatter description, SKILL.md)

Recorded here (rather than only in the implementation report) so a maintainer who edits
`SKILL.md`'s frontmatter `description` knows what to re-check and against which cases. Given
**only** the verbatim frontmatter description string, three fresh haiku probes were asked
"would you invoke this skill? yes/no":

| Scenario | Expected | Result |
|---|---|---|
| "I finished writing a design doc for a new sync service, look it over before I build it" | yes | **yes** |
| "review my branch before I open the PR" | yes | **yes** |
| "can you explain what this function does?" | no | **no** |

**3/3 on the current wording.** If the description is reworded, re-run these same three probes
(or equivalents covering: design-mode trigger, PR-mode trigger, a negative "explain code" case)
before trusting the new wording to trigger correctly.

**Wording history.** The original description appended a workflow summary — "surfaces gaps,
unverified assumptions, and defects, **verifies them with a judge panel**, and reports severity
calibrated to the project's blast radius". That scored 3/3 twice (once during implementation,
once on a fresh coordinator re-run), and was later trimmed to triggers plus execution-launcher
contract with the three probes re-verified at **3/3** (yes / yes / no).
