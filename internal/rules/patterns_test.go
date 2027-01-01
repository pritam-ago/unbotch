package rules

import (
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each pattern: an error it must explain, and a similar healthy case it must leave alone.
func TestPatterns(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{"package.json": `{"name":"x","scripts":{"dev":"NODE_ENV=development node a.js"}}`}))
	for _, c := range []struct{ name, out, want, not string }{
		{"a CRA port message", "Something is already running on port 3000.\n", "port 3000", ""},
		{"Prisma can't reach the database", "Error: P1001: Can't reach database server at `localhost:5432`\n", "can't reach its database", ""},
		{"Mongoose buffering", "MongooseError: Operation `users.findOne()` buffering timed out after 10000ms\n", "can't reach its database", ""},
		{"Prisma login refused", "Error: P1000: Authentication failed against database server at `localhost`, the provided database credentials for `postgres` are not valid.\n", "refused the user name or password", ""},
		{"a Mongo address in the wrong form", "MongoParseError: Invalid scheme, expected connection string to start with \"mongodb://\" or \"mongodb+srv://\"\n", "isn't in the right form", ""},
		{"an Atlas SRV lookup", "Error: querySrv ENOTFOUND _mongodb._tcp.cluster0.abcde.mongodb.net\n", "SRV", ""},
		{"MySQL 8's login method", "Error: ER_NOT_SUPPORTED_AUTH_MODE: Client does not support authentication protocol requested by server; consider upgrading MySQL client\n", "caching_sha2_password", ""},
		{"a DNS server that didn't answer", "Error: getaddrinfo EAI_AGAIN db.internal\n", "didn't answer", "doesn't resolve"},
		{"require() of an ES module", "Error [ERR_REQUIRE_ESM]: require() of ES Module /app/node_modules/node-fetch/src/index.js from /app/app.js not supported.\n", "only an ES module", ""},
		{"VAR=value in a Windows npm script", "'NODE_ENV' is not recognized as an internal or external command,\noperable program or batch file.\n", "cross-env", ""},
		{"PowerShell's script policy", "npm : File C:\\Program Files\\nodejs\\npm.ps1 cannot be loaded because running scripts is disabled on this system. For more information, see about_Execution_Policies.\n", "ExecutionPolicy", ""},
		{"a missing @types package", "error TS2688: Cannot find type definition file for 'node'.\n", "@types/node", ""},
		{"a container script with CRLF", "exec /usr/local/bin/docker-entrypoint.sh: no such file or directory\n", "line endings", ""},
		// healthy, similar: quiet
		{"an ordinary error mentioning a port", "Listening on port 3000\nError: boom\n", "", "port 3000 is"},
		{"a command that isn't a variable", "'webpack' is not recognized as an internal or external command,\n", "", "cross-env"},
		{"a real ENOTFOUND", "Error: getaddrinfo ENOTFOUND db.unbotch-patterns.invalid\n", "", "didn't answer"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if strings.Contains(c.out, ".invalid") {
				testkit.NoSuchHost(t)
			}
			d := Diagnose(&Target{Lang: "node"}, &Result{Exit: 1, Out: c.out})
			text := d.Cause + "\n" + strings.Join(append(d.Checks, d.Advice...), "\n")
			if c.want != "" && !strings.Contains(text, c.want) {
				t.Errorf("want %q in:\n%s", c.want, text)
			}
			if c.not != "" && strings.Contains(text, c.not) {
				t.Errorf("must not say %q:\n%s", c.not, text)
			}
		})
	}
}

// Any service the app expects on a port is named when that port refuses, wherever the port is.
func TestRefusedNamesTheExpectedService(t *testing.T) {
	p := testkit.FreePort(t)
	testkit.InDir(t, testkit.Setup(t, map[string]string{".env": "MONGODB_URI=mongodb://127.0.0.1:" + strconv.Itoa(p) + "/shop\nAPI_URL=http://localhost:4000\n"}))
	d := Diagnose(&Target{Lang: "node"}, &Result{Exit: 1, Out: "MongooseServerSelectionError: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(p) + "\n"})
	text := d.Cause + "\n" + strings.Join(append(d.Checks, d.Advice...), "\n")
	if !strings.Contains(text, "MongoDB") || !strings.Contains(text, ".env:1 MONGODB_URI") {
		t.Errorf("name the service the app expects there:\n%s", text)
	}
	q := testkit.FreePort(t)
	d = Diagnose(&Target{Lang: "node"}, &Result{Exit: 1, Out: "Error: connect ECONNREFUSED 127.0.0.1:" + strconv.Itoa(q) + "\n"})
	if strings.Contains(d.Cause, "MongoDB") {
		t.Errorf("another port: no service named: %s", d.Cause)
	}
}
