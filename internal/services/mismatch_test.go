package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// The app and the compose file disagree on MongoDB's port: say so before starting, naming both
// files and lines, and the .env line that would fix it. Nothing is edited.
func TestComposePortMismatch(t *testing.T) {
	root := testkit.Gumbo(t, nil)
	before, _ := os.ReadFile(filepath.Join(root, "docker-compose.yml"))
	ns := plan.FindNeeds(root, "server", []string{"mongodb"}, []int{3000, 5000})
	msgs := PortMismatches(root, "server", ns)
	if len(msgs) != 1 {
		t.Fatalf("one mismatch, for mongodb: %q", msgs)
	}
	for _, w := range []string{"server/.env:2", "27018", "docker-compose.yml:15", "27017", "MONGO_PORT=27018", ".env beside docker-compose.yml"} {
		if !strings.Contains(msgs[0], w) {
			t.Errorf("missing %q in %q", w, msgs[0])
		}
	}
	if after, _ := os.ReadFile(filepath.Join(root, "docker-compose.yml")); string(after) != string(before) || plan.ExistsIn(root, ".", ".env") {
		t.Error("nothing is edited or created")
	}
	// The same project with MONGO_PORT set: quiet.
	os.WriteFile(filepath.Join(root, ".env"), []byte("MONGO_PORT=27018\n"), 0o644)
	if msgs := PortMismatches(root, "server", ns); len(msgs) != 0 {
		t.Errorf("ports agree now: %q", msgs)
	}
}

// What a database that isn't answering gets told: how to start it, nothing started.
func TestHowToStart(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{"docker-compose.yml": "services:\n  db:\n    image: postgres:16\n    ports:\n      - \"5432:5432\"\n"})
	if h := HowToStart(dir, plan.Need{Service: "postgres", Port: 5432}); !strings.Contains(h, "docker compose up -d --no-recreate db") {
		t.Errorf("with a compose file: %q", h)
	}
	if h := HowToStart(t.TempDir(), plan.Need{Service: "postgres", Port: 5432}); h == "" || strings.Contains(h, "docker compose") {
		t.Errorf("without one: %q", h)
	}
}
