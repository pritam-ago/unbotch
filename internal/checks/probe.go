package checks

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ---- ports ----

// BindErr says why port can't be opened, or nil if it can.
func BindErr(port int) error { return systemListeners().bindErr(port) }

func FreePort(from int) int {
	l := systemListeners() // one look at the system's list for every port tried
	for p := from + 1; p < from+200 && p < 65536; p++ {
		if l.bindErr(p) == nil {
			return p
		}
	}
	return 0
}

// netstatListening reads `netstat -ano`: listening TCP port -> PID, on any address.
// A listening socket has a foreign port of 0, whatever the language of the state column.
func netstatListening(out string) map[int]int {
	m := map[int]int{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 5 || f[0] != "TCP" || !strings.HasSuffix(f[2], ":0") {
			continue
		}
		if p, err := strconv.Atoi(f[1][strings.LastIndexByte(f[1], ':')+1:]); err == nil {
			m[p], _ = strconv.Atoi(f[len(f)-1])
		}
	}
	return m
}

type owner struct {
	pid     int
	name    string
	service string // Windows service name
}

func portOwner(port int) *owner {
	o, _ := portOwnerKnown(port)
	return o
}

// portOwnerKnown is portOwner, and whether the lookup could run at all: false when netstat or
// lsof couldn't, so "no owner found" means nothing.
func portOwnerKnown(port int) (*owner, bool) {
	switch runtime.GOOS {
	case "windows":
		out, err := Quiet(5*time.Second, nil, "netstat", "-ano", "-p", "tcp")
		if err != nil && out == "" {
			return nil, false
		}
		pid := netstatPID(out, port)
		if pid == 0 {
			out, _ = Quiet(5*time.Second, nil, "netstat", "-ano", "-p", "tcpv6")
			pid = netstatPID(out, port)
		}
		if pid == 0 {
			return nil, true
		}
		o := &owner{pid: pid}
		out, _ = Quiet(5*time.Second, nil, "tasklist", "/svc", "/fo", "csv", "/nh", "/fi", fmt.Sprintf("PID eq %d", pid))
		o.name, o.service = parseTasklist(out)
		return o, true
	case "linux":
		return linuxOwner(port), true
	default:
		out, err := Quiet(5*time.Second, nil, "lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-Fpc")
		var ee *exec.ExitError
		if err != nil && !errors.As(err, &ee) { // lsof exits 1 when nothing matches: that's an answer
			return nil, false
		}
		o := &owner{}
		for _, l := range strings.Split(out, "\n") {
			if strings.HasPrefix(l, "p") && o.pid == 0 {
				o.pid, _ = strconv.Atoi(l[1:])
			} else if strings.HasPrefix(l, "c") && o.name == "" {
				o.name = l[1:]
			}
		}
		if o.pid == 0 {
			return nil, true
		}
		return o, true
	}
}

// Listening sockets have a foreign port of 0. Matching on that instead of the
// word LISTENING keeps this working on non-English Windows.
func netstatPID(out string, port int) int {
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) >= 5 && strings.HasSuffix(f[1], ":"+strconv.Itoa(port)) && strings.HasSuffix(f[2], ":0") {
			pid, _ := strconv.Atoi(f[len(f)-1])
			return pid
		}
	}
	return 0
}

func parseTasklist(out string) (name, service string) {
	rec, err := csv.NewReader(strings.NewReader(strings.TrimSpace(out))).Read()
	if err != nil || len(rec) < 3 {
		return "", ""
	}
	if s := rec[2]; s != "N/A" && regexp.MustCompile(`^[\w.\-$ ,]+$`).MatchString(s) && !strings.Contains(s, "/") {
		service = strings.Split(s, ",")[0]
	}
	return rec[0], service
}

func linuxOwner(port int) *owner {
	inodes := map[string]bool{}
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		for _, l := range ReadLines(f) {
			c := strings.Fields(l)
			if len(c) > 9 && c[3] == "0A" && strings.HasSuffix(c[1], fmt.Sprintf(":%04X", port)) {
				inodes["socket:["+c[9]+"]"] = true
			}
		}
	}
	if len(inodes) == 0 {
		return nil
	}
	fds, _ := filepath.Glob("/proc/[0-9]*/fd/*")
	for _, fd := range fds {
		if l, err := os.Readlink(fd); err == nil && inodes[l] {
			p := strings.Split(fd, "/")
			pid, _ := strconv.Atoi(p[2])
			b, _ := os.ReadFile("/proc/" + p[2] + "/comm")
			return &owner{pid: pid, name: strings.TrimSpace(string(b))}
		}
	}
	return &owner{}
}

func excludedRange(out string, port int) string {
	for _, m := range regexp.MustCompile(`(?m)^\s*(\d+)\s+(\d+)`).FindAllStringSubmatch(out, -1) {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if a <= port && port <= b {
			return m[1] + "-" + m[2]
		}
	}
	return ""
}

// ExplainPort says why port can't be opened. names are what the program being run may be
// called, to recognise another copy of it.
func ExplainPort(port int, names []string) *Diagnosis {
	d := &Diagnosis{}
	err := BindErr(port)
	if err == nil {
		d.Ok, d.Cause = true, fmt.Sprintf("port %d is free, I just opened and closed it", port)
		return d
	}
	o, known := portOwnerKnown(port)
	if o != nil {
		d.Cause = fmt.Sprintf("port %d is already in use", port)
		describeOwner(d, port, o, names)
		return d
	}
	if !known && Listening(fmt.Sprintf("127.0.0.1:%d", port)) {
		d.Cause = fmt.Sprintf("port %d is already in use", port)
		d.Check("I couldn't find out which program has it: %s didn't run", map[bool]string{true: "netstat", false: "lsof"}[runtime.GOOS == "windows"])
		d.Advise("use another port, or find and stop what listens on %d", port)
		return d
	}
	if runtime.GOOS == "windows" {
		for _, v := range []string{"ipv4", "ipv6"} {
			out, _ := Quiet(5*time.Second, nil, "netsh", "interface", v, "show", "excludedportrange", "protocol=tcp")
			if r := excludedRange(out, port); r != "" {
				d.Cause = fmt.Sprintf("Windows has reserved port %d", port)
				d.Check("it's inside the reserved range %s, usually taken by Hyper-V, WSL or Docker", r)
				d.Advise("use another port, or in an admin terminal: net stop winnat, then net start winnat")
				return d
			}
		}
	} else if port < 1024 && os.Geteuid() != 0 {
		d.Cause = fmt.Sprintf("ports below 1024 need admin rights, and you asked for %d", port)
		d.Advise("use a port like %d", port+8000)
		return d
	}
	d.Cause = fmt.Sprintf("port %d can't be opened: %v", port, err)
	if !known {
		d.Check("I couldn't find out whether a program has it, and it isn't in a reserved range")
	} else {
		d.Check("no process is listening on it and it isn't in a reserved range")
	}
	d.Advise("security software can block ports like this. The quick way out is another port")
	return d
}

// describeOwner says who holds port, and how to free it.
func describeOwner(d *Diagnosis, port int, o *owner, names []string) {
	if o.pid == 0 {
		d.Check("something is listening on it, but it belongs to another user")
		return
	}
	name := o.name
	if name == "" {
		name = "a process"
	}
	who := fmt.Sprintf("%s (PID %d) is listening on it", name, o.pid)
	if SameProg(o.name, names) {
		who = fmt.Sprintf("another copy of this app is already running (PID %d)", o.pid)
	}
	switch {
	case o.service != "":
		who += fmt.Sprintf(", as the Windows service %q", o.service)
		d.Check("%s", who)
		d.Advise("stop it from an admin PowerShell: Stop-Service '%s'", o.service)
	case dockerProcs[ToolName(o.name)]:
		d.Check("%s: that's Docker, holding the port for a container", who)
		if c := containerNames(dockerPS(port)); c != "" {
			d.Check("the container publishing it: %s", c)
			d.Advise("if you don't need it: docker stop %s", strings.ReplaceAll(c, ",", ""))
		} else {
			d.Advise("find the container with: docker ps --filter publish=%d", port)
		}
	default:
		d.Check("%s", who)
		if why := cantStop(o); why != "" {
			d.Check("%s", why)
		} else {
			d.Fixes = append(d.Fixes, stopFix(port, o))
		}
		if runtime.GOOS == "windows" {
			d.Advise("if you don't need it: taskkill /PID %d /F", o.pid)
		} else {
			d.Advise("if you don't need it: kill %d", o.pid)
		}
	}
}

// SameProg says whether a process name is one of names. Linux keeps only 15 characters
// of a name, and lsof 9, so a long enough start counts.
func SameProg(owner string, names []string) bool {
	o := ToolName(owner)
	for _, n := range names {
		if n = strings.ToLower(n); o != "" && (o == n || (len(o) >= 9 && strings.HasPrefix(n, o))) {
			return true
		}
	}
	return false
}

func Listening(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// ---- files ----

// ---- spelling ----
