//go:build !windows

package checks

import (
	"os"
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
