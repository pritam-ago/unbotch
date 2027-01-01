package run

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// Real output from dev servers that keep running after an error.
var liveErrors = []struct{ name, out, want string }{
	// next dev (Next.js 16.5.3) logs these and keeps serving.
	{"next image host", "⨯ Error: Invalid src prop (https://cdn.example.com/a.png) on `next/image`, hostname \"cdn.example.com\" is not configured under images in your `next.config.js`\nSee more info: https://nextjs.org/docs/messages/next-image-unconfigured-host\n GET / 500 in 292ms\n", "cdn.example.com isn't listed"},
	{"next alias", "⨯ ./app/page.js:3:1\nModule not found: Can't resolve '@/lib/utils'\n", "@/ path alias"},
	{"next fs in the browser", "⨯ ./lib/read.js:1:1\nModule not found: Can't resolve 'fs'\n", `Node's "fs" module`},
	{"nodemon crash", "/app/server.js:3\n    throw new Error('boom')\n    ^\n\nError: boom\n    at Object.<anonymous> (/app/server.js:3:11)\n[nodemon] app crashed - waiting for file changes before starting...\n", "nodemon"},
	{"vite import", "3:14:07 PM [vite] Internal server error: Failed to resolve import \"./Hedaer\" from \"src/App.jsx\". Does the file exist?\n  Plugin: vite:import-analysis\n  File: /app/src/App.jsx:2:19\n", "can't build"},
	{"webpack", "Failed to compile.\n\nModule not found: Error: Can't resolve './Hedaer' in '/app/src'\nERROR in ./src/App.js 5:0-30\n", "can't build"},
	{"tsc watch", "src/index.ts(4,7): error TS2322: Type 'string' is not assignable to type 'number'.\n[3:14:09 PM] Found 1 error. Watching for file changes.\n", "can't build"},
	{"tsc pretty", "src/index.ts:4:7 - error TS2322: Type 'string' is not assignable to type 'number'.\n\n4 const n: number = 'x';\n        ~\n\nFound 1 error. Watching for file changes.\n", "can't build"},
	{"nextjs watcher limit", "Watchpack Error (watcher): Error: ENOSPC: System limit for number of file watchers reached, watch '/app'\n", "watch for changes"},
	{"mongo refused", "MongooseServerSelectionError: connect ECONNREFUSED 127.0.0.1:27017\n    at _handleConnectionErrors (/app/node_modules/mongoose/lib/connection.js:897:11)\n", "27017"},
	{"postgres refused", "Error: connect ECONNREFUSED 127.0.0.1:5432\n    at TCPConnectWrap.afterConnect [as oncomplete] (node:net:1555:16) {\n  errno: -111,\n  code: 'ECONNREFUSED',\n", "5432"},
}

// Healthy output that happens to contain "error" words: nothing may be said.
var liveHealthy = []string{
	"Server listening on port 3000\nGET /api/errors 200 4.123 ms - 2\n",
	"[3:14:09 PM] Found 0 errors. Watching for file changes.\n",
	"error handling middleware registered\nconnected to MongoDB\n",
	"  VITE v5.0.0  ready in 300 ms\n  ➜  Local:   http://localhost:5173/\n",
	"webpack compiled successfully\nNo issues found.\n",
	"[nodemon] restarting due to changes...\n[nodemon] starting `node server.js`\n",
	"warn: retrying in 5s (error count 0)\nINFO errors=0 warnings=0\n",
}

func TestLiveTrigger(t *testing.T) {
	for _, c := range liveErrors {
		if !liveTrigger.MatchString(c.out) {
			t.Errorf("%s: not noticed", c.name)
		}
	}
	for _, h := range liveHealthy {
		if liveTrigger.MatchString(h) {
			t.Errorf("healthy output noticed: %q", h)
		}
	}
}

func TestLiveDiagnosis(t *testing.T) {
	for _, c := range liveErrors {
		d := liveDiagnosis(&rules.Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}, c.out)
		if d == nil || !strings.Contains(d.Cause+strings.Join(d.Checks, " "), c.want) {
			t.Errorf("%s: got %+v, want %q", c.name, d, c.want)
		}
	}
	for _, h := range liveHealthy {
		if d := liveDiagnosis(&rules.Target{Lang: "node"}, h); d != nil {
			t.Errorf("healthy output diagnosed: %q -> %s", h, d.Cause)
		}
	}
}

// A running program with a problem: said once, and the program keeps running.
func TestLiveOnce(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	p := strconv.Itoa(testkit.FreePort(t)) // nothing listens here
	app := "const line = 'Error: connect ECONNREFUSED 127.0.0.1:" + p + "';\n" +
		"let n = 0;\nconst iv = setInterval(() => {\n  console.error(line);\n  if (++n === 4) { clearInterval(iv); console.log('still serving'); }\n}, 700);\n"
	out, code, _ := testkit.RunIn(t, testkit.Setup(t, map[string]string{"app.js": app}), "app.js")
	if code != 0 || strings.Count(out, "While it runs:") != 1 || !strings.Contains(out, "couldn't connect to 127.0.0.1:"+p) || !strings.Contains(out, "still serving") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// Node prints one refused connection over several lines: it is still explained once.
func TestLiveOneErrorOnce(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	p := strconv.Itoa(testkit.FreePort(t))
	for _, host := range []string{"127.0.0.1", "localhost"} {
		app := "require('net').connect(" + p + ", '" + host + "').on('error', e => { console.error(e); setTimeout(() => process.exit(1), 3500) })\n"
		out, _, _ := testkit.RunIn(t, testkit.Setup(t, map[string]string{"app.js": app}), "-n", "app.js")
		if strings.Count(out, "While it runs:") != 1 || !strings.Contains(out, "couldn't connect to ") {
			t.Errorf("%s: want one explanation, with the address:\n%s", host, out)
		}
	}
}

// With -y, a safe fix found while it runs stops our own program, applies the fix and starts it again.
func TestLiveRestart(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	p := strconv.Itoa(testkit.FreePort(t))
	testkit.StartPy(t, testkit.ListenPy, p) // the "database" is up by the time unbotch checks
	for i := 0; i < 100 && !checks.Listening("127.0.0.1:"+p); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	// First run: reports a refused connection and keeps running. Second run: works and exits.
	app := "const fs = require('fs');\nif (fs.existsSync('ran')) { console.log('connected'); process.exit(0); }\n" +
		"fs.writeFileSync('ran', '1');\nconsole.error('Error: connect ECONNREFUSED 127.0.0.1:" + p + "');\nsetTimeout(() => {}, 30000);\n"
	s := time.Now()
	out, code, _ := testkit.RunIn(t, testkit.Setup(t, map[string]string{"app.js": app}), "-y", "app.js")
	if code != 0 || !strings.Contains(out, "connected") || !strings.Contains(out, "Working") || time.Since(s) > 20*time.Second {
		t.Errorf("exit %d after %s\n%s", code, time.Since(s), out)
	}
}

// A fix already applied isn't a reason to stop the program again.
func TestLiveRestartsOnce(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	p := strconv.Itoa(testkit.FreePort(t))
	testkit.StartPy(t, testkit.ListenPy, p)
	for i := 0; i < 100 && !checks.Listening("127.0.0.1:"+p); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	app := "console.error('Error: connect ECONNREFUSED 127.0.0.1:" + p + "');\nsetTimeout(() => console.log('done waiting'), 3000);\n"
	out, code, _ := testkit.RunIn(t, testkit.Setup(t, map[string]string{"app.js": app}), "-y", "app.js")
	if code != 0 || strings.Count(out, "Stopping it to fix") != 1 || !strings.Contains(out, "done waiting") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// Healthy logs full of the word "error", from a program that keeps running: unbotch says nothing.
func TestLiveHealthyIsQuiet(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	app := "const lines = " + strconv.Quote(strings.Join(liveHealthy, "")) + ".split('\\n');\n" +
		"let i = 0;\nconst iv = setInterval(() => { console.error(lines[i++]); if (i >= lines.length) { clearInterval(iv); console.log('bye'); } }, 150);\n"
	out, code, _ := testkit.RunIn(t, testkit.Setup(t, map[string]string{"app.js": app, ".env": "API_KEY=abc\n"}), "app.js")
	rest := strings.TrimSpace(out[strings.Index(out, "\n"):]) // all but the "> node app.js" line
	if code != 0 || !strings.HasSuffix(rest, "bye") || strings.Contains(out, "While it runs") || strings.Contains(out, "hint") || strings.Contains(out, "Why") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// Two refused connections to different addresses, a few lines apart: each gets its own
// explanation while the program runs.
func TestLiveSecondRefusedAddress(t *testing.T) {
	if !checks.Has("node") {
		t.Skip("node not installed")
	}
	a, b := testkit.FreePort(t), testkit.FreePort(t)
	dir := testkit.Setup(t, map[string]string{"app.js": "console.error('S3 error: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(a) + "')\n" +
		"setTimeout(() => console.error('MongooseServerSelectionError: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(b) + "'), 2500)\n" +
		"setTimeout(() => process.exit(0), 5000)\n"})
	out, _, _ := testkit.RunIn(t, dir, "app.js")
	for _, p := range []int{a, b} {
		if !strings.Contains(out, "it couldn't connect to 127.0.0.1:"+strconv.Itoa(p)) {
			t.Errorf("no explanation for port %d:\n%s", p, out)
		}
	}
}

// The live diagnosis names the setting the code passes to mongoose.connect, and the sample that
// lists it.
func TestMongooseUndefinedAddress(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x"}`,
		"index.js":            "const mongoose = require('mongoose')\nmongoose.connect(process.env.MONGO_URL)\n",
		"backend/.env.sample": "MONGO_URL=\n"}))
	text := upkit.DiagText(rules.Diagnose(&rules.Target{Lang: "node", Cmd: []string{"node", "index.js"}}, &rules.Result{Exit: 1, Out: testkit.MongooseUndefined + "\n"}))
	for _, w := range []string{"database address is undefined", "MONGO_URL", "backend/.env.sample"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q:\n%s", w, text)
		}
	}
	if d := liveDiagnosis(&rules.Target{Lang: "node"}, testkit.MongooseUndefined+"\n"); d == nil {
		t.Errorf("seen while it runs too")
	}
}

// uvicorn --reload keeps running when the app it loads can't import a package (real output,
// FastAPI's first steps, with uvicorn installed for the user and fastapi not installed).
func TestLiveReloaderMissingModule(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"requirements.txt": "fastapi[standard]\n",
		"main.py": "from fastapi import FastAPI\n\napp = FastAPI()\n"}))
	out := "INFO:     Will watch for changes in these directories: ['/tmp/try/fastapi-hello']\n" +
		"INFO:     Uvicorn running on http://127.0.0.1:8000 (Press CTRL+C to quit)\n" +
		"INFO:     Started reloader process [27457] using StatReload\nProcess SpawnProcess-1:\nTraceback (most recent call last):\n" +
		"  File \"/tmp/try/fastapi-hello/main.py\", line 1, in <module>\n    from fastapi import FastAPI\n" +
		"ModuleNotFoundError: No module named 'fastapi'\n"
	d := liveDiagnosis(&rules.Target{Lang: "python", Cmd: []string{"python3", "-m", "uvicorn", "main:app", "--reload"}}, out)
	if d == nil || !strings.Contains(d.Cause, "fastapi") || len(d.Fixes) == 0 || d.Fixes[0].Does != checks.Installs {
		t.Fatalf("want the requirements install while it runs:\n%s", upkit.DiagText(d))
	}
}
