package up

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/term"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// A project whose every command would leave a file called "ran" if it ran.
func trapProject(t *testing.T) string {
	touch := `node -e "require('fs').writeFileSync('ran','')"`
	return testkit.Setup(t, map[string]string{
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
	out, code, _ := testkit.RunIn(t, dir, "-n", "up")
	for _, w := range []string{"Nothing will run", "api", "web", "go mod download", "go build ./...", "go test ./...", "go run .",
		"ask first", "waits for api", "ml: skipped, unbotch up runs Node and Go parts only"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in:\n%s", w, out)
		}
	}
	if code != 0 || strings.Index(out, "api") > strings.Index(out, "web") {
		t.Errorf("exit %d; api must come before web, which waits for it:\n%s", code, out)
	}
	out, _, _ = testkit.RunIn(t, dir, "up", "-n", "web")
	if !strings.Contains(out, "npm run dev") || strings.Contains(out, "go run .") {
		t.Errorf("only web:\n%s", out)
	}
	if out, code, _ = testkit.RunIn(t, dir, "-n", "up", "wbe"); code == 0 || !strings.Contains(out, `no part called "wbe". Did you mean web?`) {
		t.Errorf("unknown part (exit %d):\n%s", code, out)
	}
	for _, f := range []string{"ran", "web/ran", "api/ran", "ml/ran"} {
		if plan.ExistsIn(dir, ".", f) {
			t.Fatalf("%s: something ran", f)
		}
	}
}

func TestUpChecks(t *testing.T) {
	busyPort := testkit.Busy(t)
	free := testkit.FreePort(t)
	dbPort := testkit.FreePort(t) // nothing answers here: the "database" is down
	dir := testkit.Setup(t, map[string]string{"api/.env.example": "API_KEY=changeme\n", "web/.env.example": "X=1\n", "web/.env": "X=mine\n"})
	part := func(name, run string, port int, needs ...string) *plan.UpPart {
		return &plan.UpPart{Part: &plan.Part{Name: name, Folder: name, Run: run, Port: port, Needs: needs}, Kind: partKind(&plan.Part{Run: run}), Dir: filepath.Join(dir, name)}
	}
	old := plan.ServicePort["postgres"]
	plan.ServicePort["postgres"] = strconv.Itoa(dbPort)
	defer func() { plan.ServicePort["postgres"] = old }()

	upkit.WithInput(t, "y\n")
	taken := map[int]string{}
	if stop := checkPart(part("api", "go run .", free, "postgres"), nil, taken); stop != "" {
		t.Errorf("api should start: %s", stop)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "api", ".env")); string(b) != "API_KEY=changeme\n" {
		t.Errorf(".env from .env.example: %q", b)
	}
	if stop := checkPart(part("web", "npm run dev", free), nil, taken); !strings.Contains(stop, "api wants port "+strconv.Itoa(free)+" too") {
		t.Errorf("two parts on one port: %q", stop)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "web", ".env")); string(b) != "X=mine\n" {
		t.Errorf(".env was overwritten: %q", b)
	}
	if stop := checkPart(part("worker", "go run .", busyPort), nil, taken); !strings.Contains(stop, "port "+strconv.Itoa(busyPort)+" is busy") {
		t.Errorf("busy port: %q", stop)
	}
	if stop := checkPart(part("tool", "nosuchtool-xyz serve", 0), nil, taken); !strings.Contains(stop, "nosuchtool-xyz isn't installed") {
		t.Errorf("missing tool: %q", stop)
	}
}

func TestUpPrepare(t *testing.T) {
	if !checks.Has("go") {
		t.Skip("go not installed")
	}
	t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	dir := testkit.Setup(t, map[string]string{"go.mod": "module app\n\ngo 1.22\n", "go.sum": "",
		"main.go":      "package main\n\nfunc main() {}\n",
		"main_test.go": "package main\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Fatal(\"broken\") }\n"})
	p := &plan.UpPart{Part: &plan.Part{Name: "app", Folder: ".", Install: "go mod download", Setup: []string{"go version"},
		Build: "go build ./...", Test: "go test ./...", Run: "go run ."}, Kind: "go", Dir: dir}

	if need, why := needsInstall(p); !need {
		t.Errorf("never installed: %s", why)
	}
	q := upkit.WithInput(t, "n\n")
	if !preparePart(p) || len(q.Asked) != 1 {
		t.Errorf("a failing test only warns; setup is asked: %q", q.Asked)
	}
	if need, why := needsInstall(p); need {
		t.Errorf("just installed: %s", why)
	}
	q = upkit.WithInput(t, "y\n")
	preparePart(p)
	q = upkit.WithInput(t, "")
	preparePart(p)
	if len(q.Asked) != 0 {
		t.Errorf("a setup step done once isn't asked again: %q", q.Asked)
	}
	later := time.Now().Add(time.Minute)
	os.Chtimes(filepath.Join(dir, "go.sum"), later, later)
	if need, why := needsInstall(p); !need || !strings.Contains(why, "go.sum") {
		t.Errorf("go.sum changed: %v %s", need, why)
	}
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {\n"), 0o644)
	if preparePart(p) {
		t.Error("a build error stops the part")
	}
}

// A part's port is busy: unbotch up offers what plain unbotch does, and asks every time, even
// with -y. No to both stops the part. When nothing else uses the port, another port comes first
// (the code reads PORT). When another part points at the port, stopping the owner comes first,
// and the warning comes with the second question, the move.
func TestUpBusyPortFixes(t *testing.T) {
	for _, c := range []struct {
		name           string
		pointed        bool // web points at the busy port
		input          string
		asked          int
		moved, stopped bool
	}{
		{"alone: yes to another port", false, "y\n", 1, true, false},
		{"alone: no to moving, yes to stopping", false, "n\ny\n", 2, false, true},
		{"alone: no to both", false, "n\nn\n", 2, false, false},
		{"alone: empty input is no", false, "\n\n", 2, false, false},
		{"alone: end of input stops asking", false, "", 1, false, false},
		{"pointed at: yes to stopping", true, "y\n", 1, false, true},
		{"pointed at: no to stopping, yes to another port", true, "n\ny\n", 2, true, false},
		{"pointed at: no to both", true, "n\nn\n", 2, false, false},
		{"pointed at: empty input is no", true, "\n\n", 2, false, false},
		{"pointed at: end of input stops asking", true, "", 1, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := testkit.FreePort(t)
			ps := strconv.Itoa(p)
			testkit.StartPy(t, testkit.ListenPy, ps)
			for i := 0; i < 100 && !checks.Listening("127.0.0.1:"+ps); i++ {
				time.Sleep(100 * time.Millisecond)
			}
			files := map[string]string{
				"api/main.go":        "package main\n\nimport \"os\"\n\nfunc main() { println(os.Getenv(\"PORT\")) }\n",
				"web/vite.config.js": "export default {}\n",
			}
			if c.pointed {
				files["web/vite.config.js"] = "export default { server: { proxy: { '/api': 'http://localhost:" + ps + "' } } }\n"
			}
			dir := testkit.Setup(t, files)
			api := &plan.UpPart{Part: &plan.Part{Name: "api", Folder: "api", Run: "go run .", Port: p}, Kind: "go", Dir: filepath.Join(dir, "api")}
			web := &plan.UpPart{Part: &plan.Part{Name: "web", Folder: "web", Run: "npm run dev", Port: testkit.FreePort(t)}, Kind: "node", Dir: filepath.Join(dir, "web")}
			q := upkit.WithInput(t, c.input)
			var why string
			out := testkit.CaptureStderr(t, func() { why = checkPart(api, []*plan.UpPart{api, web}, map[int]string{}) })
			if len(q.Asked) != c.asked {
				t.Errorf("asked %d questions, want %d: %q", len(q.Asked), c.asked, q.Asked)
			}
			for _, a := range q.Asked {
				if !strings.HasPrefix(a, "api: ") {
					t.Errorf("the question must name the part: %q", a)
				}
			}
			first := "api: run on port"
			if c.pointed {
				first = "api: stop "
			}
			if len(q.Asked) > 0 && !strings.HasPrefix(q.Asked[0], first) {
				t.Errorf("first question %q, want %q...", q.Asked[0], first)
			}
			warning := strings.Index(out, "web (web/vite.config.js:1) points at port "+ps)
			stopQ, moveQ := strings.Index(out, "api: stop "), strings.Index(out, "api: run on port")
			switch {
			case !c.pointed && warning >= 0:
				t.Errorf("nothing points at the port, so no warning:\n%s", out)
			case c.pointed && c.asked == 2 && !(stopQ < warning && warning < moveQ):
				t.Errorf("the warning comes with the second question, the move:\n%s", out)
			case c.pointed && c.asked == 1 && warning >= 0:
				t.Errorf("the move was never offered, so no warning:\n%s", out)
			}
			moved := api.Port != p
			if moved != c.moved || (moved && !checks.Contains(api.Env, "PORT="+strconv.Itoa(api.Port))) {
				t.Errorf("moved: port %d, env %q; want moved %v", api.Port, api.Env, c.moved)
			}
			time.Sleep(300 * time.Millisecond)
			if stopped := !checks.Listening("127.0.0.1:" + ps); stopped != c.stopped {
				t.Errorf("owner stopped: %v, want %v", stopped, c.stopped)
			}
			if starts := why == ""; starts != (c.moved || c.stopped) {
				t.Errorf("starts: %v (%q)\n%s", starts, why, out)
			}
			if !c.moved && !c.stopped && !strings.Contains(why, "port "+ps+" is busy") {
				t.Errorf("refused: %q", why)
			}
		})
	}
}

// Empty values in .env that .env.example leaves empty too: list the names, never the values,
// wait for Enter, and read .env again. Without a terminal, list them and carry on.
func TestUpEmptyEnvValues(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{
		"api/.env.example": "API_KEY=\nDEBUG=1\nSECRET=\n",
		"web/.env.example": "TOKEN=\n", "web/.env": "TOKEN=\nLOCAL_ONLY=\n",
		"ok/.env.example": "A=\n", "ok/.env": "A=set-already\n",
	})
	part := func(name string) *plan.UpPart {
		return &plan.UpPart{Part: &plan.Part{Name: name, Folder: name, Run: "go run ."}, Kind: "go", Dir: filepath.Join(dir, name)}
	}

	// A new .env from .env.example: the user fills in API_KEY, then presses Enter.
	in := upkit.Typing{func() string { return "y\n" }, func() string {
		os.WriteFile(filepath.Join(dir, "api", ".env"), []byte("API_KEY=sk-typed-in\nDEBUG=1\nSECRET=\n"), 0o600)
		return "\n"
	}}
	q := &upkit.Counting{Term: &term.Terminal{In: &in, Tty: true}}
	old := term.Questions
	term.Questions = q
	defer func() { term.Questions = old }()
	out := testkit.CaptureStderr(t, func() { checkPart(part("api"), nil, map[int]string{}) })
	if len(q.Waited) != 1 || !strings.Contains(q.Waited[0], "API_KEY, SECRET") || !strings.Contains(q.Waited[0], "Enter") {
		t.Errorf("wait for the user to fill in API_KEY and SECRET: %q\n%s", q.Waited, out)
	}
	if strings.Contains(out, "sk-typed-in") || strings.Contains(out, "DEBUG") {
		t.Errorf("names of empty values only, never values:\n%s", out)
	}
	if i := strings.LastIndex(out, "Enter"); i < 0 || !strings.Contains(out[i:], "SECRET") || strings.Contains(out[i:], "API_KEY") {
		t.Errorf("after Enter, .env is read again: only SECRET is still empty:\n%s", out)
	}

	// .env exists: only names empty in both files. Without a terminal: list them, carry on.
	term.Questions = &upkit.Counting{Term: &term.Terminal{In: strings.NewReader(""), Tty: false}}
	var why string
	out = testkit.CaptureStderr(t, func() { why = checkPart(part("web"), nil, map[int]string{}) })
	if why != "" || !strings.Contains(out, "TOKEN") || strings.Contains(out, "LOCAL_ONLY") {
		t.Errorf("list TOKEN and carry on (%q):\n%s", why, out)
	}

	q = &upkit.Counting{Term: &term.Terminal{In: strings.NewReader(""), Tty: true}}
	term.Questions = q
	testkit.CaptureStderr(t, func() { checkPart(part("ok"), nil, map[int]string{}) })
	if len(q.Waited) != 0 {
		t.Errorf("nothing empty, nothing to wait for: %q", q.Waited)
	}
}

func TestDenoPartKind(t *testing.T) {
	if got := partKind(&plan.Part{Run: "deno task dev"}); got != "node" {
		t.Errorf("kind = %q", got)
	}
}
