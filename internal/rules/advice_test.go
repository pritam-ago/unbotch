package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// Beside a docker command a program suggests: what it can delete or replace. Nothing beside one
// that only starts or reads.
func TestDockerCost(t *testing.T) {
	for cmd, want := range map[string]string{
		"docker compose up -d":                  "can replace them",
		"docker-compose up -d":                  "can replace them",
		"docker compose up -d --force-recreate": "Warning: this replaces",
		"docker compose down -v":                "their data is deleted",
		"docker compose down":                   "Warning: this removes the containers",
		"docker rm -f db":                       "Warning: this deletes it",
		"docker volume rm data":                 "Warning: this deletes it",
		"docker system prune -a":                "Warning: this deletes everything",
		"docker compose up -d --no-recreate":    "",
		"docker compose start":                  "",
		"docker ps":                             "",
		"npm install":                           "",
	} {
		if got := dockerCost(cmd); want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", cmd, got, want)
		}
	}
}

// After a crash, plain unbotch: neither its own advice nor the program's suggestion, passed on,
// may replace an existing container silently.
func TestRunAdviceKeepsExistingContainer(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	state := testkit.FakeDocker(t)
	have := testkit.FreePort(t)
	dir := testkit.Setup(t, map[string]string{
		"docker-compose.yml": testkit.KeepCompose(have),
		"app.js": "console.error('Error: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(have) + "')\n" +
			"console.error('Is Redis running? `docker compose up -d` starts one locally.')\nprocess.exit(1)\n",
	})
	testkit.FakeExisting(state, filepath.Base(dir)+"-cache-1", "exited 0", have, 6379, "kept")
	c := exec.Command(testkit.Bin(), "app.js")
	c.Dir = dir
	c.Env = append(os.Environ(), "UNBOTCH_CONFIG_DIR="+t.TempDir())
	b, _ := c.CombinedOutput()
	out := string(b)
	if !strings.Contains(out, "docker compose") {
		t.Fatalf("no compose advice at all:\n%s", out)
	}
	upkit.NoSilentRecreate(t, out[strings.Index(out, "Why it failed"):]) // before that, it's the program's own output
}

// nodemon's own line about what it starts isn't the program's advice; real advice still is.
func TestNodemonLineIsNotAdvice(t *testing.T) {
	if got := programSuggests("[BACKEND] [nodemon] starting `npx tsx server.ts`\n[nodemon] watching path(s): *.*\n"); len(got) != 0 {
		t.Errorf("nodemon's own lines: %q", got)
	}
	if got := programSuggests("Is MongoDB running? `docker compose up -d` starts one locally.\n"); strings.Join(got, "") != "docker compose up -d" {
		t.Errorf("real advice: %q", got)
	}
}

// A command the program itself suggests is shown as its own advice.
func TestProgramsOwnAdvice(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	out := "MongooseServerSelectionError: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(testkit.FreePort(t)) + "\n" +
		"Is MongoDB running? `docker compose up -d` starts one locally.\n"
	d := Diagnose(&Target{Lang: "node"}, &Result{Exit: 1, Out: out})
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
