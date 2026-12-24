package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

const yarnEngineOut = "error shop@2.0.0: The engine \"node\" is incompatible with this module. Expected version \"13.12.0\". Got \"22.24.0\"\nerror Commands cannot run with an incompatible environment.\n"

// The install found why, the user went past it, and the build fails the same way: say it's the
// same cause, not just "failed".
func TestLaterStepSameCause(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"name":"web"}`})
	p := &upPart{Part: &Part{Name: "web", Folder: "web", Install: "yarn install", Build: "yarn run build"}, kind: "node", dir: filepath.Join(root, "web"), root: root}
	typed(t, key("n\n"))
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
	p := &upPart{Part: &Part{Name: "web", Folder: "web", Build: "yarn run build"}, kind: "node", dir: filepath.Join(root, "web"), root: root}
	out := testkit.CaptureStderr(t, func() { stepFailed(p, "build", yarnEngineOut) })
	if !strings.Contains(out, "failed: the project wants Node 13.12.0") || strings.Contains(out, "same cause") {
		t.Errorf("its own cause:\n%s", out)
	}
}

// A path that can't be created or opened, set in .env: name the setting.
func TestPathFromEnvNamesTheSetting(t *testing.T) {
	for _, c := range []struct{ name, env, out, want string }{
		{"mkdir refused (seen on a real project)", "BC_CDN_ROOT=/var/www/cdn/bookcars\nPORT=4000\n",
			"Error: EACCES: permission denied, mkdir '/var/www/cdn'\n", "BC_CDN_ROOT in .env"},
		{"a missing folder", "UPLOAD_DIR=\"/data/uploads\"\n",
			"Error: ENOENT: no such file or directory, open '/data/uploads/a.png'\n", "UPLOAD_DIR in .env"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := testkit.Setup(t, map[string]string{".env": c.env, "server.js": "x"})
			testkit.InDir(t, dir)
			s := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"node", "server.js"}}, &Result{exit: 1, out: c.out}))
			if !strings.Contains(s, c.want) {
				t.Errorf("want %q:\n%s", c.want, s)
			}
		})
	}
}
