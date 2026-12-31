package superauto

import (
	"fmt"
	"strings"

	"github.com/alepar/super/wf"
)

// SuiteSlowThresholdMs is the non-blocking 10-minute full-suite duration target.
const SuiteSlowThresholdMs int64 = 10 * 60 * 1000

const maxVerifyRecoverVisits = 2

// SuiteParam is the one test-command param of the suite step; sweepCommand and
// test-command are its aliases for one release.
const SuiteParam = "suite-command"

// BuildParam is the optional command that must pass on the integration branch
// after every merge (the task child's BuildCheck).
const BuildParam = "build-command"

// verifySuiteScript measures a suite command in the integration worktree,
// streams its stdout/stderr, prints the suite-measurement line, and atomically
// writes the wf.RunResult JSON receipt to $2 without literal braces.
// If the worktree (client or linked engine) is already dirty or invalid before
// starting, it fails fast without executing the suite command.
const verifySuiteScript = suiteIdentityScript + `cmd=$1; receipt=$2
dir=$(dirname -- "$receipt")
rm -f -- "$receipt"
now() (
 t=$EPOCHREALTIME
 if [ -n "$t" ]; then t=$(printf '%s' "$t" | tr -d '.,'); echo $((t / 1000)); else echo $(($(date +%s) * 1000)); fi
)
before=$(capture); beforevalid=$?
tip=$(git rev-parse HEAD 2>/dev/null || true)
outtmp=; errtmp=; mtmp=
trap 'rm -f -- "$outtmp" "$errtmp" "$mtmp"' EXIT INT TERM
outtmp=$(mktemp) || exit 1
errtmp=$(mktemp) || exit 1
mtmp=$(mktemp) || exit 1
start=$(now)
if [ "$beforevalid" -ne 0 ]; then
 rc=1
 end="$start"
 after="$before"
 status=invalid
 printf 'verify-suite: refused to run on dirty or invalid worktree before suite execution\n' >"$errtmp"
 python3 -c '
import json, sys
try:
    id_obj = json.loads(sys.argv[1])
except Exception:
    sys.exit(0)
c = id_obj.get("client") or dict()
e = id_obj.get("engine") or dict()
if not c.get("clean") and c.get("dirty"):
    sys.stdout.write("client dirty paths (" + str(c.get("dirtyCount", 0)) + "):\n" + str(c.get("dirty")) + "\n")
if id_obj.get("engineTarget") and not e.get("clean") and e.get("dirty"):
    sys.stdout.write("engine dirty paths (" + str(e.get("dirtyCount", 0)) + "):\n" + str(e.get("dirty")) + "\n")
' "$before" >>"$errtmp"
else
 bash -c "$cmd" >"$outtmp" 2>"$errtmp"; rc=$?
 end=$(now)
 after=$(capture); aftervalid=$?
 status=invalid
 if [ "$beforevalid" -eq 0 ] && [ "$aftervalid" -eq 0 ] && [ "$before" = "$after" ]; then
  status=fail; [ "$rc" -ne 0 ] || status=pass
 fi
 case "$rc" in 124|125|126|127) status=unavailable ;; esac
fi
(
 printf '\nsuite-measurement: \173"before":%s,"after":%s,"command":' "$before" "$after"
 q "$cmd"
 printf ',"exit":%s,"status":"%s","durationMs":%s,"tip":' "$rc" "$status" "$((end - start))"
 q "$tip"
 printf '\175\n'
) >"$mtmp"
cat "$outtmp"
cat "$errtmp" >&2
cat "$mtmp"
python3 -c '
import json, os, sys
rc = int(sys.argv[1])
out_p, err_p, m_p, dest = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5]
def tail(p, cap):
    try:
        with open(p, "rb") as f:
            b = f.read()
        if len(b) > cap:
            b = b[-cap:]
        return b.decode("utf-8", errors="replace")
    except Exception:
        return ""
out_s = tail(out_p, 16384) + tail(m_p, 16384)
err_s = tail(err_p, 8192)
d = os.path.dirname(dest)
if d:
    os.makedirs(d, exist_ok=True)
tmp = dest + ".tmp." + str(os.getpid())
with open(tmp, "w", encoding="utf-8") as f:
    json.dump(dict(Exit=rc, Stdout=out_s, Stderr=err_s), f)
os.replace(tmp, dest)
' "$rc" "$outtmp" "$errtmp" "$mtmp" "$receipt" 2>/dev/null || true
exit "$rc"`

// isValidSuitePass reports whether a zero-exit VerifySuite run recorded a
// clean, stable pass measurement bound to expectedHead.
func isValidSuitePass(r wf.RunResult, expectedHead string) bool {
	if r.Exit != 0 {
		return false
	}
	m, err := ParseSuiteReceipt(r)
	if err != nil {
		return false
	}
	if m.Status != "pass" || m.Exit != 0 || !validSuiteIdentity(m.Before) || m.Before != m.After {
		return false
	}
	if isCommitID(expectedHead) {
		if m.Tip != expectedHead || m.After.Client.Revision != expectedHead {
			return false
		}
	}
	return true
}

// isSuitePreDirty reports whether VerifySuite failed fast because the worktree
// (client or linked engine) was already dirty or invalid before running the suite.
func isSuitePreDirty(r wf.RunResult) bool {
	m, err := ParseSuiteReceipt(r)
	if err != nil {
		return false
	}
	return m.Status == "invalid" && !validSuiteIdentity(m.Before)
}

// isSuiteUnavailable reports whether a VerifySuite exit represents a missing or
// timed-out runner (exit 124-127 or measurement status "unavailable") rather
// than a product test failure that VerifyRecover can repair.
func isSuiteUnavailable(r wf.RunResult) bool {
	if r.Exit >= 124 && r.Exit <= 127 {
		return true
	}
	if m, err := ParseSuiteReceipt(r); err == nil && m.Status == "unavailable" {
		return true
	}
	return false
}

func validateVerifyRecover(o VerifyRecoverOutput) error {
	if strings.TrimSpace(o.Summary) == "" {
		return fmt.Errorf("summary is required")
	}
	if o.PreExistingOnly {
		if strings.TrimSpace(o.Head) != "" {
			return fmt.Errorf("head must be empty when preExistingOnly is true")
		}
		if o.TestsPassed {
			return fmt.Errorf("testsPassed must be false when preExistingOnly is true")
		}
		return nil
	}
	if !o.TestsPassed {
		return fmt.Errorf("testsPassed must be true unless preExistingOnly is true")
	}
	if !isCommitID(o.Head) {
		return fmt.Errorf("head %q must be a full lowercase commit SHA unless preExistingOnly is true", o.Head)
	}
	return nil
}

func verifyRecoverCheck() wf.Check[VerifyRecoverOutput] {
	exampleSHA := "0123456789abcdef0123456789abcdef01234567"
	return wf.Checkf("verify-recover-output", func(o VerifyRecoverOutput, _ wf.Ctx) error {
		return validateVerifyRecover(o)
	}).
		Accepts(VerifyRecoverOutput{Head: exampleSHA, TestsPassed: true, Summary: "Fixed cross-task regression and verified failing tests."}).
		Refuses(VerifyRecoverOutput{Head: exampleSHA, TestsPassed: false, Summary: "Attempted fix."}, "testsPassed must be true unless preExistingOnly is true")
}
