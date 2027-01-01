package rules

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// Bundler and workspace errors: an import a bundler can't resolve (a Node module in browser
// code, a path alias nothing sets up), next/image's host list, and a pnpm --filter that matches
// nothing. Each one is explained, never fixed: the change is in the project's own files.
func resolveRules(t *Target, r *Result) *checks.Diagnosis {
	for _, f := range []rule{nodeModuleInBrowser, aliasNotSetUp, nextImageHost, pnpmNoMatch} {
		if d := f(t, r); d != nil {
			return d
		}
	}
	return nil
}

// Node's own modules, which no browser has.
var browserCantResolve = checks.Rx(`Module not found: (?:Error: )?Can't resolve '((?:node:)?(?:fs|fs/promises|path|child_process|net|tls|dns|os|crypto|zlib|http|https|stream|worker_threads|readline|module))'`)

func nodeModuleInBrowser(t *Target, r *Result) *checks.Diagnosis {
	m := browserCantResolve.FindStringSubmatch(r.Out)
	if m == nil {
		return nil
	}
	mod := strings.TrimPrefix(m[1], "node:")
	d := &checks.Diagnosis{Cause: fmt.Sprintf("code that uses Node's %q module ended up in code for the browser, which has no %s", mod, mod)}
	trace := importTrace(r.Out)
	if len(trace) > 0 {
		d.Cause = fmt.Sprintf("%s uses Node's %q module, and it's bundled for the browser, which has no %s", trace[0], mod, mod)
		d.File = trace[0]
		if len(trace) > 1 {
			chain := trace[1:]
			for i, f := range chain {
				if usesClient(f) {
					chain[i] = f + ` ("use client")`
				}
			}
			d.Check("it gets there through: %s", strings.Join(chain, " <- "))
		}
	}
	d.Advise("keep %s on the server: call it from a server component, a route handler or a server action, and pass the result down. In plain React apps, read it on your API server instead", mod)
	return d
}

// importTrace is the files of a bundler's import trace, the failing one first: Next 13 to 15
// write "Import trace for requested module:", Next 16 writes "Import traces:" by environment.
func importTrace(out string) []string {
	out = checks.Ansi.ReplaceAllString(out, "")
	var files []string
	i := strings.Index(out, "Import trace for requested module:")
	if i < 0 {
		i = strings.Index(out, "Import traces:")
	}
	if i < 0 {
		return nil
	}
	for _, l := range strings.Split(out[i:], "\n")[1:] {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasSuffix(l, ":") {
			if len(files) > 0 && l == "" {
				break
			}
			continue
		}
		f := strings.TrimSpace(checks.Pat(`\s*\[[^\]]*\]$`).ReplaceAllString(l, ""))
		if !strings.HasPrefix(f, "./") && !strings.HasPrefix(f, "../") {
			break
		}
		f = strings.TrimPrefix(f, "./")
		if !checks.Contains(files, f) {
			files = append(files, f)
		}
	}
	return files
}

// usesClient says whether a file starts with React's "use client".
func usesClient(f string) bool {
	for _, l := range checks.ReadLines(f) {
		if l = strings.TrimSpace(l); l == "" || strings.HasPrefix(l, "//") {
			continue
		}
		return strings.HasPrefix(l, `"use client"`) || strings.HasPrefix(l, `'use client'`)
	}
	return false
}

var aliasImport = checks.Rx(`Module not found: (?:Error: )?Can't resolve '((@|~)/[^']*)'`)

func aliasNotSetUp(t *Target, r *Result) *checks.Diagnosis {
	m := aliasImport.FindStringSubmatch(r.Out)
	if m == nil {
		return nil
	}
	imp, alias := m[1], m[2]+"/*"
	d := &checks.Diagnosis{Cause: fmt.Sprintf("the import %q uses the %s/ path alias, and the bundler can't map it to a file", imp, m[2])}
	in := partFolder(r.Out)
	cfg, target := "", ""
	for _, f := range []string{"tsconfig.json", "jsconfig.json"} {
		f = path.Join(in, f)
		if !checks.Exists(f) {
			continue
		}
		cfg = f
		b, _ := os.ReadFile(f)
		if p := regexp.MustCompile(`"` + regexp.QuoteMeta(alias) + `"\s*:\s*\[\s*"([^"]+)"`).FindSubmatch(b); p != nil {
			target = string(p[1])
		}
		break
	}
	rest := strings.TrimPrefix(imp, m[2]+"/")
	base, there := "./*", ""
	for _, b := range []string{"./*", "./src/*", "./app/*"} { // where the file is says what the alias should be
		if there = withExt(path.Join(in, strings.TrimSuffix(b, "*"), rest)); there != "" {
			base = b
			break
		}
	}
	if there == "" && checks.Exists(path.Join(in, "src")) {
		base = "./src/*"
	}
	where := "here"
	if in != "" {
		where = "in " + in
	}
	if target == "" && there != "" {
		d.Cause = fmt.Sprintf("nothing maps the %s/ alias in %q to a folder, so the bundler can't find the file", m[2], imp)
		d.Check("%s exists, so the file isn't missing", there)
	}
	switch {
	case cfg == "":
		d.Check("there's no tsconfig.json or jsconfig.json %s, which is where the %s/ alias is usually set up", where, m[2])
		name := "a jsconfig.json (or tsconfig.json)"
		if f := failingFile.FindStringSubmatch(checks.Ansi.ReplaceAllString(r.Out, "")); f != nil && checks.Pat(`\.tsx?$`).MatchString(f[1]) {
			name = path.Join(in, "tsconfig.json")
		}
		d.Advise(`add %s with: {"compilerOptions": {"paths": {"%s": ["%s"]}}}`, name, alias, base)
	case target == "":
		d.Check(`%s has no "paths" entry for "%s"`, cfg, alias)
		d.Advise(`add it under compilerOptions: "paths": {"%s": ["%s"]}`, alias, base)
	default:
		want := path.Join(in, strings.TrimSuffix(target, "*")+rest)
		if found := withExt(want); found != "" {
			d.Check("%s maps %s to %s, and %s exists", cfg, alias, target, found)
			d.Advise("the alias is set up, so the bundler isn't reading it: Vite needs it in resolve.alias in vite.config too (or the vite-tsconfig-paths plugin), and webpack in resolve.alias")
		} else {
			d.Cause = fmt.Sprintf("the import %q points at %s, which doesn't exist", imp, filepath.ToSlash(filepath.Clean(want)))
			d.Check("%s maps %s to %s", cfg, alias, target)
			if there != "" {
				d.Check("the file is %s", there)
				d.Advise(`change the line in %s to: "%s": ["%s"]`, cfg, alias, base)
			} else if at := ignoredAt(want); at != "" { // a .gitignore made for Python has lib/
				d.Check("%s keeps it out of git, so a clone of the project doesn't have it", at)
				d.Advise("copy it from the computer where it was written, then commit it there with: git add -f %s", filepath.ToSlash(filepath.Dir(filepath.Clean(want))))
				d.Advise("or write it again, if no copy is left")
			} else if strings.HasPrefix(imp, m[2]+"/components/ui/") || imp == m[2]+"/lib/utils" {
				d.Advise("check the file's name and folder: a component library's setup (like shadcn/ui) makes this file for you")
			} else {
				d.Advise("check the file's name and folder%s", ifGit(", and that it was committed: a clone only has what's in git"))
			}
		}
	}
	return d
}

// failingFile is the file a bundler names just above "Module not found".
var failingFile = checks.Rx(`\./([^\s:]+\.[jt]sx?)(?::\d+:\d+)?\s*\n[^\n]*Module not found`)

// partFolder is the folder that a bundler's paths start from, when a script here started it in a
// folder of its own, like client: the one that has the failing file. It's "" for this folder.
func partFolder(out string) string {
	m := failingFile.FindStringSubmatch(checks.Ansi.ReplaceAllString(out, ""))
	if m == nil || checks.Exists(m[1]) {
		return ""
	}
	var found []string
	for _, up := range []string{"*", "*/*"} {
		pkgs, _ := filepath.Glob(up + "/package.json")
		for _, p := range pkgs {
			if dir := filepath.ToSlash(filepath.Dir(p)); !strings.Contains(dir, "node_modules") && checks.Exists(path.Join(dir, m[1])) {
				found = append(found, dir)
			}
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// ifGit is s in a git repository, and "" anywhere else.
func ifGit(s string) string {
	if exec.Command("git", "rev-parse", "--is-inside-work-tree").Run() != nil {
		return ""
	}
	return s
}

// ignoredAt is the line of the ignore file that keeps the script file p out of git, as
// ".gitignore:2 (lib/)", or "".
func ignoredAt(p string) string {
	for _, e := range []string{"", ".ts", ".tsx", ".js", ".jsx"} {
		out, err := exec.Command("git", "check-ignore", "-v", "--", filepath.Clean(p)+e).Output()
		if err != nil {
			continue
		}
		rule, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
		if m := checks.Pat(`^(.*:\d+):(.*)$`).FindStringSubmatch(rule); m != nil {
			return m[1] + " (" + m[2] + ")"
		}
	}
	return ""
}

// withExt finds the file an import means: the path itself, with a script extension, or an
// index file in it.
func withExt(p string) string {
	p = filepath.Clean(p)
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return filepath.ToSlash(p)
	}
	for _, e := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".vue", ".svelte"} {
		if checks.Exists(p + e) {
			return filepath.ToSlash(p + e)
		}
		if checks.Exists(filepath.Join(p, "index"+e)) {
			return filepath.ToSlash(filepath.Join(p, "index"+e))
		}
	}
	return ""
}

var unconfiguredHost = checks.Rx(`Invalid src prop \(([^)\s]+)\) on ` + "`next/image`" + `, hostname "([^"]+)" is not configured under images in your ` + "`(next\\.config\\.\\w+)`")

func nextImageHost(t *Target, r *Result) *checks.Diagnosis {
	m := unconfiguredHost.FindStringSubmatch(r.Out)
	if m == nil {
		return nil
	}
	proto := "https"
	if strings.HasPrefix(m[1], "http://") {
		proto = "http"
	}
	cfg := "next.config.js"
	for _, f := range []string{"next.config.ts", "next.config.mjs", "next.config.js"} {
		if checks.Exists(f) {
			cfg = f
			break
		}
	}
	d := &checks.Diagnosis{Cause: fmt.Sprintf("next/image only loads images from hosts listed in next.config, and %s isn't listed", m[2])}
	if checks.Exists(cfg) {
		d.Check("the config is %s", cfg)
	} else {
		d.Check("there's no next.config file here yet")
	}
	d.Advise(`add the host in %s: images: { remotePatterns: [{ protocol: "%s", hostname: "%s" }] }, then restart the dev server`, cfg, proto, m[2])
	return d
}

func pnpmNoMatch(t *Target, r *Result) *checks.Diagnosis {
	m := checks.Find(`No projects matched the filters in "([^"]+)"`, r.Out)
	if m == nil {
		return nil
	}
	filter := ""
	for i, a := range t.Cmd {
		switch {
		case (a == "--filter" || a == "-F") && i+1 < len(t.Cmd):
			filter = t.Cmd[i+1]
		case strings.HasPrefix(a, "--filter="):
			filter = strings.TrimPrefix(a, "--filter=")
		}
	}
	d := &checks.Diagnosis{Cause: "pnpm's --filter matches no package in this workspace"}
	if filter != "" {
		d.Cause = fmt.Sprintf("pnpm's --filter %q matches no package in this workspace", filter)
	}
	root := m[1]
	if !checks.Exists(filepath.Join(root, "pnpm-workspace.yaml")) {
		d.Check("there's no pnpm-workspace.yaml in %s, so pnpm sees no workspace packages", root)
		d.Advise("run it from the workspace's root folder, the one with pnpm-workspace.yaml")
		return d
	}
	names := workspaceNames(root)
	if len(names) == 0 {
		d.Check("pnpm-workspace.yaml lists no folder that has a package.json")
		return d
	}
	shown := names
	if len(shown) > 8 {
		shown = append(shown[:8:8], fmt.Sprintf("and %d more", len(names)-8))
	}
	d.Check("the workspace's packages are: %s", strings.Join(shown, ", "))
	d.Advise("--filter takes a package's name from its package.json (or ./folder for a path)")
	return d
}

// workspaceNames are the package names in a pnpm workspace's folders.
func workspaceNames(root string) []string {
	var names []string
	inPkgs := false
	for _, l := range checks.ReadLines(filepath.Join(root, "pnpm-workspace.yaml")) {
		if !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "-") {
			inPkgs = strings.HasPrefix(strings.TrimSpace(l), "packages:")
			continue
		}
		g := strings.Trim(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "-")), `"'`)
		if !inPkgs || g == "" || strings.HasPrefix(g, "!") {
			continue
		}
		g = strings.ReplaceAll(g, "**", "*")
		dirs, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(g)))
		for _, dir := range dirs {
			b, err := os.ReadFile(filepath.Join(dir, "package.json"))
			if err != nil {
				continue
			}
			if n := regexp.MustCompile(`"name"\s*:\s*"([^"]+)"`).FindSubmatch(b); n != nil && !checks.Contains(names, string(n[1])) {
				names = append(names, string(n[1]))
			}
		}
	}
	sort.Strings(names)
	return names
}
