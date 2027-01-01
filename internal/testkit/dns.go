package testkit

import (
	"context"
	"net"
	"testing"
)

// NoSuchHost makes every name lookup of this test find no such host, by asking a DNS server of
// its own. The machine's may be slow, or answer even for names that don't exist.
func NoSuchHost(t *testing.T) {
	t.Helper()
	server, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		b := make([]byte, 1500)
		for {
			n, from, err := server.ReadFrom(b)
			if err != nil {
				return
			}
			if n < 12 {
				continue
			}
			b[2] |= 0x80 // the question sent back as an answer,
			b[3] = 0x83  // with the code for a name that doesn't exist
			server.WriteTo(b[:n], from)
		}
	}()
	r := net.DefaultResolver
	goOnly, dial := r.PreferGo, r.Dial
	r.PreferGo = true
	r.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", server.LocalAddr().String())
	}
	t.Cleanup(func() {
		r.PreferGo, r.Dial = goOnly, dial
		server.Close()
	})
}
