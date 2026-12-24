package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/services"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// A port that's only the service's usual one is said as that, with why: never "the app
// expects" (kerkerker: its MONGODB_URI is empty, and the plan only knows it uses mongodb).
// Checked on the messages themselves, so a database already on this machine's 27017 can't
// change what's tested.
func TestUsualPortSaidAsUsual(t *testing.T) {
	pub := 27018
	root := testkit.Setup(t, map[string]string{
		"api/.env":           "MONGODB_URI=\n",
		"api/package.json":   `{"name":"api","dependencies":{"mongodb":"6"}}`,
		"docker-compose.yml": "services:\n  mongodb:\n    image: mongo:7\n    ports:\n      - \"" + strconv.Itoa(pub) + ":27017\"\n"})
	p := &plan.UpPart{Part: &plan.Part{Name: "api", Folder: "api", Run: "node a.js", Needs: []string{"mongodb"}}, Kind: "node", Dir: filepath.Join(root, "api"), Root: root}
	ns := plan.NeedsOf(p, []*plan.UpPart{p})
	if len(ns) != 1 || !ns[0].Usual {
		t.Fatalf("mongodb with no port named is its usual port: %+v", ns)
	}
	f := filepath.Join(root, "docker-compose.yml")
	var out []string
	out = append(out, services.UnreachableNote(root, f, plan.ReadCompose(f)[0], ns[0]), notAnswering(ns[0]))
	out = append(out, services.PortMismatches(root, "api", ns)...)
	s := strings.Join(out, "\n")
	if strings.Contains(s, "expects MongoDB on port 27017") || strings.Contains(s, "expects 27017") || strings.Contains(s, "(RUN.md)") {
		t.Errorf("a guess said as a fact:\n%s", s)
	}
	if !strings.Contains(s, "usual port") || !strings.Contains(s, "nothing in its settings names") {
		t.Errorf("say it's the usual port, and why:\n%s", s)
	}
}
