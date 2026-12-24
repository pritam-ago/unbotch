package main

// Questions in a real Windows console: unbotch in a pseudo console, answered by typing.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// In a real console, unbotch up asks before running a new RUN.md. It used to say "Not run:
// answer this once in a terminal", because it took the console for the null device.
func TestConsoleTrustQuestion(t *testing.T) {
	for _, c := range []struct {
		name, keys string
		ran        bool
	}{{"yes", "y\r", true}, {"no", "n\r", false}} {
		t.Run(c.name, func(t *testing.T) {
			dir := testkit.Setup(t, map[string]string{
				"RUN.md":       "# x\n\n## app\n- folder: .\n- run: node app.js\n",
				"app.js":       "console.log('app ran')\n",
				"package.json": `{"name":"x"}`,
			})
			con := startConsole(t, dir, []string{"UNBOTCH_CONFIG_DIR=" + t.TempDir()}, "up")
			con.waitFor("Run them? [y/N]")
			con.typeKeys(c.keys)
			code := con.wait()
			s := con.screen()
			if strings.Contains(s, "Not run: answer this once in a terminal") {
				t.Errorf("a real console is a terminal:\n%s", s)
			}
			if ran := strings.Contains(s, "app ran"); ran != c.ran || (code == 0) != c.ran {
				t.Errorf("exit %d, ran %v, want ran %v:\n%s", code, ran, c.ran, s)
			}
		})
	}
}

// vtOff builds a launcher that switches off escape-code processing in its console, as a classic
// console window has it, and then runs its arguments there.
func vtOff(t *testing.T) string {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module vtoff\n\ngo 1.22\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte(`package main

import (
	"os"
	"os/exec"
	"syscall"
)

func main() {
	out, _ := syscall.GetStdHandle(syscall.STD_OUTPUT_HANDLE)
	var mode uint32
	if syscall.GetConsoleMode(out, &mode) != nil {
		println("vtoff: not a console")
		os.Exit(9)
	}
	setMode := syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")
	if r, _, err := setMode.Call(uintptr(out), uintptr(mode&^0x4)); r == 0 {
		println("vtoff:", err.Error())
		os.Exit(9)
	}
	c := exec.Command(os.Args[1], os.Args[2:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.Run()
	os.Exit(c.ProcessState.ExitCode())
}
`), 0o644)
	exe := filepath.Join(dir, "vtoff.exe")
	b := exec.Command("go", "build", "-o", exe, ".")
	b.Dir = dir
	if out, err := b.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return exe
}

// A user's console: none of what turns colour off is set, whatever this test runs under.
var userConsole = []string{"CI", "NO_COLOR", "UNBOTCH_THEME", "TERM"}

// Colours in a real console: the codes must be understood, not shown as "←[31;1m". In a pseudo
// console escape codes work from the start; in a classic console window they don't, until a
// program switches them on.
func TestConsoleColours(t *testing.T) {
	for _, c := range []struct {
		name  string
		start func(dir string, args ...string) *console
	}{
		{"pseudo console", func(dir string, args ...string) *console { return startConsole(t, dir, userConsole, args...) }},
		{"escape codes off, as in a classic window", func(dir string, args ...string) *console {
			return startConsoleExe(t, vtOff(t), dir, userConsole, append([]string{testkit.Bin()}, args...)...)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := testkit.Busy(t)
			con := c.start(t.TempDir(), "-n", "port", strconv.Itoa(p))
			con.wait()
			s := con.waitFor("Why it failed")
			if !con.colours() {
				t.Errorf("no colours in a console:\n%s", s)
			}
			for _, junk := range []string{"[31", "[33", "[0m", "[1m", "\u2190", "\x1b"} {
				if strings.Contains(s, junk) {
					t.Errorf("the console shows %q: it didn't understand a colour code:\n%s", junk, s)
				}
			}
		})
	}
}

// The same console with CI set: no colour codes at all, and none shown as text.
func TestConsoleNoColoursInCI(t *testing.T) {
	p := testkit.Busy(t)
	con := startConsole(t, t.TempDir(), []string{"CI=true", "NO_COLOR", "UNBOTCH_THEME", "TERM"}, "-n", "port", strconv.Itoa(p))
	con.wait()
	s := con.waitFor("Why it failed")
	if con.colours() {
		b, _ := con.out.Snapshot()
		t.Errorf("colour codes with CI set:\n%q", b)
	}
	for _, junk := range []string{"[31", "[33", "[0m", "[1m", "\u2190", "\x1b"} {
		if strings.Contains(s, junk) {
			t.Errorf("the console shows %q:\n%s", junk, s)
		}
	}
}

// trustedNodeApp is a project with one Node part, trusted as if the user had said yes, with
// files added.
func trustedNodeApp(t *testing.T, files map[string]string) (dir string, env []string) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	runmd := "# x\n\n## app\n- folder: .\n- run: node app.js\n"
	all := map[string]string{"RUN.md": runmd, "app.js": "console.log('app ran')\n", "package.json": `{"name":"x"}`}
	for k, v := range files {
		all[k] = v
	}
	dir = testkit.Setup(t, all)
	cfg := t.TempDir()
	t.Setenv("UNBOTCH_CONFIG_DIR", cfg)
	if err := plan.Trust(dir, plan.PlanHash(runmd)); err != nil {
		t.Fatal(err)
	}
	return dir, []string{"UNBOTCH_CONFIG_DIR=" + cfg}
}

func TestConsoleCreateEnv(t *testing.T) {
	for _, c := range []struct{ name, keys string }{{"yes", "y\r"}, {"no", "n\r"}} {
		t.Run(c.name, func(t *testing.T) {
			dir, env := trustedNodeApp(t, map[string]string{".env.example": "A=1\n"})
			con := startConsole(t, dir, env, "up")
			con.waitFor("app: there's no .env, only .env.example. Create .env from it? [y/N]")
			con.typeKeys(c.keys)
			code := con.wait()
			s := con.waitFor("app ran")
			if created := plan.ExistsIn(dir, ".", ".env"); created != (c.keys == "y\r") || code != 0 {
				t.Errorf("exit %d, .env created: %v:\n%s", code, created, s)
			}
		})
	}
}

func TestConsoleFillInEnv(t *testing.T) {
	for _, filled := range []bool{true, false} {
		t.Run(map[bool]string{true: "filled in", false: "left empty"}[filled], func(t *testing.T) {
			dir, env := trustedNodeApp(t, map[string]string{".env.example": "TOKEN=\n", ".env": "TOKEN=\n"})
			con := startConsole(t, dir, env, "up")
			con.waitFor("app: fill in TOKEN in .env, then press Enter")
			if filled {
				os.WriteFile(filepath.Join(dir, ".env"), []byte("TOKEN=typed-by-hand\n"), 0o600)
			}
			con.typeKeys("\r")
			con.wait()
			s := con.waitFor("app ran")
			if still := strings.Contains(s, "still empty in .env: TOKEN"); still == filled {
				t.Errorf("after Enter, .env is read again (filled in: %v):\n%s", filled, s)
			}
			if strings.Contains(s, "typed-by-hand") {
				t.Errorf("a value was shown:\n%s", s)
			}
		})
	}
}

// holdPort starts a node program that listens on a free port, and returns the port.
func holdPort(t *testing.T) int {
	p := testkit.FreePort(t)
	h := exec.Command("node", "-e", "require('net').createServer().listen("+strconv.Itoa(p)+", '127.0.0.1')")
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Process.Kill(); h.Wait() })
	for i := 0; i < 100 && !checks.Listening("127.0.0.1:"+strconv.Itoa(p)); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	return p
}

func TestConsoleStopPortOwner(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	for _, c := range []struct{ name, keys string }{{"yes", "y\r"}, {"no", "n\r"}} {
		t.Run(c.name, func(t *testing.T) {
			p := holdPort(t)
			con := startConsole(t, t.TempDir(), nil, "port", strconv.Itoa(p))
			con.waitFor("stop node.exe (PID", "Apply it and run again? [y/N]")
			con.typeKeys(c.keys)
			code := con.wait()
			s := con.screen()
			time.Sleep(300 * time.Millisecond)
			free := !checks.Listening("127.0.0.1:" + strconv.Itoa(p))
			if free != (c.keys == "y\r") || (code == 0) != free {
				t.Errorf("exit %d, port free: %v:\n%s", code, free, s)
			}
		})
	}
}

func TestConsoleInstall(t *testing.T) {
	if !checks.Has("npm") {
		t.Skip("npm not installed")
	}
	for _, c := range []struct{ name, keys string }{{"yes", "y\r"}, {"no", "n\r"}} {
		t.Run(c.name, func(t *testing.T) {
			dir := testkit.Setup(t, map[string]string{"package.json": `{"scripts":{"start":"node i.js"},"dependencies":{"unbotch-test-dep":"file:./dep"}}`,
				"i.js": "require('unbotch-test-dep'); console.log(['it', 'loaded'].join(' '))\n", "dep/package.json": `{"name":"unbotch-test-dep","version":"1.0.0"}`, "dep/index.js": ""})
			con := startConsole(t, dir, nil, "npm", "start")
			con.waitFor("Apply it and run again? [y/N]")
			con.typeKeys(c.keys)
			code := con.wait()
			s := con.screen()
			installed := plan.ExistsIn(dir, "node_modules", "unbotch-test-dep")
			if installed != (c.keys == "y\r") || strings.Contains(s, "it loaded") != installed || (code == 0) != installed {
				t.Errorf("exit %d, installed: %v:\n%s", code, installed, s)
			}
		})
	}
}

// While it runs, the program says it couldn't connect to a port that answers by now. After
// Ctrl+C, unbotch offers to run it again.
func TestConsoleLiveFixAfterCtrlC(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	for _, c := range []struct{ name, keys string }{{"yes", "y\r"}, {"no", "n\r"}} {
		t.Run(c.name, func(t *testing.T) {
			p := strconv.Itoa(holdPort(t))
			dir := testkit.Setup(t, map[string]string{"app.js": "const fs = require('fs')\n" +
				"if (fs.existsSync('ran')) { console.log('second run'); process.exit(0) }\n" +
				"fs.writeFileSync('ran', '')\n" +
				"console.error('Error: connect ECONNREFUSED 127.0.0.1:" + p + "')\n" +
				"setInterval(() => {}, 1000)\n"})
			con := startConsole(t, dir, nil, "app.js")
			con.waitFor("Stop the program (Ctrl+C) and I'll ask")
			con.typeKeys("\x03")
			con.waitFor("Apply it and run again? [y/N]")
			con.typeKeys(c.keys)
			code := con.wait()
			s := con.screen()
			again := strings.Contains(s, "second run")
			if again != (c.keys == "y\r") || (code == 0) != again {
				t.Errorf("exit %d, ran again: %v:\n%s", code, again, s)
			}
		})
	}
}
