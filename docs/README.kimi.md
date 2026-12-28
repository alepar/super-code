# super-code for Kimi Code

Guide for using `super-code` and `super-roast` with [Kimi Code](https://github.com/MoonshotAI/kimi-code).

## Prerequisites

- Kimi Code installed
- Go 1.26+ on `PATH` (used on first workflow run to auto-build and cache the versioned `super-code` binary with its pinned `alepar/super` engine)

## Installation

Install directly from GitHub inside Kimi Code:

```text
/plugins install https://github.com/alepar/super-code
```

To test a specific branch before a release is tagged:

```text
/plugins install https://github.com/alepar/super-code/tree/main
```

Kimi Code applies plugin changes to new sessions. Start a fresh session with `/new` after installing or updating.

## How It Works

The Kimi plugin manifest lives at `.kimi-plugin/plugin.json`:

1. Points Kimi Code at the bundled `skills/` directory (`super-code` and `super-roast`).
2. Provides Kimi-specific tool mapping through `skillInstructions` (`AskUserQuestion`, `TodoList`, `Agent`, `Skill`, `Read`, `Write`, `Edit`, `Bash`, `Grep`, `Glob`, `FetchURL`, `WebSearch`).

There is no session-start prompt injection; routine coding proceeds without workflow overhead until you invoke `/super-code` or `/super-roast`.

## Updating

Open `/plugins`, select `super-code`, update it, and start a fresh session with `/new`.
