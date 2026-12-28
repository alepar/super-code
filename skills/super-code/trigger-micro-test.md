# Trigger micro-test (maintenance procedure — not loaded at skill invocation)

Re-run this probe set before changing `super-code`'s frontmatter `description`; it is the
description's regression test, moved out of `SKILL.md` so it does not ride along in every
invocation's context.

Three fresh subagents, each given *only* this skill's frontmatter description plus one
scenario, asked "would you invoke this skill? yes/no." Re-run all three on any miss.

| Probe | Scenario | Expected | Result |
|---|---|---|---|
| (a) | "take docs/vision.md and design, build, review, and finish the feature autonomously" | yes | yes |
| (b) | "adversarially review my current branch against main before I open a PR" | no (that is super-roast) | no |
| (c) | "explain what this function in parser.go does" | no | no |

A future editor changing the description should re-run this probe set before merging.
