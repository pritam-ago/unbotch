package services

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// portCompose: cache listens on 7000 inside its container, published on the app's port; it
// depends on helperdb, a redis on --port 7000 that the app never talks to.
func portCompose(app int) string {
	return "services:\n" +
		"  helperdb:\n    image: redis:7\n    command: [\"redis-server\", \"--port\", \"7000\"]\n" +
		"  cache:\n    image: redis:7\n    command: [\"redis-server\", \"--port\", \"7000\"]\n    ports:\n      - \"" + strconv.Itoa(app) + ":7000\"\n" +
		"    depends_on:\n      - helperdb\n"
}

// A service listening on another port inside its container is asked on that port, from the
// compose file; a dependency the app doesn't use holds nothing up.
func TestComposeReadyOnTheContainersOwnPort(t *testing.T) {
	fakeDocker(t)
	old := serviceWait
	serviceWait = 15 * time.Second
	defer func() { serviceWait = old }()
	app := testkit.FreePort(t)
	parts := upkit.ShopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(app)+"\n", map[string]string{"docker-compose.yml": portCompose(app)})
	upkit.Typed(t, upkit.Key("y\n"))
	start := time.Now()
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %s: something waited for a check that can't pass", took.Round(time.Second))
	}
	if !strings.Contains(out, "cache is ready") || strings.Contains(out, "isn't ready") || strings.Contains(out, "waiting for helperdb") {
		t.Errorf("cache ready, asked on 7000; helperdb not waited on:\n%s", out)
	}
}

// The port asked inside a container follows the compose file, for each kind unbotch pings.
func TestReadyCommandPort(t *testing.T) {
	for kind, want := range map[string]string{"redis": "-p 7000", "mongodb": "--port 7000", "postgres": "-p 7000", "mysql": "-P 7000"} {
		if got := strings.Join(readyCommand(kind, 7000), " "); !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", kind, got, want)
		}
	}
	if got := strings.Join(readyCommand("redis", 0), " "); !strings.Contains(got, "-p 6379") {
		t.Errorf("no port given: the usual one: %q", got)
	}
}
