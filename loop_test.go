package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// results gives a runner that returns rs one after another, then success.
func results(rs ...*rules.Result) (func(*rules.Target) *rules.Result, *int) {
	n := 0
	return func(*rules.Target) *rules.Result {
		n++
		if n <= len(rs) {
			return rs[n-1]
		}
		return &rules.Result{}
	}, &n
}

// A busy port offers two fixes: move to a free port, or stop its owner. Saying no to one
// offers the next; the run ends only when both are refused.
func TestAskStopPortOwner(t *testing.T) {
	for _, c := range []struct {
		name    string
		input   string
		asked   int
		stopped bool
		exit    int
	}{
		{"no to moving, yes to stopping", "n\ny\n", 2, true, 0},
		{"no to both", "n\nno\n", 2, false, 1},
		{"empty input is no", "\n\n", 2, false, 1},
		{"end of input stops asking", "", 1, false, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := testkit.FreePort(t)
			testkit.StartPy(t, testkit.ListenPy, strconv.Itoa(p))
			for i := 0; i < 100 && !checks.Listening("127.0.0.1:"+strconv.Itoa(p)); i++ {
				time.Sleep(100 * time.Millisecond)
			}
			testkit.InDir(t, testkit.Setup(t, map[string]string{"s.js": "require('http').createServer().listen(process.env.PORT || " + strconv.Itoa(p) + ")\n"}))
			s := upkit.WithInput(t, c.input)
			busy := &rules.Result{Exit: 1, Out: "Error: listen EADDRINUSE: address already in use 127.0.0.1:" + strconv.Itoa(p) + "\n"}
			run, _ := results(busy)
			tg := &rules.Target{Lang: "node", Cmd: []string{"node", "s.js"}, Runner: run}
			if code := loop(tg, checks.Options{}); code != c.exit {
				t.Errorf("exit %d, want %d", code, c.exit)
			}
			if len(s.Asked) != c.asked {
				t.Errorf("asked %d questions, want %d: %q", len(s.Asked), c.asked, s.Asked)
			}
			time.Sleep(300 * time.Millisecond)
			if stopped := !checks.Listening("127.0.0.1:" + strconv.Itoa(p)); stopped != c.stopped {
				t.Errorf("holder stopped: %v, want %v", stopped, c.stopped)
			}
		})
	}
}

// A problem found while the program ran: after Ctrl+C its fix is offered.
func TestAskLiveFixAfterCtrlC(t *testing.T) {
	for _, c := range []struct {
		name    string
		input   string
		applied bool
		exit    int
	}{
		{"yes", "y\n", true, 0},
		{"no", "n\n", false, 130},
		{"empty input", "\n", false, 130},
		{"end of input", "", false, 130},
	} {
		t.Run(c.name, func(t *testing.T) {
			upkit.WithInput(t, c.input)
			applied := false
			live := &checks.Diagnosis{Cause: "it couldn't connect to 127.0.0.1:5432", Live: true,
				Fixes: []checks.Fix{{Desc: "run it again now that 127.0.0.1:5432 is up", Safe: true, Apply: func() error { applied = true; return nil }}}}
			run, n := results(&rules.Result{Exit: 130, Interrupted: true, Live: live})
			if code := loop(&rules.Target{Runner: run}, checks.Options{}); code != c.exit || applied != c.applied {
				t.Errorf("exit %d, applied %v; want %d, %v", code, applied, c.exit, c.applied)
			}
			if c.applied && *n != 2 {
				t.Errorf("ran %d times, want it run again after the fix", *n)
			}
		})
	}
}

// Installing declared packages: npm install of a local package, so nothing is downloaded.
func TestAskInstall(t *testing.T) {
	if !checks.Has("npm") {
		t.Skip("npm not installed")
	}
	for _, c := range []struct {
		name      string
		input     string
		installed bool
	}{
		{"yes", "yes\n", true},
		{"no", "n\n", false},
		{"empty input", "\n", false},
		{"end of input", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := testkit.Setup(t, map[string]string{"package.json": `{"scripts":{"start":"node i.js"},"dependencies":{"unbotch-test-dep":"file:./dep"}}`,
				"i.js": "require('unbotch-test-dep')\n", "dep/package.json": `{"name":"unbotch-test-dep","version":"1.0.0"}`, "dep/index.js": ""})
			testkit.InDir(t, dir)
			s := upkit.WithInput(t, c.input)
			run, _ := results(&rules.Result{Exit: 1, Out: "Error: Cannot find module 'unbotch-test-dep'\nRequire stack:\n- " + filepath.Join(dir, "i.js") + "\n"})
			loop(&rules.Target{Lang: "node", Cmd: []string{"npm", "start"}, Runner: run}, checks.Options{})
			if len(s.Asked) != 1 || !strings.Contains(s.Asked[0], "Apply it") {
				t.Errorf("questions: %q", s.Asked)
			}
			if _, err := os.Stat(filepath.Join(dir, "node_modules", "unbotch-test-dep")); (err == nil) != c.installed {
				t.Errorf("installed: %v, want %v", err == nil, c.installed)
			}
		})
	}
}
