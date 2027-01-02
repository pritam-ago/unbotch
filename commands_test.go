package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// The commands that need no project: each must be in the help, and run from any folder.

func TestHelpListsCommands(t *testing.T) {
	out, code, _ := testkit.RunIn(t, t.TempDir(), "--help")
	for _, c := range []string{"unbotch doctor", "unbotch explain", "--learn", "--json", "unbotch setup"} {
		if code != 0 || !strings.Contains(out, c) {
			t.Errorf("--help (exit %d) doesn't list %q:\n%s", code, c, out)
		}
	}
}

func TestDoctorCommand(t *testing.T) {
	dir := t.TempDir()
	out, code, _ := testkit.RunIn(t, dir, "doctor")
	if code != 0 && code != 1 || !strings.Contains(out, "unbotch doctor") || !strings.Contains(out, "Ports") {
		t.Fatalf("doctor exited %d:\n%s", code, out)
	}
	out, code, _ = testkit.RunIn(t, dir, "doctor", "--json")
	var r struct {
		Items    []map[string]any `json:"items"`
		Problems int              `json:"problems"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil || len(r.Items) == 0 {
		t.Fatalf("doctor --json (exit %d) isn't JSON: %v\n%s", code, err, out)
	}
	if (r.Problems > 0) != (code == 1) {
		t.Errorf("doctor --json exited %d with %d problems", code, r.Problems)
	}
	if _, code, _ = testkit.RunIn(t, dir, "doctor", "--nope"); code != 2 {
		t.Errorf("an unknown doctor option exited %d, not 2", code)
	}
}

func TestExplainCommand(t *testing.T) {
	dir := t.TempDir()
	const npmErr = "npm ERR! Missing script: \"start\"\nnpm ERR!\nnpm ERR! To see a list of scripts, run:\nnpm ERR!   npm run\n"
	out, code, _ := testkit.RunIn(t, dir, "explain", npmErr)
	if code != 0 || !strings.Contains(out, "What it means:") || !strings.Contains(out, "errors/npm-err-missing-script-start/") {
		t.Errorf("explain with the text as an argument exited %d:\n%s", code, out)
	}
	log := filepath.Join(dir, "build.log")
	os.WriteFile(log, []byte("> app@1.0.0 dev\n> vite\n\nerror when starting dev server:\nError: Port 5173 is already in use\n"), 0o644)
	if out, code, _ = testkit.RunIn(t, dir, "explain", log); code != 0 || !strings.Contains(out, "5173") {
		t.Errorf("explain build.log exited %d:\n%s", code, out)
	}
	c := exec.Command(testkit.Bin(), "explain")
	c.Dir, c.Stdin = dir, strings.NewReader("Error: listen EADDRINUSE: address already in use :::3000\n")
	b, _ := c.CombinedOutput()
	if c.ProcessState.ExitCode() != 0 || !strings.Contains(string(b), "errors/eaddrinuse-address-already-in-use/") {
		t.Errorf("piped into explain, it exited %d:\n%s", c.ProcessState.ExitCode(), b)
	}
	if out, code, _ = testkit.RunIn(t, dir, "explain", "the flux capacitor is out of sync"); code != 1 || !strings.Contains(out, "I don't recognise") {
		t.Errorf("an unknown error exited %d:\n%s", code, out)
	}
	c = exec.Command(testkit.Bin(), "explain")
	c.Dir, c.Stdin = dir, strings.NewReader("  \n")
	c.Run()
	if c.ProcessState.ExitCode() != 2 {
		t.Errorf("no text exited %d, not 2", c.ProcessState.ExitCode())
	}
}

// Beginner mode adds a line for each new word, and leaves the output alone without it.
func TestLearnMode(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{"app.py": "import unbotch_no_such_module\n"})
	const busy = "Error: listen EADDRINUSE: address already in use 127.0.0.1:3000"
	if out, _, _ := testkit.RunIn(t, dir, "explain", busy); strings.Contains(out, "New to these words?") {
		t.Errorf("notes without --learn:\n%s", out)
	}
	if out, _, _ := testkit.RunIn(t, dir, "--learn", "explain", busy); !strings.Contains(out, "New to these words?") || !strings.Contains(out, "port ") {
		t.Errorf("--learn explain has no note on ports:\n%s", out)
	}
	if out, _, _ := testkit.RunIn(t, dir, "explain", "--learn", busy); !strings.Contains(out, "New to these words?") {
		t.Errorf("explain --learn has no notes:\n%s", out)
	}
	c := exec.Command(testkit.Bin(), "-n", "app.py")
	c.Dir, c.Env = dir, append(os.Environ(), "UNBOTCH_LEARN=1")
	b, _ := c.CombinedOutput()
	if !strings.Contains(string(b), "Why it failed:") || !strings.Contains(string(b), "venv") {
		t.Errorf("UNBOTCH_LEARN=1 on a real run explains no venv:\n%s", b)
	}
	if out, _, _ := testkit.RunIn(t, dir, "--learn", "doctor"); !strings.Contains(out, "PATH             the list of folders") {
		t.Errorf("doctor --learn has no note on PATH:\n%s", out)
	}
}

// setup is only ever tried with --dry-run here: a test must never install anything.
func TestSetupCommand(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{"go.mod": "module app\n\ngo 1.21\n", "main.go": "package main\n\nfunc main() {}\n"})
	out, code, _ := testkit.RunIn(t, dir, "setup", "--dry-run")
	if code != 0 && code != 1 || !strings.Contains(out, "unbotch setup") || !strings.Contains(out, "Go 1.21+") {
		t.Errorf("setup --dry-run exited %d:\n%s", code, out)
	}
	if strings.Contains(out, "To install") && !strings.Contains(out, "Dry run: nothing was installed") {
		t.Errorf("a dry run that may have installed:\n%s", out)
	}
	if out, code, _ = testkit.RunIn(t, dir, "-n", "setup"); code != 0 && code != 1 || !strings.Contains(out, "Go 1.21+") {
		t.Errorf("-n setup exited %d:\n%s", code, out)
	}
	if _, code, _ = testkit.RunIn(t, dir, "setup", "--dry-run", "--nope"); code != 2 {
		t.Errorf("an unknown setup option exited %d, not 2", code)
	}
	if _, code, _ = testkit.RunIn(t, dir, "setup", "--dry-run", "no-such-folder"); code != 2 {
		t.Errorf("a missing folder exited %d, not 2", code)
	}
}
