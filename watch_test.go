package main

import (
	"net"
	"os/exec"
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
