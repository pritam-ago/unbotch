package main

import (
	"strconv"
	"strings"
	"testing"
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
			p := freeTestPort(t)
			js := strings.Replace(strings.Replace(c.js, "%q", strconv.Quote(mongooseUndefined), 1), "PORT", strconv.Itoa(p), 1) + "setInterval(() => {}, 1000)\n"
			runmd := "# x\n\n## api\n- folder: .\n- run: node server.js\n- port: " + strconv.Itoa(p) + "\n"
			dir := setup(t, map[string]string{"RUN.md": runmd, "package.json": `{"name":"x"}`, "server.js": js})
			t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
			if err := trust(dir, planHash(runmd)); err != nil {
				t.Fatal(err)
			}
			up, out := startUpUntil(t, dir, newGroup(), "api        ready")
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
	inDir(t, setup(t, map[string]string{"package.json": `{"name":"x"}`,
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
