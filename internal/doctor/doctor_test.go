package doctor

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/services"
)

// fake is a machine made of recorded output. The texts are what the real tools print.
type fake struct {
	os    string
	tools map[string]string // command -> its full path
	runs  map[string]string // "path arg arg" -> output; a leading "!" means it failed
	files []string          // files and folders that exist
	env   map[string]string
	home  string
	busy  map[int][]string // port -> the facts ExplainPort gives
	down  string
}

func (f *fake) machine() *Machine {
	return &Machine{
		OS: f.os,
		Look: func(n string) string {
			return f.tools[n]
		},
		Run: func(name string, args ...string) (string, error) {
			out, ok := f.runs[strings.Join(append([]string{name}, args...), " ")]
			if !ok {
				return "", errors.New("exec: not found")
			}
			if strings.HasPrefix(out, "!") {
				return out[1:], errors.New("exit status 1")
			}
			return out, nil
		},
		Env: func(k string) string { return f.env[k] },
		Glob: func(p string) []string {
			slash := func(s string) string { return strings.ReplaceAll(s, `\`, "/") }
			var ms []string
			for _, x := range f.files {
				if ok, _ := path.Match(slash(p), slash(x)); ok {
					ms = append(ms, x)
				}
			}
			return ms
		},
		Home:       f.home,
		DockerDown: func() string { return f.down },
		Port: func(p int) (bool, string, []string) {
			if facts, ok := f.busy[p]; ok {
				return false, "port is already in use", facts
			}
			return true, "", nil
		},
	}
}

// linuxBox is an Ubuntu laptop where everything works.
func linuxBox() *fake {
	return &fake{
		os:   "linux",
		home: "/home/asha",
		env:  map[string]string{"PATH": "/home/asha/.local/bin:/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin"},
		tools: map[string]string{"git": "/usr/bin/git", "node": "/usr/bin/node", "npm": "/usr/bin/npm", "python3": "/usr/bin/python3",
			"python": "/usr/bin/python", "java": "/usr/bin/java", "javac": "/usr/bin/javac", "go": "/usr/local/go/bin/go", "docker": "/usr/bin/docker", "apt": "/usr/bin/apt"},
		runs: map[string]string{
			"/usr/bin/git --version":                     "git version 2.43.0\n",
			"/usr/bin/node --version":                    "v22.11.0\n",
			"/usr/bin/npm --version":                     "10.9.0\n",
			"/usr/bin/python3 --version":                 "Python 3.12.3\n",
			"/usr/bin/python --version":                  "Python 3.12.3\n",
			"/usr/bin/python3 -m pip --version":          "pip 24.0 from /usr/lib/python3/dist-packages/pip (python 3.12)\n",
			"/usr/bin/python3 -c import venv, ensurepip": "",
			"/usr/bin/java -version":                     "openjdk version \"21.0.5\" 2024-10-15\nOpenJDK Runtime Environment (build 21.0.5+11-Ubuntu-1ubuntu124.04)\nOpenJDK 64-Bit Server VM (build 21.0.5+11-Ubuntu-1ubuntu124.04, mixed mode, sharing)\n",
			"/usr/bin/javac -version":                    "javac 21.0.5\n",
			"/usr/local/go/bin/go version":               "go version go1.23.4 linux/amd64\n",
			"/usr/local/go/bin/go env GOPATH":            "/home/asha/go\n",
			"/usr/bin/npm prefix -g":                     "/usr\n",
			"/usr/bin/docker --version":                  "Docker version 27.3.1, build ce12230\n",
		},
		files: []string{"/usr/bin/python3", "/usr/bin/git"},
	}
}

func find(t *testing.T, r Report, name string, s Status) Item {
	t.Helper()
	for _, it := range r.Items {
		if it.Name == name && it.Status == s {
			return it
		}
	}
	t.Fatalf("no %s item for %s in:\n%s", s, name, text(r))
	return Item{}
}

func text(r Report) string {
	var b bytes.Buffer
	Print(&b, r, false)
	return b.String()
}

func TestAllGood(t *testing.T) {
	r := Check(linuxBox().machine())
	if r.Problems != 0 || r.Warnings != 0 {
		t.Fatalf("a working machine has problems:\n%s", text(r))
	}
	for _, n := range []string{"git", "Node.js", "npm", "Python", "pip", "venv", "Java", "javac", "Go", "Docker"} {
		find(t, r, n, OK)
	}
	if v := find(t, r, "Java", OK).Version; v != "21.0.5" {
		t.Errorf("Java version %q", v)
	}
	out := text(r)
	for _, want := range []string{"free      3000 5173 5432 8000 8080", "All good."} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestDebianWithoutPipAndVenv(t *testing.T) {
	f := linuxBox()
	f.runs["/usr/bin/python3 -m pip --version"] = "!/usr/bin/python3: No module named pip\n"
	f.runs["/usr/bin/python3 -c import venv, ensurepip"] = "!Traceback (most recent call last):\n  File \"<string>\", line 1, in <module>\nModuleNotFoundError: No module named 'ensurepip'\n"
	r := Check(f.machine())
	if pip := find(t, r, "pip", Bad); pip.Fix != "sudo apt install python3-pip" {
		t.Errorf("pip fix %q", pip.Fix)
	}
	if v := find(t, r, "venv", Bad); v.Fix != "sudo apt install python3.12-venv" || !strings.Contains(v.Detail, "No module named 'ensurepip'") {
		t.Errorf("venv item %+v", v)
	}
	if r.Problems != 2 {
		t.Errorf("want 2 problems, got %d", r.Problems)
	}
}

func TestNoPythonCommand(t *testing.T) {
	f := linuxBox()
	delete(f.tools, "python")
	py := find(t, Check(f.machine()), "Python", Warn)
	if !strings.Contains(py.Detail, "no python") || !strings.Contains(py.Fix, "python-is-python3") {
		t.Errorf("python3 only: %+v", py)
	}
}

func TestPythonIsTwo(t *testing.T) {
	f := linuxBox()
	f.runs["/usr/bin/python --version"] = "Python 2.7.18\n"
	py := find(t, Check(f.machine()), "Python", Warn)
	if !strings.Contains(py.Detail, "python is Python 2.7.18 but python3 is 3.12.3") {
		t.Errorf("python 2: %+v", py)
	}
}

func TestTwoPythonsOnPath(t *testing.T) {
	f := linuxBox()
	f.tools["python3"] = "/usr/local/bin/python3"
	f.files = append(f.files, "/usr/local/bin/python3")
	f.runs["/usr/local/bin/python3 --version"] = "Python 3.13.1\n"
	f.runs["/usr/local/bin/python3 -m pip --version"] = "pip 24.3.1 from /usr/local/lib/python3.13/site-packages/pip (python 3.13)\n"
	f.runs["/usr/local/bin/python3 -c import venv, ensurepip"] = ""
	f.runs["/usr/bin/python --version"] = "Python 3.13.1\n"
	it := find(t, Check(f.machine()), "Python", Warn)
	if !strings.Contains(it.Detail, "3.13.1 at /usr/local/bin/python3 comes first") || !strings.Contains(it.Detail, "3.12.3 at /usr/bin/python3") {
		t.Errorf("two pythons: %+v", it)
	}
	if !strings.HasPrefix(it.Fix, "use python3 -m pip") {
		t.Errorf("the fix should name the command that runs the first Python: %s", it.Fix)
	}

}

func TestWindowsStorePython(t *testing.T) {
	store := `C:\Users\asha\AppData\Local\Microsoft\WindowsApps\python.exe`
	f := &fake{os: "windows", home: `C:\Users\asha`,
		env:   map[string]string{"PATH": `C:\Windows\system32;C:\Users\asha\AppData\Local\Microsoft\WindowsApps`, "ProgramFiles": `C:\Program Files`, "LOCALAPPDATA": `C:\Users\asha\AppData\Local`},
		tools: map[string]string{"python": store, "py": `C:\Windows\py.exe`},
		runs: map[string]string{
			store + " --version":                          "!Python was not found; run without arguments to install from the Microsoft Store, or disable this shortcut from Settings > Manage App Execution Aliases.\r\n",
			`C:\Windows\py.exe --version`:                 "Python 3.12.8\r\n",
			`C:\Windows\py.exe -m pip --version`:          "pip 24.3.1 from C:\\Users\\asha\\AppData\\Local\\Programs\\Python\\Python312\\Lib\\site-packages\\pip (python 3.12)\r\n",
			`C:\Windows\py.exe -c import venv, ensurepip`: "",
		},
	}
	r := Check(f.machine())
	bad := find(t, r, "Python", Bad)
	if !strings.Contains(bad.Detail, "Microsoft Store shortcut") || !strings.HasPrefix(bad.Fix, "use py instead of python") {
		t.Errorf("store python: %+v", bad)
	}
	if ok := find(t, r, "Python", OK); !strings.Contains(ok.Detail, "only through py") {
		t.Errorf("py: %+v", ok)
	}
}

func TestNodeInstalledButNotOnPath(t *testing.T) {
	f := &fake{os: "windows", home: `C:\Users\asha`,
		env:   map[string]string{"PATH": `C:\Windows\system32`, "ProgramFiles": `C:\Program Files`},
		files: []string{`C:\Program Files\nodejs\node.exe`},
		tools: map[string]string{}, runs: map[string]string{}}
	it := find(t, Check(f.machine()), "Node.js", Warn)
	if !strings.Contains(it.Detail, `installed at C:\Program Files\nodejs\node.exe, but that folder isn't on your PATH`) || !strings.Contains(it.Fix, `add C:\Program Files\nodejs to your user Path`) {
		t.Errorf("node off PATH: %+v", it)
	}
}

func TestJavaAndJavacFromTwoInstalls(t *testing.T) {
	f := linuxBox()
	f.runs["/usr/bin/java -version"] = "Picked up JAVA_TOOL_OPTIONS: -Dfile.encoding=UTF8\nopenjdk version \"17.0.13\" 2024-10-15\nOpenJDK Runtime Environment Temurin-17.0.13+11 (build 17.0.13+11)\n"
	it := find(t, Check(f.machine()), "javac", Bad)
	if !strings.Contains(it.Detail, "java is 17 but javac is 21") || !strings.Contains(it.Detail, "UnsupportedClassVersionError") {
		t.Errorf("mismatch: %+v", it)
	}
}

func TestJava8Version(t *testing.T) {
	f := linuxBox()
	f.runs["/usr/bin/java -version"] = "java version \"1.8.0_392\"\nJava(TM) SE Runtime Environment (build 1.8.0_392-b08)\n"
	f.runs["/usr/bin/javac -version"] = "javac 1.8.0_392\n"
	if r := Check(f.machine()); r.Problems != 0 {
		t.Errorf("Java 8's 1.8 numbering read as two versions:\n%s", text(r))
	}
}

func TestJREOnly(t *testing.T) {
	f := linuxBox()
	delete(f.tools, "javac")
	if it := find(t, Check(f.machine()), "Java", Warn); !strings.Contains(it.Detail, "JRE, without javac") || it.Fix != "install a JDK 21, like Temurin from adoptium.net" {
		t.Errorf("JRE: %+v", it)
	}
}

func TestJavaHomeGone(t *testing.T) {
	f := linuxBox()
	f.env["JAVA_HOME"] = "/usr/lib/jvm/java-11-openjdk-amd64"
	if it := find(t, Check(f.machine()), "JAVA_HOME", Bad); !strings.Contains(it.Detail, "which has no bin/java") {
		t.Errorf("JAVA_HOME: %+v", it)
	}
}

func TestMacJavaPlaceholder(t *testing.T) {
	f := &fake{os: "darwin", home: "/Users/asha", env: map[string]string{"PATH": "/usr/bin:/bin"},
		tools: map[string]string{"java": "/usr/bin/java"},
		runs:  map[string]string{"/usr/bin/java -version": "!The operation couldn’t be completed. Unable to locate a Java Runtime.\nPlease visit http://www.java.com for information on installing Java.\n\n"}}
	r := Check(f.machine())
	if it := find(t, r, "Java", Missing); !strings.Contains(it.Detail, "placeholder") {
		t.Errorf("placeholder: %+v", it)
	}
	if r.Problems != 0 {
		t.Errorf("the placeholder counted as broken")
	}
}

func TestGoBinNotOnPath(t *testing.T) {
	f := linuxBox()
	f.files = append(f.files, "/home/asha/go/bin/gopls", "/home/asha/go/bin/air")
	it := find(t, Check(f.machine()), "PATH", Warn)
	if !strings.Contains(it.Detail, "/home/asha/go/bin isn't on PATH, but go install puts tools there: air, gopls") ||
		it.Fix != `add this line to ~/.bashrc (or ~/.zshrc), then open a new terminal: export PATH="$PATH:$HOME/go/bin"` {
		t.Errorf("go/bin: %+v", it)
	}
}

func TestOldNodeAndNoNpm(t *testing.T) {
	f := linuxBox()
	f.runs["/usr/bin/node --version"] = "v16.20.2\n"
	delete(f.tools, "npm")
	r := Check(f.machine())
	find(t, r, "Node.js", Warn)
	find(t, r, "npm", Bad)
}

func TestDocker(t *testing.T) {
	f := linuxBox()
	f.down = services.DockerNotRunning
	if it := find(t, Check(f.machine()), "Docker", Warn); it.Detail != "installed, but not running" || !strings.Contains(it.Fix, "systemctl start docker") {
		t.Errorf("down: %+v", it)
	}
	f.down = "Docker is there, but this user isn't allowed to use Docker (permission denied on its socket): add yourself to the docker group, then log in again"
	find(t, Check(f.machine()), "Docker", Bad)
	delete(f.tools, "docker")
	if r := Check(f.machine()); r.Problems != 0 {
		t.Errorf("no Docker counted as a problem")
	}
}

func TestBusyPort(t *testing.T) {
	f := linuxBox()
	f.busy = map[int][]string{5432: {"postgres (PID 812) is listening on it"}}
	r := Check(f.machine())
	if it := find(t, r, "5432", InUse); it.Detail != "postgres (PID 812) is listening on it" {
		t.Errorf("busy: %+v", it)
	}
	out := text(r)
	if !strings.Contains(out, "in use    5432   postgres (PID 812) is listening on it") || !strings.Contains(out, "free      3000 5173 8000 8080") {
		t.Errorf("ports:\n%s", out)
	}
	if r.Problems != 0 {
		t.Errorf("a busy port counted as broken")
	}
}

func TestJSON(t *testing.T) {
	f := linuxBox()
	delete(f.tools, "npm")
	var b bytes.Buffer
	WriteJSON(&b, Check(f.machine()))
	var back Report
	if err := json.Unmarshal(b.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	if back.Problems != 1 || back.OS != "linux" || len(back.Items) == 0 {
		t.Errorf("json: %s", b.String())
	}
}

// TestThisMachine runs the real checks. CI installs Node, Python, Java and Go on every system,
// so there each must be found and run.
func TestThisMachine(t *testing.T) {
	r := Check(Real())
	t.Log("\n" + text(r))
	if os.Getenv("CI") == "" {
		return
	}
	for _, n := range []string{"Node.js", "Python", "Java", "Go", "git"} {
		ok := false
		for _, it := range r.Items {
			if it.Name == n && (it.Status == OK || it.Status == Warn) && it.Version != "" {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s wasn't found working on this CI machine", n)
		}
	}
}
