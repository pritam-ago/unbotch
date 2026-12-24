package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// npm prints a warning block, with its own "Could not resolve dependency:", before the error
// block (seen on iCinema). Only the error lines count, and a pair is named only when it fits.
const npmWarnThenError = `npm warn ERESOLVE overriding peer dependency
npm warn While resolving: jest-watch-typeahead@1.1.0
npm warn Found: jest@29.7.0
npm warn node_modules/jest
npm warn   dev jest@"^29.0.0" from the root project
npm warn
npm warn Could not resolve dependency:
npm warn peer jest@"^27.0.0 || ^28.0.0" from jest-watch-typeahead@1.1.0
npm warn node_modules/jest-watch-typeahead
npm error code ERESOLVE
npm error ERESOLVE unable to resolve dependency tree
npm error
npm error While resolving: client@0.1.0
npm error Found: react@17.0.2
npm error node_modules/react
npm error   react@"^17.0.2" from the root project
npm error
npm error Could not resolve dependency:
npm error peer react@"^16.4.0-0" from react-redux@6.0.1
npm error node_modules/react-redux
npm error   react-redux@"^6.0.0" from the root project
`

func TestPeerPairFromTheErrorBlock(t *testing.T) {
	f := installWhy(npmWarnThenError, "npm install")
	s := strings.Join(f.checks, "\n")
	if !strings.Contains(s, `react-redux@6.0.1 wants react ^16.4.0-0`) || !strings.Contains(s, "the project has react@17.0.2") {
		t.Errorf("the error block's pair:\n%s", s)
	}
	if strings.Contains(s, "jest") {
		t.Errorf("a detail from the warning:\n%s", s)
	}
	d := diagnose(&Target{Lang: "node", Cmd: []string{"npm", "start"}}, &Result{exit: 1, out: npmWarnThenError})
	if c := diagText(d); !strings.Contains(c, "react-redux@6.0.1 wants react") || strings.Contains(c, "jest") {
		t.Errorf("plain unbotch, the same:\n%s", c)
	}
}

// Two details that don't fit (the peer is jest, what's found is react): no pair is named.
func TestPeerPairThatDoesntFit(t *testing.T) {
	out := "npm error code ERESOLVE\nnpm error Found: react@17.0.2\nnpm error\nnpm error Could not resolve dependency:\nnpm error peer jest@\"^27.0.0\" from jest-watch-typeahead@1.1.0\n"
	f := installWhy(out, "npm install")
	if s := strings.Join(f.checks, "\n"); strings.Contains(s, "wants") || strings.Contains(s, "has") {
		t.Errorf("no pair when they don't fit:\n%s", s)
	}
	if c := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"npm", "start"}}, &Result{exit: 1, out: out})); strings.Contains(c, "jest-watch-typeahead") {
		t.Errorf("plain unbotch names a pair that doesn't fit:\n%s", c)
	}
}

// The package that was built for another Node is the one in Node's own message, not the first
// node_modules path in the output.
func TestNativeModuleFromItsOwnMessage(t *testing.T) {
	out := "    at Object.<anonymous> (/app/node_modules/express/lib/router/index.js:5:1)\n" +
		"Error: The module '/app/node_modules/bcrypt/lib/binding/napi-v3/bcrypt_lib.node'\n" +
		"was compiled against a different Node.js version using\nNODE_MODULE_VERSION 72. This version of Node.js requires\nNODE_MODULE_VERSION 127.\n"
	c := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"node", "a.js"}}, &Result{exit: 1, out: out}))
	if !strings.Contains(c, "bcrypt was built for Node 12") || strings.Contains(c, "express") {
		t.Errorf("bcrypt, from Node's message:\n%s", c)
	}
}

func TestRequireESMFromItsOwnLine(t *testing.T) {
	out := "    at Module._load (/app/node_modules/express/lib/x.js:1:1)\n" +
		"Error [ERR_REQUIRE_ESM]: require() of ES Module /app/node_modules/node-fetch/src/index.js from /app/server.js not supported.\n"
	c := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"node", "server.js"}}, &Result{exit: 1, out: out}))
	if !strings.Contains(c, "node-fetch") || strings.Contains(c, "express") {
		t.Errorf("node-fetch, from the error's own line:\n%s", c)
	}
}

// A port that's only the service's usual one is said as that, with why: never "the app
// expects" (kerkerker: its MONGODB_URI is empty, and the plan only knows it uses mongodb).
// Checked on the messages themselves, so a database already on this machine's 27017 can't
// change what's tested.
func TestUsualPortSaidAsUsual(t *testing.T) {
	pub := 27018
	root := testkit.Setup(t, map[string]string{
		"api/.env":           "MONGODB_URI=\n",
		"api/package.json":   `{"name":"api","dependencies":{"mongodb":"6"}}`,
		"docker-compose.yml": "services:\n  mongodb:\n    image: mongo:7\n    ports:\n      - \"" + strconv.Itoa(pub) + ":27017\"\n"})
	p := &upPart{Part: &Part{Name: "api", Folder: "api", Run: "node a.js", Needs: []string{"mongodb"}}, kind: "node", dir: filepath.Join(root, "api"), root: root}
	ns := needsOf(p, []*upPart{p})
	if len(ns) != 1 || !ns[0].Usual {
		t.Fatalf("mongodb with no port named is its usual port: %+v", ns)
	}
	f := filepath.Join(root, "docker-compose.yml")
	var out []string
	out = append(out, unreachableNote(root, f, readCompose(f)[0], ns[0]), notAnswering(ns[0]))
	out = append(out, portMismatches(root, "api", ns)...)
	s := strings.Join(out, "\n")
	if strings.Contains(s, "expects MongoDB on port 27017") || strings.Contains(s, "expects 27017") || strings.Contains(s, "(RUN.md)") {
		t.Errorf("a guess said as a fact:\n%s", s)
	}
	if !strings.Contains(s, "usual port") || !strings.Contains(s, "nothing in its settings names") {
		t.Errorf("say it's the usual port, and why:\n%s", s)
	}
}

// An ERESOLVE warning, then a different failure: the failure is the cause, not a peer conflict.
func TestWarningIsNotTheCause(t *testing.T) {
	out := "npm warn ERESOLVE overriding peer dependency\nnpm warn Could not resolve dependency:\nnpm warn peer jest@\"^27.0.0\" from jest-watch-typeahead@1.1.0\n" +
		"npm error code 1\nnpm error path /app/node_modules/node-sass\nnpm error gyp ERR! build error\n"
	f := installWhy(out, "npm install")
	if f == nil || strings.Contains(f.cause, "peer") || !strings.Contains(f.cause, "node-sass") {
		t.Errorf("the error's cause, not the warning's: %+v", f)
	}
	if c := diagText(diagnose(&Target{Lang: "node", Cmd: []string{"npm", "start"}}, &Result{exit: 1, out: out})); strings.Contains(c, "version clash") {
		t.Errorf("plain unbotch takes the warning as the cause:\n%s", c)
	}
}
