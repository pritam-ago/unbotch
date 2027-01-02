//go:build !windows

package checks

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ProcTree gives root and the processes it started, and theirs.
func ProcTree(root int) map[int]bool {
	tree, _ := ProcTreeNames(root)
	return tree
}

// ProcTreeNames is ProcTree, with every process's program name.
func ProcTreeNames(root int) (map[int]bool, map[int]string) {
	parent, names := map[int]int{}, map[int]string{}
	if runtime.GOOS == "linux" {
		stats, _ := filepath.Glob("/proc/[0-9]*/stat")
		for _, f := range stats {
			b, err := os.ReadFile(f)
			s := string(b)
			i := strings.LastIndexByte(s, ')') // "pid (name) state ppid ...": the name may hold spaces
			if err != nil || i < 0 {
				continue
			}
			pid, _ := strconv.Atoi(strings.Fields(s)[0])
			if j := strings.IndexByte(s, '('); j >= 0 && j < i {
				names[pid] = s[j+1 : i]
			}
			if fs := strings.Fields(s[i+1:]); len(fs) > 1 {
				parent[pid], _ = strconv.Atoi(fs[1])
			}
		}
	} else {
		out, _ := Quiet(5*time.Second, nil, "ps", "-A", "-o", "pid=,ppid=,comm=")
		for _, l := range strings.Split(out, "\n") {
			if f := strings.Fields(l); len(f) >= 2 {
				pid, _ := strconv.Atoi(f[0])
				parent[pid], _ = strconv.Atoi(f[1])
				if len(f) > 2 { // comm is the program's path, which may hold spaces
					names[pid] = filepath.Base(strings.Join(f[2:], " "))
				}
			}
		}
	}
	return descendants(root, parent, nil), names
}

// leftBy gives what c started and left running. Once c has ended, its children have another
// parent, so they're found by mark, a NAME=value that c had in its environment.
func leftBy(_ *exec.Cmd, mark string) map[int]bool {
	left := map[int]bool{}
	if runtime.GOOS == "linux" {
		envs, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, f := range envs {
			if b, _ := os.ReadFile(f); strings.Contains("\x00"+string(b), "\x00"+mark+"\x00") {
				pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(f)))
				left[pid] = true
			}
		}
		return left
	}
	out, _ := Quiet(5*time.Second, nil, "ps", "-A", "-E", "-ww", "-o", "pid=,command=") // -E adds the environment
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) > 1 && strings.Contains(l+" ", " "+mark+" ") {
			if pid, _ := strconv.Atoi(f[0]); pid > 0 {
				left[pid] = true
			}
		}
	}
	return left
}

// stillRunning tells whether any of pids is still running. A process that has ended but
// that its parent hasn't waited for yet (a zombie) holds no ports, so it counts as ended.
func stillRunning(pids map[int]bool) bool {
	if runtime.GOOS == "linux" {
		for pid := range pids {
			b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
			s := string(b)
			i := strings.LastIndexByte(s, ')')
			if err == nil && i >= 0 && len(s) > i+2 && s[i+2] != 'Z' {
				return true
			}
		}
		return false
	}
	out, err := Quiet(5*time.Second, nil, "ps", "-A", "-o", "pid=,stat=")
	if err != nil {
		return false // without ps, the port alone has to tell
	}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) >= 2 {
			if pid, _ := strconv.Atoi(f[0]); pids[pid] && !strings.HasPrefix(f[1], "Z") {
				return true
			}
		}
	}
	return false
}
