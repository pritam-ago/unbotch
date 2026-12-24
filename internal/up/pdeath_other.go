//go:build !linux && !windows

package up

import "os/exec"

// setParentDeath: only Linux has a parent-death signal; the pipe covers the rest.
func setParentDeath(c *exec.Cmd) {}
