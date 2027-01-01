package rules

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var (
	// src/a.ts(2,7): error TS2322: ... and, in a terminal, src/a.ts:2:58 - error TS2304: ...
	tsError   = checks.Rx(`(?m)([\w@./\\+\[\]()$-]+\.[cm]?tsx?)(?:\((\d+),\d+\):|:(\d+):\d+ -) error (TS\d+): (.+)$`)
	mypyError = checks.Rx(`(?m)^([^\s:]+\.pyi?):(\d+)(?::\d+)?: error: (.+?)(?:\s+\[([\w-]+)\])?$`)
	tsModule  = checks.Rx(`Cannot find module '([^']+)'`)
)

// typesFor are the packages whose types give a name TypeScript can't find.
var typesFor = map[string]string{"TS2580": "@types/node", "TS2591": "@types/node", "TS2582": "@types/jest", "TS2593": "@types/jest", "TS2581": "@types/jquery", "TS2592": "@types/jquery"}

// tsErrors explains what the TypeScript compiler (or mypy, for Python) found: the first error,
// how many there are, and what the usual ones need.
func tsErrors(t *Target, r *Result) *checks.Diagnosis {
	out := checks.Ansi.ReplaceAllString(r.Out, "")
	all := tsError.FindAllStringSubmatch(out, -1)
	if all == nil {
		ms := mypyError.FindAllStringSubmatch(out, -1)
		if ms == nil || !checks.Pat(`(?m)^Found \d+ errors? in \d+ file`).MatchString(out) {
			return nil
		}
		return typeErrors("mypy", len(ms), ms[0][1], ms[0][2], ms[0][3])
	}
	seen := map[string]bool{} // a build that runs tsc twice says each error twice
	for _, m := range all {
		seen[m[0]] = true
	}
	m := all[0]
	for _, e := range all { // the project's own errors first
		if !strings.Contains(e[1], "node_modules") {
			m = e
			break
		}
	}
	file, line, code, msg := m[1], m[2]+m[3], m[4], strings.TrimSpace(m[5])
	if pkg := packageOf(file); pkg != "" {
		if code == "TS2315" && strings.Contains(msg, "'Buffer'") {
			d := &checks.Diagnosis{Cause: fmt.Sprintf("the @types/node here is older than %s's types need: they use Buffer<...>, which came with @types/node 22", pkg)}
			d.Check("the errors are inside node_modules, not in the project's code")
			d.Advise("%s", addDev("@types/node@latest"))
			return d
		}
		d := &checks.Diagnosis{Cause: fmt.Sprintf("TypeScript stopped on the types of the package %s: %s", pkg, msg)}
		d.Check("no error is in the project's own code")
		d.Advise(`"skipLibCheck": true under compilerOptions in tsconfig.json leaves out packages' own type files`)
		d.Advise("or bring %s and typescript to versions made for each other", pkg)
		return d
	}
	if want := typesFor[code]; want != "" {
		d := &checks.Diagnosis{Cause: "TypeScript doesn't know the names Node gives every program: " + shortTS(msg)}
		if want != "@types/node" {
			d.Cause = "TypeScript is missing the types for a name in the code: " + shortTS(msg)
		}
		tsAt(d, file, line)
		if checks.Exists(filepath.Join("node_modules", filepath.FromSlash(want))) {
			d.Check("%s is installed", want)
			d.Advise(`tsconfig.json leaves it out: add "%s" to "types" under compilerOptions`, strings.TrimPrefix(want, "@types/"))
		} else {
			d.Check("%s isn't in node_modules", want)
			d.Advise("%s", addDev(want))
		}
		return d
	}
	if mod := tsModule.FindStringSubmatch(msg); mod != nil && code == "TS2307" {
		d := missingImport(file, mod[1])
		tsAt(d, file, line)
		return d
	}
	if code == "TS7016" {
		if mod := checks.Pat(`declaration file for module '([^']+)'`).FindStringSubmatch(msg); mod != nil && !strings.HasPrefix(mod[1], ".") {
			pkg := npmName(mod[1])
			d := &checks.Diagnosis{Cause: "the package " + pkg + " has no types, and the project's settings want them"}
			tsAt(d, file, line)
			d.Advise("see if someone wrote them: npm view %s. If so, add it: %s", typesName(pkg), addDev(typesName(pkg)))
			d.Advise(`if not, a file in the project with: declare module "%s"`, pkg)
			return d
		}
	}
	d := typeErrors("TypeScript", len(seen), file, line, msg)
	switch code {
	case "TS2304", "TS2552":
		d.Advise("import that name, or declare it. If it's a type from a package, its types may not be installed")
	case "TS2531", "TS2532", "TS18047", "TS18048", "TS18049":
		d.Advise("the value can be null or undefined there: check it first, or give it a default")
	case "TS7006", "TS7031":
		d.Advise("give that parameter a type")
	}
	return d
}

// tsImport is TypeScript's word on an import, which reads like Node's own error for one.
func tsImport(t *Target, r *Result) *checks.Diagnosis {
	if !strings.Contains(r.Out, "error TS2307: Cannot find module") {
		return nil
	}
	return tsErrors(t, r)
}

func typeErrors(tool string, n int, file, line, msg string) *checks.Diagnosis {
	d := &checks.Diagnosis{Cause: fmt.Sprintf("%s found %d errors. The first: %s", tool, n, msg)}
	if n == 1 {
		d.Cause = tool + " found an error: " + msg
	}
	tsAt(d, file, line)
	return d
}

func tsAt(d *checks.Diagnosis, file, line string) {
	if checks.Exists(file) {
		d.File = file
		d.Line, _ = strconv.Atoi(line)
	} else {
		d.Check("it's at %s:%s", file, line)
	}
}

// shortTS is the first sentence of a TypeScript message.
func shortTS(msg string) string {
	s, _, _ := strings.Cut(msg, ". ")
	return strings.TrimSuffix(s, ".")
}

// typesName is where the community's types for a package live: @types/a, @types/scope__a.
func typesName(pkg string) string {
	return "@types/" + strings.Replace(strings.TrimPrefix(pkg, "@"), "/", "__", 1)
}

// packageOf is the package a file in node_modules belongs to, or "".
func packageOf(file string) string {
	file = filepath.ToSlash(file)
	i := strings.LastIndex(file, "node_modules/")
	if i < 0 {
		return ""
	}
	return npmName(file[i+len("node_modules/"):])
}

// npmName is the package an import names: @a/b/c is @a/b's, d/e is d's.
func npmName(imp string) string {
	parts := strings.Split(imp, "/")
	if strings.HasPrefix(imp, "@") && len(parts) > 1 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// addDev is the command that adds a development package with the project's package manager.
func addDev(pkg string) string {
	pm, _ := checks.ProjectManager(".")
	return map[string]string{"npm": "npm install --save-dev ", "yarn": "yarn add --dev ", "pnpm": "pnpm add --save-dev ", "bun": "bun add --dev "}[pm] + pkg
}

// Bundlers that can't find an import: webpack, Vite (Rollup and Rolldown), esbuild.
var cantResolve = []struct {
	re        *checks.Re
	imp, from int // the groups that hold the import and the file it's in
}{
	{checks.Rx(`\[UNRESOLVED_IMPORT\] Could not resolve '([^']+)' in (\S+)`), 1, 2},
	{checks.Rx(`Failed to resolve import "([^"]+)" from "([^"]+)"`), 1, 2},
	{checks.Rx(`Rollup failed to resolve import "([^"]+)" from "([^"]+)"`), 1, 2},
	{checks.Rx(`Could not resolve "([^"]+)"\s+([^\s:]+):\d+:\d+:`), 1, 2},
	{checks.Rx(`(?m)in (\S+\.\w+)(?: [\d:-]+)?\r?\nModule not found: Error: Can't resolve '([^']+)'`), 2, 1},
	{checks.Rx(`Module not found: (?:Error: )?Can't resolve '([^']+)'`), 1, 0},
}

// bundlerCantResolve explains an import no bundler rule before it knew: a package that isn't
// installed or isn't listed, or a file that isn't there.
func bundlerCantResolve(t *Target, r *Result) *checks.Diagnosis {
	out := checks.Ansi.ReplaceAllString(r.Out, "")
	for _, c := range cantResolve {
		if m := c.re.FindStringSubmatch(out); m != nil {
			from := ""
			if c.from > 0 {
				from = m[c.from]
			}
			return missingImport(from, m[c.imp])
		}
	}
	return nil
}

// missingImport explains an import that leads nowhere. from is the file it's in, "" if unknown.
func missingImport(from, imp string) *checks.Diagnosis {
	from = strings.TrimPrefix(filepath.ToSlash(from), "./")
	if strings.HasPrefix(imp, ".") || strings.HasPrefix(imp, "/") {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("something imports %s, and there's no such file", imp)}
		if from == "" {
			d.Advise("check the path and the file's name, capital letters too")
			return d
		}
		d.Cause = fmt.Sprintf("%s imports %s, and there's no such file", from, imp)
		dir := filepath.Dir(filepath.Join(filepath.Dir(from), filepath.FromSlash(imp)))
		if n := checks.Closest(filepath.Base(imp), bareNames(dir)); n != "" {
			for _, f := range checks.FileNames(dir) {
				if strings.TrimSuffix(f, filepath.Ext(f)) == n {
					n = f
				}
			}
			d.Check("the closest file there is %s", n)
		}
		if at := ignoredAt(filepath.ToSlash(filepath.Join(dir, filepath.Base(imp)))); at != "" {
			d.Check("%s keeps it out of git, so a clone of the project doesn't have it", at)
		}
		d.Advise("check the path and the file's name, capital letters too. Some files are only made by a build or generate script")
		return d
	}
	pkg := npmName(imp)
	d := &checks.Diagnosis{Cause: fmt.Sprintf("the code imports %s, and it isn't installed", pkg)}
	if from != "" {
		d.Cause = fmt.Sprintf("%s imports %s, and it isn't installed", from, pkg)
	}
	switch {
	case checks.Exists(filepath.Join("node_modules", filepath.FromSlash(pkg), "package.json")):
		d.Cause = fmt.Sprintf("the package %s is installed, but has nothing called %s that this can load", pkg, imp)
		d.Advise("check that path in the package's docs: a new version may have moved it")
	case listedPkg(pkg):
		d.Check("%s is in package.json, but not in node_modules", pkg)
		if !checks.Exists("node_modules") {
			d.Fixes = []checks.Fix{installPackages("install the project's packages")}
			guardInstall(d, "node")
		} else {
			d.Advise("install the packages again and read what it says about %s: an optional or private package can fail quietly", pkg)
		}
	default:
		// A name that only an error gives is never installed from here: it can be a typo, or
		// a made-up package.
		d.Check("%s isn't in package.json", pkg)
		if want := likelyTypo(pkg, popularNpm); want != "" {
			d.Advise("it's one letter off %s, a package people use a lot: check the import", want)
		} else {
			d.Advise("if it's a package you want, look at it on npmjs.com, then add it. If it's the project's own name for a folder, the path alias isn't set up")
		}
	}
	return d
}

// listedPkg says whether package.json lists a package, in any of its lists.
func listedPkg(pkg string) bool {
	for _, l := range checks.ReadLines("package.json") {
		if strings.HasPrefix(strings.TrimSpace(l), `"`+pkg+`"`) || strings.Contains(l, `{"`+pkg+`":`) || strings.Contains(l, `,"`+pkg+`":`) {
			return true
		}
	}
	return false
}

// bareNames is the names in dir without their endings.
func bareNames(dir string) []string {
	var out []string
	for _, f := range checks.FileNames(dir) {
		out = append(out, strings.TrimSuffix(f, filepath.Ext(f)))
	}
	return out
}
