package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

const mongooseUndefined = "MongooseError: The `uri` parameter to `openUri()` must be a string, got \"undefined\". Make sure the first parameter to `mongoose.connect()` or `mongoose.createConnection()` is a string."

// A part whose port answers, but whose database failed: unbotch up says so, with why, whether
// the error comes before the port opens or after.
func TestUpRunningButDatabaseNotConnected(t *testing.T) {
	if !has("node") {
		t.Skip("node not installed")
	}
	for _, c := range []struct{ name, js string }{
		{"error first", "console.error(%q)\nrequire('http').createServer((q, s) => s.end('ok')).listen(PORT, '127.0.0.1')\n"},
		{"port first", "require('http').createServer((q, s) => s.end('ok')).listen(PORT, '127.0.0.1', () => setTimeout(() => console.error(%q), 1500))\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := testkit.FreePort(t)
			js := strings.Replace(strings.Replace(c.js, "%q", strconv.Quote(mongooseUndefined), 1), "PORT", strconv.Itoa(p), 1) + "setInterval(() => {}, 1000)\n"
			runmd := "# x\n\n## api\n- folder: .\n- run: node server.js\n- port: " + strconv.Itoa(p) + "\n"
			dir := testkit.Setup(t, map[string]string{"RUN.md": runmd, "package.json": `{"name":"x"}`, "server.js": js})
			t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
			if err := trust(dir, planHash(runmd)); err != nil {
				t.Fatal(err)
			}
			up, out := startUpUntil(t, dir, testkit.NewGroup(), "api        ready")
			text := waitOut(t, out, "running, but its database isn't connected")
			if !strings.Contains(text, "its database address is undefined") {
				t.Errorf("with why:\n%s", text)
			}
			stopUp(t, up, up.Process.Pid, p)
		})
	}
}

// The live diagnosis names the setting the code passes to mongoose.connect, and the sample that
// lists it.
func TestMongooseUndefinedAddress(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x"}`,
		"index.js":            "const mongoose = require('mongoose')\nmongoose.connect(process.env.MONGO_URL)\n",
		"backend/.env.sample": "MONGO_URL=\n"}))
	text := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"node", "index.js"}}, &Result{exit: 1, out: mongooseUndefined + "\n"}))
	for _, w := range []string{"database address is undefined", "MONGO_URL", "backend/.env.sample"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q:\n%s", w, text)
		}
	}
	if d := liveDiagnosis(&Target{Lang: "node"}, mongooseUndefined+"\n"); d == nil {
		t.Errorf("seen while it runs too")
	}
}

// Each kind of database failure is named; healthy lines that mention the database stay quiet.
func TestDBWhy(t *testing.T) {
	for line, want := range map[string]string{
		mongooseUndefined: "address is undefined",
		"MongooseServerSelectionError: connect ECONNREFUSED 127.0.0.1:27017": "can't reach",
		"Error: connect ECONNREFUSED 127.0.0.1:5432":                         "can't reach",
		"error: password authentication failed for user \"shop\"":            "refused the login",
		"Error: P1001: Can't reach database server at `localhost:5432`":      "can't reach",
		"Connected to MongoDB with mongoose 8":                               "",
		"GET / 200 21 - 2.231 ms":                                            "",
		"Error: connect ECONNREFUSED 127.0.0.1:8080":                         "",
	} {
		if got := dbWhy(line); want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}
