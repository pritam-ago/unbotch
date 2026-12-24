//go:build !windows

package testkit

import "syscall"

// A new process group, like a terminal gives a command; Ctrl+C goes to the whole group.
func NewGroup() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

func Interrupt(pid int) error { return syscall.Kill(-pid, syscall.SIGINT) }
