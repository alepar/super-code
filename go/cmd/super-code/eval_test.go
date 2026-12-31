package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/alepar/super/wf"
)

// TestEvalVerbWiring drives the eval verb through wf.CLI, the way the binary
// dispatches it: the usage lists both sub-verbs and each sub-verb names the
// flags it needs.
func TestEvalVerbWiring(t *testing.T) {
	if config().Extra[evalVerb] == nil {
		t.Fatalf("Extra has no %s verb", evalVerb)
	}
	cases := []struct {
		args   []string
		stderr []string
	}{
		{[]string{"eval"}, []string{"super-code eval tinycalc prepare --super-bin <abs> [--skills-root <abs>]", "super-code eval tinycalc verify"}},
		{[]string{"eval", "tinycalc"}, []string{"super-code eval tinycalc prepare --super-bin <abs> [--skills-root <abs>]", "super-code eval tinycalc verify"}},
		{[]string{"eval", "tinycalc", "prepare"}, []string{"--super-bin is required"}},
		{[]string{"eval", "tinycalc", "verify"}, []string{"--dir and --run"}},
	}
	for _, c := range cases {
		var out, er bytes.Buffer
		if code := wf.CLI(config(), c.args, &out, &er); code != 2 {
			t.Errorf("%v exited %d, want 2 (stderr %q)", c.args, code, er.String())
		}
		for _, want := range c.stderr {
			if !strings.Contains(er.String(), want) {
				t.Errorf("%v stderr lacks %q: %q", c.args, want, er.String())
			}
		}
	}
}
