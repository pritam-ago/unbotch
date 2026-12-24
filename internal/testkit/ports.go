package testkit

import (
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// StartPy starts python -c code, and stops it when the test ends.
func StartPy(t *testing.T, code string, args ...string) *exec.Cmd {
	py := pythonHere()
	if _, err := exec.LookPath(py); err != nil {
		t.Skip("python not installed")
	}
	c := exec.Command(py, append([]string{"-c", code}, args...)...)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	return c
}

func FreePorts(t *testing.T) (int, int) {
	for {
		if p, q := FreePort(t), FreePort(t); p != q {
			return p, q
		}
	}
}

// FreePort is a port free on every address unbotch's check opens: on Linux, a port held on
// the network address passes a 127.0.0.1 check but not unbotch's. On Windows, 127.0.0.1 only:
// listening on every address there can bring up a firewall prompt.
func FreePort(t *testing.T) int {
	l, err := net.Listen("tcp", TestPortAddr+"0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

var TestPortAddr = map[bool]string{true: "127.0.0.1:", false: ":"}[runtime.GOOS == "windows"]

const ListenPy = "import socket,sys,time\ns=socket.socket()\ns.bind(('127.0.0.1',int(sys.argv[1])))\ns.listen()\ntime.sleep(60)\n"

func Alive(pid int) bool {
	if runtime.GOOS == "windows" {
		out, _ := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/NH", "/FO", "CSV").Output()
		return strings.Contains(string(out), `"`+strconv.Itoa(pid)+`"`)
	}
	p, err := os.FindProcess(pid)
	return err == nil && p.Signal(syscall.Signal(0)) == nil
}

// pythonHere is the python on PATH. (Windows without Python has a fake one that opens the Store.)
func pythonHere() string {
	names := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		names = []string{"python", "py", "python3"}
		if p, _ := exec.LookPath("python"); strings.Contains(p, "WindowsApps") {
			names = []string{"py", "python"}
		}
	}
	for _, n := range names {
		if _, err := exec.LookPath(n); err == nil {
			return n
		}
	}
	return names[0]
}
