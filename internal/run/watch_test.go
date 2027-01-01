package run

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// watchFor runs watch on c's process for d, then stops it the way exec does, and returns what it said.
func watchFor(c *exec.Cmd, status bool, slow, d time.Duration) string {
	var buf, out checks.Tail
	done, end := make(chan struct{}), make(chan struct{})
	go func() { watch(&rules.Target{}, c.Process.Pid, &buf, done, &out, status, slow); close(end) }()
	time.Sleep(d)
	close(done)
	<-end
	b, _ := out.Snapshot()
	return string(b)
}

func TestWatchStatus(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	other := strconv.Itoa(testkit.Busy(t)) // this test process listens here: it isn't part of the program's tree

	// The listener is a grandchild, like the program go run builds.
	grand := "import socket,sys,time\ns=socket.socket()\ns.bind(('127.0.0.1',int(sys.argv[1])))\ns.listen()\ntime.sleep(30)\n"
	c := testkit.StartPy(t, "import subprocess,sys\nsubprocess.run([sys.executable,'-c',sys.argv[1],sys.argv[2]])\n", grand, p)
	deadline := time.Now().Add(10 * time.Second)
	for !checks.Listening("127.0.0.1:"+p) && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if out := watchFor(c, true, time.Hour, 3*time.Second); out != "running: http://localhost:"+p+"\n" {
		t.Errorf("listening grandchild: got %q, want one line for port %s and nothing about %s", out, p, other)
	}
	if out := watchFor(c, false, time.Hour, 2*time.Second); out != "" {
		t.Errorf("stderr isn't a terminal: got %q, want nothing", out)
	}

	quiet := testkit.StartPy(t, "import time\ntime.sleep(10)\n")
	if out := watchFor(quiet, true, time.Second, 3500*time.Millisecond); out != "still starting (1s, no output yet)\n" {
		t.Errorf("quiet program: got %q, want the line once", out)
	}

	// A program that ends before slow: exec stops the watcher as soon as it exits.
	fast := testkit.StartPy(t, "import time\ntime.sleep(0.5)\n")
	var buf, out checks.Tail
	done, end := make(chan struct{}), make(chan struct{})
	go func() { watch(&rules.Target{}, fast.Process.Pid, &buf, done, &out, true, time.Second); close(end) }()
	fast.Wait()
	close(done)
	<-end
	time.Sleep(1500 * time.Millisecond)
	if b, _ := out.Snapshot(); len(b) != 0 {
		t.Errorf("program ended first: got %q, want nothing", b)
	}
}

// Only the program's own processes count: here a grandchild, like the program go run builds.
func TestOwnPorts(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	l.Close()
	other := testkit.Busy(t) // this test process listens here: it isn't part of the program's tree
	ready := filepath.Join(t.TempDir(), "ready")
	// It holds the port twice, and on IPv6 too where there is one: that is still one port.
	grand := "import socket,sys,time\ns=socket.socket()\ns.bind(('127.0.0.1',int(sys.argv[1])))\ns.listen()\nd=s.dup()\ntry:\n v=socket.socket(socket.AF_INET6)\n v.bind(('::1',int(sys.argv[1])))\n v.listen()\nexcept OSError:\n pass\nopen(sys.argv[2],'w').close()\ntime.sleep(30)\n"
	c := testkit.StartPy(t, "import subprocess,sys\nsubprocess.run([sys.executable,'-c',*sys.argv[1:]])\n", grand, strconv.Itoa(p), ready)
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if got := ownPorts(c.Process.Pid); len(got) != 1 || got[0] != p {
		t.Errorf("got %v, want [%d] and never %d", got, p, other)
	}
}

func TestEnvHint(t *testing.T) {
	env := map[string]string{"SMTP_HOST": "x", "EMPTY_ONE": ""}
	if h := envHint(&rules.Target{}, "SMTP_HOST isn't set\nEMPTY_ONE is missing\n", env); h != ".env has SMTP_HOST, but the app didn't load that file. Load .env when it starts (godotenv, dotenv, python-dotenv)" {
		t.Errorf("got %q", h)
	}
	if h := envHint(&rules.Target{}, "log: started SMTP_HOST client\n", env); h != "" {
		t.Errorf("no missing word: got %q", h)
	}
}

// What Node 24 prints for one error that has several lines with ECONNREFUSED in them.
var oneError = map[string]string{
	"an address": "Error: connect ECONNREFUSED 127.0.0.1:47399\n    at TCPConnectWrap.afterConnect [as oncomplete] (node:net:2083:16) {\n" +
		"  errno: -111,\n  code: 'ECONNREFUSED',\n  syscall: 'connect',\n  address: '127.0.0.1',\n  port: 47399\n}\n",
	"localhost, tried as ::1 and as 127.0.0.1": "AggregateError [ECONNREFUSED]: \n    at internalConnectMultiple (node:net:1492:18)\n    at afterConnectMultiple (node:net:2161:7) {\n" +
		"  code: 'ECONNREFUSED',\n  [errors]: [\n    Error: connect ECONNREFUSED ::1:47399\n        at createConnectionError (node:net:2124:14)\n        at afterConnectMultiple (node:net:2154:16) {\n" +
		"      errno: -111,\n      code: 'ECONNREFUSED',\n      syscall: 'connect',\n      address: '::1',\n      port: 47399\n    },\n" +
		"    Error: connect ECONNREFUSED 127.0.0.1:47399\n        at createConnectionError (node:net:2124:14)\n        at afterConnectMultiple (node:net:2154:16) {\n" +
		"      errno: -111,\n      code: 'ECONNREFUSED',\n      syscall: 'connect',\n      address: '127.0.0.1',\n      port: 47399\n    }\n  ]\n}\n",
	"the cause of another one": "TypeError: fetch failed\n    at node:internal/deps/undici/undici:13631:23 {\n  [cause]: Error: connect ECONNREFUSED 127.0.0.1:47399\n" +
		"      at TCPConnectWrap.afterConnect [as oncomplete] (node:net:2083:16) {\n    errno: -111,\n    code: 'ECONNREFUSED',\n    syscall: 'connect',\n    address: '127.0.0.1',\n    port: 47399\n  }\n}\n",
}

func TestTriggerWindowsOnePerError(t *testing.T) {
	for name, out := range oneError {
		for _, nl := range []string{"\n", "\r\n"} {
			text := strings.ReplaceAll("starting\n"+out+"still here\n", "\n", nl)
			wins := triggerWindows([]byte(text), 0)
			if len(wins) != 1 || !strings.Contains(wins[0], "ECONNREFUSED 127.0.0.1:47399") {
				t.Errorf("%s: want one window, with the address: %q", name, wins)
			}
			// The same error again, after the watcher has seen the first, is a new one.
			if again := triggerWindows([]byte(text+text), len(text)); len(again) != 1 {
				t.Errorf("%s, again: want one window: %q", name, again)
			}
		}
	}
	// The fields of an error that the last look had already: nothing new to explain.
	whole := oneError["an address"]
	if wins := triggerWindows([]byte(whole), strings.Index(whole, "  code:")); len(wins) != 0 {
		t.Errorf("the rest of a known error: want no window: %q", wins)
	}
}

func TestTriggerWindowsSecondError(t *testing.T) {
	first := oneError["an address"]
	for name, second := range map[string]string{
		"right after it":        strings.ReplaceAll(first, "47399", "47400"),
		"indented, and no part": "  S3: connect ECONNREFUSED 127.0.0.1:47400\n",
		"only its code":         "{\n  code: 'ECONNREFUSED',\n  port: 47400\n}\n",
	} {
		wins := triggerWindows([]byte(first+second), 0)
		if len(wins) != 2 || strings.Contains(wins[0], "ECONNREFUSED 127.0.0.1:47400") || strings.Contains(wins[1], "ECONNREFUSED 127.0.0.1:47399") {
			t.Errorf("%s: want a window for each error, without the other: %q", name, wins)
		}
	}
	// No { opens it, so an indented line is no field.
	if wins := triggerWindows([]byte("connect ECONNREFUSED 127.0.0.1:47399\n  connect ECONNREFUSED 127.0.0.1:47400\n"), 0); len(wins) != 2 {
		t.Errorf("two plain lines: want two windows: %q", wins)
	}
}
