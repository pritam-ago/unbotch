package run

import (
	"strings"
	"testing"
)

func TestTestCommand(t *testing.T) {
	for cmd, want := range map[string]bool{
		"npm test": true, "npm run test:e2e": true, "npx playwright test": true, "go test ./...": true, "pytest": true, "npm run build": true,
		"python -m unittest": true, "bash scripts/test.sh": true, "npm run dev": false, "node build/index.js": false, "node server.js": false, "python latest.py": false, "go run .": false,
	} {
		if got := testCommand(strings.Fields(cmd)); got != want {
			t.Errorf("%s: got %v", cmd, got)
		}
	}
	if testCommand([]string{"bash", "-c", "npm ci && npm run dev"}) || !testCommand([]string{"bash", "-c", "cd web && npm test"}) {
		t.Error("a script is what its last command is")
	}
}
