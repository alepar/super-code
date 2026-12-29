# Scout Lane and Lens Rosters (`go/superauto/roast_lanes.go`)

`go/superauto/roast_lanes.go` owns the static PR lane and design lens catalogs and
bundles cohesive lenses into multi-lens scouts so parallel scouts share prefix rent
without losing per-category coverage or telemetry.

## Design mode (`mode=design`)

Eight core design lenses (`Core: true`) run in Round 1 as **4 bundled `TierStrong` scouts**:

| Bundled Scout | Member Lenses | Focus |
|---|---|---|
| `failure-resilience` | `premortem`, `failure-mode` | Operational failure stories, blast radius, crash recovery, retries, clean degradation |
| `completeness-security` | `completeness`, `security` | Missing requirements/interfaces/error paths, fragile text formats, trust boundaries, authN/authZ, injection/path traversal/secrets |
| `simplicity-maintainability` | `yagni`, `maintainer` | Goal-proportionality (no unrequested stores/sidecars/loops), module boundaries, coupling, testability |
| `technical-fitness-feasibility` | `technical-fitness`, `feasibility` | Build-vs-reuse & technology/workload fit, load-bearing external/runtime assumptions (`UNVERIFIED-ASSUMPTION` + `spike`), host-vs-behavior checks |

Each bundled scout sets every finding's `category` to the specific underlying lens name.

- **Round 2+ narrowing (`deep` iterative loops):** adds standalone `regression` (`LateOnly: true`)
  and keeps only bundles whose member lenses produced findings in the prior round (falling back
  to at least 2 scouts — `regression` + `completeness-security` — when prior findings were
  narrow or empty).

## PR mode (`mode=pr`)

Nine core PR lanes (`Core: true`) run in Round 1 as **5 bundled scouts**:

| Bundled Scout | Member Lanes |
|---|---|
| `correctness-premortem` | `correctness`, `premortem` |
| `concurrency-perf` | `concurrency-async`, `hot-path-perf` |
| `security-formats` | `security`, `text-formats` |
| `design-guarantees` | `simplicity-design`, `base-guarantees` |
| `testing` | `testing`, `test-causality-lifecycle` (when test files change), `test-suite-cost` (when test files change) |

- **Diff-triggered conditional lanes:** `dependency`, `data-migrations`, `api-contract`,
  `test-causality-lifecycle`, and `test-suite-cost` activate deterministically from changed file
  paths (`triggeredPRDormantLanes`).
- **Round 2+ narrowing:** keeps `regression`, `correctness`, `concurrency-async`, and any
  lane/bundle that produced prior-round findings.
