package main

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Create React App's test step (and jest's, vitest's) is planned only when there are tests:
// with none, "No tests found" fails it for nothing.
func TestTestStepOnlyWithTests(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"CRA, no tests (seen on two real projects)", map[string]string{}, ""},
		{"CRA, a test", map[string]string{"src/App.test.js": "test('x', () => {})\n"}, "npm test"},
		{"CRA, a test folder", map[string]string{"src/__tests__/app.js": "test('x', () => {})\n"}, "npm test"},
		{"a test only in node_modules", map[string]string{"node_modules/x/a.test.js": "\n"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"package.json": `{"name":"web","scripts":{"start":"react-scripts start","test":"react-scripts test"},"dependencies":{"react-scripts":"5"}}`,
				"src/index.js": "\n"}
			for k, v := range c.files {
				files[k] = v
			}
			pl := scanProject(testkit.Setup(t, files))
			if got := pl.Parts[0].Test; got != c.want {
				t.Errorf("test %q, want %q", got, c.want)
			}
		})
	}
}

// nodemon's own line about what it starts isn't the program's advice; real advice still is.
func TestNodemonLineIsNotAdvice(t *testing.T) {
	if got := programSuggests("[BACKEND] [nodemon] starting `npx tsx server.ts`\n[nodemon] watching path(s): *.*\n"); len(got) != 0 {
		t.Errorf("nodemon's own lines: %q", got)
	}
	if got := programSuggests("Is MongoDB running? `docker compose up -d` starts one locally.\n"); strings.Join(got, "") != "docker compose up -d" {
		t.Errorf("real advice: %q", got)
	}
}
