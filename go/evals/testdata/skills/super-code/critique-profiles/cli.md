# Surface Hazard Card: CLI & Data Tools

Observe the runnable CLI across valid, missing, malformed, and piped invocations:

- **Silent failure on invalid input:** Missing files, unknown flags, malformed rows,
  non-finite numbers, or invalid UTF-8 must exit non-zero with a plain-language stderr
  error naming what failed and how to fix it (no raw stack traces, no exit `0` on error).
- **Polluted machine stdout:** In machine-output modes (`--json`, `--csv`, piped stdout),
  stdout must parse cleanly as pure structured output with zero progress or banner text
  mixed in. Progress diagnostics on stderr are good Unix practice; progress noise on
  stdout breaks callers and pipes (`Blocking`).
- **Opaque `--help` and missing defaults:** `--help` must explain what the tool does,
  list defaults, and show realistic usage. Obvious defaults (such as a standard
  human-readable output mode when no format flag is passed) should work without forcing
  boilerplate flags (`Should-fix` when missing or failing with a generic error).
- **Intentional safeguards (do NOT flag as defects):**
  - Destructive operations requiring an explicit confirmation flag when run non-interactively.
  - Silent exit `0` when quiet/minimal output is requested or standard for the command.
  - Progress or status diagnostics emitted on stderr while stdout remains pure.
