package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// childUnbotch runs a part's run command as its own unbotch, in the part's folder, so a
// failure gets diagnosed like any other run.
func childUnbotch(p *plan.UpPart, o checks.Options) *exec.Cmd {
	self, _ := os.Executable()
	var args []string
	if o.Yes {
		args = append(args, "-y")
	}
	switch {
	case !strings.ContainsAny(p.Run, "&|;<>\"'"):
		args = append(args, strings.Fields(p.Run)...)
	case runtime.GOOS == "windows":
		args = append(args, "cmd", "/c", p.Run)
	default:
		args = append(args, "sh", "-c", p.Run)
	}
	c := exec.Command(self, args...)
	c.Dir = p.Dir
	c.Env = append(append(os.Environ(), p.Env...), "UNBOTCH_PART="+p.Name) // RUN.md's env lines win
	return c
}

// stopChild stops a part. Ctrl+C reaches it from the terminal too, so it gets 5 seconds to
// stop by itself; then, or at once for any other signal, its whole tree is ended.
func stopChild(c *exec.Cmd, exited <-chan error, now bool) {
	if !now {
		select {
		case <-exited:
			return
		case <-time.After(5 * time.Second):
		}
	}
	checks.StopTree(c.Process.Pid)
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
	}
}

func exitCode(err error) int {
	var e *exec.ExitError
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	if err != nil {
		return 1
	}
	return 0
}
