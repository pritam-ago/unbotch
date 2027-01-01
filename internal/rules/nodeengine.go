package rules

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// stackPackage finds the packages a Node error names, by their node_modules paths, nearest the
// error first.
var stackPackage = checks.Rx(`node_modules[\\/]((?:@[\w.-]+[\\/])?[\w.-]+)[\\/]`)

// nodeTooOld: a package in the error, or the tool the script runs, needs a newer Node than this
// one. npm only warns about "engines" when it installs (EBADENGINE), so the first sign is often
// a crash deep in the package, such as a missing export from node:util.
func nodeTooOld(t *Target, r *Result) *checks.Diagnosis {
	if r.Exit == 0 || !strings.Contains(r.Out, "node_modules") && !npmScriptLine.MatchString(r.Out) && !nodeBuiltinMissing.MatchString(r.Out) {
		return nil
	}
	have := nodeVersionNow()
	var pkgs []string
	if m := npmScriptLine.FindStringSubmatch(r.Out); m != nil { // the tool the script runs: vite, next, ng
		tool := strings.Fields(m[2])[0]
		if p, ok := toolPackage[tool]; ok {
			tool = p
		}
		pkgs = append(pkgs, tool)
	}
	for _, m := range stackPackage.FindAllStringSubmatch(r.Out, -1) {
		pkgs = append(pkgs, strings.ReplaceAll(m[1], `\`, "/"))
	}
	seen, read := map[string]bool{}, false
	for _, name := range pkgs {
		if seen[name] {
			continue
		}
		seen[name] = true
		p := plan.ReadJSONPkg(filepath.Join("node_modules", filepath.FromSlash(name), "package.json"))
		if p == nil {
			continue
		}
		want := p.Engines["node"]
		read = read || want != ""
		if min := minVersion(want); have != "" && min != "" && versionLess(have, min) {
			d := &checks.Diagnosis{Cause: fmt.Sprintf("this Node is too old for %s: it needs Node %s, and this is Node %s", name, want, have)}
			d.Check(`node_modules/%s/package.json says so in "engines"`, name)
			d.Advise("install Node %s or newer from nodejs.org (Node runs the project's JavaScript; nvm or fnm can keep several versions)", min)
			d.Advise("then reinstall the packages with the new Node: delete node_modules and run %s install", checks.NpmTool())
			return d
		}
	}
	// No package said which Node it wants (or there's no node_modules here, as with a pasted
	// error): a package asking Node's own modules for something they don't have is still the
	// sign of a Node older than the package.
	if m := nodeBuiltinMissing.FindStringSubmatch(r.Out); m != nil && !read {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("a package uses %s from Node's %s module, which this Node doesn't have: Node is probably too old for it", m[2], m[1])}
		d.Advise(`check which Node the package wants ("engines" in its package.json under node_modules), and install that version or newer`)
		return d
	}
	return nil
}

// nodeBuiltinMissing is Node failing to find an export of one of its own modules.
var nodeBuiltinMissing = checks.Rx(`requested module '(node:[\w/]+)' does not provide an export named '(\w+)'`)

// minVersion is the lowest version a semver range allows ("^20.19.0 || >=22.12.0" is 20.19.0),
// or "" when it allows any or can't be read: then nothing is said.
func minVersion(rng string) string {
	low := ""
	rng = checks.Pat(`(>=|<=|>|<|=|\^|~)\s+`).ReplaceAllString(rng, "$1") // ">= 20.0.0" is ">=20.0.0"
	for _, alt := range strings.Split(rng, "||") {
		alt = strings.TrimSpace(alt)
		v := ""
		for _, part := range strings.Fields(alt) {
			if m := checks.Pat(`^(?:>=|\^|~|=|v)?(\d+)(?:\.(\d+|x|\*))?(?:\.(\d+|x|\*))?$`).FindStringSubmatch(part); m != nil {
				v = m[1] + "." + zeroX(m[2]) + "." + zeroX(m[3])
			} else if m := checks.Pat(`^>(\d+)$`).FindStringSubmatch(part); m != nil {
				v = strconv.Itoa(checks.Atoi(m[1])+1) + ".0.0"
			} else if strings.HasPrefix(part, "<") {
				continue
			} else {
				return "" // a form this doesn't read: say nothing
			}
		}
		if v == "" {
			return "" // only an upper bound, or *: any old version is allowed
		}
		if low == "" || versionLess(v, low) {
			low = v
		}
	}
	return low
}

func zeroX(s string) string {
	if s == "" || s == "x" || s == "*" {
		return "0"
	}
	return s
}

// versionLess compares two dotted versions by number.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = checks.Atoi(checks.Pat(`^\d+`).FindString(pa[i]))
		}
		if i < len(pb) {
			y = checks.Atoi(checks.Pat(`^\d+`).FindString(pb[i]))
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// nodeVersionNow is the Node on PATH; tests set another.
var nodeVersionNow = NodeVersion
