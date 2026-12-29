package checks

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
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
		".go": "go", ".java": "java", ".c": "c", ".cpp": "c", ".cc": "c", ".cxx": "c", ".rs": "rust"}[strings.ToLower(filepath.Ext(f))]
}

func LangOfCmd(a []string) string {
	n := ToolName(a[0])
	switch {
	case strings.HasPrefix(n, "python"), n == "py", n == "flask", n == "uvicorn", n == "gunicorn", n == "pytest":
		return "python"
	case n == "node", n == "npm", n == "npx", n == "yarn", n == "pnpm", n == "bun", n == "deno", n == "tsx", n == "nodemon":
		return "node"
	case n == "go":
		return "go"
	case n == "java", n == "javac", strings.HasPrefix(n, "mvn"), strings.HasPrefix(n, "gradle"):
		return "java"
	case n == "gcc", n == "g++", n == "clang", n == "clang++", n == "make", n == "cmake":
		return "c"
	case n == "cargo", n == "rustc":
		return "rust"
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

func NpmTool() string {
	switch {
	case Exists("pnpm-lock.yaml") && Has("pnpm"):
		return "pnpm"
	case Exists("yarn.lock") && Has("yarn"):
		return "yarn"
	}
	return "npm"
}

func HasMain(dir string) bool {
	fs, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	for _, f := range fs {
		if b, err := os.ReadFile(f); err == nil && regexp.MustCompile(`(?m)^package main\b`).Match(b) {
			return true
		}
	}
	return false
}

func Lookable(cmd string) string {
	p, err := exec.LookPath(cmd)
	if err != nil {
		return ""
	}
	return p
}
