package rules

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// Errors that builds and tests of public projects gave, in the tables' form (see morelangs.go).
// "any" is for programs of any language.
func init() {
	for l, s := range map[string][]says{
		"java": {
			{re: rx(`(?:Could not find artifact |\[ERROR\]\s+)([\w.-]+):([\w.-]+):(?:jar|pom|war)(?::[\w.-]+)?:([\w.-]+) (?:in |was not found in )`), say: "Maven can't find ${2} ${3}", fix: fixMavenArtifact},
			{re: rx(`No plugin found for prefix 'spring-boot'`), say: "this module's pom.xml doesn't have spring-boot-maven-plugin, so Maven doesn't know spring-boot:run", try: "a module without it is usually a library: run the module that has the main class. For an app, add the plugin: org.springframework.boot:spring-boot-maven-plugin"},
			{re: rx(`on project ([\w.-]+): Unable to find a suitable main class`), say: "${1} has no main class, so there's nothing to run: it's a library", try: "run the module whose class has main() and @SpringBootApplication"},
			{re: rx(`The plugin [\w.-]+:([\w.-]+):([\w.-]+) requires Maven version ([\d.]+)`), say: "${1} needs Maven ${3} or newer, and this Maven is older", fix: fixOldMaven},
			{re: rx(`com\.sun\.tools\.javac\.code\.TypeTag :: UNKNOWN|class lombok\.javac\.\S+ [^\n]*cannot access class com\.sun\.tools\.javac`), say: "the project's Lombok is too old for this Java: it reaches into the compiler, which changed", try: "set lombok.version to a release from this Java's year or later, or build with the Java the project was made for", fix: showJava},
			{re: rx(`\* What went wrong:\n(\d{2})(?:\.\d+)*\n`), say: "this project's Gradle can't run on Java ${1}: it's older than that Java", try: "point JAVA_HOME at an older JDK for this project, or update Gradle: https://docs.gradle.org/current/userguide/compatibility.html says which Gradle runs on which Java", fix: showGradle},
			{re: rx(`Could not initialize class org\.codehaus\.groovy\.(?:vmplugin|runtime|reflection)\S*`), say: "the project's Groovy is too old for this Java, and Spring or Gradle uses it", try: "run it with the Java it was made for (Java 8 or 11 for Spring Boot 2.0 to 2.4), or update Spring Boot", fix: showJava},
		},
		"dotnet": {
			{re: rx(`error NETSDK1243: Project '([^']+)' targets \.NET Framework`), say: "${1} is for .NET Framework, which runs only on Windows", try: "test the others by naming one: dotnet test path/to/one.csproj, or choose a target they share: dotnet test -f net10.0"},
			{re: rx(`error NU1015: The following PackageReference item\(s\) do not have a version specified: ([^\r\n\[]+)`), say: "${1} has no version in the project file", try: "add Version=\"...\" to its PackageReference, or a PackageVersion for it in Directory.Packages.props. When the project builds that package itself, build that part first"},
		},
		"php": {
			{re: rx(`requires php (.+?) -> your php version \(([\d.]+\d)[^)]*\) does not satisfy`), say: "packages in composer.lock need PHP ${1}, and this is PHP ${2}", try: "use a PHP that fits for this project. Or composer update, which looks for newer packages and can change how they work"},
			{re: rx(`Command "test" is not defined\.`), say: "this Laravel has no artisan test: that came with Laravel 7", try: "run PHPUnit itself: php vendor/bin/phpunit"},
			{re: rx(`Pest must be run through its own binary`), say: "the tests are written for Pest, which PHPUnit's command can't run", try: "php vendor/bin/pest"},
			{re: rx(`Could not open input file: (vendor/bin/([\w.-]+))`), say: "there's no ${1}: the project's packages aren't installed, or ${2} isn't one of them", try: "composer install. If that's done, look for the test command in composer.json's scripts, or add it: composer require --dev for the package that has ${2}"},
		},
		"node": {
			{re: rx(`Package "([^"]+)" refers to a non-existing file '"([^"]+)"'`), say: "package.json takes ${1} from a folder that isn't there: ${2}", fix: fixFileDep},
		},
		"any": {
			{re: rx(`Missing X server or \$DISPLAY|cannot open display:|no display name and no \$DISPLAY environment variable`), say: "the program opens a window, and there's no screen here for it", try: "on a server or in CI, give it a pretend one: xvfb-run -a, in front of the command (it's in the xvfb package)"},
		},
	} {
		langSays[l] = append(langSays[l], s...)
	}
	langSays["elixir"] = append([]says{{re: rx(`could not find application file: (ssh|ssl|inets|xmerl|os_mon|observer|wx|tools|mnesia|public_key|runtime_tools|dialyzer|eunit|parsetools)\.app`), say: "this Erlang doesn't have its ${1} part", try: "Debian and Ubuntu ship Erlang in pieces: sudo apt install erlang-${1}, or all of it with erlang"}}, langSays["elixir"]...)
}

func fixMavenArtifact(t *Target, m []string, d *checks.Diagnosis) {
	root, wrapper := mavenRoot()
	if root != "" && isModule(root, m[2]) {
		d.Cause = m[2] + " is another module of this project, and it hasn't been built here yet"
		d.Check("its pom.xml is in this project")
		mvn := "mvn"
		if wrapper != "" {
			mvn = wrapper
		}
		args := []string{"-f", root, "-pl", ":" + m[2], "-am", "install", "-DskipTests"}
		d.Fixes = []checks.Fix{{Desc: "build it first (" + mvn + " " + strings.Join(args, " ") + ")", Does: "puts the project's own modules in Maven's folder, ~/.m2, and downloads what they need",
			Apply: func() error { return checks.Loud(mvn, args...) }}}
		return
	}
	d.Advise("check its name and version in pom.xml, and that the repository it comes from is listed there")
	if strings.Contains(m[0], "was not found in") {
		d.Advise("Maven remembers a failed download: add -U to try again")
	}
}

// mavenRoot finds the highest pom.xml with modules, from this folder up, and its wrapper.
func mavenRoot() (pom, wrapper string) {
	name := "mvnw"
	if runtime.GOOS == "windows" {
		name = "mvnw.cmd"
	}
	for d, i := ".", 0; i < 6; d, i = filepath.Join(d, ".."), i+1 {
		b, err := os.ReadFile(filepath.Join(d, "pom.xml"))
		if err != nil {
			break
		}
		if strings.Contains(string(b), "<modules>") {
			pom, wrapper = filepath.Join(d, "pom.xml"), ""
			if w, err := filepath.Abs(filepath.Join(d, name)); err == nil && checks.Exists(w) {
				wrapper = w
			}
		}
	}
	return pom, wrapper
}

var parentTag = checks.Rx(`(?s)<parent>.*?</parent>`)

// isModule says whether a pom.xml under root's folder is for the artifact.
func isModule(root, artifact string) bool {
	found := false
	base := filepath.Dir(root)
	filepath.WalkDir(base, func(p string, e os.DirEntry, err error) error {
		if err != nil || found {
			return filepath.SkipAll
		}
		if e.IsDir() && p != base && (e.Name() == "target" || e.Name() == "src" || e.Name() == "node_modules" || strings.HasPrefix(e.Name(), ".")) {
			return filepath.SkipDir
		}
		if e.Name() == "pom.xml" {
			b, _ := os.ReadFile(p)
			m := checks.Find(`<artifactId>\s*([^<\s]+)\s*</artifactId>`, parentTag.ReplaceAllString(string(b), ""))
			found = m != nil && m[1] == artifact
		}
		return nil
	})
	return found
}

func fixOldMaven(t *Target, m []string, d *checks.Diagnosis) {
	for _, f := range checks.ReadLines(filepath.Join(".mvn", "wrapper", "maven-wrapper.properties")) {
		if v := checks.Find(`apache-maven-([\d.]+)-bin`, f); v != nil {
			d.Check("the project's wrapper downloads Maven %s", v[1])
			d.Advise("change it: ./mvnw wrapper:wrapper -Dmaven=%s, or a newer one", m[3])
			return
		}
	}
	d.Advise("update Maven: https://maven.apache.org/download.cgi, and check with mvn -v")
}

func showJava(t *Target, m []string, d *checks.Diagnosis) {
	if v := javaMajor(t, "java"); v > 0 {
		d.Check("java on your PATH is Java %d", v)
	}
}

func showGradle(t *Target, m []string, d *checks.Diagnosis) {
	for _, dir := range []string{".", "..", filepath.Join("..", "..")} {
		for _, l := range checks.ReadLines(filepath.Join(dir, "gradle", "wrapper", "gradle-wrapper.properties")) {
			if v := checks.Find(`gradle-([\d.]+)-`, l); v != nil {
				d.Check("the project uses Gradle %s", v[1])
				return
			}
		}
	}
}

func fixFileDep(t *Target, m []string, d *checks.Diagnosis) {
	if p := filepath.ToSlash(m[2]); strings.Contains(p, "/deps/") {
		d.Advise("deps is where Elixir's packages go: run mix deps.get in the project's folder first")
		return
	}
	d.Advise("build or fetch that folder first (a git submodule: git submodule update --init), or correct the path in package.json")
}
