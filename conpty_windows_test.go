package main

// A real Windows console for tests: unbotch runs inside a pseudo console (ConPTY), as it does in
// a PowerShell window, so its stdin and stderr are console handles, not pipes or typed-in text.

import (
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

var (
	createPseudoConsole       = term.Kernel32.NewProc("CreatePseudoConsole")
	closePseudoConsole        = term.Kernel32.NewProc("ClosePseudoConsole")
	initProcThreadAttrList    = term.Kernel32.NewProc("InitializeProcThreadAttributeList")
	updateProcThreadAttribute = term.Kernel32.NewProc("UpdateProcThreadAttribute")
	deleteProcThreadAttrList  = term.Kernel32.NewProc("DeleteProcThreadAttributeList")
	setConsoleCtrlHandler     = term.Kernel32.NewProc("SetConsoleCtrlHandler")
)

const (
	extendedStartupInfoPresent  = 0x00080000
	createUnicodeEnvironment    = 0x00000400
	procThreadAttrPseudoConsole = 0x00020016
)

type startupInfoEx struct {
	syscall.StartupInfo
	attrs uintptr
}

// console is a program running in its own pseudo console.
type console struct {
	t    *testing.T
	in   *os.File    // what's typed
	out  checks.Tail // what the console shows, escape codes and all
	hpc  uintptr
	proc syscall.Handle
	pid  int
	read chan struct{} // closed when the console's output ends
}

// startConsole runs bin with args in dir, in a new pseudo console, with this process's
// environment changed by env: "NAME=value" sets NAME, a bare "NAME" removes it.
func startConsole(t *testing.T, dir string, env []string, args ...string) *console {
	t.Helper()
	return startConsoleExe(t, testkit.Bin(), dir, env, args...)
}

// startConsoleExe is startConsole for any program.
func startConsoleExe(t *testing.T, exe, dir string, env []string, args ...string) *console {
	t.Helper()
	if err := createPseudoConsole.Find(); err != nil {
		t.Skip("no pseudo console on this Windows: ", err)
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c := &console{t: t, in: inW, read: make(chan struct{})}
	size := uintptr(250) | uintptr(50)<<16 // 250 columns, so lines don't wrap
	if r, _, _ := createPseudoConsole.Call(size, inR.Fd(), outW.Fd(), 0, uintptr(unsafe.Pointer(&c.hpc))); r != 0 {
		t.Fatalf("CreatePseudoConsole: 0x%x", r)
	}
	inR.Close()
	outW.Close()
	go func() { io.Copy(&c.out, outR); outR.Close(); close(c.read) }()

	var n uintptr
	initProcThreadAttrList.Call(0, 1, 0, uintptr(unsafe.Pointer(&n)))
	list := make([]byte, n)
	if r, _, err := initProcThreadAttrList.Call(uintptr(unsafe.Pointer(&list[0])), 1, 0, uintptr(unsafe.Pointer(&n))); r == 0 {
		t.Fatal("InitializeProcThreadAttributeList: ", err)
	}
	defer deleteProcThreadAttrList.Call(uintptr(unsafe.Pointer(&list[0])))
	if r, _, err := updateProcThreadAttribute.Call(uintptr(unsafe.Pointer(&list[0])), 0, procThreadAttrPseudoConsole,
		c.hpc, unsafe.Sizeof(c.hpc), 0, 0); r == 0 {
		t.Fatal("UpdateProcThreadAttribute: ", err)
	}
	si := startupInfoEx{attrs: uintptr(unsafe.Pointer(&list[0]))}
	si.Cb = uint32(unsafe.Sizeof(si))
	// Empty standard handles, so it opens the console's own rather than inheriting this test's
	// redirected ones (microsoft/terminal issue 4380).
	si.Flags = syscall.STARTF_USESTDHANDLES

	cmdLine := syscall.EscapeArg(exe)
	for _, a := range args {
		cmdLine += " " + syscall.EscapeArg(a)
	}
	var block []uint16
	for _, e := range consoleEnv(os.Environ(), env) {
		block = append(block, syscall.StringToUTF16(e)...) // each ends in a 0
	}
	block = append(block, 0)
	// A process started with Ctrl+C ignored passes that on to what it starts, and test runners
	// often are. A shell in a console window has it on: so must what runs here.
	if r, _, err := setConsoleCtrlHandler.Call(0, 0); r == 0 {
		t.Log("couldn't switch Ctrl+C on: ", err)
	}
	var pi syscall.ProcessInformation
	if err := syscall.CreateProcess(nil, syscall.StringToUTF16Ptr(cmdLine), nil, nil, false,
		extendedStartupInfoPresent|createUnicodeEnvironment, &block[0], syscall.StringToUTF16Ptr(dir),
		&si.StartupInfo, &pi); err != nil {
		t.Fatal("CreateProcess: ", err)
	}
	syscall.CloseHandle(pi.Thread)
	c.proc, c.pid = pi.Process, int(pi.ProcessId)
	t.Cleanup(c.close)
	return c
}

// consoleEnv is base changed by env: "NAME=value" replaces NAME, a bare "NAME" removes it. Names
// are matched without case, as Windows does, so a variable is never there twice.
func consoleEnv(base, env []string) []string {
	name := func(e string) string {
		if e == "" {
			return ""
		}
		if i := strings.Index(e[1:], "="); i >= 0 { // "=C:=C:\" style names start with "="
			return strings.ToUpper(e[:i+1])
		}
		return strings.ToUpper(e)
	}
	drop := map[string]bool{}
	for _, e := range env {
		drop[name(e)] = true
	}
	var out []string
	for _, e := range base {
		if e != "" && !drop[name(e)] {
			out = append(out, e)
		}
	}
	for _, e := range env {
		if strings.Contains(e, "=") {
			out = append(out, e)
		}
	}
	return out
}

// close ends whatever still runs in the console, then the console.
func (c *console) close() {
	if c.hpc == 0 {
		return
	}
	for pid := range checks.ProcTree(c.pid) {
		if p, err := os.FindProcess(pid); err == nil && testkit.Alive(pid) {
			p.Kill()
		}
	}
	closePseudoConsole.Call(c.hpc)
	c.hpc = 0
	c.in.Close()
	syscall.CloseHandle(c.proc)
}

// typeKeys types s into the console. Enter is "\r", Ctrl+C is "\x03".
func (c *console) typeKeys(s string) {
	if _, err := c.in.WriteString(s); err != nil {
		c.t.Fatal("typing into the console: ", err)
	}
}

// screen is what the console showed so far, as text.
func (c *console) screen() string {
	b, _ := c.out.Snapshot()
	return plainText(string(b))
}

// waitFor waits up to 90s until the console has shown every one of want, and returns the text.
// It stops waiting once the program has ended and its output is all read.
func (c *console) waitFor(want ...string) string {
	c.t.Helper()
	for i := 0; i < 900; i++ {
		ended := c.ended()
		s := c.screen()
		ok := true
		for _, w := range want {
			ok = ok && strings.Contains(s, w)
		}
		if ok {
			return s
		}
		if ended {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	c.t.Fatalf("the console never showed %q:\n%s", want, c.screen())
	return ""
}

// ended says whether the program has ended, a moment ago, so its last output has arrived.
func (c *console) ended() bool {
	if ev, _ := syscall.WaitForSingleObject(c.proc, 0); ev != syscall.WAIT_OBJECT_0 {
		return false
	}
	time.Sleep(500 * time.Millisecond)
	return true
}

// endsWithin waits up to d for the program to end. It says whether it did.
func (c *console) endsWithin(d time.Duration) bool {
	ev, _ := syscall.WaitForSingleObject(c.proc, uint32(d.Milliseconds()))
	return ev == syscall.WAIT_OBJECT_0
}

// wait waits up to 90s for the program to end, and returns its exit code.
func (c *console) wait() int {
	c.t.Helper()
	if ev, _ := syscall.WaitForSingleObject(c.proc, 90000); ev != syscall.WAIT_OBJECT_0 {
		c.t.Fatalf("still running after 90s:\n%s", c.screen())
	}
	var code uint32
	syscall.GetExitCodeProcess(c.proc, &code)
	return int(code)
}

var (
	cursorRight = regexp.MustCompile("\x1b\\[(\\d*)C")
	escapes     = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z@]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\x1b[()][0-9A-Za-z]|\x1b[=>78]")
	lineMoves   = regexp.MustCompile("\x1b\\[\\d*(?:;\\d*)?[Hf]|\x1b\\[\\d*[EF]")
)

// plainText turns what a console sends, which redraws with escape codes, into its text: a
// cursor moved right becomes spaces, and a jump to another line a new line.
func plainText(s string) string {
	s = cursorRight.ReplaceAllStringFunc(s, func(m string) string {
		n, err := strconv.Atoi(m[2 : len(m)-1])
		if err != nil {
			n = 1
		}
		return strings.Repeat(" ", n)
	})
	s = lineMoves.ReplaceAllString(s, "\n")
	s = escapes.ReplaceAllString(s, "")
	return strings.ReplaceAll(s, "\r", "")
}

// colours says whether the console got colour codes, before plainText took them out: a classic
// colour (31 to 37), or one of 256 or 24-bit ones (38;5;n, 38;2;r;g;b), as the theme picks.
func (c *console) colours() bool {
	b, _ := c.out.Snapshot()
	return regexp.MustCompile("\x1b\\[(?:\\d+;)*(?:3[1-7]|38;5;\\d+|38;2;\\d+;\\d+;\\d+)(?:;\\d+)*m").Match(b)
}
