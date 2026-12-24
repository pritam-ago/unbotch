package services

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A compose file with the obsolete "version:" line makes Compose print a warning on stderr for
// every command. With no containers yet, unbotch must start the service: the warning is never
// an answer, like a container's id.
func TestComposeWarningIsNotAContainer(t *testing.T) {
	state := fakeDocker(t)
	have := testkit.FreePort(t)
	parts := upkit.ShopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(have)+"\n",
		map[string]string{"docker-compose.yml": "version: '3'\n" + testkit.KeepCompose(have)})
	upkit.Typed(t, upkit.Key("y\n"))
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
	if strings.Contains(out, "already exists") || !strings.Contains(out, "cache is ready") {
		t.Errorf("nothing exists, so it starts:\n%s\n%s", out, testkit.DockerCalls(t, state))
	}
	if testkit.FakeRead(state, filepath.Base(parts[0].Root)+"-cache-1") != "exited 0" {
		t.Errorf("started, then stopped at the end:\n%s", testkit.DockerCalls(t, state))
	}
}

// An existing container that publishes no port: one plain sentence, and one way on, not an
// "Either:" with a single choice.
func TestExistingWithoutPortWording(t *testing.T) {
	state := fakeDocker(t)
	have, want := testkit.FreePort(t), testkit.FreePort(t)
	parts := upkit.ShopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(want)+"\n", map[string]string{"docker-compose.yml": testkit.KeepCompose(have)})
	testkit.FakeExisting(state, filepath.Base(parts[0].Root)+"-cache-1", "exited 0", 0, 0, "kept")
	upkit.Typed(t, upkit.Key("y\n"))
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
	if !strings.Contains(out, "cache already exists, but publishes no port, and the app expects it on port "+strconv.Itoa(want)) {
		t.Errorf("plain wording:\n%s", out)
	}
	if strings.Contains(out, "Either:") || strings.Contains(out, "- or ") || strings.Contains(out, "exists publishes") {
		t.Errorf("one way on, said as one:\n%s", out)
	}
}
