package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/rules"
)

var assign = regexp.MustCompile(`^[A-Za-z_]\w*=`)

func resolve(args []string) (*rules.Target, error) {
	t := &rules.Target{}
	for len(args) > 0 && assign.MatchString(args[0]) {
		t.Env = append(t.Env, args[0])
		args = args[1:]
	}
	if len(args) == 0 {
		t.Auto = true
		return t, detectProject(t)
	}
	if st, err := os.Stat(args[0]); err == nil && !st.IsDir() {
		if fileTarget(t, args) {
			return t, nil
		}
	} else if filepath.Ext(args[0]) != "" && checks.LangOfExt(args[0]) != "" {
		msg := "no file called " + args[0]
		if n := checks.Closest(filepath.Base(args[0]), checks.FileNames(".")); n != "" {
			msg += ". Did you mean " + n + "?"
		}
		return nil, errors.New(msg)
	}
	t.Cmd = args
	t.Lang = checks.LangOfCmd(args)
	return t, nil
}

func fileTarget(t *rules.Target, args []string) bool {
	f, rest := args[0], args[1:]
	t.Lang = checks.LangOfExt(f)
	switch t.Lang {
	case "python":
		t.Cmd = append([]string{checks.Python(), f}, rest...)
	case "node":
		t.Cmd = append([]string{"node", f}, rest...)
	case "go":
		t.Cmd = append([]string{"go", "run", f}, rest...)
	case "java":
		t.Cmd = append([]string{"java", f}, rest...)
	case "c", "rust":
		// `unbotch a.c b.c x` compiles a.c and b.c, then passes x to the program.
		t.Src = []string{f}
		for len(rest) > 0 && checks.LangOfExt(rest[0]) == t.Lang && checks.Exists(rest[0]) {
			t.Src, rest = append(t.Src, rest[0]), rest[1:]
		}
		t.Args = rest
		cc := checks.First("gcc", "clang", "cc")
		if t.Lang == "rust" {
			cc = "rustc"
		} else if strings.ToLower(filepath.Ext(f)) != ".c" {
			cc = checks.First("g++", "clang++", "c++")
		}
		t.Cmd = []string{cc}
	default:
		return false
	}
	return true
}

func detectProject(t *rules.Target) error {
	set := func(lang string, cmd ...string) error { t.Lang, t.Cmd = lang, cmd; return nil }
	if checks.Exists("go.mod") {
		if checks.HasMain(".") {
			return set("go", "go", "run", ".")
		}
		dirs, _ := filepath.Glob("cmd/*")
		var mains []string
		for _, d := range dirs {
			if checks.HasMain(d) {
				mains = append(mains, "./"+filepath.ToSlash(d))
			}
		}
		if len(mains) == 1 {
			return set("go", "go", "run", mains[0])
		}
		if len(mains) > 1 {
			return fmt.Errorf("this project has several programs. Pick one: unbotch go run %s", strings.Join(mains, "  |  "))
		}
	}
	if checks.Exists("package.json") {
		p, err := checks.ReadPkg()
		if err != nil {
			return fmt.Errorf("package.json isn't valid JSON: %v", err)
		}
		for _, s := range []string{"dev", "start"} {
			if p.Scripts[s] != "" {
				return set("node", checks.NpmTool(), "run", s)
			}
		}
		for _, f := range []string{p.Main, "index.js", "server.js", "app.js", "src/index.js"} {
			if f != "" && checks.Exists(f) {
				return set("node", "node", f)
			}
		}
	}
	if checks.Exists("manage.py") {
		return set("python", checks.Python(), "manage.py", "runserver")
	}
	if checks.Exists("Cargo.toml") {
		return set("rust", "cargo", "run")
	}
	win := runtime.GOOS == "windows"
	if checks.Exists("pom.xml") {
		mvn := "mvn"
		if win && checks.Exists("mvnw.cmd") {
			mvn = `.\mvnw.cmd`
		} else if !win && checks.Exists("mvnw") {
			mvn = "./mvnw"
		}
		b, _ := os.ReadFile("pom.xml")
		if strings.Contains(string(b), "spring-boot") {
			return set("java", mvn, "-q", "spring-boot:run")
		}
		return set("java", mvn, "-q", "test")
	}
	if checks.Exists("build.gradle") || checks.Exists("build.gradle.kts") {
		g := "gradle"
		if win && checks.Exists("gradlew.bat") {
			g = `.\gradlew.bat`
		} else if !win && checks.Exists("gradlew") {
			g = "./gradlew"
		}
		return set("java", g, "run")
	}
	for _, f := range []string{"main.py", "app.py", "run.py", "index.js", "server.js", "app.js", "main.go", "Main.java", "main.c", "main.cpp"} {
		if checks.Exists(f) {
			fileTarget(t, []string{f})
			return nil
		}
	}
	return errors.New("I can't tell how to run this folder. Give me a file or a command, e.g. unbotch app.py or unbotch npm run dev")
}
