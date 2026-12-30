package run

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/term"
)

// watch reports on a program while it runs, and returns once done is closed.
// With status: where it listens, or that it's still quiet after slow. Always: once, a
// setting the program says is missing when .env has a value for it; and problems the
// program reports while it keeps running, once per cause. It returns the last of those
// that has a fix; with -y and a safe fix it stops the program for it, and says restart.
// With t.Probe it stops the program, and says restart, once it has reported a problem (returned as
// live, fix or none) or has listened for probeFor.
func watch(t *rules.Target, pid int, buf *checks.Tail, done <-chan struct{}, w io.Writer, status bool, slow time.Duration) (live *checks.Diagnosis, restart bool) {
	env := checks.ParseEnvFile(".env")
	start := time.Now()
	var seen int64
	var up time.Time // since when it listens, under Probe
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
		if buf.Size() != seen {
			b, n := buf.Snapshot()
			from := len(b) - int(min(n-seen, int64(len(b)))) // only what's new since last time,
			from = bytes.LastIndexByte(b[:from], '\n') + 1   // from the start of its first line
			seen = n
			if !hinted && len(env) > 0 {
				if h := envHint(t, string(b[from:]), env); h != "" {
					hinted = true
					fmt.Fprintln(w, term.Yellow("hint: ")+h)
				}
			}
			// Each new error line on its own, so a second error doesn't hide behind the first.
			for _, win := range triggerWindows(b, from) {
				if d := liveDiagnosis(t, win); d != nil && !said[d.Cause] {
					said[d.Cause] = true
					d.Live = true
					d.Print(0)
					if t.Probe {
						if live == nil || !Unknown(d) { // nodemon's "app crashed" comes after the error that says why
							live = d
						}
						continue
					}
					if len(d.Fixes) > 0 && !t.Tried[d.Fixes[0].Desc] {
						live = d
						if f := d.Fixes[0]; t.Yes && f.Auto() {
							term.Say(term.Bold("\nStopping it to fix: ") + f.Desc)
							checks.StopTree(pid)
							return d, true
						}
						term.Say(term.Dim("  fix: " + d.Fixes[0].Desc + ". Stop the program (Ctrl+C) and I'll ask before doing it"))
					}
				}
			}
		}
		if t.Probe {
			ports := ownPorts(pid)
			if len(ports) == 0 {
				up = time.Time{}
			} else if up.IsZero() {
				up = time.Now()
			}
			select {
			case <-done:
				return
			default:
			}
			quiet := buf.Size() == seen
			if live != nil && quiet || !up.IsZero() && time.Since(up) >= probeFor && !testCommand(t.Cmd) {
				t.SeenPorts = ports
				checks.StopTree(pid)
				return live, true
			}
			continue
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
			t.SeenPorts = ports
			fmt.Fprintln(w, term.Dim(fmt.Sprintf("running: http://localhost:%d", ports[0])))
		} else if !said["port"] && time.Since(start) >= 8*time.Second {
			// It holds no port, and the port its code uses belongs to another program: Express 5's
			// app.listen passes the error to the callback, so its hello world prints "listening"
			// on a port it never got.
			said["port"] = true
			if port := expectedPort(t); port > 0 {
				if d := rules.BusyPort(t, port); d != nil {
					d.Cause = fmt.Sprintf("it isn't listening: port %d, which it uses, is held by another program", port)
					d.Live = true
					d.Print(0)
				}
			}
		} else if !quietSaid && seen == 0 && time.Since(start) >= slow {
			quietSaid = true
			fmt.Fprintln(w, term.Dim(fmt.Sprintf("still starting (%ds, no output yet)", int(slow.Seconds()))))
		}
	}
}

// probeFor is how long a server must have listened before --json calls it up and stops it: long
// enough for a first failed connection to its database to show.
const probeFor = 3 * time.Second

// testWord finds a command that tests or builds: it may open ports of its own and isn't a server.
var testWord = regexp.MustCompile(`(?i)(^|[^a-z])(e2e|specs?|tests?|pytest|vitest|jest|mocha|playwright|cypress|build|install|ci|check|verify|lint)($|[^a-z])`)

func testCommand(cmd []string) bool {
	words := strings.Fields(strings.Join(cmd, " "))
	for i, w := range words {
		if i == 0 {
			w = checks.ToolName(w)
		} else if strings.ContainsAny(w, `/\\`) {
			continue // a path, like build/index.js, is what runs, not what it's for
		}
		if testWord.MatchString(w) {
			return true
		}
	}
	return false
}

// expectedPort is the port the plan reads from the project for a program unbotch picked itself:
// from its code, .env or the framework's default.
func expectedPort(t *rules.Target) int {
	if !t.Auto {
		return 0
	}
	for _, p := range plan.ScanProject(".").Parts {
		if p.Folder == "." {
			return p.Port
		}
	}
	return 0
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
func envHint(t *rules.Target, out string, env map[string]string) string {
	var names []string
	for _, l := range strings.Split(out, "\n") {
		if !rules.MissingHint.MatchString(l) {
			continue
		}
		for _, w := range rules.EnvName.FindAllString(l, -1) {
			if env[w] != "" && !t.HasEnv(w) && !checks.Contains(names, w) {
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
	pids := checks.ProcTree(root)
	var ports []int
	switch runtime.GOOS {
	case "windows":
		out, _ := checks.Quiet(5*time.Second, nil, "netstat", "-ano")
		ports = netstatPorts(out, pids)
	case "linux":
		ports = linuxPorts(pids)
	default:
		var list []string
		for p := range pids {
			list = append(list, strconv.Itoa(p))
		}
		out, _ := checks.Quiet(5*time.Second, nil, "lsof", "-nP", "-a", "-iTCP", "-sTCP:LISTEN", "-p", strings.Join(list, ","), "-Fn")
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
		for _, l := range checks.ReadLines(f) {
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
