package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var assign = regexp.MustCompile(`^[A-Za-z_]\w*=`)

func resolve(args []string) (*Target, error) {
	t := &Target{}
	for len(args) > 0 && assign.MatchString(args[0]) {
		t.Env = append(t.Env, args[0])
		args = args[1:]
	}
	if len(args) == 0 {
		t.auto = true
		return t, detectProject(t)
	}
	if st, err := os.Stat(args[0]); err == nil && !st.IsDir() {
		if fileTarget(t, args) {
			return t, nil
		}
	} else if filepath.Ext(args[0]) != "" && langOfExt(args[0]) != "" {
		msg := "no file called " + args[0]
		if n := closest(filepath.Base(args[0]), fileNames(".")); n != "" {
			msg += ". Did you mean " + n + "?"
		}
		return nil, errors.New(msg)
	}
	t.Cmd = args
	t.Lang = langOfCmd(args)
	return t, nil
}

func fileTarget(t *Target, args []string) bool {
	f, rest := args[0], args[1:]
	t.Lang = langOfExt(f)
	switch t.Lang {
	case "python":
		t.Cmd = append([]string{python(), f}, rest...)
	case "node":
		t.Cmd = append([]string{"node", f}, rest...)
	case "go":
		t.Cmd = append([]string{"go", "run", f}, rest...)
	case "java":
		t.Cmd = append([]string{"java", f}, rest...)
	case "c", "rust":
		// `unbotch a.c b.c x` compiles a.c and b.c, then passes x to the program.
		t.Src = []string{f}
		for len(rest) > 0 && langOfExt(rest[0]) == t.Lang && exists(rest[0]) {
			t.Src, rest = append(t.Src, rest[0]), rest[1:]
		}
		t.Args = rest
		cc := first("gcc", "clang", "cc")
		if t.Lang == "rust" {
			cc = "rustc"
		} else if strings.ToLower(filepath.Ext(f)) != ".c" {
			cc = first("g++", "clang++", "c++")
		}
		t.Cmd = []string{cc}
	default:
		return false
	}
	return true
}

func detectProject(t *Target) error {
	set := func(lang string, cmd ...string) error { t.Lang, t.Cmd = lang, cmd; return nil }
	if exists("go.mod") {
		if hasMain(".") {
			return set("go", "go", "run", ".")
		}
		dirs, _ := filepath.Glob("cmd/*")
		var mains []string
		for _, d := range dirs {
			if hasMain(d) {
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
	if exists("package.json") {
		p, err := readPkg()
		if err != nil {
			return fmt.Errorf("package.json isn't valid JSON: %v", err)
		}
		for _, s := range []string{"dev", "start"} {
			if p.Scripts[s] != "" {
				return set("node", npmTool(), "run", s)
			}
		}
		for _, f := range []string{p.Main, "index.js", "server.js", "app.js", "src/index.js"} {
			if f != "" && exists(f) {
				return set("node", "node", f)
			}
		}
	}
	if exists("manage.py") {
		return set("python", python(), "manage.py", "runserver")
	}
	if exists("Cargo.toml") {
		return set("rust", "cargo", "run")
	}
	win := runtime.GOOS == "windows"
	if exists("pom.xml") {
		mvn := "mvn"
		if win && exists("mvnw.cmd") {
			mvn = `.\mvnw.cmd`
		} else if !win && exists("mvnw") {
			mvn = "./mvnw"
		}
		b, _ := os.ReadFile("pom.xml")
		if strings.Contains(string(b), "spring-boot") {
			return set("java", mvn, "-q", "spring-boot:run")
		}
		return set("java", mvn, "-q", "test")
	}
	if exists("build.gradle") || exists("build.gradle.kts") {
		g := "gradle"
		if win && exists("gradlew.bat") {
			g = `.\gradlew.bat`
		} else if !win && exists("gradlew") {
			g = "./gradlew"
		}
		return set("java", g, "run")
	}
	for _, f := range []string{"main.py", "app.py", "run.py", "index.js", "server.js", "app.js", "main.go", "Main.java", "main.c", "main.cpp"} {
		if exists(f) {
			fileTarget(t, []string{f})
			return nil
		}
	}
	return errors.New("I can't tell how to run this folder. Give me a file or a command, e.g. unbotch app.py or unbotch npm run dev")
}
