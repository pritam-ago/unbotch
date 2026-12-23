package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// More rules, grouped by what they explain. Each was written from real error text,
// which its case in more_rules_test.go repeats.

// ---- Node ----

func nodeMore(t *Target, r *Result) *Diagnosis {
	if strings.Contains(r.out, "ERR_OSSL_EVP_UNSUPPORTED") || strings.Contains(r.out, "0308010C:digital envelope routines") {
		d := &Diagnosis{Cause: "an old webpack (often inside react-scripts 4) uses a hash that Node 17 and newer turned off"}
		if v := nodeVersion(); v != "" {
			d.check("this is Node %s", v)
		}
		opts := strings.TrimSpace(os.Getenv("NODE_OPTIONS") + " --openssl-legacy-provider")
		d.Fixes = []Fix{{Desc: "run with NODE_OPTIONS=--openssl-legacy-provider", Safe: true,
			Keep:  "upgrade to react-scripts 5 or webpack 5, which don't need it",
			Apply: func() error { t.setEnv("NODE_OPTIONS", opts); return nil }}}
		return d
	}
	if strings.Contains(r.out, "ERESOLVE") {
		d := &Diagnosis{Cause: "npm found a version clash between packages"}
		found, peer := find(`Found: (\S+)`, r.out), find(`peer (\S+@"[^"]*"|\S+) from (\S+)`, r.out)
		if found != nil && peer != nil {
			d.Cause = fmt.Sprintf("npm found a version clash: %s wants %s, but the project has %s", peer[2], peer[1], found[1])
		}
		d.advise("the lasting fix: upgrade the package that wants the older version, if a newer one supports yours")
		d.Fixes = []Fix{{Desc: "install anyway with npm install --legacy-peer-deps (the clash may still break at runtime)",
			Apply: func() error { return loud("npm", "install", "--legacy-peer-deps") }}}
		return d
	}
	if m := find(`NODE_MODULE_VERSION (\d+)\. This version of Node\.js requires\s+NODE_MODULE_VERSION (\d+)`, r.out); m != nil {
		pkg := "a native package"
		if p := find(`node_modules[\\/]((?:@[^\\/]+[\\/])?[^\\/]+)`, r.out); p != nil {
			pkg = strings.ReplaceAll(p[1], `\`, "/")
		}
		d := &Diagnosis{Cause: fmt.Sprintf("%s was built for Node %s, but this is Node %s", pkg, nodeABI(m[1]), nodeABI(m[2]))}
		d.check("native packages are compiled for one Node version. Switching Node (nvm, an upgrade) needs a rebuild")
		d.Fixes = []Fix{{Desc: "rebuild native packages for this Node (npm rebuild)", Safe: true,
			Apply: func() error { return loud("npm", "rebuild") }}}
		return d
	}
	if m := find(`installed (esbuild) for another platform|Cannot find module (@rollup/rollup-[\w-]+)|Could not load the "(sharp)" module using the`, r.out); m != nil {
		d := &Diagnosis{Cause: m[1] + m[2] + m[3] + " has native code, and node_modules was installed on another system"}
		d.check("node_modules copied from another computer, a synced folder or a Docker volume does this")
		d.advise("delete node_modules and run %s install here. I won't delete it for you", npmTool())
		return d
	}
	yarn := find(`error (\S+): The engine "node" is incompatible with this module\. Expected version "([^"]+)"\. Got "([^"]+)"`, r.out)
	if npm := find(`(?s)ERR! engine Not compatible with your version of node/npm: (\S+).*?Required: \{"node":"([^"]+)"\}.*?"node":"v?([^"]+)"`, r.out); yarn == nil && npm != nil {
		yarn = npm
	}
	if yarn != nil {
		d := &Diagnosis{Cause: fmt.Sprintf("%s needs Node %s, and this is Node %s", yarn[1], yarn[2], yarn[3])}
		d.advise("install a Node version it supports (nvm, fnm or nodejs.org), then open a new terminal")
		return d
	}
	if strings.Contains(r.out, "@prisma/client did not initialize yet") {
		d := &Diagnosis{Cause: "the Prisma client hasn't been generated from your schema yet"}
		d.Fixes = []Fix{{Desc: "generate it (npx prisma generate)", Safe: true, Keep: "add \"postinstall\": \"prisma generate\" to package.json scripts",
			Apply: func() error { return loud("npx", "--no", "prisma", "generate") }}}
		return d
	}
	return nil
}

func nodeVersion() string {
	out, err := quiet(5*time.Second, nil, "node", "--version")
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(out), "v")
}

// nodeABI turns a NODE_MODULE_VERSION into the Node release that uses it.
func nodeABI(v string) string {
	m := map[string]string{"64": "10", "72": "12", "79": "13", "83": "14", "88": "15", "93": "16", "102": "17",
		"108": "18", "111": "19", "115": "20", "120": "21", "127": "22", "131": "23", "137": "24"}
	if n := m[v]; n != "" {
		return n
	}
	return "with module version " + v
}

var moduleFile = regexp.MustCompile(`((?:[A-Za-z]:)?[\\/][^\s:()'"]*?[\\/]node_modules)[\\/]((?:@[^\\/\s]+[\\/])?[^\\/\s:()'"]+)`)

// outsideModule finds a package Node loaded from a node_modules folder above this project:
// Node looks there when the project's own node_modules lacks it. Global packages and
// npx's cache are outside the project too, but they're where they belong.
func outsideModule(out string) (pkg, dir string) {
	for _, m := range moduleFile.FindAllStringSubmatch(out, -1) {
		if filepath.IsAbs(m[1]) && relPath(m[1]) == "" && isAbove(filepath.Dir(m[1])) {
			return strings.ReplaceAll(m[2], `\`, "/"), m[1]
		}
	}
	return "", ""
}

// ---- databases, for every language ----

func dbRules(t *Target, r *Result) *Diagnosis {
	if strings.Contains(r.out, "MongoDB Atlas cluster") && strings.Contains(r.out, "IP") {
		d := &Diagnosis{Cause: "MongoDB Atlas refused this computer: its IP address isn't on the cluster's access list"}
		d.advise("in Atlas: Network Access, Add IP Address, Add Current IP Address. A home IP can change, so this comes back")
		return d
	}
	if m := find(`password authentication failed for user "([^"]+)"|Access denied for user '([^']+)'@|bad auth|Authentication failed\.|P1000: Authentication failed|SQLSTATE\[28000\]`, r.out); m != nil {
		d := &Diagnosis{Cause: "the database is running, but it refused the user name or password"}
		if u := m[1] + m[2]; u != "" {
			d.Cause += " (user " + u + ")"
		}
		if k := dbURLVar(); k != "" {
			d.check("the connection settings are in .env as %s (value not shown)", k)
		}
		d.advise("compare the user and password with the database's own. In a URL, a password with @, # or / must be URL-encoded")
		return d
	}
	if m := find(`database "([^"]+)" does not exist|Unknown database '([^']+)'`, r.out); m != nil {
		name := m[1] + m[2]
		d := &Diagnosis{Cause: "the database server is up, but it has no database called " + name}
		d.advise("create it (PostgreSQL: createdb %s, MySQL: CREATE DATABASE %s;), or run the project's setup script if it has one", name, name)
		return d
	}
	if m := find("relation \"([^\"]+)\" does not exist|no such table: (\\S+)|Table '([^']+)' doesn't exist|The table `([^`]+)` does not exist", r.out); m != nil {
		d := &Diagnosis{Cause: "the database has no table " + m[1] + m[2] + m[3] + m[4] + " yet, so the migrations probably haven't run"}
		if cmd := migrateCommand(); cmd != nil {
			d.check("this project migrates with: %s", strings.Join(cmd, " "))
			d.Fixes = []Fix{{Desc: "run the migrations (" + strings.Join(cmd, " ") + ")",
				Apply: func() error { return loud(cmd[0], cmd[1:]...) }}}
		} else {
			d.advise("run the project's migration command. I couldn't find one here")
		}
		return d
	}
	return nil
}

// dbURLVar names the .env variable that holds a database address, never its value.
func dbURLVar() string {
	for k, v := range parseEnvFile(".env") {
		if strings.Contains(v, "://") && regexp.MustCompile(`(?i)DATABASE|DB|MONGO|POSTGRES|MYSQL|SQL`).MatchString(k) {
			return k
		}
	}
	return ""
}

// migrateCommand finds how this project creates its tables. Commands that can wipe data,
// like prisma migrate dev, are never chosen.
func migrateCommand() []string {
	if p, _ := readPkg(); p != nil {
		for _, k := range []string{"migrate", "db:migrate", "migrate:latest", "migration:run", "db:push"} {
			if p.Scripts[k] != "" {
				return []string{npmTool(), "run", k}
			}
		}
	}
	switch {
	case exists("manage.py"):
		return []string{python(), "manage.py", "migrate"}
	case exists(filepath.Join("prisma", "schema.prisma")):
		return []string{"npx", "--no", "prisma", "migrate", "deploy"}
	case exists("alembic.ini"):
		return []string{"alembic", "upgrade", "head"}
	case exists("knexfile.js") || exists("knexfile.ts"):
		return []string{"npx", "--no", "knex", "migrate:latest"}
	case exists(".sequelizerc"):
		return []string{"npx", "--no", "sequelize-cli", "db:migrate"}
	}
	return nil
}

// ipv6Local: Node 17 and newer try localhost as ::1 first. A server that only listens on
// 127.0.0.1 then refuses, though it's running. Checked on this machine before saying so.
func ipv6Local(t *Target, r *Result) *Diagnosis {
	m := find(`(?:ECONNREFUSED|refused)[^\n]*?(?:\[::1\]|::1):(\d{2,5})`, r.out)
	if m == nil || !listening("127.0.0.1:"+m[1]) || listening("[::1]:"+m[1]) {
		return nil
	}
	d := &Diagnosis{Cause: "localhost means ::1 (IPv6) here, but the server only listens on 127.0.0.1 (IPv4)"}
	d.check("I connected to 127.0.0.1:%s fine, and ::1:%s refused", m[1], m[1])
	d.advise("use 127.0.0.1:%s instead of localhost:%s in the address", m[1], m[1])
	return d
}

// ---- network ----

func netRules(t *Target, r *Result) *Diagnosis {
	if host := lookupFailed(r.out); host != "" {
		if f, port := composeService(host); f != "" {
			d := &Diagnosis{Cause: host + " is a service in " + f + ": that name only works inside Docker's network"}
			if port != "" {
				d.advise("outside Docker, use localhost:%s, the port %s publishes", port, host)
			} else {
				d.advise("outside Docker, use localhost and publish the service's port in %s", f)
			}
			return d
		}
	}
	if host := lookupFailed(r.out); host != "" {
		d := &Diagnosis{Cause: "it couldn't find the address of " + host}
		switch found, known := lookupAgain(host); {
		case found:
			d.check("%s resolves now, so the network or DNS was down for a moment", host)
			d.Fixes = []Fix{{Desc: "run it again", Safe: true, Apply: func() error { return nil }}}
			return d
		case !known:
			d.check("I couldn't look it up here either: this machine's DNS didn't answer")
			d.advise("check that you're online (and on the VPN, if it's a company address), then run it again")
			return d
		}
		d.check("I looked it up too: %s doesn't resolve on this machine either", host)
		d.advise("check the spelling, and that you're online (and on the VPN, if it's a company address)")
		return d
	}
	if regexp.MustCompile(`SELF_SIGNED_CERT_IN_CHAIN|self[- ]signed certificate|unable to get local issuer certificate|UNABLE_TO_VERIFY_LEAF_SIGNATURE|CERTIFICATE_VERIFY_FAILED|certificate signed by unknown authority|PKIX path building failed`).MatchString(r.out) {
		d := &Diagnosis{Cause: "the server's HTTPS certificate isn't signed by an authority this program trusts"}
		d.check("a company proxy or antivirus that inspects HTTPS, or a server with its own certificate, does this")
		d.advise("get that root certificate and point the program at it: NODE_EXTRA_CA_CERTS (Node), REQUESTS_CA_BUNDLE or SSL_CERT_FILE (Python), SSL_CERT_FILE (Go on Linux), the JDK truststore (Java)")
		d.advise("don't turn certificate checks off: that lets anyone in between read and change the traffic")
		return d
	}
	return nil
}

// lookupHost looks a name up on this machine; tests replace it.
var lookupHost = net.DefaultResolver.LookupHost

// lookupAgain looks host up here. found: it resolves; known false: the lookup itself got no
// answer, so whether the name exists is unknown.
func lookupAgain(host string) (found, known bool) {
	ctx, cancel := context.WithTimeout(context.Background(), remoteLimit)
	defer cancel()
	_, err := lookupHost(ctx, host)
	var dns *net.DNSError
	switch {
	case err == nil:
		return true, true
	case errors.As(err, &dns) && dns.IsNotFound:
		return false, true
	}
	return false, false
}

// lookupFailed finds the host name a failed DNS lookup was for.
func lookupFailed(out string) string {
	m := find(`getaddrinfo (?:ENOTFOUND|EAI_AGAIN) ([\w.-]+)|lookup ([\w.-]+)(?: on [^:]+:\d+)?: no such host|could not translate host name "([^"]+)"|UnknownHostException: ([\w.-]+)`, out)
	if m == nil {
		return ""
	}
	return m[1] + m[2] + m[3] + m[4]
}

// composeService looks for a service called name in the compose file, and the host port it publishes.
func composeService(name string) (file, port string) {
	for _, f := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		s := strings.ReplaceAll(strings.Join(readLines(f), "\n"), "\r", "")
		svc := find(`(?ms)^services:\n(.*?)(?:^\S|\z)`, s)
		if svc == nil {
			continue
		}
		if m := find(`(?ms)^  `+regexp.QuoteMeta(name)+`:\s*\n(.*?)(?:^  \S|\z)`, svc[1]+"\n"); m != nil {
			if p := find(`["']?(\d{2,5}):\d{2,5}`, m[1]); p != nil {
				return f, p[1]
			}
			return f, ""
		}
	}
	return "", ""
}

// ---- Docker ----

func dockerRules(t *Target, r *Result) *Diagnosis {
	if regexp.MustCompile(`Cannot connect to the Docker daemon|pipe[/\\]docker\w*Engine|docker daemon is not running`).MatchString(r.out) {
		why := dockerDown()
		if why == "" {
			d := &Diagnosis{Cause: "Docker wasn't answering, but it is now: it was probably still starting"}
			d.check("docker info works now")
			d.Fixes = []Fix{{Desc: "run it again", Safe: true, Apply: func() error { return nil }}}
			return d
		}
		if why != dockerNotRunning && !strings.Contains(why, "isn't running") {
			// docker info failed another way: that, not a guess.
			d := &Diagnosis{Cause: "the program couldn't reach Docker"}
			d.check("I asked too: %s", why)
			return d
		}
		d := &Diagnosis{Cause: "Docker isn't running"}
		d.check("docker info doesn't get an answer either")
		d.advise("start Docker Desktop (on Linux: sudo systemctl start docker), wait until it says it's running, then try again")
		return d
	}
	if strings.Contains(r.out, "\r'") || strings.Contains(r.out, `$'\r'`) {
		d := &Diagnosis{Cause: "a shell script has Windows line endings (CRLF), and Linux reads the \\r as part of each line"}
		if fs := crlfScripts(); len(fs) > 0 {
			d.check("these have CRLF endings: %s", strings.Join(fs, ", "))
		}
		d.advise("save it with LF endings (your editor's status bar can switch it), and add *.sh text eol=lf to .gitattributes so git keeps it that way")
		return d
	}
	return nil
}

// crlfScripts lists up to 3 shell scripts in the project with Windows line endings.
func crlfScripts() []string {
	var found []string
	walk(func(p string) bool {
		b, err := os.ReadFile(p)
		if err == nil && (filepath.Ext(p) == ".sh" || bytes.HasPrefix(b, []byte("#!"))) && bytes.Contains(b, []byte("\r\n")) {
			found = append(found, filepath.ToSlash(p))
		}
		return len(found) < 3
	})
	return found
}

// ---- Go ----

func goMore(t *Target, r *Result) *Diagnosis {
	if m := find(`go\.mod requires go >= ([\d.]+) \(running go ([\d.]+)`, r.out); m != nil {
		d := &Diagnosis{Cause: fmt.Sprintf("this module needs Go %s, and this is Go %s", m[1], m[2])}
		d.Fixes = []Fix{{Desc: "run with GOTOOLCHAIN=auto, so Go downloads Go " + m[1] + " for this project",
			Keep:  "install Go " + m[1] + " or newer from go.dev/dl",
			Apply: func() error { t.setEnv("GOTOOLCHAIN", "auto"); return nil }}}
		return d
	}
	if m := find(`note: module requires Go ([\d.]+)`, r.out); m != nil {
		d := &Diagnosis{Cause: "this module needs Go " + m[1] + ", which is newer than the Go installed here"}
		d.advise("install Go %s or newer from go.dev/dl", m[1])
		return d
	}
	if m := find(`cgo: C compiler "([^"]+)" not found|requires cgo to work`, r.out); m != nil {
		d := &Diagnosis{Cause: "a package here needs cgo, and cgo needs a C compiler"}
		if m[1] != "" {
			d.check("%s isn't on your PATH", m[1])
		}
		d.advise("install one (Windows: MSYS2's mingw-w64-ucrt-x86_64-gcc; Linux: build-essential; macOS: xcode-select --install) and build with CGO_ENABLED=1")
		d.advise("or use a pure Go package instead, like modernc.org/sqlite for SQLite")
		return d
	}
	if strings.Contains(r.out, "terminal prompts disabled") || strings.Contains(r.out, "If this is a private repository") {
		d := &Diagnosis{Cause: "Go couldn't download a module, and it looks private"}
		if m := find(`go: ([\w.-]+)/([\w.-]+)/([\w./-]+)@`, r.out); m != nil {
			d.Cause = "Go couldn't download " + m[1] + "/" + m[2] + "/" + m[3] + ", and it looks private"
			d.advise("tell Go it's private, so it skips the public proxy: go env -w GOPRIVATE=%s/%s/*", m[1], m[2])
		}
		d.advise("and let git log in without a prompt: a token in ~/.netrc, or git config --global url.\"git@github.com:\".insteadOf https://github.com/")
		return d
	}
	return nil
}

// ---- Python ----

func pythonMore(t *Target, r *Result) *Diagnosis {
	if regexp.MustCompile(`Microsoft Visual C\+\+ [\d.]+ or greater is required|error: command '[\w./-]*(?:gcc|cc|clang)' failed`).MatchString(r.out) {
		pkg := "a package"
		if m := find(`Failed building wheel for (\S+)|Failed to build (\S+)`, r.out); m != nil {
			pkg = m[1] + m[2]
		}
		d := &Diagnosis{Cause: "pip had to build " + pkg + " from source, and that needs a C compiler"}
		if v, err := quiet(5*time.Second, nil, python(), "--version"); err == nil {
			d.check("this is %s. A very new Python may not have ready-made packages (wheels) for %s yet", strings.TrimSpace(v), pkg)
		}
		d.advise("install a compiler (Windows: Microsoft C++ Build Tools; Linux: build-essential and python3-dev), or use a Python version %s has wheels for", pkg)
		return d
	}
	if m := find(`You have (\d+) unapplied migration`, r.out); m != nil && exists("manage.py") {
		d := &Diagnosis{Cause: m[1] + " migrations haven't been applied to the database"}
		d.Fixes = []Fix{{Desc: "apply them (python manage.py migrate)",
			Apply: func() error { return loud(python(), "manage.py", "migrate") }}}
		return d
	}
	return nil
}

// ---- Java ----

func javaMore(t *Target, r *Result) *Diagnosis {
	if regexp.MustCompile(`JAVA_HOME is not set|JAVA_HOME environment variable is not defined correctly|JAVA_HOME is set to an invalid directory`).MatchString(r.out) {
		d := &Diagnosis{Cause: "JAVA_HOME doesn't point at a Java installation"}
		if home := javaHome(); home != "" {
			d.check("java on your PATH lives in %s", home)
			d.Fixes = []Fix{{Desc: "set JAVA_HOME to " + home + " for this run", Safe: true,
				Keep:  "set JAVA_HOME in your system's environment variables",
				Apply: func() error { t.setEnv("JAVA_HOME", home); return nil }}}
			return d
		}
		d.check("there's no java on your PATH either")
		d.advise("install a JDK (adoptium.net), then set JAVA_HOME to its folder")
		return d
	}
	if m := find(`release version (\d+) not supported|invalid (?:target|source) release: (\d+)`, r.out); m != nil {
		want := m[1] + m[2]
		d := &Diagnosis{Cause: "the build asks for Java " + want + ", and the JDK doing the build is older"}
		if v, err := quiet(10*time.Second, nil, "javac", "-version"); err == nil {
			d.check("the javac here says: %s", strings.TrimSpace(v))
		}
		d.advise("install JDK %s or newer and point JAVA_HOME at it, or lower the release in pom.xml or build.gradle", want)
		return d
	}
	return nil
}

// javaHome asks the java on PATH where it lives. Links like Oracle's javapath hide that folder.
func javaHome() string {
	if !has("java") {
		return ""
	}
	out, _ := quiet(10*time.Second, nil, "java", "-XshowSettings:properties", "-version")
	if m := find(`(?m)^\s*java\.home = (.+?)\s*$`, out); m != nil && exists(m[1]) {
		return m[1]
	}
	return ""
}

// isAbove says whether dir is one of the current folder's parents.
func isAbove(dir string) bool {
	wd, _ := os.Getwd()
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	if w, err := filepath.EvalSymlinks(wd); err == nil {
		wd = w
	}
	rel, err := filepath.Rel(dir, wd)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}
