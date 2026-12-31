package rules

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
)

func nodeRules(t *Target, r *Result) *checks.Diagnosis {
	p, _ := checks.ReadPkg()
	if p == nil {
		p = &checks.PkgJSON{}
	}
	if m := checks.Find(`Missing script: "?([\w:.\-]+)"?`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("package.json has no script called %q", m[1])}
		var s []string
		for k := range p.Scripts {
			s = append(s, k)
		}
		if len(s) > 0 {
			d.Check("the scripts it does have: %s", strings.Join(s, ", "))
			if n := checks.Closest(m[1], s); n != "" {
				d.Advise("did you mean %s?", n)
			}
		}
		return d
	}
	install := installPackages("install the project's dependencies")
	if m := checks.Find(`(?:sh: \d+: |sh: |^|\n)'?([\w.\-]+)'?(?:: not found|: command not found| is not recognized)`, r.Out); m != nil && !checks.Exists("node_modules") && len(p.Dependencies)+len(p.DevDependencies) > 0 {
		d := &checks.Diagnosis{Cause: m[1] + " isn't available because the project's packages aren't installed"}
		d.Check("there's a package.json but no node_modules folder")
		d.Fixes = []checks.Fix{install}
		guardInstall(d, "node")
		return d
	}
	if m := checks.Find(`Cannot find (?:module|package) '([^']+)'`, r.Out); m != nil {
		name := m[1]
		d := &checks.Diagnosis{Cause: fmt.Sprintf("Node can't find the module %q", name)}
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/") || filepath.IsAbs(name) || regexp.MustCompile(`^[A-Za-z]:`).MatchString(name) {
			if notBuilt(d, name) {
				return d
			}
			d.Check("that's a path to a file, and nothing is there")
			dir := filepath.Dir(name)
			if f, _ := Where(t, r); !filepath.IsAbs(name) && f != "" {
				dir = filepath.Join(filepath.Dir(f), dir)
			}
			if n := checks.Closest(filepath.Base(name), checks.FileNames(dir)); n != "" {
				d.Check("the closest file in that folder is %s", n)
				d.Advise("fix the path. With import syntax, Node also needs the .js ending")
			}
			return d
		}
		parts := strings.Split(name, "/")
		pkg := parts[0]
		if strings.HasPrefix(name, "@") && len(parts) > 1 {
			pkg += "/" + parts[1]
		}
		if p.Dependencies[pkg] != "" || p.DevDependencies[pkg] != "" {
			d.Check("%s is in package.json but isn't installed", pkg)
			d.Fixes = []checks.Fix{install}
			guardInstall(d, "node")
		} else if typo := checks.Closest(pkg, append(checks.SortedKeys(p.Dependencies), checks.SortedKeys(p.DevDependencies)...)); typo != "" {
			// package.json has a near name: adding the right one would fail on the wrong one first.
			d.Check("package.json lists %q, which looks like a typo for %s", typo, pkg)
			d.Advise("fix the name in package.json (%q to %q), then run %s install", typo, pkg, checks.NpmTool())
		} else if want := likelyTypo(pkg, popularNpm); want != "" {
			// Never offer to add a near-miss of a popular name: look-alike packages wait for that typo.
			d.Check("%s isn't in package.json, and it's one letter off %s, a package people use a lot: probably a typo", pkg, want)
			d.Advise("fix the require or import to %q. Installing %q could fetch a look-alike package made to catch this typo", want, pkg)
		} else {
			d.Check("%s isn't in package.json", pkg)
			d.Fixes = []checks.Fix{{Desc: checks.NpmTool() + " add " + pkg, Does: "changes package.json, " + checks.Installs, Apply: func() error {
				if checks.NpmTool() == "npm" {
					return checks.Loud("npm", "install", pkg)
				}
				return checks.Loud(checks.NpmTool(), "add", pkg)
			}}}
		}
		return d
	}
	switch {
	case strings.Contains(r.Out, "Cannot use import statement outside a module"):
		return &checks.Diagnosis{Cause: "this file uses import, but Node is treating it as an older CommonJS file",
			Advice: []string{`add "type": "module" to package.json, or rename the file to .mjs`}}
	case strings.Contains(r.Out, "require is not defined"):
		return &checks.Diagnosis{Cause: "this file uses require(), but Node is treating it as an ES module",
			Advice: []string{"use import instead, or rename the file to .cjs"}}
	case strings.Contains(r.Out, "heap out of memory"):
		return &checks.Diagnosis{Cause: "Node ran out of memory",
			Advice: []string{"look for an array or cache that only grows. To buy time: NODE_OPTIONS=--max-old-space-size=4096"}}
	}
	if m := checks.Find(`TypeError: Cannot (?:read|set) propert(?:y|ies) (?:of (undefined|null) \((?:reading|setting) '([^']+)'\)|'([^']+)' of (undefined|null))`, r.Out); m != nil {
		val, prop := m[1]+m[4], m[2]+m[3]
		d := &checks.Diagnosis{Cause: fmt.Sprintf("something is %s, and the code asked it for .%s", val, prop)}
		d.File, d.Line = Where(t, r)
		if e := regexp.MustCompile(`([\w$]+(?:\([^()]*\)|\[[^\]]*\]|\.[\w$]+)*)\.` + regexp.QuoteMeta(prop) + `\b`).FindStringSubmatch(SrcLine(d.File, d.Line)); e != nil {
			d.Cause = fmt.Sprintf("%s is %s, and the code asked it for .%s", e[1], val, prop)
		}
		d.Advise("check where it gets its value. A missing await is a common reason")
		return d
	}
	if m := checks.Find(`ReferenceError: (\S+) is not defined`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: m[1] + " was never defined"}
		d.File, d.Line = Where(t, r)
		if n := checks.ClosestIdent(m[1], d.File); d.File != "" && n != "" {
			d.Check("a similar name in this file: %s", n)
		} else {
			d.Advise("import it, or declare it before this line")
		}
		return d
	}
	if m := checks.Find(`TypeError: (.+) is not a function`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: m[1] + " isn't a function, but the code calls it"}
		d.Advise("check the spelling, and whether the import should have { } around the name")
		return d
	}
	if m := checks.Find(`(?m)^\s+SyntaxError: (.+)\n\s+at .*node:internal/modules`, r.Out); m != nil { // a bundler passing on Node's error
		d := &checks.Diagnosis{Cause: "Node can't read a JavaScript file: " + m[1]}
		d.Advise("a file the build loads has a mistake in it, or this Node is too old for the syntax a package uses (this is Node %s)", nodeVersionNow())
		return d
	}
	if m := checks.Find(`(?m)^(?:Uncaught )?((?:\w*Error)(?: \[\w+\])?): (.+)$`, r.Out); m != nil {
		if strings.Contains(m[2], "ENOENT") || strings.Contains(m[2], "EACCES") || strings.Contains(m[2], "ENOSPC") {
			return nil
		}
		// No rule knows it: say so, and repeat the program's own words rather than guess.
		return &checks.Diagnosis{Cause: "the program stopped with its own error: " + m[1] + ": " + m[2], Echo: true}
	}
	if m := bunError.FindStringSubmatch(r.Out); m != nil {
		return &checks.Diagnosis{Cause: "the program stopped with its own error: " + m[1], Echo: true}
	}
	return nil
}

func nodeMore(t *Target, r *Result) *checks.Diagnosis {
	if strings.Contains(r.Out, "Could not find a production build in the '") && !checks.Exists(filepath.Join(".next", "BUILD_ID")) {
		d := &checks.Diagnosis{Cause: "next start serves a finished build, and there isn't one yet"}
		d.Check("there's no .next/BUILD_ID here")
		if p, _ := checks.ReadPkg(); p != nil && p.Scripts["build"] != "" {
			d.Fixes = []checks.Fix{{Desc: "build it first (" + checks.NpmTool() + " run build), then run again", Does: checks.RunsProject,
				Apply: func() error { return checks.Loud(checks.NpmTool(), "run", "build") }}}
		} else {
			d.Advise("build it first: npx next build")
		}
		d.Advise("while you're writing code, use next dev instead: it needs no build")
		return d
	}
	if strings.Contains(r.Out, "certificate has expired") {
		for _, f := range []string{"yarn.lock", "package-lock.json", "pnpm-lock.yaml", ".npmrc", ".yarnrc"} {
			if b, _ := os.ReadFile(f); bytes.Contains(b, []byte("registry.npm.taobao.org")) {
				d := &checks.Diagnosis{Cause: "the project downloads its packages from a registry that has closed: registry.npm.taobao.org closed, and its certificate has expired"}
				d.Check("%s names it", f)
				d.Advise("replace https://registry.npm.taobao.org with https://registry.npmmirror.com, its new address, or https://registry.npmjs.org, in %s, then install again", f)
				return d
			}
		}
	}
	if strings.Contains(r.Out, "ERR_OSSL_EVP_UNSUPPORTED") || strings.Contains(r.Out, "0308010C:digital envelope routines") {
		d := &checks.Diagnosis{Cause: "an old webpack (often inside react-scripts 4) uses a hash that Node 17 and newer turned off"}
		if v := NodeVersion(); v != "" {
			d.Check("this is Node %s", v)
		}
		opts := strings.TrimSpace(os.Getenv("NODE_OPTIONS") + " --openssl-legacy-provider")
		d.Fixes = []checks.Fix{{Desc: "run with NODE_OPTIONS=--openssl-legacy-provider", Safe: true,
			Keep:  "upgrade to react-scripts 5 or webpack 5, which don't need it",
			Apply: func() error { t.setEnv("NODE_OPTIONS", opts); return nil }}}
		return d
	}
	if strings.Contains(npmErrorText(r.Out), "ERESOLVE") { // npm also warns with ERESOLVE, and goes on
		d := &checks.Diagnosis{Cause: "npm found a version clash between packages"}
		if wanter, pkg, rng, has, ok := peerPair(r.Out); ok && has != "" {
			d.Cause = fmt.Sprintf("npm found a version clash: %s wants %s@\"%s\", but the project has %s", wanter, pkg, rng, has)
		}
		d.Advise("the lasting fix: upgrade the package that wants the older version, if a newer one supports yours")
		d.Fixes = []checks.Fix{{Desc: "install anyway with npm install --legacy-peer-deps (the clash may still break at runtime)", Does: checks.Installs,
			Apply: func() error { return checks.Loud("npm", "install", "--legacy-peer-deps") }}}
		return d
	}
	if m := checks.Find(`NODE_MODULE_VERSION (\d+)\. This version of Node\.js requires\s+NODE_MODULE_VERSION (\d+)`, r.Out); m != nil {
		pkg := "a native package"
		// Node names the module in the same message; any other node_modules path in the output
		// (a stack frame, say) may be another package.
		if p := checks.Find(`The module '[^'\n]*?node_modules[\\/]((?:@[^\\/'\n]+[\\/])?[^\\/'\n]+)`, r.Out); p != nil {
			pkg = strings.ReplaceAll(p[1], `\`, "/")
		}
		d := &checks.Diagnosis{Cause: fmt.Sprintf("%s was built for Node %s, but this is Node %s", pkg, nodeABI(m[1]), nodeABI(m[2]))}
		d.Check("native packages are compiled for one Node version. Switching Node (nvm, an upgrade) needs a rebuild")
		d.Fixes = []checks.Fix{{Desc: "rebuild native packages for this Node (npm rebuild)", Does: "runs the packages' own build scripts",
			Apply: func() error { return checks.Loud("npm", "rebuild") }}}
		return d
	}
	if m := checks.Find(`installed (esbuild) for another platform|Cannot find module (@rollup/rollup-[\w-]+)|Could not load the "(sharp)" module using the`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: m[1] + m[2] + m[3] + " has native code, and node_modules was installed on another system"}
		d.Check("node_modules copied from another computer, a synced folder or a Docker volume does this")
		d.Advise("delete node_modules and run %s install here. I won't delete it for you", checks.NpmTool())
		return d
	}
	yarn := checks.Find(`error (\S+): The engine "node" is incompatible with this module\. Expected version "([^"]+)"\. Got "([^"]+)"`, r.Out)
	if npm := checks.Find(`(?s)ERR! engine Not compatible with your version of node/npm: (\S+).*?Required: \{"node":"([^"]+)"\}.*?"node":"v?([^"]+)"`, r.Out); yarn == nil && npm != nil {
		yarn = npm
	}
	if yarn != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("%s needs Node %s, and this is Node %s", yarn[1], yarn[2], yarn[3])}
		d.Advise("install a Node version it supports (nvm, fnm or nodejs.org), then open a new terminal")
		return d
	}
	if strings.Contains(r.Out, "@prisma/client did not initialize yet") {
		d := &checks.Diagnosis{Cause: "the Prisma client hasn't been generated from your schema yet"}
		d.Fixes = []checks.Fix{{Desc: "generate it (npx prisma generate)", Does: "runs the project's Prisma, which writes into node_modules", Keep: "add \"postinstall\": \"prisma generate\" to package.json scripts",
			Apply: func() error { return checks.Loud("npx", "--no", "prisma", "generate") }}}
		return d
	}
	return nil
}

func NodeVersion() string {
	out, err := checks.Quiet(5*time.Second, nil, "node", "--version")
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
		if filepath.IsAbs(m[1]) && checks.RelPath(m[1]) == "" && isAbove(filepath.Dir(m[1])) {
			return strings.ReplaceAll(m[2], `\`, "/"), m[1]
		}
	}
	return "", ""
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
