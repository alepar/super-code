import os
from pathlib import Path


def _skills_dir() -> str:
    """Locate the bundled skills/ tree for either supported install layout.

    - git-clone install (`hermes plugins install alepar/super-code`): the plugin
      dir is the repo root, so `.hermes-plugin/` and `skills/` are siblings and
      this module resolves `../skills`.
    - flattened install (plugin files copied to the plugin dir root): `skills/`
      sits next to this module.

    Raises loudly when neither matches so a broken install never silently skips
    skill registration.
    """
    here = os.path.dirname(os.path.realpath(__file__))
    candidates = (
        os.path.realpath(os.path.join(here, "..", "skills")),
        os.path.realpath(os.path.join(here, "skills")),
    )
    for cand in candidates:
        if os.path.isfile(os.path.join(cand, "super-code", "SKILL.md")):
            return cand
    raise RuntimeError(
        "super-code plugin: cannot find the skills/ tree "
        f"(looked at {candidates}). Reinstall with "
        "`hermes plugins install alepar/super-code`."
    )


def register(ctx):
    skills_dir = _skills_dir()

    # Register every bundled skill with Hermes' native loader so skill_view can
    # load them on demand. register_skill requires a pathlib.Path.
    for name in sorted(os.listdir(skills_dir)):
        skill_md = os.path.join(skills_dir, name, "SKILL.md")
        if os.path.isfile(skill_md):
            ctx.register_skill(name, Path(skill_md))
