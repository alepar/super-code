# Surface Hazard Card: Libraries & SDKs

Exercise the package as an external caller from a standalone scratch program:

- **Stale Quickstart or signature drift:** Write and compile a small out-of-tree consumer
  program in your scratch directory using *only* the README Quickstart and exported
  public API. Renamed functions, missing imports, or uncompilable snippets are `Blocking`.
- **Leaked package-level state across calls:** Invoke the public API multiple times in
  one process with distinct options or inputs. Hidden global caches or mutable singletons
  leaking state from an earlier call into a later call are `Blocking`.
- **Opaque validation errors:** Pass invalid or mistyped values through the public API
  and confirm returned errors name the failing key or field and expected type or format,
  rather than returning a bare generic message (`Should-fix` or `Blocking` per GOAL).
- **Intentional library choices (do NOT flag as defects):**
  - Small, focused exported APIs that omit unrequested convenience wrappers while
    satisfying GOAL cleanly.
