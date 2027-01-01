package explain

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestMain(m *testing.M) { testkit.Main(m) }

func pageOf(t *testing.T, text string) int {
	t.Helper()
	if p := Page(text); p != nil {
		return p.n
	}
	return 0
}

func TestPageMatching(t *testing.T) {
	for _, c := range []struct {
		text string
		want int
	}{
		{"error when starting dev server:\nError: Port 5174 is already in use", 7}, // another port, same page
		{"Error: connect ECONNREFUSED 127.0.0.1:6379\n    at TCPConnectWrap.afterConnect", 62},
		{"Error: connect ECONNREFUSED 127.0.0.1:5432", 56},
		{"Error: Cannot find module '@rollup/rollup-linux-x64-gnu'. npm has a bug related to optional dependencies", 25}, // not the general Cannot find module
		{"Error: Cannot find module 'express'\nRequire stack:\n- /app/server.js", 8},
		{"Invalid `prisma.todo.findMany()` invocation:\n\nThe table `main.Todo` does not exist in the current database.", 59}, // backticks, not quotes
		{"'NODE_ENV' is not recognized as an internal or external command,\noperable program or batch file.", 98},
		{"npm error Missing script: \"start\"\nnpm error\nnpm error To see a list of scripts, run:\nnpm error   npm run", 12}, // npm 10's wording
		{"everything is fine", 0},
	} {
		if got := pageOf(t, c.text); got != c.want {
			t.Errorf("%q: page %d, want %d", c.text, got, c.want)
		}
	}
}

func TestEveryPageMatchesItsOwnText(t *testing.T) {
	for _, p := range pages {
		if got := pageOf(t, p.text); got != p.n {
			t.Errorf("page %d's own text %q finds page %d", p.n, p.text, got)
		}
	}
}

func TestExplainUnknown(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	r := Explain("the flux capacitor is out of sync")
	var b bytes.Buffer
	Print(&b, r, false)
	if r.Known || !strings.Contains(b.String(), "I don't recognise this error, so I won't guess") {
		t.Errorf("an unknown error was explained:\n%s", b.String())
	}
}

// A crash's own line, repeated, is not an explanation: every language must say it's unknown.
func TestExplainRepeatedCrashIsUnknown(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	for lang, text := range map[string]string{
		"python":          "Traceback (most recent call last):\n  File \"/app/pay.py\", line 3, in <module>\n    pay()\nValueError: invoice mismatch\n",
		"python, library": "torch.cuda.OutOfMemoryError: CUDA out of memory. Tried to allocate 2.00 GiB\n",
		"node":            "Error: invoice mismatch\n    at Object.<anonymous> (/app/pay.js:1:7)\n\nNode.js v22.24.0\n",
		"go":              "panic: invoice mismatch\n\ngoroutine 1 [running]:\nmain.main()\n\t/app/main.go:5 +0x1\nexit status 2\n",
		"java":            "Exception in thread \"main\" java.lang.IllegalStateException: invoice mismatch\n\tat Main.main(Main.java:5)\n",
		"java, no words":  "Exception in thread \"main\" java.lang.IllegalStateException\n\tat Main.main(Main.java:5)\n",
		"rust":            "thread 'main' panicked at src/main.rs:2:5:\ninvoice mismatch\n",
		"ruby":            "pay.rb:3:in `pay': invoice mismatch (Shop::PayError)\n\tfrom pay.rb:5:in `<main>'\n",
		"php":             "PHP Fatal error:  Uncaught App\\PayException: invoice mismatch in /app/pay.php:3\nStack trace:\n#0 {main}\n  thrown in /app/pay.php on line 3\n",
		"dotnet":          "Unhandled exception. System.InvalidOperationException: invoice mismatch\n   at Program.Main() in /app/Program.cs:line 5\n",
	} {
		r := Explain(text)
		if j := ToJSON(r); j.Known || j.Diagnosis != nil {
			t.Errorf("%s: a repeated error is marked known: %+v", lang, j.Diagnosis)
		}
	}
}

// The same kinds of crash, when a rule does say what they mean.
func TestExplainKnownCrashStaysKnown(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	for text, want := range map[string]string{
		"KeyError: 'name'\n": "a key that isn't there",
		"UnboundLocalError: cannot access local variable 'x' where it is not associated with a value\n":           "UnboundLocalError",
		"panic: assignment to entry in nil map\n\ngoroutine 1 [running]:\nmain.main()\n\t/app/main.go:5 +0x1\n":   "never created",
		"Exception in thread \"main\" java.lang.StackOverflowError\n\tat Main.f(Main.java:5)\n":                   "keeps calling itself",
		"TypeError: items.map is not a function\n    at Object.<anonymous> (/app/a.js:1:7)\n\nNode.js v22.24.0\n": "isn't a function, but the code calls it",
	} {
		r := Explain(text)
		if j := ToJSON(r); !j.Known || j.Diagnosis == nil || j.Diagnosis.Confidence != "known" || !strings.Contains(j.Diagnosis.Cause, want) {
			t.Errorf("%q: %+v", text, j.Diagnosis)
		}
	}
}

// Which task failed is worth saying, though its own error is further up.
func TestExplainNamesTheTask(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	r := Explain(" Tasks:    2 successful, 9 total\n  Time:    10.7s \nFailed:    @trycompai/email#test\n\n ERROR  run failed: command  exited (1)\n")
	if !r.Known || !strings.Contains(r.Diagnosis.Cause, "the test task of @trycompai/email failed") {
		t.Errorf("%+v", r.Diagnosis)
	}
}

// A real pip-less Python traceback, as a beginner would paste it.
func TestExplainPythonTraceback(t *testing.T) {
	testkit.InDir(t, t.TempDir())
	r := Explain("Traceback (most recent call last):\r\n  File \"/home/asha/app.py\", line 1, in <module>\r\n    import requests\r\nModuleNotFoundError: No module named 'requests'\r\n")
	var b bytes.Buffer
	Print(&b, r, false)
	if !r.Known || r.Lang != "python" || !strings.Contains(b.String(), `Python can't find the module "requests"`) || !strings.Contains(b.String(), "unbotch app.py") {
		t.Errorf("traceback:\n%s", b.String())
	}
}

func TestCleanKeepsTheEnd(t *testing.T) {
	long := strings.Repeat("noise\n", 100000) + "\x1b[31mError: Cannot find module 'x'\x1b[0m\r\n"
	c := Clean(long)
	if !strings.HasSuffix(c, "Error: Cannot find module 'x'\n") || len(c) > 256<<10 {
		t.Errorf("clean kept %d bytes, ending %q", len(c), c[len(c)-40:])
	}
}

// explain runs nothing from the folder it's in, like a .venv that came with a project.
func TestExplainRunsNothingFromTheProject(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the planted python is a shell script")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, ".venv", "bin")
	os.MkdirAll(bin, 0o755)
	ran := filepath.Join(dir, "ran")
	os.WriteFile(filepath.Join(bin, "python"), []byte("#!/bin/sh\necho x >> '"+ran+"'\necho Python 3.12.0\n"), 0o755)
	os.WriteFile(filepath.Join(dir, "requirements.txt"), []byte("flask\n"), 0o644)
	testkit.InDir(t, dir)
	for _, text := range []string{"ModuleNotFoundError: No module named 'flask'", "ModuleNotFoundError: No module named 'distutils'",
		"error: Microsoft Visual C++ 14.0 or greater is required", "You have 3 unapplied migration(s)", "python: No module named flask"} {
		Explain(text)
		if _, err := os.Stat(ran); err == nil {
			t.Fatalf("%q ran the project's python", text)
		}
	}
}
