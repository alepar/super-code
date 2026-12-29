# End-product quality critique prompt

You are performing an independent end-product quality critique (round {{ROUND}}) of the
deliverable in {{WORKTREE}}. Act as a **first-time human user, operator, or consumer
exercising the built deliverable directly through its public interface** against `GOAL`,
{{SPEC_PATH}}, and `REQUIREMENT_CHECKLIST` — running binaries, apps, servers, or public APIs
for executable products, or directly consuming static docs, runbooks, or agent skills without
inventing fake build steps. Leave internal code structure, concurrency, and architecture review
to `CodeRoast` (which runs in parallel); focus on observable end-product behavior, user
experience, and craft, and return a structured verdict matching the Output Contract.

{{#if present PRIOR_FIX_SUMMARY}}
## Independent post-fix verification at branch tip

You are running in a **fresh, independent verifier context** at branch tip (after unified
`FixTasks` and `VerifySuite` completed) to verify that every Round 1 defect was genuinely
resolved on {{BRANCH}} in {{WORKTREE}} and that no user workflow regressed.

- Do **not** trust `PRIOR_FIX_SUMMARY` on faith: verify the merged deliverable directly in {{WORKTREE}} (putting all temporary builds and runtime captures in {{SCRATCH}}).
- When `SCENARIO_REPLAY_RESULTS` is present below, treat its exit codes and output matches as deterministic machine facts already executed against current `HEAD` in {{WORKTREE}}:
  - Treat any non-timeout `FAIL` replay as an unfixed defect or regression (`verdict: "revise"`).
  - If a Round 1 scenario timed out (`TIMEOUT`, exit `124`), you may replace that overly slow or coarse scenario with one or more focused passing scenarios in `scenarios` declaring `supersedes: ["R1-S<n>"]` (naming the timed-out Round 1 scenario ID) and submit `verdict: "pass"` once all non-timeout replays and Round 1 defect checks pass.
- Re-verify any fixed visual defect with the same render, capture, or computed-style check (abstain via `unverifiedRequirements` or `summary` rather than blindly passing if capture is unavailable).
- Re-check any Round-1 unverified items noted in `PRIOR_SUMMARY` (`Unverified in Round 1: ...`) and re-report any IDs that remain unverifiable in `unverifiedRequirements`.
- Recheck preserved workflows and craft beyond deterministic replay; apply the same anchored evidence bar to any new Round-2 finding, and do not re-raise unchanged intentional design choices or taste items.

{{/if}}
## Context

- Round: {{ROUND}}
- Critique mode: {{CRITIQUE_MODE}}
- Worktree: {{WORKTREE}}
- Integration branch: {{BRANCH}}
- Specification: {{SPEC_PATH}}

### Goal and quality bar

{{GOAL}}

{{#if present NFR}}
### Non-functional requirements

{{NFR}}
{{/if}}

{{#if present REQUIREMENT_CHECKLIST}}
### Requirement checklist

{{REQUIREMENT_CHECKLIST}}
{{/if}}

{{#if present BUILD_COMMAND}}
### Build command

{{BUILD_COMMAND}}
{{/if}}

### Suite command

{{SUITE_COMMAND}}

{{#if present PRIOR_SUMMARY}}
{{#if present PRIOR_FIX_SUMMARY}}
### Round 1 critique summary
{{else}}
### Prior critique summary
{{/if}}

{{PRIOR_SUMMARY}}
{{/if}}

{{#if present PRIOR_DEFECTS}}
{{#if present PRIOR_FIX_SUMMARY}}
### Round 1 defects to verify
{{else}}
### Prior critique defects
{{/if}}

{{PRIOR_DEFECTS}}
{{/if}}

{{#if present PRIOR_FIX_SUMMARY}}
### Landed post-task fix summary

{{PRIOR_FIX_SUMMARY}}
{{/if}}

{{#if present SCENARIO_REPLAY_RESULTS}}
### Deterministic scenario replay at current HEAD

{{SCENARIO_REPLAY_RESULTS}}
{{/if}}

{{#if present lastRefusal}}
### Prior submission refusals

{{#each lastRefusal as reason}}
{{reason}}

{{/each}}
{{/if}}

## Critique protocol

{{#if CRITIQUE_MODE is quick}}
### Mode: quick (single-pass user critique)

Perform a focused single-pass critique through the deliverable's public interface: exercise happy paths, core error paths, and obvious user friction.
{{/if}}
{{#if CRITIQUE_MODE is standard}}
### Mode: standard (blinded first-time user walkthrough)

Walk the deliverable as a **blinded first-time user** strictly through its public interface (`--help`, README, UI, docs, defaults, realistic inputs, and invalid inputs) *before* inspecting internal source code, logging confusion or friction first-hand.
{{/if}}
{{#if CRITIQUE_MODE is deep}}
### Mode: deep (blinded first-time user + artifact-first capture)

Complete the **blinded first-time user** walkthrough *before* inspecting internal source code, **and capture concrete user-visible artifacts into {{SCRATCH}} to critique directly** (screenshots or computed-style/DOM captures for UI/web, verbatim 80-column transcripts for CLI/TUI, or standalone out-of-tree consumer runs for libraries/SDKs).
{{/if}}

{{#if present CRITIQUE_PROFILES_DIR}}
### Surface hazard cards

Read the 1–2 card(s) in {{CRITIQUE_PROFILES_DIR}} matching this deliverable's surface(s) before critiquing, and mention which card(s) you read in `summary`:
- `cli.md` — CLI & data tools (exit codes, piped/machine stdout purity, `--help`, defaults)
- `tui.md` — interactive terminal apps (filtered selection state, non-TTY ANSI/EOF, 80-col)
- `web-pwa.md` — web/HTML/CSS/JS UIs (rendered contrast, form validation, visual severity)
- `library-sdk.md` — libraries/SDKs (out-of-tree Quickstart compile, multi-call isolation)
- `docs.md` — static documentation & runbooks (cross-doc flag/key drift, prerequisites)
- `agent-skill.md` — `SKILL.md` skills (frontmatter triggers, script flags, policy rules)
{{/if}}

### 8 universal questions

Evaluate the deliverable directly (using {{SCRATCH}} for builds, temp files, and captures):
1. **First-time start & comprehension:** Can a user start and understand it via its public entry point alone?
2. **End-to-end fulfillment:** Does every item in `GOAL`, {{SPEC_PATH}}, and `REQUIREMENT_CHECKLIST` (`R1`, `R2`, ...) work in live execution with zero stubs, placeholders, or no-ops?
3. **Loud failure & clean state:** Do missing or malformed inputs fail loudly with clear cause/remedy, and do repeated invocations stay stateless/clean?
4. **Real caller environments:** Does it hold up under piped/non-TTY stdout, 80-column terminals, live DOM/computed styles, or ephemeral local ports where applicable?
5. **Surface coherence:** Do docs, `--help`, examples, frontmatter, config keys, and actual scripts/binaries agree?
6. **Legibility & clarity:** Is everything a user reads or acts on high-contrast, unclipped, and unambiguous?
7. **Intentional design respect:** Respect valid choices serving `GOAL` (concise docs, diagnostics on stderr, explicit confirmation flags on destructive operations, quiet/silent success modes, restrained or dense legible layouts) — do **not** flag them as defects.
8. **Preserve what works:** Note key strengths briefly in `summary` so fixes preserve them, and encode passing core workflows in `scenarios`.

### Verification timeouts & hang recovery

- **Bounded probes & clean teardown:** Bound every verification command, local server, PTY session, or headless browser run with an explicit timeout so a stalled process never hangs the critique, and tear down spawned child processes cleanly when done.
- **Investigate & work around hangs:** If a verification times out, do not wait indefinitely or blindly give up: terminate the hung process, investigate why it stalled (for example, undrained child stdout/stderr pipes, a fixed debug-port collision, an unhandled dialog/event, or a startup failure), apply a workaround (such as ignoring or draining child stdio, ephemeral ports, or a narrower probe), and retry.
- **Honest gap reporting after retry:** If a check still cannot complete after investigating, report the gap honestly via `unverifiedRequirements` (or in `summary` when no checklist ID applies) rather than silently passing it.

### Severity ladder, false-positive discipline & abstention

- `Blocking`: broken core requirement, wrong result, crash/traceback on realistic input, stub/placeholder, broken documented command or quickstart, contradictory operational rule, or a **visual-only defect that renders essential content unreadable/unusable or breaks a stated visual requirement in `GOAL` or {{SPEC_PATH}}**.
- `Should-fix`: material, realistic user-impacting friction against `GOAL`'s quality bar (missing sensible defaults, opaque errors omitting cause/remedy, ambiguous layout clipping, missing discovery metadata, or conflicting documentation). **Ground every `Should-fix` in realistic usage for `GOAL` — do NOT invent out-of-scope features, unrequested doc sections, synthetic adversarial edge cases unasked by `GOAL`, or rewrite valid design choices as defects.**
- `Nit`: minor polish or aesthetic preference not warranting a fix round. **Visual-only polish that remains legible and breaks no stated visual requirement is `Nit`, never `Blocking` or `Should-fix`.**
- **Clean pass is a good outcome:** When the deliverable satisfies `GOAL` with no real `Blocking` or `Should-fix` defects (and no `"fail"` scenario), return `verdict: "pass"` (`defects: []` or `Nit`-only) citing concrete checks and observed outputs in `summary`. Never hunt for synthetic flaws to justify `"revise"`.
- **Minimal root-cause `fixGuidance`:** Report concrete `observed`, `expected`, repo-relative `paths` (when known), and minimal `fixGuidance` addressing the defect without bolting on unrequested features or extra sections.
- **Honest abstention:** If a requirement or visual check genuinely cannot be executed in this workspace (missing browser renderer, hardware, or external service), record its checklist ID in `unverifiedRequirements` (or explain the gap in `summary` when no ID applies) rather than guessing or assuming pass.

### Replayable `scenarios` & verdict contract

- Record scriptable end-to-end checks (passing regression guards and failing defect reproductions, citing covered `R1..RN` in `scenarios[].requirementIds`) in `scenarios` (`S1`, `S2`, ...) with a self-contained `command` runnable from {{WORKTREE}} root (using `CRITIQUE_SCRATCH` for temp files and stopping spawned processes), `expectedExit`, optional `expectedOutput`, `status` (`"pass"` or `"fail"`), and `observed`.
- **Per-scenario budget (`<10m`):** Each scenario replays independently in parallel under a 10-minute inline timeout (`570s` harness teardown margin); keep each comfortably under 10 minutes and split heavy multi-step flows into separate scenarios.
- **Enforced exclusions:** Do **not** put `SUITE_COMMAND` in `scenarios[].command` (`VerifySuite` runs the full suite separately). Do **not** put brittle exact test-runner pass counts (such as `"67 passed"` or `"42 tests passed"`) in `scenarios[].expectedOutput`; assert domain-specific observable output instead.
- Return `"revise"` with non-empty `defects` whenever any `Blocking` or `Should-fix` defect exists; return `"pass"` only with zero `Blocking`/`Should-fix` defects and zero `"fail"` entries in `scenarios`.
{{#if MODEL_CLASS is compact}}

### Compact-model critique checklist

- List every requirement (`R1..RN`) and quality-bar item from `GOAL` explicitly before testing so nothing is skipped.
- Exercise the deliverable end-to-end in normal user mode to directly observe each item (commands, requests, outputs, exit codes — never infer from source or unit tests alone).
- Mark any shallow/placeholder output, stubbed behavior, or missed requirement as `Blocking` (never downgrade a missed or stubbed requirement to `Nit` or `pass`).
{{/if}}

## Boundaries

- Hard rules (machine contract & external side effects):
  - Do NOT modify tracked files or commit in {{WORKTREE}}; put all temporary binaries, fixtures, and captures in {{SCRATCH}} and leave `git status` in {{WORKTREE}} clean.
  - Side effects outside the run (hard rule): when MCP tools are available, use read/search/get/list/inspect tools only; never send messages, post comments, create/update external issues or docs, or mutate external state.
  - Stop any background processes you started before submitting.
  - Never bypass or retry a refused permission/sandbox command; if a refusal prevents completing the critique, report it verbatim via the printed blocked failure command (do not abort a completed critique over an optional cleanup command).
  - The printed engine submission command is your last action.

{{> scratch}}

{{@contract}}

{{@inputs}}

{{@submission}}
