# super-code for OpenCode

Guide for using `super-code` and `super-roast` with [OpenCode.ai](https://opencode.ai).

## Prerequisites

- [OpenCode.ai](https://opencode.ai) installed
- Go 1.26+ on `PATH` (used on first workflow run to auto-build and cache the versioned `super-code` binary with its pinned `alepar/super` engine)

## Installation

Add `super-code` to the `plugin` array in your `opencode.json` (global or project-level):

```json
{
  "plugin": ["super-code@git+https://github.com/alepar/super-code.git"]
}
```

Restart OpenCode. The plugin registers the bundled `skills/` directory (`super-code` and `super-roast`) and exports session environment variables (`OPENCODE_SESSION_ID` and `OPENCODE_PARENT_SESSION_ID`) for workflow child dispatch tracking.

## Usage

Use OpenCode's native `skill` tool to inspect or invoke the workflows:

```text
use skill tool to list skills
use skill tool to load super-code
use skill tool to load super-roast
```

Routine coding proceeds without session-start prompt injection; skills load only when requested.

## Updating

To pin a specific release tag:

```json
{
  "plugin": ["super-code@git+https://github.com/alepar/super-code.git#v0.25.0"]
}
```

## Troubleshooting

1. Check OpenCode logs: `opencode run --print-logs "hello" 2>&1 | grep -i super-code`
2. Verify the `plugin` entry in `opencode.json`.
3. Ensure `go version` reports Go 1.26 or later on `PATH`.

## Getting Help

- Issues: https://github.com/alepar/super-code/issues
- Repository: https://github.com/alepar/super-code
