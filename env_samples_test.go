package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

func diagText(d *Diagnosis) string {
	if d == nil {
		return ""
	}
	var fixes []string
	for _, f := range d.Fixes {
		fixes = append(fixes, f.Desc)
	}
	return d.Cause + "\n" + strings.Join(append(append(d.Checks, d.Advice...), fixes...), "\n")
}

// unbotch up: a sample .env in a folder the part runs, not its own (a root script that runs
// backend/), is found by name, and .env is offered beside it. Never overwritten, never printed.
func TestUpOffersEnvFromSampleNearby(t *testing.T) {
	for _, c := range []struct{ sample, target string }{
		{"backend/.env.sample", "backend/.env"},
		{"example-env.env", ".env"},
		{".env.template", ".env"},
		{"server/.env.local.example", "server/.env.local"},
	} {
		t.Run(c.sample, func(t *testing.T) {
			dir := testkit.Setup(t, map[string]string{c.sample: "JWT_SECRET=supersecretvalue\nPORT=8080\n", "package.json": `{"name":"x"}`})
			p := &upPart{Part: &Part{Name: "app", Folder: ".", Run: "npm start"}, kind: "node", dir: dir, root: dir}
			q := withInput(t, "y\n")
			out := testkit.CaptureStderr(t, func() { checkPart(p, []*upPart{p}, map[int]string{}) })
			if len(q.asked) != 1 || !strings.Contains(q.asked[0], "there's no "+c.target+", only "+c.sample+". Create "+c.target+" from it?") {
				t.Errorf("asked %q:\n%s", q.asked, out)
			}
			b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(c.target)))
			if string(b) != "JWT_SECRET=supersecretvalue\nPORT=8080\n" {
				t.Errorf("%s: %q", c.target, b)
			}
			if strings.Contains(out, "supersecretvalue") {
				t.Errorf("a value was printed:\n%s", out)
			}
		})
	}
}

// A variable isn't set and the sample listing it is in another folder: say which file, and offer
// to create .env from it. Values are never printed.
func TestEnvRuleNamesTheSampleNearby(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x"}`, "app.js": "process.env.JWT_SECRET\n",
		"backend/.env.sample": "JWT_SECRET=supersecretvalue\n"}))
	d := diagnose(&Target{Lang: "node", Cmd: []string{"node", "app.js"}}, &Result{exit: 1, out: "Error: JWT_SECRET is not defined\n"})
	text := diagText(d)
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
		text := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"node", "--env-file=.env", "server"}}, &Result{exit: 9, out: out}))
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
		text := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"node", "--env-file=.env", "server"}}, &Result{exit: 9, out: out}))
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
