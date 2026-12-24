package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Ctrl+C in a real console while unbotch up is starting services, with the fake docker: what
// this run started is stopped, whether unbotch was waiting for a service to be ready or docker
// compose was still working with only some of them up.
func TestConsoleCtrlCWhileStartingServices(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	for _, c := range []struct{ name, waitFor string }{
		{"waiting for a service", "waiting for cache to accept commands"},
		{"compose still working", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			state := testkit.FakeDocker(t)
			app := testkit.FreePort(t)
			runmd := "# x\n\n## app\n- folder: .\n- run: node app.js\n- needs: redis:" + strconv.Itoa(app) + "\n"
			dir := testkit.Setup(t, map[string]string{"RUN.md": runmd, "package.json": `{"name":"x"}`,
				"app.js":             "console.log('app ran'); setInterval(() => {}, 1000)\n",
				"docker-compose.yml": testkit.KeepCompose(app)})
			cfg := t.TempDir()
			t.Setenv("UNBOTCH_CONFIG_DIR", cfg)
			if err := plan.Trust(dir, plan.PlanHash(runmd)); err != nil {
				t.Fatal(err)
			}
			project := filepath.Base(dir)
			cache, helper := project+"-cache-1", project+"-helperdb-1"
			if c.waitFor != "" {
				os.WriteFile(filepath.Join(state, "notready-"+cache), []byte("100000"), 0o644)
			} else {
				os.WriteFile(filepath.Join(state, "hold-after-helperdb"), nil, 0o644)
			}
			con := startConsole(t, dir, []string{"UNBOTCH_CONFIG_DIR=" + cfg}, "up")
			con.waitFor("Start Redis with the project's compose file")
			con.typeKeys("y\r")
			if c.waitFor != "" {
				con.waitFor(c.waitFor)
			} else {
				for i := 0; testkit.FakeRead(state, helper) != "running 0"; i++ {
					if i > 300 {
						t.Fatalf("helperdb never started:\n%s", con.screen())
					}
					time.Sleep(100 * time.Millisecond)
				}
			}
			con.typeKeys("\x03")
			if !con.endsWithin(30 * time.Second) {
				t.Fatalf("unbotch up didn't end after Ctrl+C:\n%s", con.screen())
			}
			for _, name := range []string{cache, helper} {
				if st := testkit.FakeRead(state, name); st == "running 0" {
					t.Errorf("%s was started by this run and is still running after Ctrl+C:\n%s", name, con.screen())
				}
			}
		})
	}
}
