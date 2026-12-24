// Package run picks the command, runs it, watches it while it runs, and goes round: run, diagnose, fix, run
// again. unbotch report is here too.
package run

import (
	_ "embed"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

//go:embed hook.py
var pyHook string

// parentPipe is set when unbotch up started this unbotch: it closes when unbotch up ends.
// The variable is cleared from the environment, so the program doesn't inherit it.
var parentPipe = func() *os.File {
	fd := os.Getenv("UNBOTCH_PARENT_FD")
	os.Unsetenv("UNBOTCH_PARENT_FD")
	if fd != "3" || runtime.GOOS == "windows" {
		return nil
	}
	return os.NewFile(3, "unbotch up")
}()

// batchHosts are what's left of a program that ran through a .cmd or .bat file, like npm, once
// the program itself has ended.
var batchHosts = map[string]bool{"cmd": true, "conhost": true}

// endBatchQuestion: after Ctrl+C, a .cmd file's cmd.exe asks "Terminate batch job (Y/N)?" and
// waits for an answer, though the program it ran has already stopped. Once nothing but cmd.exe
// is left, the question is all that's keeping it, so it ends it. (The question's words depend
// on Windows' language; what's left running doesn't.)
func endBatchQuestion(pid int, done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case <-time.After(200 * time.Millisecond):
		}
		if onlyBatchLeft(pid) {
			checks.StopTree(pid)
			term.Say(term.Dim("\n(the program had stopped, so I ended the batch file that was asking about it: nothing to answer)"))
			return
		}
	}
}

// onlyBatchLeft says whether every process left in pid's tree is a cmd.exe or a conhost.
func onlyBatchLeft(pid int) bool {
	tree, names := checks.ProcTreeNames(pid)
	for p := range tree {
		if n := checks.ToolName(names[p]); n != "" && !batchHosts[n] {
			return false
		}
	}
	return len(tree) > 0
}

func runOnce(t *rules.Target) *rules.Result {
	t.SeenPorts = nil // each run starts with none seen
	if t.Runner != nil {
		return t.Runner(t)
	}
	return run(t)
}

func run(t *rules.Target) *rules.Result {
	if len(t.Src) > 0 {
		bin, r := t.Compile(nil)
		if r != nil {
			return r
		}
		return execProgram(t, append([]string{bin}, t.Args...), false)
	}
	// These tools print errors on stdout, so we need a copy of it. Everything else
	// keeps the real terminal for stdout: prompts and progress bars work normally.
	tee := false
	switch checks.ToolName(t.Cmd[0]) {
	case "npm", "npx", "yarn", "pnpm", "bun", "mvn", "mvnw", "gradle", "gradlew", "make":
		tee = true
	}
	return execProgram(t, t.Cmd, tee)
}

func execProgram(t *rules.Target, cmd []string, tee bool) *rules.Result {
	c := exec.Command(cmd[0], cmd[1:]...)
	c.Env = append(os.Environ(), t.Env...)
	var buf checks.Tail
	c.Stdin = os.Stdin
	if term.AskParent {
		c.Stdin = nil // run by unbotch up: stdin carries its answers, not the program's input
	}
	if st, err := os.Stdin.Stat(); err == nil && st.Mode().IsRegular() {
		os.Stdin.Seek(0, io.SeekStart) // `unbotch x < input.txt`: replay input on every run
	}
	c.Stdout = os.Stdout
	if tee {
		c.Stdout = io.MultiWriter(os.Stdout, &buf)
	}
	// With tee, stdout and stderr both write to buf: its lock serialises them.
	c.Stderr = io.MultiWriter(os.Stderr, &buf)
	c.WaitDelay = 2 * time.Second // a leftover grandchild must not hang us
	crash := ""
	if t.Lang == "python" {
		dir := filepath.Join(t.TmpDir(), "py")
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, "sitecustomize.py"), []byte(pyHook), 0o600)
		crash = filepath.Join(t.TmpDir(), "crash.json")
		os.Remove(crash)
		pp := dir
		if old := os.Getenv("PYTHONPATH"); old != "" {
			pp += string(os.PathListSeparator) + old
		}
		c.Env = append(c.Env, "PYTHONPATH="+pp, "UNBOTCH_OUT="+crash, "PYTHONUNBUFFERED=1")
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	if err := c.Start(); err != nil {
		return &rules.Result{Exit: 127, StartErr: err, Out: err.Error()}
	}
	var stopped atomic.Bool
	if parentPipe != nil { // started by unbotch up: when it ends, so does this program
		go func() {
			io.Copy(io.Discard, parentPipe)
			stopped.Store(true)
			checks.StopTree(c.Process.Pid)
		}()
	}
	done := make(chan struct{})
	watched := make(chan struct{})
	var live *checks.Diagnosis
	var restart bool
	go func() {
		live, restart = watch(t, c.Process.Pid, &buf, done, os.Stderr, t.Auto && term.IsTTY(os.Stderr), 15*time.Second)
		close(watched)
	}()
	go func() {
		for {
			select {
			case s := <-sig:
				stopped.Store(true)
				if s != os.Interrupt { // Ctrl+C already reaches the child from the terminal
					checks.StopTree(c.Process.Pid)
				} else if runtime.GOOS == "windows" {
					go endBatchQuestion(c.Process.Pid, done)
				}
			case <-done:
				return
			}
		}
	}()
	err := c.Wait()
	close(done)
	<-watched // nothing from the watcher may appear after the program's end
	r := rules.Finish(c, err, &buf, false)
	r.Interrupted = stopped.Load()
	r.Live, r.Restart = live, restart
	if crash != "" {
		if b, err := os.ReadFile(crash); err == nil {
			var p rules.PyCrash
			if json.Unmarshal(b, &p) == nil {
				r.Py = &p
			}
		}
	}
	return r
}
