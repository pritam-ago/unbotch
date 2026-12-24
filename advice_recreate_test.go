package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// noSilentRecreate fails for any docker command in out that could replace an existing
// container without a warning beside it: "docker compose ... up" must keep what exists
// (--no-recreate), or carry the warning within the next two lines.
func noSilentRecreate(t *testing.T, out string) {
	t.Helper()
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if !strings.Contains(l, "docker compose") && !strings.Contains(l, "docker-compose") {
			continue
		}
		if !strings.Contains(l, " up") || strings.Contains(l, "--no-recreate") {
			continue
		}
		near := strings.Join(lines[i:min(i+3, len(lines))], "\n")
		if !strings.Contains(near, "Warning") {
			t.Errorf("a command that can replace an existing container, with no warning beside it:\n%s\n\nin:\n%s", l, out)
		}
	}
}

// The case from a real machine: cache exists, stopped, on another port, with data and no
// volume. What unbotch up's checks say must never lead to losing it.
func TestCheckAdviceKeepsExistingContainer(t *testing.T) {
	state := testkit.FakeDocker(t)
	have, want := testkit.FreePort(t), testkit.FreePort(t)
	parts := upkit.ShopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(want)+"\n", map[string]string{"docker-compose.yml": testkit.KeepCompose(have)})
	testkit.FakeExisting(state, filepath.Base(parts[0].Root)+"-cache-1", "exited 0", have, 6379, "kept")
	upkit.WithInput(t, "")
	out := testkit.CaptureStderr(t, func() { checkPart(parts[0], parts, map[int]string{}) })
	noSilentRecreate(t, out)
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		near := strings.Join(lines[max(i-3, 0):min(i+3, len(lines))], "\n") // the same message
		if strings.Contains(l, "CACHE_PORT="+strconv.Itoa(want)) && (!strings.Contains(near, "already exists") || !strings.Contains(near, "Warning")) {
			t.Errorf("advice to change CACHE_PORT, which makes Compose replace the existing cache, without saying so:\n%s", l)
		}
	}
	if !strings.Contains(out, "use port "+strconv.Itoa(have)) {
		t.Errorf("the way that keeps the container, using its port in the app, is missing:\n%s", out)
	}
}

// Docker can't be asked: the advice can't know, so it warns anyway.
func TestCheckAdviceWhenDockerCantBeAsked(t *testing.T) {
	testkit.FakeDocker(t)
	t.Setenv("FAKE_DOCKER", "") // the fake docker then fails every call, here and in CI
	have, want := testkit.FreePort(t), testkit.FreePort(t)
	parts := upkit.ShopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(want)+"\n", map[string]string{"docker-compose.yml": testkit.KeepCompose(have)})
	upkit.WithInput(t, "")
	out := testkit.CaptureStderr(t, func() { checkPart(parts[0], parts, map[int]string{}) })
	noSilentRecreate(t, out)
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "CACHE_PORT="+strconv.Itoa(want)) && !strings.Contains(l, "Warning: if cache already exists") {
			t.Errorf("advice to change CACHE_PORT without the warning:\n%s", l)
		}
	}
}
