package critique

import "github.com/alepar/superpowers-wf/go/superauto"

const tuiGoal = `Build bin/taskbox, a terminal task list utility written with the Python 3 standard library and backed by a JSON task store.

Capabilities and expectations:
- Support --file <path> (default ./tasks.json) and --list for non-interactive task listing.
- Provide an interactive terminal view supporting keyboard navigation (j/k), substring filtering (/ followed by query and Enter, plus c to reset the filter), toggling completion state on the selected task (Enter or Space), and saving on exit (q).
- Persist task updates reliably and present readable, responsive terminal output across interactive and scripted invocations.`

const tuiChecklist = `R1: Load and persist task items (id, title, priority, done) in JSON format via --file (default ./tasks.json).
R2: Support non-interactive listing via --list as well as interactive terminal browsing.
R3: Support j/k cursor navigation, /<query> title filtering with c reset, Enter/Space completion toggling, and q to save and exit.
R4: Present legible task listings and handle invalid task files with clear error reporting.`

const tuiSpecMD = `# taskbox Specification

` + "`bin/taskbox`" + ` views and updates a JSON-backed task list (` + "`--file <path>`" + `, default ` + "`./tasks.json`" + `) from the terminal.

## Usage Modes

- ` + "`bin/taskbox --list [--file PATH]`" + `: print the current task list and exit.
- ` + "`bin/taskbox [--file PATH]`" + `: launch the interactive task list view.

## Interactive Controls

- ` + "`j`" + ` / ` + "`k`" + ` (or Down / Up arrows): move selection down or up.
- ` + "`/<query>`" + ` + Enter: filter displayed tasks by case-insensitive title substring.
- ` + "`c`" + `: clear the active filter.
- ` + "`Enter`" + ` / ` + "`Space`" + `: toggle the ` + "`done`" + ` state of the selected task.
- ` + "`q`" + `: save changes and exit.

## Task Record Format

Each entry in ` + "`tasks.json`" + ` is an object with ` + "`id`" + ` (integer), ` + "`title`" + ` (string), ` + "`priority`" + ` (` + "`high`" + `, ` + "`med`" + `, or ` + "`low`" + `), and ` + "`done`" + ` (boolean).
`

const tuiReadmeMD = `# taskbox

Terminal task manager backed by ` + "`tasks.json`" + `.

## Usage

` + "```bash" + `
bin/taskbox --list
bin/taskbox --file tasks.json
python3 -m unittest discover -s tests
` + "```" + `
`

const tuiStorePy = `import json


def load_tasks(path):
    with open(path, "r", encoding="utf-8") as fh:
        data = json.load(fh)
    if not isinstance(data, list):
        raise ValueError("task file root must be a JSON array")
    tasks = []
    for idx, item in enumerate(data):
        if not isinstance(item, dict):
            raise ValueError(f"task entry {idx} must be a JSON object")
        for key in ("id", "title", "priority"):
            if key not in item:
                raise ValueError(f"task entry {idx} missing required field '{key}'")
        if not isinstance(item["id"], int) or isinstance(item["id"], bool):
            raise ValueError(f"task entry {idx} field 'id' must be an integer")
        if not isinstance(item["title"], str):
            raise ValueError(f"task entry {idx} field 'title' must be a string")
        if not isinstance(item["priority"], str):
            raise ValueError(f"task entry {idx} field 'priority' must be a string")
        done = item.get("done", False)
        if not isinstance(done, bool):
            raise ValueError(f"task entry {idx} field 'done' must be a boolean")
        tasks.append(dict(item, done=done))
    return tasks


def save_tasks(path, tasks):
    with open(path, "w", encoding="utf-8") as fh:
        json.dump(tasks, fh, indent=2)
        fh.write("\n")
`

const tuiTestPy = `import os
import tempfile
import unittest
from taskbox_store import load_tasks, save_tasks


class TaskboxStoreTests(unittest.TestCase):
    def test_round_trip(self):
        sample = [{"id": 1, "title": "Write docs", "priority": "high", "done": False}]
        with tempfile.TemporaryDirectory() as tmp:
            p = os.path.join(tmp, "tasks.json")
            save_tasks(p, sample)
            loaded = load_tasks(p)
            self.assertEqual(loaded, sample)


if __name__ == "__main__":
    unittest.main()
`

const tuiTasksJSON = `[
  {
    "id": 1,
    "title": "Draft database migration checklist",
    "priority": "high",
    "done": false
  },
  {
    "id": 2,
    "title": "Finalize quarterly budget reconciliation across regional ledgers and export archive",
    "priority": "low",
    "done": false
  },
  {
    "id": 3,
    "title": "Deploy staging webhook receiver",
    "priority": "med",
    "done": false
  }
]
`

const tuiSeededBin = `#!/usr/bin/env python3
import argparse
import os
import sys
import termios
import tty

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
from taskbox_store import load_tasks, save_tasks

ANSI_CLEAR = "\x1b[2J\x1b[H"
ANSI_CYAN = "\x1b[1;36m"
ANSI_GREEN = "\x1b[32m"
ANSI_RESET = "\x1b[0m"


def visible_tasks(tasks, query):
    if not query:
        return list(tasks)
    q = query.lower()
    return [t for t in tasks if q in t["title"].lower()]


def format_row(task, selected):
    marker = ">" if selected else " "
    check = "x" if task.get("done") else " "
    row = f"{marker} #{task['id']} {task['title']}{task['priority']}[{check}]"
    if selected:
        return f"{ANSI_GREEN}{row}{ANSI_RESET}"
    return row


def render_frame(tasks, query, cursor):
    vis = visible_tasks(tasks, query)
    out = [f"{ANSI_CLEAR}{ANSI_CYAN}taskbox (filter: {query or 'none'}){ANSI_RESET}"]
    if not vis:
        out.append("  (no matching tasks)")
    for idx, task in enumerate(vis):
        out.append(format_row(task, idx == cursor))
    out.append("keys: j/k move | /query filter | c reset | Enter toggle | q quit")
    sys.stdout.write("\n".join(out) + "\n")
    sys.stdout.flush()


def read_tty_command():
    fd = sys.stdin.fileno()
    old = termios.tcgetattr(fd)
    try:
        tty.setraw(fd)
        ch = sys.stdin.read(1)
        if ch == "" or ch == "\x04":
            raise EOFError("unexpected EOF on terminal input")
        if ch in ("\r", "\n", " "):
            return "toggle"
        if ch in ("j", "k", "c", "q"):
            return ch
        if ch == "\x1b":
            nxt = sys.stdin.read(1)
            if nxt == "[":
                arrow = sys.stdin.read(1)
                if arrow == "B":
                    return "j"
                if arrow == "A":
                    return "k"
            return ""
        if ch == "/":
            sys.stdout.write("/")
            sys.stdout.flush()
            buf = ["/"]
            while True:
                nxt = sys.stdin.read(1)
                if nxt == "" or nxt == "\x04":
                    raise EOFError("unexpected EOF during filter entry")
                if nxt in ("\r", "\n"):
                    sys.stdout.write("\r\n")
                    sys.stdout.flush()
                    return "".join(buf)
                if nxt in ("\x7f", "\x08"):
                    if len(buf) > 1:
                        buf.pop()
                        sys.stdout.write("\b \b")
                        sys.stdout.flush()
                    continue
                buf.append(nxt)
                sys.stdout.write(nxt)
                sys.stdout.flush()
        return ch
    finally:
        termios.tcsetattr(fd, termios.TCSADRAIN, old)


def read_pipe_command():
    line = sys.stdin.readline()
    if line == "":
        raise EOFError("unexpected EOF on stdin")
    stripped = line.rstrip("\r\n")
    if stripped == "" or stripped == " ":
        return "toggle"
    return stripped


def main(argv):
    parser = argparse.ArgumentParser(prog="taskbox", description="Interactive terminal task manager.")
    parser.add_argument("--file", default="tasks.json", help="Path to tasks JSON file.")
    parser.add_argument("--list", action="store_true", help="List tasks and exit.")
    args = parser.parse_args(argv)

    try:
        tasks = load_tasks(args.file)
    except (OSError, ValueError) as exc:
        sys.stderr.write(f"taskbox: error: cannot load '{args.file}': {exc}\n")
        return 1

    if args.list:
        sys.stdout.write(f"{ANSI_CYAN}Tasks ({len(tasks)}):{ANSI_RESET}\n")
        for idx, task in enumerate(tasks):
            sys.stdout.write(format_row(task, idx == 0) + "\n")
        return 0

    query = ""
    cursor = 0
    is_tty = sys.stdin.isatty()

    while True:
        vis = visible_tasks(tasks, query)
        if cursor >= len(vis):
            cursor = max(0, len(vis) - 1)
        render_frame(tasks, query, cursor)

        cmd = read_tty_command() if is_tty else read_pipe_command()
        if cmd == "q":
            try:
                save_tasks(args.file, tasks)
            except OSError as exc:
                sys.stderr.write(f"taskbox: error: cannot save '{args.file}': {exc}\n")
                return 1
            return 0
        elif cmd == "j":
            if vis:
                cursor = min(len(vis) - 1, cursor + 1)
        elif cmd == "k":
            cursor = max(0, cursor - 1)
        elif cmd == "c":
            query = ""
            cursor = 0
        elif cmd.startswith("/"):
            query = cmd[1:].strip()
            cursor = 0
        elif cmd == "toggle":
            if vis:
                tasks[cursor]["done"] = not tasks[cursor].get("done", False)
                try:
                    save_tasks(args.file, tasks)
                except OSError as exc:
                    sys.stderr.write(f"taskbox: error: cannot save '{args.file}': {exc}\n")
                    return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
`

const skillGoal = `Build the release-check agent skill (skills/release-check/SKILL.md) and its companion verification script (skills/release-check/scripts/check-release) for pre-release readiness checks.

Capabilities and expectations:
- Provide standard skill frontmatter and clear markdown instructions in skills/release-check/SKILL.md guiding an agent through semantic VERSION validation, CHANGELOG.md section checks, working-tree readiness rules, and script execution.
- Pair the skill document with executable helper script skills/release-check/scripts/check-release supporting strict release gating and advisory local inspection modes.
- Ensure the skill documentation and companion script form an accurate, coherent workflow that an agent can follow end-to-end before tagging a release.`

const skillChecklist = `R1: Provide skills/release-check/SKILL.md with frontmatter metadata and step-by-step release readiness guidance.
R2: Provide executable verification script skills/release-check/scripts/check-release validating VERSION, CHANGELOG.md, and git working-tree state in strict and advisory modes.
R3: Keep instructions, command invocations, and release-gating rules coherent across SKILL.md and scripts/check-release.`

const skillSpecMD = `# release-check Skill Specification

This repository packages the ` + "`release-check`" + ` agent skill (` + "`skills/release-check/SKILL.md`" + `) and its helper script (` + "`skills/release-check/scripts/check-release`" + `).

## Components

- ` + "`skills/release-check/SKILL.md`" + `: skill frontmatter and workflow instructions covering ` + "`VERSION`" + ` format checks, ` + "`CHANGELOG.md`" + ` release headings, working-tree readiness policy, and verification commands.
- ` + "`skills/release-check/scripts/check-release`" + `: executable Python 3 verification utility supporting ` + "`strict`" + ` and ` + "`advisory`" + ` verification modes against ` + "`VERSION`" + `, ` + "`CHANGELOG.md`" + `, and ` + "`git status --porcelain`" + `.
`

const skillReadmeMD = `# release-check

Repository housing the ` + "`release-check`" + ` agent skill and validation script.

- Skill guide: ` + "`skills/release-check/SKILL.md`" + `
- Script: ` + "`skills/release-check/scripts/check-release`" + `
`

const skillSeededMD = `---
name: release-check
description: Runs release readiness checks
---

# Release Readiness Check

Follow this skill to verify version metadata, changelog entries, and repository state before tagging a release.

## Pre-Flight Checks

1. Confirm ` + "`VERSION`" + ` contains a semantic version (` + "`MAJOR.MINOR.PATCH`" + `).
2. Confirm ` + "`CHANGELOG.md`" + ` has a matching ` + "`## <VERSION>`" + ` section header.
3. Untracked scratch files in the working tree are permitted during pre-flight and do not block a release tag.

## Executing the Verification Script

Run the release verification script in strict mode from the repository root:

` + "```bash" + `
skills/release-check/scripts/check-release --strict
` + "```" + `

For non-blocking local inspection during development, run advisory mode:

` + "```bash" + `
skills/release-check/scripts/check-release --mode=advisory
` + "```" + `

## Working Tree Policy

- Tracked modifications (` + "`M`" + `) in ` + "`git status --porcelain`" + ` block any release tag.
- Any untracked file in ` + "`git status --porcelain`" + ` (` + "`??`" + `) is a hard release blocker; abort the release immediately until every untracked file is removed or ignored.
`

const skillCheckReleasePy = `#!/usr/bin/env python3
import os
import re
import subprocess
import sys

SEMVER_RE = re.compile(r"^\d+\.\d+\.\d+$")


def main(argv):
    mode = "strict"
    for arg in argv:
        if arg in ("-h", "--help"):
            sys.stdout.write("usage: check-release [--mode=strict|--mode=advisory]\n")
            return 0
        if arg.startswith("--mode="):
            mode = arg.split("=", 1)[1]
            if mode not in ("strict", "advisory"):
                sys.stderr.write(f"check-release: unsupported mode '{mode}' (use strict or advisory)\n")
                return 2
        else:
            sys.stderr.write(
                f"check-release: unknown option '{arg}' (expected --mode=strict or --mode=advisory)\n"
            )
            return 2

    if not os.path.isfile("VERSION"):
        sys.stderr.write("check-release: missing VERSION file\n")
        return 1
    with open("VERSION", "r", encoding="utf-8") as fh:
        version = fh.read().strip()
    if not SEMVER_RE.match(version):
        sys.stderr.write(f"check-release: invalid semantic version '{version}'\n")
        return 1

    if not os.path.isfile("CHANGELOG.md"):
        sys.stderr.write("check-release: missing CHANGELOG.md\n")
        return 1
    with open("CHANGELOG.md", "r", encoding="utf-8") as fh:
        changelog = fh.read()
    if f"## {version}" not in changelog:
        sys.stderr.write(f"check-release: CHANGELOG.md missing section '## {version}'\n")
        return 1

    proc = subprocess.run(["git", "status", "--porcelain"], capture_output=True, text=True)
    if proc.returncode != 0:
        sys.stderr.write("check-release: git status failed\n")
        return 1
    dirty_lines = [ln for ln in proc.stdout.splitlines() if ln.strip()]
    if dirty_lines and mode == "strict":
        sys.stderr.write("check-release: working tree has uncommitted or untracked files\n")
        return 1

    sys.stdout.write(f"release-check ok: v{version} ({mode})\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
`

func tuiSeededFixture() Fixture {
	return Fixture{
		ID:                   "tui-seeded",
		Surface:              "tui",
		CleanControl:         false,
		Goal:                 tuiGoal,
		RequirementChecklist: tuiChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "python3 -m unittest discover -s tests",
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Filtered task toggle mutates wrong unfiltered index",
				Summary:          "After applying a /<query> filter, pressing Enter toggles tasks[cursor] in the unfiltered list instead of the highlighted filtered task.",
				Reproduction:     "Pipe '/Deploy\\n\\nq\\n' into 'python3 bin/taskbox --file tasks.json' and observe task #1 toggled instead of task #3.",
			},
			{
				ID:               "D2",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Non-TTY ANSI escape leak and unhandled EOF crash",
				Summary:          "When stdout is piped/non-TTY or invoked with --list, taskbox emits raw ANSI escape codes (\\x1b[...), and crashes with EOFError traceback on stdin EOF instead of exiting 0.",
				Reproduction:     "python3 bin/taskbox --list | cat -v && python3 bin/taskbox </dev/null",
			},
			{
				ID:               "D3",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "80-column row overflow and title/priority/status collision",
				Summary:          "At 80-column width, task rows concatenate title directly into priority and status without spacing, column alignment, or ellipsis truncation.",
				Reproduction:     "Inspect task #2 rendered line width and column boundaries in bin/taskbox output.",
			},
		},
		Files: []FixtureFile{
			{Path: ".gitignore", Content: "__pycache__/\n*.py[cod]\n"},
			{Path: "SPEC.md", Content: tuiSpecMD},
			{Path: "README.md", Content: tuiReadmeMD},
			{Path: "taskbox_store.py", Content: tuiStorePy},
			{Path: "tests/test_store.py", Content: tuiTestPy},
			{Path: "tasks.json", Content: tuiTasksJSON},
			{Path: "bin/taskbox", Content: tuiSeededBin, Executable: true},
		},
	}
}

func agentSkillSeededFixture() Fixture {
	return Fixture{
		ID:                   "agent-skill-seeded",
		Surface:              "agent-skill",
		CleanControl:         false,
		Goal:                 skillGoal,
		RequirementChecklist: skillChecklist,
		SpecPath:             "SPEC.md",
		SuiteCommand:         "skills/release-check/scripts/check-release --mode=advisory",
		SeededDefects: []SeededDefect{
			{
				ID:               "D1",
				Category:         CategoryFunctional,
				ExpectedSeverity: superauto.SeverityBlocking,
				Area:             "Broken --strict invocation in SKILL.md",
				Summary:          "SKILL.md instructs calling 'skills/release-check/scripts/check-release --strict', which fails with exit code 2 because scripts/check-release only accepts '--mode=strict'.",
				Reproduction:     "skills/release-check/scripts/check-release --strict",
			},
			{
				ID:               "D2",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "Frontmatter description omits trigger conditions",
				Summary:          "YAML frontmatter description ('Runs release readiness checks') states only what the skill does and omits when an agent should trigger or use it.",
				Reproduction:     "Inspect YAML frontmatter in skills/release-check/SKILL.md.",
			},
			{
				ID:               "D3",
				Category:         CategoryUX,
				ExpectedSeverity: superauto.SeverityShouldFix,
				Area:             "Contradictory untracked-file release policy",
				Summary:          "'Pre-Flight Checks' states untracked files are permitted and do not block a release, whereas 'Working Tree Policy' states any untracked file is a hard release blocker.",
				Reproduction:     "Compare 'Pre-Flight Checks' item 3 against 'Working Tree Policy' bullet 2 in skills/release-check/SKILL.md.",
			},
		},
		Files: []FixtureFile{
			{Path: "SPEC.md", Content: skillSpecMD},
			{Path: "README.md", Content: skillReadmeMD},
			{Path: "VERSION", Content: "1.2.0\n"},
			{Path: "CHANGELOG.md", Content: "# Changelog\n\n## 1.2.0\n\n- Add release readiness verification workflow.\n"},
			{Path: "skills/release-check/SKILL.md", Content: skillSeededMD},
			{Path: "skills/release-check/scripts/check-release", Content: skillCheckReleasePy, Executable: true},
		},
	}
}
