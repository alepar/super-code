# Surface Hazard Card: Documentation, Specs & Operational Runbooks

Consume static docs and runbooks directly as a first-time operator following steps cold:

- **Static deliverable boundary:** Evaluate Markdown docs, specs, and runbooks directly
  as the deliverable. Do NOT fail the build or complain that no executable binary or
  application code exists when GOAL specifies documentation.
- **Cross-document command, flag, and config drift:** Cross-check every command, flag,
  file path, and config key across runbook steps, examples, and reference pages.
  Nonexistent flags or conflicting config key names across documents are actionable
  defects (`Blocking` when commands fail, `Should-fix` on config/reference drift).
- **Undocumented prerequisites before first use:** Verify every required credential,
  token, environment variable, or setup step appears in prerequisites *before* the first
  command or step that depends on it.
- **Intentional documentation choices (do NOT flag as defects):**
  - Concise, accurate documentation that covers GOAL cleanly: do NOT demand unrequested
    extra sections, tutorials, or boilerplate expansion.
