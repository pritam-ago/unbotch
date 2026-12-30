package rules

import (
	"path/filepath"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// newInNode are functions and globals with the Node version that brought them, checked against
// Node's own release notes.
var newInNode = map[string]string{"getTextInfo": "24", "getWeekInfo": "24", "Promise.try": "24", "RegExp.escape": "24", "Error.isError": "24", "URLPattern": "24",
	"Uint8Array.fromBase64": "25", "Promise.withResolvers": "22", "Array.fromAsync": "22", "Object.groupBy": "21", "Map.groupBy": "21",
	"toSorted": "20", "toReversed": "20", "toSpliced": "20", "structuredClone": "17"}

func init() {
	for l, s := range map[string][]says{
		"java": {
			{re: rx(`java\.awt\.HeadlessException`), say: "the program opens a window, and there's no screen here for it", try: "on a server or in CI, give it a pretend one: xvfb-run -a, in front of the command (it's in the xvfb package)"},
			{re: rx(`(?:The following artifacts could not be resolved: |Failed to collect dependencies at |Failed to read artifact descriptor for )([\w.-]+):([\w.-]+):(?:jar|pom|war)(?::[\w.-]+)?:([\w.-]+)`), say: "Maven can't find ${2} ${3}", fix: fixMavenArtifact},
		},
		"dotnet": {
			{re: rx(`Framework: 'Microsoft\.WindowsDesktop\.App', version '([\d.]+)[^']*'`), say: "the program is made with WPF or Windows Forms, whose runtime isn't here", try: "it runs only on Windows, with the .NET Desktop Runtime ${1}"},
			{re: rx(`error NU1201: Project (\S+) is not compatible with (\S+) [^\n]*? supports?: (\S+)`), say: "${1} is built for ${3}, and a project that targets ${2} can't use it", try: "make the TargetFramework in one of the two project files fit the other: a project can use one built for the same .NET or an older one, or for netstandard"},
			{re: rx(`The process cannot access the file '([^']+)' because it is being used by another process`), say: "another program is using ${1}", try: "often it's this same app still running, or a second build at the same time: stop the other one and run it again"},
			{re: rx(`error CS0006: Metadata file '(?:[^']*[/\\])?([^'/\\]+)' could not be found`), say: "${1}, which another project here makes, hasn't been built", try: "its own build failed or was skipped: look for an earlier error, or build that project first with dotnet build. If two builds ran at once, run it again"},
		},
		"python": {
			{re: rx(`The Werkzeug web server is not designed to run in production`), say: "Flask-SocketIO won't use Flask's development server here: it wants a real one when it isn't run from a terminal, or debug is off", try: "install eventlet or gevent-websocket, and it uses that. Only on your own machine: socketio.run(app, allow_unsafe_werkzeug=True)"},
			{re: rx(`(?s)\b_execute_child\b.*FileNotFoundError: \[Errno 2\] No such file or directory: '([\w.-]+)'`), say: "it tried to start ${1}, which isn't installed, or isn't on your PATH", fix: showTool},
		},
		"php": {
			{re: rx(`SQLSTATE\[HY000\] \[1045\] Access denied for user[^']*'([^']+)'`), say: "MySQL didn't accept the password for ${1}", try: "the user and password come from the project's settings (.env, or phpunit.xml for tests): make them match a user your MySQL has"},
		},
		"rust": {
			{re: rx(`error: the following required arguments were not provided:\n\s*(\S[^\n]*(?:\n  \S[^\n]*)*)`), say: "it wants arguments that weren't given: ${1}", try: "add them after the command. --help lists what it takes. With cargo or npm they go after --"},
			{re: rx("error: `cargo run` could not determine which binary to run[^\\n]*\\n(?:error: )?available binaries: ([\\w-]+)([^\\n]*)"), say: "the project has several programs, and cargo run doesn't know which: ${1}${2}", try: "name one: cargo run --bin ${1}. Or set default-run in Cargo.toml"},
			{re: rx("error: target `([^`]+)` in package `[^`]+` requires the features: `([^`]+)`"), say: "the program ${1} is built only with the feature ${2}", fix: addFeatures},
			{re: rx("Could not find `protoc`"), say: "protoc, the Protocol Buffers compiler, isn't installed, and a crate's build needs it", fix: showProtobuf},
			{re: rx("Unable to find libclang"), say: "a crate's build needs libclang, which isn't installed", try: "Debian and Ubuntu: sudo apt install libclang-dev. macOS: xcode-select --install. Windows: install LLVM, and set LIBCLANG_PATH to its bin folder"},
			{re: rx("is `cmake` not installed\\?"), say: "a crate's build needs CMake, which isn't installed", try: "Debian and Ubuntu: sudo apt install cmake. macOS: brew install cmake. Windows: https://cmake.org/download"},
			{re: rx(`The system library \x60([^\x60]+)\x60 required by crate \x60([^\x60]+)\x60 was not found`), say: "the crate ${2} needs the library ${1}, which isn't installed", fix: showLib},
		},
		"node": {
			{re: rx(`"(before|after) (each|all)" hook[^\n]*\n\s+Error: Timeout of (\d+)ms exceeded`), say: "the tests' \"${1} ${2}\" step didn't finish in ${3} ms, so no test ran", try: "it usually waits for something the tests need, like a database or Redis: start that first. If it's only slow, raise mocha's --timeout"},
			{re: rx(`(?s)node_modules/(@types/[\w.-]+)/[^\n]*\n\s*(?:error )?TS(?:1005|1109|1110|1128|1139|1144)\b|node_modules/(@types/[\w.-]+)/[^\n]*error TS(?:1005|1109|1110|1128|1139|1144)\b`), say: "the project's TypeScript is too old for the ${1}${2} it has, which uses newer syntax", try: "update typescript, or keep ${1}${2} at a version from the time of this TypeScript. \"skipLibCheck\": true doesn't help with syntax"},
		},
		"ocaml": {
			{re: rx(`(?m)^Error: Library "([\w.-]+)" not found\.`), say: "the OCaml library ${1} isn't installed", try: "opam install . --deps-only gets all the project needs, or: opam install ${1}"},
		},
		"any": {
			{re: rx(`error: the following arguments are required: ([^\n]+)`), say: "it wants arguments that weren't given: ${1}", try: "add them after the command. --help lists what it takes"},
			{re: rx(`undefined function erl_syntax:`), say: "this Erlang doesn't have its syntax_tools part", try: "Debian and Ubuntu ship Erlang in pieces: sudo apt install erlang-syntax-tools, or all of it with erlang"},
		},
	} {
		langSays[l] = append(langSays[l], s...)
	}
	langSays["elixir"] = append([]says{langSays["any"][len(langSays["any"])-1]}, langSays["elixir"]...)
	// Before the plainer rules for the same tools.
	langSays["dotnet"] = append(langSays["dotnet"][len(langSays["dotnet"])-4:], langSays["dotnet"][:len(langSays["dotnet"])-4]...)
}

func showTool(t *Target, m []string, d *checks.Diagnosis) {
	if how := ToolInstall(m[1], libOS); how != "" {
		d.Advise("to install it: %s", how)
	} else if _, pip := pipPrograms[m[1]]; pip {
		d.Advise("it's a Python package: pip install %s, in the project's virtual environment. If it is there, activate the environment, so that programs started from Python find it too", m[1])
	} else {
		d.Advise("install %s, or start it by its full path", m[1])
	}
}

var pipPrograms = map[string]bool{"uvicorn": true, "gunicorn": true, "flask": true, "celery": true, "pytest": true, "alembic": true, "streamlit": true, "black": true, "ruff": true, "mypy": true, "jupyter": true}

func addFeatures(t *Target, m []string, d *checks.Diagnosis) {
	f := strings.ReplaceAll(strings.ReplaceAll(m[2], "`", ""), " ", "")
	d.Advise("add --features %s to the cargo command, or run another program with --bin", f)
}

func showProtobuf(t *Target, m []string, d *checks.Diagnosis) {
	switch libOS {
	case "darwin":
		d.Advise("brew install protobuf")
	case "windows":
		d.Advise("winget install protobuf, then open a new terminal")
	default:
		d.Advise("install it (Debian and Ubuntu: sudo apt install protobuf-compiler)")
	}
}

func showLib(t *Target, m []string, d *checks.Diagnosis) {
	if how := installLib(m[1], libOS); how != "" {
		d.Advise("%s", how)
	}
}

// newFunction: a package or the project uses a function this Node is too old for.
func newFunction(t *Target, r *Result) *checks.Diagnosis {
	for _, m := range rx(`((?:\w+\.)?(\w+)) is not (?:a function|defined)`).FindAllStringSubmatch(r.Out, -1) {
		name, v := m[1], newInNode[m[1]]
		if v == "" {
			name, v = m[2], newInNode[m[2]]
		}
		if v == "" {
			continue
		}
		d := &checks.Diagnosis{Cause: "this Node is too old: " + name + " came with Node " + v}
		if have := nodeVersionNow(); have != "" {
			d.Check("this is Node %s", have)
		}
		d.Advise("use Node %s or newer: nvm install %s, or https://nodejs.org", v, v)
		return d
	}
	return nil
}

// wantsCommand: a command line tool, run with nothing after it, printed its help and stopped.
func wantsCommand(t *Target, r *Result) *checks.Diagnosis {
	if d := usageLines(r); d != nil {
		return d
	}
	m := checks.Find(`(?im)^usage: (\S+)[^\n]*(?:<COMMAND>|\[command\]|<command>)[^\n]*$`, r.Out)
	list := checks.Find(`(?im)^(?:available )?commands:\n((?:[ \t]+\S[^\n]*\n)+)`, r.Out)
	if m == nil || list == nil {
		return nil
	}
	var names []string
	for _, c := range rx(`(?m)^[ \t]{1,4}([a-z][\w-]*)`).FindAllStringSubmatch(list[1], -1) {
		if c[1] != "help" && len(names) < 6 {
			names = append(names, c[1])
		}
	}
	if len(names) == 0 {
		return nil
	}
	d := &checks.Diagnosis{Cause: filepath.Base(m[1]) + " is a command line tool, and it wants a command: " + strings.Join(names, ", ")}
	d.Advise("add one after the command you ran. With cargo or npm it goes after --")
	return d
}

// usageLines: the help lists its commands as whole lines, "tool build [--root <dir>]".
func usageLines(r *Result) *checks.Diagnosis {
	if m := checks.Find(`(?im)^usage: (\S+) ([a-z][\w-]*(?:\|[a-z][\w-]*)+)\s*$`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: filepath.Base(m[1]) + " is a command line tool, and it wants a command: " + strings.ReplaceAll(m[2], "|", ", ")}
		d.Advise("add one after the command you ran. With cargo or npm it goes after --")
		return d
	}
	if m := checks.Find(`(?im)^(?:\d{4}/\S+ \S+ )?usage: (?:node |python3? )?(\S+) ((?:<[^>\n]+> ?)+)$`, r.Out); m != nil && !rx(`(?i)<(?:sub)?command`).MatchString(m[2]) {
		d := &checks.Diagnosis{Cause: filepath.Base(m[1]) + " needs to be given " + strings.TrimSpace(m[2])}
		d.Advise("add them after the command. With npm they go after --")
		return d
	}
	m := checks.Find(`(?im)^usage:[ \t]*\n((?:[ \t]+\S[^\n]*\n){2,})`, r.Out)
	if m == nil {
		return nil
	}
	tool, names := "", []string{}
	for _, l := range strings.Split(strings.TrimRight(m[1], "\n"), "\n") {
		w := strings.Fields(l)
		if tool == "" {
			tool = w[0]
		}
		if w[0] != tool || len(w) < 2 || !rx(`^[a-z][\w-]*$`).MatchString(w[1]) {
			return nil
		}
		if w[1] != "help" && !checks.Contains(names, w[1]) {
			names = append(names, w[1])
		}
	}
	if len(names) < 2 {
		return nil
	}
	d := &checks.Diagnosis{Cause: filepath.Base(tool) + " is a command line tool, and it wants a command: " + strings.Join(names, ", ")}
	d.Advise("add one after the command you ran")
	return d
}
