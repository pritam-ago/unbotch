package main

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// patternRules explain families of problems that tools word in their own ways.
func patternRules(t *Target, r *Result) *Diagnosis {
	out := r.out
	switch {
	case find(`P1001: Can't reach database server|buffering timed out after \d+ms|Server selection timed out after \d+ ms|ServerSelectionTimeoutError`, out) != nil:
		d := &Diagnosis{Cause: "the app can't reach its database"}
		unreachableDB(d, out)
		return d

	case find(`MongoParseError: Invalid scheme|Invalid scheme, expected connection string|MongoParseError: Invalid connection string`, out) != nil:
		d := &Diagnosis{Cause: "the database connection string isn't in the right form: a MongoDB address starts with mongodb:// or mongodb+srv://"}
		if k := dbURLVar(); k != "" {
			d.check("the connection settings are in .env as %s (value not shown)", k)
		}
		d.advise("check the start of the address, and that the variable isn't empty or quoted twice")
		return d

	case find(`querySrv E[A-Z]+`, out) != nil:
		d := &Diagnosis{Cause: "the DNS lookup for a mongodb+srv:// address failed: it needs an SRV record, and this network's DNS server didn't give one"}
		d.check("some routers, VPNs and company networks don't answer SRV lookups")
		d.advise("in Atlas: Connect, Drivers, and pick an older driver version to get a standard mongodb:// address; or use another DNS server, like 1.1.1.1 or 8.8.8.8")
		return d

	case strings.Contains(out, "ER_NOT_SUPPORTED_AUTH_MODE"):
		d := &Diagnosis{Cause: "the MySQL client library is too old for MySQL 8's login method (caching_sha2_password)"}
		d.advise("use the mysql2 package instead of mysql; or, for that user: ALTER USER 'user'@'%%' IDENTIFIED WITH mysql_native_password BY '...'")
		return d

	case find(`getaddrinfo EAI_AGAIN ([\w.-]+)`, out) != nil:
		host := find(`getaddrinfo EAI_AGAIN ([\w.-]+)`, out)[1]
		d := &Diagnosis{Cause: "the DNS server didn't answer when it looked up " + host + " (EAI_AGAIN): a failure for now, not a wrong name"}
		if found, _ := lookupAgain(host); found {
			d.check("%s resolves now", host)
			d.Fixes = []Fix{{Desc: "run it again", Safe: true, Apply: func() error { return nil }}}
			return d
		}
		d.advise("check that you're online (and on the VPN, for a company address). Inside Docker, it can be the container's DNS settings")
		return d

	case find(`ERR_REQUIRE_ESM`, out) != nil:
		d := &Diagnosis{Cause: "a CommonJS file require()s a package that is only an ES module"}
		// The package is the one on the error's own line, not any node_modules path in the output.
		if m := find(`require\(\) of ES Module [^\n]*?node_modules[\\/]((?:@[\w.-]+[\\/])?[\w.-]+)`, out); m != nil {
			d.Cause += ": " + strings.ReplaceAll(m[1], `\`, "/")
		}
		d.advise("load it with import (or await import() in CommonJS), make your file an ES module, or install the package's last version that still supports require()")
		return d

	case find(`'([A-Z][A-Z0-9_]+)' is not recognized as an internal or external command`, out) != nil:
		name := find(`'([A-Z][A-Z0-9_]+)' is not recognized`, out)[1]
		d := &Diagnosis{Cause: "Windows doesn't understand " + name + "=value in front of a command: this npm script was written for Linux and macOS"}
		if pkg := readJSONPkg("package.json"); pkg != nil {
			for s, cmd := range pkg.Scripts {
				if strings.Contains(cmd, name+"=") {
					d.File, d.Line = "package.json", lineOf("package.json", `"`+s+`"`)
					break
				}
			}
		}
		d.advise("use cross-env in the script: cross-env %s=value ... (npm install -D cross-env)", name)
		return d

	case strings.Contains(out, "cannot be loaded because running scripts is disabled on this system"):
		d := &Diagnosis{Cause: "PowerShell won't run npm's .ps1 script: running scripts is turned off (its ExecutionPolicy)"}
		d.advise("in PowerShell, once: Set-ExecutionPolicy -Scope CurrentUser RemoteSigned. Or call npm.cmd instead of npm")
		return d

	case find(`TS2688: Cannot find type definition file for '([^']+)'`, out) != nil:
		name := find(`TS2688: Cannot find type definition file for '([^']+)'`, out)[1]
		pkg := "@types/" + strings.ReplaceAll(strings.TrimPrefix(name, "@"), "/", "__")
		d := &Diagnosis{Cause: pkg + " isn't installed, but tsconfig.json (its types list) or a reference asks for it"}
		d.advise("npm install -D %s, or take %q out of compilerOptions.types", pkg, name)
		return d

	case find(`exec (\S+\.sh): no such file or directory`, out) != nil:
		script := find(`exec (\S+\.sh): no such file or directory`, out)[1]
		d := &Diagnosis{Cause: "the container can't run " + script + ": usually the script has Windows line endings (CRLF), so its first line names an interpreter that doesn't exist"}
		if fs := crlfScripts(); len(fs) > 0 {
			d.check("these scripts here have Windows line endings: %s", strings.Join(fs, ", "))
		}
		d.advise("save it with LF line endings, and add this line to .gitattributes so git keeps them: *.sh text eol=lf")
		return d
	}
	return nil
}

// unreachableDB says which database the app expects that isn't answering.
func unreachableDB(d *Diagnosis, out string) {
	if m := find("P1001: Can't reach database server at `([^`:]+):(\\d+)`", out); m != nil {
		if !listening(net.JoinHostPort(m[1], m[2])) {
			d.check("nothing answers on %s:%s", m[1], m[2])
		}
	}
	for _, n := range findNeeds(".", ".", nil, nil) {
		if n.Remote || !contains([]string{"mongodb", "postgres", "mysql", "redis"}, n.Service) {
			continue
		}
		if listening("127.0.0.1:" + strconv.Itoa(n.Port)) {
			d.check("%s answers on port %d (%s)", serviceLabel(n.Service), n.Port, n.From)
			continue
		}
		if n.Usual {
			d.check("%s isn't answering on its usual port, %d (nothing in the app's settings names a port)", serviceLabel(n.Service), n.Port)
		} else {
			d.check("%s isn't answering on port %d, where the app expects it (%s)", serviceLabel(n.Service), n.Port, n.From)
		}
		d.advise("%s. Or run unbotch up, which offers to start it", howToStart(".", n))
		return
	}
	d.advise("check that the database is running, and the address in your settings")
}

// lineOf is the first line of file containing s, or 0.
func lineOf(file, s string) int {
	for i, l := range readLines(file) {
		if strings.Contains(l, s) {
			return i + 1
		}
	}
	return 0
}

var _ = fmt.Sprintf
