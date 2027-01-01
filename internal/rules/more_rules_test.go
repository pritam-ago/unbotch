package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// A rule case: real error text, what the diagnosis must say, and its fix.
type ruleCase struct {
	name, lang, out string
	want            string            // in the cause, a check or the advice
	fix             string            // in the first fix; "" means it can only explain; "?" means it depends on this machine
	files           map[string]string // a project to run it in
}

var moreCases = []ruleCase{
	{name: "node openssl", lang: "node", out: "node:internal/crypto/hash:71\n  this[kHandle] = new _Hash(algorithm, xofLen);\n  ^\n\nError: error:0308010C:digital envelope routines::unsupported\n    at new Hash (node:internal/crypto/hash:71:19)\n    at Object.createHash (node:crypto:133:10)\n    at module.exports (/app/node_modules/webpack/lib/util/createHash.js:135:53) {\n  opensslErrorStack: [ 'error:03000086:digital envelope routines::initialization error' ],\n  library: 'digital envelope routines',\n  reason: 'unsupported',\n  code: 'ERR_OSSL_EVP_UNSUPPORTED'\n}\n",
		want: "turned off", fix: "--openssl-legacy-provider"},
	{name: "npm eresolve", lang: "node", out: "npm ERR! code ERESOLVE\nnpm ERR! ERESOLVE unable to resolve dependency tree\nnpm ERR! \nnpm ERR! While resolving: shop@0.1.0\nnpm ERR! Found: react@18.2.0\nnpm ERR! node_modules/react\nnpm ERR!   react@\"^18.2.0\" from the root project\nnpm ERR! \nnpm ERR! Could not resolve dependency:\nnpm ERR! peer react@\"^16.8.5 || ^17.0.0\" from react-beautiful-dnd@13.1.1\n", want: "react-beautiful-dnd@13.1.1 wants react@\"^16.8.5 || ^17.0.0\", but the project has react@18.2.0", fix: "--legacy-peer-deps"},
	{name: "npm 10 eresolve", lang: "node", out: "npm error code ERESOLVE\nnpm error ERESOLVE could not resolve\nnpm error Found: eslint@9.0.0\nnpm error Could not resolve dependency:\nnpm error peer eslint@\"^8.0.0\" from eslint-plugin-react@7.30.0\n", want: "eslint-plugin-react@7.30.0 wants eslint@\"^8.0.0\"", fix: "--legacy-peer-deps"},
	{name: "native module for other node", lang: "node", out: "Error: The module '/app/node_modules/bcrypt/lib/binding/napi-v3/bcrypt_lib.node'\nwas compiled against a different Node.js version using\nNODE_MODULE_VERSION 108. This version of Node.js requires\nNODE_MODULE_VERSION 115. Please try re-compiling or re-installing\nthe module (for instance, using `npm rebuild` or `npm install`).\n", want: "bcrypt was built for Node 18, but this is Node 20", fix: "npm rebuild"},
	{name: "esbuild other platform", lang: "node", out: "Error: \nYou installed esbuild for another platform than the one you're currently using.\nThis won't work because esbuild is written with native code and needs to\ninstall a platform-specific binary executable.\n\nSpecifically the \"@esbuild/win32-x64\" package is present but this platform\nneeds the \"@esbuild/linux-x64\" package instead.\n", want: "installed on another system", fix: ""},
	{name: "rollup other platform", lang: "node", out: "Error: Cannot find module @rollup/rollup-linux-x64-gnu. npm has a bug related to optional dependencies (https://github.com/npm/cli/issues/4828). Please try `npm i` again after removing both package-lock.json and node_modules directory.\n", want: "delete node_modules", fix: ""},
	{name: "sharp other platform", lang: "node", out: "Error: Could not load the \"sharp\" module using the linux-x64 runtime\nPossible solutions:\n- Ensure optional dependencies can be installed:\n    npm install --include=optional sharp\n", want: "installed on another system", fix: ""},
	{name: "yarn engine", lang: "node", out: "error vite@5.0.0: The engine \"node\" is incompatible with this module. Expected version \"^18.0.0 || >=20.0.0\". Got \"16.20.0\"\nerror Found incompatible module.\n", want: "vite@5.0.0 needs Node ^18.0.0 || >=20.0.0, and this is Node 16.20.0", fix: ""},
	{name: "npm engine strict", lang: "node", out: "npm ERR! code EBADENGINE\nnpm ERR! engine Unsupported engine\nnpm ERR! engine Not compatible with your version of node/npm: vite@5.0.0\nnpm ERR! notsup Required: {\"node\":\"^18.0.0 || >=20.0.0\"}\nnpm ERR! notsup Actual:   {\"npm\":\"8.19.4\",\"node\":\"v16.20.0\"}\n", want: "vite@5.0.0 needs Node ^18.0.0 || >=20.0.0, and this is Node 16.20.0", fix: ""},
	{name: "prisma not generated", lang: "node", out: "/app/node_modules/.prisma/client/index.js:3\n    throw new Error(\n    ^\n\nError: @prisma/client did not initialize yet. Please run \"prisma generate\" and try to import it again.\n", want: "Prisma client hasn't been generated", fix: "prisma generate"},
	{name: "postgres password", lang: "node", out: "error: password authentication failed for user \"shop\"\n    at Parser.parseErrorMessage (/app/node_modules/pg-protocol/dist/parser.js:283:98)\n", want: "refused the user name or password (user shop)", fix: "", files: map[string]string{".env": "DATABASE_URL=postgres://shop:hunter2@localhost:5432/shop\n"}},
	{name: "mysql password", lang: "python", out: "pymysql.err.OperationalError: (1045, \"Access denied for user 'root'@'localhost' (using password: YES)\")\n", want: "refused the user name or password (user root)", fix: ""},
	{name: "mongo password", lang: "node", out: "MongoServerError: bad auth : Authentication failed.\n    at Connection.onMessage (/app/node_modules/mongodb/lib/cmap/connection.js:202:26)\n", want: "refused the user name or password", fix: ""},
	{name: "postgres no database", lang: "python", out: "psycopg2.OperationalError: connection to server at \"localhost\" (127.0.0.1), port 5432 failed: FATAL:  database \"shop\" does not exist\n", want: "has no database called shop", fix: ""},
	{name: "mysql no database", lang: "node", out: "Error: Unknown database 'shop'\n    code: 'ER_BAD_DB_ERROR',\n", want: "has no database called shop", fix: ""},
	{name: "postgres no table", lang: "node", out: "error: relation \"users\" does not exist\n    at Parser.parseErrorMessage (/app/node_modules/pg-protocol/dist/parser.js:283:98)\n", want: "no table users", fix: "npm run db:migrate", files: map[string]string{"package.json": `{"scripts":{"start":"node index.js","db:migrate":"knex migrate:latest"}}`}},
	{name: "sqlite no table django", lang: "python", out: "django.db.utils.OperationalError: no such table: blog_post\n", want: "no table blog_post", fix: "manage.py migrate", files: map[string]string{"manage.py": ""}},
	{name: "prisma no table", lang: "node", out: "PrismaClientKnownRequestError: \nInvalid `prisma.user.findMany()` invocation:\n\nThe table `public.User` does not exist in the current database.\n", want: "no table public.User", fix: "prisma migrate deploy", files: map[string]string{"prisma/schema.prisma": ""}},
	{name: "mysql no table", lang: "java", out: "java.sql.SQLSyntaxErrorException: Table 'shop.orders' doesn't exist\n", want: "no table shop.orders", fix: ""},
	{name: "atlas ip", lang: "node", out: "MongooseServerSelectionError: Could not connect to any servers in your MongoDB Atlas cluster. One common reason is that you're trying to access the database from an IP that isn't whitelisted. Make sure your current IP address is on your Atlas cluster's IP whitelist: https://www.mongodb.com/docs/atlas/security-whitelist/\n", want: "isn't on the cluster's access list", fix: ""},
	{name: "node dns", lang: "node", out: "Error: getaddrinfo ENOTFOUND api.nosuchplace.invalid\n    at GetAddrInfoReqWrap.onlookup [as oncomplete] (node:dns:107:26)\n", want: "api.nosuchplace.invalid doesn't resolve on this machine either", fix: ""},
	{name: "go dns", lang: "go", out: "dial tcp: lookup api.nosuchplace.invalid: no such host\n", want: "api.nosuchplace.invalid doesn't resolve", fix: ""},
	{name: "postgres dns", lang: "python", out: "psycopg2.OperationalError: could not translate host name \"dbhost.nosuchplace.invalid\" to address: Name or service not known\n", want: "dbhost.nosuchplace.invalid doesn't resolve", fix: ""},
	{name: "docker-only host", lang: "node", out: "Error: getaddrinfo ENOTFOUND db\n    at GetAddrInfoReqWrap.onlookup [as oncomplete] (node:dns:107:26)\n", want: "db is a service in docker-compose.yml", fix: "", files: map[string]string{"docker-compose.yml": "services:\n  db:\n    image: postgres:16\n    ports:\n      - \"5432:5432\"\n  web:\n    build: .\nvolumes:\n  data:\n"}},
	{name: "node self-signed", lang: "node", out: "Error: self-signed certificate in certificate chain\n    at TLSSocket.onConnectSecure (node:_tls_wrap:1674:34) {\n  code: 'SELF_SIGNED_CERT_IN_CHAIN'\n}\n", want: "NODE_EXTRA_CA_CERTS", fix: ""},
	{name: "python cert", lang: "python", out: "requests.exceptions.SSLError: HTTPSConnectionPool(host='api.example.com', port=443): Max retries exceeded with url: / (Caused by SSLError(SSLCertVerificationError(1, '[SSL: CERTIFICATE_VERIFY_FAILED] certificate verify failed: unable to get local issuer certificate (_ssl.c:1006)')))\n", want: "REQUESTS_CA_BUNDLE", fix: ""},
	{name: "go cert", lang: "go", out: "Get \"https://api.example.com\": tls: failed to verify certificate: x509: certificate signed by unknown authority\n", want: "don't turn certificate checks off", fix: ""},
	{name: "docker pull access denied", lang: "", out: "Unable to find image 'acme/api:latest' locally\ndocker: Error response from daemon: pull access denied for acme/api, repository does not exist or may require 'docker login'\n", want: "docker login", fix: ""},
	{name: "minio is gone from docker hub", lang: "", out: "Error response from daemon: pull access denied for minio/minio, repository does not exist or may require 'docker login'\n", want: "gone from Docker Hub", fix: ""},
	{name: "docker pull access denied compose build", lang: "", out: "Unable to find image 'acme/api:latest' locally\ndocker: Error response from daemon: pull access denied for acme/api, repository does not exist or may require 'docker login'\n", want: "docker compose build", fix: "", files: map[string]string{"docker-compose.yml": "services:\n  api:\n    image: acme/api:latest\n    build: .\n"}},
	{name: "docker pull access denied compose build variable", lang: "", out: "Unable to find image 'acme/api:latest' locally\ndocker: Error response from daemon: pull access denied for acme/api, repository does not exist or may require 'docker login'\n", want: "docker compose build", fix: "", files: map[string]string{"docker-compose.yml": "services:\n  api:\n    image: acme/api:${TAG:-latest}\n    build: .\n"}},
	{name: "docker pull access denied other registry", lang: "", out: "Unable to find image 'ghcr.io/acme/api:latest' locally\ndocker: Error response from daemon: pull access denied for ghcr.io/acme/api, repository does not exist or may require 'docker login'\n", want: "docker login ghcr.io", fix: ""},
	{name: "docker not running linux", lang: "", out: "Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?\n", want: "Docker", fix: "?"},
	{name: "docker not running windows", lang: "", out: "error during connect: Get \"http://%2F%2F.%2Fpipe%2FdockerDesktopLinuxEngine/v1.47/containers/json\": open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified.\n", want: "Docker", fix: "?"},
	{name: "crlf script", lang: "", out: "/usr/bin/env: 'bash\r': No such file or directory\n", want: "entrypoint.sh", fix: "", files: map[string]string{"entrypoint.sh": "#!/usr/bin/env bash\r\necho starting\r\n", "ok.sh": "#!/bin/sh\necho fine\n"}},
	{name: "crlf command", lang: "", out: "./build.sh: line 2: $'\\r': command not found\n", want: "Windows line endings", fix: ""},
	{name: "node watcher limit", lang: "node", out: "node:internal/fs/watchers:247\n    const error = new UVException({\n                  ^\n\nError: ENOSPC: System limit for number of file watchers reached, watch '/home/me/shop/src'\n    at FSWatcher.<computed> (node:internal/fs/watchers:247:19)\n    at Object.watch (node:fs:2315:34)\n    at createFsWatchInstance (/home/me/shop/node_modules/chokidar/lib/nodefs-handler.js:119:15)\n",
		want: "limit on how many files one user can watch", fix: "CHOKIDAR_USEPOLLING=true"},
	{name: "nextjs watcher limit", lang: "", out: "Watchpack Error (watcher): Error: ENOSPC: System limit for number of file watchers reached, watch '/home/me/shop'\n",
		want: "limit on how many files one user can watch", fix: "WATCHPACK_POLLING=true"},
	{name: "python watcher limit", lang: "python", out: "Traceback (most recent call last):\n  File \"/home/me/site/.venv/lib/python3.12/site-packages/watchdog/observers/inotify_c.py\", line 442, in _raise_error\n    raise OSError(errno.ENOSPC, \"inotify watch limit reached\")\nOSError: [Errno 28] inotify watch limit reached\n",
		want: "sudo sysctl fs.inotify.max_user_watches=524288", fix: ""},
	{name: "node disk full", lang: "node", out: "node:fs:2430\n    return binding.writeFileUtf8(\n                   ^\n\nError: ENOSPC: no space left on device, write\n    at Object.writeFileSync (node:fs:2430:20)\n    at Object.<anonymous> (/app/save.js:1:15) {\n  errno: -28,\n  code: 'ENOSPC',\n  syscall: 'write'\n}\n\nNode.js v22.24.0\n", want: "the disk is full", fix: ""},
	{name: "node disk full, printed by the program", lang: "node", out: "Error: ENOSPC: no space left on device, write\n", want: "the disk is full", fix: ""},
	{name: "node disk full, language unknown", lang: "", out: "Error: ENOSPC: no space left on device, write\n", want: "the disk is full", fix: ""},
	{name: "node watcher limit, older words", lang: "node", out: "Error: ENOSPC: no space left on device, watch '/home/me/shop/src'\n    at FSWatcher.start (fs.js:1382:26)\n", want: "limit on how many files one user can watch", fix: "CHOKIDAR_USEPOLLING=true"},
	{name: "disk really full", lang: "go", out: "2026/12/28 10:00:00 write /home/me/app/data/log.db: no space left on device\nexit status 1\n", want: "the disk is full", fix: ""},
	{name: "go vendor extra module", lang: "go", out: "go: inconsistent vendoring in /home/me/app:\n\texample.com/gone@v1.0.0: is marked as explicit in vendor/modules.txt, but not explicitly required in go.mod\n\n\tTo ignore the vendor directory, use -mod=readonly or -mod=mod.\n\tTo sync the vendor directory, run:\n\t\tgo mod vendor\n",
		want: "example.com/gone@v1.0.0 is marked as explicit in vendor/modules.txt", fix: "go mod vendor"},
	{name: "go vendor missing module", lang: "go", out: "go: inconsistent vendoring in /home/me/app:\n\tgolang.org/x/text@v0.3.8: is explicitly required in go.mod, but not marked as explicit in vendor/modules.txt\n\tgithub.com/google/uuid@v1.6.0: is explicitly required in go.mod, but not marked as explicit in vendor/modules.txt\n\n\tTo ignore the vendor directory, use -mod=readonly or -mod=mod.\n\tTo sync the vendor directory, run:\n\t\tgo mod vendor\n",
		want: "and 1 more modules like it", fix: "go mod vendor"},
	{name: "go.sum out of step", lang: "go", out: "main.go:4:2: missing go.sum entry for module providing package github.com/google/uuid (imported by app); to add:\n\tgo get app\n", want: "out of step", fix: "go mod tidy"},
	{name: "go too old", lang: "go", out: "go: go.mod requires go >= 1.23.0 (running go 1.21.5; GOTOOLCHAIN=local)\n", want: "needs Go 1.23.0, and this is Go 1.21.5", fix: "GOTOOLCHAIN=auto"},
	{name: "go much too old", lang: "go", out: "# example.com/app\nnote: module requires Go 1.22\n./main.go:5:2: undefined: slices\n", want: "needs Go 1.22", fix: ""},
	{name: "cgo no compiler", lang: "go", out: "# runtime/cgo\ncgo: C compiler \"gcc\" not found: exec: \"gcc\": executable file not found in %PATH%\n", want: "needs a C compiler", fix: ""},
	{name: "sqlite without cgo", lang: "go", out: "2024/05/01 10:00:00 Binary was compiled with 'CGO_ENABLED=0', go-sqlite3 requires cgo to work. This is a stub\n", want: "needs cgo", fix: ""},
	{name: "go private module", lang: "go", out: "go: github.com/acme/secret@v1.2.0: reading github.com/acme/secret/go.mod at revision v1.2.0: git ls-remote -q origin in /root/go/pkg/mod/cache/vcs/abc: exit status 128:\n\tfatal: could not read Username for 'https://github.com': terminal prompts disabled\nConfirm the import path was entered correctly.\nIf this is a private repository, see https://golang.org/doc/faq#git_https for additional information.\n", want: "GOPRIVATE=github.com/acme/*", fix: ""},
	{name: "pip needs msvc", lang: "python", out: "      error: Microsoft Visual C++ 14.0 or greater is required. Get it with \"Microsoft C++ Build Tools\": https://visualstudio.microsoft.com/visual-cpp-build-tools/\n      [end of output]\n  ERROR: Failed building wheel for mysqlclient\n", want: "build mysqlclient from source", fix: ""},
	{name: "pip needs gcc", lang: "python", out: "error: command 'gcc' failed: No such file or directory\n  ERROR: Failed building wheel for psycopg2\n", want: "needs a C compiler", fix: ""},
	{name: "django unapplied", lang: "python", out: "You have 18 unapplied migration(s). Your project may not work properly until you apply the migrations for app(s): admin, auth, contenttypes, sessions.\nRun 'python manage.py migrate' to apply them.\n", want: "18 migrations haven't been applied", fix: "manage.py migrate", files: map[string]string{"manage.py": ""}},
	{name: "gradle java home", lang: "java", out: "\nERROR: JAVA_HOME is not set and no 'java' command could be found in your PATH.\n\nPlease set the JAVA_HOME variable in your environment to match the\nlocation of your Java installation.\n", want: "JAVA_HOME", fix: "?"},
	{name: "maven java home", lang: "java", out: "The JAVA_HOME environment variable is not defined correctly,\nthis environment variable is needed to run this program.\n", want: "JAVA_HOME", fix: "?"},
	{name: "maven release", lang: "java", out: "[ERROR] Failed to execute goal org.apache.maven.plugins:maven-compiler-plugin:3.11.0:compile (default-compile) on project demo: Fatal error compiling: error: release version 21 not supported -> [Help 1]\n", want: "the build asks for Java 21", fix: ""},
	{name: "javac target", lang: "java", out: "error: invalid target release: 17\n", want: "the build asks for Java 17", fix: ""},
}

func TestMoreRules(t *testing.T) {
	for _, c := range moreCases {
		t.Run(c.name, func(t *testing.T) { checkRule(t, c) })
	}
}

func checkRule(t *testing.T, c ruleCase) {
	if c.files != nil {
		wd, _ := os.Getwd()
		os.Chdir(testkit.Setup(t, c.files))
		defer os.Chdir(wd)
	}
	if strings.Contains(c.out, ".invalid") {
		testkit.NoSuchHost(t)
	}
	cmd := map[string][]string{"node": {"npm", "start"}, "python": {"python", "app.py"}, "go": {"go", "run", "."}, "java": {"mvn", "compile"}}[c.lang]
	d := Diagnose(&Target{Lang: c.lang, Cmd: cmd}, &Result{Exit: 1, Out: c.out})
	all := d.Cause + "\n" + strings.Join(d.Checks, "\n") + "\n" + strings.Join(d.Advice, "\n")
	if !strings.Contains(all, c.want) {
		t.Errorf("want %q in:\n%s", c.want, all)
	}
	switch {
	case c.fix == "?":
	case c.fix == "" && len(d.Fixes) > 0:
		t.Errorf("it can only explain, but offers %q", d.Fixes[0].Desc)
	case c.fix != "" && (len(d.Fixes) == 0 || !strings.Contains(d.Fixes[0].Desc, c.fix)):
		t.Errorf("want the fix %q, got %+v", c.fix, d.Fixes)
	}
}

// A nested key called build (for example a label) is not the service's build section.
func TestPullAccessDeniedQuietForNestedBuildLabel(t *testing.T) {
	wd, _ := os.Getwd()
	os.Chdir(testkit.Setup(t, map[string]string{
		"docker-compose.yml": "services:\n  api:\n    image: acme/api:latest\n    labels:\n      build: nightly\n",
	}))
	defer os.Chdir(wd)
	out := "Unable to find image 'acme/api:latest' locally\ndocker: Error response from daemon: pull access denied for acme/api, repository does not exist or may require 'docker login'\n"
	d := Diagnose(&Target{}, &Result{Exit: 1, Out: out})
	if d == nil {
		t.Fatal("expected pull access denied diagnosis")
	}
	all := d.Cause + "\n" + strings.Join(d.Advice, "\n")
	if !strings.Contains(all, "docker login") {
		t.Errorf("want typo or login advice, got: %s", all)
	}
	if strings.Contains(all, "docker compose build") {
		t.Errorf("nested label build triggered compose build advice: %s", all)
	}
}

// Node finds packages in parent folders too, so a stray node_modules above the project can hide
// a missing install. Global packages and npx's cache are outside too, but normal: no warning.
func TestRuleOutsideNodeModules(t *testing.T) {
	parent := t.TempDir()
	project := filepath.Join(parent, "shop")
	os.MkdirAll(project, 0o755)
	wd, _ := os.Getwd()
	os.Chdir(project)
	defer os.Chdir(wd)
	stack := func(f string) string {
		return "TypeError: ms is not a function\n    at Object.<anonymous> (" + f + ":3:1)\n"
	}
	checks := func(out string) string {
		d := Diagnose(&Target{Lang: "node", Cmd: []string{"node", "a.js"}}, &Result{Exit: 1, Out: out})
		return strings.Join(d.Checks, "\n")
	}
	above := filepath.Join(parent, "node_modules", "ms", "index.js")
	if c := checks(stack(above)); !strings.Contains(c, "Node loaded ms from "+filepath.Join(parent, "node_modules")+", outside this project") {
		t.Errorf("a parent's node_modules: %s", c)
	}
	global := filepath.Join(t.TempDir(), "npm", "node_modules", "nodemon", "bin", "nodemon.js")
	if c := checks(stack(global)); strings.Contains(c, "outside") {
		t.Errorf("a global package isn't a stray one: %s", c)
	}
	if c := checks(stack(filepath.Join("node_modules", "ms", "index.js"))); strings.Contains(c, "outside") {
		t.Errorf("inside the project: %s", c)
	}
}

// A password must never appear in what unbotch says.
func TestRuleNeverShowsPassword(t *testing.T) {
	for _, c := range moreCases {
		if c.name == "postgres password" {
			wd, _ := os.Getwd()
			os.Chdir(testkit.Setup(t, c.files))
			d := Diagnose(&Target{Lang: "node"}, &Result{Exit: 1, Out: c.out})
			os.Chdir(wd)
			if s := fmt.Sprintf("%+v", d); strings.Contains(s, "hunter2") || !strings.Contains(s, "DATABASE_URL") {
				t.Error(s)
			}
		}
	}
}

// Node 17+ tries localhost as ::1 first. A server listening only on 127.0.0.1 then looks refused.
func TestRuleLocalhostIPv6(t *testing.T) {
	p := strconv.Itoa(testkit.FreePort(t))
	testkit.StartPy(t, testkit.ListenPy, p)
	for i := 0; i < 100 && !checks.Listening("127.0.0.1:"+p); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if checks.Listening("[::1]:" + p) {
		t.Skip("something listens on ::1 too")
	}
	out := "MongooseServerSelectionError: connect ECONNREFUSED ::1:" + p + "\n"
	d := Diagnose(&Target{Lang: "node", Cmd: []string{"node", "a.js"}}, &Result{Exit: 1, Out: out})
	if !strings.Contains(d.Cause, "localhost means ::1") || !strings.Contains(strings.Join(d.Advice, " "), "127.0.0.1:"+p) {
		t.Errorf("%+v", d)
	}
}

// Docker's own wording for a busy port goes through the same port checks.
func TestRuleDockerPortAllocated(t *testing.T) {
	p := strconv.Itoa(testkit.FreePort(t))
	out := "Error response from daemon: driver failed programming external connectivity on endpoint shop-db-1: Bind for 0.0.0.0:" + p + " failed: port is already allocated\n"
	d := Diagnose(&Target{Cmd: []string{"docker", "compose", "up"}}, &Result{Exit: 1, Out: out})
	if !strings.Contains(d.Cause, "port "+p+" was taken, but it's free") {
		t.Errorf("%+v", d)
	}
}

// A diagnosis without a fix says so, instead of leaving the user waiting for one.
func TestRuleSaysExplainOnly(t *testing.T) {
	if !checks.Has(checks.Python()) {
		t.Skip("python not installed")
	}
	out, _, _ := testkit.RunIn(t, testkit.Setup(t, map[string]string{"a.py": "x = None\nprint(x.name)\n"}), "a.py")
	if !strings.Contains(out, "I can only explain this one") {
		t.Errorf("explain-only:\n%s", out)
	}
	out, _, _ = testkit.RunIn(t, testkit.Setup(t, map[string]string{"a.py": "import sys\nsys.exit(3)\n"}), "a.py")
	if strings.Contains(out, "I can only explain") {
		t.Errorf("an unknown error isn't explained at all:\n%s", out)
	}
}

// .env has the name but no value: the advice is to fill it in there, not to copy .env.example.
func TestEnvEmptyInDotEnv(t *testing.T) {
	testkit.InDir(t, testkit.Setup(t, map[string]string{
		".env": "UNBOTCH_T_TOKEN=\n", ".env.example": "UNBOTCH_T_TOKEN=\n",
		"app.js": "if (!process.env.UNBOTCH_T_TOKEN) throw new Error('UNBOTCH_T_TOKEN is not set')\n",
	}))
	d := envRule(&Target{Lang: "node", Cmd: []string{"node", "app.js"}}, &Result{Exit: 1, Out: "Error: UNBOTCH_T_TOKEN is not set\n"})
	if d == nil {
		t.Fatal("no diagnosis")
	}
	advice := strings.Join(d.Advice, "\n")
	if !strings.Contains(advice, "fill in UNBOTCH_T_TOKEN in .env") || strings.Contains(advice, "copy") {
		t.Errorf("advice: %q", d.Advice)
	}
}

// The watcher fix changes only this run's environment, so it may run unasked. Rebuilding the
// vendor folder replaces files, so it's always asked.
func TestWatchLimitAndVendoringSafety(t *testing.T) {
	out := "Error: ENOSPC: System limit for number of file watchers reached, watch '/home/me/shop/src'\n    at FSWatcher.<computed> (node:internal/fs/watchers:247:19)\n"
	tg := &Target{Lang: "node", Cmd: []string{"npm", "run", "dev"}}
	d := Diagnose(tg, &Result{Exit: 1, Out: out})
	// Only Linux can check its limit. Elsewhere nothing confirms the cause, so the fix is asked about.
	if strings.Contains(d.Cause, "disk is full") || len(d.Fixes) == 0 || d.Fixes[0].Safe != (runtime.GOOS == "linux") {
		t.Fatalf("want a safe polling fix, got %q %+v", d.Cause, d.Fixes)
	}
	if err := d.Fixes[0].Apply(); err != nil || !tg.HasEnv("CHOKIDAR_USEPOLLING") || !tg.HasEnv("WATCHPACK_POLLING") {
		t.Errorf("the fix didn't set both variables: %v %v", err, tg.Env)
	}
	vendor := "go: inconsistent vendoring in /home/me/app:\n\tgolang.org/x/text@v0.3.8: is explicitly required in go.mod, but not marked as explicit in vendor/modules.txt\n"
	d = Diagnose(&Target{Lang: "go", Cmd: []string{"go", "run", "."}}, &Result{Exit: 1, Out: vendor})
	if len(d.Fixes) == 0 || d.Fixes[0].Safe {
		t.Errorf("go mod vendor must be asked, got %+v", d.Fixes)
	}
}

// go mod tidy rewrites go.mod and go.sum, so -y never runs it unasked.
func TestGoModTidyAsks(t *testing.T) {
	for _, out := range []string{
		"main.go:4:2: missing go.sum entry for module providing package github.com/google/uuid (imported by app); to add:\n\tgo get app\n",
		"go: updates to go.mod needed; to update it:\n\tgo mod tidy\n",
		"main.go:5:2: no required module provides package github.com/google/uuid; to add it:\n\tgo get github.com/google/uuid\n",
	} {
		d := Diagnose(&Target{Lang: "go", Cmd: []string{"go", "run", "."}}, &Result{Exit: 1, Out: out})
		if len(d.Fixes) == 0 || !strings.Contains(d.Fixes[0].Desc, "go mod tidy") || d.Fixes[0].Safe {
			t.Errorf("want go mod tidy, asked first, for %q, got %+v", out, d.Fixes)
		}
	}
}
