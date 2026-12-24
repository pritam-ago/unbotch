package checks

import (
	"syscall"
	"unsafe"
)

// ProcTree gives root and the processes it started, and theirs.
func ProcTree(root int) map[int]bool {
	tree, _ := ProcTreeNames(root)
	return tree
}

// ProcTreeNames is ProcTree, with every process's program name.
func ProcTreeNames(root int) (map[int]bool, map[int]string) {
	parent, names := map[int]int{}, map[int]string{}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err == nil {
		defer syscall.CloseHandle(snap)
		var e syscall.ProcessEntry32
		e.Size = uint32(unsafe.Sizeof(e))
		for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
			parent[int(e.ProcessID)] = int(e.ParentProcessID)
			names[int(e.ProcessID)] = syscall.UTF16ToString(e.ExeFile[:])
		}
	}
	// Windows reuses the PID of a process that has ended, so a process whose parent is gone
	// can name one of ours as its parent. A real child started after its parent.
	return descendants(root, parent, func(c, p int) bool {
		cs, ps := started(c), started(p)
		return cs != 0 && ps != 0 && cs >= ps
	}), names
}

func started(pid int) int64 {
	const queryLimited = 0x1000 // PROCESS_QUERY_LIMITED_INFORMATION
	h, err := syscall.OpenProcess(queryLimited, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer syscall.CloseHandle(h)
	var c, e, k, u syscall.Filetime
	if syscall.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return 0
	}
	return c.Nanoseconds()
}
