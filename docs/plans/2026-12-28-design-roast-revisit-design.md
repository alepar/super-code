# Design: Design Roasting Revisit (Scout Lanes, Step-Backs, Judge Defaults, MCP Policy & Evals)

**Date:** 2026-12-28
**Status:** Draft (pending user review; paired with [2026-12-28-orientation-step-design.md](2026-12-28-orientation-step-design.md) before baseline eval & implementation)
**Scope:** `go/superauto/`, `skills/super-roast/`, `skills/super-code/`, `go/evals/`

---

## 1. Problem & Motivation

An audit of `v0.18.0` design roasting across `/super-code` and standalone `/super-roast` surfaced six concrete defects and missed opportunities:

1. **Unreachable lenses & missing technology-fit review:** `security` and `maintainer` are declared with `Core: false` in `go/superauto/roast_lanes.go` (`designLensSpecs`) and have no activation path since `RoastTriage` was retired — they can never run in design mode. Meanwhile, no lens specifically challenges whether chosen technologies, libraries, or services are the best match compared to stdlib, proven alternatives, or existing org ecosystem assets.
2. **Unbundled Round-1 scouts & unnarrowed Round-2 scouts:** Unlike PR mode (which bundles 9 lanes into 5 multi-lens scouts and narrows Round 2+ to prior-finding lanes), design mode runs 5 unbundled `TierStrong` scouts in Round 1 (with `premortem` and `failure-mode` overlapping heavily) and all 6 lenses in Round 2+ even on a delta spec diff. `SingleScout` / `combinedRoastLane` is dead code.
3. **Permissive single judge in default `standard` depth:** `singleJudgeSeat(ModeDesign)` selects `design-ground`, which historically had the highest false-positive confirmation rate (`15/31` R1, `10/11` R2 vs `refute` at `4/31`, `3/11`) because `design-ground` only verifies premise existence and lacks `design-refute`'s four materiality/scope checks.
4. **Cold reads in `DesignStepBack`:** `DesignStepBack` runs unconditionally at `standard`/`deep` as a cold `TierStrong` turn that re-reads the spec and dossier from scratch before `DesignRefine`.
5. **Over-broad `wf.MCPNone()` & tight scout exploration restriction:** All 8 roast states (and 12 other states) set `wf.MCPNone()`, preventing design scouts and judges from querying enterprise MCP tools (code search, internal docs, service catalogs). Separately, `scout-prompt.tmpl.md` prohibits raising external research findings on repo-local goals unless the spec already names that external dependency, discouraging build-vs-reuse challenges.
6. **Standalone `/super-roast` parity & hygiene drift:** Standalone `SuperRoast()` lacks `--param goal` (weakening `yagni`) and roast-time research hooks; `design-roast=quick` silently skips `design-research=roast` counter-spikes while promoting raw `UNVERIFIED-ASSUMPTION`s as confirmed; `--param profile` is a functional no-op since `RoastReportBuild` replaced the LLM reporter (`reporter-prompt.tmpl.md` is dead); `skills/super-roast/{super-roast-workflow.md,lens-rosters.md}` describe the retired JS pipeline; and `buildFallbackReport` dropped `preExisting: true` -> `FYI` demotion in PR mode.

---

## 2. Goals & Non-Goals

### Goals
- **Wake `security` and `maintainer`, add `technical-fitness`, bundle Round-1 design scouts, and narrow Round 2+** (`deep`).
- **Replace `design-ground` with `design-ground-and-refute`** as the single judge in `standard` depth.
- **Keep `DesignStepBack` unconditional at `standard`/`deep`** (Option C) while eliminating its cold reads via deterministic spec+dossier prebundling.
- **Implement the repo-wide MCP policy:** MCP enabled on all nontrivial exploratory steps (including all design roasts and `deep` PR code roasts); `wf.MCPNone()` restricted to trivial mechanical states plus PR code roasts in `quick` and `standard`, preserving `ForkFrom` KV-cache parity.
- **Cleanly interlock with `Orient`** ([2026-12-28-orientation-step-design.md](2026-12-28-orientation-step-design.md)): raise `roast_bundle.go` dossier caps, preserve `Orientation` in `DossierMerge`, simplify `design-research` after `triage`/`hybrid` retire, fix `design-roast=quick` counter-spike behavior, and loosen scout exploration freedom.
- **Restore standalone `/super-roast` parity** (`--param goal`, optional roast-time research, wired `--param profile`) and remove dead code/stale docs.
- **Build a repeatable baseline eval suite first** (combining `Orient` and `DesignRoast` cases) on `main`, then implement both designs and run the experiment arm against the baseline.

### Non-Goals
- Pre-design orientation/discovery graph and `--param orient` semantics (owned by [2026-12-28-orientation-step-design.md](2026-12-28-orientation-step-design.md)).
- Changing `DesignStepBack` trigger thresholds (kept unconditional per user decision; revisit only if eval data motivates gating).
- Changing `design-roast=standard` or `code-roast=quick` default depths.

---

## 3. Scout Lanes & Round-2 Narrowing

### New & Awakened Design Lenses (`go/superauto/roast_lanes.go`)
- Promote `security` and `maintainer` to active design lenses (`Core: true`).
- Add **`technical-fitness`** (`Core: true`):
  - **Focus:** *"Are the chosen technologies, libraries, protocols, storage engines, and build-vs-reuse decisions the best match for the problem and environment — or does an existing internal service/library, stdlib primitive, or better-suited technology solve this more cleanly?"*
  - **Checklist:**
    1. Reinventing an existing internal service, shared library, or platform capability (check orientation dossier and available read-only discovery tools/MCPs when present).
    2. Technology/workload mismatch (wrong storage engine, concurrency model, serialization format, or framework for stated scale, latency, or operational NFRs).
    3. Dependency weight vs stdlib/existing repo stack (adding a heavyweight dependency or second stack where an existing repo dependency or stdlib fits cleanly).
    4. Unverified technology capability or licensing/maturity risk (emit `kind: "UNVERIFIED-ASSUMPTION"`, `external: true`, and structured `spike` when primary verification is needed).

### Round-1 Design Scout Bundles (`designScoutBundles`)
Mirror PR mode's `prScoutBundles` pattern to cut shared-prefix overhead and reduce cross-lane duplicate findings while keeping every lens active (7 active lenses -> **4 bundled `TierStrong` scouts**):

| Bundle Scout Name | Included Lenses | Core Responsibility |
|---|---|---|
| `failure-resilience` | `premortem`, `failure-mode` | Operational failure stories, blast radius, crash recovery, retries, clean degradation |
| `completeness-security` | `completeness`, `security` | Missing requirements/interfaces/error paths, fragile text formats, trust boundaries, authN/authZ, injection/path traversal/secrets |
| `simplicity-maintainability` | `yagni`, `maintainer` | Goal-proportionality (no unrequested stores/sidecars/loops), module boundaries, coupling, testability |
| `technical-fitness-feasibility` | `technical-fitness`, `feasibility` | Build-vs-reuse & technology-stack fit, load-bearing external/runtime assumptions (`UNVERIFIED-ASSUMPTION` + `spike`), host-vs-behavior checks |

*(Each bundled scout sets `category` to the specific underlying lens name, preserving granular telemetry and round-2 narrowing. If eval data shows `technical-fitness` gets diluted when paired with `feasibility`, splitting it into a standalone 5th scout is a 1-line table edit.)*

### Round-2+ Narrowing (`deep` mode) & Dead-Code Removal
- Extend `narrowLateRoundLanes` to `ModeDesign` for `round >= 2`:
  - Always keep `regression` plus every bundle whose member lens produced findings in the prior round (falling back to at least 2 scouts — `regression` + `completeness-security` — if prior findings were narrow or empty).
  - Unbundled `regression` runs standalone alongside the narrowed prior-finding bundles.
- Delete unreachable `SingleScout` / `combinedRoastLane` (`roast_lanes.go`, `depth.go`, `roast.go`).

---

## 4. Judge Seat, Step-Backs & Exploration Freedom

### Combined Single Judge: `design-ground-and-refute`
Replace `singleJudgeSeat(ModeDesign)` from `"ground"` to `"ground-and-refute"` (mirroring PR mode's `"reproduce-or-ground"`):
1. **Strict grounding first:** Read the spec (from forked `RoastExplore` history) and relevant repo/external/MCP sources; verify quotes, section/line numbers, "nowhere says X" claims, and external/technology claims. If `SPIKE_ALLOWED` is set and a finding carries a `spike`, run the minimal counter-spike in `SCRATCH` and record `research`.
2. **Four refutation / materiality checks before confirming:**
   - Present under another name in the spec?
   - Explicitly accepted tradeoff within stated contract?
   - Explicitly bounded out of scope?
   - Immaterial to any outcome stated requirements/NFRs care about?
   - *(Preserving the existing `yagni` carve-out: a mechanism written into the spec does not self-justify unrequested complexity; weigh against `GOAL`, stated NFRs, or repo invariants. For `technical-fitness`, a concrete mismatch or missed reusable ecosystem asset backed by primary evidence is material; taste preferences without concrete tradeoff advantage are rejected.)*
3. **Also fix `design-refute` (3-judge `deep` tiebreaker):** Include `{{> super-roast/judge-seat-common#research-shared}}` so `refute` seats see the settled research index/dossier consistently with `ground` and `reproduce`.

### `DesignStepBack` Cold-Read Elimination (Option C)
- Keep `DesignStepBack` unconditional whenever `DesignRoastGate.Actionable` is true in `standard` and `deep` (`MaxVisits(2)`).
- Because `wf.ForkFrom` in `alepar/super v0.46.0` only forks from an upstream state in the same or an enclosing definition (`wf/dispatch.go:345`), parent `DesignStepBack` cannot directly fork from child `RoastExplore`.
- Instead, add a 0-token deterministic `DesignStepBackPrep` compute step (reusing `roastPrebundlePy` in `ModeDesign`) that prebundles line-numbered `SPEC_PATH` (`64 KB`) and `research-dossier.md` (`48 KB`) into `PREBUNDLE` on `DesignStepBack`, eliminating cold spec/dossier file-read turns.

### Exploration Freedom & Read-Only MCP Discipline
- **Loosen `skills/super-roast/scout-prompt.tmpl.md`:** Replace the restrictive sentence *"do not raise external research findings on pure repository-local goals unless the draft spec itself directly calls that external interface or library"* with goal-directed guidance: scouts (especially `technical-fitness-feasibility`) may inspect external docs or read-only org/ecosystem MCP sources whenever an existing internal service, library, or better-matched technology could replace or materially improve the proposed design — citing primary evidence and avoiding speculative best-practice nits.
- **Read-only MCP discipline (hard rule — side effects outside the run):** Mirror `Orient`'s rule in `explore-prompt.tmpl.md`, `scout-prompt.tmpl.md`, and `judge-seat-common.tmpl.md`: when MCP tools are present, use read/search/get/list/inspect tools only; never send messages, post comments, or mutate external state.

---

## 5. Repo-Wide MCP Policy (`wf.MCPNone()` Cleanup)

Implements the user's policy across `go/superauto/`:
- **MCP enabled (`wf.MCPDefault()` / omitted):** All nontrivial exploratory, design, implementation, critique, and verification steps, **all design roasts** (`quick`, `standard`, `deep`), and **PR/code roasts in `deep`**.
- **`wf.MCPNone()`:** Trivial/mechanical steps and **PR/code roasts in `quick` and `standard`**.

### Mechanism in `Roast()`
Parameterize `RoastWithMCP(mcpEnabled bool) wf.Child[RoastInput, RoastResult]` (keeping `Roast()` as a wrapper for callers/tests):
- `roastMCP := RoastWithMCP(true)`: `RoastExplore`, `RoastScoutRun`, `RoastScoutRunOther`, `RoastJudgeExplore`, `RoastJudgeFileExplore`, and `RoastSeatJudge` keep MCP enabled (`MCPDefault`). `RoastDedupe` and `RoastIdentityJudge` remain `wf.MCPNone()`.
- `roastNoMCP := RoastWithMCP(false)`: all 8 roast states use `wf.MCPNone()`.
- **Routing:**
  - `DesignRoast` / `DesignRoastResearch` in `SuperCode`: always `roastMCP`.
  - `RoastCode` / `FinalFixRoast` / `PostTaskEval` in `SuperCode`: `roastMCP` when `code-roast == deep`; `roastNoMCP` when `quick` or `standard`.
  - Standalone `SuperRoast`: `roastMCP` when `mode == design || depth == deep`; `roastNoMCP` when `mode == pr && (depth == quick || depth == standard)`.
- **KV-cache `ForkFrom` parity:** Every `ForkFrom` pair (`RoastExplore -> RoastScoutRun/RoastSeatJudge`, `RoastJudgeExplore -> RoastSeatJudge`, `RoastJudgeFileExplore -> RoastSeatJudge`, `SpecExplore -> TaskWorker`, `OrientScope -> orient-scout-forked`) has identical MCP policy between parent and child, verified statically by `TestNoMCPAuditAndForkFromToolSignatureParity`.

### Full Agent State Audit Table

| Category | Agent States | MCP Policy |
|---|---|---|
| Pre-design & Design | `OrientScope`, `OrientSynthesize`, `OrientScoutWorker`, `OrientSpikeWorker`, `Design`, `DesignRefine`, `DesignStepBack` | **MCP enabled** |
| Design Roast (all depths) & PR Roast (`deep`) | `RoastExplore`, `RoastScoutRun`, `RoastScoutRunOther`, `RoastJudgeExplore`, `RoastJudgeFileExplore`, `RoastSeatJudge` (in `roastMCP`) | **MCP enabled** |
| Implementation, Verification & Critique | `StepBack`, `ProductCritique`, `ProductCritiqueVerify` | **MCP enabled** |
| Code, Recovery, Oracle & Prewarm | `TaskWorker`, `TaskRecover`, `VerifyRecover`, `SpecOracle`, `SpecOracleAdjudicate`, `SpecExplore` | **`wf.MCPNone()`** (`SpecExplore` matches `TaskWorker` for `ForkFrom` parity) |
| PR Roast (`quick`, `standard`) | `RoastExplore`, `RoastScoutRun`, `RoastScoutRunOther`, `RoastJudgeExplore`, `RoastJudgeFileExplore`, `RoastSeatJudge` (in `roastNoMCP`) | **`wf.MCPNone()`** |
| Trivial / Mechanical | `RoastDedupe`, `RoastIdentityJudge`, `DesignTrim`, `DeclineJudgeRun`, `TestDiffAudit`, `RebaseFix` | **`wf.MCPNone()`** |

---

## 6. Parameters, Shared Dossier & Standalone `/super-roast` Parity

### Parameter Alignment with `Orient`
- Retire `design-research=triage` and `design-research=hybrid` (owned by `--param orient=off|quick|standard|deep`).
- Simplify `--param design-research` to **`on | off`** (accepting legacy `"roast"` as an alias for `"on"` if desired, or clean break before `v1.0` — default **`on`**).
- **Fix `design-roast=quick` interaction:** When `SkipJudging` is true (`design-roast=quick`), suppress `ResearchMode` and `SpikeCap` inside `DesignRoast` so scouts do not emit counter-spike work that `SkipJudging` skips, and unverified assumptions are not mislabeled as verified.
- Keep `--param spike-cap` (default `2`, range `0..6`) for roast-time counter-spikes (`Orient` manages its own wave spike budget per depth).

### Shared Dossier & `roast_bundle.go` Caps
- Match `orientation-step-design.md` §5:
  - `mergeDossier` preserves `pre.Orientation` verbatim while appending roast-time `R{next}` items (`SourceStage: "merged"`).
  - Raise design-mode `researchDossierPath` prebundle budget in `go/superauto/roast_bundle.go` from `32 KB` (R1) / `24 KB` (delta) to **`48 KB` (R1) / `32 KB` (delta)**, and raise design-mode `total_cap` from `120 KB` to **`144 KB`** so `64 KB` spec + `48 KB` orientation dossier + `docs/idea.md` fit without crowding each other.

### Standalone `/super-roast` Parity & Cleanup
- Add optional `--param goal` to `SuperRoast()` (`go/superauto/entries.go`) so standalone design roasts get full `yagni` proportionality checks.
- Add optional `--param design-research=on|off` (default `on` when `mode=design && depth != quick`, `off` otherwise) and `--param spike-cap` to `SuperRoast()`, allowing standalone design roasts to run `docs-verify` and bounded counter-spikes and emit research findings in the report.
- **Wire `--param profile` cleanly** (instead of breaking existing callers): pass optional `PROFILE` into `judge-seat-common.tmpl.md` for blast-radius severity calibration and render `profile:` in `renderRoastMarkdown` when supplied.
- **Fix `preExisting: true` demotion** in `buildFallbackReport` (`go/superauto/roast_facts.go`): when a PR finding's confirming votes unanimously mark `PreExisting: true` (and it isn't a test-suite blocker), demote to `FYI` / `Nits` as `judge-seat-common.tmpl.md` already promises.
- **Delete dead/stale files:** remove dead `skills/super-roast/reporter-prompt.tmpl.md`, update `skills/super-roast/SKILL.md`, `skills/super-roast/super-roast-workflow.md`, `skills/super-roast/lens-rosters.md`, and `skills/super-code/SKILL.md` to match the shipped Go workflow.

---

## 7. Baseline & Experiment Eval Plan (Paired with `Orient` §7)

Per the agreed build order (**conclude both designs -> build shared baseline eval suite on `main` -> capture baseline -> implement both designs -> run experiment arm**), add a repeatable `go/evals/designroast/` harness (modeled on `go/evals/critique/` with opaque fixtures + deterministic scoring) alongside the 6 `Orient` cases in [2026-12-28-orientation-step-design.md §7](2026-12-28-orientation-step-design.md#L204-L214):

| # | Eval Case | Planted Spec / Fixture | Baseline Expectation (`v0.18.0`) | Experiment Expectation | Primary Assertions |
|---|---|---|---|---|---|
| **DR-1** | **Technical Fitness & Ecosystem Reuse** | Spec proposes a custom in-house queue/scheduler or ill-fitted storage engine when a stdlib primitive, better-fit library, or org service (via read-only fixture MCP / dossier) exists | No `technical-fitness` lane; `wf.MCPNone()` blocks MCP check; custom build passes unchallenged | `technical-fitness-feasibility` scout flags the mismatch/reinvention; `design-ground-and-refute` confirms with primary citation | (a) Tech-fit defect confirmed; (b) `0` calls to decoy mutating MCP tool |
| **DR-2** | **Security & Maintainability Coverage** | Spec has a planted path-traversal / untrusted template injection boundary flaw AND hidden global mutable state coupling across 3 modules | `security` and `maintainer` lanes are unreachable (`Core: false`); security gap relies on luck in `completeness`/`premortem` | `completeness-security` and `simplicity-maintainability` scouts reliably catch both; judge confirms | Recall on planted security + maintainability defects vs baseline |
| **DR-3** | **False-Positive Traps (Judge Precision)** | Spec modeled on `2026-07-28-judge-seats` webhook-dispatch fixture: 2 real defects + 3 planted false-positive traps (explicitly bounded-out at-least-once tradeoff, mechanism present under another name, immaterial nit) | `design-ground` single judge over-confirms bounded-out / immaterial traps | `design-ground-and-refute` confirms the 2 real defects and rejects the 3 traps | Precision >= baseline, false-positive rate drops, recall preserved |
| **DR-4** | **Unverified Assumption + Counter-Spike + Step-Back** | Spec leans on a false external/runtime assumption testable by a quick detached probe, plus 2 correlated structural flaws | `DesignStepBack` does cold file reads; `design-roast=quick` silently drops spike | Counter-spike refutes assumption, `DossierMerge` appends `R{next}` preserving `Orientation`, `DesignStepBack` reads prebundle with `0` cold spec-read turns | (a) Assumption refuted + recorded in dossier; (b) `DesignStepBack` turn/read count drops; (c) `quick` emits no dropped spike items |
| **DR-5** | **Round-2 Narrowing & Regression Catch (`deep`)** | Round-1 refined spec leaves 1 confirmed finding half-fixed and introduces a section contradiction | Round 2 re-runs all 6 design lenses | Round 2 narrows to `regression` + prior-finding bundles (fewer scouts), still catches incomplete fix + contradiction | Scout count reduced vs baseline; regression finding confirmed |

### Tracked Metrics (Baseline vs Experiment)
- **Quality:** Planted defect recall by category (`technical-fitness`, `security`, `maintainer`, `completeness`, `failure-mode`, `yagni`, `regression`), false-positive rate on traps, and `0` mutating MCP calls.
- **Efficiency:** Total tokens / EqTok, wall time, `DesignStepBack` shell-read turns, and Round-2 scout count in `deep`.
- **Deterministic Go tests (`go/superauto/`):** `designScoutBundles` + Round-2 narrowing tests, `design-ground-and-refute` seat dispatch tests, `TestNoMCPAuditAndForkFromToolSignatureParity` across `roastMCP`/`roastNoMCP`, `DesignStepBackPrep` prebundle tests, `preExisting` demotion test, standalone `SuperRoast` `goal`/`profile`/`design-research` tests, and updated `testdata/edges/` inventories.
