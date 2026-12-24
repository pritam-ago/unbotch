package checks

import (
	"net"
	"runtime"
	"strings"
	"testing"
	"time"
)

// netstat -ano on Windows, in German: listeners on every kind of address, and lines that aren't listeners.
func TestNetstatListening(t *testing.T) {
	out := "  Proto  Lokale Adresse  Remoteadresse  Status  PID\r\n" +
		"  TCP    0.0.0.0:5000      0.0.0.0:0       ABHÖREN    11\r\n" +
		"  TCP    127.0.0.1:5001    0.0.0.0:0       ABHÖREN    12\r\n" +
		"  TCP    [::]:5002         [::]:0          ABHÖREN    13\r\n" +
		"  TCP    [::1]:5003        [::]:0          ABHÖREN    14\r\n" +
		"  TCP    127.0.0.1:5004    127.0.0.1:5001  HERGESTELLT  15\r\n" +
		"  UDP    0.0.0.0:5005      *:*                        16\r\n"
	got := netstatListening(out)
	want := map[int]int{5000: 11, 5001: 12, 5002: 13, 5003: 14}
	if len(got) != len(want) {
		t.Errorf("got %v, want %v", got, want)
	}
	for p, pid := range want {
		if got[p] != pid {
			t.Errorf("port %d: got PID %d, want %d", p, got[p], pid)
		}
	}
}

func TestBindErr(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	if BindErr(p) == nil {
		t.Errorf("port %d is held on 127.0.0.1, but bindErr says it's free", p)
	}
	l.Close()
	time.Sleep(100 * time.Millisecond)
	if err := BindErr(p); err != nil {
		t.Errorf("port %d is free again: %v", p, err)
	}
	if runtime.GOOS != "windows" {
		return
	}
	// A range Windows reserved has no listener, so only the bind can find it.
	out, _ := Quiet(5*time.Second, nil, "netsh", "interface", "ipv4", "show", "excludedportrange", "protocol=tcp")
	m := Find(`(?m)^\s*(\d+)\s+\d+`, out)
	if m == nil {
		t.Log("no port range is reserved on this machine, so that part can't be checked here")
		return
	}
	r := Atoi(m[1])
	ns, _ := Quiet(5*time.Second, nil, "netstat", "-ano")
	if _, busy := netstatListening(ns)[r]; !busy && BindErr(r) == nil {
		t.Errorf("port %d is in a reserved range, but bindErr says it's free", r)
	}
}

// When the tool that finds a port's owner can't run, unbotch doesn't know who has the port:
// it mustn't say that nobody does.
func TestPortOwnerCouldntCheck(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("on Linux the owner comes from /proc, not a tool")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	t.Setenv("PATH", t.TempDir()) // no netstat, no lsof
	d := ExplainPort(l.Addr().(*net.TCPAddr).Port, nil)
	s := portText(d)
	if strings.Contains(s, "no process is listening") || !strings.Contains(s, "couldn't find out which program has it") {
		t.Errorf("unknown owner told as no owner:\n%s", s)
	}
}

// portText is all a diagnosis says, without its fixes.
func portText(d *Diagnosis) string {
	return d.Cause + "\n" + strings.Join(append(d.Checks, d.Advice...), "\n")
}
