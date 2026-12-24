package checks

import (
	"testing"
)

// The Windows lookups can't run on other systems, so check their parsers on real-looking output.
func TestWindowsParsers(t *testing.T) {
	ns := "  Proto  Lokale Adresse  Remoteadresse  Status  PID\r\n  TCP    127.0.0.1:6379    0.0.0.0:0    ABHÖREN    4312\r\n  TCP    127.0.0.1:50100   127.0.0.1:6379   HERGESTELLT  99\r\n"
	if p := netstatPID(ns, 6379); p != 4312 {
		t.Error("netstat", p)
	}
	if p := netstatPID(ns, 50100); p != 0 {
		t.Error("a client connection isn't a listener", p)
	}
	if n, s := parseTasklist("\"redis-server.exe\",\"4312\",\"Redis\"\r\n"); n != "redis-server.exe" || s != "Redis" {
		t.Error(n, s)
	}
	if n, s := parseTasklist("\"node.exe\",\"9\",\"N/A\"\r\n"); n != "node.exe" || s != "" {
		t.Error(n, s)
	}
	ex := "Start Port    End Port\n----------    --------\n      1739        1838\n     50000       50059     *\n"
	if r := excludedRange(ex, 1800); r != "1739-1838" {
		t.Error(r)
	}
	if r := excludedRange(ex, 6379); r != "" {
		t.Error(r)
	}
}
