package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pritam-ago/unbotch/internal/term"
)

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
	term.Say(term.Dim("> " + name + " " + strings.Join(args, " ")))
	c := exec.Command(name, args...)
	c.Stdout, c.Stderr, c.Stdin = os.Stderr, os.Stderr, os.Stdin
	return c.Run()
}

// stopTree ends a program we started, with everything it started, so it can run again.
func stopTree(root int) {
	for pid := range procTree(root) {
		if p, err := os.FindProcess(pid); err == nil && pid != os.Getpid() {
			p.Kill()
		}
	}
}

func dockerWithin(parent context.Context, limit time.Duration, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	c := exec.CommandContext(ctx, "docker", args...)
	c.Env = append(os.Environ(), env...)
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	if err := c.Run(); err != nil {
		return strings.TrimSpace(stdout.String()), &dockerErr{err: err, text: strings.TrimSpace(stderr.String() + "\n" + stdout.String())}
	}
	return strings.TrimSpace(stdout.String()), nil
}

// dockerErr is a failed docker command, with what it printed.
type dockerErr struct {
	err  error
	text string
}

func (e *dockerErr) Error() string { return e.err.Error() }
