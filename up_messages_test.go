package main

import (
	"os"
	"path/filepath"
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
