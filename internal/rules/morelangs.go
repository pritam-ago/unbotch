package rules

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// Elixir, Dart, Kotlin, Scala, Swift, Zig, Haskell, Clojure, Perl, Lua and R. Most of their
// errors need only the right words, so each is a line in a table: what the tool prints, what it
// means, and what to do.

// says is one error. The groups named f and l in re are the file and line it's at; say and try
// use its groups as ${n}.
type says struct {
	re  *regexp.Regexp
	say string
	try string
	fix func(*Target, []string, *checks.Diagnosis) // adds what this machine or project shows
}

// frames find the lines of a crash in the user's own code, when the error itself has no place.
var frames = map[string]*regexp.Regexp{
	"elixir":  rx(`(?m)^\s+(?:\(\w+ [\d.]+\) )?(\S+\.exs?):(\d+): `),
	"dart":    rx(`(?m)^#\d+\s.*\((?:file://)?(/?[^():]+\.dart):(\d+):\d+\)`),
	"zig":     rx(`(?m)^(\S+\.zig):(\d+):\d+: 0x`),
	"haskell": rx(`called at (\S+\.hs):(\d+):\d+ in main:`),
	"scala":   rx(`\((\w+\.scala):(\d+)\)`),
	"kotlin":  rx(`\((\w+\.kt):(\d+)\)`),
	"lua":     rx(`(?m)^\s+(\S+\.lua):(\d+): in `),
}

const perlAt = ` at (?P<f>\S+) line (?P<l>\d+)`
const luaAt = `(?m)^(?:\S*lua\S*: )?(?P<f>[^\s:]+\.lua):(?P<l>\d+): `

// langSays has a table for each language; realbuilds.go adds to it.
var langSays = map[string][]says{
	"elixir": {
		{re: rx(`Mix requires the Hex package manager|Could not find an SCM for dependency`), say: "Hex, Elixir's package manager, isn't installed for this user", fix: fixHex},
		{re: rx(`You're trying to run :(\w+) on Elixir v([\d.]+)\S* but it has declared in its mix\.exs file it supports only Elixir ([^\n]+)`), say: "the project wants Elixir ${3}, and this is Elixir ${2}", try: "install that version beside this one: asdf and mise can switch per project"},
		{re: rx(`(?s)\(Mix\) (?:The task "[^"]+" could not be found\s+Note no mix\.exs|Could not find a Mix\.Project)`), say: "there's no mix.exs here, so mix has no project to work on", try: "go to the project's folder first"},
		{re: rx(`\(Mix\) The task "([^"]+)" could not be found`), say: "mix has no task called ${1}: it usually comes from one of the project's packages", try: "download them first: mix deps.get. Then check the task's spelling with mix help"},
		{re: rx(`(?m)^Unchecked dependencies for environment|\(Mix\) Can't continue due to errors on dependencies`), say: "the project's packages aren't downloaded, or don't match mix.lock", fix: fixDeps},
		{re: rx(`could not fetch environment variable "(\w+)" because it is not set`), say: "env:${1}"},
		{re: rx(`environment variable (\w+) is missing`), say: "env:${1}"},
		{re: rx(`function (\S+) is undefined \(module (\S+) is not available\)`), say: "there's no module ${2}, and the code calls ${1}", try: "check the module's name, or add the package that has it to mix.exs and run mix deps.get"},
		{re: rx(`function (\S+) is undefined or private`), say: "there's no public function ${1}", try: "check its name and how many arguments it takes: the number after / is that count"},
		{re: rx(`\(FunctionClauseError\) no function clause matching in (\S+)`), say: "${1} was called with something none of its clauses accept", try: "the message above lists the arguments it got: add a clause for them, or fix the caller"},
		{re: rx(`\(MatchError\) no match of right hand side value: ([^\n]*:enoent[^\n]*)`), say: "a match failed on ${1}: a file that isn't there", try: "check the file's path"},
		{re: rx(`\(MatchError\) no match of right hand side value: ([^\n]+)`), say: "a match with = failed: the value was ${1}", try: "use case or with to handle that value"},
		{re: rx(`\(KeyError\) key (\S+) not found in: ([^\n]{1,80})`), say: "the code asked a map for the key ${1}, which it doesn't have: ${2}", try: "map[:key] gives nil in its place; map.key and Map.fetch! stop"},
		{re: rx(`(?s)\(ArgumentError\) errors were found at the given arguments:\s+\* ([^\n]+)`), say: "a function got an argument it can't use: ${1}"},
		{re: rx(`\((?:TokenMissing|Syntax|MismatchedDelimiter)Error\)[^\n]* on (?P<f>\S+?):(?P<l>\d+):[\d:]*\s+error: (?P<m>[^\n]+)`), say: "Elixir can't read this file: ${m}"},
		{re: rx(`(?s)error: (?P<m>[^\n]+)\n.*?└─ (?P<f>\S+?):(?P<l>\d+)`), say: "it doesn't compile: ${m}"},
	},
	"dart": {
		{re: rx(`depends on flutter from sdk which doesn't exist|Flutter users should (?:use|run) .flutter pub`), say: "this is a Flutter project, and dart alone can't get its packages", try: "use flutter pub get, with Flutter from https://docs.flutter.dev/get-started/install"},
		{re: rx(`(?s)The current Dart SDK version is ([\d.]+)\.\s+Because (\S+) requires SDK version ([^,\n]+)`), say: "${2} wants Dart ${3}, and this is Dart ${1}", try: "update Dart (or Flutter, which brings its own), or an older release of ${2}"},
		{re: rx(`Because (\S+) depends on (\S+) [^\n]*which doesn't exist \(could not find package`), say: "pub.dev has no package called ${2}, which ${1} asks for", try: "check the name in pubspec.yaml"},
		{re: rx(`(?s)(Because [^\n]+)(?:\n[^\n]+){0,12}version solving failed`), say: "no set of versions fits every package in pubspec.yaml", try: "dart pub outdated shows which can move. The reasons are listed above, starting: ${1}"},
		{re: rx("Found no `pubspec.yaml` file"), say: "there's no pubspec.yaml here, so dart has no project to work on", try: "go to the project's folder first"},
		{re: rx(`Couldn't resolve the package '(\w+)' in`), say: "the package ${1} hasn't been downloaded", fix: fixPub},
		{re: rx(`Unhandled exception:\ntype '([^']+)' is not a subtype of type '([^']+)'`), say: "there's a ${1} where the code expects ${2}", try: "with JSON, a number can come as text, and a missing field as null: convert it, or check it first"},
		{re: rx(`Null check operator used on a null value`), say: "a value is null, and the code said with ! that it couldn't be", try: "check for null before the !, or find out why it has no value"},
		{re: rx(`(?m)^RangeError`), say: "the code asked for a position past the end of a list", try: "check its length first"},
		{re: rx(`NoSuchMethodError: Class '([^']+)' has no (?:instance )?(?:method|getter|setter) '([^']+)'`), say: "${1} has nothing called ${2}", try: "check the spelling and the value's type. On Null, the value was never set"},
		{re: rx(`Unhandled exception:\nFormatException: ([^\n]+)`), say: "some text isn't in the form the code expects: ${1}", try: "when it's JSON, print what came back: it may be an error page"},
		{re: rx(`(?m)^(?P<f>[^\s:]+\.dart):(?P<l>\d+):\d+: Error: (?P<m>[^\n]+)`), say: "it doesn't compile: ${m}"},
	},
	"kotlin": {
		{re: rx(`UninitializedPropertyAccessException: lateinit property (\w+) has not been initialized`), say: "${1} was read before anything was put in it (it's a lateinit)", try: "set it before this runs, or check ::${1}.isInitialized"},
		{re: rx(`(?mi)^(?:e: )?(?:file://)?(?P<f>\S+\.kts?):(?P<l>\d+):\d+:? (?:error: )?unresolved reference:? '?(?P<n>\w+)`), say: "there's nothing called ${n} here", try: "check the spelling and the import. If it's from a library, that has to be in the build file"},
		{re: rx(`(?m)^(?:e: )?(?:file://)?(?P<f>\S+\.kts?):(?P<l>\d+):\d+:? (?:error: )?[oO]nly safe \(\?\.\)`), say: "that value can be null, and Kotlin wants that handled", try: "use ?. to skip it when it's null, or ?: to give it a default"},
		{re: rx(`(?m)^e: (?:file://)?(?P<f>\S+\.kts?):(?P<l>\d+):\d+:? (?P<m>[^\n]+)`), say: "it doesn't compile: ${m}"},
		{re: rx(`(?m)^(?P<f>\S+\.kts?):(?P<l>\d+):\d+: error: (?P<m>[^\n]+)`), say: "it doesn't compile: ${m}"},
	},
	"scala": {
		{re: rx(`Neither build\.sbt nor a 'project' directory`), say: "there's no build.sbt here, so sbt has no project to work on", try: "go to the project's folder first"},
		{re: rx(`ResolveException: Error downloading (\S+)`), say: "sbt can't find the library ${1}", try: "check its name, version and Scala version in build.sbt: %% adds the Scala version to the name, % doesn't"},
		{re: rx(`NoSuchElementException: None\.get`), say: "an Option was empty, and the code took its value with .get", try: "use getOrElse, or match on Some and None"},
		{re: rx(`NoSuchElementException: key not found: ([^\n]+)`), say: "the map has no key ${1}", try: "use get, which gives an Option, or getOrElse"},
		{re: rx(`scala\.MatchError: (.+?) \(of class`), say: "no case fits the value ${1}", try: "add a case for it, or a last case _"},
		{re: rx(`(?s)-- \[E007\] Type Mismatch Error: (?P<f>\S+?):(?P<l>\d+):\d+ .*?Found:\s+(?P<a>[^\n]+)\n\s*(?:\|\s*|\[error\]\s*\|?\s*)*Required: (?P<b>[^\n]+)`), say: "the types don't fit. Found: ${a}, Required: ${b}"},
		{re: rx(`(?m)-- (?:\[E\d+\] )?(?P<k>[\w ]+ Error): (?P<f>\S+?):(?P<l>\d+):\d+ -*\n.*\n[^\n]*\^[^\n]*\n[^\n|]*\|\s*(?P<m>[^\n]+)`), say: "it doesn't compile: ${m}"},
		{re: rx(`(?m)^\[error\] (?P<f>\S+\.scala):(?P<l>\d+):(?:\d+:)? (?P<m>(?:object|type|value) \S+ is not a member of package [^\n]+)`), say: "it doesn't compile: ${m}", try: "add the library to libraryDependencies in build.sbt, with %% before its name so it fits your Scala version, then reload the build"},
		{re: rx(`(?m)^\[error\] (?P<f>\S+\.scala):(?P<l>\d+):(?:\d+:)? (?P<m>[^\n]+)`), say: "it doesn't compile: ${m}"},
	},
	"swift": {
		{re: rx(`package '([^']+)' is using Swift tools version ([\d.]+) but the installed version is ([\d.]+)`), say: "${1} needs Swift ${2}, and this is Swift ${3}", try: "install a newer Swift: swiftly (https://www.swift.org/install) can switch versions"},
		{re: rx(`Could not find Package\.swift`), say: "there's no Package.swift here, so swift has no project to work on", try: "go to the project's folder first"},
		{re: rx(`(?m)^(?P<f>\S+\.swift):(?P<l>\d+):\d+: error: no such module '(?P<n>\w+)'`), say: "Swift can't find the module ${n}", try: "swift and swiftc on one file don't see packages: list it in Package.swift, and use swift run or swift build. UIKit and SwiftUI only exist on Apple's systems"},
		{re: rx(`(?m)^(?:\w+/)?(?P<f>[^\s:]+\.swift):(?P<l>\d+): Fatal error: Unexpectedly found nil`), say: "a value was nil, and the code said with ! that it couldn't be", try: "use if let or guard let, or ?? with a default"},
		{re: rx(`Fatal error: Index out of range`), say: "the code asked for a position past the end of an array", try: "check its count first"},
		{re: rx(`(?m)^(?:\w+/)?(?P<f>[^\s:]+\.swift):(?P<l>\d+): Fatal error: 'try!' expression unexpectedly raised an error: (?P<m>[^\n]{1,140})`), say: "try! met an error it doesn't handle: ${m}", try: "use do and catch, or try?"},
		{re: rx(`(?m)^(?P<f>\S+\.swift):(?P<l>\d+):\d+: error: (?P<m>[^\n]+)`), say: "it doesn't compile: ${m}"},
	},
	"zig": {
		{re: rx(`no build\.zig file found`), say: "there's no build.zig here, so zig build has nothing to do", try: "go to the project's folder first, or run one file: zig run file.zig"},
		{re: rx(`(?m)^(?P<f>\S+\.zig):(?P<l>\d+):\d+: error: unused (?P<m>[^\n]+)`), say: "it doesn't compile: unused ${m}. Zig doesn't allow that", try: "use it, remove it, or say it's on purpose: _ = name;"},
		{re: rx(`(?m)^(?P<f>\S+\.zig(?:\.zon)?):(?P<l>\d+):\d+: error: (?P<m>[^\n]+)`), say: "it doesn't compile: ${m}", try: "when many errors are about the standard library, the project may be for another Zig version: build.zig.zon's minimum_zig_version says which"},
		{re: rx(`(?m)^thread \d+ panic: ([^\n]+)`), say: "it stopped on purpose, because of a mistake at run time: ${1}"},
		{re: rx(`(?m)^error: (\w+)\n\S+\.zig:\d+:\d+: 0x`), say: "main returned the error ${1}, which nothing handled"},
	},
	"haskell": {
		{re: rx("(?s)(?P<f>\\S+\\.hs):(?P<l>\\d+):\\d+: error:[^\\n]*\\s+Could not (?:find|load) module [`‘](?P<n>[\\w.]+)['’]"), say: "there's no module ${n} that this can see", try: "add its package to build-depends in the .cabal file (or dependencies in package.yaml). hoogle.haskell.org says which package has it"},
		{re: rx(`Prelude\.head: empty list`), say: "head was asked for the first item of an empty list", try: "match on [] first, or use listToMaybe"},
		{re: rx(`Map\.!: given key is not an element in the map`), say: "a Map was asked with ! for a key it doesn't have", try: "use Map.lookup, which gives a Maybe"},
		{re: rx(`Non-exhaustive patterns in (?:function )?([^\n]+)`), say: "no pattern fits the value in ${1}", try: "add the missing case. -Wall shows them when it compiles"},
		{re: rx(`(?m)^(?P<f>\S+\.hs):(?P<l>\d+):\d+: error:(?: \[[\w-]+\])?[ \t]*(?:\n\s+(?:[*•] )?)?(?P<m>[^\n]+)`), say: "it doesn't compile: ${m}"},
	},
	"clojure": {
		{re: rx(`No :main namespace specified in project\.clj`), say: "project.clj has no :main, so lein doesn't know what to run", try: "name it: lein run -m your.namespace, or add :main your.namespace"},
		{re: rx(`Could not locate (\S+?)__init\.class`), say: "ns:${1}", try: "if it's a library, add it to :deps in deps.edn or :dependencies in project.clj. If it's yours, the file's folders must match its name, with _ for -"},
		{re: rx(`(?m)\((?P<f>\S+?\.clj\w?):(?P<l>\d+):\d+\)\.\nUnable to resolve symbol: (?P<n>\S+) in this context`), say: "there's nothing called ${n} here", try: "check the spelling and the :require, or define it above this line"},
		{re: rx(`(?m)\((?P<f>\S+?\.clj\w?):\d+:\d+\)\.\nEOF while reading, starting at line (?P<l>\d+)`), say: "a bracket opened on line ${l} is never closed"},
		{re: rx(`(?m)\((?P<f>\S+?\.clj\w?):(?P<l>\d+)\)\.\nclass \S*?(?P<a>\w+) cannot be cast to class \S*?(?P<b>\w+) \(`), say: "there's a ${a} where a ${b} was needed"},
		{re: rx(`(?m)^(?:Execution|Syntax) error (?:\((?P<k>\w+)\) )?[^\n]*\((?P<f>\S+?\.clj\w?):(?P<l>\d+)(?::\d+)?\)\.\n(?P<m>[^\n]+)`), say: "it stopped with: ${m} ${k}"},
	},
	"perl": {
		{re: rx(`Can't locate \S+ in @INC \(you may need to install the (\S+) module\)`), say: "the Perl module ${1} isn't installed", fix: fixCpan},
		{re: rx(`Global symbol "(\S+)" requires explicit package name[^\n]*` + perlAt), say: "${1} is used without my", try: "declare it with my where it first gets a value, or check its spelling"},
		{re: rx(`Can't call method "(\w+)" on an undefined value` + perlAt), say: "${1} was called on nothing: the value before -> is undef"},
		{re: rx(`Can't call method "(\w+)" on unblessed reference` + perlAt), say: "${1} was called on something that isn't an object"},
		{re: rx(`Undefined subroutine &(\S+) called` + perlAt), say: "there's no sub called ${1}", try: "check its name, and the use line that should bring it"},
		{re: rx(`Can't locate object method "(\w+)" via package "([^"]+)"[^\n]*?` + perlAt), say: "${2} has no method called ${1}", try: "check its name, and that there's a use ${2}; line"},
		{re: rx(`Can't use string \("([^"]*)"[^)]*\) as an? (\w+) ref while "strict refs" in use` + perlAt), say: "ref:${1}:${2}"},
		{re: rx(`Can't use an undefined value as an? (\w+) reference` + perlAt), say: "the code uses undef as a reference (${1})"},
		{re: rx(`Illegal division by zero` + perlAt), say: "it divided by zero"},
		{re: rx(`syntax error` + perlAt + `, near "`), say: "Perl can't read this file: it has a syntax error", try: "look at the end of the line above, too: a missing semicolon or bracket shows up on the next one"},
	},
	"lua": {
		{re: rx(luaAt + `module '([^']+)' not found:`), say: "mod:${3}", try: "for a library: luarocks install its rock, for the Lua version you run (luarocks --lua-version). For your own file, start Lua in the folder the name is counted from"},
		{re: rx(luaAt + `attempt to index a (\w+) value(?: \(([^)]+)\))?`), say: "nil:${4}:${3}: and the code looks inside it", try: "find where it should get its value: a misspelled name is nil too"},
		{re: rx(luaAt + `attempt to call a (\w+) value(?: \(([^)]+)\))?`), say: "nil:${4}:${3}: and the code calls it", try: "check the function's name, and that it's defined above this line"},
		{re: rx(luaAt + `attempt to perform arithmetic on a (\w+) value`), say: "the code does arithmetic on a ${3}"},
		{re: rx(luaAt + `attempt to concatenate a (\w+) value`), say: "a ${3} value is joined to text with ..", try: "tostring(value) turns it into text"},
		{re: rx(luaAt + `attempt to compare ([^\n]+)`), say: "the code compares ${3}, which Lua can't"},
		{re: rx(luaAt + `([^\n]+ (?:expected|near) [^\n]+)`), say: "Lua can't read this file: ${3}"},
	},
	"r": {
		{re: rx(`there is no package called [‘'"]([\w.]+)[’'"]`), say: "the R package ${1} isn't installed", fix: fixR},
		{re: rx(`package or namespace load failed for [‘'"]([\w.]+)[’'"]`), say: "the R package ${1} is installed but can't load", try: "install it again in this R version: packages from an older R often need that"},
		{re: rx(`could not find function "([^"]+)"`), say: "there's no function called ${1} here", try: "check the spelling, or load the package that has it with library()"},
		{re: rx(`object '([^']+)' not found`), say: "there's nothing called ${1} here", try: "check the spelling, and that the line that makes it ran"},
		{re: rx(`unexpected end of input`), say: "R reached the end of the file inside something that's never closed: a bracket, brace or quote"},
		{re: rx(`Error[^\n]*: unexpected ([^\n]+)`), say: "R can't read this file: unexpected ${1}"},
		{re: rx(`missing value where TRUE/FALSE needed`), say: "an if or while got NA, which is neither TRUE nor FALSE", try: "check the value with is.na() first"},
		{re: rx(`non-numeric argument to (?:binary operator|mathematical function)`), say: "the code does arithmetic on something that isn't a number", try: "check it with str(): a column read from a file can be text. as.numeric() converts it"},
		{re: rx(`subscript out of bounds`), say: "the code asked for a position or name past the end of a list or table"},
	},
}

var moreLangOrder = []string{"java", "dotnet", "php", "node", "python", "rust", "ocaml", "elixir", "dart", "kotlin", "scala", "swift", "zig", "haskell", "clojure", "perl", "lua", "r"}

// moreLangs gives the rule that reads langs' tables, in order.
func moreLangs(langs ...string) rule {
	return func(t *Target, r *Result) *checks.Diagnosis {
		for _, l := range langs {
			for _, s := range langSays[l] {
				if d := s.read(t, r, l); d != nil {
					return d
				}
			}
		}
		return nil
	}
}

func (s says) read(t *Target, r *Result, lang string) *checks.Diagnosis {
	i := s.re.FindStringSubmatchIndex(r.Out)
	if i == nil {
		return nil
	}
	fill := func(tpl string) string {
		return strings.TrimSpace(string(s.re.ExpandString(nil, tpl, r.Out, i)))
	}
	say := fill(s.say)
	if name, ok := strings.CutPrefix(say, "env:"); ok {
		return missingEnv(t, name)
	}
	d := &checks.Diagnosis{Cause: plainSay(say)}
	if f := fill("${f}"); f != "" && !strings.Contains(f, "$") {
		if !checks.Exists(f) {
			if g := checks.FindFile(filepath.Base(f)); g != "" {
				f = g
			}
		}
		if checks.UserFile(f) {
			d.File = f
			d.Line, _ = strconv.Atoi(fill("${l}"))
		}
	}
	if re := frames[lang]; d.File == "" && re != nil {
		for _, m := range re.FindAllStringSubmatch(r.Out, -1) {
			f := m[1]
			if !checks.Exists(f) {
				f = checks.FindFile(filepath.Base(f))
			}
			if f != "" && checks.UserFile(f) {
				d.File = f
				d.Line, _ = strconv.Atoi(m[2])
				break
			}
		}
	}
	if s.try != "" {
		d.Advise("%s", fill(s.try))
	}
	if s.fix != nil {
		s.fix(t, s.re.FindStringSubmatch(r.Out), d)
	}
	return d
}

// plainSay finishes the few causes whose words depend on a value: a namespace written as a path,
// a kind of reference, and what Lua calls the thing that's nil.
func plainSay(say string) string {
	kind, rest, _ := strings.Cut(say, ":")
	switch kind {
	case "ns":
		return "Clojure can't find the namespace " + strings.NewReplacer("/", ".", "_", "-").Replace(rest)
	case "mod":
		return "Lua can't find the module " + rest
	case "ref":
		i := strings.LastIndex(rest, ":")
		return `the text "` + rest[:i] + `" is used as ` + map[string]string{"ARRAY": "an array", "HASH": "a hash", "CODE": "a code", "SCALAR": "a scalar"}[rest[i+1:]] + " reference"
	case "nil":
		p := strings.SplitN(rest, ":", 3)
		if p[0] == "" {
			p[0] = "a value"
		}
		return p[0] + " is " + p[1] + "," + p[2]
	}
	return say
}

func fixHex(t *Target, m []string, d *checks.Diagnosis) {
	d.Fixes = []checks.Fix{{Desc: "install it (mix local.hex --force)", Does: "installs Hex for your user, from hex.pm",
		Apply: func() error { return checks.Loud("mix", "local.hex", "--force") }}}
}

func fixDeps(t *Target, m []string, d *checks.Diagnosis) {
	if checks.Exists("mix.exs") {
		d.Fixes = []checks.Fix{{Desc: "download them (mix deps.get)", Does: checks.Installs, Apply: func() error { return checks.Loud("mix", "deps.get") }}}
		return
	}
	d.Advise("run mix deps.get in the project's folder")
}

func fixPub(t *Target, m []string, d *checks.Diagnosis) {
	b := strings.Join(checks.ReadLines("pubspec.yaml"), "\n")
	switch {
	case b == "":
		d.Advise("run it from the project's folder, the one with pubspec.yaml, after dart pub get")
	case !regexp.MustCompile(`(?m)^\s+` + regexp.QuoteMeta(m[1]) + `:`).MatchString(b):
		d.Check("pubspec.yaml doesn't list it")
		d.Advise("if it's the package you want (look on pub.dev), add it: dart pub add %s", m[1])
	default:
		tool := "dart"
		if regexp.MustCompile(`(?m)^\s+sdk:\s*flutter`).MatchString(b) {
			tool = "flutter"
		}
		d.Check("pubspec.yaml lists it")
		d.Fixes = []checks.Fix{{Desc: "download the project's packages (" + tool + " pub get)", Does: checks.Installs, Apply: func() error { return checks.Loud(tool, "pub", "get") }}}
	}
}

func fixCpan(t *Target, m []string, d *checks.Diagnosis) {
	if (checks.Exists("cpanfile") || checks.Exists("Makefile.PL")) && checks.Has("cpanm") {
		d.Check("the project lists its modules, and cpanm is installed")
		d.Fixes = []checks.Fix{{Desc: "install the project's modules (cpanm --installdeps .)", Does: checks.Installs, Apply: func() error { return checks.Loud("cpanm", "--installdeps", ".") }}}
		return
	}
	if checks.Exists("cpanfile") {
		d.Advise("the project lists its modules in cpanfile: cpanm --installdeps . installs them (cpanm comes from https://cpanmin.us)")
		return
	}
	d.Advise("if the name is right, install it with cpanm %s, or your system's package: on Debian and Ubuntu, lib%s-perl", m[1], strings.ToLower(strings.ReplaceAll(m[1], "::", "-")))
	d.Advise("if it's a file of the project, start Perl with -Ilib")
}

func fixR(t *Target, m []string, d *checks.Diagnosis) {
	if checks.Exists("renv.lock") {
		d.Check("the project keeps its packages in renv.lock")
		d.Fixes = []checks.Fix{{Desc: `install the project's packages (renv::restore())`, Does: checks.Installs,
			Apply: func() error { return checks.Loud("Rscript", "-e", "renv::restore(prompt=FALSE)") }}}
		return
	}
	d.Advise(`if the name is right, install it in R: install.packages("%s")`, m[1])
}
