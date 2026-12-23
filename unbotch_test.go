package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

var bin string

func TestMain(m *testing.M) {
	dir, _ := os.MkdirTemp("", "unbotch-test")
	bin = filepath.Join(dir, "unbotch")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	// UNBOTCH_TEST_RACE=1 builds unbotch with the race detector. GOFLAGS=-race would also reach
	// the test programs' own go run, and a deadlocked program built that way never exits.
	args := []string{"build", "-o", bin}
	if os.Getenv("UNBOTCH_TEST_RACE") != "" {
		args = append(args, "-race")
	}
	if out, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
		panic(string(out))
	}
	// No test may reach a real Docker unless it was asked for in CI: a stand-in docker that always
	// fails comes first on PATH. Tests that need docker put the fake one in front of it. Real
	// containers run only in CI, and only in the jobs that ask: UNBOTCH_TEST_DOCKER (the real
	// services) or UNBOTCH_BREAK. CI alone isn't enough, so CI=true on a developer's machine
	// still never reaches its Docker.
	if !realDockerAsked() {
		stub := filepath.Join(dir, "nodocker")
		exe := filepath.Join(stub, "docker")
		if runtime.GOOS == "windows" {
			exe += ".exe"
		}
		c := exec.Command("go", "build", "-o", exe, ".")
		c.Dir = filepath.Join("testdata", "fakedocker")
		if out, err := c.CombinedOutput(); err != nil {
			panic(string(out))
		}
		os.Setenv("PATH", stub+string(os.PathListSeparator)+os.Getenv("PATH"))
		os.Unsetenv("FAKE_DOCKER") // so the stand-in fails every call
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// realDockerAsked says whether this run may use the machine's real Docker: only in CI, and only
// in a job that asks for real containers.
func realDockerAsked() bool {
	return os.Getenv("CI") != "" && (os.Getenv("UNBOTCH_TEST_DOCKER") == "1" || os.Getenv("UNBOTCH_BREAK") != "")
}

type tcase struct {
	name  string
	needs string
	files map[string]string
	args  string
	exit  int // -1: any failure
	want  []string
	not   []string
}

var cases = []tcase{
	// Setup problems it should fix and then run successfully.
	{"py missing package declared", "python3", map[string]string{"app.py": "import cowsay\nprint('cow', cowsay.__version__)\n", "requirements.txt": "cowsay==6.1\n"}, "-y app.py", 0, []string{"listed in requirements.txt", "cow 6.1", "Working"}, nil},
	{"py undeclared package is never auto-installed", "python3", map[string]string{"app.py": "import serial\n"}, "-y app.py", -1, []string{"pyserial", "Not applied"}, []string{"Working"}},
	{"py typo of stdlib", "python3", map[string]string{"app.py": "import jsn\n"}, "-y app.py", -1, []string{"did you mean json"}, []string{"pip install"}},
	{"py env from .env", "python3", map[string]string{"app.py": "import os\nprint('db', os.environ['DATABASE_URL'])\n", ".env": "DATABASE_URL=\"pg://x\" # local\nOTHER=1\n"}, "-y app.py", 0, []string{"nothing loaded that file", "db pg://x", "Working"}, nil},
	{"env var isn't set", "python3", map[string]string{"a.py": "import os, sys\nif not os.environ.get('SMTP_HOST'):\n    sys.exit(\"SMTP_HOST isn't set\")\nprint('mail on')\n", ".env": "SMTP_HOST=mail.local\n"}, "-y a.py", 0, []string{"SMTP_HOST isn't set", "nothing loaded that file", "mail on", "Working"}, []string{"mail.local"}},
	{"env var unset", "node", map[string]string{"app.js": "if(!process.env.GOOGLE_CLIENT_ID){console.error('GOOGLE_CLIENT_ID is unset');process.exit(1)}console.log('sign-in on')", ".env": "GOOGLE_CLIENT_ID=abc123\n"}, "-y app.js", 0, []string{"nothing loaded that file", "sign-in on", "Working"}, []string{"abc123"}},
	{"node env message", "node", map[string]string{"app.js": "if(!process.env.API_TOKEN) throw new Error('API_TOKEN is required');console.log('up')", ".env": "API_TOKEN=abc\n"}, "-y app.js", 0, []string{"up", "Working"}, []string{"abc"}},
	// A local package with a name nobody has, so no node_modules in a parent folder can provide it.
	{"node deps not installed", "npm", map[string]string{"package.json": `{"scripts":{"start":"node index.js"},"dependencies":{"unbotch-test-dep":"file:./dep"}}`, "index.js": "console.log('dep', require('unbotch-test-dep')('1m'))",
		"dep/package.json": `{"name":"unbotch-test-dep","version":"1.0.0","main":"index.js"}`, "dep/index.js": "module.exports = s => s === '1m' ? 60000 : 0\n"}, "-y", 0, []string{"unbotch-test-dep is in package.json but isn't installed", "dep 60000", "Working"}, nil},
	{"go one file of a package", "go", map[string]string{"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() { hello() }\n", "h.go": "package main\n\nfunc hello() { println(\"hi there\") }\n"}, "-y main.go", 0, []string{"defined in h.go", "hi there", "Working"}, nil},
	{"c needs -lm", "gcc", map[string]string{"m.c": "#include <stdio.h>\n#include <math.h>\nint main(int c,char**v){printf(\"%.1f\\n\",sqrt(c+15.0));}\n"}, "-y m.c", 0, []string{"-lm", "4.0", "Working"}, nil},
	{"c other file not compiled", "gcc", map[string]string{"m.c": "int add(int,int);\nint main(){return add(1,-1);}\n", "add.c": "int add(int a, int b) {\n return a+b;\n}\n"}, "-y m.c", 0, []string{"isn't being compiled", "Working"}, nil},
	{"bash style variable", "python3", map[string]string{"a.py": "import os\nprint(os.environ['ZED'])\n"}, "ZED=42 a.py", 0, []string{"42"}, []string{"Why it failed"}},
	// Bugs in the code: right line, right reason, nothing changed.
	{"py None", "python3", map[string]string{"a.py": "def find(n):\n    pass\n\nuser = find('v')\nprint(user.name)\n"}, "a.py", 1, []string{"something is None", "a.py:5", "user was None"}, nil},
	{"py index with locals", "python3", map[string]string{"a.py": "def f(xs, i):\n    return xs[i]\nf([1, 2, 3], 7)\n"}, "a.py", 1, []string{"past the end", "a.py:2", "xs was [1, 2, 3]", "i was 7"}, nil},
	{"py secrets hidden", "python3", map[string]string{"a.py": "def f(password):\n    return password['x']\nf('hunter2')\n"}, "a.py", 1, []string{"(hidden)"}, []string{"was 'hunter2'"}},
	{"py syntax", "python3", map[string]string{"a.py": "def f(:\n    pass\n"}, "a.py", 1, []string{"can't read this file", "a.py:1"}, nil},
	{"py wrong file path", "python3", map[string]string{"a.py": "open('users.csv')\n", "data/users.csv": "x"}, "a.py", 1, []string{"doesn't exist: users.csv", "data/users.csv"}, nil},
	{"js undefined", "node", map[string]string{"a.js": "const user = {};\nfunction show(u) {\n  return u.profile.name;\n}\nshow(user);\n"}, "a.js", 1, []string{"u.profile is undefined", "a.js:3"}, nil},
	{"js typo", "node", map[string]string{"a.js": "const message = 'x';\nconsole.log(mesage);\n"}, "a.js", 1, []string{"mesage was never defined", "message", "a.js:2"}, nil},
	{"js wrong path", "node", map[string]string{"a.js": "require('./utls')\n", "utils.js": ""}, "a.js", 1, []string{"utils.js"}, nil},
	{"go nil map", "go", map[string]string{"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {\n\tvar m map[string]int\n\tm[\"a\"] = 1\n}\n"}, "", 1, []string{"never created", "main.go:5"}, nil},
	{"go nil pointer", "go", map[string]string{"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\ntype T struct{ n int }\n\nfunc main() {\n\tvar t *T\n\tprintln(t.n)\n}\n"}, "", 1, []string{"nil pointer", "main.go:7"}, nil},
	{"go missing import", "go", map[string]string{"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {\n\tfmt.Println(1)\n}\n"}, "", 1, []string{`add this import: "fmt"`, "main.go:4"}, nil},
	{"go deadlock", "go", map[string]string{"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {\n\tc := make(chan int)\n\tc <- 1\n}\n"}, "", 1, []string{"deadlock", "chan send", "main.go:5"}, nil},
	{"go map race", "go", map[string]string{"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\nimport \"time\"\n\nfunc main() {\n\tm := map[int]int{}\n\tfor g := 0; g < 8; g++ {\n\t\tgo func() {\n\t\t\tfor i := 0; ; i++ {\n\t\t\t\tm[i%9] = i\n\t\t\t}\n\t\t}()\n\t}\n\ttime.Sleep(3 * time.Second)\n}\n"}, "", 1, []string{"same map at once", "race detector points at main.go:10", "sync.Mutex"}, nil},
	{"java null", "java", map[string]string{"Main.java": "public class Main {\n  static String s;\n  public static void main(String[] a) {\n    System.out.println(s.length());\n  }\n}\n"}, "Main.java", 1, []string{"is null", "Main.java:4"}, nil},
	{"java bounds", "java", map[string]string{"Main.java": "public class Main {\n  public static void main(String[] a) {\n    int[] x = new int[3];\n    for (int i = 0; i <= x.length; i++) x[i] = i;\n  }\n}\n"}, "Main.java", 1, []string{"past the end", "Main.java:4"}, nil},
	{"java missing import", "java", map[string]string{"Main.java": "public class Main {\n  public static void main(String[] a) {\n    List<String> x = null;\n  }\n}\n"}, "Main.java", 1, []string{"import java.util.List;", "Main.java:3"}, nil},
	{"c segfault", "gcc", map[string]string{"a.c": "#include <stdio.h>\nint get(int *p) {\n  return *p;\n}\nint main() {\n  printf(\"%d\\n\", get(0));\n}\n"}, "a.c", 1, []string{"null pointer", "a.c:3"}, nil},
	{"c use after free crash", "gcc", map[string]string{"a.c": "#include <stdlib.h>\nint main() {\n  char *p = malloc(10);\n  free(p);\n  free(p);\n}\n"}, "a.c", 1, []string{"freed the same memory twice", "a.c:5"}, nil},
	{"cpp missing include", "g++", map[string]string{"a.cpp": "int main() {\n  std::vector<int> v;\n}\n"}, "a.cpp", 1, []string{"#include <vector>", "a.cpp:2"}, nil},
	{"rust panic", "rustc", map[string]string{"a.rs": "fn main() {\n    let v: Vec<i32> = vec![];\n    println!(\"{}\", v[3]);\n}\n"}, "a.rs", 101, []string{"panic: index out of bounds", "a.rs:3"}, nil},
	// Everything else.
	{"unknown error is not guessed", "python3", map[string]string{"a.py": "import sys\nprint('flux capacitor', file=sys.stderr)\nsys.exit(3)\n"}, "a.py", 3, []string{"won't guess"}, nil},
	{"command missing", "", nil, "nosuchtool --x", 127, []string{"isn't installed"}, nil},
	{"file name typo", "", map[string]string{"server.py": ""}, "sever.py", 2, []string{"Did you mean server.py"}, nil},
	{"dry run changes nothing", "gcc", map[string]string{"m.c": "#include <math.h>\nint main(int c,char**v){return sqrt(c)>9;}\n"}, "-n -y m.c", 1, []string{"-lm"}, []string{"Fixing"}},
	{"success is silent", "python3", map[string]string{"a.py": "print('fine')\n"}, "a.py", 0, []string{"fine"}, []string{"Why", "Working"}},
}

// MinGW links sqrt without -lm and has no sanitizers; macOS clang words things differently.
var linuxOnly = map[string]bool{"c needs -lm": true, "dry run changes nothing": true, "c segfault": true,
	"c use after free crash": true, "cpp missing include": true}

func runIn(t *testing.T, dir string, args ...string) (string, int, time.Duration) {
	c := exec.Command(bin, args...)
	c.Dir = dir
	s := time.Now()
	out, _ := c.CombinedOutput()
	return string(out), c.ProcessState.ExitCode(), time.Since(s)
}

func setup(t *testing.T, files map[string]string) string {
	dir := t.TempDir()
	for f, s := range files {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(s), 0o644)
	}
	return dir
}

func TestCases(t *testing.T) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				if linuxOnly[c.name] {
					t.Skip("this compiler behaves differently on Windows")
				}
				if c.needs == "python3" {
					c.needs = "python"
				}
				if c.exit > 0 { // Windows crash codes are different numbers
					c.exit = -1
				}
			}
			if runtime.GOOS == "darwin" && linuxOnly[c.name] {
				t.Skip("this compiler behaves differently on macOS")
			}
			if c.needs != "" && !has(c.needs) {
				t.Skip(c.needs + " not installed")
			}
			dir := setup(t, c.files)
			if c.name == "go map race" {
				// What's tested is the line the race detector points at, which needs its build of
				// the standard library. Built here, untimed, so a cold cache can't decide the result;
				// a rerun that runs out of time is TestRaceRerunTooSlow's.
				b := exec.Command("go", "build", "-race", "-o", filepath.Join(t.TempDir(), "race.exe"), ".")
				b.Dir = dir
				if out, err := b.CombinedOutput(); err != nil {
					t.Skipf("no race detector here (it needs cgo): %v\n%s", err, out)
				}
			}
			out, code, took := runIn(t, dir, strings.Fields(c.args)...)
			t.Logf("exit %d in %s\n%s", code, took.Round(time.Millisecond), out)
			if code != c.exit && !(c.exit == -1 && code != 0) {
				t.Errorf("exit code %d, want %d", code, c.exit)
			}
			if runtime.GOOS == "windows" && c.needs == "go" && strings.Contains(out, "golang/go/issues/81238") {
				t.Log("Go's Windows crash bug hid the panic; accepting that diagnosis instead")
				c.want = nil
			}
			for _, w := range c.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q", w)
				}
			}
			for _, w := range c.not {
				if strings.Contains(out, w) {
					t.Errorf("should not contain %q", w)
				}
			}
		})
	}
}

func busy(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l.Addr().(*net.TCPAddr).Port
}

func TestPortBusy(t *testing.T) {
	p := strconv.Itoa(busy(t))
	js := "const s=require('http').createServer().listen(process.env.PORT||" + p + ",'127.0.0.1',()=>{console.log('up on',s.address().port);s.close()})"
	py := "import http.server\nport = " + p + "\nhttp.server.HTTPServer(('127.0.0.1', port), None)\n"
	gosrc := "package main\n\nimport (\n\t\"log\"\n\t\"net/http\"\n)\n\nfunc main() {\n\tlog.Fatal(http.ListenAndServe(\"127.0.0.1:" + p + "\", nil))\n}\n"
	dir := setup(t, map[string]string{"s.js": js, "p.py": py, "m/main.go": gosrc}) // only s.js reads PORT
	out, code, _ := runIn(t, dir, "-y", "s.js")
	if code != 0 || !strings.Contains(out, "is listening on it") || !strings.Contains(out, "up on") {
		t.Errorf("node: exit %d\n%s", code, out)
	}
	for _, a := range []string{"p.py", "m/main.go"} {
		out, code, _ = runIn(t, dir, "-y", a)
		if code == 0 || !strings.Contains(out, "port "+p+" is already in use") || strings.Contains(out, "Fixing") {
			t.Errorf("%s: exit %d\n%s", a, code, out)
		}
	}
	out, code, _ = runIn(t, dir, "port", p)
	t.Log(out)
	if code != 1 || !strings.Contains(out, "PID "+strconv.Itoa(os.Getpid())) {
		t.Errorf("port command: exit %d\n%s", code, out)
	}
}

// The Windows lookups can't run on other systems, so check their parsers on real-looking output.
func TestWindowsParsers(t *testing.T) {
	ns := "  Proto  Lokale Adresse  Remoteadresse  Status  PID\r\n  TCP    127.0.0.1:6379    0.0.0.0:0    ABHÖREN    4312\r\n  TCP    127.0.0.1:50100   127.0.0.1:6379   HERGESTELLT  99\r\n"
	if p := netstatPID(ns, 6379); p != 4312 {
		t.Error("netstat", p)
	}
	if p := netstatPID(ns, 50100); p != 0 {
		t.Error("a client connection isn't a listener", p)
	}
	if n, s := parseTasklist("\"redis-server.exe\",\"4312\",\"Redis\"\r\n"); n != "redis-server.exe" || s != "Redis" {
		t.Error(n, s)
	}
	if n, s := parseTasklist("\"node.exe\",\"9\",\"N/A\"\r\n"); n != "node.exe" || s != "" {
		t.Error(n, s)
	}
	ex := "Start Port    End Port\n----------    --------\n      1739        1838\n     50000       50059     *\n"
	if r := excludedRange(ex, 1800); r != "1739-1838" {
		t.Error(r)
	}
	if r := excludedRange(ex, 6379); r != "" {
		t.Error(r)
	}
}

// MinGW on Windows has no sanitizers, so the crash finder falls back to gdb.
func TestGdbFallback(t *testing.T) {
	if !has("gdb") || runtime.GOOS != "linux" {
		t.Skip("needs gdb")
	}
	dir := setup(t, map[string]string{"a.c": "int get(int *p) {\n  return *p;\n}\nint main() { return get(0); }\n"})
	real, _ := exec.LookPath("gcc")
	fake := t.TempDir()
	os.WriteFile(filepath.Join(fake, "gcc"), []byte("#!/bin/sh\ncase \"$*\" in *fsanitize*) echo no asan; exit 1;; esac\nexec "+real+" \"$@\"\n"), 0o755)
	t.Setenv("PATH", fake+":"+os.Getenv("PATH"))
	out, _, _ := runIn(t, dir, "a.c")
	if !strings.Contains(out, "a.c:2") || !strings.Contains(out, "gdb") {
		t.Error(out)
	}
}

func TestCtrlC(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	dir := setup(t, map[string]string{"a.py": "import time\nprint('up')\ntime.sleep(30)\n"})
	c := exec.Command("python3", "-c", "import subprocess,os,time,signal,sys\np=subprocess.Popen(sys.argv[1:],start_new_session=True)\ntime.sleep(1)\nos.killpg(p.pid,signal.SIGINT)\np.wait()", bin, "a.py")
	c.Dir = dir
	s := time.Now()
	out, _ := c.CombinedOutput()
	if time.Since(s) > 5*time.Second || strings.Contains(string(out), "Why it failed") {
		t.Errorf("%s\n%s", time.Since(s), out)
	}
}

// The hook is loaded as sitecustomize. Most Pythons, and every venv, have no sitecustomize
// of their own, and the hook used to break there.
func TestPythonHookInVenv(t *testing.T) {
	py := python()
	if !has(py) {
		t.Skip("python not installed")
	}
	dir := setup(t, map[string]string{
		"a.py":                  "import sys\nprint('flux capacitor', file=sys.stderr)\nsys.exit(3)\n",
		"b.py":                  "def f(xs, i):\n    return xs[i]\nf([1, 2, 3], 7)\n",
		"c.py":                  "print('fine')\n",
		"site/sitecustomize.py": "import sys\nprint('real sitecustomize ran', file=sys.stderr)\n",
	})
	if out, err := exec.Command(py, "-m", "venv", "--without-pip", filepath.Join(dir, ".venv")).CombinedOutput(); err != nil {
		t.Fatalf("making a venv: %v\n%s", err, out)
	}
	out, _, _ := runIn(t, dir, "a.py")
	if strings.Contains(out, "sitecustomize") || !strings.Contains(out, "won't guess") {
		t.Errorf("unknown error:\n%s", out)
	}
	out, _, _ = runIn(t, dir, "b.py")
	if !strings.Contains(out, "xs was [1, 2, 3]") || !strings.Contains(out, "i was 7") {
		t.Errorf("crash without local values:\n%s", out)
	}
	t.Setenv("PYTHONPATH", filepath.Join(dir, "site"))
	out, _, _ = runIn(t, dir, "c.py")
	if n := strings.Count(out, "real sitecustomize ran"); n != 1 || !strings.Contains(out, "fine") {
		t.Errorf("the real sitecustomize ran %d times, want 1:\n%s", n, out)
	}
}

// On macOS the temp folder /var/... is a link to /private/var/..., and programs report the
// real path. The user's file must still be found through the link.
func TestSymlinkedFolder(t *testing.T) {
	if !has("node") {
		t.Skip("node not installed")
	}
	real := setup(t, map[string]string{"a.js": "const user = {};\nfunction show(u) {\n  return u.profile.name;\n}\nshow(user);\n"})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("can't create symlinks here:", err)
	}
	out, _, _ := runIn(t, link, "a.js")
	if !strings.Contains(out, "u.profile is undefined") || !strings.Contains(out, ">    3 |") {
		t.Errorf("no code snippet through the link:\n%s", out)
	}
}

func TestMacLinkerError(t *testing.T) {
	mac := func(sym string) *Result {
		return &Result{exit: 1, building: true, out: "Undefined symbols for architecture arm64:\n  \"_" + sym +
			"\", referenced from:\n      _main in m-1a2b3c.o\nld: symbol(s) not found for architecture arm64\n" +
			"clang: error: linker command failed with exit code 1 (use -v to see invocation)\n"}
	}
	dir := setup(t, map[string]string{"m.c": "int add(int,int);\nint main(){return add(1,-1);}\n", "add.c": "int add(int a, int b) {\n return a+b;\n}\n"})
	tg := &Target{Lang: "c", Cmd: []string{"cc"}, Src: []string{filepath.Join(dir, "m.c")}}
	d := diagnose(tg, mac("add"))
	if !strings.HasPrefix(d.Cause, "add() is declared") || len(d.Fixes) != 1 || !strings.Contains(d.Checks[0], "add.c") {
		t.Errorf("other file: %+v", d)
	}
	d = diagnose(tg, mac("sqrt"))
	if !strings.HasPrefix(d.Cause, "sqrt() is declared") || len(d.Fixes) != 1 || d.Fixes[0].Desc != "build with -lm" {
		t.Errorf("missing flag: %+v", d)
	}
}

func TestGoWindowsStackBug(t *testing.T) {
	r := &Result{exit: 2, out: "Exception 0xc0000005 0x0 0x0 0x7ff6a1b2c3d4\nPC=0x7ff6a1b2c3d4\n\n" +
		"fatal error: exception dispatched below goroutine stack bottom\n"}
	d := diagnose(&Target{Lang: "go", Cmd: []string{"go", "run", "."}}, r)
	if !strings.Contains(d.Cause, "nil pointer") || !strings.Contains(strings.Join(d.Advice, "\n"), "https://github.com/golang/go/issues/81238") {
		t.Errorf("%+v", d)
	}
}

// Uses a port this test has just found free, so a real server on this machine can't answer.
func TestServiceNotRunning(t *testing.T) {
	py := python()
	if !has(py) {
		t.Skip("python not installed")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	dir := setup(t, map[string]string{"a.py": "import socket\ntry:\n    socket.create_connection(('127.0.0.1', " + p + "))\nexcept OSError as e:\n    raise SystemExit('connect to 127.0.0.1:" + p + " failed: Connection refused')\n"})
	out, code, _ := runIn(t, dir, "a.py")
	if code == 0 || !strings.Contains(out, "couldn't connect to 127.0.0.1:"+p) || !strings.Contains(out, "no server is running") {
		t.Errorf("exit %d\n%s", code, out)
	}
	// The name comes from the port number alone, whether or not something is running there.
	d := diagnose(&Target{Lang: "python"}, &Result{exit: 1, out: "connect to localhost:27017 failed: Connection refused\n"})
	if !strings.Contains(d.Cause, "localhost:27017 (MongoDB's usual port)") {
		t.Errorf("%+v", d)
	}
}

// Another copy of the same program holds the port.
func TestAnotherCopy(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	dir := setup(t, map[string]string{"go.mod": "module x\n\ngo 1.22\n",
		"srv/main.go": "package main\n\nimport (\n\t\"log\"\n\t\"net/http\"\n\t\"os\"\n)\n\nfunc main() {\n\tlog.Fatal(http.ListenAndServe(\"127.0.0.1:\"+os.Args[1], nil))\n}\n"})
	exe := filepath.Join(t.TempDir(), "srv")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	b := exec.Command("go", "build", "-o", exe, "./srv")
	b.Dir = dir
	if out, err := b.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	first := exec.Command(exe, p)
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { first.Process.Kill(); first.Wait() })
	for i := 0; i < 100 && !listening("127.0.0.1:"+p); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	out, code, _ := runIn(t, dir, "go", "run", "./srv", p)
	if code == 0 || !strings.Contains(out, "another copy of this app is already running (PID "+strconv.Itoa(first.Process.Pid)+")") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestProgNames(t *testing.T) {
	mod := setup(t, map[string]string{"go.mod": "module example.com/thing/v2\n\ngo 1.22\n"})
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
		if (c.want == "") != (got == nil) || (c.want != "" && !contains(got, c.want)) {
			t.Errorf("%v: got %q, want %q", c.cmd, got, c.want)
		}
	}
	if !sameProg("server.exe", []string{"server"}) || !sameProg("unbotch-test", []string{"unbotch-test-server-app"}) || sameProg("node", []string{"server"}) {
		t.Error("sameProg")
	}
}

// A program that keeps running with a setting missing: one hint, only if .env has a value.
func TestEnvHintWhileRunning(t *testing.T) {
	if !has(python()) {
		t.Skip("python not installed")
	}
	app := "import sys, time\nfor i in range(2):\n    print('GOOGLE_CLIENT_ID is unset and DEV_LOGIN is off, so nobody can sign in', file=sys.stderr, flush=True)\n    time.sleep(1.5)\nprint('still serving')\n"
	dir := setup(t, map[string]string{"app.py": app, ".env": "GOOGLE_CLIENT_ID=s3cret-value\nDEV_LOGIN=\n"})
	out, code, _ := runIn(t, dir, "app.py")
	if code != 0 || strings.Count(out, "hint: ") != 1 || !strings.Contains(out, "hint: .env has GOOGLE_CLIENT_ID, but the app didn't load that file") ||
		strings.Contains(out, "s3cret-value") || strings.Contains(out, "DEV_LOGIN,") || !strings.Contains(out, "still serving") {
		t.Errorf("with .env: exit %d\n%s", code, out)
	}
	dir = setup(t, map[string]string{"app.py": app, ".env": "OTHER=1\n"})
	if out, _, _ := runIn(t, dir, "app.py"); strings.Contains(out, "hint") {
		t.Errorf("optional setting: should stay silent\n%s", out)
	}
}
