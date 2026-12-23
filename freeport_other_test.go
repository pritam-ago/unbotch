//go:build !windows

package main

import (
	"net"
	"strconv"
	"testing"
)

// A port held on the machine's network address, as an outbound connection holds its local port,
// still lets 127.0.0.1 listen, but not unbotch's check, which opens it on every address. So a
// test port must be picked free on every address: picked on 127.0.0.1 alone, it was once taken
// this way on a macOS runner, and two tests saw "busy, but no process is listening".
func TestTestPortsAreFreeOnEveryAddress(t *testing.T) {
	var ip net.IP
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			ip = n.IP
			break
		}
	}
	if ip == nil {
		t.Skip("no network address besides loopback")
	}
	held, err := net.Listen("tcp", net.JoinHostPort(ip.String(), "0"))
	if err != nil {
		t.Skip(err)
	}
	defer held.Close()
	p := strconv.Itoa(held.Addr().(*net.TCPAddr).Port)
	if l, err := net.Listen("tcp", "127.0.0.1:"+p); err == nil {
		l.Close() // what freeTestPort used to check: it looks free
	} else {
		t.Skipf("this system refuses 127.0.0.1 too: %v", err)
	}
	if bindErr(held.Addr().(*net.TCPAddr).Port) == nil {
		t.Errorf("unbotch's check should see port %s busy", p)
	}
	if l, err := net.Listen("tcp", testPortAddr+p); err == nil {
		l.Close()
		t.Errorf("picking test ports on %q would hand out port %s, which unbotch sees busy", testPortAddr, p)
	}
}
