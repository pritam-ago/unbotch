//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// procTree gives root and the processes it started, and theirs.
func procTree(root int) map[int]bool {
	parent := map[int]int{}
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
			if fs := strings.Fields(s[i+1:]); len(fs) > 1 {
				parent[pid], _ = strconv.Atoi(fs[1])
			}
		}
	} else {
		out, _ := quiet(5*time.Second, nil, "ps", "-A", "-o", "pid=,ppid=")
		for _, l := range strings.Split(out, "\n") {
			if f := strings.Fields(l); len(f) == 2 {
				pid, _ := strconv.Atoi(f[0])
				parent[pid], _ = strconv.Atoi(f[1])
			}
		}
	}
	return descendants(root, parent, nil)
}
