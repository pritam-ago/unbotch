package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
)

// ---- Python ----

var pipName = map[string]string{"cv2": "opencv-python", "PIL": "Pillow", "yaml": "PyYAML", "sklearn": "scikit-learn",
	"bs4": "beautifulsoup4", "dotenv": "python-dotenv", "serial": "pyserial", "Crypto": "pycryptodome", "jwt": "PyJWT",
	"dateutil": "python-dateutil", "MySQLdb": "mysqlclient", "psycopg2": "psycopg2-binary", "docx": "python-docx",
	"fitz": "PyMuPDF", "skimage": "scikit-image", "telegram": "python-telegram-bot", "OpenSSL": "pyOpenSSL"}

func norm(s string) string {
	return regexp.MustCompile(`[-_.]+`).ReplaceAllString(strings.ToLower(s), "-")
}

func declaredPy(pkg string) string {
	fs, _ := filepath.Glob("requirements*.txt")
	for _, f := range append(fs, "pyproject.toml") {
		for _, l := range checks.ReadLines(f) {
			for _, m := range regexp.MustCompile(`[A-Za-z0-9][\w.\-]*`).FindAllString(strings.SplitN(l, "#", 2)[0], -1) {
				if norm(m) == norm(pkg) {
					return f
				}
				if strings.HasSuffix(f, ".txt") {
					break // only the first word on a requirements line is a name
				}
			}
		}
	}
	return ""
}

func (t *Target) pyExe() string {
	if strings.HasPrefix(checks.ToolName(t.Cmd[0]), "py") && checks.ToolName(t.Cmd[0]) != "pytest" {
		return t.Cmd[0]
	}
	return checks.Python()
}

// pipInstall installs into a virtual environment, creating .venv if there isn't one.
func (t *Target) pipInstall(args ...string) error {
	py := t.pyExe()
	if out, _ := checks.Quiet(10*time.Second, nil, py, "-c", "import sys;print(sys.prefix!=sys.base_prefix)"); !strings.Contains(out, "True") {
		if v := checks.VenvPython(); v != "" {
			py = v
		} else {
			if err := checks.Loud(py, "-m", "venv", ".venv"); err != nil {
				return err
			}
			py = checks.VenvPython()
		}
		if t.pyExe() == t.Cmd[0] {
			t.Cmd[0] = py
		} else { // flask, uvicorn...: run them from the environment
			t.Cmd = append([]string{py, "-m"}, t.Cmd...)
		}
	}
	return checks.Loud(py, append([]string{"-m", "pip", "install", "-q", "--disable-pip-version-check"}, args...)...)
}

func pythonRules(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find(`partially initialized module '([\w.]+)'`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "circular import: " + m[1] + " is being imported while it's still loading"}
		if checks.Exists(m[1] + ".py") {
			d.Check("you have your own %s.py. If you meant the library, your file is hiding it", m[1])
			d.Advise("rename %s.py to something else", m[1])
		}
		return d
	}
	if m := checks.Find(`(?:ModuleNotFoundError|ImportError): No module named '?([\w.]+)'?`, r.Out); m != nil {
		top := strings.Split(m[1], ".")[0]
		d := &checks.Diagnosis{Cause: fmt.Sprintf("Python can't find the module %q", m[1])}
		if f := checks.FindFile(top + ".py"); f != "" {
			d.Check("it's your own file, at %s, but Python isn't looking in that folder", f)
			d.Advise("run from the project's top folder with: python -m package.module")
			return d
		}
		if v := checks.VenvPython(); v != "" && t.pyExe() != v {
			if _, err := checks.Quiet(20*time.Second, nil, v, "-c", "import "+top); err == nil {
				d.Check("it's installed in %s, but you ran a different Python", v)
				d.Fixes = append(d.Fixes, checks.Fix{Desc: "run with the project's virtual environment", Safe: true,
					Keep:  "activate the environment before running",
					Apply: func() error { t.Cmd[0] = v; return nil }})
				return d
			}
		}
		pkg := top
		if p := pipName[top]; p != "" {
			pkg = p
			d.Check("the package for %q is called %s", top, p)
		}
		if f := declaredPy(pkg); strings.HasSuffix(f, ".txt") {
			d.Check("%s is listed in %s but isn't installed", pkg, f)
			d.Fixes = append(d.Fixes, checks.Fix{Desc: "install everything in " + f + " into a virtual environment", Safe: true,
				Apply: func() error { return t.pipInstall("-r", f) }})
		} else {
			// Never auto-install a name that only appears in an error: typos and
			// made-up package names are a real way to get malware.
			d.Check("%s isn't in a requirements file", pkg)
			if n := checks.Closest(top, stdlib); n != "" {
				d.Advise("check the spelling: did you mean %s, which comes with Python?", n)
				return d // don't offer to install a likely typo
			}
			d.Fixes = append(d.Fixes, checks.Fix{Desc: "pip install " + pkg + " into a virtual environment",
				Keep:  "add " + pkg + " to requirements.txt",
				Apply: func() error { return t.pipInstall(pkg) }})
		}
		return d
	}
	if m := checks.Find(`(?m)^\s*((?:Syntax|Indentation|Tab)Error): (.+)$`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "Python can't read this file: " + m[2]}
		if strings.Contains(m[2], "Missing parentheses in call to 'print'") {
			d.Advise("this is Python 2 code. Use print(...)")
		}
		return d
	}
	ms := regexp.MustCompile(`(?m)^(?:[\w.]+\.)?(\w+(?:Error|Exception|Interrupt|Iteration)): ?(.*)$`).FindAllStringSubmatch(r.Out, -1)
	if ms == nil {
		return nil
	}
	m := ms[len(ms)-1]
	kind, msg := m[1], m[2]
	if kind == "FileNotFoundError" || kind == "PermissionError" {
		return nil // the shared file rules do this better
	}
	d := &checks.Diagnosis{Cause: kind + ": " + msg}
	explain := map[string]string{
		"IndexError":         "it asked for a position past the end of a list",
		"KeyError":           "it asked a dict for a key that isn't there",
		"ZeroDivisionError":  "it divided by zero",
		"RecursionError":     "a function keeps calling itself and never stops",
		"UnicodeDecodeError": "the file isn't in the text encoding Python assumed",
		"JSONDecodeError":    "the text isn't valid JSON",
	}
	if e := explain[kind]; e != "" {
		d.Cause = e + " (" + kind + ": " + msg + ")"
	}
	if r.Py != nil {
		d.File, d.Line = r.Py.File, r.Py.Line
		for _, l := range r.Py.Locals {
			d.Check("when it crashed, %s was %s (%s)", l[0], l[2], l[1])
		}
	}
	switch {
	case strings.Contains(msg, "'NoneType'"):
		d.Cause = "something is None where a real value was expected (" + msg + ")"
		d.Advise("find where that value comes from. A function with no return gives None")
	case kind == "UnicodeDecodeError":
		d.Advise(`open it with open(path, encoding="utf-8")`)
	case kind == "UnboundLocalError":
		d.Advise("the name is assigned somewhere in this function, so Python treats it as local. Pass it in, or use global")
	case kind == "KeyError":
		d.Advise("compare the key with the dict's contents, or use .get()")
	}
	return d
}

var stdlib = strings.Fields(`argparse asyncio base64 collections copy csv datetime decimal functools glob hashlib heapq http
 io itertools json logging math multiprocessing os pathlib pickle queue random re shutil socket sqlite3 statistics
 string subprocess sys tempfile threading time tkinter typing unittest urllib uuid zipfile`)

// ---- JavaScript / TypeScript ----

func nodeRules(t *Target, r *Result) *checks.Diagnosis {
	p, _ := checks.ReadPkg()
	if p == nil {
		p = &checks.PkgJSON{}
	}
	if m := checks.Find(`Missing script: "?([\w:.\-]+)"?`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("package.json has no script called %q", m[1])}
		var s []string
		for k := range p.Scripts {
			s = append(s, k)
		}
		if len(s) > 0 {
			d.Check("the scripts it does have: %s", strings.Join(s, ", "))
			if n := checks.Closest(m[1], s); n != "" {
				d.Advise("did you mean %s?", n)
			}
		}
		return d
	}
	install := checks.Fix{Desc: "install the project's dependencies (" + checks.NpmTool() + " install)", Safe: true,
		Apply: func() error { return checks.Loud(checks.NpmTool(), "install") }}
	if m := checks.Find(`(?:sh: \d+: |sh: |^|\n)'?([\w.\-]+)'?(?:: not found|: command not found| is not recognized)`, r.Out); m != nil && !checks.Exists("node_modules") && len(p.Dependencies)+len(p.DevDependencies) > 0 {
		d := &checks.Diagnosis{Cause: m[1] + " isn't available because the project's packages aren't installed"}
		d.Check("there's a package.json but no node_modules folder")
		d.Fixes = []checks.Fix{install}
		return d
	}
	if m := checks.Find(`Cannot find (?:module|package) '([^']+)'`, r.Out); m != nil {
		name := m[1]
		d := &checks.Diagnosis{Cause: fmt.Sprintf("Node can't find the module %q", name)}
		if strings.HasPrefix(name, ".") || filepath.IsAbs(name) || regexp.MustCompile(`^[A-Za-z]:`).MatchString(name) {
			d.Check("that's a path to a file, and nothing is there")
			dir := filepath.Dir(name)
			if f, _ := Where(t, r); !filepath.IsAbs(name) && f != "" {
				dir = filepath.Join(filepath.Dir(f), dir)
			}
			if n := checks.Closest(filepath.Base(name), checks.FileNames(dir)); n != "" {
				d.Check("the closest file in that folder is %s", n)
				d.Advise("fix the path. With import syntax, Node also needs the .js ending")
			}
			return d
		}
		parts := strings.Split(name, "/")
		pkg := parts[0]
		if strings.HasPrefix(name, "@") && len(parts) > 1 {
			pkg += "/" + parts[1]
		}
		if p.Dependencies[pkg] != "" || p.DevDependencies[pkg] != "" {
			d.Check("%s is in package.json but isn't installed", pkg)
			d.Fixes = []checks.Fix{install}
		} else {
			d.Check("%s isn't in package.json", pkg)
			d.Fixes = []checks.Fix{{Desc: checks.NpmTool() + " add " + pkg, Apply: func() error {
				if checks.NpmTool() == "npm" {
					return checks.Loud("npm", "install", pkg)
				}
				return checks.Loud(checks.NpmTool(), "add", pkg)
			}}}
		}
		return d
	}
	switch {
	case strings.Contains(r.Out, "Cannot use import statement outside a module"):
		return &checks.Diagnosis{Cause: "this file uses import, but Node is treating it as an older CommonJS file",
			Advice: []string{`add "type": "module" to package.json, or rename the file to .mjs`}}
	case strings.Contains(r.Out, "require is not defined"):
		return &checks.Diagnosis{Cause: "this file uses require(), but Node is treating it as an ES module",
			Advice: []string{"use import instead, or rename the file to .cjs"}}
	case strings.Contains(r.Out, "heap out of memory"):
		return &checks.Diagnosis{Cause: "Node ran out of memory",
			Advice: []string{"look for an array or cache that only grows. To buy time: NODE_OPTIONS=--max-old-space-size=4096"}}
	}
	if m := checks.Find(`TypeError: Cannot (?:read|set) propert(?:y|ies) (?:of (undefined|null) \((?:reading|setting) '([^']+)'\)|'([^']+)' of (undefined|null))`, r.Out); m != nil {
		val, prop := m[1]+m[4], m[2]+m[3]
		d := &checks.Diagnosis{Cause: fmt.Sprintf("something is %s, and the code asked it for .%s", val, prop)}
		d.File, d.Line = Where(t, r)
		if e := regexp.MustCompile(`([\w$]+(?:\([^()]*\)|\[[^\]]*\]|\.[\w$]+)*)\.` + regexp.QuoteMeta(prop) + `\b`).FindStringSubmatch(SrcLine(d.File, d.Line)); e != nil {
			d.Cause = fmt.Sprintf("%s is %s, and the code asked it for .%s", e[1], val, prop)
		}
		d.Advise("check where it gets its value. A missing await is a common reason")
		return d
	}
	if m := checks.Find(`ReferenceError: (\S+) is not defined`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: m[1] + " was never defined"}
		d.File, d.Line = Where(t, r)
		if n := checks.ClosestIdent(m[1], d.File); d.File != "" && n != "" {
			d.Check("a similar name in this file: %s", n)
		} else {
			d.Advise("import it, or declare it before this line")
		}
		return d
	}
	if m := checks.Find(`TypeError: (.+) is not a function`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: m[1] + " isn't a function, but the code calls it"}
		d.Advise("check the spelling, and whether the import should have { } around the name")
		return d
	}
	if m := checks.Find(`(?m)^(?:Uncaught )?((?:\w*Error)(?: \[\w+\])?): (.+)$`, r.Out); m != nil {
		if strings.Contains(m[2], "ENOENT") || strings.Contains(m[2], "EACCES") {
			return nil
		}
		// No rule knows it: say so, and repeat the program's own words rather than guess.
		return &checks.Diagnosis{Cause: "the program stopped with its own error: " + m[1] + ": " + m[2], Echo: true}
	}
	return nil
}

// ---- Go ----

func goRules(t *Target, r *Result) *checks.Diagnosis {
	tidy := checks.Fix{Desc: "go mod tidy (download what your imports need)", Safe: true, Apply: func() error { return checks.Loud("go", "mod", "tidy") }}
	if strings.Contains(r.Out, "missing go.sum entry") || strings.Contains(r.Out, "updates to go.mod needed") {
		return &checks.Diagnosis{Cause: "go.mod and go.sum are out of step with your code", Fixes: []checks.Fix{tidy}}
	}
	if m := checks.Find(`no required module provides package ([^\s;:]+)`, r.Out); m != nil {
		tidy.Safe, tidy.Desc = false, "go mod tidy (adds "+m[1]+" to go.mod and downloads it)"
		d := &checks.Diagnosis{Cause: "your code imports " + m[1] + ", but go.mod doesn't list it", Fixes: []checks.Fix{tidy}}
		d.Advise("make sure the import path is spelled right before downloading it")
		return d
	}
	if strings.Contains(r.Out, "go.mod file not found") || strings.Contains(r.Out, "cannot find main module") {
		wd, _ := os.Getwd()
		return &checks.Diagnosis{Cause: "this folder isn't a Go module", Checks: []string{"no go.mod here or in any parent folder"},
			Advice: []string{"create one: go mod init " + strings.ToLower(filepath.Base(wd))}}
	}
	if m := checks.Find(`package (\S+) is not in std`, r.Out); m != nil {
		return &checks.Diagnosis{Cause: "there's no package called " + m[1], Advice: []string{"your own packages need the module name in front, as written in go.mod"}}
	}
	if m := regexp.MustCompile(`(?m)^(?:vet: )?((?:[A-Za-z]:)?[^\s:]+\.go):(\d+):\d+: (.+)$`).FindAllStringSubmatch(r.Out, -1); m != nil && !strings.Contains(r.Out, "goroutine ") {
		d := &checks.Diagnosis{Cause: "it doesn't compile: " + m[0][3]}
		if len(m) > 1 {
			d.Cause += fmt.Sprintf(" (first of %d errors)", len(m))
		}
		d.File, d.Line = Where(t, r)
		if u := checks.Find(`undefined: (\w+)`, m[0][3]); u != nil {
			if strings.Contains(SrcLine(d.File, d.Line), u[1]+".") && goStd[u[1]] != "" {
				d.Advise("add this import: %q", goStd[u[1]])
			} else if n := checks.ClosestIdent(u[1], d.File); n != "" {
				d.Check("a similar name in this file: %s", n)
			} else if f, _, _ := checks.Grep(regexp.MustCompile(`^(?:func|type|var|const) ` + u[1] + `\b`)); f != "" {
				d.Check("it's defined in %s", f)
				if len(t.Cmd) > 2 && strings.HasSuffix(t.Cmd[2], ".go") && filepath.Dir(f) == filepath.Dir(t.Cmd[2]) {
					dir := "./" + filepath.ToSlash(filepath.Dir(f))
					d.Fixes = append(d.Fixes, checks.Fix{Desc: "run the whole package instead of one file", Safe: true,
						Keep: "use: go run " + dir, Apply: func() error { t.Cmd[2] = dir; return nil }})
				}
			}
		} else if strings.Contains(m[0][3], "and not used") {
			d.Advise("Go refuses unused imports and variables. Delete it, or assign it to _")
		}
		return d
	}
	if strings.Contains(r.Out, "all goroutines are asleep") {
		d := &checks.Diagnosis{Cause: "deadlock: every goroutine is waiting and none can continue"}
		if m := checks.Find(`goroutine \d+ \[([^\]]+)\]`, r.Out); m != nil {
			d.Check("the first one is stuck on: %s", m[1])
		}
		d.Advise("look for a channel nobody else sends to or reads from, a WaitGroup missing Done, or a lock never released")
		return d
	}
	if m := checks.Find(`fatal error: (concurrent map [\w ]+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: m[1] + ": two goroutines used the same map at once"}
		if len(t.Cmd) > 2 && t.Cmd[1] == "run" {
			args := append([]string{"run", "-race"}, t.Cmd[2:]...)
			start := time.Now()
			out, _ := checks.Quiet(raceLimit, t.Env, "go", args...)
			if i := strings.Index(out, "WARNING: DATA RACE"); i < 0 && time.Since(start) >= raceLimit {
				d.Check("Go's race detector didn't finish within %s, so it can't point at the line: its first build compiles Go's standard library again, which takes a while", raceLimit)
				d.Advise("to see the line, run: go run -race %s", strings.Join(t.Cmd[2:], " "))
			} else if i >= 0 {
				seen := map[string]bool{}
				for _, f := range regexp.MustCompile(`(?m)^\s+(\S+\.go):(\d+)`).FindAllStringSubmatch(out[i:], -1) {
					k := filepath.Base(f[1]) + ":" + f[2]
					if checks.UserFile(f[1]) && !seen[k] && len(seen) < 3 {
						seen[k] = true
						d.Check("Go's race detector points at %s  %s", k, term.Dim(SrcLine(f[1], checks.Atoi(f[2]))))
					}
				}
			} else if strings.Contains(out, "cgo") {
				d.Advise("the race detector needs a C compiler. With gcc installed, run: go run -race .")
			}
		}
		d.Advise("guard the map with a sync.Mutex")
		return d
	}
	if strings.Contains(r.Out, "exception dispatched below goroutine stack bottom") {
		d := &checks.Diagnosis{Cause: "Go crashed while handling an error, which is usually a nil pointer: a variable that was never given a value"}
		d.Advise("a bug in Go on Windows hid the line it happened on: https://github.com/golang/go/issues/81238")
		d.Advise("look for a pointer used right after an ignored error. Running it on Linux or macOS shows the line")
		return d
	}
	if m := checks.Find(`(?m)^panic: (.+)$`, r.Out); m != nil {
		msg := m[1]
		d := &checks.Diagnosis{Cause: "panic: " + msg}
		switch {
		case strings.Contains(msg, "nil pointer dereference"):
			d.Cause = "it used a nil pointer: a variable on this line was never given a value"
			d.Advise("check for an ignored error above it. The value is often nil because err wasn't")
		case strings.Contains(msg, "nil map"):
			d.Cause = "it wrote to a map that was declared but never created"
			d.Advise("create it first with make(map[...]...)")
		case strings.Contains(msg, "index out of range"):
			d.Cause = strings.TrimPrefix(msg, "runtime error: ") + ": it asked for a position past the end"
		}
		// The panic itself is the first user frame after "goroutine N [running]".
		return d
	}
	return nil
}

var goStd = map[string]string{"fmt": "fmt", "os": "os", "strings": "strings", "strconv": "strconv", "errors": "errors",
	"time": "time", "sync": "sync", "log": "log", "http": "net/http", "json": "encoding/json", "io": "io", "bufio": "bufio",
	"context": "context", "math": "math", "rand": "math/rand", "sort": "sort", "filepath": "path/filepath", "net": "net",
	"bytes": "bytes", "regexp": "regexp", "exec": "os/exec", "slices": "slices", "maps": "maps", "atomic": "sync/atomic"}

// ---- Java ----

var javaImport = map[string]string{"List": "java.util.List", "ArrayList": "java.util.ArrayList", "Map": "java.util.Map",
	"HashMap": "java.util.HashMap", "Set": "java.util.Set", "HashSet": "java.util.HashSet", "Scanner": "java.util.Scanner",
	"Arrays": "java.util.Arrays", "Collections": "java.util.Collections", "Random": "java.util.Random",
	"Queue": "java.util.Queue", "LinkedList": "java.util.LinkedList", "PriorityQueue": "java.util.PriorityQueue",
	"Stack": "java.util.Stack", "Deque": "java.util.Deque", "ArrayDeque": "java.util.ArrayDeque", "TreeMap": "java.util.TreeMap",
	"Iterator": "java.util.Iterator", "Optional": "java.util.Optional", "File": "java.io.File", "IOException": "java.io.IOException",
	"BufferedReader": "java.io.BufferedReader", "InputStreamReader": "java.io.InputStreamReader", "FileReader": "java.io.FileReader",
	"Files": "java.nio.file.Files", "Path": "java.nio.file.Path", "Collectors": "java.util.stream.Collectors", "LocalDate": "java.time.LocalDate"}

func javaRules(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find(`class file version (\d+)[\s\S]*?up to (\d+)`, r.Out); m != nil {
		return &checks.Diagnosis{Cause: fmt.Sprintf("this was built for Java %d, but you're running Java %d", checks.Atoi(m[1])-44, checks.Atoi(m[2])-44),
			Advice: []string{fmt.Sprintf("install Java %d or newer, or rebuild it with your version", checks.Atoi(m[1])-44)}}
	}
	if m := checks.Find(`Could not find or load main class (\S+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "Java can't find the class " + m[1]}
		if f := checks.FindFile(m[1][strings.LastIndex(m[1], ".")+1:] + ".java"); f != "" {
			d.Check("its source is at %s, so it probably isn't compiled", f)
			d.Fixes = []checks.Fix{{Desc: "run the source file directly", Safe: true, Keep: "use: java " + f,
				Apply: func() error { t.Cmd = []string{"java", f}; return nil }}}
		}
		return d
	}
	if m := regexp.MustCompile(`(?m)^(?:\[ERROR\] )?((?:[A-Za-z]:)?[^\s:]+\.java):\[?(\d+)[^\n]*?(?:error: |\] )(.+)$`).FindAllStringSubmatch(r.Out, -1); m != nil {
		msg := m[0][3]
		d := &checks.Diagnosis{Cause: "it doesn't compile: " + msg, File: m[0][1], Line: checks.Atoi(m[0][2])}
		if s := checks.Find(`symbol:\s+(\w+) (\w+)`, r.Out); s != nil && msg == "cannot find symbol" {
			d.Cause = fmt.Sprintf("it doesn't compile: Java doesn't know the %s %s", s[1], s[2])
			if imp := javaImport[s[2]]; imp != "" {
				d.Advise("add this at the top: import %s;", imp)
			} else if n := checks.ClosestIdent(s[2], d.File); n != "" {
				d.Check("a similar name in this file: %s", n)
			}
		}
		return d
	}
	ms := regexp.MustCompile(`(?m)^(?:Exception in thread "[^"]*" |Caused by: )?((?:\w+\.)+(\w+(?:Exception|Error)))(?:: (.*))?$`).FindAllStringSubmatch(r.Out, -1)
	if ms == nil {
		return nil
	}
	m := ms[len(ms)-1] // the last "Caused by" is the real one
	kind, msg := m[2], m[3]
	if kind == "FileNotFoundException" || kind == "NoSuchFileException" {
		return nil
	}
	d := &checks.Diagnosis{Cause: strings.TrimSuffix(kind+": "+msg, ": ")}
	switch kind {
	case "NullPointerException":
		if b := checks.Find(`because (.+) is null`, msg); b != nil {
			d.Cause = b[1] + " is null, and the code used it"
		}
		d.Advise("check where it should have been given a value")
	case "ArrayIndexOutOfBoundsException", "IndexOutOfBoundsException", "StringIndexOutOfBoundsException":
		d.Cause = "it asked for a position past the end: " + msg
		d.Advise("loops usually need < length, not <= length")
	case "InputMismatchException", "NumberFormatException":
		d.Cause = "it expected a number and got something else (" + msg + ")"
	case "ConcurrentModificationException":
		d.Cause = "a collection was changed while a loop was going through it"
		d.Advise("use removeIf, or an Iterator's own remove()")
	case "StackOverflowError":
		d.Cause = "a method keeps calling itself and never stops"
	case "OutOfMemoryError":
		d.Cause = "Java ran out of memory"
	case "ClassNotFoundException", "NoClassDefFoundError":
		d.Cause = "a class is missing when the program runs: " + msg
		d.Advise("its library isn't on the classpath. Add the dependency, or pass its .jar with -cp")
	}
	return d
}

// ---- C / C++ ----

var cHeader = map[string]string{"printf": "stdio.h", "scanf": "stdio.h", "fopen": "stdio.h", "malloc": "stdlib.h", "free": "stdlib.h",
	"exit": "stdlib.h", "atoi": "stdlib.h", "rand": "stdlib.h", "strlen": "string.h", "strcpy": "string.h", "strcmp": "string.h",
	"memset": "string.h", "memcpy": "string.h", "strcat": "string.h", "sqrt": "math.h", "pow": "math.h", "sleep": "unistd.h",
	"cout": "iostream", "cin": "iostream", "endl": "iostream", "string": "string", "vector": "vector", "map": "map",
	"sort": "algorithm", "unordered_map": "unordered_map", "set": "set", "queue": "queue", "isdigit": "ctype.h", "time": "time.h"}

var linkFlag = map[string]string{"sqrt": "-lm", "pow": "-lm", "sin": "-lm", "cos": "-lm", "tan": "-lm", "exp": "-lm", "log": "-lm",
	"floor": "-lm", "ceil": "-lm", "fabs": "-lm", "fmod": "-lm", "pthread_create": "-pthread", "pthread_join": "-pthread"}

func cRules(t *Target, r *Result) *checks.Diagnosis {
	// GNU ld: undefined reference to `add'. macOS ld: Undefined symbols for architecture arm64: "_add", referenced from:
	if m := checks.Find("undefined (?:reference to|symbol:?) [`'\"]?_?([\\w:]+)|Undefined symbols for architecture \\w+:\\s+\"_?([\\w:]+)\"", r.Out); m != nil {
		fn := m[1] + m[2]
		d := &checks.Diagnosis{Cause: fn + "() is declared but its code wasn't linked in"}
		if fn == "main" || strings.HasPrefix(fn, "WinMain") {
			d.Cause = "there's no main() function in the files being compiled"
			return d
		}
		if strings.HasPrefix(fn, "std::") && len(t.Src) > 0 && checks.ToolName(t.Cmd[0]) == "gcc" {
			d.Cause = "this is C++, but it's being built as C"
			d.Fixes = []checks.Fix{{Desc: "build with g++", Safe: true, Apply: func() error { t.Cmd[0] = "g++"; return nil }}}
			return d
		}
		if fl := linkFlag[fn]; fl != "" {
			d.Check("it lives in a system library that needs the flag %s", fl)
			if len(t.Src) > 0 {
				d.Fixes = []checks.Fix{{Desc: "build with " + fl, Safe: true, Keep: "add " + fl + " to the end of your compile command",
					Apply: func() error { t.Flags = append(t.Flags, fl); return nil }}}
			} else {
				d.Advise("add %s to the end of the compile command", fl)
			}
			return d
		}
		if len(t.Src) > 0 {
			def := regexp.MustCompile(`^[\w\s*:<>]*\b` + regexp.QuoteMeta(fn) + `\s*\([^;]*$`)
			es, _ := filepath.Glob(filepath.Join(filepath.Dir(t.Src[0]), "*"+filepath.Ext(t.Src[0])))
			for _, f := range es {
				if checks.Contains(t.Src, f) {
					continue
				}
				for _, l := range checks.ReadLines(f) {
					if def.MatchString(l) {
						d.Check("its code is in %s, which isn't being compiled", f)
						d.Fixes = []checks.Fix{{Desc: "compile " + f + " too", Safe: true, Keep: "list it: unbotch " + strings.Join(append(t.Src, f), " "),
							Apply: func() error { t.Src = append(t.Src, f); return nil }}}
						return d
					}
				}
			}
		}
		return d
	}
	if m := checks.Find(`fatal error: '?([^\s:']+)'?(?:: No such file| file not found)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "the compiler can't find the header " + m[1]}
		if f := checks.FindFile(filepath.Base(m[1])); f != "" {
			dir := filepath.Dir(f)
			d.Check("it's in this project at %s", f)
			if len(t.Src) > 0 {
				d.Fixes = []checks.Fix{{Desc: "build with -I" + dir, Safe: true, Keep: "add -I" + dir + " to your compile command",
					Apply: func() error { t.Flags = append(t.Flags, "-I"+dir); return nil }}}
			}
		} else {
			d.Advise("install the library it belongs to. On Ubuntu, look for a package ending in -dev")
		}
		return d
	}
	if m := regexp.MustCompile(`(?m)^((?:[A-Za-z]:)?[^\s:]+):(\d+):\d+: error: (.+)$`).FindAllStringSubmatch(r.Out, -1); m != nil {
		d := &checks.Diagnosis{Cause: "it doesn't compile: " + m[0][3], File: m[0][1], Line: checks.Atoi(m[0][2])}
		if len(m) > 1 {
			d.Cause += fmt.Sprintf(" (first of %d errors)", len(m))
			d.Advise("fix this one first. The others are often caused by it")
		}
		for _, w := range regexp.MustCompile(`['‘]([\w:]+)`).FindAllStringSubmatch(m[0][3], -1) {
			if h := cHeader[strings.TrimPrefix(w[1], "std::")]; h != "" && !strings.Contains(strings.Join(checks.ReadLines(d.File), "\n"), "<"+h+">") {
				d.Advise("add this at the top: #include <%s>", h)
				break
			}
		}
		return d
	}
	return crashed(t, r)
}

var memBug = map[string]string{
	"stack-buffer-overflow": "it read or wrote past the end of a local array", "heap-buffer-overflow": "it read or wrote past the end of malloc'd memory",
	"global-buffer-overflow": "it read or wrote past the end of a global array", "heap-use-after-free": "it used memory after freeing it",
	"attempting double-free": "it freed the same memory twice", "stack-overflow": "a function keeps calling itself and never stops",
	"stack-use-after-return": "it used a local variable after its function returned", "SEGV": "it used a pointer that doesn't point at valid memory"}

// crashed handles native crashes: rebuild with the sanitizers (or use gdb) and
// run once more to get the exact line, which the plain crash doesn't tell us.
func crashed(t *Target, r *Result) *checks.Diagnosis {
	kind := ""
	switch {
	case strings.Contains(r.State, "segmentation fault"), strings.Contains(r.State, "bus error"), r.Exit == 139, r.Exit == 0xC0000005:
		kind = "a bad memory access (segmentation fault)"
	case strings.Contains(r.State, "floating point"), r.Exit == 136, r.Exit == 0xC0000094:
		kind = "a whole-number division by zero"
	case strings.Contains(r.State, "abort"), r.Exit == 134, r.Exit == 0xC0000374:
		kind = "an abort, usually corrupted memory or a failed assert"
	case r.Exit == 0xC00000FD:
		kind = "a stack overflow, usually endless recursion"
	default:
		return nil
	}
	d := &checks.Diagnosis{Cause: "it crashed with " + kind}
	if len(t.Src) == 0 || t.Lang != "c" {
		d.Advise("give me the source and I can find the line: unbotch main.c")
		return d
	}
	term.Say(term.Dim("  crash with no line number, rebuilding with memory checks..."))
	if bin, bad := t.Compile([]string{"-fsanitize=address,undefined", "-fno-omit-frame-pointer"}); bad == nil {
		out, _ := t.replay(bin)
		if m := checks.Find(`(?m)^(\S+?):(\d+):\d+: runtime error: (.+)$`, out); m != nil {
			d.Cause, d.File, d.Line = m[3], m[1], checks.Atoi(m[2])
			d.Check("rebuilt it with the undefined-behaviour checker, which stopped here")
		}
		if m := checks.Find(`ERROR: AddressSanitizer: (attempting double-free|[\w\-]+)`, out); m != nil {
			if e := memBug[m[1]]; e != "" && (d.File == "" || m[1] != "SEGV") {
				d.Cause = e
			}
			for _, f := range regexp.MustCompile(`#\d+ 0x\w+ in \S+ (\S+?):(\d+)`).FindAllStringSubmatch(out, -1) {
				if checks.UserFile(f[1]) {
					d.File, d.Line = f[1], checks.Atoi(f[2])
					break
				}
			}
			d.Check("rebuilt it with AddressSanitizer: %s", m[1])
			if a := checks.Find(`'(\w+)'(?: \(line (\d+)\))? <== Memory access`, out); a != nil {
				d.Check("the variable involved is %s", a[1])
			}
			if a := checks.Find(`(?s)(?:freed by|previously allocated).*?#1 0x\w+ in \S+ (\S+?):(\d+)`, out); a != nil && strings.Contains(m[1], "free") {
				d.Check("it was freed at %s:%s", filepath.Base(a[1]), a[2])
			}
		}
		if d.File != "" {
			return d
		}
	}
	if checks.Has("gdb") { // MinGW on Windows has no sanitizers, but usually ships gdb
		bin, bad := t.Compile([]string{"-O0"})
		if bad == nil {
			out, _ := checks.Quiet(20*time.Second, t.Env, "gdb", append([]string{"-batch", "-ex", "run", "-ex", "bt", "-ex", "info locals", "--args", bin}, t.Args...)...)
			for _, m := range regexp.MustCompile(`(?m)^#\d+ .* at (.+?):(\d+)$`).FindAllStringSubmatch(out, -1) {
				if checks.UserFile(m[1]) {
					d.File, d.Line = m[1], checks.Atoi(m[2])
					d.Check("ran it under gdb to find the line")
					for _, l := range regexp.MustCompile(`(?m)^(\w+) = (.{1,80})$`).FindAllStringSubmatch(out, 6) {
						d.Check("%s was %s", l[1], l[2])
					}
					return d
				}
			}
		}
	}
	d.Advise("I couldn't get the exact line. %s", map[bool]string{true: "Install gdb (it comes with MSYS2) and run this again", false: "It may depend on input or timing"}[runtime.GOOS == "windows" && !checks.Has("gdb")])
	return d
}

func (t *Target) replay(bin string) (string, error) {
	return checks.Quiet(30*time.Second, append([]string{"ASAN_OPTIONS=detect_leaks=0", "UBSAN_OPTIONS=print_stacktrace=0"}, t.Env...), bin, t.Args...)
}

// ---- Rust ----

func rustRules(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find(`panicked at ([^\s:]+):(\d+):\d+:\n(.+)`, r.Out); m != nil {
		return &checks.Diagnosis{Cause: "panic: " + m[3], File: m[1], Line: checks.Atoi(m[2])}
	}
	if m := checks.Find(`(?m)^error(?:\[(E\d+)\])?: (.+)$`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "it doesn't compile: " + m[2]}
		if m[1] != "" {
			d.Advise("for the full explanation: rustc --explain %s", m[1])
		}
		return d
	}
	return nil
}

// raceLimit is how long the race detector's rerun gets. UNBOTCH_RACE_LIMIT changes it, for tests.
var raceLimit = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("UNBOTCH_RACE_LIMIT")); err == nil {
		return d
	}
	return 30 * time.Second
}()
