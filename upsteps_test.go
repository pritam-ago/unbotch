package main

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A setup step that fails only warns: the part still runs, as it does when the step is skipped.
func TestFailedSetupStepDoesntStopThePart(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	dir := testkit.Setup(t, map[string]string{"go.mod": "module app\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {}\n"})
	p := &plan.UpPart{Part: &plan.Part{Name: "app", Folder: ".", Setup: []string{"go nosuchcommand"}, Run: "go run ."}, Kind: "go", Dir: dir}
	upkit.WithInput(t, "y\n")
	var ok bool
	out := testkit.CaptureStderr(t, func() { ok = preparePart(p) })
	if !ok || !strings.Contains(out, "it runs anyway") {
		t.Errorf("a failed setup step stopped the part (ok %v):\n%s", ok, out)
	}
	q := upkit.WithInput(t, "y\n")
	testkit.CaptureStderr(t, func() { preparePart(p) })
	if len(q.Asked) != 1 {
		t.Errorf("a step that failed is asked again next time: %q", q.Asked)
	}
}
