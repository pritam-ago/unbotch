package upkit

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// StartUp starts unbotch up in dir and waits until out says ready.
func StartUp(t *testing.T, dir string, attr *syscall.SysProcAttr, args ...string) (*exec.Cmd, *checks.Tail) {
	return StartUpUntil(t, dir, attr, " ready ", args...)
}

// StartUpUntil starts unbotch up in dir and waits until out has until.
func StartUpUntil(t *testing.T, dir string, attr *syscall.SysProcAttr, until string, args ...string) (*exec.Cmd, *checks.Tail) {
	var out checks.Tail
	c := exec.Command(testkit.Bin(), append([]string{"up"}, args...)...)
	c.Dir, c.Stdout, c.Stderr, c.SysProcAttr = dir, &out, &out, attr
	c.WaitDelay = 5 * time.Second // a leftover holding the output open mustn't hang the test
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { checks.StopTree(c.Process.Pid) })
	for i := 0; i < 900; i++ {
		if b, _ := out.Snapshot(); strings.Contains(string(b), until) {
			tree := checks.ProcTree(c.Process.Pid) // whatever happens next, these are this test's to stop
			t.Cleanup(func() {
				for pid := range tree {
					if p, err := os.FindProcess(pid); err == nil && testkit.Alive(pid) {
						p.Kill()
					}
				}
			})
			return c, &out
		}
		time.Sleep(100 * time.Millisecond)
	}
	b, _ := out.Snapshot()
	t.Fatalf("no %q after 90s:\n%s", until, b)
	return nil, nil
}

// NewUpCmd makes an unbotch up in dir, in its own process group, writing to out.
func NewUpCmd(dir string, out *checks.Tail) *exec.Cmd {
	c := exec.Command(testkit.Bin(), "up")
	c.Dir, c.Stdout, c.Stderr, c.SysProcAttr = dir, out, out, testkit.NewGroup()
	c.WaitDelay = 5 * time.Second
	return c
}

// Leftovers waits up to 10s for the tree's processes and the port to be gone, and says what's left.
func Leftovers(tree map[int]bool, port int) []string {
	var left []string
	for i := 0; i < 100; i++ {
		left = nil
		for pid := range tree {
			if testkit.Alive(pid) {
				left = append(left, "PID "+strconv.Itoa(pid))
			}
		}
		if checks.Listening("127.0.0.1:" + strconv.Itoa(port)) {
			left = append(left, "port "+strconv.Itoa(port))
		}
		if len(left) == 0 {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return left
}

// NoneLeft waits up to 10s for the tree's processes and the ports to be gone; it says what's left.
func NoneLeft(tree map[int]bool, ports ...int) []string {
	var left []string
	for i := 0; i < 100; i++ {
		left = nil
		for pid := range tree {
			if testkit.Alive(pid) {
				left = append(left, "PID "+strconv.Itoa(pid))
			}
		}
		for _, p := range ports {
			if checks.Listening("127.0.0.1:" + strconv.Itoa(p)) {
				left = append(left, "port "+strconv.Itoa(p))
			}
		}
		if left == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return left
}

// StopUp interrupts unbotch up like Ctrl+C, and says what's left behind.
func StopUp(t *testing.T, up interface {
	Wait() error
}, pid int, ports ...int) []string {
	time.Sleep(time.Second) // let late children start, so they're in the snapshot
	tree := checks.ProcTree(pid)
	if err := testkit.Interrupt(pid); err != nil {
		t.Skip("can't send Ctrl+C here: ", err)
	}
	up.Wait()
	return NoneLeft(tree, ports...)
}

// StartUpLong is StartUpUntil with time for npm install: 5 minutes.
func StartUpLong(t *testing.T, dir, until string) (*exec.Cmd, *checks.Tail) {
	var out checks.Tail
	c := NewUpCmd(dir, &out)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { checks.StopTree(c.Process.Pid) })
	for i := 0; i < 3000; i++ {
		if b, _ := out.Snapshot(); strings.Contains(string(b), until) {
			return c, &out
		}
		time.Sleep(100 * time.Millisecond)
	}
	b, _ := out.Snapshot()
	t.Fatalf("no %q after 5 minutes:\n%s", until, b)
	return nil, nil
}

// WaitOut waits until out has every one of want, up to 90s.
func WaitOut(t *testing.T, out *checks.Tail, want ...string) string {
	t.Helper()
	for i := 0; i < 900; i++ {
		b, _ := out.Snapshot()
		ok := true
		for _, w := range want {
			ok = ok && strings.Contains(string(b), w)
		}
		if ok {
			return string(b)
		}
		time.Sleep(100 * time.Millisecond)
	}
	b, _ := out.Snapshot()
	t.Fatalf("waited 90s for %q:\n%s", want, b)
	return ""
}
