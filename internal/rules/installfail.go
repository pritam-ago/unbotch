package rules

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// installFailure is why npm, yarn or pnpm couldn't install, and the manager's own way out, if
// it has one: never taken without asking, since each has a cost.
type installFailure struct {
	Cause  string
	Checks []string
	Advice []string
	Way    string // the install command again, with the manager's way past it
	Risk   string // what that way risks
}

var (
	yarnEngine    = checks.Rx(`The engine "node" is incompatible with this module\. Expected version "([^"]+)"\. Got "([^"]+)"`)
	npmEngineReq  = checks.Rx(`notsup Required: \{"node":"([^"]+)"`)
	npmEngineGot  = checks.Rx(`notsup Actual: +\{.*"node":"([^"]+)"`)
	pnpmEngineReq = checks.Rx(`Expected version: (\S+)`)
	pnpmEngineGot = checks.Rx(`(?m)^Got: (\S+)`)
	peerFrom      = checks.Rx(`peer (\S+?)@"([^"]+)" from (\S+)`)
	conflicting   = checks.Rx(`Conflicting peer dependency: (\S+)`)
	notInRegistry = checks.Rx(`404 Not Found - GET https?://\S+?/((?:@[\w.-]+/)?[\w.-]+) `)
	noVersion     = checks.Rx(`No matching version found for ((?:@[\w.-]+/)?[\w.-]+)@(\S+?)\.?\s`)
)

// npmText is out without npm's "npm ERR! " or "npm error " in front of each line.
func npmText(out string) string {
	return checks.Pat(`(?m)^npm (?:ERR!|error) ?`).ReplaceAllString(out, "")
}

var foundPkg = checks.Rx(`(?m)^Found: (\S+)`)

// npmErrorText is npm's error lines only ("npm error ...", "npm ERR! ..."), without the prefix.
// npm prints warning blocks with the same headings ("Found:", "Could not resolve dependency:")
// before the error, so details are read from the error lines alone. Output with no npm error
// lines (yarn, pnpm) is kept as it is.
func npmErrorText(out string) string {
	ms := checks.Pat(`(?m)^npm (?:ERR!|error) ?(.*?)\r?$`).FindAllStringSubmatch(out, -1)
	if len(ms) == 0 {
		return out
	}
	lines := make([]string, len(ms))
	for i, m := range ms {
		lines[i] = m[1]
	}
	return strings.Join(lines, "\n")
}

// pkgName is "react" from "react@17.0.2", "@x/y" from "@x/y@1.0.0".
func pkgName(spec string) string {
	if i := strings.LastIndex(spec, "@"); i > 0 {
		return spec[:i]
	}
	return spec
}

// peerPair is the peer requirement npm couldn't meet, from its error block: who wants which
// package in which range, and the version the project has ("" if npm didn't say). ok is false
// unless the details fit together: the peer is the package npm found, or the one named in
// "Conflicting peer dependency:". Otherwise no pair is named.
func peerPair(out string) (wanter, pkg, rng, has string, ok bool) {
	text := npmErrorText(out)
	found := ""
	if m := foundPkg.FindStringSubmatch(text); m != nil {
		found = m[1]
	}
	for _, head := range []string{"Could not resolve dependency:", "Conflicting peer dependency:"} {
		i := strings.Index(text, head)
		if i < 0 {
			continue
		}
		m := peerFrom.FindStringSubmatch(text[i:])
		if m == nil {
			continue
		}
		switch {
		case found != "" && pkgName(found) == m[1]:
			return m[3], m[1], m[2], found, true
		case found == "" && head == "Conflicting peer dependency:":
			if h := checks.Pat(`Conflicting peer dependency: (\S+)`).FindStringSubmatch(text[i:]); h != nil && pkgName(h[1]) == m[1] {
				return m[3], m[1], m[2], "", true
			}
		}
	}
	return "", "", "", "", false
}

// nativePkg finds the package whose native build failed, as npm, yarn or pnpm name it.
func nativePkg(out string) string {
	for _, re := range []string{
		`(?m)^(?:npm (?:ERR!|error) path|error) \S*node_modules[\\/]((?:@[\w.-]+[\\/])?[\w.-]+)`,
		`gyp ERR! cwd \S*node_modules[\\/]((?:@[\w.-]+[\\/])?[\w.-]+)`,
		`node_modules[\\/]((?:@[\w.-]+[\\/])?[\w.-]+): Running (?:pre|post)?install script, failed`,
		`((?:@[\w.-]+/)?[\w.-]+)@\d[\w.-]*:? (?:pre|post)?install`,
	} {
		if m := regexp.MustCompile(re).FindStringSubmatch(out); m != nil {
			return strings.ReplaceAll(m[1], `\`, "/")
		}
	}
	return ""
}

// gypNode is the Node version node-gyp built for, from its own log.
var gypNode = checks.Rx(`gyp ERR! node -v v?(\d+(?:\.\d+)*)`)

// buildTools says which of what node-gyp needs isn't installed (Python, make, a C++ compiler),
// and names what was found. On Windows the compiler comes with Visual Studio, which isn't on
// PATH, so only Python is checked there.
func buildTools() (missing []string, found string) {
	var have []string
	py := checks.First("python3", "python")
	if py == "" {
		missing = append(missing, "Python")
	} else {
		have = append(have, py)
	}
	if runtime.GOOS != "windows" {
		if cc := checks.First("c++", "g++", "clang++"); cc == "" {
			missing = append(missing, "a C++ compiler")
		} else {
			have = append(have, cc)
		}
		if checks.Has("make") {
			have = append(have, "make")
		} else {
			missing = append(missing, "make")
		}
	}
	return missing, strings.Join(have, ", ")
}

// pnpmPeers reads pnpm's tree of unmet peers: "react-dom 18.3.1 wants react@^18.3.1, but the
// project has 17.0.2", one line each, the first one first.
func pnpmPeers(out string) []string {
	var lines []string
	owner := ""
	for _, l := range strings.Split(out, "\n") {
		if m := checks.Pat(`[└├]─┬ (\S+) (\S+)`).FindStringSubmatch(l); m != nil {
			owner = m[1] + " " + m[2]
			continue
		}
		if m := checks.Pat(`✕ unmet peer (\S+?)@(\S+): found (\S+)`).FindStringSubmatch(l); m != nil && owner != "" {
			lines = append(lines, fmt.Sprintf("%s wants %s@%s, but the project has %s", owner, m[1], m[2], m[3]))
		} else if m := checks.Pat(`✕ missing peer (\S+?)@(\S+)`).FindStringSubmatch(l); m != nil && owner != "" {
			lines = append(lines, fmt.Sprintf("%s wants %s@%s, and the project doesn't have it", owner, m[1], m[2]))
		}
	}
	return lines
}

// nativeInstead: packages known not to build on recent Node, and what to use instead.
var nativeInstead = map[string]string{
	"node-sass": "node-sass is deprecated, and doesn't build on recent Node: replace it with sass (npm uninstall node-sass, then npm install sass), which needs no build",
	"bcrypt":    "or use bcryptjs, the same functions in plain JavaScript, with no build",
	"fibers":    "fibers doesn't work on Node 16 or newer: the code needs an older Node, or to stop using it",
}

// withFlag is an install command with a flag added to each npm, yarn or pnpm install in it.
func withFlag(cmd, flag string) string {
	return checks.Pat(`\b((?:npm|yarn|pnpm) (?:install|i|ci|add)\b[^&|;]*?)(\s*(?:&&|\|\||;|$))`).ReplaceAllString(cmd, "${1} "+flag+"${2}")
}

func InstallWhy(out, cmd string) *installFailure {
	pm := "npm"
	switch {
	case strings.HasPrefix(cmd, "yarn"):
		pm = "yarn"
	case strings.HasPrefix(cmd, "pnpm"):
		pm = "pnpm"
	}
	engine := func(want, got, way string) *installFailure {
		return &installFailure{Cause: fmt.Sprintf("the project wants Node %s, and this is Node %s", want, strings.TrimPrefix(got, "v")),
			Checks: []string{`package.json pins it in "engines"`},
			Advice: []string{fmt.Sprintf("or use Node %s for this project (nvm, fnm or volta can switch per project)", want)},
			Way:    way, Risk: "the code may really need that Node version, and fail later in ways that are harder to see"}
	}
	switch {
	case strings.Contains(out, "gyp ERR! find Python") && strings.Contains(out, "You need to install the latest version of Python"):
		pkg := nativePkg(out)
		if pkg == "" {
			pkg = "a package"
		}
		f := &installFailure{Cause: pkg + " has to be built here, and node-gyp, which builds it, found no Python"}
		if py := checks.First("python3", "python"); py != "" {
			f.Checks = append(f.Checks, fmt.Sprintf("%s is on your PATH (%s), so tell npm about it", py, checks.PythonVersion(py)))
			f.Advice = append(f.Advice, "set PYTHON to it for the install: PYTHON="+checks.Lookable(py)+" "+strings.TrimSpace(pm+" install"))
		} else {
			f.Checks = append(f.Checks, "there's no python3 or python on your PATH")
			f.Advice = append(f.Advice, "install Python 3 (python.org, or your package manager), then install again")
		}
		if runtime.GOOS == "windows" {
			f.Advice = append(f.Advice, "it also needs Visual Studio's C++ build tools (Desktop development with C++)")
		}
		return f
	case yarnEngine.MatchString(out):
		m := yarnEngine.FindStringSubmatch(out)
		return engine(m[1], m[2], withFlag(cmd, "--ignore-engines"))
	case strings.Contains(npmErrorText(out), "EBADENGINE") && npmEngineReq.MatchString(npmErrorText(out)):
		got := "another version"
		if m := npmEngineGot.FindStringSubmatch(npmErrorText(out)); m != nil {
			got = m[1]
		}
		return engine(npmEngineReq.FindStringSubmatch(npmErrorText(out))[1], got, withFlag(cmd, "--engine-strict=false"))
	case strings.Contains(out, "ERR_PNPM_UNSUPPORTED_ENGINE"):
		want, got := "another version", "another version"
		if m := pnpmEngineReq.FindStringSubmatch(out); m != nil {
			want = m[1]
		}
		if m := pnpmEngineGot.FindStringSubmatch(out); m != nil {
			got = m[1]
		}
		return engine(want, got, withFlag(cmd, "--config.engine-strict=false"))
	case strings.Contains(npmErrorText(out), "ERESOLVE"): // npm also warns with ERESOLVE, and goes on
		f := &installFailure{Cause: "two packages want versions of another that don't go together (a peer dependency conflict)",
			Way: withFlag(cmd, "--legacy-peer-deps"), Risk: "it installs them anyway: the package that wanted another version may not work"}
		if wanter, pkg, rng, has, ok := peerPair(out); ok {
			f.Checks = append(f.Checks, fmt.Sprintf("%s wants %s %s", wanter, pkg, rng))
			if has != "" {
				f.Checks = append(f.Checks, "the project has "+has)
			}
		}
		f.Advice = append(f.Advice, "or update the package that wants the older version, if a newer one supports yours")
		return f
	case strings.Contains(out, "ERR_PNPM_PEER_DEP_ISSUES"):
		f := &installFailure{Cause: "some packages' peer dependencies aren't met", Way: withFlag(cmd, "--config.strict-peer-dependencies=false"),
			Risk: "it installs them anyway: a package whose peer is missing or the wrong version may not work"}
		if p := pnpmPeers(out); len(p) > 0 {
			f.Cause = "pnpm found a peer dependency clash: " + p[0]
			f.Checks = p[1:]
		}
		f.Advice = append(f.Advice, "the lasting fix: move one of them to a version that agrees with the other")
		return f
	case strings.Contains(out, "can only install packages when your package.json and package-lock.json"):
		return &installFailure{Cause: "package-lock.json doesn't match package.json, and npm ci won't change it",
			Way: strings.Replace(cmd, "npm ci", "npm install", 1), Risk: "it updates package-lock.json to match",
			Advice: []string{"once npm install has updated package-lock.json, commit it, so npm ci works again (in CI too)"}}
	case strings.Contains(out, "Your lockfile needs to be updated, but yarn was run with `--frozen-lockfile`"):
		return &installFailure{Cause: "yarn.lock doesn't match package.json, and yarn was told not to change it",
			Way: strings.TrimSpace(strings.Replace(cmd, " --frozen-lockfile", "", 1)), Risk: "it updates yarn.lock to match"}
	case strings.Contains(out, "ERR_PNPM_OUTDATED_LOCKFILE"):
		return &installFailure{Cause: "pnpm-lock.yaml doesn't match package.json, and pnpm was told not to change it",
			Way: withFlag(strings.Replace(cmd, " --frozen-lockfile", "", 1), "--no-frozen-lockfile"), Risk: "it updates pnpm-lock.yaml to match"}
	case strings.Contains(out, "gyp ERR!"):
		pkg := nativePkg(out)
		f := &installFailure{Cause: "a package builds native code, and that build failed",
			Advice: []string{"it needs Python and a C++ compiler (on Windows: Visual Studio Build Tools), or a version of the package that supports this Node"}}
		if pkg != "" {
			f.Cause = pkg + " builds native code, and that build failed"
		}
		if missing, found := buildTools(); len(missing) > 0 {
			f.Cause += ": " + strings.Join(missing, " and ") + " isn't installed"
		} else if runtime.GOOS != "windows" { // there, the compiler isn't on PATH to check
			f.Checks = append(f.Checks, "the build tools are here ("+found+"), so the package's own code didn't compile")
			node := "this Node"
			if m := gypNode.FindStringSubmatch(out); m != nil {
				node = "Node " + m[1]
			}
			f.Advice = []string{"a version of the package that supports " + node + ", or the Node it was written for, usually builds. The build's own error is the first \"error:\" line above"}
		}
		if a := nativeInstead[pkg]; a != "" {
			f.Advice = append([]string{a}, f.Advice...)
		}
		return f
	case notInRegistry.MatchString(out):
		name := notInRegistry.FindStringSubmatch(out)[1]
		f := &installFailure{Cause: name + " isn't in the npm registry", Advice: []string{"check its name in package.json; a private package needs the registry and login it comes from"}}
		if want := likelyTypo(name, popularNpm); want != "" {
			f.Checks = []string{name + " is one letter off " + want + ", a package people use a lot"}
			f.Advice = []string{"fix the name in package.json to " + want}
		}
		return f
	case noVersion.MatchString(out):
		m := noVersion.FindStringSubmatch(out)
		f := &installFailure{Cause: fmt.Sprintf("no version of %s matches %s", m[1], m[2]), Advice: []string{"check the version in package.json against the ones published"}}
		if want := likelyTypo(m[1], popularNpm); want != "" {
			// "expresss" is a real package with no 5.x: the name is the mistake, not the version.
			f.Checks = []string{m[1] + " is one letter off " + want + ", a package people use a lot: the name is probably the typo, not the version"}
			f.Advice = []string{"fix the name in package.json to " + want + ". Don't keep a look-alike name you didn't mean: some are made to catch typos"}
		}
		return f
	case checks.Pat(`ENOTFOUND registry|EAI_AGAIN|ETIMEDOUT|ECONNRESET|network request to .* failed`).MatchString(out):
		return &installFailure{Cause: pm + " can't reach the package registry", Advice: []string{"check the network, and any proxy or registry setting in .npmrc"}}
	case strings.Contains(out, "EACCES") || strings.Contains(out, "EPERM"):
		return &installFailure{Cause: pm + " isn't allowed to write where it installs",
			Advice: []string{"don't use sudo for a project's packages; for global ones, set a folder you own: npm config set prefix ~/.npm-global"}}
	}
	return nil
}

// installCommand is npm, yarn or pnpm installing packages.
var installCommand = checks.Rx(`^(?:npm (?:install|i|ci|add)|yarn(?: install| add)?|pnpm (?:install|i|add))(?:\s|$)`)

// installRule: plain unbotch running an install that fails. It comes after the rules that
// already explain npm's peer conflicts and engines, for what they don't cover.
func installRule(t *Target, r *Result) *checks.Diagnosis {
	if len(t.Cmd) < 1 || !checks.Contains([]string{"npm", "yarn", "pnpm"}, checks.ToolName(t.Cmd[0])) {
		return nil
	}
	if !installCommand.MatchString(checks.ToolName(t.Cmd[0]) + " " + strings.Join(t.Cmd[1:], " ")) {
		return nil
	}
	f := InstallWhy(r.Out, strings.Join(t.Cmd, " "))
	if f == nil {
		return nil
	}
	d := &checks.Diagnosis{Cause: f.Cause}
	for _, c := range f.Checks {
		d.Check("%s", c)
	}
	if f.Way != "" {
		way := strings.Fields(f.Way)
		d.Fixes = []checks.Fix{{Desc: "install again with " + f.Way + " (it risks this: " + f.Risk + ")", Does: checks.Installs, Apply: func() error { t.Cmd = way; return nil }}}
	}
	for _, a := range f.Advice {
		d.Advise("%s", a)
	}
	return d
}

// installOutput: an install that failed inside another command, like a setup script, npm
// rebuild or a package's own install step. Its output is as plain as an install's, so it gets
// the same explanation, but no fix: the command isn't an install unbotch can repeat with a flag.
func installOutput(t *Target, r *Result) *checks.Diagnosis {
	if !strings.Contains(r.Out, "gyp ERR!") && !strings.Contains(r.Out, "ERR_PNPM_PEER_DEP_ISSUES") && !notInRegistry.MatchString(r.Out) && !noVersion.MatchString(r.Out) {
		return nil
	}
	f := InstallWhy(r.Out, "")
	if f == nil {
		return nil
	}
	d := &checks.Diagnosis{Cause: f.Cause}
	for _, c := range f.Checks {
		d.Check("%s", c)
	}
	for _, a := range f.Advice {
		d.Advise("%s", a)
	}
	return d
}
