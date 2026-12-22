package main

import (
	"os"
	"path/filepath"
	"strconv"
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

func TestUpChecks(t *testing.T) {
	busyPort := busy(t)
	free := freeTestPort(t)
	dbPort := freeTestPort(t) // nothing answers here: the "database" is down
	dir := setup(t, map[string]string{"api/.env.example": "API_KEY=changeme\n", "web/.env.example": "X=1\n", "web/.env": "X=mine\n"})
	part := func(name, run string, port int, needs ...string) *upPart {
		return &upPart{Part: &Part{Name: name, Folder: name, Run: run, Port: port, Needs: needs}, kind: partKind(&Part{Run: run}), dir: filepath.Join(dir, name)}
	}
	old := servicePort["postgres"]
	servicePort["postgres"] = strconv.Itoa(dbPort)
	defer func() { servicePort["postgres"] = old }()

	withInput(t, "y\n")
	taken := map[int]string{}
	if stop := checkPart(part("api", "go run .", free, "postgres"), taken); stop != "" {
		t.Errorf("api should start: %s", stop)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "api", ".env")); string(b) != "API_KEY=changeme\n" {
		t.Errorf(".env from .env.example: %q", b)
	}
	if stop := checkPart(part("web", "npm run dev", free), taken); !strings.Contains(stop, "api wants port "+strconv.Itoa(free)+" too") {
		t.Errorf("two parts on one port: %q", stop)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "web", ".env")); string(b) != "X=mine\n" {
		t.Errorf(".env was overwritten: %q", b)
	}
	if stop := checkPart(part("worker", "go run .", busyPort), taken); !strings.Contains(stop, "port "+strconv.Itoa(busyPort)+" is busy") {
		t.Errorf("busy port: %q", stop)
	}
	if stop := checkPart(part("tool", "nosuchtool-xyz serve", 0), taken); !strings.Contains(stop, "nosuchtool-xyz isn't installed") {
		t.Errorf("missing tool: %q", stop)
	}
}

// What a database that isn't answering gets told: how to start it, nothing started.
func TestHowToStart(t *testing.T) {
	dir := setup(t, map[string]string{"docker-compose.yml": "services:\n  db:\n    image: postgres:16\n    ports:\n      - \"5432:5432\"\n"})
	if h := howToStart(dir, "postgres"); !strings.Contains(h, "docker compose up -d db") {
		t.Errorf("with a compose file: %q", h)
	}
	if h := howToStart(t.TempDir(), "postgres"); h == "" || strings.Contains(h, "docker compose") {
		t.Errorf("without one: %q", h)
	}
}
