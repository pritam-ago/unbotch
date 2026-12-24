package main

import (
	"fmt"
	"os/exec"
	"unsafe"

	"github.com/pritam-ago/unbotch/internal/term"
)

// On Windows, unbotch up puts itself in a job object that kills every process in it when its
// last handle closes. Children join the job by themselves, so if unbotch up is killed, the
// programs it started, and theirs, stop too.

// JOBOBJECT_EXTENDED_LIMIT_INFORMATION, as Windows lays it out on 64-bit systems.
type jobLimits struct {
	PerProcessUserTimeLimit, PerJobUserTimeLimit int64
	LimitFlags                                   uint32
	MinimumWorkingSetSize, MaximumWorkingSetSize uintptr
	ActiveProcessLimit                           uint32
	Affinity                                     uintptr
	PriorityClass, SchedulingClass               uint32
	IO                                           [6]uint64
	ProcessMemoryLimit, JobMemoryLimit           uintptr
	PeakProcessMemoryUsed, PeakJobMemoryUsed     uintptr
}

// stopWithMe makes the processes unbotch up starts stop when it does, however it ends.
func stopWithMe() error {
	h, _, err := term.CreateJob.Call(0, 0)
	if h == 0 {
		return fmt.Errorf("CreateJobObject: %v", err)
	}
	info := jobLimits{LimitFlags: term.KillOnJobClose}
	if r, _, err := term.SetJobInfo.Call(h, 9, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); r == 0 {
		return fmt.Errorf("SetInformationJobObject: %v", err)
	}
	if r, _, err := term.AssignJob.Call(h, ^uintptr(0)); r == 0 { // ^0 is GetCurrentProcess()
		return fmt.Errorf("AssignProcessToJobObject: %v", err)
	}
	term.JobHandle = h
	return nil
}

// watchParent: on Windows the job object does this; nothing to add.
func watchParent(c *exec.Cmd) func() { return func() {} }
