package rules

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A variable isn't set and the sample listing it is in another folder: say which file, and offer
// to create .env from it. Values are never printed.
func TestEnvRuleNamesTheSampleNearby(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x"}`, "app.js": "process.env.JWT_SECRET\n",
		"backend/.env.sample": "JWT_SECRET=supersecretvalue\n"}))
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"node", "app.js"}}, &Result{Exit: 1, Out: "Error: JWT_SECRET is not defined\n"})
	text := upkit.DiagText(d)
	for _, w := range []string{"JWT_SECRET", "backend/.env.sample lists it", "create backend/.env from backend/.env.sample"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q:\n%s", w, text)
		}
	}
	if strings.Contains(text, "supersecretvalue") {
		t.Errorf("a value was printed:\n%s", text)
	}
}

// node --env-file=.env with no .env: said plainly; with a sample, create .env from it; without one,
// the names the code reads, never values.
func TestNodeEnvFileMissing(t *testing.T) {
	out := "node: .env: not found\n"
	t.Run("with a sample", func(t *testing.T) {
		testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x"}`, ".env.example": "MONGO_URL=\n"}))
		text := upkit.DiagText(Diagnose(&Target{Lang: "node", Cmd: []string{"node", "--env-file=.env", "server"}}, &Result{Exit: 9, Out: out}))
		for _, w := range []string{"--env-file", "there's no .env", "create .env from .env.example"} {
			if !strings.Contains(text, w) {
				t.Errorf("missing %q:\n%s", w, text)
			}
		}
	})
	t.Run("without one", func(t *testing.T) {
		testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x"}`,
			"server.js":               "const port = process.env.PORT\nrequire('./config/configs')\n",
			"config/configs.js":       "module.exports = { db: process.env['MONGO_URL'], secret: process.env.SESSION_SECRET }\n",
			"node_modules/x/index.js": "process.env.NOT_THE_APPS\n"}))
		text := upkit.DiagText(Diagnose(&Target{Lang: "node", Cmd: []string{"node", "--env-file=.env", "server"}}, &Result{Exit: 9, Out: out}))
		for _, w := range []string{"there's no .env", "MONGO_URL", "PORT", "SESSION_SECRET"} {
			if !strings.Contains(text, w) {
				t.Errorf("missing %q:\n%s", w, text)
			}
		}
		if strings.Contains(text, "NOT_THE_APPS") {
			t.Errorf("node_modules isn't the app:\n%s", text)
		}
	})
}
