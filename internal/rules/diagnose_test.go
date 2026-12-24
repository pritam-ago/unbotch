package rules

import (
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestGoWindowsStackBug(t *testing.T) {
	r := &Result{Exit: 2, Out: "Exception 0xc0000005 0x0 0x0 0x7ff6a1b2c3d4\nPC=0x7ff6a1b2c3d4\n\n" +
		"fatal error: exception dispatched below goroutine stack bottom\n"}
	d := Diagnose(&Target{Lang: "go", Cmd: []string{"go", "run", "."}}, r)
	if !strings.Contains(d.Cause, "nil pointer") || !strings.Contains(strings.Join(d.Advice, "\n"), "https://github.com/golang/go/issues/81238") {
		t.Errorf("%+v", d)
	}
}

func TestMacLinkerError(t *testing.T) {
	mac := func(sym string) *Result {
		return &Result{Exit: 1, building: true, Out: "Undefined symbols for architecture arm64:\n  \"_" + sym +
			"\", referenced from:\n      _main in m-1a2b3c.o\nld: symbol(s) not found for architecture arm64\n" +
			"clang: error: linker command failed with exit code 1 (use -v to see invocation)\n"}
	}
	dir := testkit.Setup(t, map[string]string{"m.c": "int add(int,int);\nint main(){return add(1,-1);}\n", "add.c": "int add(int a, int b) {\n return a+b;\n}\n"})
	tg := &Target{Lang: "c", Cmd: []string{"cc"}, Src: []string{filepath.Join(dir, "m.c")}}
	d := Diagnose(tg, mac("add"))
	if !strings.HasPrefix(d.Cause, "add() is declared") || len(d.Fixes) != 1 || !strings.Contains(d.Checks[0], "add.c") {
		t.Errorf("other file: %+v", d)
	}
	d = Diagnose(tg, mac("sqrt"))
	if !strings.HasPrefix(d.Cause, "sqrt() is declared") || len(d.Fixes) != 1 || d.Fixes[0].Desc != "build with -lm" {
		t.Errorf("missing flag: %+v", d)
	}
}

func TestProgNames(t *testing.T) {
	mod := testkit.Setup(t, map[string]string{"go.mod": "module example.com/thing/v2\n\ngo 1.22\n"})
	for _, c := range []struct {
		cmd  []string
		want string // one of the names; "" means none
	}{
		{[]string{"node", "s.js"}, ""},
		{[]string{"python3", "a.py"}, ""},
		{[]string{"java", "Main.java"}, ""},
		{[]string{"npm", "run", "dev"}, ""},
		{[]string{"go", "run", "./cmd/app"}, "app"},
		{[]string{"go", "run", "-race", "./cmd/app"}, "app"},
		{[]string{"go", "run", "main.go"}, "main"},
		{[]string{"go", "run", mod}, "thing"},
		{[]string{"go", "run", mod}, filepath.Base(mod)},
		{[]string{"./server", "-p", "80"}, "server"},
	} {
		got := (&Target{Cmd: c.cmd}).progNames()
		if (c.want == "") != (got == nil) || (c.want != "" && !checks.Contains(got, c.want)) {
			t.Errorf("%v: got %q, want %q", c.cmd, got, c.want)
		}
	}
	if !checks.SameProg("server.exe", []string{"server"}) || !checks.SameProg("unbotch-test", []string{"unbotch-test-server-app"}) || checks.SameProg("node", []string{"server"}) {
		t.Error("sameProg")
	}
}

// Uses a port this test has just found free, so a real server on this machine can't answer.
func TestServiceNotRunning(t *testing.T) {
	py := checks.Python()
	if !checks.Has(py) {
		t.Skip("python not installed")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	dir := testkit.Setup(t, map[string]string{"a.py": "import socket\ntry:\n    socket.create_connection(('127.0.0.1', " + p + "))\nexcept OSError as e:\n    raise SystemExit('connect to 127.0.0.1:" + p + " failed: Connection refused')\n"})
	out, code, _ := testkit.RunIn(t, dir, "a.py")
	if code == 0 || !strings.Contains(out, "couldn't connect to 127.0.0.1:"+p) || !strings.Contains(out, "no server is running") {
		t.Errorf("exit %d\n%s", code, out)
	}
	// The name comes from the port number alone, whether or not something is running there.
	d := Diagnose(&Target{Lang: "python"}, &Result{Exit: 1, Out: "connect to localhost:27017 failed: Connection refused\n"})
	if !strings.Contains(d.Cause, "localhost:27017 (MongoDB's usual port)") {
		t.Errorf("%+v", d)
	}
}
