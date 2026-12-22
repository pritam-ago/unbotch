package main

import (
	"os/exec"
	"syscall"
)

// setParentDeath: Linux also tells the child itself when its parent dies.
func setParentDeath(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
