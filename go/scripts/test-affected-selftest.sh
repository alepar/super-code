#!/usr/bin/env bash
# Probes go/scripts/affected-packages in a throwaway git repo holding go.mod + go/.
set -uo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -a "$root/go.mod" "$root/go.sum" "$tmp/"
if [ -f "$root/go.work" ]; then cp -a "$root/go.work" "$tmp/"; fi
if [ -f "$root/go.work.sum" ]; then cp -a "$root/go.work.sum" "$tmp/"; fi
mkdir -p "$tmp/go"
cp -a "$root/go/." "$tmp/go/"
# A throwaway engine checkout stands in for the linked one, so probes can edit it.
eng=$tmp-engine
mkdir -p "$eng" && git -C "$eng" init -q -b main && echo 'package e' > "$eng/e.go" && git -C "$eng" add -A && git -C "$eng" -c user.name=t -c user.email=t@t commit -qm e
trap 'rm -rf "$tmp" "$eng"' EXIT
export ENGINE_DIR="$eng"   # the stamp reads this; go list keeps using the pinned/workspace engine
printf '/go.work\n/go.work.sum\n' > "$tmp/.gitignore"
git -C "$tmp" init -q -b main
git -C "$tmp" -c user.name=t -c user.email=t@t add -A
git -C "$tmp" -c user.name=t -c user.email=t@t commit -qm base
fail=0
sel() { (cd "$tmp" && BASE=${BASE:-HEAD} bash go/scripts/affected-packages 2>&1; echo "rc=$?"); }
reset() { git -C "$tmp" reset -q --hard HEAD; git -C "$tmp" clean -qfd; git -C "$tmp" config --unset diff.renames 2>/dev/null; }
check() { grep -q "$2" <<<"$3" || { echo "FAIL $1: wanted $2 in: $3" | head -3; fail=1; }; }

# The linked engine's state is stamped by a green gate run; a stamp that differs means ALL.
stamp() { (cd "$tmp" && bash go/scripts/affected-packages --stamp); }
if [ ! -f "$tmp/go.work" ]; then
  pinned=$(cd "$tmp" && env -u ENGINE_DIR GOWORK=off bash go/scripts/affected-packages --stamp)
  check "pinned engine stamps its module version" '^github.com/alepar/super@v[0-9]' "$pinned"
fi
(cd "$tmp" && bash go/scripts/affected-packages --stamp > "$(git rev-parse --absolute-git-dir)/test-engine-stamp")
check "empty diff" '^rc=0$' "$(sel)"
echo changed > "$(git -C "$tmp" rev-parse --absolute-git-dir)/test-engine-stamp"
check "engine stamp mismatch means ALL" '^ALL$' "$(sel)"
(cd "$tmp" && bash go/scripts/affected-packages --stamp > "$(git rev-parse --absolute-git-dir)/test-engine-stamp")
echo '// x' >> "$tmp/go/superauto/code.go"
out=$(sel); check "go change selects its package" 'go/superauto$' "$out"; check "...and not the module root" '^rc=0' "$out"
reset
echo '// x' >> "$tmp/go/cmd/super-code/main.go"
out=$(sel); check "cmd/super-code change selects superauto (reads its sources)" 'go/superauto$' "$out"; check "cmd/super-code change selects evals/live (drives the CLI)" 'go/evals/live$' "$out"
reset
echo x >> "$tmp/go/evals/README.md"
check "non-go file means ALL" '^ALL$' "$(sel)"
reset
git -C "$tmp" mv go/internal/testroot go/internal/testroot2
check "moved package means ALL" '^ALL$' "$(sel)"
reset
echo '// x' >> "$tmp/go/superauto/code.go"
git -C "$tmp" config diff.renames bogus
check "failing git diff exits non-zero" 'rc=[1-9]' "$(sel)"
reset
reset
sf="$(git -C "$tmp" rev-parse --absolute-git-dir)/test-engine-stamp"
publish() { (cd "$tmp" && bash go/scripts/affected-packages --publish "$1"); }
fresh=$(cd "$tmp" && bash go/scripts/affected-packages --stamp)
publish "$fresh"; check "publish with a matching engine writes the stamp" "^$fresh\$" "$(cat "$sf")"
check "empty diff with a good stamp selects nothing" '^rc=0$' "$(sel)"
echo 'package e' > "$eng/new.go"
check "untracked engine file means ALL" '^ALL$' "$(sel)"
rm "$eng/new.go"; publish "$fresh"
echo '// x' >> "$eng/e.go"   # the engine changes after the input fingerprint was captured
publish "$fresh"; [ ! -e "$sf" ] || { echo "FAIL publish stamped an engine that changed after capture"; fail=1; }
check "...and the next run revalidates" '^ALL$' "$(sel)"
git -C "$eng" checkout -q e.go
publish "unknown-engine"; [ ! -e "$sf" ] || { echo "FAIL publish stamped an unobtainable fingerprint"; fail=1; }
publish "$fresh" 2>/dev/null
check "bad BASE exits non-zero" 'rc=[1-9]' "$(BASE=nonsuch sel)"
[ "$fail" = 0 ] && echo "selftest: ok"
exit "$fail"
