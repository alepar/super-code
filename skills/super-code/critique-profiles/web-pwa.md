# Surface Hazard Card: Web & Browser UI (HTML / CSS / JS / PWA)

Exercise real DOM event handlers and computed/rendered styles, not static HTML alone:

- **Visual-only severity:** Inspect rendered foreground/background contrast across tabs,
  active states, alerts, and error banners. Essential text rendered unreadable (near-zero
  contrast) or breaking a stated visual requirement in GOAL/SPEC is `Blocking`. Minor
  spacing or aesthetic polish that stays legible and breaks no stated requirement is `Nit`
  (never `Blocking` or `Should-fix`).
- **Empty and invalid form submissions:** Submit empty, whitespace-only, negative, and
  non-numeric inputs independently. Invalid submissions must show clear validation
  feedback and leave existing data and aggregates intact — never appending broken records.
- **Headless browser hang hygiene:** Use ephemeral debug ports, drain or ignore browser
  stdout/stderr pipes, bound browser scripts with timeouts, and tear down child processes
  on exit; if a browser check stalls, investigate and work around it or abstain honestly.
- **Honest visual abstention:** If no browser, screenshot tool, or computed-style/DOM
  probe can complete a visual check, abstain via `unverifiedRequirements` (or note the
  gap in `summary`) rather than guessing.
- **Intentional UI choices (do NOT flag as defects):**
  - Restrained palettes and compact, high-density layouts that remain legible,
    responsive, and meet contrast ratios.
