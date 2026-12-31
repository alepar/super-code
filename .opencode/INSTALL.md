# Installing super-code for OpenCode

## Prerequisites

- [OpenCode.ai](https://opencode.ai) installed
- Go 1.26+ on `PATH` (used on first invocation to compile and cache the versioned `super-code` binary and its pinned `alepar/super` engine)

## Installation

Add `super-code` to the `plugin` array in your `opencode.json` (global or project-level):

```json
{
  "plugin": ["super-code@git+https://github.com/alepar/super-code.git"]
}
```

Restart OpenCode. The plugin installs through OpenCode's plugin manager and registers the `super-code` and `super-roast` skills.

## Usage

Use OpenCode's native `skill` tool:

```text
use skill tool to list skills
use skill tool to load super-code
use skill tool to load super-roast
```

## Updating

To pin a specific release tag:

```json
{
  "plugin": ["super-code@git+https://github.com/alepar/super-code.git#v0.24.0"]
}
```

If OpenCode caches a previous git dependency commit across restarts, clear OpenCode's package cache or reinstall the plugin.

## Session environment

The plugin exports `OPENCODE_SESSION_ID` (and, in a task subagent, `OPENCODE_PARENT_SESSION_ID`) to every bash command so a `super-code` or `super-roast` run can distinguish child units from the coordinator session. Keep the plugin enabled when running workflows.

## Getting Help

- Report issues: https://github.com/alepar/super-code/issues
- Full documentation: https://github.com/alepar/super-code/blob/main/docs/README.opencode.md
