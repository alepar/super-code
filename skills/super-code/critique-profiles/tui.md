# Surface Hazard Card: Interactive Terminal & TUI Apps

Observe both scripted interactive keystroke sequences and non-interactive/piped runs:

- **Stale index after view transforms:** Filtering, searching, or sorting changes which
  items are visible. Action keys (`Enter`, `Space`, toggle, delete, open) after a filter
  or sort must act on the *highlighted filtered item*, never an unfiltered underlying row
  index (`Blocking`).
- **Non-TTY ANSI leaks and EOF crashes:** When stdout is not a TTY (piped or
  non-interactive output), strip ANSI escape sequences unless color is explicitly forced.
  Closing stdin (EOF without an explicit quit key) must exit cleanly without tracebacks,
  broken terminal modes, or hangs.
- **80-column collision and clipping:** Render views at 80 columns. Long labels or values
  must wrap or truncate cleanly with column boundaries intact, never overflowing 80
  columns or colliding adjacent fields into ambiguity.
- **Intentional TUI choices (do NOT flag as defects):**
  - Minimal ASCII/Unicode borders, restrained terminal palettes, or line-oriented
    non-PTY fallbacks when interactive state transitions and 80-column legibility hold.
