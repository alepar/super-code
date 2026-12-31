package superauto

import (
	"strings"
	"testing"

	"github.com/alepar/super/wf"
)

func TestRegistrationsOwnAssetIdentity(t *testing.T) {
	t.Parallel()
	for _, r := range Registrations() {
		v := wf.Inspect(r.Def)
		if countAssets(t, v) == 0 {
			t.Errorf("%s has no hashed assets", v.Name)
		}
		for _, p := range v.Params {
			if p == "skillsRoot" {
				t.Errorf("%s still journals asset root as a run parameter", v.Name)
			}
		}
		for _, p := range r.Params {
			if p.Name == "skillsRoot" {
				t.Errorf("%s still advertises skillsRoot", v.Name)
			}
		}
	}
}

func isContentDigest(digest string) bool {
	return (strings.HasPrefix(digest, "sha256:") && len(digest) == 71) ||
		(strings.HasPrefix(digest, "dir-sha256:") && len(digest) == 75)
}

// A wrapper entry may bind all its files in child definitions.
func countAssets(t *testing.T, v wf.DefView) int {
	t.Helper()
	for path, digest := range v.Assets {
		if !isContentDigest(digest) {
			t.Errorf("%s asset %s lacks content hash: %s", v.Name, path, digest)
		}
	}
	n := len(v.Assets)
	for _, child := range v.Children {
		n += countAssets(t, child)
	}
	return n
}
