package rules

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// GetTool is how to get a program: the commands that install it, and a note about them. No
// commands: Note says what stands in the way.
type GetTool struct {
	Steps [][]string
	Note  string
}

// String is the commands and the note, as advice.
func (g GetTool) String() string {
	var cmds []string
	for _, s := range g.Steps {
		cmds = append(cmds, strings.Join(s, " "))
	}
	s := strings.Join(cmds, ", then ")
	if s != "" && g.Note != "" {
		return s + " (" + g.Note + ")"
	}
	return s + g.Note
}

// Ready says whether the commands can run here.
func (g GetTool) Ready() bool { return len(g.Steps) > 0 && checks.Has(g.Steps[0][0]) }

// Run installs it.
func (g GetTool) Run(tool string) error {
	for _, s := range g.Steps {
		if err := checks.Loud(s[0], s[1:]...); err != nil {
			if runtime.GOOS != "windows" && s[0] == "npm" {
				return fmt.Errorf("%v. If npm says EACCES, its folder for everyone belongs to another user: npm config set prefix ~/.npm-global puts it in yours, and ~/.npm-global/bin then goes on your PATH", err)
			}
			return err
		}
	}
	if !checks.Has(tool) {
		return fmt.Errorf("%s was installed, but isn't on this terminal's PATH: open a new terminal and run this again", tool)
	}
	return nil
}

// NodeAtLeast says whether version v ("22.11.0", "v16.20.2") is at least major.minor.
func NodeAtLeast(v string, major, minor int) bool {
	f := strings.Split(strings.TrimPrefix(v, "v"), ".")
	ma, _ := strconv.Atoi(f[0])
	mi := 0
	if len(f) > 1 {
		mi, _ = strconv.Atoi(f[1])
	}
	return ma > major || ma == major && mi >= minor
}

// pnpmNode is the oldest Node each pnpm major runs on.
var pnpmNode = map[int][2]int{12: {18, 0}, 11: {22, 13}, 10: {18, 12}, 9: {18, 12}, 8: {16, 14}, 7: {14, 6}, 6: {12, 17}}

// ManagerInstall is how to install tool (pnpm, yarn or bun) so it works on Node node (the
// version here, "" if unknown). want is the version the project asks for, or "".
func ManagerInstall(tool, node, want string) GetTool {
	global := func(pkg, note string) GetTool {
		return GetTool{Steps: [][]string{{"npm", "install", "-g", pkg}}, Note: note}
	}
	const asked = "the version packageManager in package.json asks for"
	here := strings.TrimPrefix(node, "v")
	switch tool {
	case "bun":
		if want != "" {
			return global("bun@"+want, asked)
		}
		return global("bun", "")
	case "pnpm":
		if want != "" {
			major, _ := strconv.Atoi(strings.SplitN(want, ".", 2)[0])
			if need, ok := pnpmNode[major]; ok && node != "" && !NodeAtLeast(node, need[0], need[1]) {
				return GetTool{Note: fmt.Sprintf("pnpm %s needs Node %d.%d or newer, and this is Node %s (package.json's packageManager asks for that pnpm): use a newer Node for this project (nvm, fnm or volta), then npm install -g pnpm@%s",
					want, need[0], need[1], here, want)}
			}
			return global("pnpm@"+want, asked)
		}
		switch {
		case node == "" || NodeAtLeast(node, 18, 12):
			return global("pnpm", "")
		case NodeAtLeast(node, 16, 14):
			return global("pnpm@8", "the last pnpm for Node "+here)
		case NodeAtLeast(node, 14, 6):
			return global("pnpm@7", "the last pnpm for Node "+here)
		}
		return global("pnpm@6", "the last pnpm for Node "+here)
	case "yarn":
		if want == "" || strings.HasPrefix(want, "1.") {
			return global("yarn", "")
		}
		if node != "" && !NodeAtLeast(node, 16, 10) {
			return GetTool{Note: fmt.Sprintf("yarn %s (packageManager in package.json) comes through corepack, which needs Node 16.10 or newer, and this is Node %s", want, here)}
		}
		enable := []string{"corepack", "enable"}
		if !checks.Has("corepack") { // Node 25 and newer come without it
			return GetTool{Steps: [][]string{{"npm", "install", "-g", "corepack"}, enable}, Note: "it then runs yarn " + want + ", as packageManager in package.json asks"}
		}
		return GetTool{Steps: [][]string{enable}, Note: "it comes with Node; it then runs yarn " + want + ", as packageManager in package.json asks"}
	}
	return GetTool{}
}

// getManager is how to get the package manager tool for the project here.
func getManager(tool string) GetTool {
	want := ""
	if name, v := checks.ProjectManager("."); name == tool {
		want = v
	}
	return ManagerInstall(tool, nodeVersionNow(), want)
}

// offerManager adds installing the package manager tool to d, or how to when it can't be done
// from here.
func offerManager(d *checks.Diagnosis, tool string) {
	g := getManager(tool)
	if !g.Ready() {
		if len(g.Steps) == 0 {
			d.Advise("%s", g.Note)
		} else {
			d.Advise("to install it: %s", g)
		}
		return
	}
	d.Fixes = append(d.Fixes, checks.Fix{Desc: "install " + tool + ": " + g.String(), Does: "installs " + tool + " for every project on this computer",
		Apply: func() error { return g.Run(tool) }})
}

// managers are the package managers a project may be made for, npm aside.
var managers = []string{"pnpm", "yarn", "bun"}

// installPackages is the fix that installs the project's packages with its own package
// manager, getting that first when it's missing: npm can't read another one's workspaces.
func installPackages(what string) checks.Fix {
	pm, want := checks.ProjectManager(".")
	if pm == "yarn" && !checks.Has("yarn") && (want == "" || strings.HasPrefix(want, "1.")) {
		pm = "npm" // it reads what yarn 1 reads
	}
	desc, g := what+" ("+pm+" install)", GetTool{}
	if pm != "npm" && !checks.Has(pm) {
		if g = getManager(pm); g.Ready() {
			desc = "install " + pm + " (" + strings.TrimSuffix(strings.SplitN(g.String(), " (", 2)[0], " ") + "), then " + what + " (" + pm + " install)"
		}
	}
	return checks.Fix{Desc: desc, Does: checks.Installs, Apply: func() error {
		if len(g.Steps) > 0 {
			if err := g.Run(pm); err != nil {
				return err
			}
		}
		return checks.Loud(pm, "install")
	}}
}

var (
	yarnVersion = checks.Rx(`"packageManager": "yarn@([\w.-]+)[^"]*"\. However the current global version of Yarn is ([\w.-]+?)\.?\s`)
	npmProtocol = checks.Rx(`Unsupported URL Type "(workspace|catalog):"`)
	mustUse     = checks.Rx(`(?i)must (?:be installed with|use) (pnpm|yarn|bun)\b`)
	useManager  = checks.Rx(`Use "(pnpm|yarn|bun|npm) install" for installation in this project`)
)

// wrongManager explains a project installed with another package manager than the one it's
// made for.
func wrongManager(t *Target, r *Result) *checks.Diagnosis {
	used := ""
	if len(t.Cmd) > 0 {
		used = checks.ToolName(t.Cmd[0])
	} else if checks.Find(`(?m)^npm (?:error|ERR!)`, r.Out) != nil { // explaining pasted output
		used = "npm"
	}
	if m := yarnVersion.FindStringSubmatch(r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("the project wants yarn %s, and the yarn here is %s", m[1], m[2])}
		d.Check("packageManager in package.json says yarn@%s", m[1])
		if used == "yarn" && checks.Has("corepack") {
			args := t.Cmd[1:]
			d.Fixes = []checks.Fix{{Desc: "run it with yarn " + m[1] + ", through corepack, which comes with Node", Does: "downloads yarn " + m[1], Keep: "corepack enable",
				Apply: func() error { t.Cmd = append([]string{"corepack", "yarn"}, args...); return nil }}}
			return d
		}
		d.Advise("get that yarn: %s", ManagerInstall("yarn", nodeVersionNow(), m[1]))
		return d
	}
	pm, _ := checks.ProjectManager(".")
	said := ""
	if m := npmProtocol.FindStringSubmatch(r.Out); m != nil {
		said = "it uses " + m[1] + ":, which npm can't read"
	} else if m := useManager.FindStringSubmatch(r.Out); m != nil {
		pm, said = m[1], "its preinstall script only allows "+m[1]
	} else if m := mustUse.FindStringSubmatch(r.Out); m != nil {
		pm, said = m[1], "its own install script says so"
	} else if strings.Contains(r.Out, "(reading 'edgesOut')") && checks.Contains(managers, pm) {
		said = "npm stops with this error on packages another tool laid out"
	}
	if pm == "npm" && npmProtocol.MatchString(r.Out) {
		d := &checks.Diagnosis{Cause: "npm can't install this project: it's made for pnpm, yarn or bun"}
		d.Check("%s", said)
		d.Advise("look in the README for the one it uses, or run it from the workspace's root folder")
		return d
	}
	if said == "" || used == pm || !checks.Contains([]string{"npm", "pnpm", "yarn", "bun"}, used) {
		return nil
	}
	d := &checks.Diagnosis{Cause: fmt.Sprintf("%s can't install this project: it's made for %s", used, pm)}
	d.Check("%s", said)
	if len(t.Cmd) == 0 {
		d.Advise("install it with: %s install", pm)
		return d
	}
	if !checks.Has(pm) {
		offerManager(d, pm)
		for i := range d.Fixes { // then the same install, with the right one
			get, args := d.Fixes[i].Apply, t.Cmd[1:]
			d.Fixes[i].Apply = func() error {
				if err := get(); err != nil {
					return err
				}
				t.Cmd = append([]string{pm}, args...)
				return nil
			}
		}
		return d
	}
	args := t.Cmd[1:]
	d.Fixes = []checks.Fix{{Desc: "install it with " + pm, Does: checks.Installs, Keep: "use " + pm + " in this project",
		Apply: func() error { t.Cmd = append([]string{pm}, args...); return nil }}}
	return d
}

// pyTools are the programs a Python project's packages bring, and the package of each.
var pyTools = map[string]string{"pytest": "pytest", "uvicorn": "uvicorn", "flask": "flask", "gunicorn": "gunicorn", "hypercorn": "hypercorn", "daphne": "daphne",
	"streamlit": "streamlit", "celery": "celery", "alembic": "alembic", "django-admin": "django", "tox": "tox", "nox": "nox", "ruff": "ruff", "black": "black", "mypy": "mypy", "jupyter": "jupyter"}

// missingPyTool adds to d how to get a program that comes with a Python project's packages.
func missingPyTool(t *Target, d *checks.Diagnosis, name string) bool {
	pkg := pyTools[name]
	if pkg == "" || !checks.Has(checks.Python()) && checks.VenvPython() == "" {
		return false
	}
	if v := checks.VenvPython(); v != "" {
		for _, f := range []string{name, name + ".exe"} {
			if p := filepath.Join(filepath.Dir(v), f); checks.Exists(p) {
				d.Cause = name + " isn't on your PATH, but the project's own environment has it"
				d.Check("it's at %s", checks.RelPath(p))
				d.Fixes = []checks.Fix{{Desc: "run it with the project's environment", Safe: true, Keep: "activate the environment first, or type " + checks.RelPath(p),
					Apply: func() error { t.Cmd[0] = p; return nil }}}
				return true
			}
		}
	}
	d.Check("it's a Python package: %s", pkg)
	d.Fixes = []checks.Fix{{Desc: "pip install " + pkg + " into the project's virtual environment", Does: checks.Installs,
		Apply: func() error { return t.pipInstall(pkg) }}}
	return true
}

// PyManagerInstall is how to install uv, Poetry or Pipenv with what's here: pipx, or uv itself.
func PyManagerInstall(tool string) GetTool {
	if !checks.Contains([]string{"uv", "poetry", "pipenv"}, tool) {
		return GetTool{}
	}
	if !checks.Has("pipx") && checks.Has("uv") {
		return GetTool{Steps: [][]string{{"uv", "tool", "install", tool}}}
	}
	return GetTool{Steps: [][]string{{"pipx", "install", tool}}}
}
