#!/usr/bin/env bash
# Tests for skills/super-code/scripts/super-code: POSIX sh auto-build & cache
# behavior for both full checkouts (go.mod present -> go build) and skills-only
# plugin installs (no go.mod -> go install @v<ver>), atomic cache placement,
# version isolation, SUPER_CODE_BIN override, no SUPER_CODE_ASSETS export, and
# portable version extraction without jq or python3.
set -euo pipefail

unset SUPER_CODE_ASSETS || true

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
# binary printing its own path, whether SUPER_CODE_ASSETS is set, and arguments.
if grep -v '^[[:space:]]*#' "$LAUNCHER_SRC" | grep -q 'SUPER_CODE_ASSETS'; then
  echo "  [FAIL] launcher script must not reference or export SUPER_CODE_ASSETS"
  exit 1
fi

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
printf 'mode=build bin=%s assets=%s args=%s\n' "$0" "${SUPER_CODE_ASSETS-<unset>}" "$*"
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
printf 'mode=install pkg=%s bin=%s assets=%s args=%s\n' "$pkg" "\$0" "\${SUPER_CODE_ASSETS-<unset>}" "\$*"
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
assert_eq "$out1" "mode=build bin=$want_bin assets=<unset> args=run supercode --help" "first run builds, does not set SUPER_CODE_ASSETS, forwards args"
assert_eq "$(wc -l <"$GO_LOG" | tr -d ' ')" "1" "go build invoked once on cold cache"
assert_has "$(cat "$GO_LOG")" "cwd=$P1_REAL args=build -trimpath -o " "go build -trimpath ran inside PLUGIN_ROOT"
assert_eq "$(find "$CACHE/super-code/bin/v0.18.0" -maxdepth 1 -name '.*' | wc -l | tr -d ' ')" "0" "no temporary build files left behind"

out2=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$CACHE" \
  /bin/sh "$P1/skills/super-code/scripts/super-code" wf status)
assert_eq "$out2" "mode=build bin=$want_bin assets=<unset> args=wf status" "second run uses cached binary without SUPER_CODE_ASSETS"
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
assert_eq "$out3" "mode=build bin=$CACHE/super-code/bin/v0.19.0/super-code assets=<unset> args=profiles" "version bump builds into v0.19.0 cache dir"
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
out4=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$CACHE" \
  /bin/sh "$P2/skills/super-code/scripts/super-code" run superroast --help)
want_bin2="$CACHE/super-code/bin/v1.2.3/super-code"
assert_eq "$out4" "mode=install pkg=github.com/alepar/super-code/go/cmd/super-code@v1.2.3 bin=$want_bin2 assets=<unset> args=run superroast --help" "skills-only install fetches matching @v1.2.3 binary via go install"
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
  /bin/sh "$P2/skills/super-code/scripts/super-code" models supercode)
assert_eq "$out5" "mode=install pkg=github.com/alepar/super-code/go/cmd/super-code@v1.2.3 bin=$T/min-cache/super-code/bin/v1.2.3/super-code assets=<unset> args=models supercode" "works without jq/python3 and leaves SUPER_CODE_ASSETS unset"

CUSTOM_BIN="$T/custom-super-code"
cat >"$CUSTOM_BIN" <<'EOF'
#!/bin/sh
printf 'custom-bin assets=%s args=%s\n' "${SUPER_CODE_ASSETS-<unset>}" "$*"
EOF
chmod +x "$CUSTOM_BIN"
before_lines=$(wc -l <"$GO_LOG" | tr -d ' ')
out6=$(STUB_GO_LOG="$GO_LOG" PATH="$MIN_BIN" SUPER_CODE_BIN="$CUSTOM_BIN" \
  /bin/sh "$P1/skills/super-code/scripts/super-code" next)
assert_eq "$out6" "custom-bin assets=<unset> args=next" "SUPER_CODE_BIN override runs directly without SUPER_CODE_ASSETS"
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

echo "== symlinked \$0 on PATH & manifest fallback order (.cursor-plugin..package.json)"
P4="$T/plugin-pkgjson"
mkdir -p "$P4/skills/super-code/scripts" "$T/path-bin"
cp "$LAUNCHER_SRC" "$P4/skills/super-code/scripts/super-code"
chmod +x "$P4/skills/super-code/scripts/super-code"
cat >"$P4/package.json" <<'JSON'
{
  "name": "super-code",
  "version": "2.4.0"
}
JSON
ln -s "../plugin-pkgjson/skills/super-code/scripts/super-code" "$T/path-bin/super-code-hop1"
ln -s "$T/path-bin/super-code-hop1" "$T/path-bin/super-code"
out_sym=$(STUB_GO_LOG="$GO_LOG" PATH="$T/path-bin:$STUB_BIN:$PATH" XDG_CACHE_HOME="$CACHE" \
  super-code profiles)
assert_eq "$out_sym" "mode=install pkg=github.com/alepar/super-code/go/cmd/super-code@v2.4.0 bin=$CACHE/super-code/bin/v2.4.0/super-code assets=<unset> args=profiles" "chained relative+absolute symlinks on PATH resolve PLUGIN_ROOT and package.json fallback"

# Without readlink on PATH, ls -ld fallback still resolves symlinked $0
LS_BIN="$T/ls-bin"
mkdir -p "$LS_BIN"
for tool in dirname basename sed mkdir mktemp chmod mv rmdir cat printf pwd ls; do
  if p=$(command -v "$tool" 2>/dev/null) && [ -x "$p" ]; then
    ln -sf "$p" "$LS_BIN/$tool"
  fi
done
ln -sf "$STUB_BIN/go" "$LS_BIN/go"
out_ls_sym=$(STUB_GO_LOG="$GO_LOG" PATH="$LS_BIN" XDG_CACHE_HOME="$CACHE" \
  /bin/sh -c 'exec "$1" wf status' sh "$T/path-bin/super-code")
assert_eq "$out_ls_sym" "mode=install pkg=github.com/alepar/super-code/go/cmd/super-code@v2.4.0 bin=$CACHE/super-code/bin/v2.4.0/super-code assets=<unset> args=wf status" "ls -ld fallback resolves symlinked \$0 without readlink"

echo "== git checkout: tagged clean -> v<ver>, untagged/dirty build inputs -> dev-<stamp>, no auto-prune"
PG="$T/plugin-git"
mkdir -p "$PG/.claude-plugin" "$PG/skills/super-code/scripts" "$PG/go"
cp "$LAUNCHER_SRC" "$PG/skills/super-code/scripts/super-code"
chmod +x "$PG/skills/super-code/scripts/super-code"
printf 'module github.com/alepar/super-code\n\ngo 1.26\n' >"$PG/go.mod"
printf 'docs\n' >"$PG/README.md"
ln -s README.md "$PG/CLAUDE.md"
cat >"$PG/.claude-plugin/plugin.json" <<'JSON'
{
  "name": "super-code",
  "version": "3.0.0"
}
JSON
git -C "$PG" init -q
git -C "$PG" config user.email "test@example.com"
git -C "$PG" config user.name "Test"
git -C "$PG" add -A
git -C "$PG" commit -q -m "release v3.0.0"
git -C "$PG" tag -a v3.0.0 -m "annotated v3.0.0"
GCACHE="$T/git-cache"

# Clean checkout at annotated tag v3.0.0 uses v3.0.0 slot
out_tag=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$GCACHE" \
  /bin/sh "$PG/skills/super-code/scripts/super-code" profiles)
assert_eq "$out_tag" "mode=build bin=$GCACHE/super-code/bin/v3.0.0/super-code assets=<unset> args=profiles" "clean tagged git checkout caches in v3.0.0/"

# Non-build-input changes (untracked notes.txt, edited README.md, missing CLAUDE.md symlink) stay on v3.0.0 slot
printf 'scratch note\n' >"$PG/notes.txt"
printf 'edited\n' >>"$PG/README.md"
rm -f "$PG/CLAUDE.md"
out_nonbuild=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$GCACHE" \
  /bin/sh "$PG/skills/super-code/scripts/super-code" profiles)
assert_eq "$out_nonbuild" "mode=build bin=$GCACHE/super-code/bin/v3.0.0/super-code assets=<unset> args=profiles" "non-build-input edits stay on v3.0.0/ slot"

# Untracked Go build input makes checkout dirty -> builds into dev-<head>-<hash>
printf 'package extra\n' >"$PG/go/untracked.go"
head12=$(git -C "$PG" rev-parse --short=12 HEAD)
out_dirty1=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$GCACHE" \
  /bin/sh "$PG/skills/super-code/scripts/super-code" profiles)
assert_has "$out_dirty1" "bin=$GCACHE/super-code/bin/dev-${head12}-" "dirty build input caches in dev-<head>-<hash>/"

# Editing an unrelated untracked file does NOT rotate the dev-<stamp> slot
printf 'another note\n' >>"$PG/notes.txt"
out_dirty1_same=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$GCACHE" \
  /bin/sh "$PG/skills/super-code/scripts/super-code" profiles)
assert_eq "$out_dirty1_same" "$out_dirty1" "unrelated untracked file edit keeps dev-<stamp> slot stable"

# Modifying untracked Go build input produces a distinct immutable dev-<stamp> slot
printf 'package extra // v2\n' >"$PG/go/untracked.go"
out_dirty2=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$GCACHE" \
  /bin/sh "$PG/skills/super-code/scripts/super-code" profiles)
if [ "$out_dirty1" != "$out_dirty2" ]; then
  pass "build-input untracked file edit rotates dev-<stamp> cache slot"
else
  fail "build-input untracked file edit rotates dev-<stamp> cache slot"
fi

# Clean commit ahead of v3.0.0 uses dev-<head12> and never auto-prunes older slots
rm -f "$PG/go/untracked.go" "$PG/notes.txt"
git -C "$PG" checkout -- README.md CLAUDE.md
printf '// ahead\n' >>"$PG/go.mod"
git -C "$PG" add go.mod
git -C "$PG" commit -q -m "ahead of tag"
ahead12=$(git -C "$PG" rev-parse --short=12 HEAD)

# Seed old v* slot and old (>7d, beyond 5) dev-* slots; none may be deleted while a live run could still name them
mkdir -p "$GCACHE/super-code/bin/v0.1.0"
touch -t 202401010000 "$GCACHE/super-code/bin/v0.1.0"
for i in 1 2 3 4 5 6; do
  mkdir -p "$GCACHE/super-code/bin/dev-old00000000$i"
  touch -t 202401010000 "$GCACHE/super-code/bin/dev-old00000000$i"
done

out_ahead=$(STUB_GO_LOG="$GO_LOG" PATH="$STUB_BIN:$PATH" XDG_CACHE_HOME="$GCACHE" \
  /bin/sh "$PG/skills/super-code/scripts/super-code" profiles)
assert_eq "$out_ahead" "mode=build bin=$GCACHE/super-code/bin/dev-${ahead12}/super-code assets=<unset> args=profiles" "clean untagged HEAD caches in dev-<head12>/"
[ -d "$GCACHE/super-code/bin/v0.1.0" ] && pass "ancient v* slot preserved" || fail "ancient v* slot preserved"
[ -d "$GCACHE/super-code/bin/dev-old000000001" ] && [ -d "$GCACHE/super-code/bin/dev-old000000006" ] && pass "old dev-* slots preserved (never auto-pruned under live runs)" || fail "old dev-* slots preserved (never auto-pruned under live runs)"

if [ "$FAILURES" -gt 0 ]; then
  echo "test-super-code-launcher: $FAILURES failure(s)"
  exit 1
fi
echo "test-super-code-launcher: all tests passed"
