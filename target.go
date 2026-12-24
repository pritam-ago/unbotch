package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// Target is what we are running, in a form fixes can change.
type Target struct {
	Lang      string
	Cmd       []string
	Env       []string        // extra KEY=VALUE
	Src       []string        // sources we compile ourselves (C, C++, Rust)
	Flags     []string        // extra compiler flags
	Args      []string        // program arguments for compiled targets
	auto      bool            // unbotch picked the command itself
	seenPorts []int           // where the program listened, as the watcher saw
	yes       bool            // -y: safe fixes found while it runs may stop and restart it
	tried     map[string]bool // fixes already applied: not worth stopping it again for

	runner func(*Target) *Result // tests replace running the program
	tmp    string
}

type Result struct {
	exit        int
	out         string // tail of the output, colours stripped
	state       string // e.g. "signal: segmentation fault"
	building    bool   // failed while compiling
	interrupted bool
	startErr    error
	py          *pyCrash
	live        *checks.Diagnosis // a problem with a fix, found while it ran
	restart     bool              // we stopped it to apply live's fix
}

type pyCrash struct {
	Type, Msg, File string
	Line            int
	Locals          [][3]string
}

func (r *Result) ok() bool { return r.exit == 0 && r.startErr == nil }

func (t *Target) String() string {
	s := strings.Join(t.Cmd, " ")
	if len(t.Src) > 0 {
		s = strings.Join(append(append([]string{t.Cmd[0]}, t.Src...), t.Flags...), " ") + "  (compile, then run)"
	}
	var names []string
	for _, e := range t.Env { // names only: values may be secrets
		k, v, _ := strings.Cut(e, "=")
		if k == "PORT" {
			k += "=" + v
		}
		names = append(names, k)
	}
	if len(names) > 0 {
		s = "[" + strings.Join(names, " ") + "] " + s
	}
	return s
}

func (t *Target) tmpDir() string {
	if t.tmp == "" {
		t.tmp, _ = os.MkdirTemp("", "unbotch")
	}
	return t.tmp
}

func (t *Target) cleanup() {
	if t.tmp != "" {
		os.RemoveAll(t.tmp)
	}
}

func (t *Target) compile(extra []string) (string, *Result) {
	bin := filepath.Join(t.tmpDir(), "app")
	if len(extra) > 0 {
		bin += "-check"
	}
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	args := append([]string{"-g", "-o", bin}, extra...)
	args = append(append(args, t.Src...), t.Flags...)
	var buf checks.Tail
	c := exec.Command(t.Cmd[0], args...)
	c.Stdout, c.Stderr = &buf, &buf
	err := c.Run()
	if err != nil {
		if len(extra) == 0 {
			b, _ := buf.Snapshot()
			os.Stderr.Write(b)
		}
		return "", finish(c, err, &buf, true)
	}
	return bin, nil
}

func finish(c *exec.Cmd, err error, buf *checks.Tail, building bool) *Result {
	b, _ := buf.Snapshot()
	r := &Result{out: strings.ReplaceAll(checks.Ansi.ReplaceAllString(string(b), ""), "\r\n", "\n"), building: building}
	if c.ProcessState != nil {
		r.exit = c.ProcessState.ExitCode()
		r.state = c.ProcessState.String()
		if r.exit < 0 { // killed by a signal
			r.exit = 1
		}
		return r
	}
	if err != nil {
		r.exit, r.startErr = 127, err
	}
	return r
}

// Runners like these run any program, so their name proves nothing.
var runners = map[string]bool{"node": true, "nodejs": true, "py": true, "java": true, "javaw": true, "deno": true,
	"bun": true, "ruby": true, "php": true, "dotnet": true, "perl": true, "npm": true, "npx": true, "yarn": true,
	"pnpm": true, "tsx": true, "nodemon": true, "flask": true, "uvicorn": true, "gunicorn": true, "cargo": true,
	"mvn": true, "gradle": true, "make": true}

// progNames gives the names the program's process can have, or nil when that proves nothing.
func (t *Target) progNames() []string {
	if len(t.Cmd) == 0 || len(t.Src) > 0 { // we compile those ourselves, to a file called app
		return nil
	}
	n := checks.ToolName(t.Cmd[0])
	if n == "go" { // go run builds a program named after the package
		if len(t.Cmd) < 3 || t.Cmd[1] != "run" {
			return nil
		}
		pkg := "."
		for _, a := range t.Cmd[2:] {
			if !strings.HasPrefix(a, "-") {
				pkg = a
				break
			}
		}
		if strings.HasSuffix(pkg, ".go") {
			return []string{strings.TrimSuffix(filepath.Base(pkg), ".go")}
		}
		dir, _ := filepath.Abs(pkg)
		names := []string{filepath.Base(dir)}
		// At a module's root it's named after the module path instead: example.com/app/v2 gives app.
		if m := checks.Find(`(?m)^module\s+"?([^\s"]+)`, strings.Join(checks.ReadLines(filepath.Join(dir, "go.mod")), "\n")); m != nil {
			p := strings.Split(m[1], "/")
			last := p[len(p)-1]
			if len(p) > 1 && regexp.MustCompile(`^v\d+$`).MatchString(last) {
				last = p[len(p)-2]
			}
			names = append(names, last)
		}
		return names
	}
	if runners[n] || strings.HasPrefix(n, "python") {
		return nil
	}
	return []string{n}
}
