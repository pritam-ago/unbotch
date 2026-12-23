package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// watch reports on a program while it runs, and returns once done is closed.
// With status: where it listens, or that it's still quiet after slow. Always: once, a
// setting the program says is missing when .env has a value for it; and problems the
// program reports while it keeps running, once per cause. It returns the last of those
// that has a fix; with -y and a safe fix it stops the program for it, and says restart.
func (t *Target) watch(pid int, buf *tail, done <-chan struct{}, w io.Writer, status bool, slow time.Duration) (live *Diagnosis, restart bool) {
	env := parseEnvFile(".env")
	start := time.Now()
	var seen int64
	hinted, running, quietSaid := false, false, false
	said := map[string]bool{}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
		}
		if buf.size() != seen {
			b, n := buf.snapshot()
			from := len(b) - int(min(n-seen, int64(len(b)))) // only what's new since last time,
			from = bytes.LastIndexByte(b[:from], '\n') + 1   // from the start of its first line
			seen = n
			if !hinted && len(env) > 0 {
				if h := t.envHint(string(b[from:]), env); h != "" {
					hinted = true
					fmt.Fprintln(w, yellow("hint: ")+h)
				}
			}
			// Each new error line on its own, so a second error doesn't hide behind the first.
			for _, win := range triggerWindows(b, from) {
				if d := liveDiagnosis(t, win); d != nil && !said[d.Cause] {
					said[d.Cause] = true
					d.live = true
					d.print(0)
					if len(d.Fixes) > 0 && !t.tried[d.Fixes[0].Desc] {
						live = d
						if f := d.Fixes[0]; t.yes && f.Safe {
							say(bold("\nStopping it to fix: ") + f.Desc)
							stopTree(pid)
							return d, true
						}
						say(dim("  fix: " + d.Fixes[0].Desc + ". Stop the program (Ctrl+C) and I'll ask before doing it"))
					}
				}
			}
		}
		if !status || running {
			continue
		}
		ports := ownPorts(pid)
		select {
		case <-done: // it ended while we looked
			return
		default:
		}
		if len(ports) > 0 {
			running = true
			t.seenPorts = ports
			fmt.Fprintln(w, dim(fmt.Sprintf("running: http://localhost:%d", ports[0])))
		} else if !quietSaid && seen == 0 && time.Since(start) >= slow {
			quietSaid = true
			fmt.Fprintln(w, dim(fmt.Sprintf("still starting (%ds, no output yet)", int(slow.Seconds()))))
		}
	}
}

// triggerWindows gives, for each line from from on that liveTrigger matches, that line with
// the 30 lines before it (a stack trace often comes first) and the 5 after (where a program
// often says what to do). Other error lines are left out of each window, so each error is
// explained on its own.
func triggerWindows(b []byte, from int) []string {
	lines := strings.Split(string(b), "\n")
	first := strings.Count(string(b[:from]), "\n")
	var wins []string
	for i := first; i < len(lines); i++ {
		if !liveTrigger.MatchString(lines[i]) {
			continue
		}
		var w []string
		for j := max(0, i-30); j < min(len(lines), i+6); j++ {
			if j == i || !liveTrigger.MatchString(lines[j]) {
				w = append(w, lines[j])
			}
		}
		wins = append(wins, strings.Join(w, "\n"))
	}
	return wins
}

// linesBefore gives b from n lines before from, to the end.
func linesBefore(b []byte, from, n int) string {
	for ; n > 0 && from > 0; n-- {
		from = bytes.LastIndexByte(b[:from-1], '\n') + 1
	}
	return string(b[from:])
}

// envHint names settings the output says are missing that .env has a value for.
// It never shows a value.
func (t *Target) envHint(out string, env map[string]string) string {
	var names []string
	for _, l := range strings.Split(out, "\n") {
		if !missingHint.MatchString(l) {
			continue
		}
		for _, w := range envName.FindAllString(l, -1) {
			if env[w] != "" && !t.hasEnv(w) && !contains(names, w) {
				names = append(names, w)
			}
		}
	}
	if len(names) == 0 {
		return ""
	}
	return ".env has " + strings.Join(names, ", ") + ", but the app didn't load that file. Load .env when it starts (godotenv, dotenv, python-dotenv)"
}

// ownPorts lists the TCP ports that root, or any process it started, is listening on.
func ownPorts(root int) []int {
	pids := procTree(root)
	var ports []int
	switch runtime.GOOS {
	case "windows":
		out, _ := quiet(5*time.Second, nil, "netstat", "-ano")
		ports = netstatPorts(out, pids)
	case "linux":
		ports = linuxPorts(pids)
	default:
		var list []string
		for p := range pids {
			list = append(list, strconv.Itoa(p))
		}
		out, _ := quiet(5*time.Second, nil, "lsof", "-nP", "-a", "-iTCP", "-sTCP:LISTEN", "-p", strings.Join(list, ","), "-Fn")
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "n") {
				if p, err := strconv.Atoi(l[strings.LastIndexByte(l, ':')+1:]); err == nil {
					ports = append(ports, p)
				}
			}
		}
	}
	sort.Ints(ports)
	return ports
}

// netstatPorts reads `netstat -ano`. A listening socket has a foreign port of 0.
func netstatPorts(out string, pids map[int]bool) []int {
	var ports []int
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 5 || f[0] != "TCP" || !strings.HasSuffix(f[2], ":0") {
			continue
		}
		pid, _ := strconv.Atoi(f[len(f)-1])
		if p, err := strconv.Atoi(f[1][strings.LastIndexByte(f[1], ':')+1:]); err == nil && pids[pid] {
			ports = append(ports, p)
		}
	}
	return ports
}

func linuxPorts(pids map[int]bool) []int {
	port := map[string]int{} // socket inode -> port, for listening sockets (state 0A)
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		for _, l := range readLines(f) {
			c := strings.Fields(l)
			if len(c) > 9 && c[3] == "0A" {
				p, _ := strconv.ParseInt(c[1][strings.LastIndexByte(c[1], ':')+1:], 16, 32)
				port["socket:["+c[9]+"]"] = int(p)
			}
		}
	}
	var ports []int
	for pid := range pids {
		fds, _ := filepath.Glob(fmt.Sprintf("/proc/%d/fd/*", pid))
		for _, fd := range fds {
			if l, err := os.Readlink(fd); err == nil && port[l] > 0 {
				ports = append(ports, port[l])
			}
		}
	}
	return ports
}

// descendants gives root and every process below it. ok, if set, can refuse a child.
func descendants(root int, parent map[int]int, ok func(child, parent int) bool) map[int]bool {
	tree := map[int]bool{root: true}
	for grew := true; grew; {
		grew = false
		for c, p := range parent {
			if tree[p] && !tree[c] && (ok == nil || ok(c, p)) {
				tree[c], grew = true, true
			}
		}
	}
	return tree
}
