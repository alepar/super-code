package superauto

import (
	"io/fs"
	"os"
	"os/exec"
	"testing"

	supercode "github.com/alepar/super-code"
)

// preflightReadyRepo is the one place a scripted entry test gets a repo that
// passes the entry's preflight: a git repo on branch with one empty commit,
// isolated from the host environment. Every scripted entry test that needs a
// workspace builds it here, so a new preflight requirement is satisfied once,
// in this file, and no test needs editing.
//
// Extend by: a new preflight requirement on the workspace is one more call
// below; never a per-test setup step.
func preflightReadyRepo(t *testing.T, branch string) string {
	t.Helper()
	isolate(t)
	dir := t.TempDir()
	for _, argv := range [][]string{{"init", "-q", "-b", branch}, {"-c", "user.email=a@b", "-c", "user.name=a", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, argv...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", argv, err, out)
		}
	}
	return dir
}

// fixtureAssets materializes the embedded runtime skills tree into a temp
// directory for tests that read template files directly or exercise CLI
// --assets override mode, without touching any external source checkout.
func fixtureAssets(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	sub, err := fs.Sub(supercode.AssetsFS, "skills")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(root, sub); err != nil {
		t.Fatal(err)
	}
	return root
}

func skillsRootDir(t *testing.T) string {
	t.Helper()
	return fixtureAssets(t)
}
