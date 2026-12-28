#!/usr/bin/env bash
# Setup script for OpenCode plugin tests
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"

export TEST_HOME
TEST_HOME=$(mktemp -d)
export HOME="$TEST_HOME"
export XDG_CONFIG_HOME="$TEST_HOME/.config"
export OPENCODE_CONFIG_DIR="$TEST_HOME/.config/opencode"

SUPER_CODE_DIR="$OPENCODE_CONFIG_DIR/super-code"
SUPER_CODE_SKILLS_DIR="$SUPER_CODE_DIR/skills"
SUPER_CODE_PLUGIN_FILE="$SUPER_CODE_DIR/.opencode/plugins/super-code.js"

mkdir -p "$SUPER_CODE_DIR"
cp -r "$REPO_ROOT/skills" "$SUPER_CODE_DIR/"

mkdir -p "$(dirname "$SUPER_CODE_PLUGIN_FILE")"
cp "$REPO_ROOT/.opencode/plugins/super-code.js" "$SUPER_CODE_PLUGIN_FILE"

mkdir -p "$OPENCODE_CONFIG_DIR/plugins"
ln -sf "$SUPER_CODE_PLUGIN_FILE" "$OPENCODE_CONFIG_DIR/plugins/super-code.js"

mkdir -p "$OPENCODE_CONFIG_DIR/skills/personal-test"
cat > "$OPENCODE_CONFIG_DIR/skills/personal-test/SKILL.md" <<'EOF'
---
name: personal-test
description: Test personal skill for verification
---
# Personal Test Skill

PERSONAL_SKILL_MARKER_12345
EOF

mkdir -p "$TEST_HOME/test-project/.opencode/skills/project-test"
cat > "$TEST_HOME/test-project/.opencode/skills/project-test/SKILL.md" <<'EOF'
---
name: project-test
description: Test project skill for verification
---
# Project Test Skill

PROJECT_SKILL_MARKER_67890
EOF

cleanup_test_env() {
    if [ -n "${TEST_HOME:-}" ] && [ -d "$TEST_HOME" ]; then
        rm -rf "$TEST_HOME"
    fi
}

export -f cleanup_test_env
export REPO_ROOT
export SUPER_CODE_DIR
export SUPER_CODE_SKILLS_DIR
export SUPER_CODE_PLUGIN_FILE
