package run

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
