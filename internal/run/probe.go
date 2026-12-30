package run

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
)

// Under --json nobody is there to press Ctrl+C, so probe decides when a program that keeps
// running has shown enough.
const (
	// upFor is how long a server must have listened to count as up: long enough for a first
	// failed connection to its database to show.
	upFor = 3 * time.Second
	// stuckFor is how long after a problem a program that says nothing more is taken as stuck on
	// it. One that tries again and gets through prints something, or ends.
	stuckFor = 5 * time.Second
	// repeatFor is how long a program may go on repeating a problem.
	repeatFor = 15 * time.Second
)

// ProbeLimit is how long a program may run under --json. Agents often stop a command after two
// minutes, and would then get no answer at all.
const ProbeLimit = 100 * time.Second

// probed is why probe stopped a program.
type probed struct {
	live    *checks.Diagnosis // it was stuck on this
	ports   []int             // it came up here
	limited bool              // it ran out of time
}

// probe watches the program and stops it once it listens, is stuck on a problem, or runs out of
// time. It returns nil when the program ended by itself.
func probe(t *rules.Target, pid int, buf *checks.Tail, done <-chan struct{}) *probed {
	start := time.Now()
	var up, first, last time.Time // since when it listens; its first and its latest problem
	var live *checks.Diagnosis
	var seen int64
	server := !testCommand(t.Cmd)
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return nil
		case <-tick.C:
		}
		now := time.Now()
		crashed := false
		if buf.Size() != seen {
			b, n := buf.Snapshot()
			from := len(b) - int(min(n-seen, int64(len(b))))
			from = bytes.LastIndexByte(b[:from], '\n') + 1
			seen = n
			crashed = bytes.Contains(b[from:], []byte("[nodemon] app crashed"))
			found := false
			for _, win := range triggerWindows(b, from) {
				if d := liveDiagnosis(t, win); d != nil {
					if found = true; live == nil || !Unknown(d) { // "app crashed" comes after the error that says why
						live = d
					}
				}
			}
			if found {
				if last = now; first.IsZero() {
					first = now
				}
			} else if now.Sub(last) > 2*time.Second {
				live = nil // it went on to something else
			}
		}
		if ports := ownPorts(pid); len(ports) == 0 {
			up = time.Time{}
		} else if up.IsZero() {
			up = now
		} else if server && live == nil && now.Sub(up) >= upFor {
			return stopProbed(pid, done, &probed{ports: ports})
		}
		stuck := crashed || live != nil && (now.Sub(last) >= stuckFor || now.Sub(first) >= repeatFor)
		if server && live != nil && stuck {
			return stopProbed(pid, done, &probed{live: live})
		}
		limit := t.Limit
		if limit == 0 {
			limit = ProbeLimit
		}
		if now.Sub(start) >= limit {
			return stopProbed(pid, done, &probed{live: live, limited: true})
		}
	}
}

// stopProbed ends the program, unless it just ended by itself. It asks first where the system
// can (not on Windows), so that docker compose, say, can stop its containers.
func stopProbed(pid int, done <-chan struct{}, p *probed) *probed {
	select {
	case <-done:
		return nil
	default:
	}
	for id := range checks.ProcTree(pid) {
		if proc, err := os.FindProcess(id); err == nil && id != os.Getpid() {
			proc.Signal(syscall.SIGTERM)
		}
	}
	select {
	case <-done:
	case <-time.After(gentle):
	}
	checks.StopTree(pid)
	return p
}

// testWord finds a command that tests, builds or installs: it may open ports of its own, or print
// errors it expects, and it ends by itself.
var testWord = regexp.MustCompile(`(?i)(^|[^a-z])(e2e|specs?|tests?|unittest|rspec|pytest|phpunit|pest|tox|nox|ava|vitest|jest|mocha|playwright|cypress|build|install|add|ci|check|verify|lint|migrate|seed)($|[^a-z])`)

// testCommand says whether cmd is one of those. In a script the last command counts, since the
// ones before it end.
func testCommand(cmd []string) bool {
	if s := shellScript(cmd); s != "" {
		cmds := scriptCommands(s)
		if len(cmds) == 0 {
			return false
		}
		cmd = cmds[len(cmds)-1]
	}
	for _, w := range strings.Fields(strings.Join(cmd, " ")) {
		w = w[strings.LastIndexAny(w, `/\`)+1:] // build/index.js is a program, scripts/test.sh runs tests
		if testWord.MatchString(w) {
			return true
		}
	}
	return false
}

func limitNote(limit time.Duration) string {
	if limit == 0 {
		limit = ProbeLimit
	}
	return fmt.Sprintf("it was still running after %s, so unbotch stopped it. A longer limit: --timeout 10m", limit)
}
