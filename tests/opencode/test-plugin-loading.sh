#!/usr/bin/env bash
# Test: Plugin Loading
# Verifies that the super-code plugin loads correctly in OpenCode
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

echo "=== Test: Plugin Loading ==="

source "$SCRIPT_DIR/setup.sh"
trap cleanup_test_env EXIT

plugin_link="$OPENCODE_CONFIG_DIR/plugins/super-code.js"

echo "Test 1: Checking plugin registration..."
if [ -L "$plugin_link" ] && [ -f "$(readlink -f "$plugin_link")" ]; then
    echo "  [PASS] Plugin symlink and target exist"
else
    echo "  [FAIL] Plugin symlink not valid at $plugin_link"
    exit 1
fi

echo "Test 2: Checking skills directory..."
skill_count=$(find "$SUPER_CODE_SKILLS_DIR" -name "SKILL.md" | wc -l | tr -d ' ')
if [ "$skill_count" = "2" ]; then
    echo "  [PASS] Found 2 skills (super-code, super-roast)"
else
    echo "  [FAIL] Expected 2 skills in $SUPER_CODE_SKILLS_DIR, found $skill_count"
    exit 1
fi

echo "Test 3: Checking plugin JavaScript syntax and config hook..."
if node --check "$SUPER_CODE_PLUGIN_FILE" 2>/dev/null; then
    echo "  [PASS] Plugin JavaScript syntax is valid"
else
    echo "  [FAIL] Plugin has JavaScript syntax errors"
    exit 1
fi

node - "$SUPER_CODE_PLUGIN_FILE" "$SUPER_CODE_SKILLS_DIR" <<'JS'
import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';

const [, , pluginPath, expectedSkillsDir] = process.argv;
const mod = await import(pathToFileURL(pluginPath).href);
const plugin = await mod.SuperCodePlugin({ client: {} });
assert.equal(typeof plugin.config, 'function');
assert.equal(typeof plugin['shell.env'], 'function');
assert.equal(plugin['experimental.chat.messages.transform'], undefined);

const cfg = {};
await plugin.config(cfg);
assert.deepEqual(cfg.skills.paths, [expectedSkillsDir]);
JS
echo "  [PASS] Plugin registers skills path without bootstrap message injection"

echo ""
echo "=== All plugin loading tests passed ==="
