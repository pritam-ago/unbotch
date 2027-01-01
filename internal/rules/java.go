package rules

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var javaImport = map[string]string{"List": "java.util.List", "ArrayList": "java.util.ArrayList", "Map": "java.util.Map",
	"HashMap": "java.util.HashMap", "Set": "java.util.Set", "HashSet": "java.util.HashSet", "Scanner": "java.util.Scanner",
	"Arrays": "java.util.Arrays", "Collections": "java.util.Collections", "Random": "java.util.Random",
	"Queue": "java.util.Queue", "LinkedList": "java.util.LinkedList", "PriorityQueue": "java.util.PriorityQueue",
	"Stack": "java.util.Stack", "Deque": "java.util.Deque", "ArrayDeque": "java.util.ArrayDeque", "TreeMap": "java.util.TreeMap",
	"Iterator": "java.util.Iterator", "Optional": "java.util.Optional", "File": "java.io.File", "IOException": "java.io.IOException",
	"BufferedReader": "java.io.BufferedReader", "InputStreamReader": "java.io.InputStreamReader", "FileReader": "java.io.FileReader",
	"Files": "java.nio.file.Files", "Path": "java.nio.file.Path", "Collectors": "java.util.stream.Collectors", "LocalDate": "java.time.LocalDate"}

func javaRules(t *Target, r *Result) *checks.Diagnosis {
	// Spring Initializr's build.gradle asks for one Java release (a "toolchain"), and Gradle
	// won't use another one, even a newer one, unless it may download the one asked for.
	if m := checks.Find(`Cannot find a Java installation on your machine \([^)]*\) matching: \{languageVersion=(\d+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("the build asks for Java %s, and Gradle can't find a Java %s on this machine", m[1], m[1])}
		if have := javaMajor(t, javaOnPath(t)); have > 0 {
			d.Check("the java on your PATH is Java %d. Gradle uses only the release build.gradle names (its toolchain)", have)
		}
		d.Advise("install Java %s (a JDK, from adoptium.net or your package manager), then run again", m[1])
		d.Advise("or let Gradle download it: add to settings.gradle  plugins { id 'org.gradle.toolchains.foojay-resolver-convention' version '1.0.0' }")
		return d
	}
	if m := checks.Find(`Task '([\w:-]+)' not found in (?:root )?project '([^']*)'`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: fmt.Sprintf("Gradle has no task called %q in this project", m[1])}
		b, _ := os.ReadFile("build.gradle")
		k, _ := os.ReadFile("build.gradle.kts")
		if n := len(t.Cmd) - 1; m[1] == "run" && n > 0 && t.Cmd[n] == "run" && strings.Contains(string(b)+string(k), "org.springframework.boot") {
			d.Check("this is a Spring Boot project: its Gradle plugin starts the app with the task bootRun")
			d.Fixes = []checks.Fix{{Desc: "run the bootRun task instead", Safe: true, Keep: "start it with: " + t.Cmd[0] + " bootRun",
				Apply: func() error { t.Cmd[n] = "bootRun"; return nil }}}
			return d
		}
		d.Advise("list the tasks this project has: %s tasks", t.Cmd[0])
		return d
	}
	if m := checks.Find(`class file version (\d+)[\s\S]*?up to (\d+)`, r.Out); m != nil {
		return &checks.Diagnosis{Cause: fmt.Sprintf("this was built for Java %d, but you're running Java %d", checks.Atoi(m[1])-44, checks.Atoi(m[2])-44),
			Advice: []string{fmt.Sprintf("install Java %d or newer, or rebuild it with your version", checks.Atoi(m[1])-44)}}
	}
	if m := checks.Find(`Could not find or load main class (\S+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "Java can't find the class " + m[1]}
		if f := checks.FindFile(m[1][strings.LastIndex(m[1], ".")+1:] + ".java"); f != "" {
			d.Check("its source is at %s, so it probably isn't compiled", f)
			d.Fixes = []checks.Fix{{Desc: "run the source file directly", Safe: true, Keep: "use: java " + f,
				Apply: func() error { t.Cmd = []string{"java", f}; return nil }}}
		}
		return d
	}
	if m := checks.Pat(`(?m)^(?:\[ERROR\] )?((?:[A-Za-z]:)?[^\s:]+\.java):\[?(\d+)[^\n]*?(?:error: |\] )(.+)$`).FindAllStringSubmatch(r.Out, -1); m != nil {
		msg := m[0][3]
		d := &checks.Diagnosis{Cause: "it doesn't compile: " + msg, File: m[0][1], Line: checks.Atoi(m[0][2])}
		if s := checks.Find(`symbol:\s+(\w+) (\w+)`, r.Out); s != nil && msg == "cannot find symbol" {
			d.Cause = fmt.Sprintf("it doesn't compile: Java doesn't know the %s %s", s[1], s[2])
			if imp := javaImport[s[2]]; imp != "" {
				d.Advise("add this at the top: import %s;", imp)
			} else if n := checks.ClosestIdent(s[2], d.File); n != "" {
				d.Check("a similar name in this file: %s", n)
			}
		}
		return d
	}
	ms := checks.Pat(`(?m)^(?:Exception in thread "[^"]*" |Caused by: )?((?:\w+\.)+(\w+(?:Exception|Error)))(?:: (.*))?$`).FindAllStringSubmatch(r.Out, -1)
	if ms == nil {
		return nil
	}
	m := ms[len(ms)-1] // the last "Caused by" is the real one
	kind, msg := m[2], m[3]
	if kind == "FileNotFoundException" || kind == "NoSuchFileException" {
		return nil
	}
	d := &checks.Diagnosis{Cause: strings.TrimSuffix(kind+": "+msg, ": ")}
	switch kind {
	case "NullPointerException":
		if b := checks.Find(`because (.+) is null`, msg); b != nil {
			d.Cause = b[1] + " is null, and the code used it"
		}
		d.Advise("check where it should have been given a value")
	case "ArrayIndexOutOfBoundsException", "IndexOutOfBoundsException", "StringIndexOutOfBoundsException":
		d.Cause = "it asked for a position past the end: " + msg
		d.Advise("loops usually need < length, not <= length")
	case "InputMismatchException", "NumberFormatException":
		d.Cause = "it expected a number and got something else (" + msg + ")"
	case "ConcurrentModificationException":
		d.Cause = "a collection was changed while a loop was going through it"
		d.Advise("use removeIf, or an Iterator's own remove()")
	case "StackOverflowError":
		d.Cause = "a method keeps calling itself and never stops"
	case "OutOfMemoryError":
		d.Cause = "Java ran out of memory"
	case "ClassNotFoundException", "NoClassDefFoundError":
		d.Cause = "a class is missing when the program runs: " + msg
		d.Advise("its library isn't on the classpath. Add the dependency, or pass its .jar with -cp")
	}
	return d
}

func javaMore(t *Target, r *Result) *checks.Diagnosis {
	if checks.Pat(`JAVA_HOME is not set|JAVA_HOME environment variable is not defined correctly|JAVA_HOME is set to an invalid directory`).MatchString(r.Out) {
		d := &checks.Diagnosis{Cause: "JAVA_HOME doesn't point at a Java installation"}
		if home := javaHome(); home != "" {
			d.Check("java on your PATH lives in %s", home)
			d.Fixes = []checks.Fix{{Desc: "set JAVA_HOME to " + home + " for this run", Safe: true,
				Keep:  "set JAVA_HOME in your system's environment variables",
				Apply: func() error { t.setEnv("JAVA_HOME", home); return nil }}}
			return d
		}
		d.Check("there's no java on your PATH either")
		d.Advise("install a JDK (adoptium.net), then set JAVA_HOME to its folder")
		return d
	}
	// javac also reports a minimum supported source/target option when an
	// old language level has been removed. Keep that explicit evidence.
	if m := checks.Find(`(?:Source|Target) option (\d+) is no longer supported\. Use (\d+) or later\.(?:\s|$)`, r.Out); m != nil {
		want, wantErr := strconv.Atoi(m[1])
		minimum, minErr := strconv.Atoi(m[2])
		if wantErr != nil || minErr != nil || want <= 0 || minimum <= want {
			return nil
		}
		return javaRelease(t, want, minimum)
	}
	if m := checks.Find(`release version (\d+) not supported|invalid (?:target|source) release: (\d+)(?:\s|$)`, r.Out); m != nil {
		want, err := strconv.Atoi(m[1] + m[2])
		if err != nil || want <= 0 {
			return nil
		}
		return javaRelease(t, want, 0)
	}
	return nil
}

// javaRelease compares the requested release with the Java installations
// visible to the build. Their runtime versions are clues, not proof of which
// compiler a build tool selected (e.g. through a toolchain).
func javaRelease(t *Target, want, minimum int) *checks.Diagnosis {
	d := &checks.Diagnosis{Cause: fmt.Sprintf("the build asks for Java %d, but its compiler doesn't support that release", want)}
	newer, sameOrOlder := false, false
	report := func(label, command string) {
		if got := javaMajor(t, command); got > 0 {
			newer = newer || got > want
			sameOrOlder = sameOrOlder || got <= want
			relation := "requested release"
			switch {
			case got < want:
				relation = fmt.Sprintf("older than Java %d", want)
			case got > want:
				relation = fmt.Sprintf("newer than Java %d", want)
			}
			d.Check("%s: Java %d (%s)", label, got, relation)
		} else {
			d.Check("%s: couldn't check the Java version", label)
		}
	}

	home, _ := javaEnv(t, "JAVA_HOME")
	if home != "" {
		// Use the Java executable under JAVA_HOME, not whatever happens to be
		// first on PATH. Do not run a relative path from the project.
		command := ""
		if filepath.IsAbs(home) {
			command = filepath.Join(home, "bin", "java")
			if runtime.GOOS == "windows" {
				command += ".exe"
			}
		}
		report("JAVA_HOME", command)
	}
	report("java on PATH", javaOnPath(t))

	// A newer runtime is not necessarily a compatible compiler: newer JDKs
	// can drop old releases, and build toolchains may select a different JDK.
	direct := len(t.Cmd) > 0 && checks.ToolName(t.Cmd[0]) == "javac"
	if direct {
		d.Advise("check javac -version for the compiler on PATH (or the explicit compiler path)")
	} else {
		d.Advise("check the JDK the build actually uses (mvn -version or Maven/Gradle toolchain settings)")
	}
	if minimum > 0 {
		d.Advise("the compiler says this release is no longer supported; raise the configured source/target release to Java %d or later, or use an older JDK that still supports Java %d", minimum, want)
	} else if newer && !sameOrOlder {
		d.Advise("a newer JDK may have dropped support for Java %d; raise --release (or the configured source/target release), or use an older JDK that still supports Java %d", want, want)
	} else if direct {
		d.Advise("if it's older, use a JDK %d or newer that supports the requested release and put its bin directory on PATH, or lower the release", want)
	} else {
		d.Advise("if it's older, use JDK %d or newer that supports the requested release and point JAVA_HOME at it, or lower the release in pom.xml or build.gradle", want)
	}
	return d
}

// javaEnv observes extra environment values on the target before the shell's
// environment. Like exec.Cmd.Env, the last override wins.
func javaEnv(t *Target, key string) (string, bool) {
	for i := len(t.Env) - 1; i >= 0; i-- {
		k, v, ok := strings.Cut(t.Env[i], "=")
		if ok && (k == key || runtime.GOOS == "windows" && strings.EqualFold(k, key)) {
			return v, true
		}
	}
	return os.Getenv(key), false
}

func javaOnPath(t *Target) string {
	path, overridden := javaEnv(t, "PATH")
	if !overridden {
		command, err := exec.LookPath("java")
		if err != nil || !filepath.IsAbs(command) {
			return ""
		}
		return command
	}
	// exec.Command normally resolves PATH in the parent process, not the
	// child environment. Check the target's PATH when it was overridden.
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		command := filepath.Join(dir, "java")
		if runtime.GOOS == "windows" {
			command += ".exe"
		}
		if found, err := exec.LookPath(command); err == nil {
			return found
		}
	}
	return ""
}

func javaMajor(t *Target, command string) int {
	if command == "" {
		return 0
	}
	out, err := checks.Quiet(10*time.Second, t.Env, command, "-version")
	if err != nil {
		return 0
	}
	// Java 8 and earlier use 1.x; modern java/openjdk versions use their
	// release number directly, including early-access versions (e.g. 27-ea).
	m := checks.Find(`(?m)^(?:java|openjdk)(?: version)? "?([0-9]+)(?:\.([0-9]+))?`, out)
	if m == nil {
		return 0
	}
	major := m[1]
	if major == "1" && m[2] != "" {
		major = m[2]
	}
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n
}

// javaHome asks the java on PATH where it lives. Links like Oracle's javapath hide that folder.
func javaHome() string {
	if !checks.Has("java") {
		return ""
	}
	out, _ := checks.Quiet(10*time.Second, nil, "java", "-XshowSettings:properties", "-version")
	if m := checks.Find(`(?m)^\s*java\.home = (.+?)\s*$`, out); m != nil && checks.Exists(m[1]) {
		return m[1]
	}
	return ""
}
