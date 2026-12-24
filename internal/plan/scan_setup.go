package plan

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// installIn says how a Node package manager installs in another folder.
func installIn(install, folder string) string {
	switch {
	case strings.HasPrefix(install, "yarn"):
		return "--cwd " + folder
	case strings.HasPrefix(install, "pnpm"):
		return "--dir " + folder
	}
	return "--prefix " + folder
}

var startsAll = regexp.MustCompile(`concurrently|npm-run-all|\brun-p\b|\bturbo\b|nx run-many|lerna run|--workspaces|\s-ws\b|pnpm (?:-r|--recursive)|yarn workspaces|--prefix|--filter`)

// Setup words in a README's commands: migrations, seed data, test data.
var setupWord = regexp.MustCompile(`(?i)\b(?:migrate|migrations?|seed|forge|testdata|initdb|init-db|load_initial_data|loaddata|data:import|db:setup|db upgrade|db init)\b`)

var (
	// A command: a program name and arguments, not a folder tree or prose.
	commandLike = regexp.MustCompile(`^[\w./-]+(?:\s+[^\s│├└─]+)*$`)
	// Never offered as setup: containers, and commands that undo, wipe or create migrations.
	notSetup = regexp.MustCompile(`(?i)docker|compose|kubectl|makemigrations|\b(?:down|reset|drop|rollback|destroy|fresh|new|remove|delete|undo)\b`)
)

// placeholder marks a command shown as an example, not a step: [email], {name}, YOUR_KEY, ...,
// a // comment, or the words example or e.g.
var placeholder = regexp.MustCompile(`(?i)\[[^\]]*\]|\{[^}]*\}|\byour[_-]|\.\.\.|//|\bexample\b|\be\.g\.`)

// runScript is npm, yarn or pnpm running one of the package's scripts.
var runScript = regexp.MustCompile(`^(?:npm run(?:-script)?|yarn(?: run)?|pnpm(?: run)?)\s+([\w:.-]+)`)

// scriptExists says whether cmd can run in the part's folder: a package script it names must be
// in that folder's package.json. Other commands aren't checked.
func scriptExists(root, folder, cmd string) bool {
	m := runScript.FindStringSubmatch(cmd)
	if m == nil {
		return true
	}
	pkg := ReadJSONPkg(filepath.Join(root, folder, "package.json"))
	return pkg != nil && pkg.Scripts[m[1]] != ""
}

// readmeSetup adds the setup commands a part's README shows, as commands in code blocks.
// Some only the README knows, like flask forge.
func readmeSetup(root string, pl *Plan) {
	for _, p := range pl.Parts {
		for _, name := range []string{"README.md", "readme.md", "README.rst", "README"} {
			text := readIn(root, p.Folder, name)
			if text == "" {
				continue
			}
			inCode := false
			for _, l := range strings.Split(text, "\n") {
				t := strings.TrimSpace(l)
				if strings.HasPrefix(t, "```") {
					inCode = !inCode
					continue
				}
				cmd := strings.TrimSpace(strings.TrimPrefix(t, "$"))
				if !(inCode || strings.HasPrefix(t, "$ ")) || !setupWord.MatchString(cmd) || !commandLike.MatchString(cmd) ||
					strings.ContainsAny(cmd, "#<>") || notSetup.MatchString(cmd) || placeholder.MatchString(cmd) ||
					!scriptExists(root, p.Folder, cmd) || checks.Contains(p.Setup, cmd) {
					continue
				}
				p.Setup = append(p.Setup, cmd)
				if from := filepath.ToSlash(filepath.Join(p.Folder, name)); !strings.Contains(p.Why["setup"], from) {
					p.guess("setup", strings.TrimPrefix(p.Why["setup"]+"; ", "; ")+from)
				}
			}
			break
		}
	}
}

// rootStartsAll: when the root's run script starts the other Node parts itself (concurrently,
// turbo, workspaces), that script is the way to run the project, and the parts aren't listed twice.
func rootStartsAll(root string, pl *Plan) {
	pkg := ReadJSONPkg(filepath.Join(root, "package.json"))
	var top *Part
	for _, p := range pl.Parts {
		if p.Folder == "." && p.script != "" {
			top = p
		}
	}
	if pkg == nil || top == nil || !startsAll.MatchString(pkg.Scripts[top.script]) {
		return
	}
	var keep []*Part
	var folded []string
	for _, p := range pl.Parts {
		if p == top || p.script == "" { // only Node parts are started by a Node script
			keep = append(keep, p)
			continue
		}
		folded = append(folded, p.Folder)
		for _, n := range append([]int{p.Port}, p.MorePorts...) { // the root script starts it, so its ports are the root's too
			if n > 0 && n != top.Port && !checks.ContainsInt(top.MorePorts, n) {
				top.MorePorts = append(top.MorePorts, n)
				top.guess("port", top.Why["port"]+fmt.Sprintf("; %d from %s (%s)", n, p.Folder, p.Why["port"]))
			}
		}
		if len(pkg.Workspaces) == 0 && p.Install != "" { // without workspaces, each folder installs on its own
			top.Install += " && " + strings.Replace(p.Install, " install", " install "+installIn(p.Install, p.Folder), 1)
			top.guess("install", top.Why["install"]+", and "+p.Folder+" has its own package.json")
		}
		for _, n := range p.Needs {
			top.needFrom(n, p.Folder+" needs it")
		}
	}
	if len(folded) > 0 {
		pl.Parts = keep
		pl.Text = fmt.Sprintf("The root script (%s) starts the parts in %s, so they aren't listed on their own.", top.Run, strings.Join(folded, ", "))
	}
}
