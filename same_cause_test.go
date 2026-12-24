package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

const yarnEngineOut = "error shop@2.0.0: The engine \"node\" is incompatible with this module. Expected version \"13.12.0\". Got \"22.24.0\"\nerror Commands cannot run with an incompatible environment.\n"

// The install found why, the user went past it, and the build fails the same way: say it's the
// same cause, not just "failed".
func TestLaterStepSameCause(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web"}`})
	p := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Install: "yarn install", Build: "yarn run build"}, Kind: "node", Dir: filepath.Join(root, "web"), Root: root}
	upkit.Typed(t, upkit.Key("n\n"))
	out := testkit.CaptureStderr(t, func() {
		installAgain(p, yarnEngineOut)
		stepFailed(p, "build", yarnEngineOut)
	})
	if !strings.Contains(out, "build    failed: the same cause the install found: the project wants Node 13.12.0, and this is Node 22.24.0") {
		t.Errorf("the same cause, said as that:\n%s", out)
	}
}

// A later step with a cause of its own: that cause, not "the same".
func TestLaterStepOwnCause(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web"}`})
	p := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Build: "yarn run build"}, Kind: "node", Dir: filepath.Join(root, "web"), Root: root}
	out := testkit.CaptureStderr(t, func() { stepFailed(p, "build", yarnEngineOut) })
	if !strings.Contains(out, "failed: the project wants Node 13.12.0") || strings.Contains(out, "same cause") {
		t.Errorf("its own cause:\n%s", out)
	}
}
