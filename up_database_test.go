package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A part whose port answers, but whose database failed: unbotch up says so, with why, whether
// the error comes before the port opens or after.
func TestUpRunningButDatabaseNotConnected(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	for _, c := range []struct{ name, js string }{
		{"error first", "console.error(%q)\nrequire('http').createServer((q, s) => s.end('ok')).listen(PORT, '127.0.0.1')\n"},
		{"port first", "require('http').createServer((q, s) => s.end('ok')).listen(PORT, '127.0.0.1', () => setTimeout(() => console.error(%q), 1500))\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := testkit.FreePort(t)
			js := strings.Replace(strings.Replace(c.js, "%q", strconv.Quote(testkit.MongooseUndefined), 1), "PORT", strconv.Itoa(p), 1) + "setInterval(() => {}, 1000)\n"
			runmd := "# x\n\n## api\n- folder: .\n- run: node server.js\n- port: " + strconv.Itoa(p) + "\n"
			dir := testkit.Setup(t, map[string]string{"RUN.md": runmd, "package.json": `{"name":"x"}`, "server.js": js})
			t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
			if err := plan.Trust(dir, plan.PlanHash(runmd)); err != nil {
				t.Fatal(err)
			}
			up, out := upkit.StartUpUntil(t, dir, testkit.NewGroup(), "api        ready")
			text := upkit.WaitOut(t, out, "running, but its database isn't connected")
			if !strings.Contains(text, "its database address is undefined") {
				t.Errorf("with why:\n%s", text)
			}
			upkit.StopUp(t, up, up.Process.Pid, p)
		})
	}
}
