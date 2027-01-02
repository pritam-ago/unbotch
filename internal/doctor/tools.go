package doctor

import (
	"fmt"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/services"
)

func tool(name string, s Status, version, path, detail, fix string) Item {
	return Item{Group: "tools", Name: name, Status: s, Version: version, Path: path, Detail: detail, Fix: fix}
}

// missing is a tool that isn't on PATH, unless it is installed in its usual folder: then the
// folder is what's wrong, and that's worth a warning.
func (m *Machine) missing(name, cmd, install string) Item {
	if found := m.installedOffPath(cmd); found != "" {
		dir := m.dir(found)
		return tool(name, Warn, "", found, "installed at "+found+", but that folder isn't on your PATH, so terminals can't find "+cmd, m.addToPath(dir))
	}
	return tool(name, Missing, "", "", "not installed"+install, "")
}

// usualHomes are where installers put each tool, for when it's there but not on PATH.
func (m *Machine) usualHomes(cmd string) []string {
	h := m.Home
	switch m.OS {
	case "windows":
		pf, local := m.Env("ProgramFiles"), m.Env("LOCALAPPDATA")
		if pf == "" {
			pf = `C:\Program Files`
		}
		return map[string][]string{
			"node":   {pf + `\nodejs\node.exe`},
			"go":     {pf + `\Go\bin\go.exe`},
			"git":    {pf + `\Git\cmd\git.exe`},
			"python": {local + `\Programs\Python\Python3*\python.exe`},
			"java":   {pf + `\Eclipse Adoptium\jdk-*\bin\java.exe`, pf + `\Java\jdk*\bin\java.exe`, pf + `\Microsoft\jdk-*\bin\java.exe`},
			"docker": {pf + `\Docker\Docker\resources\bin\docker.exe`},
		}[cmd]
	case "darwin":
		return map[string][]string{
			"node":    {"/opt/homebrew/bin/node", h + "/.nvm/versions/node/*/bin/node"},
			"go":      {"/usr/local/go/bin/go", "/opt/homebrew/bin/go"},
			"git":     {"/opt/homebrew/bin/git"},
			"python3": {"/opt/homebrew/bin/python3", "/Library/Frameworks/Python.framework/Versions/3.*/bin/python3"},
			"java":    {"/opt/homebrew/opt/openjdk/bin/java"},
			"docker":  {"/Applications/Docker.app/Contents/Resources/bin/docker", "/usr/local/bin/docker"},
		}[cmd]
	}
	return map[string][]string{
		"node":    {h + "/.nvm/versions/node/*/bin/node", h + "/.volta/bin/node", h + "/.local/share/fnm/aliases/default/bin/node"},
		"go":      {"/usr/local/go/bin/go", h + "/go/bin/go", h + "/sdk/go*/bin/go"},
		"python3": {h + "/.pyenv/shims/python3"},
		"java":    {h + "/.sdkman/candidates/java/current/bin/java"},
	}[cmd]
}

func (m *Machine) installedOffPath(cmd string) string {
	for _, p := range m.usualHomes(cmd) {
		if ms := m.Glob(p); len(ms) > 0 {
			found := ms[len(ms)-1] // the newest, for versioned folders
			if !m.onPath(m.dir(found)) {
				return found
			}
		}
	}
	return ""
}

func gitItems(m *Machine) []Item {
	p := m.Look("git")
	if p == "" {
		return []Item{m.missing("git", "git", ", and most projects are cloned with it")}
	}
	v, out, err := m.version(`git version (\d+\.\d+\.\d+)`, p, "--version")
	if err != nil {
		return []Item{tool("git", Bad, "", p, "it's on PATH but didn't run: "+firstLine(out), "reinstall git")}
	}
	return []Item{tool("git", OK, v, p, "", "")}
}

func nodeItems(m *Machine) []Item {
	p := m.Look("node")
	if p == "" {
		return []Item{m.missing("Node.js", "node", "")}
	}
	v, out, err := m.version(`v(\d+\.\d+\.\d+)`, p, "--version")
	if err != nil {
		return []Item{tool("Node.js", Bad, "", p, "node is on PATH but didn't run: "+firstLine(out), "reinstall Node.js from nodejs.org, or with nvm or fnm")}
	}
	it := tool("Node.js", OK, v, p, "", "")
	if major(v) < 18 {
		it.Status, it.Detail = Warn, "Node "+v+" is old: most packages today need 18 or newer"
		it.Fix = "install the current LTS: nvm install --lts (or fnm, or nodejs.org)"
	}
	items := []Item{it}
	np := m.Look("npm")
	if np == "" {
		return append(items, tool("npm", Bad, "", "", "Node.js is here but npm isn't, so nothing can be installed", "reinstall Node.js: npm comes with it"))
	}
	nv, out, err := m.version(`(?m)^(\d+\.\d+\.\d+)\s*$`, np, "--version")
	if err != nil {
		return append(items, tool("npm", Bad, "", np, "npm is on PATH but didn't run: "+firstLine(out), "reinstall Node.js: npm comes with it"))
	}
	return append(items, tool("npm", OK, nv, np, "", ""))
}

// pythonItems: the Python a command would get, pip and venv for it, and other Pythons that shadow it.
func pythonItems(m *Machine) []Item {
	names := []string{"python3", "python"}
	if m.OS == "windows" {
		names = []string{"python", "py", "python3"}
	}
	var main, mainCmd, mainV string
	var notes []Item
	for _, n := range names {
		p := m.Look(n)
		if p == "" {
			continue
		}
		v, out, err := m.version(`Python (\d+\.\d+(?:\.\d+)?)`, p, "--version")
		if err != nil {
			if m.OS == "windows" && strings.Contains(strings.ToLower(p), `\windowsapps\`) {
				fix := "install Python from python.org and tick \"Add python.exe to PATH\", or turn the shortcut off in Settings, Apps, Advanced app settings, App execution aliases"
				if m.Look("py") != "" {
					fix = "use py instead of python (py is Python's own launcher), or " + fix
				}
				notes = append(notes, tool("Python", Bad, "", p, n+" is Windows' Microsoft Store shortcut, not Python: it prints \""+firstLine(out)+"\"", fix))
				continue
			}
			notes = append(notes, tool("Python", Bad, "", p, n+" is on PATH but didn't run: "+firstLine(out), "reinstall Python"))
			continue
		}
		if main == "" {
			main, mainCmd, mainV = p, n, v
		} else if n == "python" && major(v) != major(mainV) {
			notes = append(notes, tool("Python", Warn, v, p, fmt.Sprintf("python is Python %s but python3 is %s: commands that say python get the old one", v, mainV), "type python3, or make python point at Python 3"))
		}
	}
	if main == "" {
		if len(notes) > 0 {
			return notes
		}
		if m.OS == "darwin" {
			return []Item{m.missing("Python", "python3", ": brew install python, or the installer from python.org")}
		}
		return []Item{m.missing("Python", "python3", "")}
	}
	items := []Item{tool("Python", OK, mainV, main, "", "")}
	if m.OS == "windows" && mainCmd == "py" {
		items[0].Detail = "only through py: python isn't on PATH, so tutorials that say python won't work as written"
	}
	if m.OS != "windows" && m.Look("python") == "" {
		items[0].Status = Warn
		items[0].Detail = "there's python3 but no python, so commands that say python fail with \"command not found\""
		items[0].Fix = "type python3 instead"
		if m.Look("apt") != "" {
			items[0].Fix += ", or: sudo apt install python-is-python3"
		}
	}
	items = append(items, notes...)
	apt := m.Look("apt") != ""
	minor := minorOf(mainV)
	if out, err := m.Run(main, "-m", "pip", "--version"); err != nil || !strings.HasPrefix(strings.TrimSpace(out), "pip ") {
		fix := mainCmd + " -m ensurepip --upgrade"
		if apt {
			fix = "sudo apt install python3-pip"
		}
		items = append(items, tool("pip", Bad, "", "", "Python "+mainV+" has no pip, so pip install fails: "+lastLine(out), fix))
	} else {
		items = append(items, tool("pip", OK, checkFind(`^pip (\S+)`, strings.TrimSpace(out)), "", "", ""))
	}
	if out, err := m.Run(main, "-c", "import venv, ensurepip"); err != nil {
		fix := "reinstall Python from python.org"
		if apt {
			fix = "sudo apt install python" + minor + "-venv"
		}
		items = append(items, tool("venv", Bad, "", "", "python -m venv won't work: "+lastLine(out), fix))
	} else {
		items = append(items, tool("venv", OK, "", "", "", ""))
	}
	return append(items, m.shadowedPythons(main, mainCmd, mainV)...)
}

// shadowedPythons finds other python3s further down PATH: the first one wins, which surprises
// people who just installed a newer one.
func (m *Machine) shadowedPythons(main, cmd, mainV string) []Item {
	name := m.exe("python3")
	if m.OS == "windows" {
		name = "python.exe"
	}
	var others []string
	seen := map[string]bool{strings.ToLower(m.dir(main)): true}
	for _, d := range m.pathDirs() {
		if seen[strings.ToLower(d)] || strings.Contains(strings.ToLower(d), `\windowsapps`) {
			continue
		}
		seen[strings.ToLower(d)] = true
		p := m.join(d, name)
		if len(m.Glob(p)) == 0 {
			continue
		}
		if v, _, err := m.version(`Python (\d+\.\d+(?:\.\d+)?)`, p, "--version"); err == nil && minorOf(v) != minorOf(mainV) {
			others = append(others, v+" at "+p)
		}
		if len(others) == 3 {
			break
		}
	}
	if len(others) == 0 {
		return nil
	}
	return []Item{tool("Python", Warn, "", "", fmt.Sprintf("two Pythons: %s comes first on PATH, and there's also %s. pip and python may not be the same one", mainV+" at "+main, strings.Join(others, ", ")),
		"use "+cmd+" -m pip, never bare pip, so packages go to the Python that runs your code; or a venv per project")}
}

// minorOf is "3.12" for "3.12.4".
func minorOf(v string) string {
	f := strings.SplitN(v, ".", 3)
	if len(f) > 2 {
		f = f[:2]
	}
	return strings.Join(f, ".")
}

func lastLine(s string) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(ls[len(ls)-1])
}

func checkFind(re, s string) string {
	if v := checks.Find(re, s); v != nil {
		return v[1]
	}
	return ""
}

// Java prints its version as "openjdk version "21.0.5"" or "java version "1.8.0_392"", maybe
// after a "Picked up JAVA_TOOL_OPTIONS" line.
const javaVersionRe = `(?m)^(?:java|openjdk)(?: version)? "?([0-9][0-9._]*)`

func javaMajor(v string) int {
	f := strings.Split(v, ".")
	if f[0] == "1" && len(f) > 1 {
		return checks.Atoi(f[1])
	}
	return checks.Atoi(f[0])
}

func javaItems(m *Machine) []Item {
	p := m.Look("java")
	if p == "" {
		return []Item{m.missing("Java", "java", "")}
	}
	v, out, err := m.version(javaVersionRe, p, "-version")
	if err != nil {
		if m.OS == "darwin" && strings.Contains(out, "Unable to locate a Java Runtime") {
			return []Item{tool("Java", Missing, "", "", "not installed (macOS keeps a java placeholder that only says so)", "")}
		}
		return []Item{tool("Java", Bad, "", p, "java is on PATH but didn't run: "+firstLine(out), "reinstall a JDK, like Temurin from adoptium.net")}
	}
	jm := javaMajor(v)
	items := []Item{tool("Java", OK, v, p, "", "")}
	jc := m.Look("javac")
	if jc == "" {
		items[0].Status = Warn
		items[0].Detail = "this is a JRE, without javac: Java programs run, but nothing compiles (Maven, Gradle and javac all need a JDK)"
		items[0].Fix = "install a JDK " + fmt.Sprint(jm) + ", like Temurin from adoptium.net"
	} else if cv, out, err := m.version(`javac ([0-9][0-9._]*)`, jc, "-version"); err != nil {
		items = append(items, tool("javac", Bad, "", jc, "javac is on PATH but didn't run: "+firstLine(out), "reinstall the JDK"))
	} else if cm := javaMajor(cv); cm != jm {
		fix := "put one JDK's bin folder first on PATH, so java and javac come from the same install"
		detail := fmt.Sprintf("java is %d but javac is %d: they come from two installs", jm, cm)
		if cm > jm {
			detail += fmt.Sprintf(", and what javac %d compiles, java %d refuses to run (UnsupportedClassVersionError)", cm, jm)
		}
		items = append(items, tool("javac", Bad, cv, jc, detail, fix))
	} else {
		items = append(items, tool("javac", OK, cv, jc, "", ""))
	}
	if home := m.Env("JAVA_HOME"); home != "" {
		hj := m.join(home, "bin", m.exe("java"))
		if len(m.Glob(hj)) == 0 {
			items = append(items, tool("JAVA_HOME", Bad, "", home, "JAVA_HOME points to "+home+", which has no bin/java: Maven and Gradle read JAVA_HOME and will fail", "set JAVA_HOME to the JDK folder (the one with bin in it), or remove it"))
		} else if hv, _, err := m.version(javaVersionRe, hj, "-version"); err == nil && javaMajor(hv) != jm {
			items = append(items, tool("JAVA_HOME", Warn, hv, home, fmt.Sprintf("JAVA_HOME is Java %d but java on PATH is %d: Maven and Gradle build with %d, and java runs with %d", javaMajor(hv), jm, javaMajor(hv), jm), "point JAVA_HOME and PATH at the same JDK"))
		}
	}
	return items
}

func goItems(m *Machine) []Item {
	p := m.Look("go")
	if p == "" {
		return []Item{m.missing("Go", "go", "")}
	}
	v, out, err := m.version(`go version go(\d+\.\d+(?:\.\d+)?)`, p, "version")
	if err != nil {
		return []Item{tool("Go", Bad, "", p, "go is on PATH but didn't run: "+firstLine(out), "reinstall Go from go.dev/dl")}
	}
	return []Item{tool("Go", OK, v, p, "", "")}
}

func dockerItems(m *Machine) []Item {
	p := m.Look("docker")
	if p == "" {
		return []Item{m.missing("Docker", "docker", ", needed only for projects with docker-compose or databases in containers")}
	}
	v := checkFind(`Docker version (\d+\.\d+\.\d+)`, func() string { out, _ := m.Run(p, "--version"); return out }())
	switch why := m.DockerDown(); {
	case why == "":
		return []Item{tool("Docker", OK, v, p, "running", "")}
	case why == services.DockerNotRunning:
		fix := "start Docker Desktop and wait until it says it's running"
		if m.OS == "linux" {
			fix = "sudo systemctl start docker (or open Docker Desktop)"
		}
		return []Item{tool("Docker", Warn, v, p, "installed, but not running", fix)}
	case strings.Contains(why, "permission denied"):
		return []Item{tool("Docker", Bad, v, p, "installed, but this user isn't allowed to use it (permission denied on its socket)", "sudo usermod -aG docker $USER, then log out and in again")}
	case strings.Contains(why, "Docker Desktop isn't running"):
		return []Item{tool("Docker", Warn, v, p, "installed, but Docker Desktop isn't running", "start Docker Desktop and wait until it says it's running")}
	default:
		return []Item{tool("Docker", Warn, v, p, why, "")}
	}
}
