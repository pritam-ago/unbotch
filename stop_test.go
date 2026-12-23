package main

import (
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCantStop(t *testing.T) {
	for _, o := range []*owner{{pid: 4, name: "System"}, {pid: 812, name: "svchost.exe"}, {pid: 1, name: "launchd"},
		{pid: os.Getpid(), name: "unbotch.test"}, {pid: os.Getppid(), name: "go"}} { // the last one started this test
		if cantStop(o) == "" {
			t.Errorf("%+v may be stopped", o)
		}
	}
	c := startPy(t, "import time\ntime.sleep(30)\n")
	if why := cantStop(&owner{pid: c.Process.Pid, name: "python"}); why != "" {
		t.Errorf("a program this test started: %s", why)
	}
}

func freeTestPorts(t *testing.T) (int, int) {
	for {
		if p, q := freeTestPort(t), freeTestPort(t); p != q {
			return p, q
		}
	}
}

// freeTestPort is a port free on every address unbotch's check opens: on Linux, a port held on
// the network address passes a 127.0.0.1 check but not unbotch's. On Windows, 127.0.0.1 only:
// listening on every address there can bring up a firewall prompt.
func freeTestPort(t *testing.T) int {
	l, err := net.Listen("tcp", testPortAddr+"0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

var testPortAddr = map[bool]string{true: "127.0.0.1:", false: ":"}[runtime.GOOS == "windows"]

const listenPy = "import socket,sys,time\ns=socket.socket()\ns.bind(('127.0.0.1',int(sys.argv[1])))\ns.listen()\ntime.sleep(60)\n"

// holder starts a program that listens on p, with a child of its own listening on q.
func holder(t *testing.T, p, q int) *os.Process {
	c := startPy(t, "import subprocess,sys\nsubprocess.Popen([sys.executable,'-c',sys.argv[1],sys.argv[3]])\nexec(sys.argv[1].replace('int(sys.argv[1])',sys.argv[2]))\n",
		listenPy, strconv.Itoa(p), strconv.Itoa(q))
	for i := 0; i < 100 && !(listening("127.0.0.1:"+strconv.Itoa(p)) && listening("127.0.0.1:"+strconv.Itoa(q))); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	return c.Process
}

func stopFixOf(t *testing.T, d *Diagnosis, mine *os.Process) Fix {
	o := portOwner(atoi(find(`port (\d+)`, d.Cause)[1]))
	if o == nil || !procTree(mine.Pid)[o.pid] {
		t.Fatalf("the port isn't held by a process this test started: %+v", o)
	}
	for _, f := range d.Fixes {
		if strings.HasPrefix(f.Desc, "stop ") {
			if f.Safe {
				t.Error("stopping a process must always ask")
			}
			return f
		}
	}
	t.Fatalf("no stop fix: %+v", d)
	return Fix{}
}

func TestStopPortOwner(t *testing.T) {
	p, q := freeTestPorts(t)
	mine := holder(t, p, q)
	d := explainPort(p, nil)
	f := stopFixOf(t, d, mine)
	if !strings.Contains(f.Desc, "(PID ") || !strings.Contains(f.Desc, "and the programs it started") {
		t.Errorf("desc: %s", f.Desc)
	}
	if err := f.Apply(); err != nil {
		t.Fatal(err)
	}
	if listening("127.0.0.1:"+strconv.Itoa(p)) || listening("127.0.0.1:"+strconv.Itoa(q)) {
		t.Error("the program or its child still listens")
	}
}

// Between the offer and the answer the port's owner can change: then nothing is stopped.
func TestStopChecksOwnerAgain(t *testing.T) {
	p, q := freeTestPorts(t)
	first := holder(t, p, q)
	f := stopFixOf(t, explainPort(p, nil), first)
	first.Kill()
	first.Wait()
	for i := 0; i < 50 && listening("127.0.0.1:"+strconv.Itoa(p)); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	startPy(t, listenPy, strconv.Itoa(p))
	for i := 0; i < 100 && !listening("127.0.0.1:"+strconv.Itoa(p)); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if err := f.Apply(); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Errorf("got %v", err)
	}
	if !listening("127.0.0.1:" + strconv.Itoa(p)) {
		t.Error("the new owner was stopped")
	}
}

// Docker's own process holds ports for containers: point at the container, never offer to stop Docker.
func TestDockerHoldsPort(t *testing.T) {
	p := freeTestPort(t) // no container publishes it, wherever this runs
	for _, name := range []string{"com.docker.backend.exe", "docker-proxy", "vpnkit"} {
		d := &Diagnosis{}
		describeOwner(d, p, &owner{pid: 4242, name: name}, nil)
		all := strings.Join(append(d.Checks, d.Advice...), "\n")
		if len(d.Fixes) != 0 || !strings.Contains(all, "Docker") || !strings.Contains(all, "docker ps --filter publish="+strconv.Itoa(p)) {
			t.Errorf("%s: %+v", name, d)
		}
	}
	if n := containerNames("web-1\nweb-2\n"); n != "web-1, web-2" {
		t.Error(n)
	}
}

// Moving to another port is safe and comes first, unless other files still point at the old one.
func TestPortMove(t *testing.T) {
	if !has("node") {
		t.Skip("node not installed")
	}
	p := strconv.Itoa(freeTestPort(t))
	startPy(t, listenPy, p)
	for i := 0; i < 100 && !listening("127.0.0.1:"+p); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	js := "const s=require('http').createServer().listen(process.env.PORT||" + p + ",'127.0.0.1',()=>{console.log('up on',s.address().port);s.close()})"
	out, code, _ := runIn(t, setup(t, map[string]string{"s.js": js}), "-y", "s.js")
	if code != 0 || !strings.Contains(out, "Working") || strings.Contains(out, "mention port") {
		t.Errorf("alone: exit %d\n%s", code, out)
	}
	dir := setup(t, map[string]string{"s.js": js, "client/vite.config.js": "export default {\n  server: { proxy: { '/api': 'http://localhost:" + p + "' } },\n}\n",
		".env": "PORT=" + p + "\n"}) // PORT itself in .env is the setting we change, not a mention
	out, code, _ = runIn(t, dir, "-y", "s.js")
	if code == 0 || !strings.Contains(out, "other files mention port "+p+" too: client/vite.config.js:2") || strings.Contains(out, ".env:1") || strings.Contains(out, "Fixing") {
		t.Errorf("mentioned: exit %d\n%s", code, out)
	}
}

// "unbotch port N" offers the stop too. Without a terminal it is never applied, and -n never offers it.
func TestPortCommandOffersStop(t *testing.T) {
	p := strconv.Itoa(freeTestPort(t))
	c := startPy(t, listenPy, p)
	for i := 0; i < 100 && !listening("127.0.0.1:"+p); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	out, code, _ := runIn(t, t.TempDir(), "-y", "port", p)
	if code != 1 || !strings.Contains(out, "Fix: stop ") || !strings.Contains(out, "this one always asks first") || !listening("127.0.0.1:"+p) {
		t.Errorf("exit %d\n%s", code, out)
	}
	out, _, _ = runIn(t, t.TempDir(), "-n", "port", p)
	if strings.Contains(out, "Fix:") || strings.Contains(out, "Not applied") {
		t.Errorf("-n offered a fix:\n%s", out)
	}
	if c.ProcessState != nil {
		t.Error("the holder was stopped")
	}
}
