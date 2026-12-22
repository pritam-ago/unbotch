//go:build !windows

package main

import "syscall"

// A new process group, like a terminal gives a command; Ctrl+C goes to the whole group.
func newGroup() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

func interrupt(pid int) error { return syscall.Kill(-pid, syscall.SIGINT) }
