package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestTerminalAnswers(t *testing.T) {
	term := &terminal{in: strings.NewReader("y\nyes\nn\n\nnope\nY"), tty: true}
	for i, want := range []answer{yes, yes, no, no, no, yes, noOne} {
		if got := term.confirm("go?"); got != want {
			t.Errorf("answer %d: got %v, want %v", i+1, got, want)
		}
	}
	if got := (&terminal{in: strings.NewReader("y\n"), tty: false}).confirm("go?"); got != noOne {
		t.Errorf("without a terminal nobody answers, got %v", got)
	}
}

// counting answers through a real terminal reading input, and counts the questions.
type counting struct {
	term   *terminal
	asked  []string
	waited []string
}

func (c *counting) confirm(q string) answer {
	c.asked = append(c.asked, q)
	return c.term.confirm(q)
}

func (c *counting) wait(msg string) bool {
	c.waited = append(c.waited, msg)
	return c.term.wait(msg)
}

// withInput answers this test's questions from input, as typed at a terminal.
// "" is the end of input: nobody is there to answer.
func withInput(t *testing.T, input string) *counting {
	c := &counting{term: &terminal{in: strings.NewReader(input), tty: true}}
	old := questions
	questions = c
	t.Cleanup(func() { questions = old })
	return c
}

// results gives a runner that returns rs one after another, then success.
func results(rs ...*Result) (func(*Target) *Result, *int) {
	n := 0
	return func(*Target) *Result {
		n++
		if n <= len(rs) {
			return rs[n-1]
		}
		return &Result{}
	}, &n
}

func inDir(t *testing.T, dir string) {
	wd, _ := os.Getwd()
	os.Chdir(dir)
	t.Cleanup(func() { os.Chdir(wd) })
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
			p := freeTestPort(t)
			startPy(t, listenPy, strconv.Itoa(p))
			for i := 0; i < 100 && !listening("127.0.0.1:"+strconv.Itoa(p)); i++ {
				time.Sleep(100 * time.Millisecond)
			}
			inDir(t, setup(t, map[string]string{"s.js": "require('http').createServer().listen(process.env.PORT || " + strconv.Itoa(p) + ")\n"}))
			s := withInput(t, c.input)
			busy := &Result{exit: 1, out: "Error: listen EADDRINUSE: address already in use 127.0.0.1:" + strconv.Itoa(p) + "\n"}
			run, _ := results(busy)
			tg := &Target{Lang: "node", Cmd: []string{"node", "s.js"}, runner: run}
			if code := loop(tg, options{}); code != c.exit {
				t.Errorf("exit %d, want %d", code, c.exit)
			}
			if len(s.asked) != c.asked {
				t.Errorf("asked %d questions, want %d: %q", len(s.asked), c.asked, s.asked)
			}
			time.Sleep(300 * time.Millisecond)
			if stopped := !listening("127.0.0.1:" + strconv.Itoa(p)); stopped != c.stopped {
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
			withInput(t, c.input)
			applied := false
			live := &Diagnosis{Cause: "it couldn't connect to 127.0.0.1:5432", live: true,
				Fixes: []Fix{{Desc: "run it again now that 127.0.0.1:5432 is up", Safe: true, Apply: func() error { applied = true; return nil }}}}
			run, n := results(&Result{exit: 130, interrupted: true, live: live})
			if code := loop(&Target{runner: run}, options{}); code != c.exit || applied != c.applied {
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
	if !has("npm") {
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
			dir := setup(t, map[string]string{"package.json": `{"scripts":{"start":"node i.js"},"dependencies":{"unbotch-test-dep":"file:./dep"}}`,
				"i.js": "require('unbotch-test-dep')\n", "dep/package.json": `{"name":"unbotch-test-dep","version":"1.0.0"}`, "dep/index.js": ""})
			inDir(t, dir)
			s := withInput(t, c.input)
			run, _ := results(&Result{exit: 1, out: "Error: Cannot find module 'unbotch-test-dep'\nRequire stack:\n- " + filepath.Join(dir, "i.js") + "\n"})
			loop(&Target{Lang: "node", Cmd: []string{"npm", "start"}, runner: run}, options{})
			if len(s.asked) != 1 || !strings.Contains(s.asked[0], "Apply it") {
				t.Errorf("questions: %q", s.asked)
			}
			if _, err := os.Stat(filepath.Join(dir, "node_modules", "unbotch-test-dep")); (err == nil) != c.installed {
				t.Errorf("installed: %v, want %v", err == nil, c.installed)
			}
		})
	}
}

// A child unbotch run by unbotch up asks through it: a marked line on stderr, the answer on stdin.
func TestParentAsker(t *testing.T) {
	var sent strings.Builder
	a := &parentAsker{r: bufio.NewReader(strings.NewReader("y\nn\n-\n")), w: &sent}
	for i, want := range []answer{yes, no, noOne, noOne} {
		if got := a.confirm("Apply it?"); got != want {
			t.Errorf("answer %d: got %v, want %v", i+1, got, want)
		}
	}
	if !strings.HasPrefix(sent.String(), askMark+"Apply it?\n") {
		t.Errorf("sent %q", sent.String())
	}
}
