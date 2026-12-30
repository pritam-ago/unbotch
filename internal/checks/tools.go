package checks

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

func Has(cmd string) bool { _, err := exec.LookPath(cmd); return err == nil }

func First(cmds ...string) string {
	for _, c := range cmds {
		if Has(c) {
			return c
		}
	}
	return cmds[0]
}

func ToolName(p string) string {
	b := strings.ToLower(filepath.Base(p))
	for _, e := range []string{".exe", ".cmd", ".bat"} {
		b = strings.TrimSuffix(b, e)
	}
	return b
}

func VenvPython() string {
	for _, d := range []string{".venv", "venv", "env"} {
		ps := []string{filepath.Join(d, "bin", "python")}
		if runtime.GOOS == "windows" { // python.org's Python uses Scripts, MSYS2's and Cygwin's bin
			ps = []string{filepath.Join(d, "Scripts", "python.exe"), filepath.Join(d, "bin", "python.exe")}
		}
		for _, p := range ps {
			if Exists(p) {
				a, _ := filepath.Abs(p)
				return a
			}
		}
	}
	return ""
}

// VenvHas says whether the project's virtual environment has a module, by looking at its files.
// Asking the environment's own Python would run a file that came with the project.
func VenvHas(module string) bool {
	v := VenvPython()
	if v == "" {
		return false
	}
	env := filepath.Dir(filepath.Dir(v))
	for _, lib := range []string{filepath.Join(env, "lib", "python*", "site-packages"), filepath.Join(env, "Lib", "site-packages")} {
		for _, f := range []string{module, module + ".py", module + ".*.so", module + ".*.pyd"} {
			if m, _ := filepath.Glob(filepath.Join(lib, f)); len(m) > 0 {
				return true
			}
		}
	}
	return false
}

// PythonVersion is "Python 3.12.1", or "" when it isn't known. The project's virtual
// environment isn't run for it: its settings file says.
func PythonVersion(py string) string {
	if v := VenvPython(); v != "" && samePath(py, v) {
		for _, l := range ReadLines(filepath.Join(filepath.Dir(filepath.Dir(v)), "pyvenv.cfg")) {
			k, val, _ := strings.Cut(l, "=")
			if k = strings.TrimSpace(k); k == "version" || k == "version_info" {
				return "Python " + strings.TrimSpace(val)
			}
		}
		return ""
	}
	out, err := Quiet(5*time.Second, nil, py, "--version")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func samePath(a, b string) bool {
	x, _ := filepath.Abs(a)
	y, _ := filepath.Abs(b)
	return x == y
}

func Python() string {
	if v := VenvPython(); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		// Without Python installed, Windows has a fake python.exe that opens the Store.
		if strings.Contains(Lookable("python"), "WindowsApps") && Has("py") {
			return "py"
		}
		return First("python", "py", "python3")
	}
	return First("python3", "python")
}

func LangOfExt(f string) string {
	return map[string]string{".py": "python", ".js": "node", ".mjs": "node", ".cjs": "node", ".ts": "node",
		".go": "go", ".java": "java", ".c": "c", ".cpp": "c", ".cc": "c", ".cxx": "c", ".rs": "rust", ".rb": "ruby", ".php": "php", ".cs": "dotnet",
		".ex": "elixir", ".exs": "elixir", ".dart": "dart", ".kt": "kotlin", ".scala": "scala", ".sc": "scala", ".swift": "swift", ".zig": "zig", ".hs": "haskell",
		".clj": "clojure", ".cljc": "clojure", ".pl": "perl", ".pm": "perl", ".psgi": "perl", ".lua": "lua", ".r": "r"}[strings.ToLower(filepath.Ext(f))]
}

func LangOfCmd(a []string) string {
	n := ToolName(a[0])
	switch {
	case strings.HasPrefix(n, "python"), n == "py", n == "flask", n == "uvicorn", n == "gunicorn", n == "pytest", n == "pip", n == "pip3", n == "uv", n == "poetry", n == "pipenv":
		return "python"
	case n == "node", n == "npm", n == "npx", n == "yarn", n == "pnpm", n == "bun", n == "tsx", n == "nodemon":
		return "node"
	case n == "go":
		return "go"
	case n == "java", n == "javac", strings.HasPrefix(n, "mvn"), strings.HasPrefix(n, "gradle"):
		return "java"
	case n == "gcc", n == "g++", n == "clang", n == "clang++", n == "make", n == "cmake":
		return "c"
	case n == "cargo", n == "rustc":
		return "rust"
	case n == "ruby", n == "bundle", n == "rails", n == "rake", n == "irb", n == "rackup", n == "rspec", n == "gem":
		return "ruby"
	case n == "dotnet":
		return "dotnet"
	case n == "php", n == "composer", n == "artisan", n == "phpunit":
		return "php"
	case n == "mix", n == "elixir", n == "iex":
		return "elixir"
	case n == "dart", n == "flutter", n == "dart_frog":
		return "dart"
	case n == "kotlin", n == "kotlinc", n == "amper":
		return "kotlin"
	case n == "sbt", n == "scala", n == "scala-cli", n == "scalac", n == "mill":
		return "scala"
	case n == "swift", n == "swiftc", n == "vapor":
		return "swift"
	case n == "zig":
		return "zig"
	case n == "ghc", n == "runghc", n == "runhaskell", n == "stack", n == "cabal":
		return "haskell"
	case n == "lein", n == "clojure", n == "clj":
		return "clojure"
	case n == "perl", n == "cpanm", n == "prove", n == "morbo", n == "hypnotoad", n == "plackup", n == "carton":
		return "perl"
	case n == "lua", n == "luajit", n == "luarocks", n == "lapis", regexp.MustCompile(`^lua5\.\d$`).MatchString(n):
		return "lua"
	case n == "rscript", n == "r":
		return "r"
	}
	return ""
}

type PkgJSON struct {
	Main            string            `json:"main"`
	Type            string            `json:"type"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func ReadPkg() (*PkgJSON, error) {
	b, err := os.ReadFile("package.json")
	if err != nil {
		return nil, err
	}
	var p PkgJSON
	return &p, json.Unmarshal(b, &p)
}

// ProjectManager is the package manager the project in dir is made for, and the version it asks
// for ("" when it doesn't say): packageManager in package.json first, then the lockfile, in dir
// or in a folder above it (a workspace's root), up to the repository's root.
func ProjectManager(dir string) (tool, version string) {
	dir, _ = filepath.Abs(dir)
	for i := 0; i < 6; i++ {
		var p struct {
			PackageManager string `json:"packageManager"`
		}
		if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil && json.Unmarshal(b, &p) == nil {
			if name, v, ok := strings.Cut(p.PackageManager, "@"); ok && Contains([]string{"npm", "pnpm", "yarn", "bun"}, name) {
				v, _, _ = strings.Cut(v, "+")
				return name, v
			}
		}
		for _, l := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"pnpm-workspace.yaml", "pnpm"}, {"bun.lock", "bun"}, {"bun.lockb", "bun"}, {"yarn.lock", "yarn"}, {"package-lock.json", "npm"}} {
			if Exists(filepath.Join(dir, l[0])) {
				return l[1], ""
			}
		}
		up := filepath.Dir(dir)
		if up == dir || Exists(filepath.Join(dir, ".git")) {
			break
		}
		dir = up
	}
	return "npm", ""
}

// NpmTool is what runs the project's scripts here: its own package manager when that's
// installed, or npm, which runs them too.
func NpmTool() string {
	if tool, _ := ProjectManager("."); Has(tool) {
		return tool
	}
	return "npm"
}

// HasMain says whether dir has a program: package main, and not just in a file that a build tag
// keeps out of a library's folder (//go:build ignore).
func HasMain(dir string) bool {
	fs, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	main, tagged, other := false, false, false
	for _, f := range fs {
		b, err := os.ReadFile(f)
		if err != nil || strings.HasSuffix(f, "_test.go") {
			continue
		}
		switch {
		case !regexp.MustCompile(`(?m)^package main\b`).Match(b):
			other = true
		case regexp.MustCompile(`(?m)^//go:build `).Match(b):
			tagged = true
		default:
			main = true
		}
	}
	return main || tagged && !other
}

func Lookable(cmd string) string {
	p, err := exec.LookPath(cmd)
	if err != nil {
		return ""
	}
	return p
}
