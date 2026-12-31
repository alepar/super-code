package superauto

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alepar/super-code/go/internal/testroot"
)

// realRoot is the real-root tier's skills root, or skips t with the reason.
func realRoot(t *testing.T) string {
	t.Helper()
	var skills string
	if cand, err := filepath.Abs(filepath.Join(guardRepoRoot, "skills")); err == nil {
		if info, statErr := os.Stat(cand); statErr == nil && info.IsDir() {
			skills = cand
		}
	}
	return testroot.Resolve(t, skills)
}

// tryRealRoot is the real-root tier's skills root when it resolves; when it
// does not, ok is false and t keeps running (the skip lands on a subtest).
func tryRealRoot(t *testing.T) (root string, ok bool) {
	t.Helper()
	t.Run("real-root", func(t *testing.T) { root = realRoot(t) })
	return root, root != ""
}
