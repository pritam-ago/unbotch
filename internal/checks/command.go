package checks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pritam-ago/unbotch/internal/term"
)

// Tail keeps the last part of the output; errors are nearly always at the end.
// It is read while the program writes to it, so every access holds the lock.
type Tail struct {
	mu sync.Mutex
	b  []byte
	n  int64 // bytes written in all, including those dropped
}

func (t *Tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	t.n += int64(len(p))
	if len(t.b) > 512<<10 {
		t.b = append([]byte(nil), t.b[len(t.b)-256<<10:]...)
	}
	return len(p), nil
}

func (t *Tail) Size() int64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.n
}

func (t *Tail) Snapshot() ([]byte, int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]byte(nil), t.b...), t.n
}

var Ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

// Quiet runs a helper command with a time limit and returns all of its output.
func Quiet(limit time.Duration, env []string, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Env = append(os.Environ(), env...)
	c.WaitDelay = time.Second
	b, err := c.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("stopped after %s", limit)
	}
	return Ansi.ReplaceAllString(string(b), ""), err
}

// Loud runs a fix command with its output visible.
func Loud(name string, args ...string) error {
	term.Say(term.Dim("> " + name + " " + strings.Join(args, " ")))
	c := exec.Command(name, args...)
	c.Stdout, c.Stderr, c.Stdin = os.Stderr, os.Stderr, os.Stdin
	return c.Run()
}

// StopTree ends a program we started, with everything it started, so it can run again.
func StopTree(root int) {
	for pid := range ProcTree(root) {
		if p, err := os.FindProcess(pid); err == nil && pid != os.Getpid() {
			p.Kill()
		}
	}
}

// DockerWithin runs docker and gives what it printed on stdout. At the limit it ends docker with
// everything docker started: on Windows a process that is left keeps its folder from being deleted.
// A docker that ends while something it started still holds its output has failed too.
func DockerWithin(parent context.Context, limit time.Duration, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	c := exec.CommandContext(ctx, "docker", args...)
	mark := fmt.Sprintf("UNBOTCH_DOCKER_CALL=%d-%d", os.Getpid(), time.Now().UnixNano())
	c.Env = append(append(os.Environ(), env...), mark)
	if len(args) > 0 && args[0] != "compose" { // only Compose reads the project's folder
		c.Dir = filepath.Dir(c.Path)
	}
	c.Cancel = func() error { StopTree(c.Process.Pid); return nil }
	c.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	err := c.Start()
	if err == nil {
		if p, err := os.FindProcess(c.Process.Pid); err == nil { // on Windows this keeps the PID docker's own after it ended
			defer p.Release()
		}
		err = c.Wait()
	}
	held := errors.Is(err, exec.ErrWaitDelay)
	if held || ctx.Err() != nil {
		for pid := range leftBy(c, mark) {
			if p, err := os.FindProcess(pid); err == nil {
				p.Kill()
			}
		}
	}
	if err != nil {
		said := stderr.String() + "\n" + stdout.String()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			said += fmt.Sprintf("\ndocker %s didn't answer within %s", args[0], limit)
		} else if held {
			said += fmt.Sprintf("\ndocker %s ended, but something it had started did not", args[0])
		}
		return strings.TrimSpace(stdout.String()), &DockerErr{err: err, Text: strings.TrimSpace(said)}
	}
	return strings.TrimSpace(stdout.String()), nil
}

// DockerErr is a failed docker command, with what it printed.
type DockerErr struct {
	err  error
	Text string
}

func (e *DockerErr) Error() string { return e.err.Error() }
func (e *DockerErr) Unwrap() error { return e.err }
