package checks

import (
	"fmt"
	"net"
	"strconv"
	"syscall"
	"time"
)

// listeners is the system's list of listening TCP ports, with their PIDs.
type listeners map[int]int

func systemListeners() listeners {
	out, err := Quiet(5*time.Second, nil, "netstat", "-ano")
	if err != nil {
		return nil // the bind below still finds most of it
	}
	return netstatListening(out)
}

// BindErr checks port without listening on it. Listening on all addresses, even for a moment,
// makes Windows Firewall ask the user to allow unbotch on the network.
func (l listeners) bindErr(port int) error {
	if pid, ok := l[port]; ok {
		return fmt.Errorf("port %d is in use: PID %d is listening on it", port, pid)
	}
	// Without netstat's list (nil), a bind can succeed on a port a program holds on 127.0.0.1
	// only: whether something answers there is still known.
	if l == nil && Listening(net.JoinHostPort("127.0.0.1", strconv.Itoa(port))) {
		return fmt.Errorf("port %d is in use: something answers on it", port)
	}
	// Binding without listen finds ranges Windows reserved, and ports held for exclusive use.
	for _, a := range []struct {
		family int
		addr   syscall.Sockaddr
	}{{syscall.AF_INET, &syscall.SockaddrInet4{Port: port}}, {syscall.AF_INET6, &syscall.SockaddrInet6{Port: port}}} {
		s, err := syscall.Socket(a.family, syscall.SOCK_STREAM, syscall.IPPROTO_TCP)
		if err != nil {
			continue // no IPv6 on this machine
		}
		err = syscall.Bind(s, a.addr)
		syscall.Closesocket(s)
		if err != nil {
			return fmt.Errorf("bind :%d: %w", port, err)
		}
	}
	return nil
}
