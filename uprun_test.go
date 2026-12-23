package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// goServer is a project with one Go part that serves on port p, trusted as if the user said yes.
func goServer(t *testing.T, p int) string {
	dir := setup(t, map[string]string{
		"RUN.md":  fmt.Sprintf("# srv\n\n## api\n- folder: .\n- build: go build ./...\n- run: go run .\n- port: %d\n", p),
		"go.mod":  "module srv\n\ngo 1.22\n",
		"main.go": fmt.Sprintf("package main\n\nimport \"net/http\"\n\nfunc main() {\n\tprintln(\"serving\")\n\thttp.ListenAndServe(\"127.0.0.1:%d\", nil)\n}\n", p),
	})
	cfg := t.TempDir()
	t.Setenv("UNBOTCH_CONFIG_DIR", cfg)
	b, _ := os.ReadFile(filepath.Join(dir, "RUN.md"))
	if err := trust(dir, planHash(string(b))); err != nil {
		t.Fatal(err)
	}
	return dir
}

// startUp starts unbotch up in dir and waits until out says ready.
func startUp(t *testing.T, dir string, attr *syscall.SysProcAttr, args ...string) (*exec.Cmd, *tail) {
	return startUpUntil(t, dir, attr, " ready ", args...)
}

// startUpUntil starts unbotch up in dir and waits until out has until.
func startUpUntil(t *testing.T, dir string, attr *syscall.SysProcAttr, until string, args ...string) (*exec.Cmd, *tail) {
	var out tail
	c := exec.Command(bin, append([]string{"up"}, args...)...)
	c.Dir, c.Stdout, c.Stderr, c.SysProcAttr = dir, &out, &out, attr
	c.WaitDelay = 5 * time.Second // a leftover holding the output open mustn't hang the test
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopTree(c.Process.Pid) })
	for i := 0; i < 900; i++ {
		if b, _ := out.snapshot(); strings.Contains(string(b), until) {
			tree := procTree(c.Process.Pid) // whatever happens next, these are this test's to stop
			t.Cleanup(func() {
				for pid := range tree {
					if p, err := os.FindProcess(pid); err == nil && alive(pid) {
						p.Kill()
					}
				}
			})
			return c, &out
		}
		time.Sleep(100 * time.Millisecond)
	}
	b, _ := out.snapshot()
	t.Fatalf("no %q after 90s:\n%s", until, b)
	return nil, nil
}

func alive(pid int) bool {
	if runtime.GOOS == "windows" {
		out, _ := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/NH", "/FO", "CSV").Output()
		return strings.Contains(string(out), `"`+strconv.Itoa(pid)+`"`)
	}
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

// leftovers waits up to 10s for the tree's processes and the port to be gone, and says what's left.
func leftovers(tree map[int]bool, port int) []string {
	var left []string
	for i := 0; i < 100; i++ {
		left = nil
		for pid := range tree {
			if alive(pid) {
				left = append(left, "PID "+strconv.Itoa(pid))
			}
		}
		if listening("127.0.0.1:" + strconv.Itoa(port)) {
			left = append(left, "port "+strconv.Itoa(port))
		}
		if len(left) == 0 {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return left
}

// If unbotch up is killed, everything it started stops too.
func TestUpKilled(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	p := freeTestPort(t)
	up, out := startUp(t, goServer(t, p), nil)
	tree := procTree(up.Process.Pid)
	if len(tree) < 3 {
		t.Fatalf("want unbotch up, its child and the program, got %v", tree)
	}
	up.Process.Kill()
	up.Wait()
	if left := leftovers(tree, p); left != nil {
		b, _ := out.snapshot()
		t.Errorf("left behind: %v\n%s", left, b)
	}
}

// Ctrl+C (Ctrl+Break on Windows) stops the part and everything it started, and says so.
func TestUpInterrupted(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	p := freeTestPort(t)
	up, out := startUp(t, goServer(t, p), newGroup())
	tree := procTree(up.Process.Pid)
	if err := interrupt(up.Process.Pid); err != nil {
		t.Skip("can't send Ctrl+C here: ", err)
	}
	up.Wait()
	b, _ := out.snapshot()
	if left := leftovers(tree, p); left != nil || !strings.Contains(string(b), "stopped") {
		t.Errorf("left behind: %v\n%s", left, b)
	}
}

// newUpCmd makes an unbotch up in dir, in its own process group, writing to out.
func newUpCmd(dir string, out *tail) *exec.Cmd {
	c := exec.Command(bin, "up")
	c.Dir, c.Stdout, c.Stderr, c.SysProcAttr = dir, out, out, newGroup()
	c.WaitDelay = 5 * time.Second
	return c
}

// listenOn holds a port on 127.0.0.1 for the test, as another program would.
func listenOn(t *testing.T, port int) interface{ Close() error } {
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}
