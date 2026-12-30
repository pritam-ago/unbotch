package rules

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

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
	Auto      bool            // unbotch picked the command itself
	SeenPorts []int           // where the program listened, as the watcher saw
	Yes       bool            // -y: safe fixes found while it runs may stop and restart it
	Tried     map[string]bool // fixes already applied: not worth stopping it again for
	Probe     bool            // --json: stop it once it has shown enough
	Limit     time.Duration   // under Probe, how long it may run: 0 is the usual limit
	AllOut    bool            // keep stdout too, whatever the tool: unbotch report, where go test and pytest print failures there

	Runner func(*Target) *Result // tests replace running the program
	tmp    string
}

type Result struct {
	Exit        int
	Out         string // tail of the output, colours stripped
	State       string // e.g. "signal: segmentation fault"
	building    bool   // failed while compiling
	Interrupted bool
	StartErr    error
	Py          *PyCrash
	Live        *checks.Diagnosis // a problem with a fix, found while it ran
	Restart     bool              // we stopped it to apply live's fix
	Limited     bool              // --json stopped it because it ran too long
	inCode      map[string]bool   // environment variables looked for in the code, and whether they're there
}

type PyCrash struct {
	Type, Msg, File string
	Line            int
	Locals          [][3]string
}

func (r *Result) Ok() bool { return r.Exit == 0 && r.StartErr == nil }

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

func (t *Target) TmpDir() string {
	if t.tmp == "" {
		t.tmp, _ = os.MkdirTemp("", "unbotch")
	}
	return t.tmp
}

func (t *Target) Cleanup() {
	if t.tmp != "" {
		os.RemoveAll(t.tmp)
	}
}

func (t *Target) Compile(extra []string) (string, *Result) {
	bin := filepath.Join(t.TmpDir(), "app")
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
		return "", Finish(c, err, &buf, true)
	}
	return bin, nil
}

func Finish(c *exec.Cmd, err error, buf *checks.Tail, building bool) *Result {
	b, _ := buf.Snapshot()
	r := &Result{Out: strings.ReplaceAll(checks.Ansi.ReplaceAllString(string(b), ""), "\r\n", "\n"), building: building}
	if c.ProcessState != nil {
		r.Exit = c.ProcessState.ExitCode()
		r.State = c.ProcessState.String()
		if r.Exit < 0 { // killed by a signal
			r.Exit = 1
		}
		return r
	}
	if err != nil {
		r.Exit, r.StartErr = 127, err
	}
	return r
}

// Runners like these run any program, so their name proves nothing.
var runners = map[string]bool{"node": true, "nodejs": true, "py": true, "java": true, "javaw": true, "deno": true,
	"bun": true, "ruby": true, "php": true, "dotnet": true, "perl": true, "npm": true, "npx": true, "yarn": true,
	"pnpm": true, "tsx": true, "nodemon": true, "flask": true, "uvicorn": true, "gunicorn": true, "cargo": true,
	"mix": true, "elixir": true, "iex": true, "dart": true, "flutter": true, "sbt": true, "scala": true, "scala-cli": true, "swift": true, "zig": true, "stack": true, "cabal": true, "runghc": true,
	"lein": true, "clojure": true, "clj": true, "morbo": true, "plackup": true, "lapis": true, "Rscript": true, "rscript": true, "mvn": true, "gradle": true, "make": true}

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
