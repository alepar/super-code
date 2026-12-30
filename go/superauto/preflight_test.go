package superauto

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	hn "github.com/alepar/super/harness"
	"github.com/alepar/super/wf"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func probeRepo(t *testing.T) string {
	t.Helper()
	return preflightReadyRepo(t, "main")
}

func runGitWritable(dir, harness string) *wf.Refusal {
	return GitWritableCheck().Run(wf.PreflightContext{Workspace: dir, Harness: harness})
}

// assertProbeClean fails if the probe left a ref or a worktrees dir behind.
func assertProbeClean(t *testing.T, dir string, worktreesExisted bool) {
	t.Helper()
	if refs := gitIn(t, dir, "for-each-ref", "refs/super-code/"); refs != "" {
		t.Errorf("probe ref left behind: %q", refs)
	}
	_, err := os.Stat(filepath.Join(dir, ".git", "worktrees"))
	if got := err == nil; got != worktreesExisted {
		t.Errorf("worktrees dir exists = %v, want %v", got, worktreesExisted)
	}
}

func TestGitWritablePassesAndCleansUp(t *testing.T) {
	t.Parallel()
	dir := probeRepo(t)
	if r := runGitWritable(dir, "claude"); r != nil {
		t.Fatalf("refused a writable repo: %+v", r)
	}
	assertProbeClean(t, dir, false)
}

func TestGitWritableKeepsExistingWorktreesDir(t *testing.T) {
	t.Parallel()
	dir := probeRepo(t)
	// A real linked worktree: git prunes a hand-made entry as stale.
	linked := filepath.Join(t.TempDir(), "linked")
	gitIn(t, dir, "worktree", "add", "-q", "--detach", linked)
	wt := filepath.Join(dir, ".git", "worktrees")
	before, err := os.ReadDir(wt)
	if err != nil || len(before) != 1 {
		t.Fatalf("fixture: worktrees dir = %v, %v", before, err)
	}
	if r := runGitWritable(dir, "claude"); r != nil {
		t.Fatalf("refused a writable repo: %+v", r)
	}
	assertProbeClean(t, dir, true)
	after, _ := os.ReadDir(wt)
	if len(after) != 1 || after[0].Name() != before[0].Name() {
		t.Errorf("worktrees dir entries = %v, want exactly %v", after, before)
	}
}

func TestGitWritableLinkedWorktreeUsesCommonDir(t *testing.T) {
	t.Parallel()
	dir := probeRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	gitIn(t, dir, "worktree", "add", "-q", "--detach", linked)
	if r := runGitWritable(linked, "claude"); r != nil {
		t.Fatalf("refused a writable linked worktree: %+v", r)
	}
	if refs := gitIn(t, dir, "for-each-ref", "refs/super-code/"); refs != "" {
		t.Errorf("probe ref left behind: %q", refs)
	}
	entries, err := os.ReadDir(filepath.Join(dir, ".git", "worktrees"))
	if err != nil || len(entries) != 1 {
		t.Errorf("common worktrees dir = %v, %v; want only the linked worktree's entry", entries, err)
	}
}

func TestGitWritableRefusesNotARepo(t *testing.T) {
	t.Parallel()
	r := runGitWritable(t.TempDir(), "claude")
	if r == nil {
		t.Fatal("accepted a directory that is not a git repo")
	}
	if !strings.Contains(r.Cause, "git rev-parse --git-common-dir") {
		t.Errorf("cause %q does not carry the git error", r.Cause)
	}
	if r.Remedy != wf.GitWritableRemedy("claude") {
		t.Errorf("remedy %q is not the shared remedy", r.Remedy)
	}
}

func TestGitWritableRefusesReadOnlyRefs(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permission bits")
	}
	dir := probeRepo(t)
	refs := filepath.Join(dir, ".git", "refs")
	if err := os.Chmod(refs, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(refs, 0o755) })
	r := runGitWritable(dir, "codex")
	if r == nil {
		t.Fatal("accepted a repo whose refs dir is read-only")
	}
	if !strings.Contains(r.Cause, "update-ref") {
		t.Errorf("cause %q does not carry the update-ref error", r.Cause)
	}
	if r.Remedy != wf.GitWritableRemedy("codex") {
		t.Errorf("remedy %q is not the codex shared remedy", r.Remedy)
	}
}

// A failure after the ref was created must still delete the ref.
func TestGitWritableCleansRefWhenWorktreesStepFails(t *testing.T) {
	t.Parallel()
	dir := probeRepo(t)
	// A file where the worktrees dir belongs: stat succeeds, creating a file in it fails.
	if err := os.WriteFile(filepath.Join(dir, ".git", "worktrees"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := runGitWritable(dir, "claude")
	if r == nil {
		t.Fatal("accepted a repo whose worktrees path is not a directory")
	}
	if refs := gitIn(t, dir, "for-each-ref", "refs/super-code/"); refs != "" {
		t.Errorf("probe ref left behind after a later failure: %q", refs)
	}
}

func TestGitWritableRefusesReadOnlyWorktreesDirAndObjects(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permission bits")
	}
	dir := probeRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	gitIn(t, dir, "worktree", "add", "-q", "--detach", linked)
	wtDir := filepath.Join(dir, ".git", "worktrees")
	if err := os.Chmod(wtDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(wtDir, 0o755) })
	for _, ws := range []struct {
		name string
		path string
	}{{"main", dir}, {"linked", linked}} {
		r := runGitWritable(ws.path, "claude")
		if r == nil {
			t.Fatalf("%s: accepted a repo whose common worktrees dir is read-only", ws.name)
		}
		if refs := gitIn(t, dir, "for-each-ref", "refs/super-code/"); refs != "" {
			t.Errorf("%s: probe ref left behind: %q", ws.name, refs)
		}
	}

	objRepo := probeRepo(t)
	objDir := filepath.Join(objRepo, ".git", "objects")
	if err := filepath.WalkDir(objDir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			if cerr := os.Chmod(p, 0o555); cerr != nil {
				return cerr
			}
			t.Cleanup(func() { _ = os.Chmod(p, 0o755) })
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if r := runGitWritable(objRepo, "agy"); r == nil || !strings.Contains(r.Cause, "hash-object") {
		t.Fatalf("read-only objects dir: refusal = %+v, want hash-object failure", r)
	}
}

func TestGitWritableRegistrations(t *testing.T) {
	t.Parallel()
	want := map[string]bool{"supercode": true, "superroast": false}
	for _, reg := range Registrations() {
		has := false
		for _, c := range reg.Preflight {
			if c.Name == "git-writable" {
				has = true
			}
		}
		w, ok := want[reg.Def.Name()]
		if !ok {
			t.Errorf("unexpected registration %q", reg.Def.Name())
			continue
		}
		if has != w {
			t.Errorf("%s: git-writable registered = %v, want %v", reg.Def.Name(), has, w)
		}
		delete(want, reg.Def.Name())
	}
	for n := range want {
		t.Errorf("registration %q missing", n)
	}
}

// A fresh repo with no commits has no HEAD to point a ref at; the probe must
// not mistake that for an unwritable .git.
func TestGitWritablePassesUnbornHead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	if r := runGitWritable(dir, "claude"); r != nil {
		t.Fatalf("refused a writable repo with an unborn HEAD: %+v", r)
	}
	assertProbeClean(t, dir, false)
}

// Concurrent probes share <common-dir>/worktrees: none may refuse a writable
// repo because another made or removed that dir under it.
func TestGitWritableConcurrentProbes(t *testing.T) {
	t.Parallel()
	dir := probeRepo(t)
	errs := make(chan *wf.Refusal, 16)
	for i := 0; i < cap(errs); i++ {
		go func() { errs <- runGitWritable(dir, "claude") }()
	}
	for i := 0; i < cap(errs); i++ {
		if r := <-errs; r != nil {
			t.Errorf("concurrent probe refused a writable repo: %+v", r)
		}
	}
	if refs := gitIn(t, dir, "for-each-ref", "refs/super-code/"); refs != "" {
		t.Errorf("probe ref left behind: %q", refs)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, ".git", "worktrees")); err == nil && len(entries) != 0 {
		t.Errorf("probe files left behind: %v", entries)
	}
}

func TestRetiredHeadlessRolesPreflight(t *testing.T) {
	t.Parallel()
	check := retiredHeadlessRolesPreflight()

	for _, reg := range Registrations() {
		has := false
		for _, c := range reg.Preflight {
			if c.Name == check.Name {
				has = true
			}
		}
		if !has {
			t.Errorf("%s: %s preflight not registered", reg.Def.Name(), check.Name)
		}
	}

	if r := check.Run(wf.PreflightContext{}); r != nil {
		t.Fatalf("nil Headless refused: %+v", r)
	}
	if r := check.Run(wf.PreflightContext{Headless: &wf.HeadlessConfig{
		RoleTools: map[string]wf.ToolPolicy{
			"code":                     {},
			"design":                   {},
			"orient":                   {},
			"roast+code":               {},
			"code+roast":               {},
			"roast+design":             {},
			"design+roast":             {},
			"design+roast+scout":       {},
			"TaskWorker":               {},
			"DesignRoast/RoastExplore": {},
		},
		RoleSandbox: map[string]hn.HeadlessSandbox{
			"code+roast":   hn.SandboxReadOnly,
			"design+roast": hn.SandboxReadOnly,
			"orient":       hn.SandboxReadOnly,
		},
	}}); r != nil {
		t.Fatalf("valid headless roles refused: %+v", r)
	}

	cases := []struct {
		role       string
		wantCause  string
		wantRemedy string
	}{
		{"roast-design", `"roast-design"`, `[profiles.<name>.headless.roles."roast+design"]`},
		{"roast-code", `"roast-code"`, `[profiles.<name>.headless.roles."roast+code"]`},
		{"research", `"research"`, `[profiles.<name>.headless.roles.orient]`},
		{"roast-design+scout", `"roast-design"`, `[profiles.<name>.headless.roles."design+roast+scout"]`},
		{"roast-code+judge", `"roast-code"`, `[profiles.<name>.headless.roles."code+judge+roast"]`},
		{"research+scout", `"research"`, `[profiles.<name>.headless.roles."orient+scout"]`},
	}
	for _, tc := range cases {
		for _, source := range []string{"tools", "sandbox"} {
			t.Run(tc.role+"_"+source, func(t *testing.T) {
				cfg := &wf.HeadlessConfig{}
				if source == "tools" {
					cfg.RoleTools = map[string]wf.ToolPolicy{tc.role: {}}
				} else {
					cfg.RoleSandbox = map[string]hn.HeadlessSandbox{tc.role: hn.SandboxReadOnly}
				}
				r := check.Run(wf.PreflightContext{Headless: cfg})
				if r == nil {
					t.Fatalf("%s (%s): accepted, want refusal", tc.role, source)
				}
				if !strings.Contains(r.Cause, tc.wantCause) {
					t.Errorf("%s (%s): cause %q missing %q", tc.role, source, r.Cause, tc.wantCause)
				}
				if !strings.Contains(r.Remedy, tc.wantRemedy) || !strings.Contains(r.Remedy, `roles."`) {
					t.Errorf("%s (%s): remedy %q missing %q or TOML quoting guidance", tc.role, source, r.Remedy, tc.wantRemedy)
				}
			})
		}
	}

	// Deterministic sorted check order across RoleTools and RoleSandbox.
	for range 16 {
		r := check.Run(wf.PreflightContext{Headless: &wf.HeadlessConfig{
			RoleTools:   map[string]wf.ToolPolicy{"roast-design": {}},
			RoleSandbox: map[string]hn.HeadlessSandbox{"research": hn.SandboxReadOnly},
		}})
		if r == nil || !strings.Contains(r.Cause, `"research"`) {
			t.Fatalf("expected deterministic earliest key \"research\", got %+v", r)
		}
	}
}
