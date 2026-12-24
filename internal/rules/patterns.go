package rules

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/services"
)

// patternRules explain families of problems that tools word in their own ways.
func patternRules(t *Target, r *Result) *checks.Diagnosis {
	out := r.Out
	switch {
	case checks.Find(`P1001: Can't reach database server|buffering timed out after \d+ms|Server selection timed out after \d+ ms|ServerSelectionTimeoutError`, out) != nil:
		d := &checks.Diagnosis{Cause: "the app can't reach its database"}
		unreachableDB(d, out)
		return d

	case checks.Find(`MongoParseError: Invalid scheme|Invalid scheme, expected connection string|MongoParseError: Invalid connection string`, out) != nil:
		d := &checks.Diagnosis{Cause: "the database connection string isn't in the right form: a MongoDB address starts with mongodb:// or mongodb+srv://"}
		if k := dbURLVar(); k != "" {
			d.Check("the connection settings are in .env as %s (value not shown)", k)
		}
		d.Advise("check the start of the address, and that the variable isn't empty or quoted twice")
		return d

	case checks.Find(`querySrv E[A-Z]+`, out) != nil:
		d := &checks.Diagnosis{Cause: "the DNS lookup for a mongodb+srv:// address failed: it needs an SRV record, and this network's DNS server didn't give one"}
		d.Check("some routers, VPNs and company networks don't answer SRV lookups")
		d.Advise("in Atlas: Connect, Drivers, and pick an older driver version to get a standard mongodb:// address; or use another DNS server, like 1.1.1.1 or 8.8.8.8")
		return d

	case strings.Contains(out, "ER_NOT_SUPPORTED_AUTH_MODE"):
		d := &checks.Diagnosis{Cause: "the MySQL client library is too old for MySQL 8's login method (caching_sha2_password)"}
		d.Advise("use the mysql2 package instead of mysql; or, for that user: ALTER USER 'user'@'%%' IDENTIFIED WITH mysql_native_password BY '...'")
		return d

	case checks.Find(`getaddrinfo EAI_AGAIN ([\w.-]+)`, out) != nil:
		host := checks.Find(`getaddrinfo EAI_AGAIN ([\w.-]+)`, out)[1]
		d := &checks.Diagnosis{Cause: "the DNS server didn't answer when it looked up " + host + " (EAI_AGAIN): a failure for now, not a wrong name"}
		if found, _ := lookupAgain(host); found {
			d.Check("%s resolves now", host)
			d.Fixes = []checks.Fix{{Desc: "run it again", Safe: true, Apply: func() error { return nil }}}
			return d
		}
		d.Advise("check that you're online (and on the VPN, for a company address). Inside Docker, it can be the container's DNS settings")
		return d

	case checks.Find(`ERR_REQUIRE_ESM`, out) != nil:
		d := &checks.Diagnosis{Cause: "a CommonJS file require()s a package that is only an ES module"}
		// The package is the one on the error's own line, not any node_modules path in the output.
		if m := checks.Find(`require\(\) of ES Module [^\n]*?node_modules[\\/]((?:@[\w.-]+[\\/])?[\w.-]+)`, out); m != nil {
			d.Cause += ": " + strings.ReplaceAll(m[1], `\`, "/")
		}
		d.Advise("load it with import (or await import() in CommonJS), make your file an ES module, or install the package's last version that still supports require()")
		return d

	case checks.Find(`'([A-Z][A-Z0-9_]+)' is not recognized as an internal or external command`, out) != nil:
		name := checks.Find(`'([A-Z][A-Z0-9_]+)' is not recognized`, out)[1]
		d := &checks.Diagnosis{Cause: "Windows doesn't understand " + name + "=value in front of a command: this npm script was written for Linux and macOS"}
		if pkg := plan.ReadJSONPkg("package.json"); pkg != nil {
			for s, cmd := range pkg.Scripts {
				if strings.Contains(cmd, name+"=") {
					d.File, d.Line = "package.json", lineOf("package.json", `"`+s+`"`)
					break
				}
			}
		}
		d.Advise("use cross-env in the script: cross-env %s=value ... (npm install -D cross-env)", name)
		return d

	case strings.Contains(out, "cannot be loaded because running scripts is disabled on this system"):
		d := &checks.Diagnosis{Cause: "PowerShell won't run npm's .ps1 script: running scripts is turned off (its ExecutionPolicy)"}
		d.Advise("in PowerShell, once: Set-ExecutionPolicy -Scope CurrentUser RemoteSigned. Or call npm.cmd instead of npm")
		return d

	case checks.Find(`TS2688: Cannot find type definition file for '([^']+)'`, out) != nil:
		name := checks.Find(`TS2688: Cannot find type definition file for '([^']+)'`, out)[1]
		pkg := "@types/" + strings.ReplaceAll(strings.TrimPrefix(name, "@"), "/", "__")
		d := &checks.Diagnosis{Cause: pkg + " isn't installed, but tsconfig.json (its types list) or a reference asks for it"}
		d.Advise("npm install -D %s, or take %q out of compilerOptions.types", pkg, name)
		return d

	case checks.Find(`exec (\S+\.sh): no such file or directory`, out) != nil:
		script := checks.Find(`exec (\S+\.sh): no such file or directory`, out)[1]
		d := &checks.Diagnosis{Cause: "the container can't run " + script + ": usually the script has Windows line endings (CRLF), so its first line names an interpreter that doesn't exist"}
		if fs := crlfScripts(); len(fs) > 0 {
			d.Check("these scripts here have Windows line endings: %s", strings.Join(fs, ", "))
		}
		d.Advise("save it with LF line endings, and add this line to .gitattributes so git keeps them: *.sh text eol=lf")
		return d
	}
	return nil
}

// unreachableDB says which database the app expects that isn't answering.
func unreachableDB(d *checks.Diagnosis, out string) {
	if m := checks.Find("P1001: Can't reach database server at `([^`:]+):(\\d+)`", out); m != nil {
		if !checks.Listening(net.JoinHostPort(m[1], m[2])) {
			d.Check("nothing answers on %s:%s", m[1], m[2])
		}
	}
	for _, n := range plan.FindNeeds(".", ".", nil, nil) {
		if n.Remote || !checks.Contains([]string{"mongodb", "postgres", "mysql", "redis"}, n.Service) {
			continue
		}
		if checks.Listening("127.0.0.1:" + strconv.Itoa(n.Port)) {
			d.Check("%s answers on port %d (%s)", plan.ServiceLabel(n.Service), n.Port, n.From)
			continue
		}
		if n.Usual {
			d.Check("%s isn't answering on its usual port, %d (nothing in the app's settings names a port)", plan.ServiceLabel(n.Service), n.Port)
		} else {
			d.Check("%s isn't answering on port %d, where the app expects it (%s)", plan.ServiceLabel(n.Service), n.Port, n.From)
		}
		d.Advise("%s. Or run unbotch up, which offers to start it", services.HowToStart(".", n))
		return
	}
	d.Advise("check that the database is running, and the address in your settings")
}

// lineOf is the first line of file containing s, or 0.
func lineOf(file, s string) int {
	for i, l := range checks.ReadLines(file) {
		if strings.Contains(l, s) {
			return i + 1
		}
	}
	return 0
}

var _ = fmt.Sprintf
