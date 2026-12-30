package plan

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var jvmServices = []struct{ dep, svc string }{{"postgresql", "postgres"}, {"mysql", "mysql"}, {"mongodb", "mongodb"},
	{"redis", "redis"}, {"jedis", "redis"}, {"lettuce", "redis"}, {"amqp", "rabbitmq"}, {"kafka", "kafka"},
	{"elasticsearch", "elasticsearch"}, {"mssql-jdbc", "sqlserver"}, {"cassandra", "cassandra"}, {"neo4j", "neo4j"}, {"mqtt", "mqtt"}, {"temporal-sdk", "temporal"}}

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
	} else if up := wrapperAbove(root, dir, "mvnw"); up != "" {
		tool = up
	}
	if tool == "gradle" {
		if up := wrapperAbove(root, dir, "gradlew"); up != "" {
			tool = up
		}
	}
	all := pom + gradle
	if pom == "" && regexp.MustCompile(`java-(?:library|platform)`).MatchString(gradle) && !bootPlugin(gradle) && !gradleApp.MatchString(gradle) {
		return nil, true
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Build: tool + build, Test: tool + " test"}
	p.guess("build", file)
	p.guess("test", file)
	mainFile, _, _ := GrepIn(root, filepath.Join(dir, "src", "main"), 8, []string{".java", ".kt"}, regexp.MustCompile(`static void main\(|^fun main\(`))
	sources, _, _ := GrepIn(root, filepath.Join(dir, "src", "main"), 8, []string{".java", ".kt"}, regexp.MustCompile(`\S`))
	if build := siblingBuild(root, dir, tool, pom); build != "" {
		p.Build = build
		p.guess("build", "pom.xml: it needs another module of this project")
	}
	switch {
	case strings.Contains(all, "spring-boot") && sources != "" && mainFile == "":
		return nil, true // code for Spring Boot apps, but no app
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
		}
		for _, f := range []string{"application.yml", "application.yaml"} {
			if m := checks.Find(`(?m)^server:\s*\n(?:\s+.*\n)*?\s+port:\s*(\d+)`, readIn(root, dir, filepath.Join(res, f))); m != nil {
				p.Port = checks.Atoi(m[1])
				p.guess("port", f)
			}
		}
		for _, f := range []string{"application.properties", "application.yml", "application.yaml"} {
			if m := checks.Find(`jdbc:(postgresql|mysql)://(?:localhost|127\.0\.0\.1)`, readIn(root, dir, filepath.Join(res, f))); m != nil {
				p.needFrom(map[string]string{"postgresql": "postgres", "mysql": "mysql"}[m[1]], f)
			}
		}
	case pom == "" && gradleApp.MatchString(gradle):
		p.Run = tool + " run"
		p.guess("run", "the application plugin in "+file)
		ktorPort(root, p, all)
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
			p.needPkg(s.svc, file+" depends on "+s.dep)
		}
	}
	return []*Part{p}, false
}

// ktorPort finds the port of a Ktor app: in its settings file, or where its code starts it.
func ktorPort(root string, p *Part, build string) {
	if !regexp.MustCompile(`io\.ktor|libs\.(?:plugins\.)?ktor`).MatchString(build) {
		return
	}
	for _, f := range []string{"application.yaml", "application.conf"} {
		f = "src/main/resources/" + f
		if m := checks.Find(`(?s)deployment\s*[:{].*?\bport\s*[:=]\s*"?(?:\$\w+:)?(\d{2,5})`, readIn(root, p.Folder, f)); m != nil {
			p.Port, p.role = checks.Atoi(m[1]), "backend"
			p.guess("port", filepath.ToSlash(filepath.Join(p.Folder, f)))
			return
		}
	}
	p.portIn(root, []string{".kt"}, `embeddedServer\(.*\bport\s*=\s*(\d{4,5})|^\s*port\s*=\s*(\d{4,5})`, 8080, "Ktor's usual port")
}

// siblingBuild is the command that builds a Maven module that needs another module of the
// project, with that one: mvn package in the module's own folder can't find it. "" when it
// needs none.
func siblingBuild(root, dir, tool, pom string) string {
	up := aboveHas(root, dir, "pom.xml")
	if pom == "" || up == "" || !strings.Contains(readIn(root, up, "pom.xml"), "<modules>") {
		return ""
	}
	parent := regexp.MustCompile(`(?s)<parent>.*?</parent>`)
	artifact := func(s string) string {
		if m := checks.Find(`<artifactId>\s*([\w.-]+)\s*</artifactId>`, parent.ReplaceAllString(s, "")); m != nil {
			return m[1]
		}
		return ""
	}
	self := artifact(pom)
	listed := false // Maven knows only the modules its pom.xml lists, and theirs
	here, _ := filepath.Rel(filepath.Join(root, up), filepath.Join(root, dir))
	for _, m := range regexp.MustCompile(`<module>\s*([\w./-]+)\s*</module>`).FindAllStringSubmatch(readIn(root, up, "pom.xml"), -1) {
		listed = listed || filepath.ToSlash(filepath.Clean(m[1])) == filepath.ToSlash(here)
	}
	if !listed {
		return ""
	}
	for _, m := range regexp.MustCompile(`<module>\s*([\w./-]+)\s*</module>`).FindAllStringSubmatch(readIn(root, up, "pom.xml"), -1) {
		other := artifact(readIn(root, filepath.Join(up, m[1]), "pom.xml"))
		if self == "" || other == "" || other == self || !regexp.MustCompile(`(?s)<dependency>(?:[^<]|<(?:/?groupId|artifactId)>)*<artifactId>\s*`+regexp.QuoteMeta(other)+`\s*</artifactId>`).MatchString(pom) {
			continue
		}
		rel, _ := filepath.Rel(filepath.Join(root, dir), filepath.Join(root, up, "pom.xml"))
		return tool + " -f " + filepath.ToSlash(rel) + " -pl :" + self + " -am install -DskipTests"
	}
	return ""
}

// gradleApp is Gradle's application plugin, by name or its block.
var gradleApp = regexp.MustCompile("(?m)['\"`]application['\"`]|^\\s*application\\s*(?:\\{|$)|mainClass")

// bootPlugin says whether a build file applies Spring Boot's plugin, which gives it bootRun.
func bootPlugin(gradle string) bool {
	for _, l := range strings.Split(gradle, "\n") {
		if (strings.Contains(l, "org.springframework.boot'") || strings.Contains(l, "org.springframework.boot\"") || strings.Contains(l, "plugins.spring.boot)")) && !strings.Contains(l, "apply false") {
			return true
		}
	}
	return false
}

// wrapperAbove finds mvnw or gradlew in a folder above a module: a project with modules keeps one
// at its root. "" when there's none.
func wrapperAbove(root, dir, name string) string {
	up := ""
	for d := dir; d != "." && d != "/" && d != ""; {
		d = filepath.ToSlash(filepath.Dir(d))
		up += "../"
		if ExistsIn(root, d, name) {
			return up + name
		}
	}
	return ""
}

func scanRust(root, dir string) ([]*Part, bool) {
	cargo := readIn(root, dir, "Cargo.toml")
	if !strings.Contains(cargo, "[package]") {
		return nil, false // nothing, or a workspace whose members are scanned on their own
	}
	if !ExistsIn(root, dir, filepath.Join("src", "main.rs")) && !strings.Contains(cargo, "[[bin]]") && !ExistsIn(root, dir, filepath.Join("src", "bin")) {
		return nil, true
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Build: "cargo build", Test: "cargo test", Run: "cargo run"}
	if hasTauri(root, dir) {
		up := filepath.ToSlash(filepath.Dir(dir))
		if pkg := ReadJSONPkg(filepath.Join(root, up, "package.json")); dir != "." && pkg != nil && tauriCLI(pkg) {
			return nil, false // the folder above runs it
		}
		p.Build, p.Test, p.Run = "", "", "cargo tauri dev"
		p.guess("run", "tauri.conf.json, with no Tauri command in package.json")
		return []*Part{p}, false
	}
	for _, k := range []string{"build", "test", "run"} {
		p.guess(k, "Cargo.toml with a binary")
	}
	if f, l, m := GrepIn(root, dir, 3, []string{".rs"}, regexp.MustCompile(`"(?:[\d.]+|localhost|\[::\])?:(\d{4,5})"`)); f != "" {
		p.Port, p.role = checks.Atoi(m[1]), "backend"
		p.guess("port", fmt.Sprintf("%s:%d", f, l))
	}
	if p.Port == 0 { // a clap argument: default_value = "8080" just above pub port: u16
		if f, l, _ := GrepIn(root, dir, 3, []string{".rs"}, regexp.MustCompile(`^\s*(?:pub\s+)?port\s*:\s*u16`)); f != "" {
			lines := strings.Split(readIn(root, ".", f), "\n")
			for i := l - 1; i >= 0 && i > l-10; i-- {
				if i < l-1 && regexp.MustCompile(`^\s*(?:pub\s+)?\w+\s*:\s*\S+,\s*$`).MatchString(lines[i]) {
					break // the field before it
				}
				if m := checks.Find(`default_value(?:_t)?\s*=\s*"?(\d{2,5})`, lines[i]); m != nil {
					p.Port, p.role = checks.Atoi(m[1]), "backend"
					p.guess("port", fmt.Sprintf("%s:%d", f, i+1))
					break
				}
			}
		}
	}
	if p.Port == 0 && regexp.MustCompile(`(?m)^rocket\s*=`).MatchString(cargo) {
		p.Port, p.role = 8000, "backend"
		p.guess("port", "Rocket's default")
	}
	if b := rustProgram(root, dir, cargo); b != "" {
		p.Run = "cargo run --bin " + b
		p.guess("run", "Cargo.toml: it has several programs")
	}
	// A build script that stops without a feature can say which to turn on.
	if m := checks.Find(`cargo (?:build|run) --features[ =]([\w,-]+)`, readIn(root, dir, "build.rs")); m != nil {
		for _, c := range []*string{&p.Build, &p.Test, &p.Run} {
			*c += " --features " + m[1]
		}
		p.guess("run", "Cargo.toml with a binary; build.rs asks for --features "+m[1])
	}
	for _, s := range []struct{ dep, svc string }{{"postgres", "postgres"}, {"mysql", "mysql"}, {"mongodb", "mongodb"}, {"redis", "redis"}} {
		if strings.Contains(cargo, s.dep) {
			p.needPkg(s.svc, "Cargo.toml mentions "+s.dep)
		}
	}
	return []*Part{p}, false
}
