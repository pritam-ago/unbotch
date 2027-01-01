package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
)

func goRules(t *Target, r *Result) *checks.Diagnosis {
	// go mod tidy rewrites go.mod and go.sum, so it's always asked, even with -y.
	tidy := checks.Fix{Desc: "go mod tidy (rewrites go.mod and go.sum, and downloads what your imports need)", Does: "changes files in this project, and downloads modules", Apply: func() error { return checks.Loud("go", "mod", "tidy") }}
	if strings.Contains(r.Out, "missing go.sum entry") || strings.Contains(r.Out, "updates to go.mod needed") {
		return &checks.Diagnosis{Cause: "go.mod and go.sum are out of step with your code", Fixes: []checks.Fix{tidy}}
	}
	if m := checks.Find(`no required module provides package ([^\s;:]+)`, r.Out); m != nil {
		tidy.Desc = "go mod tidy (adds " + m[1] + " to go.mod and downloads it)"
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
	if m := checks.Pat(`(?m)^(?:vet: )?((?:[A-Za-z]:)?[^\s:]+\.go):(\d+):\d+: (.+)$`).FindAllStringSubmatch(r.Out, -1); m != nil && !strings.Contains(r.Out, "goroutine ") {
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
			} else if f, _, _ := checks.Grep(checks.Pat(`^(?:func|type|var|const) ` + u[1] + `\b`)); f != "" {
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
			// Go's own map check can stop the program before the detector prints anything (about one
			// run in eight), so a rerun that crashed the same way is tried again, in the time left.
			for n := 1; n < raceTries && !strings.Contains(out, "WARNING: DATA RACE") && strings.Contains(out, "fatal error: concurrent map"); n++ {
				left := raceLimit - time.Since(start)
				if left <= 0 {
					break
				}
				out, _ = checks.Quiet(left, t.Env, "go", args...)
			}
			if i := strings.Index(out, "WARNING: DATA RACE"); i < 0 && time.Since(start) >= raceLimit {
				d.Check("Go's race detector didn't finish within %s, so it can't point at the line: its first build compiles Go's standard library again, which takes a while", raceLimit)
				d.Advise("to see the line, run: go run -race %s", strings.Join(t.Cmd[2:], " "))
			} else if i >= 0 {
				seen := map[string]bool{}
				for _, f := range checks.Pat(`(?m)^\s+(\S+\.go):(\d+)`).FindAllStringSubmatch(out[i:], -1) {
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

// raceTries is how many times the race detector's rerun is tried, all within raceLimit.
const raceTries = 5

// raceLimit is how long the race detector's rerun gets. UNBOTCH_RACE_LIMIT changes it, for tests.
var raceLimit = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("UNBOTCH_RACE_LIMIT")); err == nil {
		return d
	}
	return 30 * time.Second
}()

func goMore(t *Target, r *Result) *checks.Diagnosis {
	if strings.Contains(r.Out, "inconsistent vendoring") {
		d := &checks.Diagnosis{Cause: "the vendor folder doesn't match go.mod, so Go won't build from it"}
		if ms := checks.Pat(`(?m)^\s+(\S+@\S+): (is .+)$`).FindAllStringSubmatch(r.Out, -1); ms != nil {
			d.Check("%s %s", ms[0][1], ms[0][2])
			if len(ms) > 1 {
				d.Check("and %d more modules like it", len(ms)-1)
			}
		}
		d.Fixes = []checks.Fix{{Desc: "go mod vendor (rebuilds the vendor folder from go.mod: it replaces what's there, and may download)", Does: "changes files in this project, and may download modules",
			Apply: func() error { return checks.Loud("go", "mod", "vendor") }}}
		d.Advise("if this project isn't meant to use a vendor folder, build without it: go run -mod=mod .")
		return d
	}
	if m := checks.Find(`go\.mod requires go >= ([\d.]+) \(running go ([\d.]+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("this module needs Go %s, and this is Go %s", m[1], m[2])}
		d.Fixes = []checks.Fix{{Desc: "run with GOTOOLCHAIN=auto, so Go downloads Go " + m[1] + " for this project", Does: "downloads a Go version",
			Keep:  "install Go " + m[1] + " or newer from go.dev/dl",
			Apply: func() error { t.setEnv("GOTOOLCHAIN", "auto"); return nil }}}
		return d
	}
	if m := checks.Find(`note: module requires Go ([\d.]+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "this module needs Go " + m[1] + ", which is newer than the Go installed here"}
		d.Advise("install Go %s or newer from go.dev/dl", m[1])
		return d
	}
	if m := checks.Find(`cgo: C compiler "([^"]+)" not found|requires cgo to work`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "a package here needs cgo, and cgo needs a C compiler"}
		if m[1] != "" {
			d.Check("%s isn't on your PATH", m[1])
		}
		d.Advise("install one (Windows: MSYS2's mingw-w64-ucrt-x86_64-gcc; Linux: build-essential; macOS: xcode-select --install) and build with CGO_ENABLED=1")
		d.Advise("or use a pure Go package instead, like modernc.org/sqlite for SQLite")
		return d
	}
	if strings.Contains(r.Out, "terminal prompts disabled") || strings.Contains(r.Out, "If this is a private repository") {
		d := &checks.Diagnosis{Cause: "Go couldn't download a module, and it looks private"}
		if m := checks.Find(`go: ([\w.-]+)/([\w.-]+)/([\w./-]+)@`, r.Out); m != nil {
			d.Cause = "Go couldn't download " + m[1] + "/" + m[2] + "/" + m[3] + ", and it looks private"
			d.Advise("tell Go it's private, so it skips the public proxy: go env -w GOPRIVATE=%s/%s/*", m[1], m[2])
		}
		d.Advise("and let git log in without a prompt: a token in ~/.netrc, or git config --global url.\"git@github.com:\".insteadOf https://github.com/")
		return d
	}
	return nil
}
