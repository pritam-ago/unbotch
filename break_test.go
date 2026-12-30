package main

// Runs only in CI (see the "break" job): never on a developer's machine, since it answers
// unbotch's questions by itself.
//
// Break one thing, run unbotch, score what it did: FIXED, EXPLAINED correctly, DOESN'T KNOW,
// or WRONG (it explained something else). Opt-in: UNBOTCH_BREAK=work (or held, or all), and
// UNBOTCH_BREAK_OUT=file for the score table. Numbers are docs/problems.md's.
//
// "real" scenarios make the failure happen: a port held, a package not installed, a refused
// connection, a missing setting. "replayed" ones print the problem's verified error text, for
// failures that need a network, a database or another Node.js: they test recognition only.

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/term"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

type breakCase struct {
	n     int  // the problem's number in docs/problems.md
	real  bool // the failure happens for real; else its error text is replayed
	files map[string]string
	args  []string // unbotch's arguments
	want  []string // words a correct explanation contains (any one, case ignored)
	held  bool     // one of the 30 held back
	setup func(t *testing.T, dir string)
	skip  string // why it can't run here
}

// replay is a program that fails with the problem's own error text.
func replay(text string) map[string]string {
	return map[string]string{"app.js": "process.stderr.write(" + strconv.Quote(text+"\n") + ")\nprocess.exit(1)\n"}
}

func node(files map[string]string) map[string]string { return files }

// breakCases are built per run, since some need free ports.
func breakCases(t *testing.T) []breakCase {
	port := func() string { return strconv.Itoa(testkit.FreePort(t)) }
	p1, p2, p3, p4, p5, p6, p7 := port(), port(), port(), port(), port(), port(), port()
	h1, h2, h3 := port(), port(), port()
	return []breakCase{
		// ---- ports ----
		{n: 1, real: true, args: []string{"app.js"}, want: []string{"in use", "busy"},
			files: map[string]string{"app.js": "const s = require('http').createServer().listen(process.env.PORT || " + p1 + ", '127.0.0.1', () => { console.log('OK'); s.close() })\n"},
			setup: func(t *testing.T, dir string) { holdWith(t, p1) }},
		{n: 2, args: []string{"app.js"}, want: []string{"permission", "admin", "below 1024"}, files: replay("Error: listen EACCES: permission denied 0.0.0.0:80")},
		{n: 3, args: []string{"app.js"}, want: []string{"3000", "in use", "busy"}, files: replay("Something is already running on port 3000.")},
		{n: 7, args: []string{"app.js"}, want: []string{"5173", "in use", "busy"}, files: replay("error when starting dev server:\nError: Port 5173 is already in use")},
		// ---- packages ----
		{n: 8, real: true, args: []string{"npm", "start"}, want: []string{"install", "not installed"},
			files: map[string]string{"package.json": `{"scripts":{"start":"node i.js"},"dependencies":{"unbotch-break-dep":"file:./dep"}}`,
				"i.js": "require('unbotch-break-dep'); console.log('OK')\n", "dep/package.json": `{"name":"unbotch-break-dep","version":"1.0.0"}`, "dep/index.js": ""}},
		{n: 11, real: true, args: []string{"npm", "start"}, want: []string{"package.json"}, files: map[string]string{"readme.txt": "no package.json here\n"}},
		{n: 12, real: true, args: []string{"npm", "run", "serve"}, want: []string{"script", "serve"},
			files: map[string]string{"package.json": `{"name":"x","scripts":{"dev":"node a.js"}}`, "a.js": ""}},
		{n: 15, args: []string{"app.js"}, want: []string{"registry", "doesn't exist", "not found", "spelling", "name"}, files: replay("npm ERR! 404 Not Found - GET https://registry.npmjs.org/unbotch-no-such-package - Not found")},
		{n: 17, args: []string{"app.js"}, want: []string{"peer"}, files: replay(" ERR_PNPM_PEER_DEP_ISSUES  Unmet peer dependencies")},
		{n: 18, real: true, args: []string{"npm", "run", "dev"}, want: []string{"install", "not installed"},
			files: map[string]string{"package.json": `{"name":"x","scripts":{"dev":"breaktool"},"devDependencies":{"breaktool":"file:./tool"}}`,
				"tool/package.json": `{"name":"breaktool","version":"1.0.0","bin":{"breaktool":"cli.js"}}`, "tool/cli.js": "#!/usr/bin/env node\nconsole.log('OK')\n"}},
		{n: 19, real: true, args: []string{"nosuchtool-xyz", "serve"}, want: []string{"isn't installed", "not installed", "path", "not found"}},
		{n: 20, real: true, args: []string{"npm", "run", "dev"}, want: []string{"install", "not installed"},
			files: map[string]string{"package.json": `{"name":"x","scripts":{"dev":"tsx a.ts"},"devDependencies":{"tsx":"file:./tsx"}}`,
				"a.ts": "console.log('OK')\n", "tsx/package.json": `{"name":"tsx","version":"4.0.0","bin":{"tsx":"cli.js"}}`, "tsx/cli.js": "#!/usr/bin/env node\nrequire(require('path').resolve(process.argv[2]))\n"}},
		{n: 21, args: []string{"app.js"}, want: []string{"build", "compiler", "native", "python", "gyp"}, files: replay("gyp ERR! build error\ngyp ERR! stack Error: `make` failed with exit code: 2\nnpm ERR! command failed\nnpm ERR! command sh -c node-gyp rebuild")},
		{n: 23, args: []string{"app.js"}, want: []string{"rebuild", "node.js version", "different node"}, files: replay("Error: The module '/app/node_modules/bcrypt/lib/binding/napi-v3/bcrypt_lib.node'\nwas compiled against a different Node.js version using\nNODE_MODULE_VERSION 108. This version of Node.js requires\nNODE_MODULE_VERSION 127. Please try re-compiling or re-installing")},
		{n: 24, args: []string{"app.js"}, want: []string{"sharp", "reinstall", "platform"}, files: replay("Error: Could not load the \"sharp\" module using the win32-x64 runtime")},
		{n: 25, args: []string{"app.js"}, want: []string{"optional", "rollup", "reinstall", "lock"}, files: replay("Error: Cannot find module '@rollup/rollup-linux-x64-gnu'. npm has a bug related to optional dependencies (https://github.com/npm/cli/issues/4828).")},
		{n: 26, args: []string{"app.js"}, want: []string{"node", "version", "engine"}, files: replay("error vite@7.0.0: The engine \"node\" is incompatible with this module. Expected version \"^20.19.0 || >=22.12.0\". Got \"18.17.0\"")},
		{n: 27, args: []string{"app.js"}, want: []string{"openssl", "legacy"}, files: replay("Error: error:0308010C:digital envelope routines::unsupported\n    at new Hash (node:internal/crypto/hash:69:19)")},
		// ---- module systems and versions ----
		{n: 28, real: true, args: []string{"app.js"}, want: []string{"module", "import", "commonjs", "esm"}, files: map[string]string{"app.js": "import fs from 'fs'\nconsole.log('OK')\n", "package.json": `{"name":"x"}`}},
		{n: 29, args: []string{"app.js"}, want: []string{"es module", "esm", "import", "require"}, files: replay("Error [ERR_REQUIRE_ESM]: require() of ES Module /app/node_modules/node-fetch/src/index.js from /app/app.js not supported.")},
		{n: 30, real: true, args: []string{"app.js"}, want: []string{"module", "require", "import", "esm"}, files: map[string]string{"app.js": "const fs = require('fs')\nconsole.log('OK')\n", "package.json": `{"name":"x","type":"module"}`}},
		{n: 32, real: true, args: []string{"app.js"}, want: []string{"extension", ".js"}, files: map[string]string{"app.js": "import { x } from './util'\nconsole.log(x)\n", "util.js": "export const x = 'OK'\n", "package.json": `{"name":"x","type":"module"}`}},
		{n: 34, args: []string{"app.js"}, want: []string{"node", "version"}, files: replay("The plugin \"x\" requires Node.js version of ^99.0.0")},
		// ---- Go ----
		{n: 37, real: true, args: []string{"go", "run", "."}, want: []string{"go.mod", "module"}, files: map[string]string{"main.go": "package main\n\nfunc main() { println(\"OK\") }\n"}},
		{n: 40, real: true, args: []string{"go", "run", "."}, want: []string{"import", "module", "path", "goroot"},
			files: map[string]string{"go.mod": "module app\n\ngo 1.22\n", "main.go": "package main\n\nimport \"utils\"\n\nfunc main() { utils.Do() }\n"}},
		{n: 42, real: true, args: []string{"go", "run", "."}, want: []string{"vendor"},
			files: map[string]string{"go.mod": "module app\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() { println(\"OK\") }\n", "vendor/modules.txt": "# example.com/gone v1.0.0\n## explicit\nexample.com/gone\n"}},
		{n: 43, real: true, args: []string{"go", "run", "."}, want: []string{"go get", "go.mod", "module", "tidy"},
			files: map[string]string{"go.mod": "module app\n\ngo 1.22\n", "main.go": "package main\n\nimport \"github.com/google/uuid\"\n\nfunc main() { println(uuid.NewString() != \"\", \"OK\") }\n"}},
		// ---- .env ----
		{n: 45, real: true, args: []string{"app.js"}, want: []string{"jwt_secret", ".env"},
			files: map[string]string{".env": "JWT_SECRET=dev-secret\n", "app.js": "if (!process.env.JWT_SECRET) { console.error('Error: secretOrPrivateKey must have a value'); console.error('JWT_SECRET is not set'); process.exit(1) }\nconsole.log('OK')\n"}},
		{n: 46, real: true, args: []string{"app.js"}, want: []string{"database_url", ".env"},
			files: map[string]string{".env": "DATABASE_URL=postgres://u:p@localhost:" + p2 + "/db\n", "app.js": "if (!process.env.DATABASE_URL) { console.error('Error: Environment variable not found: DATABASE_URL.'); process.exit(1) }\nconsole.log('OK')\n"}},
		{n: 47, real: true, args: []string{"app.js"}, want: []string{"api_key"},
			files: map[string]string{".env.example": "API_KEY=\n", "app.js": "if (!process.env.API_KEY) { console.error('Invalid environment variables: { API_KEY: [ \"Required\" ] }'); process.exit(1) }\n"}},
		// ---- databases ----
		{n: 49, real: true, args: []string{"app.js"}, want: []string{"mongodb"},
			files: map[string]string{".env": "MONGODB_URI=mongodb://127.0.0.1:" + p3 + "/shop\n", "app.js": refusedApp("MongooseServerSelectionError", p3)}},
		{n: 50, args: []string{"app.js"}, want: []string{"password", "user", "login", "authentication", "credentials"}, files: replay("MongoServerError: bad auth : authentication failed")},
		{n: 51, args: []string{"app.js"}, want: []string{"mongodb://", "scheme", "connection string"}, files: replay("MongoParseError: Invalid scheme, expected connection string to start with \"mongodb://\" or \"mongodb+srv://\"")},
		{n: 52, args: []string{"app.js"}, want: []string{"dns", "srv", "network", "lookup", "host"}, files: replay("Error: querySrv ENOTFOUND _mongodb._tcp.cluster0.abcde.mongodb.net")},
		{n: 53, real: true, args: []string{"app.js"}, want: []string{"mongodb", "connect", "not running", "connection"},
			files: map[string]string{".env": "MONGODB_URI=mongodb://127.0.0.1:" + p4 + "/shop\n", "app.js": "setTimeout(() => { console.error('MongooseError: Operation `users.findOne()` buffering timed out after 10000ms'); process.exit(1) }, 200)\n"}},
		{n: 54, args: []string{"app.js"}, want: []string{"ip", "access list", "whitelist", "atlas", "network"}, files: replay("MongooseServerSelectionError: Could not connect to any servers in your MongoDB Atlas cluster. One common reason is that you're trying to access the database from an IP that isn't whitelisted.")},
		{n: 55, args: []string{"app.js"}, want: []string{"password", "user"}, files: replay("error: password authentication failed for user \"shop\"")},
		{n: 56, real: true, args: []string{"app.js"}, want: []string{"postgres"},
			files: map[string]string{".env": "DATABASE_URL=postgres://shop:pw@127.0.0.1:" + p5 + "/shop\n", "app.js": refusedApp("Error", p5)}},
		{n: 57, args: []string{"app.js"}, want: []string{"database", "not running", "reach", "server"}, files: replay("Error: P1001: Can't reach database server at `localhost:5432`\n\nPlease make sure your database server is running at `localhost:5432`.")},
		{n: 58, args: []string{"app.js"}, want: []string{"password", "credentials", "user", "authentication"}, files: replay("Error: P1000: Authentication failed against database server at `localhost`, the provided database credentials for `postgres` are not valid.")},
		{n: 59, args: []string{"app.js"}, want: []string{"migrat"}, files: replay("Invalid `prisma.todo.findMany()` invocation:\n\nThe table `main.Todo` does not exist in the current database.")},
		{n: 60, args: []string{"app.js"}, want: []string{"password", "user", "access"}, files: replay("Error: ER_ACCESS_DENIED_ERROR: Access denied for user 'root'@'localhost' (using password: YES)")},
		{n: 61, args: []string{"app.js"}, want: []string{"auth", "mysql2", "plugin", "caching_sha2", "native_password"}, files: replay("Error: ER_NOT_SUPPORTED_AUTH_MODE: Client does not support authentication protocol requested by server; consider upgrading MySQL client")},
		{n: 62, real: true, args: []string{"app.js"}, want: []string{"redis"},
			files: map[string]string{".env": "REDIS_URL=redis://127.0.0.1:" + p6 + "\n", "app.js": refusedApp("[ioredis] Unhandled error event: Error", p6)}},
		{n: 64, args: []string{"app.js"}, want: []string{"mysql", "3306", "not running", "refused", "couldn't connect"}, files: replay("Error: connect ECONNREFUSED 127.0.0.1:3306\n    at TCPConnectWrap.afterConnect [as oncomplete] (node:net:1555:16) {\n  errno: -4078,\n  code: 'ECONNREFUSED',\n  syscall: 'connect',\n  address: '127.0.0.1',\n  port: 3306,\n  fatal: true\n}")},
		// ---- Docker ----
		{n: 68, args: []string{"app.js"}, want: []string{"port", "in use", "reserved", "busy"}, files: replay("Error response from daemon: ports are not available: exposing port TCP 0.0.0.0:5432 -> 0.0.0.0:0: listen tcp 0.0.0.0:5432: bind: An attempt was made to access a socket in a way forbidden by its access permissions.")},
		{n: 70, args: []string{"app.js"}, want: []string{"line ending", "crlf", "\\r"}, files: replay("exec /usr/local/bin/docker-entrypoint.sh: no such file or directory")},
		// ---- network ----
		{n: 73, real: true, args: []string{"app.js"}, want: []string{"name", "dns", "host", "lookup", "doesn't exist", "resolve"},
			files: map[string]string{"app.js": "require('net').connect(5432, 'db.unbotch-break.invalid').on('error', e => { console.error(e); process.exit(1) })\n"}},
		{n: 74, args: []string{"app.js"}, want: []string{"dns", "network", "lookup", "temporar", "name"}, files: replay("Error: getaddrinfo EAI_AGAIN db.internal")},
		{n: 75, args: []string{"app.js"}, want: []string{"certificate", "proxy", "antivirus", "ca"}, files: replay("Error: unable to get local issuer certificate\n    at TLSSocket.onConnectSecure (node:_tls_wrap:1674:34) {\n  code: 'UNABLE_TO_GET_ISSUER_CERT_LOCALLY'\n}")},
		{n: 76, args: []string{"app.js"}, want: []string{"certificate", "proxy", "self-signed", "ca"}, files: replay("Error: self-signed certificate in certificate chain\n    at TLSSocket.onConnectSecure (node:_tls_wrap:1674:34) {\n  code: 'SELF_SIGNED_CERT_IN_CHAIN'\n}")},
		{n: 78, real: true, args: []string{"app.js"}, want: []string{"ipv6", "::1", "127.0.0.1"},
			files: map[string]string{"app.js": "const net = require('net')\nconst s = net.createServer().listen(0, '127.0.0.1', () => {\n  const p = s.address().port\n  net.connect(p, '::1').on('error', e => { console.error(e); process.exit(1) }).on('connect', () => { console.log('OK'); process.exit(0) })\n})\n"}},
		// ---- permissions ----
		{n: 80, args: []string{"app.js"}, want: []string{"permission", "owner", "sudo", "npm prefix", "refused access"}, files: replay("npm ERR! Error: EACCES: permission denied, mkdir '/usr/local/lib/node_modules/typescript'")},
		{n: 82, args: []string{"app.js"}, want: []string{"execution policy", "executionpolicy", "powershell"}, files: replay("npm : File C:\\Program Files\\nodejs\\npm.ps1 cannot be loaded because running scripts is disabled on this system. For more information, see about_Execution_Policies.")},
		// ---- TypeScript and monorepos ----
		{n: 85, args: []string{"app.js"}, want: []string{"install", "module", "types", "path"}, files: replay("src/index.ts(1,21): error TS2307: Cannot find module 'express' or its corresponding type declarations.")},
		{n: 87, args: []string{"app.js"}, want: []string{"@types/node", "types"}, files: replay("error TS2688: Cannot find type definition file for 'node'.")},
		{n: 89, args: []string{"app.js"}, want: []string{"filter", "workspace", "package name"}, files: replay("No projects matched the filters in \"/app\"")},
		{n: 90, real: true, args: []string{"app.js"}, want: []string{"build", "dist"},
			files: map[string]string{"app.js": "require('./packages/lib')\nconsole.log('OK')\n", "packages/lib/package.json": `{"name":"@repo/lib","main":"dist/index.js","scripts":{"build":"tsc"}}`, "packages/lib/src/index.ts": "export const x = 1\n"}},
		{n: 91, args: []string{"app.js"}, want: []string{"alias", "paths", "tsconfig", "@/"}, files: replay("Module not found: Can't resolve '@/lib/utils'")},
		{n: 92, real: true, args: []string{"npm", "run", "build"}, want: []string{"install", "not installed", "turbo"},
			files: map[string]string{"package.json": `{"name":"mono","scripts":{"build":"turbo run build"},"devDependencies":{"turbo":"file:./turbo"}}`,
				"turbo/package.json": `{"name":"turbo","version":"2.0.0","bin":{"turbo":"cli.js"}}`, "turbo/cli.js": "#!/usr/bin/env node\nconsole.log('OK')\n"}},
		// ---- Next.js and the browser ----
		{n: 95, args: []string{"app.js"}, want: []string{"server", "client", "fs", "browser"}, files: replay("Module not found: Can't resolve 'fs'\n\nImport trace for requested module:\n./lib/read.js\n./app/page.js")},
		{n: 96, args: []string{"app.js"}, want: []string{"images", "remotepatterns", "next.config", "hostname"}, files: replay("Error: Invalid src prop (https://cdn.example.com/a.png) on `next/image`, hostname \"cdn.example.com\" is not configured under images in your `next.config.js`")},
		// ---- Windows ----
		{n: 98, real: true, args: []string{"npm", "run", "dev"}, want: []string{"node_env", "cross-env", "variable", "windows"},
			files: map[string]string{"package.json": `{"name":"x","scripts":{"dev":"NODE_ENV=development node a.js"}}`, "a.js": "console.log(process.env.NODE_ENV === 'development' ? 'OK' : 'wrong')\n"}},
		// Not reproducible here: the browser (48 NEXT_PUBLIC at build time, 77 CORS, 93 hydration)
		// and old Node.js versions (31, 33, 35).
		{n: 31, skip: "needs a Node.js older than 14"}, {n: 33, skip: "depends on the Node.js version"}, {n: 35, skip: "needs Node.js before 18"},
		{n: 48, skip: "happens in the browser"}, {n: 77, skip: "happens in the browser"}, {n: 93, skip: "happens in the browser"},
		{n: 41, skip: "needs the network (go mod tidy)"},

		// ---- the 30 held back: written after every fix, and scored once ----
		{n: 4, real: true, args: []string{"go", "run", "."}, want: []string{"in use", "busy"},
			files: map[string]string{"go.mod": "module app\n\ngo 1.22\n", "main.go": "package main\n\nimport (\n\t\"net\"\n\t\"os\"\n)\n\nfunc main() {\n\tp := os.Getenv(\"PORT\")\n\tif p == \"\" {\n\t\tp = \"" + h1 + "\"\n\t}\n\tl, err := net.Listen(\"tcp\", \"127.0.0.1:\"+p)\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\tl.Close()\n\tprintln(\"OK\")\n}\n"},
			setup: func(t *testing.T, dir string) { holdWith(t, h1) }},
		{n: 5, real: true, args: []string{"app.py"}, want: []string{"in use", "busy"},
			files: map[string]string{"app.py": "import socket\ns = socket.socket()\ns.bind(('127.0.0.1', " + h2 + "))\nprint('OK')\n"},
			setup: func(t *testing.T, dir string) { holdWith(t, h2) }},
		{n: 6, args: []string{"app.js"}, want: []string{"reserved", "blocked", "permission", "security", "another port"}, files: replay("listen tcp 0.0.0.0:" + h3 + ": bind: An attempt was made to access a socket in a way forbidden by its access permissions.")},
		{n: 9, args: []string{"app.js"}, want: []string{"file", "path", "doesn't exist", "spelling", "case"}, files: replay("Module not found: Error: Can't resolve './components/Header' in '/app/src'")},
		{n: 10, args: []string{"app.js"}, want: []string{"peer", "legacy-peer-deps"}, files: replay("npm ERR! code ERESOLVE\nnpm ERR! ERESOLVE unable to resolve dependency tree\nnpm ERR! Could not resolve dependency:\nnpm ERR! peer react@\"^17.0.0\" from react-dom@17.0.2")},
		{n: 13, args: []string{"app.js"}, want: []string{"integrity", "cache", "lock"}, files: replay("npm ERR! code EINTEGRITY\nnpm ERR! sha512-AAAA integrity checksum failed when using sha512: wanted sha512-AAAA but got sha512-BBBB. (1234 bytes)")},
		{n: 14, args: []string{"app.js"}, want: []string{"version", "no matching"}, files: replay("npm ERR! code ETARGET\nnpm ERR! notarget No matching version found for react@99.0.0.")},
		{n: 16, args: []string{"app.js"}, want: []string{"lock", "pnpm install"}, files: replay(" ERR_PNPM_OUTDATED_LOCKFILE  Cannot install with \"frozen-lockfile\" because pnpm-lock.yaml is not up to date with package.json")},
		{n: 22, args: []string{"app.js"}, want: []string{"python"}, files: replay("gyp ERR! find Python \ngyp ERR! find Python Python is not set from command line or npm configuration")},
		{n: 36, args: []string{"app.js"}, want: []string{"1.99", "newer go", "toolchain"}, files: replay("go: go.mod requires go >= 1.99 (running go 1.24.2; GOTOOLCHAIN=local)")},
		{n: 38, real: true, args: []string{"go", "build", "."}, want: []string{"go.mod", "module"}, files: map[string]string{"main.go": "package main\n\nfunc main() {}\n"}},
		{n: 39, real: true, args: []string{"go", "run", "."}, want: []string{"go.sum", "go mod"},
			files: map[string]string{"go.mod": "module app\n\ngo 1.22\n\nrequire github.com/google/uuid v1.6.0\n", "main.go": "package main\n\nimport \"github.com/google/uuid\"\n\nfunc main() { println(uuid.NewString() != \"\", \"OK\") }\n"}},
		{n: 44, real: true, args: []string{"app.js"}, want: []string{"mongodb_uri", ".env"},
			files: map[string]string{".env": "MONGODB_URI=mongodb://127.0.0.1:27017/shop\n", "app.js": "if (typeof process.env.MONGODB_URI !== 'string') { console.error('MongooseError: The `uri` parameter to `openUri()` must be a string, got \"undefined\". Make sure the first parameter to `mongoose.connect()` or `mongoose.createConnection()` is a string.'); process.exit(1) }\nconsole.log('OK')\n"}},
		{n: 63, args: []string{"app.js"}, want: []string{"password", "auth"}, files: replay("ReplyError: NOAUTH Authentication required.")},
		{n: 65, args: []string{"app.js"}, want: []string{"docker"}, files: replay("Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?")},
		{n: 66, args: []string{"app.js"}, want: []string{"docker"}, files: replay("error during connect: open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified.")},
		{n: 67, args: []string{"app.js"}, want: []string{"in use", "busy", "allocated", "5432"}, files: replay("Error response from daemon: driver failed programming external connectivity on endpoint db: Bind for 0.0.0.0:5432 failed: port is already allocated")},
		{n: 69, args: []string{"app.js"}, want: []string{"docker group", "permission", "sudo"}, files: replay("permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock: Get \"http://%2Fvar%2Frun%2Fdocker.sock/v1.47/containers/json\": dial unix /var/run/docker.sock: connect: permission denied")},
		{n: 71, args: []string{"app.js"}, want: []string{"not running", "docker compose up", "start"}, files: replay("service \"mongo\" is not running")},
		{n: 72, args: []string{"app.js"}, want: []string{"image", "doesn't exist", "login", "pull"}, files: replay("Error response from daemon: pull access denied for minio/minio, repository does not exist or may require 'docker login'")},
		{n: 79, real: true, args: []string{"go", "run", "."}, want: []string{"name", "dns", "lookup", "resolve", "address of"},
			files: map[string]string{"go.mod": "module app\n\ngo 1.22\n", "main.go": "package main\n\nimport \"net\"\n\nfunc main() {\n\tif _, err := net.Dial(\"tcp\", \"db.unbotch-held.invalid:5432\"); err != nil {\n\t\tpanic(err)\n\t}\n}\n"}},
		{n: 81, args: []string{"app.js"}, want: []string{"locked", "another program", "antivirus", "permission", "refused access"}, files: replay("npm ERR! Error: EPERM: operation not permitted, rename 'C:\\app\\node_modules\\.staging\\x' -> 'C:\\app\\node_modules\\x'")},
		{n: 83, args: []string{"app.js"}, want: []string{"locked", "busy", "another program", "in use"}, files: replay("Error: EBUSY: resource busy or locked, unlink 'C:\\app\\node_modules\\.prisma\\client\\query_engine-windows.dll.node'")},
		{n: 84, args: []string{"app.js"}, want: []string{"ssh", "key"}, files: replay("git@github.com: Permission denied (publickey).\nfatal: Could not read from remote repository.")},
		{n: 86, args: []string{"app.js"}, want: []string{"@types", "jest", "types", "declare", "import"}, files: replay("src/a.test.ts(3,1): error TS2304: Cannot find name 'describe'.")},
		{n: 88, args: []string{"app.js"}, want: []string{"workspace", "@repo/ui"}, files: replay(" ERR_PNPM_WORKSPACE_PKG_NOT_FOUND  In apps/web: \"@repo/ui@workspace:*\" is in the dependencies but no package named \"@repo/ui\" is present in the workspace")},
		{n: 94, skip: "happens in the browser"},
		{n: 97, args: []string{"app.js"}, want: []string{"next build", "build"}, files: replay("Error: Could not find a production build in the '.next' directory. Try building your app with 'next build' before starting the production server.")},
		{n: 99, args: []string{"app.js"}, want: []string{"too long", "long path"}, files: replay("Error: ENAMETOOLONG: name too long, open 'C:\\Users\\me\\projects\\app\\node_modules\\a\\node_modules\\b\\index.js'")},
		{n: 100, real: true, args: []string{"bash", "s.sh"}, want: []string{"line ending", "crlf", "\\r"}, files: map[string]string{"s.sh": "#!/bin/bash\r\necho OK\r\n"}},
		// ---- starters and beginners ----
		// Vite 8 on Node 18, as printed. Its package asks for a Node release above any real one here,
		// since this runner's Node is new enough for the real range.
		{n: 101, args: []string{"app.js"}, want: []string{"too old"}, files: func() map[string]string {
			f := replay("file:///app/node_modules/rolldown/dist/shared/style-text-D6_ENg0D.mjs:1\nimport { styleText as styleText$1 } from \"node:util\";\n         ^^^^^^^^^\n" +
				"SyntaxError: The requested module 'node:util' does not provide an export named 'styleText'\n    at ModuleJob._instantiate (node:internal/modules/esm/module_job:123:21)\n\nNode.js v18.20.8")
			f["node_modules/rolldown/package.json"] = `{"name":"rolldown","version":"1.0.0","engines":{"node":">=99.0.0"}}`
			return f
		}()},
		{n: 102, args: []string{"java", "App.java"}, want: []string{"no task", "bootrun", "tasks"}, files: javaReplay("FAILURE: Build failed with an exception.\n\n* What went wrong:\nTask 'run' not found in root project 'demo'.\n\n* Try:\n> Run gradlew tasks to get a list of available tasks.\n\nBUILD FAILED in 3s")},
		{n: 103, args: []string{"java", "App.java"}, want: []string{"java 17", "toolchain"}, files: javaReplay("FAILURE: Build failed with an exception.\n\n* What went wrong:\nCould not determine the dependencies of task ':bootRun'.\n" +
			"   > Failed to calculate the value of task ':compileJava' property 'javaCompiler'.\n      > Cannot find a Java installation on your machine (Windows 11 10.0 amd64) matching: {languageVersion=17, vendor=any vendor, implementation=vendor-specific, nativeImageCapable=false}. Toolchain download repositories have not been configured.")},
		// Express 5's hello world: app.listen hands the error to its callback, which ignores it,
		// so it says it listens and quits with 0. The same, with node's http, on a held port.
		{n: 104, real: true, want: []string{"held by another program", "in use"},
			files: map[string]string{"package.json": `{"name":"hello","version":"1.0.0","main":"index.js"}`,
				"index.js": "const port = " + p7 + "\nconst s = require('http').createServer()\ns.on('error', () => {})\ns.listen(port, () => {})\nconsole.log(`Example app listening on port ${port}`)\n"},
			setup: func(t *testing.T, dir string) { holdAll(t, p7) }},
		// pip's error for a misspelled requirement, as printed. A name one letter off a popular
		// package must not be installed: look-alikes are published to catch the typo.
		{n: 105, args: []string{"app.py"}, want: []string{"one letter off requests"},
			files: map[string]string{"requirements.txt": "reqeusts\n", "app.py": "import sys\nsys.stderr.write(" + strconv.Quote("ERROR: Could not find a version that satisfies the requirement reqeusts (from versions: none)\nERROR: No matching distribution found for reqeusts\n") + ")\nsys.exit(1)\n"}},
		// ---- found by running 449 public projects ----
		{n: 106, args: []string{"bash", "s.sh"}, want: []string{"needs python"}, files: shReplay("ERROR: Package 'red-discordbot' requires a different Python: 3.14.4 not in '<3.12,>=3.8.1'")},
		{n: 107, args: []string{"bash", "s.sh"}, want: []string{"older than python"}, files: shReplay("error: the configured Python interpreter version (3.14) is newer than PyO3's maximum supported version (3.13)\n  ERROR: Failed building wheel for pydantic-core")},
		{n: 108, args: []string{"bash", "s.sh"}, want: []string{"playwright's browsers"}, files: shReplay("playwright._impl._errors.Error: BrowserType.launch: Executable doesn't exist at /root/.cache/ms-playwright/chromium-1105/chrome-linux/chrome")},
		{n: 109, args: []string{"bash", "s.sh"}, want: []string{"gdal"}, files: shReplay("django.core.exceptions.ImproperlyConfigured: Could not find the GDAL library (tried \"gdal\", \"GDAL\", \"gdal3.10.0\"). Is GDAL installed? If it is, try setting GDAL_LIBRARY_PATH in your settings.")},
		{n: 110, args: []string{"bash", "s.sh"}, want: []string{"fmt"}, files: shReplay("CMake Error at CMakeLists.txt:9 (find_package):\n  By not providing \"Findfmt.cmake\" in CMAKE_MODULE_PATH this project has\n  asked CMake to find a package configuration file provided by \"fmt\", but\n  CMake did not find one.\n\n  Could not find a package configuration file provided by \"fmt\" with any of\n  the following names:\n\n    fmtConfig.cmake\n    fmt-config.cmake")},
		{n: 111, args: []string{"bash", "s.sh"}, want: []string{"cmake older than 3.5"}, files: shReplay("CMake Error at CMakeLists.txt:1 (cmake_minimum_required):\n  Compatibility with CMake < 3.5 has been removed from CMake.\n\n  Update the VERSION argument <min> value.")},
		{n: 112, args: []string{"bash", "s.sh"}, want: []string{"libuv"}, files: shReplay("Package libuv was not found in the pkg-config search path.\nPerhaps you should add the directory containing `libuv.pc'\nto the PKG_CONFIG_PATH environment variable\nNo package 'libuv' found")},
		{n: 113, args: []string{"bash", "s.sh"}, want: []string{"java 25"}, files: shReplay("FAILURE: Build failed with an exception.\n\n* What went wrong:\nCould not compile build file '/p/eureka-server/build.gradle'.\n> startup failed:\n  General error during semantic analysis: Unsupported class file major version 69")},
		{n: 114, args: []string{"bash", "s.sh"}, want: []string{"no main class"}, files: shReplay("[ERROR] Failed to execute goal org.springframework.boot:spring-boot-maven-plugin:3.5.4:run (default-cli) on project shop-core: Unable to find a suitable main class, please add a 'mainClass' property -> [Help 1]")},
		{n: 115, args: []string{"bash", "s.sh"}, want: []string{"vendor/bundle"}, files: shReplay("Bundler::PermissionError: There was an error while trying to write to\n`/var/lib/gems/3.3.0/cache`. It is likely that you need to grant write\npermissions for that path.")},
		{n: 116, args: []string{"bash", "s.sh"}, want: []string{"approve-builds"}, files: shReplay("Error: ERR_PNPM_IGNORED_BUILDS\n\n  installing dependencies\n  Ignored build scripts: esbuild@0.28.2\n  help: Run \"pnpm approve-builds\" to pick which dependencies should be allowed to run scripts.")},
		{n: 117, args: []string{"bash", "s.sh"}, want: []string{"sandbox"}, files: shReplay("[6115:1230/092625.979440:FATAL:setuid_sandbox_host.cc(157)] The SUID sandbox helper binary was found, but is not configured correctly. Rather than run without sandboxing I'm aborting now.")},
		{n: 118, args: []string{"bash", "s.sh"}, want: []string{"no main function"}, files: shReplay("# github.com/open-wanderer/wanderer/plugins/hammerhead\nruntime.main_main·f: function main is undeclared in the main package")},
		{n: 119, args: []string{"bash", "s.sh"}, want: []string{"every go file"}, files: shReplay("package github.com/ogen-go/ogen/cmd/ogen-wasm: build constraints exclude all Go files in /p/cmd/ogen-wasm")},
		{n: 120, args: []string{"bash", "s.sh"}, want: []string{"wasm-tools"}, files: shReplay("/usr/share/dotnet/sdk/10.0.405/Sdks/Microsoft.NET.Sdk/targets/Microsoft.NET.Sdk.ImportWorkloads.targets(38,5): error NETSDK1147: To build this project, the following workloads must be installed: wasm-tools [/p/src/Diary.csproj]")},
		{n: 121, args: []string{"bash", "s.sh"}, want: []string{"--framework"}, files: shReplay("Unable to run your project\nYour project targets multiple frameworks. Specify which framework to run using '--framework'.\n\nAvailable target frameworks:\n\n  1. net8.0\n  2. net10.0\n\nExample: dotnet run --framework net8.0")},
		{n: 122, args: []string{"bash", "s.sh"}, want: []string{"mix deps.get"}, files: shReplay("Unchecked dependencies for environment dev:\n* heroicons (Hex package)\n  the dependency is not available, run \"mix deps.get\"\n** (Mix) Can't continue due to errors on dependencies")},
		{n: 123, args: []string{"bash", "s.sh"}, want: []string{"flutter run -d"}, files: shReplay("More than one device connected; please specify a device with the '-d <deviceId>' flag, or use '-d all' to act on all devices.\n\nLinux (desktop) • linux  • linux-x64      • Ubuntu 26.04.1 LTS\nChrome (web)    • chrome • web-javascript • Google Chrome 159.0.8154.58")},
		{n: 124, args: []string{"bash", "s.sh"}, want: []string{"uikit"}, files: shReplay("/p/Sources/App/View.swift:3:8: error: no such module 'UIKit'\n1 | \n2 | import Foundation\n3 | import UIKit")},
		{n: 125, args: []string{"bash", "s.sh"}, want: []string{"dplyr"}, files: shReplay("Error in library(dplyr) : there is no package called ‘dplyr’\nExecution halted")},
		{n: 126, args: []string{"bash", "s.sh"}, want: []string{"cgi::tiny"}, files: shReplay("Can't locate CGI/Tiny.pm in @INC (you may need to install the CGI::Tiny module) (@INC entries checked: /etc/perl /usr/share/perl5) at app.pl line 3.")},
		{n: 127, args: []string{"bash", "s.sh"}, want: []string{"lpeg"}, files: shReplay("lua: main.lua:1: module 'lpeg' not found:\n\tno field package.preload['lpeg']\n\tno file '/usr/local/share/lua/5.4/lpeg.lua'\nstack traceback:\n\t[C]: in function 'require'\n\tmain.lua:1: in main chunk")},
		{n: 128, args: []string{"bash", "s.sh"}, want: []string{"unused"}, files: shReplay("main.zig:16:11: error: unused local constant\n    const total = 3;\n          ^~~~~")},
		{n: 129, args: []string{"bash", "s.sh"}, want: []string{"lihaoyi"}, files: shReplay("[error] /p/src/main/scala/Main.scala:1:12: object lihaoyi is not a member of package com\n[error] import com.lihaoyi.pprint\n[error]            ^")},
		{n: 130, args: []string{"bash", "s.sh"}, want: []string{"libxcb-cursor0"}, files: shReplay("qt.qpa.plugin: Could not load the Qt platform plugin \"xcb\" in \"\" even though it was found.\nThis application failed to start because no Qt platform plugin could be initialized. Reinstalling the application may fix this problem.")},
	}
}

// shReplay is a command that prints text and fails, for the tools a test can't expect to be there.
func shReplay(text string) map[string]string {
	return map[string]string{"error.txt": text + "\n", "s.sh": "cat error.txt >&2\nexit 1\n"}
}

// javaReplay is a Java program that prints text, as a build tool would, and fails.
func javaReplay(text string) map[string]string {
	return map[string]string{"App.java": "public class App { public static void main(String[] a) { System.err.print(" + strconv.Quote(text+"\n") + "); System.exit(1); } }\n"}
}

// refusedApp tries host port like a database client, and fails the way its driver words it.
func refusedApp(prefix, port string) string {
	return "require('net').connect(" + port + ", '127.0.0.1').on('error', e => { console.error(" + strconv.Quote(prefix+": ") + " + e.message); console.error(e.stack); process.exit(1) })\n"
}

// holdWith listens on port in this test process, as another program would.
func holdWith(t *testing.T, port string) {
	l, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
}

// holdAll listens on port on every address, as a server started with no host does. On Windows,
// a program can still take [::]:port while another holds only 127.0.0.1:port.
func holdAll(t *testing.T, port string) {
	l, err := net.Listen("tcp", ":"+port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
}

type breakResult struct {
	n             int
	real          bool
	score, detail string
}

// runBreak runs unbotch on one broken project, answering yes to every question, and scores it.
func runBreak(t *testing.T, c breakCase) breakResult {
	r := breakResult{n: c.n, real: c.real}
	if c.skip != "" {
		r.score, r.detail = "NOT RUN", c.skip
		return r
	}
	dir := testkit.Setup(t, c.files)
	if c.setup != nil {
		c.setup(t, dir)
	}
	cmd := exec.Command(testkit.Bin(), c.args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "UNBOTCH_ASK=parent", "UNBOTCH_CONFIG_DIR="+t.TempDir())
	// Each question is answered on its own: yes, but never to stopping a process.
	stdin, _ := cmd.StdinPipe()
	stderr, _ := cmd.StderrPipe()
	var out checks.Tail // both streams write to it at once: tail takes a lock
	cmd.Stdout = &out
	cmd.WaitDelay = 5 * time.Second
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := sc.Text()
			out.Write([]byte(line + "\n"))
			if q, ok := strings.CutPrefix(line, term.AskMark); ok {
				answer := "y"
				if regexp.MustCompile(`(?i)\bstop\b|\bkill\b|taskkill`).MatchString(q) {
					answer = "n"
				}
				fmt.Fprintln(stdin, answer)
			}
		}
		done <- cmd.Wait()
	}()
	select {
	case <-done:
	case <-time.After(120 * time.Second):
		checks.StopTree(cmd.Process.Pid)
		<-done
	}
	raw, _ := out.Snapshot()
	text := checks.Ansi.ReplaceAllString(string(raw), "")
	text = strings.ReplaceAll(text, "Why it failed (likely, not certain): ", "Why it failed: ")
	why := regexp.MustCompile(`(?s)Why it failed: .*`).FindString(text)
	if i := strings.Index(why, "\n> "); i > 0 {
		why = why[:i] // the first diagnosis only
	}
	why = regexp.MustCompile(`(?m)^  earlier  .*$`).ReplaceAllString(why, "") // told, but not as the cause: no points for it
	low := strings.ToLower(why)
	applied := strings.Contains(text, "Fixing: ")
	cause := firstLine(strings.TrimPrefix(why, "Why it failed: "))
	switch {
	case applied && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 0 && strings.Contains(text, "OK"):
		r.score, r.detail = "FIXED", firstLine(text[strings.Index(text, "Fixing: ")+8:])
	case !applied && why == "" && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 0:
		r.score, r.detail = "NOT REPRODUCED", "it ran fine here, with nothing fixed"
	case why == "" || strings.Contains(why, "I don't recognise"):
		r.score, r.detail = "DOESN'T KNOW", cause
	case echoed(text, cause) || strings.HasPrefix(cause, "the program stopped with its own error"):
		r.score, r.detail = "DOESN'T KNOW", "(repeats the error) "+cause
	case containsAny(low, c.want):
		r.score, r.detail = "EXPLAINED", cause
	default:
		r.score, r.detail = "WRONG", cause
	}
	return r
}

// echoed says whether an explanation only repeats the program's own error: its words are
// already in the output before unbotch's "Why it failed".
func echoed(text, cause string) bool {
	before, _, _ := strings.Cut(text, "Why it failed: ")
	c := strings.TrimSuffix(cause, "...")
	return len(c) > 20 && strings.Contains(before, c)
}

func containsAny(s string, words []string) bool {
	for _, w := range words {
		if strings.Contains(s, strings.ToLower(w)) {
			return true
		}
	}
	return false
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 120 {
		s = s[:120] + "..."
	}
	return s
}

func TestBreakThings(t *testing.T) {
	which := os.Getenv("UNBOTCH_BREAK")
	if which == "" || os.Getenv("CI") == "" {
		t.Skip("CI only: UNBOTCH_BREAK=work (or held, or all) breaks things on purpose and scores unbotch")
	}
	held := heldBack(t)
	var results []breakResult
	for _, c := range breakCases(t) {
		c.held = held[c.n]
		if which == "work" && c.held || which == "held" && !c.held {
			continue
		}
		c := c
		t.Run(strconv.Itoa(c.n), func(t *testing.T) {
			r := runBreak(t, c)
			t.Logf("%d %s: %s", r.n, r.score, r.detail)
			results = append(results, r)
		})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].n < results[j].n })
	counts := map[string]map[bool]int{}
	var b strings.Builder
	b.WriteString("| # | kind | score | what it said |\n|---|---|---|---|\n")
	for _, r := range results {
		kind := "replayed"
		if r.real {
			kind = "real"
		}
		if counts[r.score] == nil {
			counts[r.score] = map[bool]int{}
		}
		counts[r.score][r.real]++
		fmt.Fprintf(&b, "| %d | %s | %s | %s |\n", r.n, kind, r.score, strings.ReplaceAll(r.detail, "|", "\\|"))
	}
	b.WriteString("\n| score | real | replayed |\n|---|---|---|\n")
	for _, s := range []string{"FIXED", "EXPLAINED", "DOESN'T KNOW", "WRONG", "NOT REPRODUCED", "NOT RUN"} {
		fmt.Fprintf(&b, "| %s | %d | %d |\n", s, counts[s][true], counts[s][false])
	}
	t.Log("\n" + b.String())
	if f := os.Getenv("UNBOTCH_BREAK_OUT"); f != "" {
		os.WriteFile(f, []byte(b.String()), 0o644)
	}
}

// heldBack reads which problems docs/problems.md holds back.
func heldBack(t *testing.T) map[int]bool {
	b, err := os.ReadFile(filepath.Join("docs", "problems.md"))
	if err != nil {
		t.Fatal(err)
	}
	held := map[int]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "| ") && strings.HasSuffix(strings.TrimSpace(l), "held back |") {
			if n, err := strconv.Atoi(strings.TrimSpace(strings.Split(l, "|")[1])); err == nil {
				held[n] = true
			}
		}
	}
	if len(held) != 30 {
		t.Fatalf("docs/problems.md should hold back 30, found %d", len(held))
	}
	return held
}

var _ = node
