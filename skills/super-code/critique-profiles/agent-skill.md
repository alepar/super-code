# Surface Hazard Card: Agent Skills, Prompts & Helper Scripts

Consume `SKILL.md` as an agent deciding when to trigger it and executing its rules:

- **Missing trigger conditions in frontmatter:** Check YAML frontmatter `description`:
  because agents select skills from frontmatter before reading the body, `description`
  must state *when to use or trigger* the skill, not only what it does (`Should-fix`).
- **Doc-vs-script flag drift:** Execute every helper script referenced in `SKILL.md` with
  the exact flags, arguments, and paths shown in the prose. Documented flags that the
  script rejects or misinterprets are `Blocking`.
- **Contradictory policy rules across sections:** Read across all sections and tables of
  `SKILL.md` for conflicting rules on the same precondition or failure mode.
- **Intentional skill choices (do NOT flag as defects):**
  - Direct, compact imperative rules without tutorial prose when trigger metadata,
    commands, and policies are coherent.
