package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

type rule func(t *Target, r *Result) *Diagnosis

func diagnose(t *Target, r *Result) *Diagnosis {
	rules := []rule{notFound, npmScriptRule, portRule, envFileRule, envRule, mongooseUndefinedRule, composeNameRule, patternRules, ipv6Local, refused, dbRules, netRules, dockerRules}
	switch t.Lang {
	case "python":
		rules = append(rules, pythonMore, pythonRules)
	case "node":
		rules = append(rules, nodeMore, installRule, nodeRules)
	case "go":
		rules = append(rules, goMore, goRules)
	case "java":
		rules = append(rules, javaMore, javaRules)
	case "c":
		rules = append(rules, cRules)
	case "rust":
		rules = append(rules, rustRules)
	default: // unknown command: let each language have a look
		rules = append(rules, pythonMore, pythonRules, nodeMore, nodeRules, goMore, goRules, javaMore, javaRules, rustRules, cRules)
	}
	rules = append(rules, missingFile, system)
	for _, f := range rules {
		if d := f(t, r); d != nil {
			for _, c := range programSuggests(r.out) {
				d.advise("the program itself suggests: %s%s", c, dockerCost(c))
			}
			if d.File == "" {
				d.File, d.Line = where(t, r)
			}
			if pkg, dir := outsideModule(r.out); pkg != "" && (t.Lang == "node" || t.Lang == "") {
				d.check("Node loaded %s from %s, outside this project. A stray node_modules there can hide a missing install", pkg, dir)
			}
			return d
		}
	}
	d := &Diagnosis{Cause: "I don't recognise this error, so I won't guess"}
	d.File, d.Line = where(t, r)
	if d.File != "" {
		d.advise("start at the marked line, it's the last place your own code was running")
	} else {
		d.advise("exit status was %d. The program's own output above is the best clue", r.exit)
	}
	return d
}

func find(re, s string) []string { return regexp.MustCompile(re).FindStringSubmatch(s) }

func userFile(f string) bool {
	if f == "" || !exists(f) {
		return false
	}
	rel := relPath(f)
	if rel == "" {
		return false
	}
	for _, p := range strings.Split(filepath.ToSlash(rel), "/") {
		if skipDirs[p] || p == "site-packages" {
			return false
		}
	}
	return true
}

// relPath gives f relative to the current folder, or "" if it's outside. Links are resolved
// on both sides first: on macOS the temp folder /var/... is a link to /private/var/....
func relPath(f string) string {
	a, _ := filepath.Abs(f)
	wd, _ := os.Getwd()
	if rw, err := filepath.EvalSymlinks(wd); err == nil {
		if ra, err := filepath.EvalSymlinks(a); err == nil {
			wd, a = rw, ra
		}
	}
	rel, err := filepath.Rel(wd, a)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return rel
}

// where finds the most relevant line of the user's own code in the output.
func where(t *Target, r *Result) (string, int) {
	if r.py != nil && userFile(r.py.File) {
		return r.py.File, r.py.Line
	}
	type pat struct {
		re   string
		last bool // innermost frame is printed last
	}
	pats := map[string][]pat{
		"python": {{`File "([^"]+)", line (\d+)`, true}},
		"node":   {{`(?m)^(?:file://)?(/[^\s:]+|[A-Za-z]:[\\/][^\s:]+|/[A-Za-z]:/[^\s:]+):(\d+)$`, false}, {`\(?(?:file://)?((?:/|[A-Za-z]:[\\/])[^():\n]+):(\d+):\d+\)?`, false}},
		"go":     {{`(?m)^\s*((?:[A-Za-z]:)?[^\s:]+\.go):(\d+)`, false}},
		"java":   {{`(?m)^((?:[A-Za-z]:)?[^\s:]+\.java):(\d+): error`, false}, {`\(([\w$]+\.java):(\d+)\)`, false}},
		"c":      {{`(?m)^((?:[A-Za-z]:)?[^\s:]+\.\w+):(\d+):\d+: (?:fatal )?error`, false}},
		"rust":   {{`--> ([^\s:]+):(\d+)`, false}, {`panicked at ([^\s:]+):(\d+)`, false}},
	}
	langs := []string{t.Lang}
	if t.Lang == "" {
		langs = []string{"python", "node", "go", "java", "rust", "c"}
	}
	for _, l := range langs {
		for _, p := range pats[l] {
			ms := regexp.MustCompile(p.re).FindAllStringSubmatch(r.out, -1)
			for i := range ms {
				m := ms[i]
				if p.last {
					m = ms[len(ms)-1-i]
				}
				f := m[1]
				if l == "java" && !exists(f) {
					f = findFile(f)
				}
				if runtime.GOOS == "windows" {
					f = regexp.MustCompile(`^/([A-Za-z]:)`).ReplaceAllString(f, "$1")
				}
				if userFile(f) {
					n, _ := strconv.Atoi(m[2])
					return f, n
				}
			}
		}
	}
	return "", 0
}

func srcLine(f string, n int) string {
	if l := readLines(f); n > 0 && n <= len(l) {
		return strings.TrimSpace(l[n-1])
	}
	return ""
}

// ---- rules for every language ----

func notFound(t *Target, r *Result) *Diagnosis {
	if r.startErr == nil {
		return nil
	}
	name := t.Cmd[0]
	d := &Diagnosis{Cause: fmt.Sprintf("the command %q couldn't be started", name)}
	if lookable(name) != "" {
		d.check("it exists at %s, but the system refused to run it: %v", lookable(name), r.startErr)
		return d
	}
	d.Cause = fmt.Sprintf("%q isn't installed, or isn't on your PATH", name)
	d.check("looked in every PATH folder and didn't find it")
	if n := toolName(name); strings.HasPrefix(n, "python") && has(python()) {
		p := python()
		d.Fixes = append(d.Fixes, Fix{Desc: "use " + p + " instead", Safe: true, Apply: func() error { t.Cmd[0] = p; return nil }})
	} else if n == "make" && runtime.GOOS == "windows" {
		d.advise("install it with: winget install ezwinports.make   (Makefiles written for Linux may still need Git Bash)")
	} else if n == "mvn" || n == "gradle" || n == "java" || n == "go" || n == "node" || n == "gcc" || n == "g++" || n == "rustc" {
		d.advise("install %s, then open a new terminal so PATH is refreshed", n)
	}
	return d
}

// readsPort matches code that reads the PORT variable.
var readsPort = regexp.MustCompile(`process\.env\.PORT\b|process\.env\[["']PORT["']\]|(?:Getenv|LookupEnv|getenv|environ\.get|get)\(\s*["']PORT["']|environ\[["']PORT["']\]`)

func portRule(t *Target, r *Result) *Diagnosis {
	if !regexp.MustCompile(`(?i)EADDRINUSE|address already in use|already running on port \d+|port \d+ (is|was) (already )?in use|only one usage of each socket|forbidden by its access permissions|WinError 100(48|13)|EACCES.*:\d+|listen tcp.*(bind|permission)|BindException|port is already allocated`).MatchString(r.out) {
		return nil
	}
	port := 0
	for _, re := range []string{`(?i)EADDRINUSE[^\n]*?:(\d{2,5})\b`, `EACCES[^\n]*?:(\d{2,5})\b`, `listen tcp[^\n]*?:(\d{2,5}): bind`, `Bind for [^\s]*?:(\d{2,5}) failed`,
		`(?i)port (\d{2,5}) (?:is|was)`, `(?i)already running on port (\d{2,5})`, `(?i)in use[^\n]*?:(\d{2,5})\b`, `(?i):(\d{2,5})[^\n]*in use`, `\('[^']*', (\d{2,5})\)`} {
		if m := find(re, r.out); m != nil {
			port, _ = strconv.Atoi(m[1])
			break
		}
	}
	if port == 0 { // Python and Java don't say which port: read it from the source
		if _, _, m := grepLang(regexp.MustCompile(`(?i)(?:port\s*[=:]\s*|ServerSocket\(\s*|bind\(\(\s*["'][^"']*["']\s*,\s*|listen\(\s*)(\d{2,5})\b`), t.Lang); m != nil {
			port, _ = strconv.Atoi(m[1])
		}
	}
	if port == 0 {
		return &Diagnosis{Cause: "the port this program wants is already in use, but the error doesn't say which one",
			Advice: []string{"check it with: unbotch port <number>"}}
	}
	d := explainPort(port, t.progNames())
	if d.ok {
		d.ok = false
		d.Cause = fmt.Sprintf("port %d was busy a moment ago, but it's free now", port)
		d.Fixes = []Fix{{Desc: "run it again now that the port is free", Safe: true, Apply: func() error { return nil }}}
		return d
	}
	// Only offer another port if the program really reads PORT.
	if f, n, _ := grepLang(readsPort, t.Lang); f != "" {
		if free := freePort(port); free > 0 {
			d.check("your code reads the PORT variable (%s:%d)", f, n)
			move := Fix{Desc: fmt.Sprintf("run on port %d instead", free), Safe: true,
				Keep:  "stop whatever holds the port, or set PORT yourself",
				Apply: func() error { t.setEnv("PORT", strconv.Itoa(free)); return nil }}
			if m := portMentions(port, f); len(m) > 0 { // a frontend proxy, say, would lose the server
				d.check("other files mention port %d too: %s. They'd still point at the old port", port, strings.Join(m, ", "))
				move.Safe = false
			}
			d.Fixes = append([]Fix{move}, d.Fixes...) // it changes nothing outside this run, so it goes first
		}
	}
	return d
}

func (t *Target) setEnv(k, v string) {
	for i, e := range t.Env {
		if strings.HasPrefix(e, k+"=") {
			t.Env[i] = k + "=" + v
			return
		}
	}
	t.Env = append(t.Env, k+"="+v)
}

func (t *Target) hasEnv(k string) bool {
	for _, e := range t.Env {
		if strings.HasPrefix(e, k+"=") {
			return true
		}
	}
	_, ok := os.LookupEnv(k)
	return ok
}

var envName = regexp.MustCompile(`\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b|\b[A-Z]{4,}\b`)

// missingHint marks a line that says something is missing. watch uses it too.
var missingHint = regexp.MustCompile(`(?i)not set|\bunset\b|isn't set|missing|required|undefined|must be|is empty|not configured|not found|not defined|no such`)

func envRule(t *Target, r *Result) *Diagnosis {
	if r.building {
		return nil
	}
	name := ""
	// Python: KeyError coming from os.environ
	if m := find(`KeyError: '(\w+)'`, r.out); m != nil && strings.Contains(r.out, "environ") {
		name = m[1]
	}
	env := parseEnvFile(".env")
	for _, l := range strings.Split(r.out, "\n") {
		if name != "" {
			break
		}
		if !missingHint.MatchString(l) {
			continue
		}
		for _, w := range envName.FindAllString(l, -1) {
			if t.hasEnv(w) {
				continue
			}
			_, inFile := env[w]
			if !inFile { // must be used as a variable in the source, else it's just a loud word
				f, _, _ := grep(regexp.MustCompile(`(?:env\.|env\[["']|[Ee]nv\(["']|environ\.get\(["']|environ\[["'])` + w + `\b`))
				inFile = f != ""
			}
			if inFile {
				name = w
				break
			}
		}
	}
	if name == "" || t.hasEnv(name) {
		return nil
	}
	d := &Diagnosis{Cause: "the environment variable " + name + " isn't set"}
	if f, n, _ := grep(regexp.MustCompile(`["'.]` + name + `\b`)); f != "" {
		d.File, d.Line = f, n
	}
	if v, ok := env[name]; ok && v != "" {
		var keys []string
		for k := range env {
			if !t.hasEnv(k) {
				keys = append(keys, k)
			}
		}
		d.check("%s is in your .env file, but nothing loaded that file", name)
		d.Fixes = []Fix{{Desc: fmt.Sprintf("load .env for this run (%d variables)", len(keys)), Safe: true,
			Keep: "load .env when your app starts (dotenv for Node, python-dotenv, godotenv), or keep starting it with unbotch",
			Apply: func() error {
				for _, k := range keys {
					t.setEnv(k, env[k])
				}
				return nil
			}}}
		return d
	}
	if v, ok := env[name]; ok && v == "" {
		d.check("your .env has %s, but its value is empty", name)
		d.advise("fill in %s in .env", name)
		return d
	}
	for _, s := range envSamplesNear(".") {
		if _, ok := parseEnvFile(s.sample)[name]; !ok {
			continue
		}
		smp, tgt := relSlash(".", s.sample), relSlash(".", s.target)
		if exists(s.target) {
			d.check("%s lists it, but your %s doesn't have a value", smp, tgt)
			d.advise("copy %s from %s to %s and fill it in", name, smp, tgt)
			return d
		}
		d.check("%s lists it, and there's no %s", smp, tgt)
		d.Fixes = []Fix{createEnvFix(".", s)}
		d.advise("then fill in %s in %s", name, tgt)
		return d
	}
	d.check("it isn't in a .env file here either")
	d.advise("run it like this: unbotch %s=value %s", name, strings.Join(t.Cmd, " "))
	return d
}

var services = map[string]string{"5432": "PostgreSQL", "3306": "MySQL", "6379": "Redis", "27017": "MongoDB",
	"5672": "RabbitMQ", "9092": "Kafka", "9200": "Elasticsearch", "11434": "Ollama", "2375": "Docker"}

func refused(t *Target, r *Result) *Diagnosis {
	if !regexp.MustCompile(`(?i)ECONNREFUSED|connection refused|actively refused|WinError 10061`).MatchString(r.out) {
		return nil
	}
	m := find(`(?i)(?:ECONNREFUSED|refused|dial tcp|connect(?:ion)? to|host)[^\n]*?((?:\d{1,3}\.){3}\d{1,3}|localhost|\[?::1\]?):(\d{2,5})`, r.out)
	if m == nil {
		return &Diagnosis{Cause: "it tried to connect to a server that isn't accepting connections",
			Advice: []string{"check the host and port in your config, and that the server is running"}}
	}
	addr := m[1] + ":" + m[2]
	what := "nothing"
	d := &Diagnosis{Cause: "it couldn't connect to " + addr}
	if s := services[m[2]]; s != "" {
		d.Cause += " (" + s + "'s usual port)"
		what = s
	}
	if what == "nothing" {
		if p, err := strconv.Atoi(m[2]); err == nil {
			for _, n := range findNeeds(".", ".", nil, nil) {
				if !n.Remote && n.Port == p {
					what = serviceLabel(n.Service)
					if n.Usual {
						d.Cause += fmt.Sprintf(", %s's usual port: the app uses %s, and nothing in its settings names a port", what, what)
					} else {
						d.Cause += fmt.Sprintf(", where the app expects %s (%s)", what, n.From)
					}
					break
				}
			}
		}
	}
	if listening(addr) {
		d.check("that port is accepting connections now, so the server was probably still starting")
		d.Fixes = []Fix{{Desc: "run it again now that " + addr + " is up", Safe: true, Apply: func() error { return nil }}}
		return d
	}
	d.check("I tried connecting too: refused, so no server is running there")
	for _, f := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		if exists(f) {
			d.advise("%s is in this folder. If it runs this service: docker compose up -d --no-recreate (it starts containers that exist as they are)", f)
			return d
		}
	}
	if what != "nothing" {
		d.advise("start %s, or point your app at the right address", what)
	} else {
		d.advise("start that server first, or fix the address")
	}
	return d
}

func missingFile(t *Target, r *Result) *Diagnosis {
	name := ""
	for _, re := range []string{`ENOENT: no such file or directory, \w+ '([^']+)'`, `No such file or directory: '([^']+)'`,
		`open ([^\n:]+): (?:no such file|The system cannot find)`, `(?:FileNotFoundException|NoSuchFileException): ([^\n(]+)`,
		`cannot find the (?:file|path) specified: '([^']+)'`} {
		if m := find(re, r.out); m != nil {
			name = strings.TrimSpace(m[1])
			break
		}
	}
	if name == "" {
		return nil
	}
	name = strings.ReplaceAll(name, `\\`, `\`)
	d := &Diagnosis{Cause: "it tried to open a file that doesn't exist: " + name}
	tracePathToEnv(d, name)
	wd, _ := os.Getwd()
	if exists(name) {
		d.check("it exists now, so something may create it later than your program reads it")
		return d
	}
	if !filepath.IsAbs(name) {
		d.check("relative paths start from the folder you run in: %s", wd)
	}
	if f := findFile(filepath.Base(name)); f != "" {
		d.check("a file with that name is at %s", f)
		d.advise("change the path in your code to %q, or build it from the source file's own folder", filepath.ToSlash(f))
	} else if dir := filepath.Dir(name); !exists(dir) {
		d.check("the folder %s doesn't exist either", dir)
	} else if n := closest(filepath.Base(name), fileNames(dir)); n != "" {
		d.check("there's a similar name in that folder: %s", n)
		d.advise("is it a typo for %s?", n)
	}
	return d
}

func system(t *Target, r *Result) *Diagnosis {
	switch {
	case regexp.MustCompile(`(?i)ENOSPC|no space left|not enough space on the disk`).MatchString(r.out):
		return &Diagnosis{Cause: "the disk is full", Advice: []string{"free some space, then run it again"}}
	case regexp.MustCompile(`(?i)permission denied|EACCES|EPERM|access is denied|WinError 5\b`).MatchString(r.out):
		d := &Diagnosis{Cause: "the system refused access to a file"}
		if m := find(`(?i)(?:EACCES|EPERM)[^\n']*'([^']+)'|Permission denied: '([^']+)'|open ([^\n:]+): permission`, r.out); m != nil {
			f := m[1] + m[2] + m[3]
			d.Cause += ": " + f
			tracePathToEnv(d, f)
			if st, err := os.Stat(f); err == nil {
				if st.IsDir() {
					d.check("that's a folder, not a file")
				} else {
					d.check("its permissions are %s", st.Mode())
				}
			}
		}
		d.advise("another program may have it open, or your user may not own it")
		return d
	case strings.Contains(r.state, "killed"), r.exit == 137:
		return &Diagnosis{Cause: "the system killed the program, which nearly always means it used too much memory"}
	}
	return nil
}
