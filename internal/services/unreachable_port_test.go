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

// The compose file publishes redis on 6399, the app wants 6380: started, the app couldn't reach
// it. unbotch doesn't start it, says why, and gives the .env line that would match.
func TestComposePortTheAppCantReach(t *testing.T) {
	state := fakeDocker(t)
	app, pub := testkit.FreePort(t), testkit.FreePort(t)
	parts := upkit.ShopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(app)+"\n",
		map[string]string{"docker-compose.yml": "services:\n  cache:\n    image: redis:7\n    ports:\n      - \"" + strconv.Itoa(pub) + ":6379\"\n"})
	upkit.Typed(t, upkit.Key("y\n"))
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
	for _, w := range []string{
		"cache publishes port " + strconv.Itoa(pub) + ", but the app expects " + strconv.Itoa(app),
		"so unbotch won't start it",
		"REDIS_URL=redis://127.0.0.1:" + strconv.Itoa(pub),
		"\"" + strconv.Itoa(app) + ":6379\"",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q:\n%s", w, out)
		}
	}
	if b := dockerCallsOrNone(state); strings.Contains(b, "up -d") {
		t.Errorf("started anyway:\n%s", b)
	}
}

// Published nowhere: nothing outside Docker can reach it either.
func TestComposeNoPortTheAppCantReach(t *testing.T) {
	state := fakeDocker(t)
	app := testkit.FreePort(t)
	parts := upkit.ShopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(app)+"\n",
		map[string]string{"docker-compose.yml": "services:\n  cache:\n    image: redis:7\n"})
	upkit.Typed(t, upkit.Key("y\n"))
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
	if !strings.Contains(out, "cache publishes no port") || !strings.Contains(out, "so unbotch won't start it") {
		t.Errorf("say it can't be reached:\n%s", out)
	}
	if b := dockerCallsOrNone(state); strings.Contains(b, "up -d") {
		t.Errorf("started anyway:\n%s", b)
	}
}

func dockerCallsOrNone(state string) string {
	b, _ := os.ReadFile(filepath.Join(state, "calls.log"))
	return string(b)
}
