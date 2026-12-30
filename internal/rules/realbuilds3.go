package rules

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

func init() {
	browsers := says{re: rx(`(?i)(?:playwright\._impl\S+ )?browserType\.launch\w*: Executable doesn't exist at`), say: "Playwright's browsers aren't downloaded, or they're for another version of Playwright", fix: getBrowsers}
	for l, s := range map[string][]says{
		"python": {
			browsers,
			{re: rx(`ERROR: Package '([^']+)' requires a different Python: ([\d.]+) not in '([^']+)'`), say: "${1} needs Python ${3}, and this is Python ${2}", try: "make its virtual environment with a Python that fits: uv venv --python 3.x, or pyenv, then install again"},
			{re: rx(`(?s)tensorflow.*no attribute '_tf_api_names' and no __dict__`), say: "this TensorFlow is older than the NumPy it runs with, and can't use it", try: "update tensorflow, or install an older numpy, the one that was new when this TensorFlow came out"},
		},
		"node": {
			browsers,
			{re: rx(`Could not locate module (\S+) mapped as:\s*\n\s*(\S+)`), say: "there's no file for ${1} where Jest's moduleNameMapper points", try: "check that the file is there. Some projects make it first, for example API code from a schema: look for a generate or codegen script. If the folder is wrong, fix moduleNameMapper"},
			{re: rx(`Test environment (\S+) cannot be found\. Make sure the testEnvironment`), say: "Jest can't find its test environment, ${1}", fix: jestEnvironment},
			{re: rx(`The docs folder does not exist for version "[^"]+"\. A docs folder is expected to be found at (\S+?)\.?(?:\n|$)`), say: "Docusaurus reads its pages from ${1}, which isn't there", try: "when another step makes that folder (a docs generator, or the main project's build), run that first. Otherwise fix path in docusaurus.config"},
		},
		"dart": {
			{re: rx("(?s)More than one device connected; please specify a device.*"), say: "Flutter can run the app in more than one place here", fix: flutterDevices},
			{re: rx(`(?s)The following required packages were not found:\s+- (\S+)`), say: "building the app for Linux needs the library ${1}, which isn't installed", fix: showLib},
		},
		"scala": {
			{re: rx("Failed to derive version from git tags"), say: "the build reads its version from the project's git tags, and this copy has none", try: "a clone with --depth 1 leaves them out. Get them: git fetch --unshallow --tags"},
		},
		"lua": {
			{re: rx(`does not exist and your user does not have write permissions in (\S+)`), say: "luarocks can't install the packages there: your user may not write in ${1}", try: "install for your user alone: add --local, or a --tree in your own folder. A makefile may have a setting for it, like PREFIX"},
		},
		"java": {
			{re: rx(`Entry (\S+) is a duplicate but no duplicate handling strategy has been set`), say: "the archive Gradle makes would get two files called ${1}", try: "two libraries bring a file with that name. Say which one to keep on the task that failed: duplicatesStrategy = DuplicatesStrategy.EXCLUDE. To run the app without the archive, use the run task"},
		},
		"any": {
			{re: rx("Nothing to build\\. Did you specify a module to build using the `bin` key"), say: "this Nim package has no program to build: it's a library", try: "run its tests with nimble test, or one of its examples with nim c -r"},
		},
	} {
		langSays[l] = append(langSays[l], s...)
	}
	// Before the plainer rules for a file that doesn't compile.
	langSays["zig"] = append([]says{
		{re: rx(`(?m)^error: the following command exited with code \d+:\npkg-config [^\n]*?([\w.+-]+)$`), say: "the build asked pkg-config for ${1}, which isn't installed", fix: showLib},
	}, langSays["zig"]...)
	langSays["haskell"] = append([]says{
		{re: rx(`rejecting: base-([\d.]+)/installed\S* \(conflict: (\S+) => base([^)]+)\)`), say: "${2} needs base ${3}, and this GHC brings base ${1}", try: "each GHC has one base. Use the GHC the project was made for: ghcup tui lists them, and ghcup set ghc picks one"},
		{re: rx(`unknown package: (\S+) \(dependency of (\S+)\)`), say: "cabal knows no package called ${1}, which ${2} asks for: its list of packages isn't downloaded, or is old", try: "download it: cabal update, then run this again. If that doesn't help, check the name in the .cabal file"},
		{re: rx(`(?s)\[S-4804\].*extra-deps in.*?configuration\):\s+(.*)`), say: "stack's snapshot lacks packages the project needs, or has other versions of them", fix: stackExtras},
	}, langSays["haskell"]...)
	langSays["swift"] = append([]says{
		{re: rx(`error: Process '(?:[^']*/)?([\w-]+?)(?:PackageTests\.xctest|-test-runner)?' exited with unexpected signal code (\d+)`), say: "${1} crashed while the tests ran (signal ${2})", try: "look above for the last test that started, and for Fatal error. Tests that need a server, like Redis or MongoDB, often stop this way when it isn't running"},
		{re: rx(`(?m)^(?P<f>\S+\.swift):(?P<l>\d+):\d+: error: '?(?P<n>\w+)'? is unavailable: This type has moved to the FoundationNetworking module`), say: "outside Apple's systems, ${n} is in a module of its own, FoundationNetworking", try: "at the top of that file: #if canImport(FoundationNetworking), then import FoundationNetworking, then #endif. If it's a package's file, a newer release may have it"},
		{re: rx(`(?m)^(?P<f>\S+\.swift):(?P<l>\d+):\d+: error: no such module '(?P<n>Darwin|UIKit|AppKit|SwiftUI|Cocoa|Combine|CoreData|CoreGraphics|CoreFoundation|AVFoundation|Security|os|OSLog|CryptoKit|WebKit|MapKit|StoreKit|WidgetKit)'`), say: "${n} comes only with Apple's systems, so this file builds only there", try: "build it on a Mac. For code meant to run elsewhere too, put the import in #if canImport(${n})"},
	}, langSays["swift"]...)
}

func stackExtras(t *Target, m []string, d *checks.Diagnosis) {
	var names []string
	for _, l := range rx(`(?m)^\s*- ([\w.-]+)@`).FindAllStringSubmatch(m[1], -1) {
		names = append(names, l[1])
	}
	if len(names) > 0 {
		d.Check("stack suggests: %s", strings.Join(names, ", "))
		d.Advise("add the lines it lists to extra-deps in stack.yaml")
	}
}

func flutterDevices(t *Target, m []string, d *checks.Diagnosis) {
	var ids []string
	for _, l := range rx(`(?m)^[^\n•]+• (\S+)\s+• `).FindAllStringSubmatch(m[0], -1) {
		ids = append(ids, l[1])
	}
	if len(ids) > 0 {
		d.Cause += ": " + strings.Join(ids, ", ")
		d.Advise("choose one: flutter run -d %s", ids[0])
	}
}

func getBrowsers(t *Target, m []string, d *checks.Diagnosis) {
	switch {
	case t.Lang == "python" || strings.Contains(m[0], "playwright._impl") || checks.Exists("requirements.txt") || checks.Exists("pyproject.toml") && !checks.Exists("package.json"):
		d.Advise("download them: python -m playwright install")
	case checks.Exists("pnpm-lock.yaml"):
		d.Advise("download them: pnpm exec playwright install")
	default:
		d.Advise("download them: npx playwright install")
	}
	if libOS == "linux" {
		d.Advise("if the browser then lacks system libraries, add --with-deps to that command. It asks for your password")
	}
}

func jestEnvironment(t *Target, m []string, d *checks.Diagnosis) {
	switch {
	case strings.HasPrefix(m[1], ".") || strings.HasPrefix(m[1], "/") || filepath.IsAbs(m[1]):
		d.Advise("it's a path in this project: often a folder the build makes, so run the project's build first")
	default:
		d.Advise("it's a package: jest-environment-jsdom, for one, hasn't come with Jest since version 28. Add it to devDependencies")
	}
}

// onlyWindows are packages on PyPI with files for Windows alone, and no source to build from.
var onlyWindows = map[string]bool{"pywin32": true, "pypiwin32": true}

// pipClash: two packages want versions of a third that don't go together.
func pipClash(t *Target, r *Result) *checks.Diagnosis {
	i := strings.Index(r.Out, "The conflict is caused by:")
	if i < 0 {
		return nil
	}
	asked := regexp.MustCompile(`(?m)^\s+The user requested (([\w.-]+)\S*)`).FindAllStringSubmatch(r.Out[i:], -1)
	wants := regexp.MustCompile(`(?m)^\s+(\S+ \S+) depends on (([\w.-]+)[^\n]*)`).FindAllStringSubmatch(r.Out[i:], -1)
	if len(wants) == 0 || len(asked)+len(wants) < 2 {
		return nil
	}
	d := &checks.Diagnosis{Cause: "no set of versions fits every package the project asks for"}
	w := wants[0]
	if len(asked) > 0 {
		d.Cause = fmt.Sprintf("%s wants %s, and the project asks for %s", w[1], w[2], asked[0][1])
		if f, line := reqLine(asked[0][2]); f != "" {
			d.File, d.Line = f, line
		}
	} else if len(wants) > 1 {
		d.Cause = fmt.Sprintf("%s wants %s, and %s wants %s", w[1], w[2], wants[1][1], wants[1][2])
	}
	d.Advise("change the version the project asks for to one that fits both, or take the version off and let pip choose")
	d.Advise("in an old project, it's often a package with no version beside others that have one: today's release came long after them. Give it a version of the same time")
	return d
}

// pyo3TooOld: a Python package written in Rust has no ready-made file for this Python, and its
// source is from before that Python came out.
func pyo3TooOld(t *Target, r *Result) *checks.Diagnosis {
	m := checks.Find(`the configured Python interpreter version \(([\d.]+)\) is newer than PyO3's maximum supported version \(([\d.]+)\)`, r.Out)
	if m == nil {
		return nil
	}
	name := "one of the packages"
	if p := checks.Find(`one of the following issues with (\S+) \(([^)]+)\)`, r.Out); p != nil {
		name = p[1] + " " + p[2]
	} else if p := checks.Find("(?:Failed building wheel for |Failed to build `?)([\\w.-]+)(?:==([\\w.]+))?", r.Out); p != nil {
		name = strings.TrimSpace(p[1] + " " + p[2])
	}
	d := &checks.Diagnosis{Cause: fmt.Sprintf("%s is older than Python %s: it can be built for Python %s at the newest", name, m[1], m[2])}
	d.Advise("make the virtual environment with Python %s: uv venv --python %s, or pyenv", m[2], m[2])
	d.Advise("or update the package: newer releases may have a ready-made file for Python %s", m[1])
	return d
}

// bunError is how Bun prints a program's own uncaught error: no name, then where it was.
var bunError = regexp.MustCompile(`(?m)^error: (.+)\n(?:(?:Expected|Received).*\n|\s*\n)*\s+at .*[\w)]`)

// notBuilt: the missing file is in a folder that builds fill, so the package was never built.
func notBuilt(d *checks.Diagnosis, name string) bool {
	m := regexp.MustCompile(`^(.*[^/\\])[/\\]((?:dist|build|out)[/\\].*\.[cm]?js)$`).FindStringSubmatch(name)
	if m == nil || strings.HasPrefix(name, ".") || strings.Contains(name, "node_modules") {
		return false
	}
	d.Cause = fmt.Sprintf("%s hasn't been built: it has no %s", m[1], filepath.ToSlash(m[2]))
	d.Check("a build makes that file")
	d.Advise("run the build script of the package in that folder first. In a project of many packages, building from the top folder makes them all")
	return true
}

// taskFailed: a runner of many projects' scripts says whose failed, and nothing else was known.
func taskFailed(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find(`(?m)^ ?ERROR\s+(\S+)#([\w:-]+): command \(([^)]+)\)[^\n]* exited \((\d+)\)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("the %s task of %s failed, and Turborepo stopped the others", m[2], m[1]), Echo: true}
		d.Advise("run it alone to see its own error: npx turbo run %s --filter=%s", m[2], m[1])
		return d
	}
	if m := checks.Find(`(?m)^\s*Failed:\s+(\S+)#([\w:-]+)`, r.Out); m != nil && strings.Contains(r.Out, "Tasks: ") {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("the %s task of %s failed, and Turborepo stopped the others", m[2], m[1]), Echo: true}
		d.Advise("run it alone to see its own error: npx turbo run %s --filter=%s", m[2], m[1])
		return d
	}
	if i := strings.Index(r.Out, "\nFailed tasks:"); i >= 0 {
		var names []string
		for _, l := range regexp.MustCompile(`(?m)^- (\S+:\S+)$`).FindAllStringSubmatch(r.Out[i:], -1) {
			names = append(names, l[1])
		}
		if len(names) == 0 {
			return nil
		}
		d := &checks.Diagnosis{Cause: fmt.Sprintf("%d tasks failed, and Nx stopped: %s", len(names), strings.Join(names, ", ")), Echo: true}
		if len(names) == 1 {
			d.Cause = "the task " + names[0] + " failed, and Nx stopped"
		}
		d.Advise("run one alone to see its own error: npx nx run %s", names[0])
		return d
	}
	if m := checks.Find("(?m)ERR_PNPM_RECURSIVE_RUN_FIRST_FAIL\\s+(\\S+?)@\\S+ ([\\w:-]+): `", r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("the %s script of %s failed, and pnpm stopped the others", m[2], m[1]), Echo: true}
		d.Advise("run it alone to see its own error: pnpm --filter %s run %s", m[1], m[2])
		return d
	}
	return nil
}
