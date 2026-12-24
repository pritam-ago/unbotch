package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// installFailure is why npm, yarn or pnpm couldn't install, and the manager's own way out, if
// it has one: never taken without asking, since each has a cost.
type installFailure struct {
	cause  string
	checks []string
	advice []string
	way    string // the install command again, with the manager's way past it
	risk   string // what that way risks
}

var (
	yarnEngine    = regexp.MustCompile(`The engine "node" is incompatible with this module\. Expected version "([^"]+)"\. Got "([^"]+)"`)
	npmEngineReq  = regexp.MustCompile(`notsup Required: \{"node":"([^"]+)"`)
	npmEngineGot  = regexp.MustCompile(`notsup Actual: +\{.*"node":"([^"]+)"`)
	pnpmEngineReq = regexp.MustCompile(`Expected version: (\S+)`)
	pnpmEngineGot = regexp.MustCompile(`(?m)^Got: (\S+)`)
	peerFrom      = regexp.MustCompile(`peer (\S+?)@"([^"]+)" from (\S+)`)
	conflicting   = regexp.MustCompile(`Conflicting peer dependency: (\S+)`)
	notInRegistry = regexp.MustCompile(`404 Not Found - GET https?://\S+?/((?:@[\w.-]+/)?[\w.-]+) `)
	noVersion     = regexp.MustCompile(`No matching version found for ((?:@[\w.-]+/)?[\w.-]+)@(\S+?)\.?\s`)
)

// npmText is out without npm's "npm ERR! " or "npm error " in front of each line.
func npmText(out string) string {
	return regexp.MustCompile(`(?m)^npm (?:ERR!|error) ?`).ReplaceAllString(out, "")
}

var foundPkg = regexp.MustCompile(`(?m)^Found: (\S+)`)

// npmErrorText is npm's error lines only ("npm error ...", "npm ERR! ..."), without the prefix.
// npm prints warning blocks with the same headings ("Found:", "Could not resolve dependency:")
// before the error, so details are read from the error lines alone. Output with no npm error
// lines (yarn, pnpm) is kept as it is.
func npmErrorText(out string) string {
	ms := regexp.MustCompile(`(?m)^npm (?:ERR!|error) ?(.*?)\r?$`).FindAllStringSubmatch(out, -1)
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
			if h := regexp.MustCompile(`Conflicting peer dependency: (\S+)`).FindStringSubmatch(text[i:]); h != nil && pkgName(h[1]) == m[1] {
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
		`node_modules[\\/]((?:@[\w.-]+[\\/])?[\w.-]+): Running (?:pre|post)?install script, failed`,
		`((?:@[\w.-]+/)?[\w.-]+)@\d[\w.-]*:? (?:pre|post)?install`,
	} {
		if m := regexp.MustCompile(re).FindStringSubmatch(out); m != nil {
			return strings.ReplaceAll(m[1], `\`, "/")
		}
	}
	return ""
}

// nativeInstead: packages known not to build on recent Node, and what to use instead.
var nativeInstead = map[string]string{
	"node-sass": "node-sass is deprecated, and doesn't build on recent Node: replace it with sass (npm uninstall node-sass, then npm install sass), which needs no build",
	"bcrypt":    "or use bcryptjs, the same functions in plain JavaScript, with no build",
	"fibers":    "fibers doesn't work on Node 16 or newer: the code needs an older Node, or to stop using it",
}

// withFlag is an install command with a flag added to each npm, yarn or pnpm install in it.
func withFlag(cmd, flag string) string {
	return regexp.MustCompile(`\b((?:npm|yarn|pnpm) (?:install|i|ci|add)\b[^&|;]*?)(\s*(?:&&|\|\||;|$))`).ReplaceAllString(cmd, "${1} "+flag+"${2}")
}

func installWhy(out, cmd string) *installFailure {
	pm := "npm"
	switch {
	case strings.HasPrefix(cmd, "yarn"):
		pm = "yarn"
	case strings.HasPrefix(cmd, "pnpm"):
		pm = "pnpm"
	}
	engine := func(want, got, way string) *installFailure {
		return &installFailure{cause: fmt.Sprintf("the project wants Node %s, and this is Node %s", want, strings.TrimPrefix(got, "v")),
			checks: []string{`package.json pins it in "engines"`},
			advice: []string{fmt.Sprintf("or use Node %s for this project (nvm, fnm or volta can switch per project)", want)},
			way:    way, risk: "the code may really need that Node version, and fail later in ways that are harder to see"}
	}
	switch {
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
		f := &installFailure{cause: "two packages want versions of another that don't go together (a peer dependency conflict)",
			way: withFlag(cmd, "--legacy-peer-deps"), risk: "it installs them anyway: the package that wanted another version may not work"}
		if wanter, pkg, rng, has, ok := peerPair(out); ok {
			f.checks = append(f.checks, fmt.Sprintf("%s wants %s %s", wanter, pkg, rng))
			if has != "" {
				f.checks = append(f.checks, "the project has "+has)
			}
		}
		f.advice = append(f.advice, "or update the package that wants the older version, if a newer one supports yours")
		return f
	case strings.Contains(out, "ERR_PNPM_PEER_DEP_ISSUES"):
		return &installFailure{cause: "some packages' peer dependencies aren't met", way: withFlag(cmd, "--config.strict-peer-dependencies=false"),
			risk: "it installs them anyway: a package whose peer is missing or the wrong version may not work"}
	case strings.Contains(out, "can only install packages when your package.json and package-lock.json"):
		return &installFailure{cause: "package-lock.json doesn't match package.json, and npm ci won't change it",
			way: strings.Replace(cmd, "npm ci", "npm install", 1), risk: "it updates package-lock.json to match"}
	case strings.Contains(out, "Your lockfile needs to be updated, but yarn was run with `--frozen-lockfile`"):
		return &installFailure{cause: "yarn.lock doesn't match package.json, and yarn was told not to change it",
			way: strings.TrimSpace(strings.Replace(cmd, " --frozen-lockfile", "", 1)), risk: "it updates yarn.lock to match"}
	case strings.Contains(out, "ERR_PNPM_OUTDATED_LOCKFILE"):
		return &installFailure{cause: "pnpm-lock.yaml doesn't match package.json, and pnpm was told not to change it",
			way: withFlag(strings.Replace(cmd, " --frozen-lockfile", "", 1), "--no-frozen-lockfile"), risk: "it updates pnpm-lock.yaml to match"}
	case strings.Contains(out, "gyp ERR!"):
		pkg := nativePkg(out)
		f := &installFailure{cause: "a package builds native code, and that build failed",
			advice: []string{"it needs Python and a C++ compiler (on Windows: Visual Studio Build Tools), or a version of the package that supports this Node"}}
		if pkg != "" {
			f.cause = pkg + " builds native code, and that build failed"
		}
		if a := nativeInstead[pkg]; a != "" {
			f.advice = append([]string{a}, f.advice...)
		}
		return f
	case notInRegistry.MatchString(out):
		name := notInRegistry.FindStringSubmatch(out)[1]
		return &installFailure{cause: name + " isn't in the npm registry", advice: []string{"check its name in package.json; a private package needs the registry and login it comes from"}}
	case noVersion.MatchString(out):
		m := noVersion.FindStringSubmatch(out)
		return &installFailure{cause: fmt.Sprintf("no version of %s matches %s", m[1], m[2]), advice: []string{"check the version in package.json against the ones published"}}
	case regexp.MustCompile(`ENOTFOUND registry|EAI_AGAIN|ETIMEDOUT|ECONNRESET|network request to .* failed`).MatchString(out):
		return &installFailure{cause: pm + " can't reach the package registry", advice: []string{"check the network, and any proxy or registry setting in .npmrc"}}
	case strings.Contains(out, "EACCES") || strings.Contains(out, "EPERM"):
		return &installFailure{cause: pm + " isn't allowed to write where it installs",
			advice: []string{"don't use sudo for a project's packages; for global ones, set a folder you own: npm config set prefix ~/.npm-global"}}
	}
	return nil
}

// installCommand is npm, yarn or pnpm installing packages.
var installCommand = regexp.MustCompile(`^(?:npm (?:install|i|ci|add)|yarn(?: install| add)?|pnpm (?:install|i|add))(?:\s|$)`)

// installRule: plain unbotch running an install that fails. It comes after the rules that
// already explain npm's peer conflicts and engines, for what they don't cover.
func installRule(t *Target, r *Result) *checks.Diagnosis {
	if len(t.Cmd) < 1 || !checks.Contains([]string{"npm", "yarn", "pnpm"}, checks.ToolName(t.Cmd[0])) {
		return nil
	}
	if !installCommand.MatchString(checks.ToolName(t.Cmd[0]) + " " + strings.Join(t.Cmd[1:], " ")) {
		return nil
	}
	f := installWhy(r.out, strings.Join(t.Cmd, " "))
	if f == nil {
		return nil
	}
	d := &checks.Diagnosis{Cause: f.cause}
	for _, c := range f.checks {
		d.Check("%s", c)
	}
	if f.way != "" {
		way := strings.Fields(f.way)
		d.Fixes = []checks.Fix{{Desc: "install again with " + f.way + " (it risks this: " + f.risk + ")", Apply: func() error { t.Cmd = way; return nil }}}
	}
	for _, a := range f.advice {
		d.Advise("%s", a)
	}
	return d
}
