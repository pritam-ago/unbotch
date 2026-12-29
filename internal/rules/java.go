package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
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

// wrapperRule: ./mvnw or ./gradlew is in the project but has no execute bit, as happens when a
// repo was committed from Windows. It runs before notFound, which would call it not installed.
func wrapperRule(t *Target, r *Result) *checks.Diagnosis {
	if runtime.GOOS == "windows" {
		return nil
	}
	path := ""
	if len(t.Cmd) > 0 && (r.StartErr != nil || regexp.MustCompile(`(?i)permission denied`).MatchString(r.Out)) {
		if base := filepath.Base(t.Cmd[0]); base == "mvnw" || base == "gradlew" {
			path = t.Cmd[0]
			if !strings.Contains(path, "/") {
				path = "./" + path
			}
		}
	}
	if path == "" {
		if m := checks.Find(`(?i)(?:^|[\s:'"])((?:\./)?(?:mvnw|gradlew))\b[^\n]*permission denied|permission denied[^\n]*\b((?:\./)?(?:mvnw|gradlew))\b`, r.Out); m != nil {
			path = m[1] + m[2]
			if !strings.Contains(path, "/") {
				path = "./" + path
			}
		}
	}
	if path == "" {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Mode().Perm()&0o111 != 0 {
		return nil
	}
	name := filepath.Base(path)
	d := &checks.Diagnosis{Cause: path + " exists but isn't executable, so the shell can't run it"}
	d.Check("%s is here, with permissions %s and no execute bit", path, st.Mode().Perm())
	d.Advise("this often happens when the repo was committed from Windows, where the execute bit isn't kept")
	// Changing a file's mode is asked about first, even with -y, so the fix is not Safe.
	d.Fixes = []checks.Fix{{Desc: "make " + path + " executable (chmod +x " + path + ")",
		Keep:  "commit the mode so the next clone gets it executable: git update-index --chmod=+x " + name,
		Apply: func() error { return os.Chmod(path, st.Mode().Perm()|0o111) }}}
	return d
}

func javaRules(t *Target, r *Result) *checks.Diagnosis {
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
	if m := regexp.MustCompile(`(?m)^(?:\[ERROR\] )?((?:[A-Za-z]:)?[^\s:]+\.java):\[?(\d+)[^\n]*?(?:error: |\] )(.+)$`).FindAllStringSubmatch(r.Out, -1); m != nil {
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
	ms := regexp.MustCompile(`(?m)^(?:Exception in thread "[^"]*" |Caused by: )?((?:\w+\.)+(\w+(?:Exception|Error)))(?:: (.*))?$`).FindAllStringSubmatch(r.Out, -1)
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
	if regexp.MustCompile(`JAVA_HOME is not set|JAVA_HOME environment variable is not defined correctly|JAVA_HOME is set to an invalid directory`).MatchString(r.Out) {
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
	if m := checks.Find(`release version (\d+) not supported|invalid (?:target|source) release: (\d+)`, r.Out); m != nil {
		want := m[1] + m[2]
		d := &checks.Diagnosis{Cause: "the build asks for Java " + want + ", and the JDK doing the build is older"}
		if v, err := checks.Quiet(10*time.Second, nil, "javac", "-version"); err == nil {
			d.Check("the javac here says: %s", strings.TrimSpace(v))
		}
		d.Advise("install JDK %s or newer and point JAVA_HOME at it, or lower the release in pom.xml or build.gradle", want)
		return d
	}
	return nil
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
