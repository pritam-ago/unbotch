package main

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// Ctrl+C with npm and pnpm, which are .cmd files on Windows: cmd.exe may ask "Terminate batch
// job (Y/N)?". unbotch must still end, with no question waiting, and no process or port left.
func TestConsoleCtrlCBatchFiles(t *testing.T) {
	for _, tool := range []string{"npm", "pnpm"} {
		if !checks.Has(tool) {
			if os.Getenv("CI") != "" {
				t.Fatalf("%s must be installed in CI", tool)
			}
			t.Skip(tool + " not installed")
		}
	}
	for _, c := range []struct{ name, tool string }{{"unbotch npm", "npm"}, {"unbotch pnpm", "pnpm"}, {"unbotch up, npm", "npm"}, {"unbotch up, pnpm", "pnpm"}} {
		t.Run(c.name, func(t *testing.T) {
			p := strconv.Itoa(testkit.FreePort(t))
			runmd := "# x\n\n## web\n- folder: .\n- run: " + c.tool + " run dev\n- port: " + p + "\n"
			dir := testkit.Setup(t, map[string]string{
				"package.json": `{"name":"x","scripts":{"dev":"node server.js"}}`,
				"server.js":    "require('http').createServer((q, s) => s.end('hi')).listen(" + p + ", '127.0.0.1', () => console.log('serving'))\n",
				"RUN.md":       runmd,
			})
			cfg := t.TempDir()
			t.Setenv("UNBOTCH_CONFIG_DIR", cfg)
			if err := plan.Trust(dir, plan.PlanHash(runmd)); err != nil {
				t.Fatal(err)
			}
			args := []string{c.tool, "run", "dev"}
			if strings.HasPrefix(c.name, "unbotch up") {
				args = []string{"up"}
			}
			con := startConsole(t, dir, []string{"UNBOTCH_CONFIG_DIR=" + cfg}, args...)
			con.waitFor("serving")
			for i := 0; i < 100 && !checks.Listening("127.0.0.1:"+p); i++ {
				time.Sleep(100 * time.Millisecond)
			}
			time.Sleep(time.Second)
			tree := checks.ProcTree(con.pid)
			con.typeKeys("\x03")
			if !con.endsWithin(15 * time.Second) {
				t.Fatalf("still running 15s after Ctrl+C:\n%s", con.screen())
			}
			if left := upkit.NoneLeft(tree, mustAtoi(p)); left != nil {
				t.Errorf("left behind: %v\n%s", left, con.screen())
			}
			if s := strings.TrimSpace(con.screen()); strings.HasSuffix(s, "(Y/N)?") {
				t.Errorf("a question was left on the screen:\n%s", s)
			}
		})
	}
}

func mustAtoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return n
}

// A server unbotch found and started says where it runs, a line only shown in a terminal; it
// runs through npm, so Ctrl+C must also end it cleanly.
func TestConsoleRunningLine(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	p := strconv.Itoa(testkit.FreePort(t))
	dir := testkit.Setup(t, map[string]string{"server.js": "require('http').createServer((q, s) => s.end('hi')).listen(" + p + ", '127.0.0.1')\n",
		"package.json": `{"name":"s","main":"server.js","scripts":{"start":"node server.js"}}`})
	con := startConsole(t, dir, nil)
	s := con.waitFor("running: http://localhost:" + p)
	con.typeKeys("\x03")
	con.wait()
	if strings.Count(s, "running: http://") != 1 {
		t.Errorf("one running line:\n%s", s)
	}
}
