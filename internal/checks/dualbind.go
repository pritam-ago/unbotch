package checks

import (
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// listener is a program listening on a port, on one address.
type listener struct {
	addr string // "127.0.0.1", "0.0.0.0", "::"
	pid  int
}

// parseHolders reads `netstat -ano`: the listening TCP sockets on port, in the order shown. A
// listening socket has a foreign port of 0, whatever the language of the state column.
func parseHolders(out string, port int) []listener {
	var hs []listener
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 5 || f[0] != "TCP" || !strings.HasSuffix(f[2], ":0") {
			continue
		}
		i := strings.LastIndexByte(f[1], ':')
		if p, err := strconv.Atoi(f[1][i+1:]); err != nil || p != port {
			continue
		}
		pid, _ := strconv.Atoi(f[len(f)-1])
		hs = append(hs, listener{addr: strings.Trim(f[1][:i], "[]"), pid: pid})
	}
	return hs
}

// heldTwice says when two programs listen on the same port, on different addresses: Windows
// allows one on 127.0.0.1 and another on 0.0.0.0, like a local mongod and Docker. A client
// connecting to 127.0.0.1 then reaches the one bound to it, which may not be the one meant.
func heldTwice(port int, hs []listener, name func(pid int) string) string {
	byPID := map[int][]string{}
	var pids []int
	for _, h := range hs {
		if _, ok := byPID[h.pid]; !ok {
			pids = append(pids, h.pid)
		}
		byPID[h.pid] = append(byPID[h.pid], h.addr)
	}
	if len(pids) < 2 {
		return ""
	}
	// The one bound to loopback first: it's the one 127.0.0.1 reaches.
	sort.SliceStable(pids, func(i, j int) bool { return loopbackOnly(byPID[pids[i]]) && !loopbackOnly(byPID[pids[j]]) })
	var who []string
	for _, pid := range pids {
		n := name(pid)
		if n == "" {
			n = "a program"
		}
		who = append(who, fmt.Sprintf("%s (PID %d) on %s", n, pid, strings.Join(byPID[pid], " and ")))
	}
	msg := fmt.Sprintf("port %d is held twice: %s.", port, strings.Join(who, ", and "))
	if loopbackOnly(byPID[pids[0]]) {
		msg += fmt.Sprintf(" A program connecting to 127.0.0.1:%d reaches %s, not the other one.", port, name(pids[0]))
	}
	return msg
}

func loopbackOnly(addrs []string) bool {
	for _, a := range addrs {
		if !strings.HasPrefix(a, "127.") && a != "::1" {
			return false
		}
	}
	return true
}

// DoubleHeld is heldTwice for this machine. Only Windows lets two programs share a port this way.
func DoubleHeld(port int) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	out, _ := Quiet(5*time.Second, nil, "netstat", "-ano")
	return heldTwice(port, parseHolders(out, port), func(pid int) string {
		out, _ := Quiet(5*time.Second, nil, "tasklist", "/svc", "/fo", "csv", "/nh", "/fi", fmt.Sprintf("PID eq %d", pid))
		n, _ := parseTasklist(out)
		return n
	})
}
