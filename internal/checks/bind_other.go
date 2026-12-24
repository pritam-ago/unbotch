//go:build !windows

package checks

import (
	"net"
	"strconv"
)

// listeners is only needed on Windows; elsewhere trying the port says it all.
type listeners struct{}

func systemListeners() listeners { return listeners{} }

func (listeners) bindErr(port int) error {
	for _, h := range []string{"127.0.0.1", ""} {
		l, err := net.Listen("tcp", net.JoinHostPort(h, strconv.Itoa(port)))
		if err != nil {
			return err
		}
		l.Close()
	}
	return nil
}
