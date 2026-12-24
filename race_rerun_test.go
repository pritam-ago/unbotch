package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// mapRace is the go map race case's program.
func mapRace() map[string]string {
	for _, c := range cases {
		if c.name == "go map race" {
			return c.files
		}
	}
	panic("no go map race case")
}

// The race detector's rerun can't finish in time (a cold cache builds Go's standard library again
// for -race, which took 54s here with two at once): unbotch says so, with the command, instead
// of dropping the line without a word.
func TestRaceRerunTooSlow(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	dir := testkit.Setup(t, mapRace())
	c := exec.Command(testkit.Bin(), "go", "run", ".")
	c.Dir = dir
	c.Env = append(os.Environ(), "UNBOTCH_RACE_LIMIT=1ms", "UNBOTCH_CONFIG_DIR="+t.TempDir())
	b, _ := c.CombinedOutput()
	out := string(b)
	for _, w := range []string{"same map at once", "race detector didn't finish within 1ms", "go run -race ."} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q:\n%s", w, out)
		}
	}
}
