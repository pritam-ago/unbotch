package run

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// When no rule matches: the first real error line, the user's own file and line, and what
// changed since the last run that worked, as facts. Never a value from .env.
func TestNoRuleShowsWhatChanged(t *testing.T) {
	if !checks.Has("git") {
		t.Skip("git not installed")
	}
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	dir := testkit.Setup(t, map[string]string{
		"package.json": `{"name":"x","dependencies":{"left-pad":"1.0.0","chalk":"4.1.0"}}`,
		".env":         "API_KEY=first-secret\nOLD_NAME=1\n",
		"app.js":       "console.log('hi')\n",
	})
	testkit.InDir(t, dir)
	git := func(args ...string) {
		c := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		c.Dir = dir
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("add", ".")
	git("commit", "-q", "-m", "works")
	tg := &rules.Target{Lang: "node", Cmd: []string{"node", "app.js"}, SeenPorts: []int{3000}}
	tools := func() map[string]string { return map[string]string{"node": "v20.11.0", "npm": "10.2.4"} }
	recordGood(tg, tools)

	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"x","dependencies":{"left-pad":"1.3.0","lodash":"4.17.21"}}`), 0o644)
	os.WriteFile(filepath.Join(dir, ".env"), []byte("API_KEY=changed-secret\nNEW_NAME=2\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "app.js"), []byte("throw new Error('flux capacitor')\n"), 0o644)
	git("commit", "-q", "-am", "swap the capacitor")
	tools = func() map[string]string { return map[string]string{"node": "v22.3.0", "npm": "10.2.4"} }
	tg.SeenPorts = nil // a new run: it ended before listening

	out := "\n/app/app.js:1\nthrow new Error('flux capacitor')\n^\n\nError: flux capacitor\n    at Object.<anonymous> (" + filepath.Join(dir, "app.js") + ":1:7)\n"
	d := diagnoseWithChanges(tg, &rules.Result{Exit: 1, Out: out}, tools)
	text := strings.Join(append(d.Checks, d.Advice...), "\n")
	for _, w := range []string{"first error line: Error: flux capacitor", "left-pad 1.0.0 → 1.3.0", "added lodash", "removed chalk",
		"node v20.11.0 → v22.3.0", ".env: added NEW_NAME", "removed OLD_NAME", "1 commit", "swap the capacitor",
		"listened on 3000", "not necessarily the cause", "unbotch report"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q in:\n%s", w, text)
		}
	}
	if strings.Contains(text, "first-secret") || strings.Contains(text, "changed-secret") || strings.Contains(text, "npm ") {
		t.Errorf("no .env values, and only what changed:\n%s", text)
	}
	if !strings.HasSuffix(filepath.ToSlash(d.File), "app.js") || d.Line != 1 {
		t.Errorf("the user's own file and line: %s:%d", d.File, d.Line)
	}

	// Nothing recorded yet: no list, and no guess either.
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	d = diagnoseWithChanges(tg, &rules.Result{Exit: 1, Out: out}, tools)
	if text := strings.Join(d.Checks, "\n"); strings.Contains(text, "since the last run") {
		t.Errorf("no record, nothing to compare:\n%s", text)
	}
}

// npm's version is read from its files. When that gives one, it's what npm itself says.
func TestNpmVersionIsWhatNpmSays(t *testing.T) {
	v := npmVersion()
	if v == "" {
		t.Skip("npm isn't here, or isn't where it's usually installed")
	}
	if out, err := checks.Quiet(time.Minute, nil, "npm", "--version"); err != nil || strings.TrimSpace(out) != v {
		t.Errorf("read %s, but npm says %q (%v)", v, strings.TrimSpace(out), err)
	}
}
