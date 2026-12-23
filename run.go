package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

//go:embed hook.py
var pyHook string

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
	live        *Diagnosis // a problem with a fix, found while it ran
	restart     bool       // we stopped it to apply live's fix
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
			stopTree(pid)
			say(dim("\n(the program had stopped, so I ended the batch file that was asking about it: nothing to answer)"))
			return
		}
	}
}

// onlyBatchLeft says whether every process left in pid's tree is a cmd.exe or a conhost.
func onlyBatchLeft(pid int) bool {
	tree, names := procTreeNames(pid)
	for p := range tree {
		if n := toolName(names[p]); n != "" && !batchHosts[n] {
			return false
		}
	}
	return len(tree) > 0
}

// tail keeps the last part of the output; errors are nearly always at the end.
// It is read while the program writes to it, so every access holds the lock.
type tail struct {
	mu sync.Mutex
	b  []byte
	n  int64 // bytes written in all, including those dropped
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	t.n += int64(len(p))
	if len(t.b) > 512<<10 {
		t.b = append([]byte(nil), t.b[len(t.b)-256<<10:]...)
	}
	return len(p), nil
}

func (t *tail) size() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.n
}

func (t *tail) snapshot() ([]byte, int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]byte(nil), t.b...), t.n
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

func (t *Target) runOnce() *Result {
	t.seenPorts = nil // each run starts with none seen
	if t.runner != nil {
		return t.runner(t)
	}
	return t.run()
}

func (t *Target) run() *Result {
	if len(t.Src) > 0 {
		bin, r := t.compile(nil)
		if r != nil {
			return r
		}
		return t.exec(append([]string{bin}, t.Args...), false)
	}
	// These tools print errors on stdout, so we need a copy of it. Everything else
	// keeps the real terminal for stdout: prompts and progress bars work normally.
	tee := false
	switch toolName(t.Cmd[0]) {
	case "npm", "npx", "yarn", "pnpm", "bun", "mvn", "mvnw", "gradle", "gradlew", "make":
		tee = true
	}
	return t.exec(t.Cmd, tee)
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
	var buf tail
	c := exec.Command(t.Cmd[0], args...)
	c.Stdout, c.Stderr = &buf, &buf
	err := c.Run()
	if err != nil {
		if len(extra) == 0 {
			b, _ := buf.snapshot()
			os.Stderr.Write(b)
		}
		return "", finish(c, err, &buf, true)
	}
	return bin, nil
}

func (t *Target) exec(cmd []string, tee bool) *Result {
	c := exec.Command(cmd[0], cmd[1:]...)
	c.Env = append(os.Environ(), t.Env...)
	var buf tail
	c.Stdin = os.Stdin
	if askParent {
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
		dir := filepath.Join(t.tmpDir(), "py")
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, "sitecustomize.py"), []byte(pyHook), 0o600)
		crash = filepath.Join(t.tmpDir(), "crash.json")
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
		return &Result{exit: 127, startErr: err, out: err.Error()}
	}
	var stopped atomic.Bool
	if parentPipe != nil { // started by unbotch up: when it ends, so does this program
		go func() {
			io.Copy(io.Discard, parentPipe)
			stopped.Store(true)
			stopTree(c.Process.Pid)
		}()
	}
	done := make(chan struct{})
	watched := make(chan struct{})
	var live *Diagnosis
	var restart bool
	go func() {
		live, restart = t.watch(c.Process.Pid, &buf, done, os.Stderr, t.auto && isTTY(os.Stderr), 15*time.Second)
		close(watched)
	}()
	go func() {
		for {
			select {
			case s := <-sig:
				stopped.Store(true)
				if s != os.Interrupt { // Ctrl+C already reaches the child from the terminal
					stopTree(c.Process.Pid)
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
	r := finish(c, err, &buf, false)
	r.interrupted = stopped.Load()
	r.live, r.restart = live, restart
	if crash != "" {
		if b, err := os.ReadFile(crash); err == nil {
			var p pyCrash
			if json.Unmarshal(b, &p) == nil {
				r.py = &p
			}
		}
	}
	return r
}

func finish(c *exec.Cmd, err error, buf *tail, building bool) *Result {
	b, _ := buf.snapshot()
	r := &Result{out: strings.ReplaceAll(ansi.ReplaceAllString(string(b), ""), "\r\n", "\n"), building: building}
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

// quiet runs a helper command with a time limit and returns all of its output.
func quiet(limit time.Duration, env []string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Env = append(os.Environ(), env...)
	c.WaitDelay = time.Second
	b, err := c.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("stopped after %s", limit)
	}
	return ansi.ReplaceAllString(string(b), ""), err
}

// loud runs a fix command with its output visible.
func loud(name string, args ...string) error {
	say(dim("> " + name + " " + strings.Join(args, " ")))
	c := exec.Command(name, args...)
	c.Stdout, c.Stderr, c.Stdin = os.Stderr, os.Stderr, os.Stdin
	return c.Run()
}
