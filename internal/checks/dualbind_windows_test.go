package checks

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Two programs of our own on one port, one on 127.0.0.1 and one on 0.0.0.0, as a local mongod
// and Docker can be on Windows: the check names both.
func TestHeldTwiceForReal(t *testing.T) {
	py := Python()
	if !Has(py) {
		t.Skip("python not installed")
	}
	p := testkit.FreePort(t)
	listen := func(host string) *exec.Cmd {
		c := exec.Command(py, "-c", "import socket,time\ns=socket.socket()\ns.bind(('"+host+"',"+strconv.Itoa(p)+"))\ns.listen()\nprint('up',flush=True)\ntime.sleep(60)\n")
		out, _ := c.StdoutPipe()
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Process.Kill(); c.Wait() })
		b := make([]byte, 2)
		done := make(chan bool, 1)
		go func() { n, _ := out.Read(b); done <- n == 2 }()
		select {
		case ok := <-done:
			if !ok {
				t.Skipf("couldn't listen on %s:%d", host, p)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no listener on %s:%d", host, p)
		}
		return c
	}
	local, wide := listen("127.0.0.1"), listen("0.0.0.0")
	msg := DoubleHeld(p)
	for _, w := range []string{"(PID " + strconv.Itoa(local.Process.Pid) + ") on 127.0.0.1", "(PID " + strconv.Itoa(wide.Process.Pid) + ") on 0.0.0.0"} {
		if !strings.Contains(msg, w) {
			t.Errorf("missing %q in %q", w, msg)
		}
	}
	wide.Process.Kill()
	wide.Wait()
	time.Sleep(300 * time.Millisecond)
	if msg := DoubleHeld(p); msg != "" {
		t.Errorf("one left: quiet: %q", msg)
	}
}
