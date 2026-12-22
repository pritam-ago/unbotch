package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// startPy starts python -c code, and stops it when the test ends.
func startPy(t *testing.T, code string, args ...string) *exec.Cmd {
	py := python()
	if !has(py) {
		t.Skip("python not installed")
	}
	c := exec.Command(py, append([]string{"-c", code}, args...)...)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	return c
}

// watchFor runs watch on c's process for d, then stops it the way exec does, and returns what it said.
func watchFor(c *exec.Cmd, status bool, slow, d time.Duration) string {
	var buf, out tail
	done, end := make(chan struct{}), make(chan struct{})
	go func() { (&Target{}).watch(c.Process.Pid, &buf, done, &out, status, slow); close(end) }()
	time.Sleep(d)
	close(done)
	<-end
	b, _ := out.snapshot()
	return string(b)
}

func TestWatchStatus(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	other := strconv.Itoa(busy(t)) // this test process listens here: it isn't part of the program's tree

	// The listener is a grandchild, like the program go run builds.
	grand := "import socket,sys,time\ns=socket.socket()\ns.bind(('127.0.0.1',int(sys.argv[1])))\ns.listen()\ntime.sleep(30)\n"
	c := startPy(t, "import subprocess,sys\nsubprocess.run([sys.executable,'-c',sys.argv[1],sys.argv[2]])\n", grand, p)
	deadline := time.Now().Add(10 * time.Second)
	for !listening("127.0.0.1:"+p) && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if out := watchFor(c, true, time.Hour, 3*time.Second); out != "running: http://localhost:"+p+"\n" {
		t.Errorf("listening grandchild: got %q, want one line for port %s and nothing about %s", out, p, other)
	}
	if out := watchFor(c, false, time.Hour, 2*time.Second); out != "" {
		t.Errorf("stderr isn't a terminal: got %q, want nothing", out)
	}

	quiet := startPy(t, "import time\ntime.sleep(10)\n")
	if out := watchFor(quiet, true, time.Second, 3500*time.Millisecond); out != "still starting (1s, no output yet)\n" {
		t.Errorf("quiet program: got %q, want the line once", out)
	}

	// A program that ends before slow: exec stops the watcher as soon as it exits.
	fast := startPy(t, "import time\ntime.sleep(0.5)\n")
	var buf, out tail
	done, end := make(chan struct{}), make(chan struct{})
	go func() { (&Target{}).watch(fast.Process.Pid, &buf, done, &out, true, time.Second); close(end) }()
	fast.Wait()
	close(done)
	<-end
	time.Sleep(1500 * time.Millisecond)
	if b, _ := out.snapshot(); len(b) != 0 {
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
	other := busy(t) // this test process listens here: it isn't part of the program's tree
	grand := "import socket,sys,time\ns=socket.socket()\ns.bind(('127.0.0.1',int(sys.argv[1])))\ns.listen()\ntime.sleep(30)\n"
	c := startPy(t, "import subprocess,sys\nsubprocess.run([sys.executable,'-c',sys.argv[1],sys.argv[2]])\n", grand, strconv.Itoa(p))
	for i := 0; i < 100 && !listening("127.0.0.1:"+strconv.Itoa(p)); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if got := ownPorts(c.Process.Pid); len(got) != 1 || got[0] != p {
		t.Errorf("got %v, want [%d] and never %d", got, p, other)
	}
}

func TestEnvHint(t *testing.T) {
	env := map[string]string{"SMTP_HOST": "x", "EMPTY_ONE": ""}
	if h := (&Target{}).envHint("SMTP_HOST isn't set\nEMPTY_ONE is missing\n", env); h != ".env has SMTP_HOST, but the app didn't load that file. Load .env when it starts (godotenv, dotenv, python-dotenv)" {
		t.Errorf("got %q", h)
	}
	if h := (&Target{}).envHint("log: started SMTP_HOST client\n", env); h != "" {
		t.Errorf("no missing word: got %q", h)
	}
}

// A venv made by MSYS2's or Cygwin's Python keeps python in bin, even on Windows.
func TestVenvPythonInBin(t *testing.T) {
	exe := filepath.Join(".venv", "bin", "python")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	dir := setup(t, map[string]string{exe: ""})
	wd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(wd)
	if got := venvPython(); got == "" || filepath.Base(filepath.Dir(got)) != "bin" {
		t.Errorf("got %q", got)
	}
}
