package main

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

// bindErr says why port can't be opened, or nil if it can.
func bindErr(port int) error { return systemListeners().bindErr(port) }

func freePort(from int) int {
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
		out, err := quiet(5*time.Second, nil, "netstat", "-ano", "-p", "tcp")
		if err != nil && out == "" {
			return nil, false
		}
		pid := netstatPID(out, port)
		if pid == 0 {
			out, _ = quiet(5*time.Second, nil, "netstat", "-ano", "-p", "tcpv6")
			pid = netstatPID(out, port)
		}
		if pid == 0 {
			return nil, true
		}
		o := &owner{pid: pid}
		out, _ = quiet(5*time.Second, nil, "tasklist", "/svc", "/fo", "csv", "/nh", "/fi", fmt.Sprintf("PID eq %d", pid))
		o.name, o.service = parseTasklist(out)
		return o, true
	case "linux":
		return linuxOwner(port), true
	default:
		out, err := quiet(5*time.Second, nil, "lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-Fpc")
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
		for _, l := range readLines(f) {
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

// explainPort says why port can't be opened. names are what the program being run may be
// called, to recognise another copy of it.
func explainPort(port int, names []string) *Diagnosis {
	d := &Diagnosis{}
	err := bindErr(port)
	if err == nil {
		d.ok, d.Cause = true, fmt.Sprintf("port %d is free, I just opened and closed it", port)
		return d
	}
	o, known := portOwnerKnown(port)
	if o != nil {
		d.Cause = fmt.Sprintf("port %d is already in use", port)
		describeOwner(d, port, o, names)
		return d
	}
	if !known && listening(fmt.Sprintf("127.0.0.1:%d", port)) {
		d.Cause = fmt.Sprintf("port %d is already in use", port)
		d.check("I couldn't find out which program has it: %s didn't run", map[bool]string{true: "netstat", false: "lsof"}[runtime.GOOS == "windows"])
		d.advise("use another port, or find and stop what listens on %d", port)
		return d
	}
	if runtime.GOOS == "windows" {
		for _, v := range []string{"ipv4", "ipv6"} {
			out, _ := quiet(5*time.Second, nil, "netsh", "interface", v, "show", "excludedportrange", "protocol=tcp")
			if r := excludedRange(out, port); r != "" {
				d.Cause = fmt.Sprintf("Windows has reserved port %d", port)
				d.check("it's inside the reserved range %s, usually taken by Hyper-V, WSL or Docker", r)
				d.advise("use another port, or in an admin terminal: net stop winnat, then net start winnat")
				return d
			}
		}
	} else if port < 1024 && os.Geteuid() != 0 {
		d.Cause = fmt.Sprintf("ports below 1024 need admin rights, and you asked for %d", port)
		d.advise("use a port like %d", port+8000)
		return d
	}
	d.Cause = fmt.Sprintf("port %d can't be opened: %v", port, err)
	if !known {
		d.check("I couldn't find out whether a program has it, and it isn't in a reserved range")
	} else {
		d.check("no process is listening on it and it isn't in a reserved range")
	}
	d.advise("security software can block ports like this. The quick way out is another port")
	return d
}

// describeOwner says who holds port, and how to free it.
func describeOwner(d *Diagnosis, port int, o *owner, names []string) {
	if o.pid == 0 {
		d.check("something is listening on it, but it belongs to another user")
		return
	}
	name := o.name
	if name == "" {
		name = "a process"
	}
	who := fmt.Sprintf("%s (PID %d) is listening on it", name, o.pid)
	if sameProg(o.name, names) {
		who = fmt.Sprintf("another copy of this app is already running (PID %d)", o.pid)
	}
	switch {
	case o.service != "":
		who += fmt.Sprintf(", as the Windows service %q", o.service)
		d.check("%s", who)
		d.advise("stop it from an admin PowerShell: Stop-Service '%s'", o.service)
	case dockerProcs[toolName(o.name)]:
		d.check("%s: that's Docker, holding the port for a container", who)
		if c := containerNames(dockerPS(port)); c != "" {
			d.check("the container publishing it: %s", c)
			d.advise("if you don't need it: docker stop %s", strings.ReplaceAll(c, ",", ""))
		} else {
			d.advise("find the container with: docker ps --filter publish=%d", port)
		}
	default:
		d.check("%s", who)
		if why := cantStop(o); why != "" {
			d.check("%s", why)
		} else {
			d.Fixes = append(d.Fixes, stopFix(port, o))
		}
		if runtime.GOOS == "windows" {
			d.advise("if you don't need it: taskkill /PID %d /F", o.pid)
		} else {
			d.advise("if you don't need it: kill %d", o.pid)
		}
	}
}

// Runners like these run any program, so their name proves nothing.
var runners = map[string]bool{"node": true, "nodejs": true, "py": true, "java": true, "javaw": true, "deno": true,
	"bun": true, "ruby": true, "php": true, "dotnet": true, "perl": true, "npm": true, "npx": true, "yarn": true,
	"pnpm": true, "tsx": true, "nodemon": true, "flask": true, "uvicorn": true, "gunicorn": true, "cargo": true,
	"mvn": true, "gradle": true, "make": true}

// progNames gives the names the program's process can have, or nil when that proves nothing.
func (t *Target) progNames() []string {
	if len(t.Cmd) == 0 || len(t.Src) > 0 { // we compile those ourselves, to a file called app
		return nil
	}
	n := toolName(t.Cmd[0])
	if n == "go" { // go run builds a program named after the package
		if len(t.Cmd) < 3 || t.Cmd[1] != "run" {
			return nil
		}
		pkg := "."
		for _, a := range t.Cmd[2:] {
			if !strings.HasPrefix(a, "-") {
				pkg = a
				break
			}
		}
		if strings.HasSuffix(pkg, ".go") {
			return []string{strings.TrimSuffix(filepath.Base(pkg), ".go")}
		}
		dir, _ := filepath.Abs(pkg)
		names := []string{filepath.Base(dir)}
		// At a module's root it's named after the module path instead: example.com/app/v2 gives app.
		if m := find(`(?m)^module\s+"?([^\s"]+)`, strings.Join(readLines(filepath.Join(dir, "go.mod")), "\n")); m != nil {
			p := strings.Split(m[1], "/")
			last := p[len(p)-1]
			if len(p) > 1 && regexp.MustCompile(`^v\d+$`).MatchString(last) {
				last = p[len(p)-2]
			}
			names = append(names, last)
		}
		return names
	}
	if runners[n] || strings.HasPrefix(n, "python") {
		return nil
	}
	return []string{n}
}

// sameProg says whether a process name is one of names. Linux keeps only 15 characters
// of a name, and lsof 9, so a long enough start counts.
func sameProg(owner string, names []string) bool {
	o := toolName(owner)
	for _, n := range names {
		if n = strings.ToLower(n); o != "" && (o == n || (len(o) >= 9 && strings.HasPrefix(n, o))) {
			return true
		}
	}
	return false
}

func listening(addr string) bool {
	c, err := net.DialTimeout("tcp", addr, 500*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// ---- files ----

var skipDirs = map[string]bool{"node_modules": true, ".git": true, ".venv": true, "venv": true, "env": true,
	"target": true, "build": true, "dist": true, "__pycache__": true, "vendor": true, ".next": true}

// walk visits project files, with a cap so huge folders stay fast.
func walk(fn func(path string) bool) { walkFrom(".", fn) }

// walkFrom is walk in the folder root.
func walkFrom(root string, fn func(path string) bool) {
	n := 0
	filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() {
			if p != root && skipDirs[e.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if n++; n > 20000 || !fn(p) {
			return filepath.SkipAll
		}
		return nil
	})
}

func findFile(base string) string {
	found := ""
	walk(func(p string) bool {
		if filepath.Base(p) == base {
			found = p
		}
		return found == ""
	})
	return found
}

var srcExt = map[string]bool{".py": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".jsx": true,
	".tsx": true, ".go": true, ".java": true, ".c": true, ".cpp": true, ".cc": true, ".h": true, ".rs": true}

// grep returns the first file:line in the project's source matching re.
func grep(re *regexp.Regexp) (string, int, []string) { return grepLang(re, "") }

func grepLang(re *regexp.Regexp, lang string) (string, int, []string) {
	var file string
	var line int
	var sub []string
	walk(func(p string) bool {
		if !srcExt[filepath.Ext(p)] || (lang != "" && langOfExt(p) != lang) {
			return true
		}
		if st, err := os.Stat(p); err != nil || st.Size() > 1<<20 {
			return true
		}
		for i, l := range readLines(p) {
			if m := re.FindStringSubmatch(l); m != nil {
				file, line, sub = p, i+1, m
				return false
			}
		}
		return true
	})
	return file, line, sub
}

func fileNames(dir string) []string {
	es, _ := os.ReadDir(dir)
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func parseEnvFile(p string) map[string]string {
	m := map[string]string{}
	for _, l := range readLines(p) {
		l = strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(l, "\ufeff")), "export ")
		k, v, ok := strings.Cut(l, "=")
		k = strings.TrimSpace(k)
		if !ok || strings.HasPrefix(k, "#") || k == "" {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) > 1 && (v[0] == '"' || v[0] == '\'') && strings.IndexByte(v[1:], v[0]) >= 0 {
			v = v[1 : 1+strings.IndexByte(v[1:], v[0])]
		} else if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		m[k] = v
	}
	return m
}

// ---- spelling ----

func distance(a, b string) int {
	x, y := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	prev := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur := make([]int, len(y)+1)
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			c := 1
			if x[i-1] == y[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(y)]
}

func closest(want string, have []string) string {
	best, bd := "", max(1, len(want)/3)+1
	for _, h := range have {
		if h == want {
			continue
		}
		d := distance(want, h)
		if filepath.Ext(want) == "" { // './utls' should find utils.js
			d = min(d, distance(want, strings.TrimSuffix(h, filepath.Ext(h))))
		}
		if d < bd {
			best, bd = h, d
		}
	}
	return best
}

var ident = regexp.MustCompile(`[A-Za-z_$][\w$]*`)

// closestIdent looks for a likely spelling among the names used in a file.
func closestIdent(want, file string) string {
	seen := map[string]bool{}
	var names []string
	for _, l := range readLines(file) {
		for _, w := range ident.FindAllString(l, -1) {
			if !seen[w] {
				seen[w] = true
				names = append(names, w)
			}
		}
	}
	return closest(want, names)
}

func lookable(cmd string) string {
	p, err := exec.LookPath(cmd)
	if err != nil {
		return ""
	}
	return p
}
