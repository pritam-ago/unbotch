package rules

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// plainWords are errors whose own words leave no doubt, whatever the language of the command
// that printed them. They're read before each language's rules.
var plainWords []says

func init() { // showLib and the rest reach back to the rules, so not in the var itself
	noScreen := "the program opens a window, and there's no screen here for it"
	plainWords = []says{
		// Ruby
		{re: rx("(?s)There was an error while trying to write to\\s+`([^`]+?)(?:/cache)?`\\. It is likely that you need to grant write"), say: "Bundler can't install the gems: your user may not write in ${1}, the system's folder for them", fix: gemsHere},
		{re: rx("The git source (\\S+) is not yet checked out"), say: "a gem in the Gemfile comes from ${1}, and it hasn't been downloaded yet", fix: bundleFirst},
		{re: rx("There was an error parsing `Gemfile`: ([^\\n]+)"), say: "the Gemfile has a mistake in it, so Bundler can't read it: ${1}", try: "look at the line it marks. With <% %> in it, the file is a template: a generator fills it in, so run Bundler in the project that makes"},
		// PHP
		{re: rx(`(?m)^Test directory "([^"]+)" not found`), say: "phpunit.xml names the folder ${1} for tests, and it isn't there", try: "take that testsuite out of phpunit.xml, or make the folder"},
		// Java
		{re: rx(`General error during (?:conversion|semantic analysis): Unsupported class file major version (\d+)`), fix: oldGroovy, say: "this project's Gradle can't run on this Java: it's older than that Java"},
		{re: rx(`Execution failed for task '([^']+)'[^\n]*\n> (\d{2})(?:\.\d+)+\n`), say: "the tool that ${1} runs can't work with Java ${2}: it's older than that Java", try: "point JAVA_HOME at an older JDK for this project, or update that tool's plugin in the build file. To build without it: add -x ${1} to the command"},
		{re: rx(`\[ERROR\]\s+Could not find artifact ([\w.-]+):([\w.-]+):(?:jar|pom|war)(?::[\w.-]+)?:([\w.-]+)\s*(?:\n|$)`), say: "Maven can't find ${2} ${3}", fix: fixMavenArtifact},
		{re: rx(`Could not find the selected project in the reactor: (?:[\w.-]*:)?(\S+)`), say: "${1} isn't one of the modules that the pom.xml Maven was given lists", try: "build it from its own folder, without -pl. Or add it to <modules> in the parent's pom.xml, or turn on the profile (-P) that lists it"},
		{re: rx(`invalid source release (\d+) with --enable-preview`), say: "the project uses preview features of Java ${1}, and only a JDK ${1} compiles those", try: "use JDK ${1} for it (sdk install java, or https://adoptium.net). Or raise the release in pom.xml and take --enable-preview off: what was a preview then may be in Java for good now"},
		// Python
		{re: rx(`RuntimeError: The (\S+) module requires the (\S+) package to be installed`), say: "${1} needs the package ${2}, which isn't installed", try: "check the name in Starlette's documentation, then add it to the project's test packages: pip install ${2}"},
		{re: rx(`The headers or library files could not be found for ([\w.+-]+),\s+a required dependency when compiling (\S+)`), say: "pip had to build ${2} from source, and that needs the library ${1}, which isn't installed", fix: pillowLib},
		{re: rx(`(?m)error: unrecognized arguments: (.*)\n\s+inifile: (\S+)`), say: "pytest doesn't know options that the project's settings give it: ${1}", fix: pytestPlugins},
		{re: rx(`Could not find the GDAL library`), say: "GeoDjango needs the GDAL library, and it isn't installed, or this Django doesn't know its version", fix: geoLib},
		{re: rx("The current Python platform is not compatible with the lockfile's supported environments: ([^\\n]+)"), say: "the project's uv.lock is only for other systems: ${1}", try: "run it on one of those. If the project should work here too, add this system to environments under [tool.uv] in pyproject.toml, then uv lock"},
		{re: rx("(?m)^error: Failed to spawn: `?([^`\\n]+)`?\\n\\s+(?:Caused by|cause): No such file"), say: "${1} isn't in the project's virtual environment, so uv can't run it", fix: uvExtras},
		{re: rx(`(?m)^Command not found: (\S+)$`), say: "${1} isn't in the project's virtual environment, so Poetry can't run it", try: "install the project's packages: poetry install. If it's in a group that's optional: poetry install --with, and the group's name. If pyproject.toml doesn't list it: poetry add ${1}"},
		{re: rx(`(?s)Usage: flask .*No such option: --app`), say: "this Flask is older than 2.2, which brought flask --app", try: "name the app in FLASK_APP, for example FLASK_APP=app.py, and leave --app out. Or update Flask"},
		{re: rx(`could not connect to display[^\n]*\n(?s:.*)Qt platform plugin`), say: noScreen, try: "on a server or in CI, give it a pretend one: xvfb-run -a, in front of the command, or QT_QPA_PLATFORM=offscreen"},
		{re: rx(`Could not load the Qt platform plugin "xcb" in "[^"]*" even though it was found`), say: "Qt can't open a window: a system library its xcb plugin needs is missing", try: "on Debian and Ubuntu: sudo apt install libxcb-cursor0 libxcb-xinerama0 libxkbcommon-x11-0. To see which one it is, run it with QT_DEBUG_PLUGINS=1. With no screen at all, use QT_QPA_PLATFORM=offscreen"},
		// .NET
		{re: rx(`(\S+\.vcxproj)\(\d+,\d+\): error MSB4278`), say: "${1} is a C++ project, and dotnet can't build it", try: "on Windows, build it with Visual Studio (Desktop development with C++) or its msbuild. It doesn't build on other systems"},
		{re: rx(`(?:[^\s/\\]*[/\\])*([\w.-]+?)\.\w+proj : error NU1605:[^\n]*Detected package downgrade: (\S+) from (\S+) to (\S+?)\. `), say: "${1} asks for ${2} ${4}, and another package it uses needs ${3} or newer", try: "raise the version of ${2} to ${3}, in the project file or in Directory.Packages.props"},
		{re: rx(`error NETSDK1147: To build this project, the following workloads must be installed: ([\w.,-]+(?: [\w.,-]+)*)`), say: "the project needs the .NET workload ${1}, which isn't installed", try: "in the project's folder: dotnet workload restore (where .NET is installed for the whole system, that takes sudo, or an administrator's terminal)"},
		{re: rx(`error NETSDK1100: [^\n]*\[(?:[^\s\]]*[/\\])?([\w.-]+?)\.\w+proj\]`), say: "${1} is a Windows program, and this isn't Windows", try: "leave it out here. It can be compiled here, though not run: add -p:EnableWindowsTargeting=true"},
		{re: rx(`(?s)Your project targets multiple frameworks\..*?Available target frameworks:\s+(.*)`), say: "the project is made for several .NET versions, and dotnet run wants to know which", fix: chooseFramework},
		{re: rx(`error MSB3644: The reference assemblies for \.NETFramework,Version=v([\d.]+)`), say: "the project is for .NET Framework ${1}, and what's needed to build for it isn't here", try: "on Windows, install its Developer Pack: https://aka.ms/msbuild/developerpacks. It runs only on Windows"},
		{re: rx(`(?s)Unable to proceed with project '(?:[^'\n]*[/\\])?([\w.-]+?)\.\w+proj'.*The current OutputType is 'Library'`), say: "${1} is a library, so dotnet run has nothing to start", try: "run a project that uses it: one whose project file has OutputType Exe, or the Web SDK"},
		// C and C++
		{re: rx(`(?m)^configure: error: (\S+) not found\. Install ([\w.+-]+)`), say: "the library ${1} isn't installed, or its development files aren't", try: "install it: sudo apt install ${2} (Debian and Ubuntu)"},
		{re: rx("(?s)Could not find `([^`]+)` package\\.\\s+Debian: ([^\\n]+)"), say: "the library ${1} isn't installed, or its development files aren't", fix: ownInstall},
		{re: rx(`"?(OPENGL)_(?:INCLUDE_DIR|\w+_LIBRARY)-NOTFOUND`), say: "CMake didn't find OpenGL's development files, which this build needs", fix: showLib},
		{re: rx(`(?m)^make(?:\[\d+\])?: (\S+): No such file or directory\nmake(?:\[\d+\])?: \*\*\* \[(?:[^\n]*?:(\d+): )?`), say: "the makefile runs ${1}, which isn't installed", fix: makeTool},
		{re: rx("(?m)^make(?:\\[\\d+\\])?: \\*\\*\\* No rule to make target ['`]([^'\n]+)', needed by ['`]([^'\n]+)'"), say: "make needs the file ${1} to make ${2}, and it isn't there", try: "check its name and folder. If it's from a git submodule: git submodule update --init --recursive. If a file was moved or renamed, make clean first: old dependency lists still name it"},
		{re: rx("(?m)^make(?:\\[\\d+\\])?: \\*\\*\\* No rule to make target ['`]([\\w.-]+)'\\."), say: "the makefile has no target called ${1}", fix: makeTargets},
		// Node
		{re: rx(`Error: No test files found: "([^"]+)"`), say: "mocha found no tests in ${1}", try: "it reads .js, .cjs and .mjs files directly in that folder: add --recursive for the folders in it, or --extension for other kinds. If there are no tests at all, nothing is wrong with the program"},
		{re: rx("You have (\\d+) persistent tasks but `turbo` is configured for"), say: "Turborepo has ${1} tasks that keep running, and may only run as many at once, so nothing is left for the others", fix: turboMore},
		{re: rx(`please set esbuildMinifyIIFE: true`), say: "Umi's build gave the same short names to different helpers, and stopped before they clash in the browser", try: "do what it says: add esbuildMinifyIIFE: true to its config (config/config.ts or .umirc.ts), and build again"},
		{re: rx(`Failed to resolve entry for package "([^"]+)"`), say: "${1} has no built files where its package.json points (main, module or exports)", try: "if it's a package of this project, build it first, with its own build script. If it came from npm, install it again, or try another version"},
		{re: rx(`You should not run the Vite HMR server in CI environments`), say: "Laravel's Vite plugin won't start a development server here, because the setting CI is on", try: "in CI, build the files with npm run build. On your own computer, take CI out of the environment"},
		{re: rx(`The SUID sandbox helper binary was found, but is not configured correctly`), say: "Electron can't set up its sandbox: on this Linux, the file chrome-sandbox needs an owner and rights that npm can't give it", try: "for a program you trust, while developing: npx electron . --no-sandbox. Or do what the message says: sudo chown root and sudo chmod 4755 on that chrome-sandbox file, again after each install"},
		{re: rx(`ESLint couldn't find a configuration file`), say: "ESLint found no configuration file here", fix: eslintConfig},
		{re: rx(`(?s)ERR_PNPM_OTHER_PM_EXPECTED.*?configured to use (\S+)`), say: "the project asks for ${1} as its package manager, and pnpm doesn't see itself in that name", try: "look at packageManager in package.json: it should read like pnpm@9.15.0, a name and a full version. If it names another manager, install with that one"},
		{re: rx(`(?s)ERR_PNPM_IGNORED_BUILDS.*?Ignored build scripts: ([^\n]+)`), say: "${1} wants to run a script as it installs, and pnpm doesn't allow that until you do", try: "look at which packages they are, then allow those you trust: pnpm approve-builds. Until then, a package that builds something may not work"},
		{re: rx(`(?s)ERR_PNPM_TRUST_DOWNGRADE.*?\n[ \t]*(\S+@[\d.]\S*) High-risk trust downgrade`), say: "pnpm stopped: ${1} was published in a less trusted way than the versions before it, which can be a sign of a stolen package", try: "don't turn the check off for the whole project. Read about that version first: its page on npm, the project's releases. If it's known to be good, allow that one version with trustPolicyExclude in pnpm-workspace.yaml, or move to another version"},
		// R
		{re: rx(`vignette builder '([\w.]+)' not found`), say: "R needs the package ${1} to build this package's long-form help (vignettes), and it isn't installed", fix: fixR},
		// Go
		{re: rx(`function main is undeclared in the main package`), say: "package main has no main function, so there's no program to build", try: "if it's a plugin, build it so: go build -buildmode=plugin (or c-shared, wasip1, whatever its README says). If it's a library, give the package another name"},
		{re: rx(`(?m)^package (\S+) is not a main package$`), say: "${1} is a library: there's no program in it to run", try: "look for package main: often under cmd/. Its tests run with go test ./..."},
		{re: rx(`(?m)^stat (\S+): no such file or directory$`), say: "go was asked to run ${1}, which isn't there", try: "look for the folder with package main and func main: go run takes its path"},
		{re: rx(`build constraints exclude all Go files in (\S+)`), say: "every Go file in ${1} is for another system, or needs a build tag or cgo", try: "look at the //go:build line at the top of its files. For wasm: GOOS=js GOARCH=wasm go build. For a tag: go build -tags, and its name. With import \"C\", it needs CGO_ENABLED=1 and a C compiler"},
		// Zig
		{re: rx(`(?m)^[+└|─\s-]*run test (\S+\.zig) failure`), say: "the test program of ${1} failed", try: "run it alone to see all it prints: zig test ${1}"},
		// Rust
		{re: rx(`derive\((?:RustEmbed|Embed)\)\] folder '([^']+)' does not exist`), say: "the program packs the files of ${1}, which isn't there yet", fix: embedFolder},
		// Scala
		{re: rx(`(?m)(?:^|[\s/\\])(build\.sbt):(\d+): error: not found: (?:value|object|type) (\w+)`), say: "build.sbt uses ${3}, and nothing defines it", try: "it usually comes from a file in the project folder of the build that this one is part of: run sbt in the top folder, the one with that project folder, not here"},
		// Haskell
		{re: rx(`The package location '([^']+)' does not exist`), say: "cabal.project names the folder ${1}, which isn't on this computer", try: "take that line out of packages: in cabal.project, or write where it is here"},
		// Swift
		{re: rx(`([^/\s]+)\.xcframework While building for (\w+), no library for this platform was found`), say: "${1} comes ready-made for Apple's systems only, so this doesn't build for ${2}", try: "build it on a Mac, or leave that package out on other systems: condition: .when(platforms: [.macOS, .iOS]) in Package.swift"},
		// Flutter
		{re: rx("your app to run on (\\w[\\w ,]*?), consider running `flutter create \\.`"), say: "the app isn't set up for ${1}, the devices there are here", try: "run it on a phone or an emulator it is made for: flutter emulators. Or add those systems: flutter create . (it writes new folders into the project)"},
		// Whatever runs it
		{re: rx(`(?mi)\b(?:must|needs? to|has to) (?:be )?run (?:as|with) (?:the )?root\b`), say: "the program stopped because it only works as root, the system's administrator", try: "read what it does with those rights first. If you trust it, build it, then start the built program with sudo. Don't put sudo before the build itself: the files it makes would belong to root"},
		{re: rx(`Unable to locate config file or config directory\. Perhaps you need to create a new site`), say: "Hugo found no config file in this folder", try: "run it in the site's own folder, the one with hugo.toml or config.toml, or name that folder: hugo server --source"},
		{re: rx(`\b([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+) must be (?:exactly )?(\d+) (bytes|characters)( long)?`), say: "${1} must be ${2} ${3} long, and it's empty or has another length", fix: madeKey},
		{re: rx(`(?i)ClickHouse Ping failed: ([^"\n]+)`), say: "ClickHouse didn't answer: ${1}", try: "check that it's running, and the address and port in the app's settings: programs talk to it on port 9000, browsers and HTTP on 8123"},
	}
}

// outsideTests: every test passed and the run failed. It comes after the rules that know the
// error itself, like a browser that isn't downloaded.
var outsideTests = []says{
	{re: rx(`(?s)caught (\d+) unhandled errors? during the test run.*?\n[ \t]*((?:\w*Error|Error)[^\n]*).*?\n\s+Tests  \d+ passed \(\d+\)`), say: "every test passed, but an error outside them failed the run: ${2}", try: "it comes from code that went on after a test ended, or that cleans up: look for a promise nobody waits for, or an afterEach"},
	{re: rx(`(?s)FAIL  (\S+) \[ \S+ \]\n[^\n]*?(\w*Error: [^\n]+).*?\n\s*Test Files  1 failed.*?\n\s*Tests  \d+ passed \(\d+\)`), say: "every test passed, but ${1} failed outside its tests: ${2}", try: "look at what runs around them in that file: beforeAll, afterAll, afterEach"},
}

func failedOutsideTests(t *Target, r *Result) *checks.Diagnosis {
	for _, s := range outsideTests {
		if d := s.read(t, r, ""); d != nil {
			return d
		}
	}
	return nil
}

// plainRules reads plainWords.
func plainRules(t *Target, r *Result) *checks.Diagnosis {
	for _, s := range plainWords {
		if d := s.read(t, r, ""); d != nil {
			return d
		}
	}
	return nil
}

// oldGroovy: a class file's version is its Java's, plus 44.
func oldGroovy(t *Target, m []string, d *checks.Diagnosis) {
	v := fmt.Sprint(checks.Atoi(m[1]) - 44)
	d.Cause = "this project's Gradle can't run on Java " + v + ": it's older than that Java"
	d.Advise("point JAVA_HOME at an older JDK for this project, or update Gradle: the version is in gradle/wrapper/gradle-wrapper.properties")
}

func chooseFramework(t *Target, m []string, d *checks.Diagnosis) {
	var names []string
	for _, l := range rx(`(?m)^\s*\d+\. (\S+)$`).FindAllStringSubmatch(m[1], -1) {
		names = append(names, l[1])
	}
	if len(names) > 0 {
		d.Cause += ": " + strings.Join(names, ", ")
		d.Advise("name one that's installed (dotnet --list-runtimes): dotnet run --framework %s", names[len(names)-1])
	}
}

func gemsHere(t *Target, m []string, d *checks.Diagnosis) {
	if checks.Exists("Gemfile") {
		d.Fixes = []checks.Fix{{Desc: "keep this project's gems in the project (bundle config set --local path vendor/bundle), then bundle install", Does: checks.Installs,
			Apply: func() error {
				if err := checks.Loud("bundle", "config", "set", "--local", "path", "vendor/bundle"); err != nil {
					return err
				}
				return checks.Loud("bundle", "install")
			}}}
	} else {
		d.Advise("keep the project's gems in the project: bundle config set --local path vendor/bundle")
	}
	d.Advise("don't use sudo for it: a Ruby of your own (rbenv, mise, asdf) has its gems in your folder too")
}

func bundleFirst(t *Target, m []string, d *checks.Diagnosis) {
	d.Advise("download it, with the project's other gems: bundle install")
	if checks.Exists("Gemfile") {
		d.Check("this project has a Gemfile")
		d.Fixes = []checks.Fix{{Desc: "install the project's gems (bundle install)", Does: checks.Installs, Apply: func() error { return checks.Loud("bundle", "install") }}}
	}
}

func pillowLib(t *Target, m []string, d *checks.Diagnosis) {
	showLib(t, m, d)
	d.Advise("or use a Python, or a version of %s, that has a ready-made file: then nothing is built", m[2])
}

// pytestPlugins names the plugins that bring the options pytest doesn't know.
func pytestPlugins(t *Target, m []string, d *checks.Diagnosis) {
	bring := []struct{ opt, plugin string }{{"--cov", "pytest-cov"}, {"--flake8", "pytest-flake8"}, {"--ds", "pytest-django"}, {"--reuse-db", "pytest-django"}, {"--asyncio-mode", "pytest-asyncio"},
		{"--timeout", "pytest-timeout"}, {"--numprocesses", "pytest-xdist"}, {"--dist", "pytest-xdist"}, {"--mypy", "pytest-mypy"}, {"--html", "pytest-html"}, {"--benchmark", "pytest-benchmark"}, {"--isort", "pytest-isort"}, {"--black", "pytest-black"}, {"--ruff", "pytest-ruff"}, {"--snapshot", "syrupy"}, {"--reruns", "pytest-rerunfailures"}, {"--randomly", "pytest-randomly"}}
	var need []string
	for _, o := range strings.Fields(m[1]) {
		for _, b := range bring {
			if strings.HasPrefix(o, b.opt) && !checks.Contains(need, b.plugin) {
				need = append(need, b.plugin)
			}
		}
		if o == "-n" && !checks.Contains(need, "pytest-xdist") {
			need = append(need, "pytest-xdist")
		}
	}
	d.Check("they're in %s", rubyRel(m[2]))
	if len(need) > 0 {
		d.Advise("plugins bring them: pip install %s. The project's own list of test packages may have them, with the versions it wants", strings.Join(need, " "))
	}
	if strings.Contains(m[1], "--no-print-logs") {
		d.Advise("--no-print-logs is gone since pytest 6: write --show-capture=no in its place")
	}
	if strings.Contains(m[1], "--pep8") {
		d.Advise("--pep8 came from pytest-pep8, which hasn't been kept up: take it out, and check the style with ruff or flake8 on their own")
	}
	if need == nil && !strings.Contains(m[1], "--no-print-logs") && !strings.Contains(m[1], "--pep8") {
		d.Advise("install the plugin that brings them, or take them out of there")
	}
}

func geoLib(t *Target, m []string, d *checks.Diagnosis) {
	switch libOS {
	case "darwin":
		d.Advise("install it: brew install gdal geos")
	case "windows":
		d.Advise("install it with OSGeo4W (https://trac.osgeo.org/osgeo4w), and set GDAL_LIBRARY_PATH in the settings to its gdal DLL")
	default:
		d.Advise("install it: sudo apt install gdal-bin libgdal-dev (Debian and Ubuntu)")
	}
	d.Advise("if it is installed, it may be newer than this Django knows: update Django, or set GDAL_LIBRARY_PATH in the settings to its file")
}

func uvExtras(t *Target, m []string, d *checks.Diagnosis) {
	d.Advise("if pyproject.toml lists %s in a group or an extra, install those too: uv sync --all-groups --all-extras", m[1])
	d.Advise("if it doesn't list it: uv add --dev %s. To run it just once: uvx %s", m[1], m[1])
}

func ownInstall(t *Target, m []string, d *checks.Diagnosis) {
	d.Check("the project itself says how, for Debian and Ubuntu: %s", strings.TrimSpace(m[2]))
	if how := installLib(m[1], libOS); how != "" {
		d.Advise("%s", how)
	} else {
		d.Advise("install it the way the project says, above, for your system")
	}
}

func makeTool(t *Target, m []string, d *checks.Diagnosis) {
	if strings.Contains(m[1], "/") {
		d.Cause = "the makefile runs " + rubyRel(m[1]) + ", which can't start: it isn't there, or the program its first line names isn't installed"
		d.Advise("look at the first line of that file, after #!, and install the program it names")
		return
	}
	if m[2] != "" && checks.Exists("Makefile") {
		d.File, d.Line = "Makefile", checks.Atoi(m[2])
	}
	if how := ToolInstall(m[1], libOS); how != "" {
		d.Advise("to install it: %s", how)
	} else {
		d.Advise("install %s, open a new terminal, and run it again", m[1])
	}
}

func makeTargets(t *Target, m []string, d *checks.Diagnosis) {
	if checks.Exists("Makefile") || checks.Exists("makefile") || checks.Exists("GNUmakefile") {
		d.Advise("look in the Makefile for the names it has: each is at the start of a line, before a colon")
		return
	}
	d.Check("there's no Makefile in this folder")
	switch {
	case checks.Exists("configure"):
		d.Advise("./configure writes it: run that first, and see that it gets to the end")
	case checks.Exists("configure.ac"):
		d.Advise("make one first: autoreconf -i, then ./configure. See that both get to the end")
	case checks.Exists("CMakeLists.txt"):
		d.Advise("CMake writes it: cmake -B build, then cmake --build build")
	default:
		d.Advise("run make in the folder that has the Makefile")
	}
}

func turboMore(t *Target, m []string, d *checks.Diagnosis) {
	n, _ := strconv.Atoi(m[1])
	d.Advise("allow one more than that: add --concurrency=%d to the turbo command, or \"concurrency\": \"%d\" to turbo.json", n+1, n+1)
}

func eslintConfig(t *Target, m []string, d *checks.Diagnosis) {
	if g, _ := filepath.Glob("eslint.config.*"); len(g) > 0 {
		d.Check("there's %s, which ESLint reads from version 8.57 on", g[0])
		d.Advise("update ESLint, or run the project's own ESLint and not one installed for the whole computer: npx eslint")
		return
	}
	d.Advise("run it in the folder that has the config (eslint.config.js, or .eslintrc). A new project can make one: npm init @eslint/config")
}

// embedFolder: rust-embed and the like pack a folder that the front end's build makes.
func embedFolder(t *Target, m []string, d *checks.Diagnosis) {
	front := filepath.Dir(filepath.FromSlash(m[1]))
	if checks.Exists(filepath.Join(front, "package.json")) {
		d.Check("%s has a package.json: its build makes that folder", rubyRel(front))
		d.Advise("build it first: cd %s, install its packages, and run its build script. Then build this again", rubyRel(front))
		return
	}
	d.Advise("a front end's build usually makes it: build that first, then this")
}

func madeKey(t *Target, m []string, d *checks.Diagnosis) {
	n, _ := strconv.Atoi(m[2])
	if n%2 == 0 && n > 0 {
		d.Advise("make one: openssl rand -hex %d prints %d letters and digits. Put it in the app's settings and keep it: what one key locks, another can't open", n/2, n)
	}
}

// goneFromPython is what a C compiler says of code made for an older Python: parts of
// Python's inside that later versions changed or dropped.
var goneFromPython = checks.Rx(`implicit declaration of function ['‘]_?Py\w+|(?:PyThreadState|PyLongObject|PyFrameObject|PyInterpreterState|_PyCFrame|struct _\w+)['’][^\n]* has no member|to function ['‘]_Py\w+|['‘]Py\w+['’] undeclared`)

// tooOldForPython: a package has no ready-made file for this Python, and its source is from
// before that Python came out.
func tooOldForPython(t *Target, r *Result) *checks.Diagnosis {
	version := checks.Find(`(?:include/|lib/)python(3\.\d+)`, r.Out)
	name := ""
	if m := checks.Find(`KeyError: '__version__'\n`, r.Out); m != nil && strings.Contains(r.Out, "Getting requirements to build wheel") {
		// An old setup.py reads its version with exec() and locals(): gone since Python 3.13.
		before := r.Out[:strings.Index(r.Out, "KeyError: '__version__'")]
		if all := checks.Pat(`(?m)^\s*Collecting ([\w.-]+)==([\w.]+)`).FindAllStringSubmatch(before, -1); len(all) > 0 {
			name = all[len(all)-1][1] + " " + all[len(all)-1][2]
		}
	} else if goneFromPython.MatchString(r.Out) {
		if m := checks.Find(`one of the following issues with (\S+) \(([^)]+)\)`, r.Out); m != nil {
			name = m[1] + " " + m[2]
		} else if m := checks.Find("(?:Failed building wheel for |Failed to build `?)([\\w.-]+)(?:==([\\w.]+))?", r.Out); m != nil {
			name = strings.TrimSpace(m[1] + " " + m[2])
		}
	}
	if name == "" {
		return nil
	}
	py := "this Python"
	if version != nil {
		py = "Python " + version[1]
	}
	d := &checks.Diagnosis{Cause: fmt.Sprintf("%s is older than %s, and can't be built for it: it uses parts of Python that changed since", name, py)}
	d.Advise("update it: newer releases usually have a ready-made file for %s", py)
	d.Advise("or make the virtual environment with an older Python, one from the project's time: uv venv --python 3.11, or pyenv")
	return d
}

// notRust are lines that begin with "error:" as the Rust compiler's do, but come from tools
// that compile nothing: pip, uv, Bun, xcodebuild, git.
var notRust = checks.Rx(`^(?:script "|Script not found|subprocess-exited|Build failed$|Failed to spawn|The current Python platform|process exited with code|externally-managed-environment|src refspec |failed to push some refs)`)
