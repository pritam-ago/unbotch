package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Each case hides a secret inside real-looking error output. None of them may survive.
func TestRedact(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "ghp_fromTheShellEnv0123456789abcdefABCDEF")
	home, _ := os.UserHomeDir()
	host, _ := os.Hostname()
	env := map[string]string{"DB_PASSWORD": "p@ss word+1", "API_KEY": "abc123-secret-value", "PORT": "5000",
		"NODE_ENV": "development", "DEBUG": "true", "SHORT": "xyz", "REGEX": "a.b*c(d)"}
	cases := []struct{ in, secret string }{
		{"MongoServerError: bad auth : mongodb+srv://admin:S3cr3t!pw@cluster0.ab.mongodb.net/shop", "S3cr3t!pw"},
		{"error: connect to postgres://shop:hunter2@localhost:5432/shop failed", "hunter2"},
		{"Error: Invalid API key: abc123-secret-value (got 401)", "abc123-secret-value"},
		{"FATAL: password authentication failed; password was p@ss word+1", "p@ss word+1"},
		{"GET /login?user=bob&pw=p%40ss%20word%2B1 400", "p%40ss%20word%2B1"},
		{"GET /login?user=bob&pw=p%40ss+word%2B1 400", "p%40ss+word%2B1"},
		{"value a.b*c(d) rejected", "a.b*c(d)"},
		{"remote: Invalid username or token ghp_fromTheShellEnv0123456789abcdefABCDEF", "ghp_fromTheShellEnv0123456789abcdefABCDEF"},
		{"push failed with token ghp_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789", "ghp_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789"},
		{"npm ERR! 401 Unauthorized: npm_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789", "npm_aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789"},
		{"AWS error with key AKIAIOSFODNN7EXAMPLE", "AKIAIOSFODNN7EXAMPLE"},
		{"stripe: Invalid API Key provided: sk_live_51HxAbCdEfGhIjKlMnOp", "sk_live_51HxAbCdEfGhIjKlMnOp"},
		{"openai.AuthenticationError: Incorrect API key provided: sk-proj-AbCdEfGhIjKlMnOpQrStUvWx", "sk-proj-AbCdEfGhIjKlMnOpQrStUvWx"},
		{"slack: invalid_auth xox" + "b-123456789012-1234567890123-AbCdEfGhIjKlMnOpQrStUvWx", "xox" + "b-123456789012-1234567890123-AbCdEfGhIjKlMnOpQrStUvWx"},
		{"Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjMifQ.dBjftJeZ4CVPmB92K27uhbUJU1p1r_wW1gFWFOEjXk", "dBjftJeZ4CVPmB92K27uhbUJU1p1r_wW1gFWFOEjXk"},
		{"Authorization: Basic dXNlcjpodW50ZXIy", "dXNlcjpodW50ZXIy"},
		{"google: API key not valid AIzaSyA-1234567890abcdefghijklmnopqrstu", "AIzaSyA-1234567890abcdefghijklmnopqrstu"},
		{`config error: {"password": "correct-horse-battery", "user": "bob"}`, "correct-horse-battery"},
		{"client_secret=Zm9vYmFyYmF6cXV4 rejected", "Zm9vYmFyYmF6cXV4"},
		{"-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEAuS3cr3tKeyMaterial\n-----END RSA PRIVATE KEY-----", "MIIEowIBAAKCAQEAuS3cr3tKeyMaterial"},
		{"commit by Jane Doe <jane.doe@example.com>", "jane.doe@example.com"},
		{`at Object.<anonymous> (C:\Users\JaneDoe\projects\shop\server.js:3:11)`, "JaneDoe"},
		{`File "C:\Users\JANEDO~1\AppData\Local\Temp\x.py", line 1`, "JANEDO~1"},
		{"at /home/janedoe/shop/server.js:3:11", "janedoe"},
		{"at /Users/janedoe/shop/server.js:3:11", "janedoe"},
		{"open " + home + string(os.PathSeparator) + "secret.txt: no such file", home},
	}
	if host != "" && len(host) >= 3 {
		cases = append(cases, struct{ in, secret string }{"ssh: connect to " + host + " port 22: refused", host})
	}
	for _, c := range cases {
		out, _ := redact(c.in, env)
		if strings.Contains(out, c.secret) {
			t.Errorf("%q survived in:\n%s", c.secret, out)
		}
	}
	// Secrets in a JSON error escape their quotes, and command lines carry flags.
	env["JSON_SECRET"] = `ab"cd\ef1234`
	for _, c := range []struct{ in, secret string }{
		{`{"error":"bad login: ab\"cd\\ef1234"}`, `cd\\ef1234`},
		{"node server.js --password=hunter2 --port 3000", "hunter2"},
		{"psql -h db -U shop PGPASSWORD=hunter2", "hunter2"},
	} {
		if out, _ := redact(c.in, env); strings.Contains(out, c.secret) {
			t.Errorf("%q survived in:\n%s", c.secret, out)
		}
	}
	// Harmless values stay, or the report loses what it's for.
	kept, _ := redact("listening on port 5000 in development mode, debug=true, xyz", env)
	for _, w := range []string{"5000", "development", "true", "xyz"} {
		if !strings.Contains(kept, w) {
			t.Errorf("%q was removed from %q", w, kept)
		}
	}
	if _, n := redact("password=hunter2 and postgres://a:b1@h/x", env); n.urls != 1 || n.secrets != 1 {
		t.Errorf("counts: %+v", n)
	}
}

func TestReportCommand(t *testing.T) {
	if !checks.Has(checks.Python()) {
		t.Skip("python not installed")
	}
	app := "import os, sys\nprint('connecting to postgres://shop:hunter2@db/shop from', os.getcwd(), file=sys.stderr)\n" +
		"print('using key', os.environ.get('API_KEY', 'SEKRETVALUE123'), file=sys.stderr)\nimport cowsay\n"
	dir := testkit.Setup(t, map[string]string{"app.py": app, ".env": "API_KEY=SEKRETVALUE123\n", "requirements.txt": "cowsay==6.1\n"})
	out, _, _ := testkit.RunIn(t, dir, "report", "app.py")
	if !strings.Contains(out, "Nothing was sent anywhere") || strings.Contains(out, "Fixing") {
		t.Errorf("output:\n%s", out)
	}
	b, err := os.ReadFile(filepath.Join(dir, "unbotch-report.md"))
	if err != nil {
		t.Fatal(err)
	}
	rep := string(b)
	for _, w := range []string{"# unbotch report", "## System", "## Command", "## Diagnosis", "Python can't find the module", "## Output", "ModuleNotFoundError", "## Removed"} {
		if !strings.Contains(rep, w) {
			t.Errorf("missing %q in:\n%s", w, rep)
		}
	}
	home, _ := os.UserHomeDir()
	for _, secret := range []string{"hunter2", "SEKRETVALUE123", home, filepath.Base(home)} {
		if strings.Contains(rep, secret) {
			t.Errorf("%q is in the report:\n%s", secret, rep)
		}
	}

	// A file of the same name that unbotch didn't write is left alone.
	os.WriteFile(filepath.Join(dir, "unbotch-report.md"), []byte("my notes\n"), 0o644)
	out, code, _ := testkit.RunIn(t, dir, "report", "app.py")
	if b, _ := os.ReadFile(filepath.Join(dir, "unbotch-report.md")); string(b) != "my notes\n" || code != 2 {
		t.Errorf("overwrote the user's file (exit %d):\n%s", code, out)
	}
}
