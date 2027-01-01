// Package rules reads a failed program's output and works out why it failed. A rule takes the Target that
// ran and its Result, and returns a Diagnosis, or nil when the error isn't its business.
package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// Each rule was written from real error text, which its test repeats: more_rules_test.go has most.
type rule func(t *Target, r *Result) *checks.Diagnosis

// Diagnose works out why the program stopped. See crash.go for how the error it stopped on is
// told from one it only mentioned.
func Diagnose(t *Target, r *Result) *checks.Diagnosis {
	d := findCause(t, r)
	if d == nil {
		return unknown(t, r)
	}
	for _, c := range programSuggests(r.Out) {
		if ranAlready(c, t.Cmd) {
			continue // "`npm ci` can only install packages when ..." names what failed: it's not advice
		}
		d.Advise("the program itself suggests: %s%s", c, dockerCost(c))
	}
	if d.File == "" {
		d.File, d.Line = Where(t, r)
	}
	if pkg, dir := outsideModule(r.Out); pkg != "" && (t.Lang == "node" || t.Lang == "") {
		d.Check("Node loaded %s from %s, outside this project. A stray node_modules there can hide a missing install", pkg, dir)
	}
	// A cause that isn't certain, or that nothing on this machine was checked for: ask first.
	if d.Likely || len(d.Checks) == 0 {
		for i := range d.Fixes {
			d.Fixes[i].Safe = false
		}
	}
	return d
}

// firstMatch is what the first rule that knows the error in r says, or nil.
func firstMatch(t *Target, r *Result) *checks.Diagnosis {
	rules := []rule{notFound, watchLimit, wrongManager, npmScriptRule, nodeTooOld, portRule, envFileRule, envRule, mongooseUndefinedRule, composeNameRule, patternRules, ipv6Local, refused, dbRules, netRules, dockerRules, infraRules, plainRules}
	switch t.Lang {
	case "python":
		rules = append(rules, moreLangs("python"), pipClash, pyo3TooOld, tooOldForPython, pythonSetup, pythonMore, pythonRules)
	case "node":
		rules = append(rules, newFunction, nodeMore, moreLangs("node"), installRule, installOutput, resolveRules, tsImport, nodeRules)
	case "go":
		rules = append(rules, goMore, goRules)
	case "java":
		rules = append(rules, springRules, moreLangs("java", "kotlin", "scala"), javaMore, javaRules)
	case "elixir", "dart", "swift", "zig", "haskell", "perl", "lua", "r":
		rules = append(rules, moreLangs(t.Lang))
	case "kotlin", "scala", "clojure": // on the JVM: Java's own errors too
		rules = append(rules, moreLangs(t.Lang), javaMore, javaRules)
	case "c":
		rules = append(rules, cBuild, cRules)
	case "rust":
		rules = append(rules, moreLangs("rust"), rustSetup, rustRules)
	case "ruby":
		rules = append(rules, rubyRules)
	case "php":
		rules = append(rules, moreLangs("php"), phpRules)
	case "dotnet":
		rules = append(rules, moreLangs("dotnet"), dotnetRules)
	default: // unknown command: let each language have a look
		rules = append(rules, moreLangs(moreLangOrder...), dotnetRules, rubyRules, phpRules, newFunction, pipClash, pyo3TooOld, tooOldForPython, pythonSetup, pythonMore, pythonRules, nodeMore, installOutput, resolveRules, tsImport, nodeRules, goMore, goRules, springRules, javaMore, javaRules, rustSetup, rustRules, cBuild, cRules)
	}
	rules = append(rules, missingFile, moreLangs("any"), wantsCommand, system)
	for _, f := range rules {
		d := f(t, r)
		if d == nil {
			continue
		}
		if d.Echo { // it only repeats the program's own error: a rule for its tool says more
			if more := saysMore(t, r); more != nil {
				return more
			}
		} else if ownWords.MatchString(d.Cause) {
			if test := testsFailed(t, r); test != nil {
				return test
			}
		}
		if onlyRepeats(d) {
			d.Cause, d.Echo = "the program stopped with its own error: "+d.Cause, true
		}
		return d
	}
	return saysMore(t, r)
}

// crashLine is a cause that is only the line a language prints for a crash.
var crashLine = regexp.MustCompile(`^(?:panic: |[\w:\\]*(?:Error|Exception)(?:: |$))`)

// onlyRepeats says whether d is a crash's own line and nothing more: no rule knew the error.
func onlyRepeats(d *checks.Diagnosis) bool {
	return crashLine.MatchString(d.Cause) && len(d.Advice) == 0 && len(d.Fixes) == 0
}

// saysMore are the rules for what test runners, type checkers, bundlers and settings checkers
// report. They come last: when a test fails because a package is missing, that's the cause.
func saysMore(t *Target, r *Result) *checks.Diagnosis {
	for _, f := range []rule{settingsRule, ownScriptLoop, bundlerCantResolve, tsErrors, failedOutsideTests, testsFailed, taskFailed} {
		if d := f(t, r); d != nil {
			return d
		}
	}
	return nil
}

func unknown(t *Target, r *Result) *checks.Diagnosis {
	d := &checks.Diagnosis{Cause: "I don't recognise this error, so I won't guess"}
	d.File, d.Line = Where(t, r)
	if d.File != "" {
		d.Advise("start at the marked line, it's the last place your own code was running")
	} else {
		d.Advise("exit status was %d. The program's own output above is the best clue", r.Exit)
	}
	return d
}

// Where finds the most relevant line of the user's own code in the output.
func Where(t *Target, r *Result) (string, int) {
	if r.Py != nil && checks.UserFile(r.Py.File) {
		return r.Py.File, r.Py.Line
	}
	type pat struct {
		re   string
		last bool // innermost frame is printed last
	}
	pats := map[string][]pat{
		"python": {{`File "([^"]+)", line (\d+)`, true}},
		"node":   {{`(?m)^(?:file://)?(/[^\s:]+|[A-Za-z]:[\\/][^\s:]+|/[A-Za-z]:/[^\s:]+):(\d+)$`, false}, {`\(?(?:file://)?((?:/|[A-Za-z]:[\\/])[^():\n]+):(\d+):\d+\)?`, false}},
		"go":     {{`(?m)^\s*((?:[A-Za-z]:)?[^\s:]+\.go):(\d+)`, false}},
		"java":   {{`(?m)^((?:[A-Za-z]:)?[^\s:]+\.java):(\d+): error`, false}, {`\(([\w$]+\.(?:java|kt|scala|clj)):(\d+)\)`, false}},
		"c":      {{`(?m)^((?:[A-Za-z]:)?[^\s:]+\.\w+):(\d+):\d+: (?:fatal )?error`, false}},
		"rust":   {{`--> ([^\s:]+):(\d+)`, false}, {`panicked at ([^\s:]+):(\d+)`, false}},
	}
	langs := []string{t.Lang}
	if t.Lang == "" {
		langs = []string{"python", "node", "go", "java", "rust", "c"}
	}
	for _, l := range langs {
		for _, p := range pats[l] {
			ms := regexp.MustCompile(p.re).FindAllStringSubmatch(r.Out, -1)
			for i := range ms {
				m := ms[i]
				if p.last {
					m = ms[len(ms)-1-i]
				}
				f := m[1]
				if l == "java" && !checks.Exists(f) {
					f = checks.FindFile(f)
				}
				if runtime.GOOS == "windows" {
					f = regexp.MustCompile(`^/([A-Za-z]:)`).ReplaceAllString(f, "$1")
				}
				if checks.UserFile(f) {
					n, _ := strconv.Atoi(m[2])
					return f, n
				}
			}
		}
	}
	return "", 0
}

func SrcLine(f string, n int) string {
	if l := checks.ReadLines(f); n > 0 && n <= len(l) {
		return strings.TrimSpace(l[n-1])
	}
	return ""
}

// ---- rules for every language ----

func notFound(t *Target, r *Result) *checks.Diagnosis {
	if r.StartErr == nil {
		return nil
	}
	name := t.Cmd[0]
	d := &checks.Diagnosis{Cause: fmt.Sprintf("the command %q couldn't be started", name)}
	if checks.Lookable(name) != "" {
		d.Check("it exists at %s, but the system refused to run it: %v", checks.Lookable(name), r.StartErr)
		return d
	}
	d.Cause = fmt.Sprintf("%q isn't installed, or isn't on your PATH", name)
	d.Check("looked in every PATH folder and didn't find it")
	if n := checks.ToolName(name); strings.HasPrefix(n, "python") && checks.Has(checks.Python()) {
		p := checks.Python()
		d.Fixes = append(d.Fixes, checks.Fix{Desc: "use " + p + " instead", Safe: true, Apply: func() error { t.Cmd[0] = p; return nil }})
	} else if n == "make" && runtime.GOOS == "windows" {
		d.Advise("install it with: winget install ezwinports.make   (Makefiles written for Linux may still need Git Bash)")
	} else if n == "mvn" || n == "gradle" || n == "java" || n == "go" || n == "node" || n == "gcc" || n == "g++" || n == "rustc" {
		d.Advise("install %s, then open a new terminal so PATH is refreshed", n)
	} else if checks.Contains(managers, n) {
		offerManager(d, n)
	} else if missingPyTool(t, d, n) {
		return d
	} else if g := PyManagerInstall(n); g.Ready() {
		d.Fixes = []checks.Fix{{Desc: "install " + n + ": " + g.String(), Does: "installs " + n + " for every project on this computer", Apply: func() error { return g.Run(n) }}}
	} else if how := ToolInstall(n, runtime.GOOS); how != "" {
		for _, l := range []struct{ file, tool string }{{"uv.lock", "uv"}, {"poetry.lock", "poetry"}, {"Pipfile", "pipenv"}} {
			if l.tool == n && checks.Exists(l.file) {
				d.Check("this project has %s, so it's installed with %s", l.file, n)
			}
		}
		d.Advise("to install it: %s", how)
	} else if c := closestTool(n); c != "" && checks.Has(c) {
		// nmp, pyhton, ndoe: a typo for a tool that is installed.
		d.Check("%s is installed: a typo?", c)
		d.Fixes = append(d.Fixes, checks.Fix{Desc: "run it with " + c, Safe: true, Keep: "type " + c,
			Apply: func() error { t.Cmd[0] = c; return nil }})
	}
	return d
}

// closestTool is the common tool n is a typo for: one letter off, or two letters swapped.
func closestTool(n string) string {
	if checks.Contains(commonTools, n) {
		return "" // it's spelled right: pnpm isn't a typo of npm
	}
	if c := checks.Closest(n, commonTools); c != "" {
		return c
	}
	for _, c := range commonTools {
		if len(c) != len(n) {
			continue
		}
		for i := 0; i+1 < len(n); i++ {
			if n[:i]+string(n[i+1])+string(n[i])+n[i+2:] == c {
				return c
			}
		}
	}
	return ""
}

// commonTools are the commands people type most when starting a project, for spotting a typo.
var commonTools = []string{"npm", "npx", "node", "yarn", "pnpm", "bun", "python", "python3", "pip", "pip3", "go", "java",
	"javac", "mvn", "gradle", "cargo", "deno", "uvicorn", "flask", "git", "docker"}

// ReadsPort matches code that reads the PORT variable.
var ReadsPort = regexp.MustCompile(`process\.env\.PORT\b|process\.env\[["']PORT["']\]|(?:Getenv|LookupEnv|getenv|environ\.get|get)\(\s*["']PORT["']|environ\[["']PORT["']\]|` +
	`\b(?i:(?:get|lookup|must|read|load|default)\w*env|env)\w*\(\s*["']PORT["']|\benv(?:config)?:"PORT[",]`)

func portRule(t *Target, r *Result) *checks.Diagnosis {
	if !regexp.MustCompile(`(?i)EADDRINUSE|address already in use|already running on port \d+|port \d+ (?:(is|was) )?(already )?in use|only one usage of each socket|forbidden by its access permissions|WinError 100(48|13)|\bEACCES\b.*:\d+|listen tcp.*(bind|permission)|BindException|port is already allocated|Failed to create server socket \(|A server is already running on port`).MatchString(r.Out) {
		return nil
	}
	port := 0
	for _, re := range []string{`Failed to create server socket [^\n]*port = (\d{2,5})`, `(?i)EADDRINUSE[^\n]*?:(\d{2,5})\b`, `EACCES[^\n]*?:(\d{2,5})\b`, `listen tcp[^\n]*?:(\d{2,5}): bind`, `Bind for [^\s]*?:(\d{2,5}) failed`,
		`(?i)Failed to listen on \S+?:(\d{2,5}) `, `(?i)port (\d{2,5}) (?:is|was|already) `, `(?i)already running on port (\d{2,5})`, `(?i)in use[^\n]*?:(\d{2,5})\b`, `(?i):(\d{2,5})[^\n]*in use`, `\('[^']*', (\d{2,5})\)`} {
		if m := checks.Find(re, r.Out); m != nil {
			port, _ = strconv.Atoi(m[1])
			break
		}
	}
	if port == 0 { // Python and Java don't say which port: read it from the source
		if _, _, m := checks.GrepLang(regexp.MustCompile(`(?i)(?:port\s*[=:]\s*|ServerSocket\(\s*|bind\(\(\s*["'][^"']*["']\s*,\s*|listen\(\s*)(\d{2,5})\b`), t.Lang); m != nil {
			port, _ = strconv.Atoi(m[1])
		}
	}
	if port == 0 {
		return &checks.Diagnosis{Cause: "the port this program wants is already in use, but the error doesn't say which one",
			Advice: []string{"check it with: unbotch port <number>"}}
	}
	d := checks.ExplainPort(port, t.progNames())
	if a := accessRefused(r.Out, runtime.GOOS); a != nil && d.Ok { // nobody holds it: the system said no
		return portFixes(t, port, a)
	}
	if d.Ok {
		d.Ok = false
		d.Cause = fmt.Sprintf("the error says port %d was taken, but it's free on this machine now", port)
		// What held it isn't known, so running again is offered, not done under -y.
		d.Fixes = []checks.Fix{{Desc: "run it again: the port is free", Apply: func() error { return nil }}}
		return d
	}
	return portFixes(t, port, d)
}

// BusyPort explains a port the program wanted that another program holds, or returns nil
// when the port is free. The watcher uses it for a program that says it listens but doesn't.
func BusyPort(t *Target, port int) *checks.Diagnosis {
	d := checks.ExplainPort(port, t.progNames())
	if d.Ok {
		return nil
	}
	return portFixes(t, port, d)
}

// portFixes adds, to a busy port's explanation, running on another one when the code reads PORT.
func portFixes(t *Target, port int, d *checks.Diagnosis) *checks.Diagnosis {
	if where, how := fixedPort(t, port); where != "" {
		d.Check("%s sets the port itself (%s), so the PORT variable wouldn't move it", where, how)
		d.Advise("to use another port, change it there")
		return d
	}
	// Only offer another port if the program really reads PORT.
	if f, n, _ := checks.GrepLang(ReadsPort, t.Lang); f != "" {
		if free := checks.FreePort(port); free > 0 {
			d.Check("your code reads the PORT variable (%s:%d)", f, n)
			move := checks.Fix{Desc: fmt.Sprintf("run on port %d instead", free), Safe: true,
				Keep:  "stop whatever holds the port, or set PORT yourself",
				Apply: func() error { t.setEnv("PORT", strconv.Itoa(free)); return nil }}
			if m := checks.PortMentions(port, f); len(m) > 0 { // a frontend proxy, say, would lose the server
				d.Check("other files mention port %d too: %s. They'd still point at the old port", port, strings.Join(m, ", "))
				move.Safe = false
			}
			d.Fixes = append([]checks.Fix{move}, d.Fixes...) // it changes nothing outside this run, so it goes first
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

func (t *Target) HasEnv(k string) bool {
	for _, e := range t.Env {
		if strings.HasPrefix(e, k+"=") {
			return true
		}
	}
	_, ok := os.LookupEnv(k)
	return ok
}

var EnvName = regexp.MustCompile(`\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b|\b[A-Z]{4,}\b`)

// MissingHint marks a line that says something is missing. watch uses it too.
var MissingHint = regexp.MustCompile(`(?i)not set|\bunset\b|isn't set|missing|required|undefined|must be|is empty|not configured|not found|not defined|no such`)

func envRule(t *Target, r *Result) *checks.Diagnosis {
	if r.building {
		return nil
	}
	name := ""
	// Python: KeyError coming from os.environ
	if m := checks.Find(`KeyError: '(\w+)'`, r.Out); m != nil && regexp.MustCompile(`\benviron\b`).MatchString(r.Out) {
		name = m[1]
	}
	env := checks.ParseEnvFile(".env")
	for _, l := range strings.Split(r.Out, "\n") {
		if name != "" {
			break
		}
		if !MissingHint.MatchString(l) {
			continue
		}
		for _, w := range EnvName.FindAllString(l, -1) {
			if t.HasEnv(w) {
				continue
			}
			_, inFile := env[w]
			if !inFile { // must be used as a variable in the source, else it's just a loud word
				inFile = r.usedInCode(w)
			}
			if inFile {
				name = w
				break
			}
		}
	}
	if name == "" || t.HasEnv(name) {
		return nil
	}
	return missingEnv(t, name)
}

// missingEnv says a setting isn't set, and where its value could come from: a .env nothing
// loaded, a sample, or the command line.
func missingEnv(t *Target, name string) *checks.Diagnosis {
	env := checks.ParseEnvFile(".env")
	d := &checks.Diagnosis{Cause: "the environment variable " + name + " isn't set"}
	if f, n, _ := checks.Grep(regexp.MustCompile(`["'.]` + name + `\b`)); f != "" {
		d.File, d.Line = f, n
	}
	if v, ok := env[name]; ok && v != "" {
		var keys []string
		for k := range env {
			if !t.HasEnv(k) {
				keys = append(keys, k)
			}
		}
		d.Check("%s is in your .env file, but nothing loaded that file", name)
		d.Fixes = []checks.Fix{{Desc: fmt.Sprintf("load .env for this run (%d variables)", len(keys)), Safe: true,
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
		d.Check("your .env has %s, but its value is empty", name)
		d.Advise("fill in %s in .env", name)
		return d
	}
	for _, s := range EnvSamplesNear(".") {
		if _, ok := checks.ParseEnvFile(s.Sample)[name]; !ok {
			continue
		}
		smp, tgt := RelSlash(".", s.Sample), RelSlash(".", s.Target)
		if checks.Exists(s.Target) {
			d.Check("%s lists it, but your %s doesn't have a value", smp, tgt)
			d.Advise("copy %s from %s to %s and fill it in", name, smp, tgt)
			return d
		}
		d.Check("%s lists it, and there's no %s", smp, tgt)
		d.Fixes = []checks.Fix{createEnvFix(".", s)}
		d.Advise("then fill in %s in %s", name, tgt)
		return d
	}
	d.Check("it isn't in a .env file here either")
	d.Advise("run it like this: unbotch %s=value %s", name, strings.Join(t.Cmd, " "))
	return d
}

// usedInCode says whether the project's code reads the environment variable name. It reads the
// whole project, so the answer is kept for the other rules and parts of the same output.
func (r *Result) usedInCode(name string) bool {
	used, ok := r.inCode[name]
	if !ok {
		f, _, _ := checks.Grep(regexp.MustCompile(`(?:env\.|env\[["']|[Ee]nv\(["']|environ\.get\(["']|environ\[["'])` + name + `\b`))
		used = f != ""
		if r.inCode != nil {
			r.inCode[name] = used
		}
	}
	return used
}

var portServices = map[string]string{"5432": "PostgreSQL", "3306": "MySQL", "6379": "Redis", "27017": "MongoDB",
	"5672": "RabbitMQ", "9092": "Kafka", "9200": "Elasticsearch", "11434": "Ollama", "2375": "Docker"}

func refused(t *Target, r *Result) *checks.Diagnosis {
	if !regexp.MustCompile(`(?i)ECONNREFUSED|connection refused|actively refused|WinError 10061|Can't create a connection to host`).MatchString(r.Out) {
		return nil
	}
	m := checks.Find(`(?i)(?:ECONNREFUSED|refused|dial tcp|connect(?:ion)? to|host)[^\n]*?((?:\d{1,3}\.){3}\d{1,3}|localhost|\[?::1\]?):(\d{2,5})`, r.Out)
	if m == nil { // Dart
		m = checks.Find(`Connection refused [^\n]*address = ([\w.:]+), port = (\d{2,5})`, r.Out)
	}
	if m == nil { // Laravel: Host: 127.0.0.1, Port: 3306. Ruby: for "127.0.0.1" port 5432
		m = checks.Find(`(?i)(?:Host: |for ")((?:\d{1,3}\.){3}\d{1,3}|localhost|::1)(?:, Port: |" port )(\d{2,5})`, r.Out)
	}
	if m == nil { // pg8000
		m = checks.Find(`connection to host (\S+) and port (\d{2,5})`, r.Out)
	}
	if m == nil {
		return &checks.Diagnosis{Cause: "it tried to connect to a server that isn't accepting connections",
			Advice: []string{"check the host and port in your config, and that the server is running"}}
	}
	addr := m[1] + ":" + m[2]
	what := "nothing"
	d := &checks.Diagnosis{Cause: "it couldn't connect to " + addr}
	if s := portServices[m[2]]; s != "" {
		d.Cause += " (" + s + "'s usual port)"
		what = s
	}
	if what == "nothing" {
		if p, err := strconv.Atoi(m[2]); err == nil {
			for _, n := range plan.FindNeeds(".", ".", nil, nil) {
				if !n.Remote && n.Port == p {
					what = plan.ServiceLabel(n.Service)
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
	if checks.Listening(addr) {
		d.Check("that port is accepting connections now, so the server may still have been starting")
		d.Fixes = []checks.Fix{{Desc: "run it again now that " + addr + " is up", Safe: true, Apply: func() error { return nil }}}
		return d
	}
	d.Check("I tried connecting too: refused, so no server is running there")
	for _, f := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		if checks.Exists(f) {
			d.Advise("%s is in this folder. If it runs this service: docker compose up -d --no-recreate (it starts containers that exist as they are)", f)
			return d
		}
	}
	if what != "nothing" {
		d.Advise("start %s, or point your app at the right address", what)
	} else {
		d.Advise("start that server first, or fix the address")
	}
	return d
}

func missingFile(t *Target, r *Result) *checks.Diagnosis {
	name := ""
	for _, re := range []string{`ENOENT: no such file or directory, \w+ '([^']+)'`, `No such file or directory: '([^']+)'`,
		`(?:open|\bstat) ([^\n:]+): (?:no such file|The system cannot find)`, `failed to (?:read|open|load) ([^\n:]+): No such file or directory \(os error 2\)`, `(?:FileNotFoundException|NoSuchFileException): ([^\n(]+)`,
		`Could not find (?:file|a part of the path) '([^']+)'`, // .NET
		`cannot find the (?:file|path) specified: '([^']+)'`,
		`\(File\.Error\) could not [a-z ]+"([^"]+)": no such file`, `Cannot open file, path = '([^']+)' \(OS Error: No such file`, // Elixir, Dart
		`: ([^\s:]+): openFile: does not exist`, `Can't open perl script "([^"]+)": No such file`, `cannot open file '([^']+)': No such file`, // Haskell, Perl, R
		`(?m)lua\S*: cannot open (\S+)$`, `No such file or directory @ \w+ - ([^\n(]+?) \(Errno::ENOENT\)`} {
		if m := checks.Find(re, r.Out); m != nil {
			name = strings.TrimSpace(m[1])
			break
		}
	}
	if name == "" {
		return nil
	}
	name = strings.ReplaceAll(name, `\\`, `\`)
	// The project's own file, missing from the folder it runs in: run from the wrong folder.
	if base, here := filepath.Base(name), inThisFolder(name); here && (base == "package.json" || base == "manage.py" || base == "go.mod") {
		return wrongFolder(name)
	}
	d := &checks.Diagnosis{Cause: "it tried to open a file that doesn't exist: " + name}
	plan.TracePathToEnv(d, name)
	wd, _ := os.Getwd()
	if checks.Exists(name) {
		d.Check("it exists now, so something may create it later than your program reads it")
		return d
	}
	if !filepath.IsAbs(name) {
		d.Check("relative paths start from the folder you run in: %s", wd)
	}
	if f := checks.FindFile(filepath.Base(name)); f != "" {
		d.Check("a file with that name is at %s", f)
		d.Advise("change the path in your code to %q, or build it from the source file's own folder", filepath.ToSlash(f))
	} else if dir := filepath.Dir(name); !checks.Exists(dir) {
		d.Check("the folder %s doesn't exist either", dir)
	} else if n := checks.Closest(filepath.Base(name), checks.FileNames(dir)); n != "" {
		d.Check("there's a similar name in that folder: %s", n)
		d.Advise("is it a typo for %s?", n)
	}
	return d
}

// inThisFolder says whether path names a file directly in the folder unbotch runs in.
func inThisFolder(path string) bool {
	wd, _ := os.Getwd()
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	a, _ := filepath.EvalSymlinks(filepath.Dir(abs))
	b, _ := filepath.EvalSymlinks(wd)
	return a != "" && a == b
}

// wrongFolder: npm (or another tool) was run in a folder above the project, which has no
// package.json of its own: a project cloned into a subfolder, or a repo with client/ and server/.
func wrongFolder(name string) *checks.Diagnosis {
	file := filepath.Base(name)
	d := &checks.Diagnosis{Cause: "there's no " + file + " in this folder: the command has to run in the project's own folder"}
	var found []string
	for _, f := range checks.FindFiles(file, 3) {
		found = append(found, filepath.ToSlash(filepath.Dir(f)))
	}
	switch len(found) {
	case 0:
		d.Advise("cd into the folder that has %s, then run it again", file)
	case 1:
		d.Check("%s is in %s/", file, found[0])
		d.Advise("cd %s, then run it again", filepath.FromSlash(found[0]))
	default:
		d.Check("%s is in %s", file, strings.Join(found, ", "))
		d.Advise("cd into the one you want to run, then run it again; unbotch up starts them all")
	}
	return d
}

// watchLimitText is Linux's cap on watched files (inotify) as Node, chokidar, webpack and Python's
// watchdog report it. Node says ENOSPC, the same code as a full disk, so it must be read first.
var watchLimitText = regexp.MustCompile(`System limit for number of file watchers reached|inotify watch limit reached|ENOSPC\b[^\n]*\bwatch '|\bwatch \S+ ENOSPC\b`)

// watchLimit: a dev server that watches a big project runs out of Linux's file watchers. Node's
// watchers (chokidar, used by Vite and nodemon, and webpack's watchpack, used by Next.js) can poll
// instead, which needs no watchers.
func watchLimit(t *Target, r *Result) *checks.Diagnosis {
	if !watchLimitText.MatchString(r.Out) {
		return nil
	}
	d := &checks.Diagnosis{Cause: "Linux's limit on how many files one user can watch for changes was reached (ENOSPC here means that, not a full disk)"}
	if b, err := os.ReadFile("/proc/sys/fs/inotify/max_user_watches"); err == nil {
		d.Check("this machine allows %s watched files per user (fs.inotify.max_user_watches)", strings.TrimSpace(string(b)))
	}
	raise := "sudo sysctl fs.inotify.max_user_watches=524288, and to keep it after a restart: echo fs.inotify.max_user_watches=524288 | sudo tee /etc/sysctl.d/40-max-user-watches.conf"
	if t.Lang == "node" || regexp.MustCompile(`chokidar|[Ww]atchpack|FSWatcher|node:internal/fs/watchers`).MatchString(r.Out) {
		d.Fixes = []checks.Fix{{Desc: "run with CHOKIDAR_USEPOLLING=true and WATCHPACK_POLLING=true, so the file watchers poll for changes instead (a little more CPU)",
			Safe: true, Keep: "raise the limit: " + raise,
			Apply: func() error {
				t.setEnv("CHOKIDAR_USEPOLLING", "true")
				t.setEnv("WATCHPACK_POLLING", "true")
				return nil
			}}}
	} else {
		d.Advise("raise the limit: %s", raise)
	}
	d.Advise("a watcher that skips node_modules, .venv and build folders needs far fewer")
	return d
}

func system(t *Target, r *Result) *checks.Diagnosis {
	if d := accessRefused(r.Out, runtime.GOOS); d != nil {
		return d
	}
	switch {
	case regexp.MustCompile(`(?i)\bENOSPC\b|no space left|not enough space on the disk`).MatchString(r.Out):
		return &checks.Diagnosis{Cause: "the disk is full", Advice: []string{"free some space, then run it again"}}
	case regexp.MustCompile(`(?i)permission denied|\bEACCES\b|\bEPERM\b|access is denied|WinError 5\b`).MatchString(r.Out):
		d := &checks.Diagnosis{Cause: "the system refused access to a file"}
		if m := checks.Find(`(?i)(?:EACCES|EPERM)[^\n']*'([^']+)'|Permission denied: '([^']+)'|(?:open|mkdir|create|remove|chmod|stat) ([^\n:]+): permission`, r.Out); m != nil {
			f := m[1] + m[2] + m[3]
			d.Cause += ": " + f
			plan.TracePathToEnv(d, f)
			if st, err := os.Stat(f); err == nil {
				if st.IsDir() {
					d.Check("that's a folder, not a file")
				} else {
					d.Check("its permissions are %s", st.Mode())
				}
			}
		}
		d.Advise("another program may have it open, or your user may not own it")
		return d
	case strings.Contains(r.State, "killed"), r.Exit == 137:
		return &checks.Diagnosis{Cause: "the system killed the program, which nearly always means it used too much memory"}
	}
	return nil
}
