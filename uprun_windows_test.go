package main

import "syscall"

func newGroup() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// interrupt sends Ctrl+Break to the process group: Go programs take it as Ctrl+C.
func interrupt(pid int) error {
	r, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent").Call(1, uintptr(pid))
	if r == 0 {
		return err
	}
	return nil
}
