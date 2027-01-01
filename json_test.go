package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/run"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// runJSON runs unbotch --json in dir. Standard output must be one JSON object and nothing else,
// and standard error empty.
func runJSON(t *testing.T, dir string, args ...string) (run.JSONRun, string, int) {
	t.Helper()
	c := exec.Command(testkit.Bin(), append([]string{"--json"}, args...)...)
	var out, errs bytes.Buffer
	c.Dir, c.Stdout, c.Stderr = dir, &out, &errs
	c.Env = append(os.Environ(), "HOME="+t.TempDir())
	c.Run()
	var r run.JSONRun
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || errs.Len() > 0 {
		t.Fatalf("%v: not one JSON object alone (%v)\nstdout: %s\nstderr: %s", args, err, out.String(), errs.String())
	}
	return r, out.String(), c.ProcessState.ExitCode()
}

func TestJSONRun(t *testing.T) {
	free := testkit.FreePort(t)
	busy := testkit.Busy(t)
	dir := testkit.Setup(t, map[string]string{
		".env":        "API_KEY=hunter2hunter2\nDB_HOST=refused\n",
		"ok.py":       "print('a long log')\n",
		"refused.py":  fmt.Sprintf("import socket\nprint('noise')\nsocket.create_connection(('127.0.0.1', %d))\n", free),
		"server.py":   fmt.Sprintf("import socket,time\ns=socket.socket()\ns.bind(('127.0.0.1',%d))\ns.listen()\nprint('up')\ntime.sleep(60)\n", free),
		"unknown.py":  "import sys\nprint('key hunter2hunter2 for refused', file=sys.stderr)\nprint('Unexpected token something', file=sys.stderr)\nsys.exit(3)\n",
		"own.py":      "raise ValueError('invoice mismatch')\n",
		"variable.py": "password = 'opensesame99'\nd = {}\nd['x']\n",
	})

	r, raw, code := runJSON(t, dir, "ok.py")
	if r.Result != "passed" || code != 0 || r.Diagnosis != nil || strings.Contains(raw, "a long log") {
		t.Errorf("a program that works: exit %d\n%s", code, raw)
	}

	r, raw, code = runJSON(t, dir, "refused.py")
	if r.Result != "failed" || code != 1 || r.Diagnosis == nil || r.Diagnosis.Confidence != "known" || r.Diagnosis.File != "refused.py" || r.Diagnosis.Line != 3 || r.Output != "" {
		t.Errorf("a refused connection: exit %d\n%s", code, raw)
	}

	r, raw, code = runJSON(t, dir, "server.py")
	if r.Result != "listening" || code != 0 || len(r.Ports) != 1 || r.Ports[0] != free || r.Exit != nil {
		t.Errorf("a server that comes up: exit %d\n%s", code, raw)
	}

	alone := testkit.Setup(t, map[string]string{
		"busy.py": fmt.Sprintf("import os,socket\ns=socket.socket()\ns.bind(('127.0.0.1',int(os.environ.get('PORT', %d))))\n", busy),
	})
	r, raw, _ = runJSON(t, alone, "busy.py")
	if r.Diagnosis == nil || len(r.Diagnosis.Fixes) == 0 {
		t.Fatalf("a busy port has no fix:\n%s", raw)
	}
	for _, f := range r.Diagnosis.Fixes {
		if f.AskFirst == (f.Apply != "") {
			t.Errorf("only a fix that needs no question has a command to apply it: %+v", f)
		}
	}
	if f := r.Diagnosis.Fixes[0]; !strings.Contains(f.Apply, "-y") {
		t.Errorf("moving to a free port changes this run only, so -y applies it: %+v", f)
	}

	r, raw, code = runJSON(t, dir, "unknown.py")
	if code != 3 || r.Diagnosis == nil || r.Diagnosis.Confidence != "unknown" || !strings.Contains(r.Output, "Unexpected token something") {
		t.Errorf("an unknown error must say so and show the output: exit %d\n%s", code, raw)
	}
	if strings.Contains(raw, "hunter2") || !strings.Contains(raw, "for refused") {
		t.Errorf("a secret from .env must go, and a plain setting stay:\n%s", raw)
	}

	r, raw, code = runJSON(t, dir, "own.py")
	if code != 1 || r.Diagnosis == nil || r.Diagnosis.Confidence != "unknown" || r.Diagnosis.File != "own.py" || r.Diagnosis.Line != 1 || !strings.Contains(r.Output, "invoice mismatch") || !strings.Contains(raw, "first error line: ValueError: invoice mismatch") {
		t.Errorf("a program's own error, only repeated, is unknown and keeps its line: exit %d\n%s", code, raw)
	}

	if _, raw, _ = runJSON(t, dir, "variable.py"); strings.Contains(raw, "opensesame99") {
		t.Errorf("a variable's value is in the JSON:\n%s", raw)
	}
}

// A program that keeps running is stopped only when it's up or stuck, never when it recovers.
func TestJSONKeepsRunning(t *testing.T) {
	free, other := testkit.FreePorts(t)
	dir := testkit.Setup(t, map[string]string{
		"retry.py":     fmt.Sprintf("import time\nprint('connect ECONNREFUSED 127.0.0.1:%d, trying again', flush=True)\ntime.sleep(3)\nprint('connected', flush=True)\ntime.sleep(4)\n", free),
		"stuck.py":     fmt.Sprintf("import time\nprint('connect ECONNREFUSED 127.0.0.1:%d', flush=True)\ntime.sleep(60)\n", free),
		"quiet.py":     "import time\nprint('thinking', flush=True)\ntime.sleep(60)\n",
		"test_slow.py": fmt.Sprintf("import socket,time,unittest\nclass T(unittest.TestCase):\n    def test_it(self):\n        s=socket.socket()\n        s.bind(('127.0.0.1',%d))\n        s.listen()\n        time.sleep(5)\n        self.assertEqual(1, 2)\n", other),
	})
	for _, c := range []struct {
		args   []string
		result string
		exit   int
	}{
		{[]string{"retry.py"}, "passed", 0},
		{[]string{"stuck.py"}, "failed", 1},
		{[]string{"--timeout", "2s", "quiet.py"}, "stopped", 1},
		{[]string{checks.Python(), "-m", "unittest"}, "failed", 1},
	} {
		r, raw, code := runJSON(t, dir, c.args...)
		if r.Result != c.result || code != c.exit {
			t.Errorf("%v: exit %d, want %s\n%s", c.args, code, c.result, raw)
		}
		if (r.Note != "") != (c.result == "stopped") {
			t.Errorf("%v: only running out of time needs a note\n%s", c.args, raw)
		}
	}
}

func TestJSONSecrets(t *testing.T) {
	long := strings.Repeat("k9", 30)
	dir := testkit.Setup(t, map[string]string{
		".env":   "DB_PASS=hunter3hunter3\nREDIS_URL=redis://:redispw99@h:1\nSESSION_DRIVER=database\nAPI_KEY=" + long + "\n",
		"app.py": "import sys\nprint('login hunter3hunter3 failed at redis://:redispw99@h:1')\nprint('cannot open database file')\nprint('x'*271 + '" + long + "')\nsys.exit(1)\n",
	})
	_, raw, _ := runJSON(t, dir, "app.py")
	for _, secret := range []string{"hunter3", "redispw99", "k9k9"} {
		if strings.Contains(raw, secret) {
			t.Errorf("%s is in the JSON:\n%s", secret, raw)
		}
	}
	if !strings.Contains(raw, "cannot open database file") {
		t.Errorf("an ordinary word went too:\n%s", raw)
	}
}

// nodemon prints the error, then its own "app crashed", and keeps running: the error is the cause.
func TestJSONNodemon(t *testing.T) {
	free := testkit.FreePort(t)
	const crashed = "console.error('[nodemon] app crashed - waiting for file changes before starting...')\nsetInterval(() => {}, 1000)\n"
	dir := testkit.Setup(t, map[string]string{
		"refused.js": fmt.Sprintf("console.error('Error: connect ECONNREFUSED 127.0.0.1:%d')\nconsole.error(\"  code: 'ECONNREFUSED',\")\n", free) + crashed,
		"unknown.js": "console.error('Error: the flux capacitor is out of sync')\n" + crashed,
	})
	r, raw, code := runJSON(t, dir, "refused.js")
	if code != 1 || r.Diagnosis == nil || r.Diagnosis.Confidence != "known" || !strings.Contains(r.Diagnosis.Cause, fmt.Sprint(free)) {
		t.Errorf("the refused connection is the cause: exit %d\n%s", code, raw)
	}
	r, raw, code = runJSON(t, dir, "unknown.js")
	if code != 1 || r.Diagnosis == nil || r.Diagnosis.Confidence != "unknown" || !strings.Contains(r.Output, "flux capacitor") {
		t.Errorf("a crash no rule knows must say so and show the output: exit %d\n%s", code, raw)
	}
}

func TestJSONOtherCommands(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"explain", "--json"}, {"--json", "explain"}} {
		out, code, _ := testkit.RunIn(t, dir, append(args, "Error: listen EADDRINUSE: address already in use :::3000")...)
		var e struct {
			Known     bool
			Diagnosis *run.JSONDiagnosis
			Page      string
		}
		if err := json.Unmarshal([]byte(out), &e); err != nil || code != 0 || !e.Known || e.Diagnosis == nil || e.Page == "" {
			t.Errorf("%v (exit %d): %v\n%s", args, code, err, out)
		}
	}
	if out, code, _ := testkit.RunIn(t, dir, "explain", "--json", "the flux capacitor is out of sync"); code != 1 || !strings.Contains(out, `"known": false`) {
		t.Errorf("explain --json on an unknown error exited %d:\n%s", code, out)
	}
	if out, code, _ := testkit.RunIn(t, dir, "--json", "up"); code != 2 || !strings.Contains(out, "no --json") {
		t.Errorf("--json up exited %d:\n%s", code, out)
	}
}

// -n used to leave out the fix it knew.
func TestDryRunNamesTheFix(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{"app.py": fmt.Sprintf("import os,socket\ns=socket.socket()\ns.bind(('127.0.0.1',int(os.environ.get('PORT', %d))))\n", testkit.Busy(t))})
	out, _, _ := testkit.RunIn(t, dir, "-n", "app.py")
	if !strings.Contains(out, "(not done: -n only diagnoses)") || strings.Contains(out, "Fixing:") {
		t.Errorf("-n must name the fix and leave it:\n%s", out)
	}
}
