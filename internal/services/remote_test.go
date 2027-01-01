package services

import (
	"context"
	"errors"
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

func TestRemoteState(t *testing.T) {
	timeout := &net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}
	refused := &net.OpError{Op: "dial", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}}
	dns := &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "x.invalid", IsNotFound: true}}
	for err, want := range map[error]string{nil: "", timeout: "no answer", refused: "refused", dns: "the name doesn't exist",
		context.DeadlineExceeded: "no answer", errors.New("network is unreachable"): "can't reach it"} {
		if got := dialState(err); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
	testkit.NoSuchHost(t)
	if s := remoteState("no-such-host.invalid", 6379); s != "the name doesn't exist" {
		t.Errorf("an .invalid name: %q", s)
	}
	if s := remoteState("127.0.0.1", testkit.FreePort(t)); s != "refused" {
		t.Errorf("a closed port: %q", s)
	}
}
