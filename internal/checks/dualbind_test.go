package checks

import (
	"strings"
	"testing"
)

func TestParseHolders(t *testing.T) {
	out := `
Active Connections

  Proto  Local Address          Foreign Address        State           PID
  TCP    0.0.0.0:27017          0.0.0.0:0              LISTENING       5120
  TCP    127.0.0.1:27017        0.0.0.0:0              LISTENING       4480
  TCP    127.0.0.1:27017        127.0.0.1:50211        ESTABLISHED     4480
  TCP    [::]:27017             [::]:0                 LISTENING       5120
  TCP    0.0.0.0:270170         0.0.0.0:0              LISTENING       9
  UDP    0.0.0.0:27017          *:*                                    77
`
	hs := parseHolders(out, 27017)
	if len(hs) != 3 {
		t.Fatalf("three listening sockets on 27017: %+v", hs)
	}
	if hs[0].addr != "0.0.0.0" || hs[0].pid != 5120 || hs[1].addr != "127.0.0.1" || hs[1].pid != 4480 || hs[2].addr != "::" {
		t.Errorf("%+v", hs)
	}
	names := map[int]string{5120: "com.docker.backend.exe", 4480: "mongod.exe"}
	msg := heldTwice(27017, hs, func(pid int) string { return names[pid] })
	for _, w := range []string{"port 27017", "mongod.exe (PID 4480) on 127.0.0.1", "com.docker.backend.exe (PID 5120) on 0.0.0.0", "reaches mongod.exe"} {
		if !strings.Contains(msg, w) {
			t.Errorf("missing %q in %q", w, msg)
		}
	}
	if msg := heldTwice(27017, hs[:1], nil); msg != "" {
		t.Errorf("one program: quiet: %q", msg)
	}
	if msg := heldTwice(27017, []listener{hs[0], hs[2]}, func(int) string { return "x" }); msg != "" {
		t.Errorf("one program on IPv4 and IPv6: quiet: %q", msg)
	}
}
