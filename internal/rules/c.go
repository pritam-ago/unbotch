package rules

import (
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
)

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
			if how := installLib(m[1], libOS); how != "" {
				d.Advise("it belongs to %s. %s", strings.Fields(findLib(m[1]).names)[0], how)
			} else {
				d.Advise("install the library it belongs to. On Ubuntu, look for a package ending in -dev")
			}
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
						d.CheckValue(l[1], "a variable", l[2])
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
