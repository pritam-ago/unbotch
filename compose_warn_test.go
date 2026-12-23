package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// A compose file with the obsolete "version:" line makes Compose print a warning on stderr for
// every command. With no containers yet, unbotch must start the service: the warning is never
// an answer, like a container's id.
func TestComposeWarningIsNotAContainer(t *testing.T) {
	state := fakeDocker(t)
	have := freeTestPort(t)
	parts := shopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(have)+"\n",
		map[string]string{"docker-compose.yml": "version: '3'\n" + keepCompose(have)})
	typed(t, key("y\n"))
	out := captureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if strings.Contains(out, "already exists") || !strings.Contains(out, "cache is ready") {
		t.Errorf("nothing exists, so it starts:\n%s\n%s", out, dockerCalls(t, state))
	}
	if fakeRead(state, filepath.Base(parts[0].root)+"-cache-1") != "exited 0" {
		t.Errorf("started, then stopped at the end:\n%s", dockerCalls(t, state))
	}
}

// An existing container that publishes no port: one plain sentence, and one way on, not an
// "Either:" with a single choice.
func TestExistingWithoutPortWording(t *testing.T) {
	state := fakeDocker(t)
	have, want := freeTestPort(t), freeTestPort(t)
	parts := shopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(want)+"\n", map[string]string{"docker-compose.yml": keepCompose(have)})
	fakeExisting(state, filepath.Base(parts[0].root)+"-cache-1", "exited 0", 0, 0, "kept")
	typed(t, key("y\n"))
	out := captureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if !strings.Contains(out, "cache already exists, but publishes no port, and the app expects it on port "+strconv.Itoa(want)) {
		t.Errorf("plain wording:\n%s", out)
	}
	if strings.Contains(out, "Either:") || strings.Contains(out, "- or ") || strings.Contains(out, "exists publishes") {
		t.Errorf("one way on, said as one:\n%s", out)
	}
}
