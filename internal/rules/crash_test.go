package rules

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// decoys are programs that print a problem they cope with, then stop for another reason. They
// run for real. blame is what must not be given as the cause, and is what the first problem's
// rule says; want, when set, must be in the cause.
var decoys = []struct{ name, lang, code, blame, want string }{
	{"redis cache", "node", `console.error("warn: cache connect ECONNREFUSED 127.0.0.1:6379, continuing without cache"); const cfg = undefined; cfg.items.map(x => x)`, "couldn't connect", "asked it for .items"},
	{"port moved", "node", `console.error("port 3000 is in use, using 3001 instead"); throw new Error("invoice total mismatch: expected 10 got 12")`, "port 3000", "invoice total"},
	{"optional setting", "node", `const k = process.env.SENTRY_DSN; console.error("SENTRY_DSN not set, error reporting disabled"); throw new Error("unexpected token in migrations/003.sql")`, "SENTRY_DSN", "migrations/003.sql"},
	{"setting, plain words", "node", `const k = process.env.STRIPE_KEY; console.error("STRIPE_KEY is not set"); null.pay()`, "STRIPE_KEY", "asked it for .pay"},
	{"missing file", "node", `try { require("fs").readFileSync("conf.json") } catch (e) { console.error(String(e)) } undefinedThing()`, "conf.json", "undefinedThing"},
	{"handled stack", "node", `try { null.x } catch (e) { console.error(e) } throw new Error("quota used up")`, "asked it for", "quota used up"},
	{"permission", "node", `console.error("EACCES: permission denied, open '/var/log/app.log'; logging to the console"); throw new RangeError("page must be 1 or more")`, "refused access", "page must be"},
	{"db login of a test user", "node", `console.error('password authentication failed for user "bob" (login form test)'); throw new Error("no template for /login")`, "refused the user", "no template"},
	{"certificate", "node", `console.error("self-signed certificate on staging, skipped"); [].reduce((a, b) => a)`, "certificate", ""},
	{"dns", "node", `console.error("getaddrinfo ENOTFOUND stats.unbotch-decoy.invalid"); JSON.parse("{oops")`, "address of", ""},
	{"module fallback", "node", `try { require("bufferutil") } catch (e) { console.error(e.message.split("\n")[0]) } throw new Error("bad frame")`, "bufferutil", "bad frame"},
	{"rejected promise", "node", `console.error("connect ECONNREFUSED 127.0.0.1:9092"); Promise.reject(new Error("order 7 has no lines"))`, "couldn't connect", "order 7"},
	{"table", "node", `console.error("no such table: sessions"); throw new TypeError("rate.toFixed is not a function")`, "sessions", "toFixed"},
	{"disk full, handled", "node", `console.error("Error: ENOSPC: no space left on device, write"); throw new Error("invoice total mismatch")`, "disk is full", "invoice total"},
	{"exit by itself, disk", "node", `console.error("ENOSPC: no space left on device, write, continuing without cache"); console.error("Error: bad flag --colour"); process.exit(2)`, "disk is full", "bad flag"},
	{"exit by itself, port", "node", `console.error("port 3000 is in use, using 3001 instead"); console.error("Error: licence file is out of date"); process.exit(1)`, "port 3000", "licence file"},
	{"exit by itself, cache", "node", `console.error("connect ECONNREFUSED 127.0.0.1:6379, falling back to memory"); console.error("Error: bad flag --colour"); process.exit(2)`, "couldn't connect", "bad flag"},
	{"exit by itself, warning", "node", `const k = process.env.SMTP_HOST; console.error("[warn] SMTP_HOST is missing"); console.error("Error: 3 checks failed"); process.exit(1)`, "SMTP_HOST", "3 checks failed"},
	{"exit by itself, silent", "node", `console.error("port 3000 is in use, using 3001 instead"); process.exit(3)`, "port 3000", "I don't recognise"},

	{"py redis", "python", "import sys\nprint('connect to 127.0.0.1:6379: Connection refused, no cache', file=sys.stderr)\nx = {}['total']\n", "couldn't connect", "total"},
	{"py setting", "python", "import os, sys\nk = os.environ.get('SENTRY_DSN')\nprint('SENTRY_DSN not set', file=sys.stderr)\n1/0\n", "SENTRY_DSN", "divided by zero"},
	{"py optional module", "python", "import sys\ntry:\n    import orjsonx\nexcept ImportError as e:\n    print('ModuleNotFoundError:', e, file=sys.stderr)\nint('abc')\n", "orjsonx", "invalid literal"},
	{"py handled traceback", "python", "import traceback\ntry:\n    open('nope.toml')\nexcept OSError:\n    traceback.print_exc()\n[][3]\n", "nope.toml", "past the end"},
	{"py port", "python", "import sys\nprint('port 8000 is in use, trying 8001', file=sys.stderr)\nraise ValueError('rate must be positive')\n", "port 8000", "rate must be"},
	{"py disk words", "python", "import sys\nprint('no space left in the queue, dropping one', file=sys.stderr)\nassert 1 == 2, 'ledger out of balance'\n", "disk is full", "ledger"},
	{"py access words", "python", "import sys\nprint('permission denied for user 42 on project 7', file=sys.stderr)\n'a' + 1\n", "refused access", "concatenate"},
	{"py exit by itself", "python", "import sys\nprint('connect to 127.0.0.1:6379: Connection refused, continuing without cache', file=sys.stderr)\nsys.exit('error: no input files')\n", "couldn't connect", "I don't recognise"},
	{"py table", "python", "import sys\nprint('no such table: cache_entries', file=sys.stderr)\nNone.close()\n", "cache_entries", "None where"},
}

func TestHandledProblemIsNotTheCause(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	for _, c := range decoys {
		t.Run(c.name, func(t *testing.T) {
			bin, file := "node", "decoy.js"
			if c.lang == "python" {
				bin, file = checks.Python(), "decoy.py"
			}
			if !checks.Has(bin) {
				t.Skip(bin + " not installed")
			}
			if err := os.WriteFile(file, []byte(c.code), 0o644); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(file)
			var buf checks.Tail
			cmd := exec.Command(bin, file)
			cmd.Stdout, cmd.Stderr = &buf, &buf
			r := Finish(cmd, cmd.Run(), &buf, false)
			if r.Ok() {
				t.Fatal("the program should fail")
			}
			d := Diagnose(&Target{Lang: c.lang, Cmd: []string{bin, file}}, r)
			if strings.Contains(d.Cause, c.blame) || !strings.Contains(d.Cause, c.want) {
				t.Errorf("cause: %s\nwant %q, never %q. Output:\n%s", d.Cause, c.want, c.blame, r.Out)
			}
			if len(d.Fixes) > 0 {
				t.Errorf("a fix for a problem that didn't stop it: %q", d.Fixes[0].Desc)
			}
		})
	}
}

// The other languages, from their own output.
func TestHandledProblemOtherLanguages(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	for _, c := range []struct{ name, lang, out, blame string }{
		{"go", "go", "2026/12/29 cache: dial tcp 127.0.0.1:6379: connect: connection refused\npanic: runtime error: index out of range [5] with length 3\n\ngoroutine 1 [running]:\nmain.main()\n\t/app/main.go:9 +0x1d\nexit status 2\n", "couldn't connect"},
		{"java", "java", "WARN cache: java.net.ConnectException: Connection refused to localhost:6379\nException in thread \"main\" java.lang.ArithmeticException: / by zero\n\tat Main.main(Main.java:5)\n", "couldn't connect"},
		{"rust", "rust", "cache: Connection refused (os error 111) 127.0.0.1:6379\n\nthread 'main' panicked at src/main.rs:4:5:\nindex out of bounds: the len is 3 but the index is 5\n", "couldn't connect"},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Diagnose(&Target{Lang: c.lang, Cmd: []string{c.lang}}, &Result{Exit: 1, Out: c.out})
			if strings.Contains(d.Cause, c.blame) {
				t.Errorf("cause: %s", d.Cause)
			}
			if d.Earlier == "" {
				t.Error("the earlier problem isn't told")
			}
		})
	}
}

// The real cause is still found when it is in the crash, or when the program ends itself on it.
func TestRealCauseStillFound(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"a.js": "process.env.DB_ADDR_X\n"}))
	for _, c := range []struct {
		name, out, want string
		likely          bool
	}{
		{"in the crash", "node:events:497\n      throw er; // Unhandled 'error' event\n      ^\n\nError: connect ECONNREFUSED 127.0.0.1:19\n    at x (node:net:1:1)\n\nNode.js v22.1.0\n", "couldn't connect to 127.0.0.1:19", false},
		{"npm adds lines after it", "/app/a.js:1\nx\n^\n\nError: connect ECONNREFUSED 127.0.0.1:19\n\nNode.js v22.1.0\nnpm error Lifecycle script `start` failed\nnpm error code 1\n", "couldn't connect to 127.0.0.1:19", false},
		{"nodemon adds a line after it", "node:internal/process/promises:394\n      triggerUncaughtException(err, true);\n      ^\n\nAggregateError [ECONNREFUSED]: \n    at x (node:net:1:1) {\n  [errors]: [\n    Error: connect ECONNREFUSED ::1:19\n    Error: connect ECONNREFUSED 127.0.0.1:19\n  ]\n}\n\nNode.js v24.0.0\n[nodemon] app crashed - waiting for file changes before starting...\n", "couldn't connect to ::1:19", false},
		{"it ends itself on it", "starting\nDB_ADDR_X is not set\n", "DB_ADDR_X isn't set", false},
		{"another error after it", "DB_ADDR_X is not set\nError: startup failed\n", "DB_ADDR_X isn't set", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := Diagnose(&Target{Lang: "node", Cmd: []string{"node", "a.js"}}, &Result{Exit: 1, Out: c.out})
			if !strings.Contains(d.Cause, c.want) || d.Likely != c.likely {
				t.Errorf("cause: %s, likely: %v", d.Cause, d.Likely)
			}
		})
	}
}
