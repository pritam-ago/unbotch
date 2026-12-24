package plan

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var jvmServices = []struct{ dep, svc string }{{"postgresql", "postgres"}, {"mysql", "mysql"}, {"mongodb", "mongodb"},
	{"redis", "redis"}, {"jedis", "redis"}, {"lettuce", "redis"}, {"amqp", "rabbitmq"}, {"kafka", "kafka"}}

func scanJava(root, dir string) ([]*Part, bool) {
	pom, gradle := readIn(root, dir, "pom.xml"), readIn(root, dir, "build.gradle")+readIn(root, dir, "build.gradle.kts")
	if pom == "" && gradle == "" {
		return nil, false
	}
	if strings.Contains(pom, "<modules>") || strings.Contains(pom, "<packaging>pom</packaging>") {
		return nil, false // a parent: its modules are scanned on their own
	}
	tool, file, build := "mvn", "pom.xml", " package"
	if pom == "" {
		tool, file, build = "gradle", "build.gradle", " build"
		if ExistsIn(root, dir, "gradlew") {
			tool = "./gradlew"
		}
	} else if ExistsIn(root, dir, "mvnw") {
		tool = "./mvnw"
	}
	all := pom + gradle
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Build: tool + build, Test: tool + " test"}
	p.guess("build", file)
	p.guess("test", file)
	mainFile, _, _ := GrepIn(root, filepath.Join(dir, "src", "main"), 8, []string{".java", ".kt"}, regexp.MustCompile(`static void main\(|^fun main\(`))
	switch {
	case strings.Contains(all, "spring-boot") || strings.Contains(all, "org.springframework.boot"):
		p.Run, p.Port, p.role = tool+" spring-boot:run", 8080, "backend"
		if pom == "" {
			p.Run = tool + " bootRun"
		}
		p.guess("run", "Spring Boot in "+file)
		p.guess("port", "Spring Boot's default")
		res := filepath.Join("src", "main", "resources")
		if m := checks.Find(`(?m)^server\.port\s*=\s*(\d+)`, readIn(root, dir, filepath.Join(res, "application.properties"))); m != nil {
			p.Port = checks.Atoi(m[1])
			p.guess("port", "application.properties")
		} else if m := checks.Find(`(?m)^server:\s*\n(?:\s+.*\n)*?\s+port:\s*(\d+)`, readIn(root, dir, filepath.Join(res, "application.yml"))); m != nil {
			p.Port = checks.Atoi(m[1])
			p.guess("port", "application.yml")
		}
		for _, f := range []string{"application.properties", "application.yml"} {
			if m := checks.Find(`jdbc:(postgresql|mysql)://(?:localhost|127\.0\.0\.1)`, readIn(root, dir, filepath.Join(res, f))); m != nil {
				p.needFrom(map[string]string{"postgresql": "postgres", "mysql": "mysql"}[m[1]], f)
			}
		}
	case pom == "" && regexp.MustCompile(`\bapplication\b|mainClass`).MatchString(gradle):
		p.Run = tool + " run"
		p.guess("run", "the application plugin in "+file)
	case pom != "" && mainFile != "" && regexp.MustCompile(`<mainClass>|Main-Class`).MatchString(pom):
		src := readIn(root, ".", mainFile)
		class := strings.TrimSuffix(filepath.Base(mainFile), filepath.Ext(mainFile))
		if m := checks.Find(`(?m)^package\s+([\w.]+)`, src); m != nil {
			class = m[1] + "." + class
		}
		p.Run = tool + " compile exec:java -Dexec.mainClass=" + class
		p.guess("run", "main() in "+mainFile+", the main class pom.xml names")
	default:
		return nil, true
	}
	inMemory := regexp.MustCompile(`<artifactId>(?:h2|hsqldb)</artifactId>|com\.h2database|org\.hsqldb`).MatchString(all)
	for _, s := range jvmServices {
		if inMemory && (s.svc == "postgres" || s.svc == "mysql") {
			continue // it runs on an in-memory database; the others are optional profiles
		}
		if strings.Contains(strings.ToLower(all), s.dep) {
			p.needFrom(s.svc, file+" depends on "+s.dep)
		}
	}
	return []*Part{p}, false
}

func scanRust(root, dir string) ([]*Part, bool) {
	cargo := readIn(root, dir, "Cargo.toml")
	if !strings.Contains(cargo, "[package]") {
		return nil, false // nothing, or a workspace whose members are scanned on their own
	}
	if !ExistsIn(root, dir, filepath.Join("src", "main.rs")) && !strings.Contains(cargo, "[[bin]]") {
		return nil, true
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Build: "cargo build", Test: "cargo test", Run: "cargo run"}
	for _, k := range []string{"build", "test", "run"} {
		p.guess(k, "Cargo.toml with a binary")
	}
	if f, l, m := GrepIn(root, dir, 3, []string{".rs"}, regexp.MustCompile(`"(?:[\d.]+|localhost|\[::\])?:(\d{4,5})"`)); f != "" {
		p.Port, p.role = checks.Atoi(m[1]), "backend"
		p.guess("port", fmt.Sprintf("%s:%d", f, l))
	}
	for _, s := range []struct{ dep, svc string }{{"postgres", "postgres"}, {"mysql", "mysql"}, {"mongodb", "mongodb"}, {"redis", "redis"}} {
		if strings.Contains(cargo, s.dep) {
			p.needFrom(s.svc, "Cargo.toml mentions "+s.dep)
		}
	}
	return []*Part{p}, false
}

func scanC(root, dir string) ([]*Part, bool) {
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir}
	if cm := readIn(root, dir, "CMakeLists.txt"); cm != "" {
		m := checks.Find(`add_executable\(\s*([\w.-]+)`, cm)
		if m == nil {
			return nil, strings.Contains(cm, "add_library")
		}
		p.Build, p.Run = "cmake -B build && cmake --build build", "./build/"+m[1]
		p.guess("build", "CMakeLists.txt")
		p.guess("run", "add_executable("+m[1]+") in CMakeLists.txt")
		return []*Part{p}, false
	}
	cs, _ := filepath.Glob(filepath.Join(root, dir, "*.c"))
	cpps, _ := filepath.Glob(filepath.Join(root, dir, "*.cpp"))
	if mk := readIn(root, dir, "Makefile"); mk != "" && len(cs)+len(cpps) > 0 && regexp.MustCompile(`(?m)^run:`).MatchString(mk) {
		p.Build, p.Run = "make", "make run"
		p.guess("build", "Makefile")
		p.guess("run", "the Makefile's run target")
		return []*Part{p}, false
	}
	return nil, false
}
