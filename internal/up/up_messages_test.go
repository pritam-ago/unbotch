package up

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A part whose port hasn't opened after a while says so once, with its last error.
func TestUpPortSlowToOpen(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	p := testkit.FreePort(t)
	runmd := "# x\n\n## api\n- folder: api\n- run: go run .\n- port: " + strconv.Itoa(p) + "\n"
	dir := goParts(t, runmd, map[string]string{"api": "\tprintln(\"Error: config file settings.yml not found, retrying\")\n\tfor {\n\t\tos.Stdout.Sync()\n\t\ttime.Sleep(time.Second)\n\t}"})
	os.WriteFile(filepath.Join(dir, "api", "main.go"), []byte("package main\n\nimport (\n\t\"os\"\n\t\"time\"\n)\n\nfunc main() {\n\tprintln(\"Error: config file settings.yml not found, retrying\")\n\tfor {\n\t\tos.Stdout.Sync()\n\t\ttime.Sleep(time.Second)\n\t}\n}\n"), 0o644)
	t.Setenv("UNBOTCH_SLOW_PORT", "3s")
	up, out := upkit.StartUpUntil(t, dir, testkit.NewGroup(), "api        run")
	text := upkit.WaitOut(t, out, "port "+strconv.Itoa(p)+" hasn't opened after 3s of running")
	if !strings.Contains(text, "last error: Error: config file settings.yml not found") {
		t.Errorf("with its last error:\n%s", text)
	}
	time.Sleep(4 * time.Second)
	if b, _ := out.Snapshot(); strings.Count(string(b), "hasn't opened") != 1 {
		t.Errorf("once:\n%s", b)
	}
	upkit.StopUp(t, up, up.Process.Pid, p)
}

// unbotch up warns about remote hosts that don't answer, and starts the part anyway.
func TestUpChecksRemoteHosts(t *testing.T) {
	testkit.NoSuchHost(t)
	root := testkit.Setup(t, map[string]string{"api/.env": "REDIS_URL=rediss://default:pw@no-such-host.invalid:6380\n"})
	p := &plan.UpPart{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js"}, Kind: "node", Dir: filepath.Join(root, "api"), Root: root}
	var why string
	start := time.Now()
	out := testkit.CaptureStderr(t, func() { why = checkPart(p, []*plan.UpPart{p}, map[int]string{}) })
	if !strings.Contains(out, "Redis at no-such-host.invalid:6380: the name doesn't exist") || why != "" || p.Warnings == 0 {
		t.Errorf("a warning, not a stop (%q):\n%s", why, out)
	}
	if time.Since(start) > 8*time.Second || strings.Contains(out, "pw") {
		t.Errorf("3 seconds at most per host, no login details (%s):\n%s", time.Since(start), out)
	}
}

// A dev server says where it really listens. When the plan's port stays shut and that one
// answers, the part is ready there.
func TestSaidPort(t *testing.T) {
	for line, want := range map[string]int{
		"  \u279c  Local:   http://localhost:3001/":                                             3001,
		"  \u2503 Local    http://localhost:3000/":                                              3000,
		"\x1b[32m\u279c\x1b[39m  \x1b[1mLocal\x1b[22m:   http://localhost:\x1b[1m5174\x1b[22m/": 5174,
		"[wrangler:info] Ready on http://localhost:4321":                                        4321,
		"Server running at http://127.0.0.1:8081":                                               8081,
		"  - Local:        http://localhost:3000":                                               3000,
		"INFO:     Uvicorn running on http://0.0.0.0:8000 (Press CTRL+C to quit)":               8000,
		"Now listening on: http://localhost:5146":                                               5146,
		"Tomcat started on port 8085 (http) with context path '/'":                              8085,
		"Server listening on port 4000":                                                         4000,
		"listening on :8090":                                                                    8090,
		"Error: connect ECONNREFUSED 127.0.0.1:5432":                                            0,
		"API requests are proxied to http://localhost:5000":                                     0,
		"connected to redis at localhost:6379":                                                  0,
		"Debugger listening on ws://127.0.0.1:9229/0a-b":                                        0,
		"Kafka consumer is listening on port 9092":                                              0,
		"compiled in 300 ms":                                                                    0,
	} {
		if got := saidPort(line); got != want {
			t.Errorf("%q: %d, want %d", line, got, want)
		}
	}
}

func TestUpReadyWhereItSays(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	p, q := testkit.FreePort(t), testkit.FreePort(t)
	runmd := "# x\n\n## api\n- folder: api\n- run: go run .\n- port: " + strconv.Itoa(p) + "\n"
	dir := goParts(t, runmd, map[string]string{"api": ""})
	os.WriteFile(filepath.Join(dir, "api", "main.go"), []byte("package main\n\nimport \"net/http\"\n\nfunc main() {\n\tprintln(\"Local: http://localhost:"+strconv.Itoa(q)+"/\")\n\thttp.ListenAndServe(\"127.0.0.1:"+strconv.Itoa(q)+"\", nil)\n}\n"), 0o644)
	up, out := upkit.StartUpUntil(t, dir, testkit.NewGroup(), "api        run")
	text := upkit.WaitOut(t, out, "http://localhost:"+strconv.Itoa(q)+"  (")
	if !strings.Contains(text, "ready") || !strings.Contains(text, "not "+strconv.Itoa(p)) {
		t.Errorf("ready where it says:\n%s", text)
	}
	upkit.StopUp(t, up, up.Process.Pid, q)
}

// Tests don't hold an app back for minutes: they never decide whether it runs.
func TestUpStopsLongTests(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	defer func(d time.Duration) { testLimit = d }(testLimit)
	testLimit = 300 * time.Millisecond
	p := &plan.UpPart{Part: &plan.Part{Name: "api", Test: "sleep 20"}, Dir: t.TempDir()}
	start := time.Now()
	out := testkit.CaptureStderr(t, func() { preparePart(p) })
	if time.Since(start) > 8*time.Second || !strings.Contains(out, "stopped after") || !strings.Contains(out, "sleep 20") || strings.Contains(out, "failed") {
		t.Errorf("%s:\n%s", time.Since(start), out)
	}
}
