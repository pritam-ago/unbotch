package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// startParts checks, prepares and runs the parts, and waits until they stop or Ctrl+C.
func startParts(parts []*upPart, o options) int {
	if len(parts) > 1 {
		say(red("unbotch up: ") + "for now it runs one part at a time. Name one, e.g. unbotch up " + parts[0].Name)
		return 2
	}
	if err := stopWithMe(); err != nil {
		say(yellow("unbotch up: ") + "if unbotch is killed, its programs may keep running: " + err.Error())
	}
	p := parts[0]
	if why := checkPart(p, map[int]string{}); why != "" {
		upSay(p, "check", red(why))
		return 1
	}
	upSay(p, "check", "ok")
	if !preparePart(p) {
		return 1
	}
	upSay(p, "run", p.Run)
	c := childUnbotch(p, o)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	started := watchParent(c)
	if err := c.Start(); err != nil {
		upSay(p, "run", red("couldn't start: ")+err.Error())
		return 1
	}
	started()
	exited := make(chan error, 1)
	go func() { exited <- c.Wait() }()
	done := make(chan struct{})
	go waitReady(p, done)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	select {
	case err := <-exited:
		close(done)
		code := exitCode(err)
		upSay(p, "stopped", fmt.Sprintf("exit %d", code))
		return code
	case s := <-sig:
		close(done)
		upSay(p, "stop", "stopping")
		stopChild(c, exited, s != os.Interrupt)
		upSay(p, "stopped", "")
		return 0
	}
}

// childUnbotch runs a part's run command as its own unbotch, in the part's folder, so a
// failure gets diagnosed like any other run.
func childUnbotch(p *upPart, o options) *exec.Cmd {
	self, _ := os.Executable()
	var args []string
	if o.yes {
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
	c.Dir = p.dir
	c.Env = append(os.Environ(), "UNBOTCH_PART="+p.Name)
	return c
}

// waitReady says when the part's port answers.
func waitReady(p *upPart, done <-chan struct{}) {
	if p.Port == 0 {
		return
	}
	for {
		if listening("127.0.0.1:"+strconv.Itoa(p.Port)) || listening("[::1]:"+strconv.Itoa(p.Port)) {
			upSay(p, "ready", green(fmt.Sprintf("http://localhost:%d", p.Port)))
			return
		}
		select {
		case <-done:
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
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
	stopTree(c.Process.Pid)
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
