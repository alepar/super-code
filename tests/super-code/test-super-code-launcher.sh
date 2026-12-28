#!/usr/bin/env bash
# Tests for skills/super-code/scripts/super-code: POSIX sh auto-build & cache
# behavior for both full checkouts (go.mod present -> go build) and skills-only
# plugin installs (no go.mod -> go install @v<ver>), atomic cache placement,
# version isolation, SUPER_CODE_BIN / SUPER_CODE_ASSETS overrides, and portable
# version extraction without jq or python3.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
LAUNCHER_SRC="$REPO_ROOT/skills/super-code/scripts/super-code"

T="$(mktemp -d)"
trap 'rm -rf "$T"' EXIT
FAILURES=0

pass() { echo "  [PASS] $1"; }
fail() { echo "  [FAIL] $1"; FAILURES=$((FAILURES + 1)); }
assert_eq() {
  if [ "$1" = "$2" ]; then
    pass "$3"
  else
    fail "$3"
    echo "    expected: $2"
    echo "    got:      $1"
  fi
}
assert_has() {
  if grep -qF -- "$2" <<<"$1"; then
    pass "$3"
  else
    fail "$3"
    echo "    missing: $2"
    echo "    in:      $1"
  fi
}

# Create stub `go` toolchain that logs every call and emits an executable stub
# binary printing its own path, SUPER_CODE_ASSETS, and arguments.
STUB_BIN="$T/stub-bin"
GO_LOG="$T/go-calls.log"
mkdir -p "$STUB_BIN"
: >"$GO_LOG"

cat >"$STUB_BIN/go" <<'EOF'
#!/bin/sh
set -eu
printf 'cwd=%s args=%s gobin=%s\n' "$(pwd)" "$*" "${GOBIN:-}" >>"$STUB_GO_LOG"
cmd="${1:-}"
shift || true
if [ "$cmd" = "build" ]; then
  out=""
  pkg=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      -o) out="$2"; shift 2 ;;
      *) pkg="$1"; shift ;;
    esac
  done
  [ -n "$out" ] && [ "$pkg" = "./go/cmd/super-code" ] || exit 2
  cat >"$out" <<'BIN'
#!/bin/sh
printf 'mode=build bin=%s assets=%s args=%s\n' "$0" "${SUPER_CODE_ASSETS:-}" "$*"
BIN
  chmod +x "$out"
  exit 0
fi
if [ "$cmd" = "install" ]; then
  pkg="${1:-}"
  [ -n "${GOBIN:-}" ] || exit 2
  mkdir -p "$GOBIN"
  cat >"$GOBIN/super-code" <<BIN
#!/bin/sh
printf 'mode=install pkg=%s bin=%s assets=%s args=%s\n' "$pkg" "\$0" "\${SUPER_CODE_ASSETS:-}" "\$*"
BIN
  chmod +x "$GOBIN/super-code"
  exit 0
fi
exit 2
EOF
chmod +x "$STUB_BIN/go"

echo "== checkout mode (go.mod present -> go build & cache)"
P1="$T/plugin-checkout"
mkdir -p "$P1/.claude-plugin" "$P1/skills/super-code/scripts"
cp "$LAUNCHER_SRC" "$P1/skills/super-code/scripts/super-code"
chmod +x "$P1/skills/super-code/scripts/super-code"
printf 'module github.com/alepar/super-code\n\ngo 1.26\n' >"$P1/go.mod"
cat >"$P1/.claude-plugin/plugin.json" <<'JSON'
{
  "name": "super-code",
  "version": "0.18.0"
}
JSON

CACHE="$T/cache"
P1_REAL="$(cd "$P1" && pwd)"
out1=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$CACHE" \
  /bin/sh "$P1/skills/super-code/scripts/super-code" run supercode --help)
want_bin="$CACHE/super-code/bin/v0.18.0/super-code"
[ -x "$want_bin" ] && pass "cached binary created at v0.18.0/super-code" || fail "cached binary created at v0.18.0/super-code"
assert_eq "$out1" "mode=build bin=$want_bin assets=$P1_REAL args=run supercode --help" "first run builds, exports SUPER_CODE_ASSETS, forwards args"
assert_eq "$(wc -l <"$GO_LOG" | tr -d ' ')" "1" "go build invoked once on cold cache"
assert_has "$(cat "$GO_LOG")" "cwd=$P1_REAL args=build -o " "go build ran inside PLUGIN_ROOT"
assert_eq "$(find "$CACHE/super-code/bin/v0.18.0" -maxdepth 1 -name '.*' | wc -l | tr -d ' ')" "0" "no temporary build files left behind"

out2=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$CACHE" \
  /bin/sh "$P1/skills/super-code/scripts/super-code" wf status)
assert_eq "$out2" "mode=build bin=$want_bin assets=$P1_REAL args=wf status" "second run uses cached binary"
assert_eq "$(wc -l <"$GO_LOG" | tr -d ' ')" "1" "cache hit does not invoke go again"

# Version bump isolates new binary under v0.19.0 without clobbering v0.18.0
cat >"$P1/.claude-plugin/plugin.json" <<'JSON'
{
  "name": "super-code",
  "version": "0.19.0"
}
JSON
out3=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$CACHE" \
  /bin/sh "$P1/skills/super-code/scripts/super-code" profiles)
assert_eq "$out3" "mode=build bin=$CACHE/super-code/bin/v0.19.0/super-code assets=$P1_REAL args=profiles" "version bump builds into v0.19.0 cache dir"
[ -x "$want_bin" ] && pass "prior v0.18.0 cached binary preserved" || fail "prior v0.18.0 cached binary preserved"
assert_eq "$(wc -l <"$GO_LOG" | tr -d ' ')" "2" "version bump invoked go build once for new version"

echo "== skills-only plugin mode (no go.mod, .codex-plugin fallback -> go install)"
P2="$T/plugin-light"
mkdir -p "$P2/.codex-plugin" "$P2/skills/super-code/scripts"
cp "$LAUNCHER_SRC" "$P2/skills/super-code/scripts/super-code"
chmod +x "$P2/skills/super-code/scripts/super-code"
cat >"$P2/.codex-plugin/plugin.json" <<'JSON'
{
  "name": "super-code",
  "version": "1.2.3"
}
JSON
P2_REAL="$(cd "$P2" && pwd)"
out4=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$CACHE" \
  /bin/sh "$P2/skills/super-code/scripts/super-code" run superroast --help)
want_bin2="$CACHE/super-code/bin/v1.2.3/super-code"
assert_eq "$out4" "mode=install pkg=github.com/alepar/super-code/go/cmd/super-code@v1.2.3 bin=$want_bin2 assets=$P2_REAL args=run superroast --help" "skills-only install fetches matching @v1.2.3 binary via go install"
assert_eq "$(find "$CACHE/super-code/bin/v1.2.3" -maxdepth 1 -name '.install.*' | wc -l | tr -d ' ')" "0" "temporary GOBIN directory removed after atomic move"

echo "== portable sed version reader (no jq or python3) & env overrides"
MIN_BIN="$T/min-bin"
mkdir -p "$MIN_BIN"
for tool in dirname basename sed mkdir mktemp chmod mv rmdir cat printf pwd; do
  if p=$(command -v "$tool" 2>/dev/null) && [ -x "$p" ]; then
    ln -sf "$p" "$MIN_BIN/$tool"
  fi
done
ln -sf "$STUB_BIN/go" "$MIN_BIN/go"

out5=$(STUB_GO_LOG="$GO_LOG" PATH="$MIN_BIN" XDG_CACHE_HOME="$T/min-cache" \
  SUPER_CODE_ASSETS="/custom/assets" \
  /bin/sh "$P2/skills/super-code/scripts/super-code" models supercode)
assert_eq "$out5" "mode=install pkg=github.com/alepar/super-code/go/cmd/super-code@v1.2.3 bin=$T/min-cache/super-code/bin/v1.2.3/super-code assets=/custom/assets args=models supercode" "works without jq/python3 and preserves explicit SUPER_CODE_ASSETS"

CUSTOM_BIN="$T/custom-super-code"
cat >"$CUSTOM_BIN" <<'EOF'
#!/bin/sh
printf 'custom-bin assets=%s args=%s\n' "${SUPER_CODE_ASSETS:-}" "$*"
EOF
chmod +x "$CUSTOM_BIN"
before_lines=$(wc -l <"$GO_LOG" | tr -d ' ')
out6=$(STUB_GO_LOG="$GO_LOG" PATH="$MIN_BIN" SUPER_CODE_BIN="$CUSTOM_BIN" \
  /bin/sh "$P1/skills/super-code/scripts/super-code" next)
assert_eq "$out6" "custom-bin assets=$P1_REAL args=next" "SUPER_CODE_BIN override runs directly"
assert_eq "$(wc -l <"$GO_LOG" | tr -d ' ')" "$before_lines" "SUPER_CODE_BIN override skips go"

echo "== invalid version refusal"
P3="$T/plugin-bad"
mkdir -p "$P3/.claude-plugin" "$P3/skills/super-code/scripts"
cp "$LAUNCHER_SRC" "$P3/skills/super-code/scripts/super-code"
printf '{"name":"super-code","version":"../evil"}\n' >"$P3/.claude-plugin/plugin.json"
rc=0
STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$CACHE" \
  /bin/sh "$P3/skills/super-code/scripts/super-code" >/dev/null 2>"$T/bad.err" || rc=$?
[ "$rc" -ne 0 ] && pass "path-traversal version rejected" || fail "path-traversal version rejected"

if [ "$FAILURES" -gt 0 ]; then
  echo "test-super-code-launcher: $FAILURES failure(s)"
  exit 1
fi
echo "test-super-code-launcher: all tests passed"
