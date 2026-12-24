package main

import (
	"os"
	"syscall"
)

var setConsoleMode = kernel32.NewProc("SetConsoleMode")

const vtProcessing = 0x4 // ENABLE_VIRTUAL_TERMINAL_PROCESSING

// coloursWork switches on escape codes in f's console, which a classic console window has off.
// The legacy console (and Windows before 10) refuses: then colours would show as "←[31m", so
// they stay off.
func coloursWork(f *os.File) bool {
	h := syscall.Handle(f.Fd())
	return coloursFor(func() (uint32, error) {
		var mode uint32
		err := syscall.GetConsoleMode(h, &mode)
		return mode, err
	}, func(mode uint32) error {
		if r, _, err := setConsoleMode.Call(uintptr(h), uintptr(mode)); r == 0 {
			return err
		}
		return nil
	})
}

// coloursFor is coloursWork with the console calls passed in, for tests.
func coloursFor(get func() (uint32, error), set func(uint32) error) bool {
	mode, err := get()
	if err != nil {
		return false
	}
	if mode&vtProcessing != 0 {
		return true
	}
	return set(mode|vtProcessing) == nil
}

var getConsoleOutputCP = kernel32.NewProc("GetConsoleOutputCP")

// consoleUTF8 says whether the console shows UTF-8 (code page 65001): then ✓ and ✕ show.
func consoleUTF8() bool {
	cp, _, _ := getConsoleOutputCP.Call()
	return cp == 65001
}

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	createJob      = kernel32.NewProc("CreateJobObjectW")
	setJobInfo     = kernel32.NewProc("SetInformationJobObject")
	assignJob      = kernel32.NewProc("AssignProcessToJobObject")
	jobHandle      uintptr // kept open for the life of the process, on purpose
	killOnJobClose uint32  = 0x2000
)
