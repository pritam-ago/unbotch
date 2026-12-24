package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/services"
	"github.com/pritam-ago/unbotch/internal/term"
)

// waitLimit is how long a part waits for the parts it comes after. UNBOTCH_WAIT_LIMIT changes
// it, for tests.
var waitLimit = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("UNBOTCH_WAIT_LIMIT")); err == nil {
		return d
	}
	return 60 * time.Second
}()

// running is a part unbotch up has started, or is about to.
type running struct {
	*plan.UpPart
	c       *exec.Cmd
	stdin   io.WriteCloser
	ready   chan struct{} // closed when its port answers (see watchReady)
	started chan struct{} // closed when it got past its waits and started
	stopped chan struct{} // closed when it ended, or won't start
	code    int

	mu      sync.Mutex
	lastErr string // the last line of its output that looks like an error
	dbLine  string // the first line saying its database isn't connected, and why
	dbWhy   string
	dbTold  bool
}

// errorLine marks output that looks like an error, for "its last error".
var errorLine = regexp.MustCompile(`(?i)\berror\b|exception|\bfailed\b|\bfatal\b|refused|cannot |can't |not found|\bEADDR|\bENO`)

// slowPort is how long a part's port may take to open before unbotch up says so.
// UNBOTCH_SLOW_PORT changes it, for tests.
var slowPort = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("UNBOTCH_SLOW_PORT")); err == nil {
		return d
	}
	return 20 * time.Second
}()

// labels prints each part's output, one line at a time, as "name | line".
type labels struct {
	mu    sync.Mutex
	width int
}

func (l *labels) line(name, s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	term.Say(term.PartLabel(name, l.width) + term.Dim(" | ") + s) // the program's own line, never recoloured
}

// broker asks the user one question at a time, naming the part that asks.
type broker struct{ mu sync.Mutex }

func (b *broker) ask(part, q string) term.Answer {
	b.mu.Lock()
	defer b.mu.Unlock()
	return term.Questions.Confirm(part + ": " + q)
}

// startParts checks and prepares every part, then runs them, each after the parts it waits
// for. One part failing doesn't stop the others. Ctrl+C stops them all.
func startParts(parts []*plan.UpPart, o checks.Options) int {
	if err := stopWithMe(); err != nil {
		term.Say(term.Yellow("unbotch up: ") + "if unbotch is killed, its programs may keep running: " + err.Error())
	}
	runs := map[string]*running{}
	taken := map[int]string{}
	var order []*running
	lab := &labels{}
	for _, p := range parts {
		r := &running{UpPart: p, ready: make(chan struct{}), started: make(chan struct{}), stopped: make(chan struct{})}
		runs[p.Name], order = r, append(order, r)
		lab.width = max(lab.width, len(p.Name))
		if why := checkPart(p, parts, taken); why != "" {
			plan.UpSay(p, "check", term.Red(why))
			r.fail(1)
			continue
		}
		plan.UpSay(p, "check", checkSummary(p.Warnings))
	}
	// Ctrl+C is caught from here on. Until the parts run, it stops the services this run
	// started, even half started, and ends unbotch up.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	svc := services.NewSvcRun()
	defer func() { services.StopServices(svc.Recorded()) }()
	setupDone, handedOver := make(chan struct{}), make(chan struct{})
	go func() {
		select {
		case s := <-sig:
			term.Say(term.Bold("\nunbotch up: ") + "stopping")
			svc.Interrupt(s != os.Interrupt)
			term.Say(term.Bold("unbotch up: ") + "everything stopped")
			os.Exit(0)
		case <-setupDone:
			close(handedOver)
		}
	}()
	if len(parts) > 0 && parts[0].Root != "" {
		root := parts[0].Root
		svc.StartServices(root, filepath.Base(root), parts)
	}
	for _, r := range order {
		if svc.IsStopping() {
			break
		}
		if !r.isStopped() && !preparePart(r.UpPart) {
			r.fail(1)
		}
	}
	close(setupDone)
	<-handedOver // if Ctrl+C came first, unbotch up ends there

	quit := make(chan struct{})
	brk := &broker{}
	for _, r := range order {
		if !r.isStopped() {
			go r.start(runs, o, lab, brk, quit)
		}
	}
	all := make(chan struct{})
	go func() {
		for _, r := range order {
			<-r.stopped
		}
		close(all)
	}()
	select {
	case <-all:
	case s := <-sig:
		close(quit)
		term.Say(term.Bold("\nunbotch up: ") + "stopping every part")
		var wg sync.WaitGroup
		for _, r := range order {
			if r.c != nil && r.c.Process != nil {
				wg.Add(1)
				go func(r *running) { defer wg.Done(); r.stop(s != os.Interrupt) }(r)
			}
		}
		wg.Wait()
		<-all
		term.Say(term.Bold("unbotch up: ") + "everything stopped")
		return 0
	}
	code := 0
	for _, r := range order {
		if r.code != 0 {
			code = 1
		}
	}
	return code
}

func (r *running) isStopped() bool {
	select {
	case <-r.stopped:
		return true
	default:
		return false
	}
}

func (r *running) fail(code int) {
	r.code = code
	close(r.stopped)
}

// start waits for the parts r comes after, then runs it and follows it until it ends.
func (r *running) start(runs map[string]*running, o checks.Options, lab *labels, brk *broker, quit <-chan struct{}) {
	for _, a := range r.After {
		dep := runs[a]
		if dep == nil {
			continue // not part of this run
		}
		if !dep.isReadyOrWait(r, quit) {
			if !isClosed(quit) {
				plan.UpSay(r.UpPart, "skipped", term.Red(a+" stopped, so "+r.Name+" isn't started"))
			}
			r.fail(1)
			return
		}
	}
	if isClosed(quit) {
		r.fail(0)
		return
	}
	plan.UpSay(r.UpPart, "run", r.Run)
	c := childUnbotch(r.UpPart, o)
	c.Env = append(c.Env, "UNBOTCH_ASK=parent")
	stdin, _ := c.StdinPipe()
	stdout, _ := c.StdoutPipe()
	stderr, _ := c.StderrPipe()
	started := watchParent(c)
	if err := c.Start(); err != nil {
		plan.UpSay(r.UpPart, "run", term.Red("couldn't start: ")+err.Error())
		r.fail(1)
		return
	}
	started()
	r.c, r.stdin = c, stdin
	close(r.started)
	var pumps sync.WaitGroup
	pumps.Add(2)
	go func() { defer pumps.Done(); r.pump(stdout, lab, brk) }()
	go func() { defer pumps.Done(); r.pump(stderr, lab, brk) }()
	go r.watchReady()
	pumps.Wait()
	r.code = exitCode(c.Wait())
	if !isClosed(quit) {
		msg := fmt.Sprintf("exit %d", r.code)
		if r.code != 0 && r.othersGoOn(runs) {
			msg = term.Red(msg + ". The other parts keep running")
		} else if r.code != 0 {
			msg = term.Red(msg)
		}
		plan.UpSay(r.UpPart, "stopped", msg)
	}
	close(r.stopped)
}

// othersGoOn says whether another part is still running, or will still start, now r stopped.
// One that hasn't started and waits for r, even through another part, won't.
func (r *running) othersGoOn(runs map[string]*running) bool {
	for _, o := range runs {
		if o != r && !o.isStopped() && (isClosed(o.started) || isClosed(r.ready) || !o.waitsFor(r.Name, runs, map[string]bool{})) {
			return true
		}
	}
	return false
}

// waitsFor says whether r comes after the part called name, directly or through others.
func (r *running) waitsFor(name string, runs map[string]*running, seen map[string]bool) bool {
	for _, a := range r.After {
		if a == name {
			return true
		}
		if dep := runs[a]; dep != nil && !seen[a] {
			seen[a] = true
			if dep.waitsFor(name, runs, seen) {
				return true
			}
		}
	}
	return false
}

// isReadyOrWait waits for r to be ready, for up to waitLimit, telling waiter what it waits for.
// It returns false if r stopped, or unbotch up is stopping.
func (r *running) isReadyOrWait(waiter *running, quit <-chan struct{}) bool {
	plan.UpSay(waiter.UpPart, "wait", "for "+r.Name)
	select {
	case <-r.ready:
		return true
	case <-r.stopped:
		return false
	case <-quit:
		return false
	case <-time.After(waitLimit):
		plan.UpSay(waiter.UpPart, "wait", term.Yellow(fmt.Sprintf("%s still isn't ready after %s (port %d doesn't answer). Starting %s anyway",
			r.Name, waitLimit, r.Port, waiter.Name)))
		return true
	}
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// pump prints a part's output with its label, and passes its questions to the broker.
func (r *running) pump(rd io.Reader, lab *labels, brk *broker) {
	sc := bufio.NewScanner(rd)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if q, ok := strings.CutPrefix(line, term.AskMark); ok {
			reply := map[term.Answer]string{term.Yes: "y", term.No: "n", term.NoOne: "-"}[brk.ask(r.Name, q)]
			fmt.Fprintln(r.stdin, reply)
			continue
		}
		if errorLine.MatchString(line) {
			r.mu.Lock()
			r.lastErr = strings.TrimSpace(line)
			r.mu.Unlock()
		}
		lab.line(r.Name, line)
		if why := rules.DbWhy(line); why != "" {
			r.mu.Lock()
			if r.dbLine == "" {
				r.dbLine, r.dbWhy = line, why
			}
			r.mu.Unlock()
			if isClosed(r.ready) {
				r.tellDB()
			}
		}
	}
}

// noPortReady is how long a part without a port must keep running to count as ready.
var noPortReady = 3 * time.Second

// watchReady closes ready when the part's port answers. A part without a port is ready once
// its own program has kept running for noPortReady: one that crashes at once isn't. The time
// before its program starts, while go run compiles it say, doesn't count.
func (r *running) watchReady() {
	if r.Port == 0 {
		for !programRunning(r.c.Process.Pid) {
			select {
			case <-r.stopped:
				return
			case <-time.After(250 * time.Millisecond):
			}
		}
		select {
		case <-r.stopped:
		case <-time.After(noPortReady):
			close(r.ready)
		}
		return
	}
	var start time.Time // when its own program started: building it doesn't count
	told := false
	for {
		if start.IsZero() && programRunning(r.c.Process.Pid) {
			start = time.Now()
		}
		if !told && !start.IsZero() && time.Since(start) >= slowPort {
			told = true
			r.mu.Lock()
			last := r.lastErr
			r.mu.Unlock()
			msg := "no error in its output so far"
			if last != "" {
				msg = "last error: " + last
			}
			plan.UpSay(r.UpPart, "wait", term.Yellow(fmt.Sprintf("port %d hasn't opened after %s of running; ", r.Port, slowPort))+msg)
		}
		if checks.Listening(fmt.Sprintf("127.0.0.1:%d", r.Port)) || checks.Listening(fmt.Sprintf("[::1]:%d", r.Port)) {
			plan.UpSay(r.UpPart, "ready", term.Green(fmt.Sprintf("http://localhost:%d", r.Port)))
			close(r.ready)
			r.tellDB() // the port answering isn't enough
			return
		}
		select {
		case <-r.stopped:
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// notTheProgram are the processes that start a part's program, or build it, but aren't it.
var notTheProgram = map[string]bool{"unbotch": true, "cmd": true, "conhost": true, "sh": true, "bash": true,
	"dash": true, "zsh": true, "go": true, "compile": true, "link": true, "asm": true, "cgo": true, "vet": true,
	"gcc": true, "cc": true, "cc1": true, "collect2": true, "ld": true, "as": true}

// programRunning says whether root's tree holds the part's own program yet: a process that
// isn't unbotch, a shell, or a build tool.
func programRunning(root int) bool {
	tree, names := checks.ProcTreeNames(root)
	self, _ := os.Executable()
	for pid := range tree {
		n := checks.ToolName(names[pid])
		if n != "" && !notTheProgram[n] && n != checks.ToolName(self) {
			return true
		}
	}
	return false
}

// stop ends a part: see stopChild.
func (r *running) stop(now bool) {
	exited := make(chan error, 1)
	go func() { <-r.stopped; exited <- nil }()
	stopChild(r.c, exited, now)
}

// tellDB says, once, that a ready part is running without its database, and why.
func (r *running) tellDB() {
	r.mu.Lock()
	line, why, told := r.dbLine, r.dbWhy, r.dbTold
	if line != "" {
		r.dbTold = true
	}
	r.mu.Unlock()
	if line != "" && !told {
		plan.UpSay(r.UpPart, "ready", rules.DbNote(why, line))
	}
}
