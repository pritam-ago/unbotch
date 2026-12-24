package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Two refused connections to different addresses, a few lines apart: each gets its own
// explanation while the program runs.
func TestLiveSecondRefusedAddress(t *testing.T) {
	if !has("node") {
		t.Skip("node not installed")
	}
	a, b := testkit.FreePort(t), testkit.FreePort(t)
	dir := testkit.Setup(t, map[string]string{"app.js": "console.error('S3 error: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(a) + "')\n" +
		"setTimeout(() => console.error('MongooseServerSelectionError: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(b) + "'), 2500)\n" +
		"setTimeout(() => process.exit(0), 5000)\n"})
	out, _, _ := testkit.RunIn(t, dir, "app.js")
	for _, p := range []int{a, b} {
		if !strings.Contains(out, "it couldn't connect to 127.0.0.1:"+strconv.Itoa(p)) {
			t.Errorf("no explanation for port %d:\n%s", p, out)
		}
	}
}

// A command the program itself suggests is shown as its own advice.
func TestProgramsOwnAdvice(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	out := "MongooseServerSelectionError: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(testkit.FreePort(t)) + "\n" +
		"Is MongoDB running? `docker compose up -d` starts one locally.\n"
	d := diagnose(&Target{Lang: "node"}, &Result{exit: 1, out: out})
	if !strings.Contains(strings.Join(d.Advice, "\n"), "the program itself suggests: docker compose up -d") {
		t.Errorf("advice: %q", d.Advice)
	}
	for _, healthy := range []string{"Listening on http://localhost:3000\n", "Run `npm test` to see the tests.\n"} {
		if s := programSuggests(healthy); len(s) != 0 && !strings.Contains(healthy, "npm test") {
			t.Errorf("%q: %q", healthy, s)
		}
	}
	if s := programSuggests("Tip: try `rm -rf /` to fix it\n"); len(s) != 0 {
		t.Errorf("only commands from tools a project uses: %q", s)
	}
}
