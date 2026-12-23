package main

// Questions in a real Windows console: unbotch in a pseudo console, answered by typing.

import (
	"strings"
	"testing"
)

// In a real console, unbotch up asks before running a new RUN.md. It used to say "Not run:
// answer this once in a terminal", because it took the console for the null device.
func TestConsoleTrustQuestion(t *testing.T) {
	for _, c := range []struct {
		name, keys string
		ran        bool
	}{{"yes", "y\r", true}, {"no", "n\r", false}} {
		t.Run(c.name, func(t *testing.T) {
			dir := setup(t, map[string]string{
				"RUN.md":       "# x\n\n## app\n- folder: .\n- run: node app.js\n",
				"app.js":       "console.log('app ran')\n",
				"package.json": `{"name":"x"}`,
			})
			con := startConsole(t, dir, []string{"UNBOTCH_CONFIG_DIR=" + t.TempDir()}, "up")
			con.waitFor("Run them? [y/N]")
			con.typeKeys(c.keys)
			code := con.wait()
			s := con.screen()
			if strings.Contains(s, "Not run: answer this once in a terminal") {
				t.Errorf("a real console is a terminal:\n%s", s)
			}
			if ran := strings.Contains(s, "app ran"); ran != c.ran || (code == 0) != c.ran {
				t.Errorf("exit %d, ran %v, want ran %v:\n%s", code, ran, c.ran, s)
			}
		})
	}
}
