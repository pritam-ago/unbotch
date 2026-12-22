package main

import (
	"strings"
	"testing"
)

// A project whose every command would leave a file called "ran" if it ran.
func trapProject(t *testing.T) string {
	touch := `node -e "require('fs').writeFileSync('ran','')"`
	return setup(t, map[string]string{
		"RUN.md": "# Shop\n\n## web\n- folder: web\n- install: npm install\n- run: npm run dev\n- port: 5173\n- after: api\n\n" +
			"## api\n- folder: api\n- install: go mod download\n- setup: " + touch + "\n- build: go build ./...\n- test: go test ./...\n- run: go run .\n- port: 8080\n\n" +
			"## ml\n- folder: ml\n- install: pip install -r requirements.txt\n- run: python serve.py\n",
		"web/package.json": `{"scripts":{"preinstall":"` + strings.ReplaceAll(touch, `"`, `\"`) + `","dev":"vite"}}`,
		"api/go.mod":       "module api\n\ngo 1.22\n",
		"api/main.go":      "package main\n\nimport \"os\"\n\nfunc main() { os.WriteFile(\"ran\", nil, 0o644) }\n",
		"ml/serve.py":      "open('ran', 'w')\n",
	})
}

func TestUpDryRun(t *testing.T) {
	dir := trapProject(t)
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	out, code, _ := runIn(t, dir, "-n", "up")
	for _, w := range []string{"Nothing will run", "api", "web", "go mod download", "go build ./...", "go test ./...", "go run .",
		"ask first", "waits for api", "ml: skipped, unbotch up runs Node and Go parts only"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in:\n%s", w, out)
		}
	}
	if code != 0 || strings.Index(out, "api") > strings.Index(out, "web") {
		t.Errorf("exit %d; api must come before web, which waits for it:\n%s", code, out)
	}
	out, _, _ = runIn(t, dir, "up", "-n", "web")
	if !strings.Contains(out, "npm run dev") || strings.Contains(out, "go run .") {
		t.Errorf("only web:\n%s", out)
	}
	if out, code, _ = runIn(t, dir, "-n", "up", "wbe"); code == 0 || !strings.Contains(out, `no part called "wbe". Did you mean web?`) {
		t.Errorf("unknown part (exit %d):\n%s", code, out)
	}
	for _, f := range []string{"ran", "web/ran", "api/ran", "ml/ran"} {
		if existsIn(dir, ".", f) {
			t.Fatalf("%s: something ran", f)
		}
	}
}
