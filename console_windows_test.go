package main

// Questions in a real Windows console: unbotch in a pseudo console, answered by typing.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// In a real console, unbotch up asks before running a new RUN.md. It used to say "Not run:
// answer this once in a terminal", because it took the console for the null device.
func TestConsoleTrustQuestion(t *testing.T) {
	for _, c := range []struct {
		name, keys string
		ran        bool
	}{{"yes", "y\r", true}, {"no", "n\r", false}} {
		t.Run(c.name, func(t *testing.T) {
			dir := setup(t, map[string]string{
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

// Colours in a real console: the codes must be understood, not shown as "←[31;1m". In a pseudo
// console escape codes work from the start; in a classic console window they don't, until a
// program switches them on.
func TestConsoleColours(t *testing.T) {
	for _, c := range []struct {
		name  string
		start func(dir string, args ...string) *console
	}{
		{"pseudo console", func(dir string, args ...string) *console { return startConsole(t, dir, nil, args...) }},
		{"escape codes off, as in a classic window", func(dir string, args ...string) *console {
			return startConsoleExe(t, vtOff(t), dir, nil, append([]string{bin}, args...)...)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := busy(t)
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
