package testkit

import "syscall"

func NewGroup() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// Interrupt sends Ctrl+Break to the process group: Go programs take it as Ctrl+C.
func Interrupt(pid int) error {
	r, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent").Call(1, uintptr(pid))
	if r == 0 {
		return err
	}
	return nil
}
