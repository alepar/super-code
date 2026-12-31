#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
SCRIPT_UNDER_TEST="$REPO_ROOT/scripts/package-codex-plugin.sh"

FAILURES=0
TEST_ROOT="$(mktemp -d)"

cleanup() {
  rm -rf "$TEST_ROOT"
}
trap cleanup EXIT

pass() {
  echo "  [PASS] $1"
}

fail() {
  echo "  [FAIL] $1"
  FAILURES=$((FAILURES + 1))
}

assert_equals() {
  local actual="$1"
  local expected="$2"
  local description="$3"

  if [[ "$actual" == "$expected" ]]; then
    pass "$description"
  else
    fail "$description"
    echo "    expected: $expected"
    echo "    actual:   $actual"
  fi
}

assert_contains() {
  local haystack="$1"
  local needle="$2"
  local description="$3"

  if grep -Fq -- "$needle" <<<"$haystack"; then
    pass "$description"
  else
    fail "$description"
    echo "    expected to find: $needle"
  fi
}

assert_not_matches() {
  local haystack="$1"
  local pattern="$2"
  local description="$3"

  if grep -Eq -- "$pattern" <<<"$haystack"; then
    fail "$description"
    echo "    did not expect to match: $pattern"
  else
    pass "$description"
  fi
}

list_archive() {
  local archive_path="$1"

  case "$archive_path" in
    *.tar.gz | *.tgz)
      tar -tzf "$archive_path"
      ;;
    *.zip)
      unzip -Z1 "$archive_path"
      ;;
    *)
      unzip -Z1 "$archive_path"
      ;;
  esac
}

normalize_archive_paths() {
  sed 's#/$##' | LC_ALL=C sort
}

extract_archive() {
  local archive_path="$1"
  local destination="$2"

  mkdir -p "$destination"
  case "$archive_path" in
    *.tar.gz | *.tgz)
      tar -xzf "$archive_path" -C "$destination"
      ;;
    *.zip)
      unzip -q "$archive_path" -d "$destination"
      ;;
    *)
      unzip -q "$archive_path" -d "$destination"
      ;;
  esac
}

read_archive_file() {
  local archive_path="$1"
  local file_path="$2"

  case "$archive_path" in
    *.tar.gz | *.tgz)
      tar -xOf "$archive_path" "$file_path"
      ;;
    *.zip)
      unzip -p "$archive_path" "$file_path"
      ;;
    *)
      unzip -p "$archive_path" "$file_path"
      ;;
  esac
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

write_metadata_fixture() {
  local destination="$1"
  local skill

  while IFS= read -r skill; do
    mkdir -p "$destination/skills/$skill/agents"
    cat >"$destination/skills/$skill/agents/openai.yaml" <<EOF
interface:
  display_name: "$skill"
  short_description: "Fixture metadata for $skill"
EOF
  done < <(find "$REPO_ROOT/skills" -mindepth 1 -maxdepth 1 -type d -print | sed 's#.*/##' | sort)
}

echo "Codex package archive tests"

PACKAGE_REPO="$REPO_ROOT"
if [[ -n "$(git -C "$REPO_ROOT" status --porcelain --untracked-files=all -- .codex-plugin CODE_OF_CONDUCT.md LICENSE README.md assets hooks skills scripts/package-codex-plugin.sh)" ]]; then
  PACKAGE_REPO="$TEST_ROOT/package-repo"
  git clone -q --no-local "$REPO_ROOT" "$PACKAGE_REPO"
  for rel in .codex-plugin CODE_OF_CONDUCT.md LICENSE README.md assets hooks skills scripts/package-codex-plugin.sh; do
    rm -rf "${PACKAGE_REPO:?}/$rel"
    if [[ -e "$REPO_ROOT/$rel" ]]; then
      mkdir -p "$(dirname "$PACKAGE_REPO/$rel")"
      cp -a "$REPO_ROOT/$rel" "$PACKAGE_REPO/$rel"
    fi
  done
  git -C "$PACKAGE_REPO" add -A
  if [[ -n "$(git -C "$PACKAGE_REPO" status --porcelain)" ]]; then
    git -C "$PACKAGE_REPO" -c user.name=Test -c user.email=test@example.invalid commit -q -m "working-tree snapshot"
  fi
fi
SCRIPT_UNDER_TEST="$PACKAGE_REPO/scripts/package-codex-plugin.sh"

metadata_source="$TEST_ROOT/metadata-source"
archive="$TEST_ROOT/super-code"
default_meta_archive="$TEST_ROOT/super-code-default-meta.zip"
tar_archive="$TEST_ROOT/super-code.tar.gz"
extracted="$TEST_ROOT/extracted"
tar_extracted="$TEST_ROOT/tar-extracted"
write_metadata_fixture "$metadata_source"

source_has_hooks="$(python3 -c 'import json; print("hooks" in json.load(open("'"$REPO_ROOT"'/.codex-plugin/plugin.json")))')"
assert_equals "$source_has_hooks" "False" "source Codex manifest has no hooks field"

if default_meta_output="$("$SCRIPT_UNDER_TEST" --allow-dirty --output "$default_meta_archive" 2>&1)"; then
  pass "package script works without --metadata-source using in-repo openai.yaml"
else
  fail "package script works without --metadata-source using in-repo openai.yaml"
  printf '%s\n' "$default_meta_output" | sed 's/^/      /'
fi

if output="$("$SCRIPT_UNDER_TEST" --allow-dirty --metadata-source "$metadata_source" --output "$archive" 2>&1)"; then
  pass "package script exits successfully"
else
  fail "package script exits successfully"
  printf '%s\n' "$output" | sed 's/^/      /'
fi

if [[ -f "$archive" ]]; then
  pass "package script writes archive"
else
  fail "package script writes archive"
fi

assert_contains "$output" "Archive:" "reports archive path"
assert_contains "$output" "Format:  zip" "reports default zip format"
zip_checksum="$(sha256_of "$archive")"
assert_contains "$output" "SHA-256: $zip_checksum" "reports the ZIP archive checksum"

extract_archive "$archive" "$extracted"

archive_paths="$(list_archive "$archive" | normalize_archive_paths)"
unexpected_pattern='(^super-code/|^superpowers/|^\.agents/|^go/|^go\.mod$|^go\.sum$|^embed(_test)?\.go$|^hooks(/|$)|package\.json$|^\.git|^\.pytest_cache|^\.ruff_cache|^scripts/|^tests/|^docs/|^evals/|^lib/|^\.claude|^\.cursor|^\.devin|^\.hermes|^\.kimi|^\.opencode|^\.pi|^AGENTS\.md$|^COORDINATOR\.md$|^CLAUDE\.md$|^GEMINI\.md$|^RELEASE-NOTES\.md$|^CHANGELOG\.md$)'
assert_not_matches "$archive_paths" "$unexpected_pattern" "archive excludes source-only and Go module paths"
assert_contains "$archive_paths" ".codex-plugin/plugin.json" "archive includes Codex manifest"
assert_not_matches "$archive_paths" '^hooks(/|$)' "archive excludes hooks directory"
if [[ ! -e "$extracted/hooks" ]]; then
  pass "extracted archive has no hooks directory"
else
  fail "extracted archive has no hooks directory"
fi
assert_contains "$archive_paths" "skills/super-code/SKILL.md" "archive includes super-code skill"
assert_contains "$archive_paths" "skills/super-roast/SKILL.md" "archive includes super-roast skill"
assert_contains "$archive_paths" "skills/super-code/agents/openai.yaml" "archive includes OpenAI skill metadata for super-code"
assert_contains "$archive_paths" "skills/super-roast/agents/openai.yaml" "archive includes OpenAI skill metadata for super-roast"
assert_contains "$(read_archive_file "$archive" skills/super-code/agents/openai.yaml)" \
  "Fixture metadata for super-code" "metadata-source overrides skill metadata"
assert_contains "$archive_paths" "assets/app-icon.png" "archive includes app icon"
assert_contains "$archive_paths" "assets/superpowers-small.svg" "archive includes composer icon"

manifest_summary="$(read_archive_file "$archive" .codex-plugin/plugin.json | python3 -c 'import json,sys; data=json.load(sys.stdin); print("\t".join([data["name"], data["version"], data["skills"], str("hooks" in data)]))')"
expected_version="$(python3 -c 'import json; print(json.load(open("'"$REPO_ROOT"'/.codex-plugin/plugin.json"))["version"])')"
assert_equals "$manifest_summary" "super-code	$expected_version	./skills/	False" "archive manifest has no hooks field"

skill_count="$(find "$extracted/skills" -mindepth 1 -maxdepth 1 -type d | wc -l | tr -d ' ')"
metadata_count="$(find "$extracted/skills" -path '*/agents/openai.yaml' -type f | wc -l | tr -d ' ')"
assert_equals "$skill_count" "2" "archive ships exactly the 2 exposed skills"
assert_equals "$metadata_count" "$skill_count" "every packaged skill has OpenAI metadata"

if [[ -x "$extracted/skills/super-code/scripts/super-code" ]]; then
  pass "archive preserves executable launcher mode"
else
  fail "archive preserves executable launcher mode"
fi

zip_times="$(python3 - "$archive" <<'PY'
import sys
import zipfile

with zipfile.ZipFile(sys.argv[1]) as archive:
    print("\n".join(sorted({str(info.date_time) for info in archive.infolist()})))
PY
)"
assert_equals "$zip_times" "(1980, 1, 1, 0, 0, 0)" "zip archive normalizes entry timestamps"

if tar_output="$("$SCRIPT_UNDER_TEST" --allow-dirty --metadata-source "$metadata_source" --format tar.gz --output "$tar_archive" 2>&1)"; then
  pass "package script writes explicit tar.gz archive"
else
  fail "package script writes explicit tar.gz archive"
  printf '%s\n' "$tar_output" | sed 's/^/      /'
fi
assert_contains "$tar_output" "Format:  tar.gz" "reports explicit tar.gz format"
tar_checksum="$(sha256_of "$tar_archive")"
assert_contains "$tar_output" "SHA-256: $tar_checksum" "reports the tar.gz archive checksum"

extract_archive "$tar_archive" "$tar_extracted"
tar_archive_paths="$(list_archive "$tar_archive" | normalize_archive_paths)"
assert_equals "$tar_archive_paths" "$archive_paths" "zip and tar.gz archives contain the same paths"

tar_launcher_mode="$(tar -tzvf "$tar_archive" skills/super-code/scripts/super-code | awk '{print $1}')"
assert_equals "$tar_launcher_mode" "-rwxr-xr-x" "tar.gz archive preserves executable launcher mode"

tar_metadata_times="$(python3 - "$tar_archive" <<'PY'
import sys, tarfile
with tarfile.open(sys.argv[1]) as archive:
    print(sorted({member.mtime for member in archive.getmembers()}))
PY
)"
assert_equals "$tar_metadata_times" "[0]" "tar.gz archive normalizes entry timestamps"

metadata_archive="$TEST_ROOT/metadata-source.tar.gz"
metadata_zip="$TEST_ROOT/metadata-source.zip"
archive_from_tar_source="$TEST_ROOT/super-code-from-tar-source.zip"
archive_from_zip_source="$TEST_ROOT/super-code-from-zip-source.zip"
(
  cd "$metadata_source"
  tar -czf "$metadata_archive" .
  zip -X -q -r "$metadata_zip" .
)

if output="$("$SCRIPT_UNDER_TEST" --allow-dirty --metadata-source "$metadata_archive" --output "$archive_from_tar_source" 2>&1)"; then
  pass "package script accepts tarball metadata source"
else
  fail "package script accepts tarball metadata source"
  printf '%s\n' "$output" | sed 's/^/      /'
fi

if cmp -s "$archive" "$archive_from_tar_source"; then
  pass "tarball metadata source produces identical archive"
else
  fail "tarball metadata source produces identical archive"
fi

if output="$("$SCRIPT_UNDER_TEST" --allow-dirty --metadata-source "$metadata_zip" --output "$archive_from_zip_source" 2>&1)"; then
  pass "package script accepts zip metadata source"
else
  fail "package script accepts zip metadata source"
  printf '%s\n' "$output" | sed 's/^/      /'
fi

if cmp -s "$archive" "$archive_from_zip_source"; then
  pass "zip metadata source produces identical archive"
else
  fail "zip metadata source produces identical archive"
fi

present_metadata="$TEST_ROOT/present-without-metadata"
cp -R "$metadata_source" "$present_metadata"
rm -f "$present_metadata/skills/super-code/agents/openai.yaml"
if present_output="$("$SCRIPT_UNDER_TEST" --allow-dirty --metadata-source "$present_metadata" --output "$TEST_ROOT/present.tar.gz" 2>&1)"; then
  fail "packager refuses an existing skill directory missing prior metadata"
else
  pass "packager refuses an existing skill directory missing prior metadata"
fi
assert_contains "$present_output" "Missing OpenAI agent metadata for skill: super-code" \
  "incomplete prior metadata names the skill"
assert_contains "$present_output" "ERROR: metadata source is incomplete" \
  "incomplete metadata reports clear error"

dirty_repo="$TEST_ROOT/dirty-repo"
git clone -q --no-local "$PACKAGE_REPO" "$dirty_repo"
printf '\n# dirty fixture\n' >>"$dirty_repo/README.md"
set +e
dirty_output="$(
  cd "$dirty_repo"
  scripts/package-codex-plugin.sh \
    --metadata-source "$metadata_source" \
    --output "$TEST_ROOT/dirty.zip" 2>&1
)"
dirty_status=$?
set -e
if [[ "$dirty_status" -ne 0 ]]; then
  pass "package script rejects dirty worktree by default"
else
  fail "package script rejects dirty worktree by default"
fi
assert_contains "$dirty_output" "Working tree has uncommitted changes:" "dirty worktree reports changed files"

if [[ "$FAILURES" -eq 0 ]]; then
  echo "All Codex package archive tests passed"
else
  echo "$FAILURES Codex package archive test(s) failed"
  exit 1
fi
