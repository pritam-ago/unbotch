package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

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
			p := &plan.UpPart{Part: &plan.Part{Name: "app", Folder: ".", Run: "npm start"}, Kind: "node", Dir: dir, Root: dir}
			q := withInput(t, "y\n")
			out := testkit.CaptureStderr(t, func() { checkPart(p, []*plan.UpPart{p}, map[int]string{}) })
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
