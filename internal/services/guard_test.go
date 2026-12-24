package services

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// unbotch's own container name, or its volume's, taken by something it didn't make: left alone.
// Its own container, made for another port: left as it is, with the way out.
func TestContainerGuards(t *testing.T) {
	for _, c := range []struct {
		name, want string
		make       func(state string, port int)
	}{
		{"container not made by unbotch", "a container named unbotch-shop-postgres already exists, and unbotch didn't make it: it's left alone",
			func(state string, port int) {
				testkit.FakeExisting(state, "unbotch-shop-postgres", "exited 0", port, 5432, "theirs")
			}},
		{"own container on another port", "unbotch-shop-postgres (made by unbotch before) is on port 5999, but the app now expects",
			func(state string, port int) {
				testkit.FakeExisting(state, "unbotch-shop-postgres", "exited 0", 5999, 5432, "ours")
				os.WriteFile(filepath.Join(state, "containers", "unbotch-shop-postgres.label"), []byte("unbotch"), 0o644)
			}},
		{"volume not made by unbotch", "a volume named unbotch-shop-postgres-data already exists, and unbotch didn't make it",
			func(state string, port int) {
				os.MkdirAll(filepath.Join(state, "volumes"), 0o755)
				os.WriteFile(filepath.Join(state, "volumes", "unbotch-shop-postgres-data"), nil, 0o644)
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			state := fakeDocker(t)
			port := testkit.FreePort(t)
			c.make(state, port)
			parts := upkit.ShopParts(t, "DATABASE_URL=postgres://shop:pw@127.0.0.1:"+strconv.Itoa(port)+"/shop\n", nil)
			upkit.Typed(t, upkit.Key("y\n"))
			out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
			calls := testkit.DockerCalls(t, state)
			if !strings.Contains(out, c.want) {
				t.Errorf("missing %q:\n%s", c.want, out)
			}
			for _, bad := range []string{"run -d", "start unbotch", "volume create", " rm", "stop"} {
				if strings.Contains(calls, bad) {
					t.Errorf("%q ran:\n%s", bad, calls)
				}
			}
			if d := testkit.FakeRead(state, "unbotch-shop-postgres.data"); d != "" && d != map[bool]string{true: "ours", false: "theirs"}[strings.HasPrefix(c.name, "own")] {
				t.Errorf("data changed: %q", d)
			}
		})
	}
}

// A new container gets a volume labelled as unbotch's, so a later run knows it's its own.
func TestNewContainerLabelsItsVolume(t *testing.T) {
	state := fakeDocker(t)
	parts := upkit.ShopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(testkit.FreePort(t))+"\n", nil)
	for i := 0; i < 2; i++ {
		upkit.Typed(t, upkit.Key("y\n"))
		out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
		if !strings.Contains(out, "is ready") {
			t.Fatalf("run %d:\n%s", i, out)
		}
	}
	calls := testkit.DockerCalls(t, state)
	if strings.Count(calls, "volume create --label made-by=unbotch unbotch-shop-redis-data") != 1 || strings.Count(calls, "run -d") != 1 || !strings.Contains(calls, "start unbotch-shop-redis") {
		t.Errorf("made once with a labelled volume, then reused:\n%s", calls)
	}
}
