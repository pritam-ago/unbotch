package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// Plans for Elixir, Dart and Flutter, Scala, Swift, Clojure, Haskell, Zig, Perl, Lua and R. Kotlin
// projects are built by Gradle or Maven, so scanJava has them.

// depSvc is a dependency, as a pattern in the project's file, and the service it's a client of.
type depSvc struct{ dep, svc string }

func (p *Part) needDeps(text, file string, ds []depSvc) {
	for _, d := range ds {
		if m := checks.Find(`(?m)`+d.dep, text); m != nil {
			p.needPkg(d.svc, file+" depends on "+strings.Trim(m[0], "\"'{}:[](, \t\n"))
		}
	}
}

// portIn sets the part's port to the first one re finds in its source, or else to usual.
func (p *Part) portIn(root string, exts []string, re string, usual int, whose string) {
	if f, l, m := grepPort(root, p.Folder, 10, exts, regexp.MustCompile(re)); f != "" {
		p.Port, p.role = checks.Atoi(strings.Join(m[1:], "")), "backend"
		p.guess("port", fmt.Sprintf("%s:%d", f, l))
	} else if usual > 0 {
		p.Port, p.role = usual, "backend"
		p.guess("port", whose)
	}
}

func langPart(root, dir, file, install, build, test string) *Part {
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Install: install, Build: build, Test: test}
	for k, v := range map[string]string{"install": install, "build": build, "test": test} {
		if v != "" {
			p.guess(k, file)
		}
	}
	return p
}

// ifIn is cmd when dir has one of names, else "".
func ifIn(root, dir, cmd string, names ...string) string {
	for _, n := range names {
		if ExistsIn(root, dir, n) {
			return cmd
		}
	}
	return ""
}

// aboveHas finds a folder above dir, inside root, with one of names. "" when there's none.
func aboveHas(root, dir string, names ...string) string {
	for d := dir; d != "." && d != "/" && d != ""; {
		d = filepath.ToSlash(filepath.Dir(d))
		if ifIn(root, d, "yes", names...) != "" {
			return d
		}
	}
	return ""
}

func scanElixir(root, dir string) ([]*Part, bool) {
	mix := hashComment.ReplaceAllString(readIn(root, dir, "mix.exs"), "")
	if mix == "" || strings.Contains(mix, "../../_build") { // an umbrella's app: the umbrella runs it
		return nil, false
	}
	deps := mix
	if strings.Contains(mix, "apps_path") {
		apps, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), "apps", "*", "mix.exs"))
		for _, a := range apps {
			rel, _ := filepath.Rel(root, a)
			deps += "\n" + hashComment.ReplaceAllString(readIn(root, ".", rel), "")
		}
	}
	has := func(dep string) bool { return strings.Contains(deps, "{:"+dep+",") }
	p := langPart(root, dir, "mix.exs", "mix deps.get", "", ifIn(root, dir, "mix test", "test", "apps"))
	if strings.Contains(mix, "package:") && !strings.Contains(mix, "releases:") { // it's published to hex.pm for other projects
		return nil, true
	}
	switch {
	case has("phoenix") && regexp.MustCompile(`\bmod:\s*\{`).MatchString(deps):
		p.Run = "mix phx.server"
		p.guess("run", "a Phoenix app, by mix.exs")
		p.Port, p.role = 4000, "backend"
		p.guess("port", "Phoenix's default")
		for _, f := range []string{"config/dev.exs", "config/runtime.exs", "config/config.exs"} {
			if f, l, m := grepPort(root, filepath.ToSlash(filepath.Join(dir, f)), 1, []string{".exs"}, regexp.MustCompile(`http:.*\bport:[^,\]]*?(\d{4,5})|"(?:HTTP_)?PORT"[^\d\n]*(\d{4,5})`)); f != "" {
				p.Port = checks.Atoi(m[1] + m[2])
				p.guess("port", fmt.Sprintf("%s:%d", f, l))
				break
			}
		}
	case regexp.MustCompile(`\bmod:\s*\{`).MatchString(mix):
		p.Run = "mix run --no-halt"
		p.guess("run", "mix.exs names the module that starts it")
		p.portIn(root, []string{".ex", ".exs"}, `\bport:[^,\]]*?(\d{4,5})`, 0, "")
	default:
		return nil, true
	}
	switch {
	case regexp.MustCompile(`"?ecto\.setup"?:`).MatchString(mix):
		p.Setup = []string{"mix ecto.setup"}
		p.guess("setup", "the ecto.setup alias in mix.exs")
	case has("ecto_sql"):
		p.Setup = []string{"mix ecto.create", "mix ecto.migrate"}
		p.guess("setup", "Ecto's tasks")
	}
	if ExistsIn(root, dir, "assets/package.json") {
		p.Setup = append(p.Setup, "npm install --prefix assets")
		p.guess("setup", strings.TrimPrefix(p.Why["setup"]+"; ", "; ")+"assets/package.json")
	}
	p.needDeps(deps, "mix.exs", []depSvc{{`\{:postgrex,`, "postgres"}, {`\{:myxql,`, "mysql"}, {`\{:tds,`, "sqlserver"}, {`\{:mongodb(?:_driver)?,`, "mongodb"},
		{`\{:redix,`, "redis"}, {`\{:(?:amqp|broadway_rabbitmq),`, "rabbitmq"}, {`\{:(?:brod|kafka_ex|broadway_kafka),`, "kafka"}, {`\{:(?:ch|ecto_ch),`, "clickhouse"}, {`\{:xandra,`, "cassandra"}, {`\{:gnat,`, "nats"}})
	envNeeds(root, dir, p)
	return []*Part{p}, false
}

func scanDart(root, dir string) ([]*Part, bool) {
	pub := hashComment.ReplaceAllString(readIn(root, dir, "pubspec.yaml"), "")
	if pub == "" {
		return nil, false
	}
	has := func(dep string) bool { return regexp.MustCompile(`(?m)^\s+` + dep + `:`).MatchString(pub) }
	flutter := regexp.MustCompile(`(?m)^\s+sdk:\s*flutter\b`).MatchString(pub)
	tool := "dart"
	if flutter {
		tool = "flutter"
	}
	p := langPart(root, dir, "pubspec.yaml", tool+" pub get", "", ifIn(root, dir, tool+" test", "test"))
	bins, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), "bin", "*.dart"))
	switch {
	case flutter:
		if !ExistsIn(root, dir, "lib/main.dart") || ifIn(root, dir, "yes", "android", "ios", "web", "linux", "macos", "windows") == "" {
			return nil, true
		}
		p.Run = "flutter run"
		p.guess("run", "a Flutter app, by pubspec.yaml and lib/main.dart")
	case has("dart_frog") && !ExistsIn(root, dir, "routes"):
		return nil, true
	case has("dart_frog"):
		p.Run, p.Port, p.role = "dart_frog dev", 8080, "backend"
		p.guess("run", "dart_frog in pubspec.yaml")
		p.guess("port", "Dart Frog's default")
	case has("jaspr") && ExistsIn(root, dir, "lib/main.dart"):
		p.Run, p.Port, p.role = "jaspr serve", 8080, "frontend"
		p.guess("run", "jaspr in pubspec.yaml")
		p.guess("port", "Jaspr's default")
	default:
		f := ""
		for _, b := range bins {
			if n := filepath.Base(b); len(bins) == 1 || n == "server.dart" || n == "main.dart" && f == "" {
				f = "bin/" + n
			}
		}
		if f == "" || !regexp.MustCompile(`^bin/[\w.-]+$`).MatchString(f) || strings.Contains(pub, "\nexecutables:") {
			return nil, true
		}
		p.Run = "dart run " + f
		p.guess("run", f)
		src := readIn(root, dir, f)
		for i, l := range strings.Split(src, "\n") {
			if m := checks.Find(`(?i)\bport\b.*?(\d{4,5})`, l); m != nil && !servicePort(m[1]) {
				p.Port, p.role = checks.Atoi(m[1]), "backend"
				p.guess("port", fmt.Sprintf("%s:%d", filepath.ToSlash(filepath.Join(dir, f)), i+1))
				break
			}
		}
		if p.Port == 0 && (has("shelf") || has("serverpod")) {
			p.Port, p.role = 8080, "backend"
			p.guess("port", "the usual port for a Dart server")
		}
	}
	if has("build_runner") {
		if g, _, _ := GrepIn(root, filepath.ToSlash(filepath.Join(dir, "lib")), 6, []string{".dart"}, regexp.MustCompile(`GENERATED CODE - DO NOT MODIFY`)); g == "" {
			p.Setup = []string{"dart run build_runner build"}
			p.guess("setup", "build_runner in pubspec.yaml, and no generated code yet")
		}
	}
	p.needDeps(pub, "pubspec.yaml", []depSvc{{`^\s+postgres:`, "postgres"}, {`^\s+(?:mysql1|mysql_client):`, "mysql"}, {`^\s+mongo_dart:`, "mongodb"}, {`^\s+redis:`, "redis"}, {`^\s+dart_amqp:`, "rabbitmq"}, {`^\s+serverpod:`, "postgres"}})
	if !flutter {
		envNeeds(root, dir, p)
	}
	return []*Part{p}, false
}

const scalaMain = `extends\s+(?:\w+\s+with\s+)*(?:App|IOApp|ZIOAppDefault|ZIOApp|JFXApp3?|cask\.MainRoutes|cask\.Main)\b|\bdef main\(\s*args|@main\b|with App\b`

func scanScala(root, dir string) ([]*Part, bool) {
	sbt := readIn(root, dir, "build.sbt")
	if sbt == "" {
		if !ExistsIn(root, dir, "project.scala") {
			return nil, false
		}
		p := langPart(root, dir, "project.scala", "", "", "")
		p.Run = "scala run ."
		p.guess("run", "project.scala: a Scala CLI project")
		p.portIn(root, []string{".scala"}, scalaPort, 0, "")
		return []*Part{p}, false
	}
	all := sbt + "\n" + readIn(root, dir, "project/Dependencies.scala") + "\n" + readIn(root, dir, "project/plugins.sbt")
	p := langPart(root, dir, "build.sbt", "", "sbt compile", "sbt test")
	scala := []string{".scala"}
	switch {
	case strings.Contains(sbt, "PlayScala") || strings.Contains(sbt, "PlayJava"):
		p.Run, p.Port, p.role = "sbt run", 9000, "backend"
		p.guess("run", "a Play app, by build.sbt")
		p.guess("port", "Play's default")
	default:
		f, _, _ := GrepIn(root, filepath.ToSlash(filepath.Join(dir, "src/main")), 9, scala, regexp.MustCompile(scalaMain))
		if f == "" {
			f, _, _ = GrepIn(root, filepath.ToSlash(filepath.Join(dir, "app")), 9, scala, regexp.MustCompile(scalaMain))
		}
		p.Run = "sbt run"
		if f == "" { // a module of the build with a program in it, when only one has
			var mods []string
			for _, m := range regexp.MustCompile("lazy val (\\w+)\\s*=\\s*\\(?\\s*project(?:\\s+in\\s+|\\.in\\(\\s*)file\\(\\s*\"([\\w./-]+)\"").FindAllStringSubmatch(sbt, -1) {
				if m[2] == "." || regexp.MustCompile(`(?i)example|bench|test|docs?$`).MatchString(m[2]) {
					continue
				}
				if g, _, _ := GrepIn(root, filepath.ToSlash(filepath.Join(dir, m[2])), 9, scala, regexp.MustCompile(scalaMain)); g != "" {
					mods, f = append(mods, m[1]), g
				}
			}
			if len(mods) != 1 {
				return nil, true
			}
			p.Run = "sbt " + mods[0] + "/run"
		}
		p.guess("run", "the program in "+f)
		if p.portIn(root, scala, scalaPort, 0, ""); p.Port == 0 {
			p.portIn(root, []string{".conf"}, `(?i)^\s*(?:http[.-]?)?port\s*[=:]\s*"?(\d{4,5})`, 0, "")
		}
	}
	p.needDeps(strings.ToLower(all), "build.sbt", []depSvc{{`"postgresql"|"doobie-postgres"|"skunk-core"`, "postgres"}, {`"mysql-connector-j(?:ava)?"`, "mysql"}, {`"(?:mongo-scala-driver|reactivemongo|mongo4cats-core)"`, "mongodb"},
		{`"(?:redis4cats-effects|jedis|lettuce-core|zio-redis|rediscala)"`, "redis"}, {`"(?:fs2-kafka|kafka-clients|zio-kafka|akka-stream-kafka|pekko-connectors-kafka)"`, "kafka"}, {`"elastic4s-[\w-]+"`, "elasticsearch"}, {`"(?:amqp-client|fs2-rabbit)"`, "rabbitmq"}})
	envNeeds(root, dir, p)
	return []*Part{p}, false
}

const scalaPort = `port"(\d{4,5})"|(?:Port\.fromInt|defaultWithPort|\.port)\(\s*(\d{4,5})|newServerAt\([^,]+,\s*(\d{4,5})|def port\b.*?(\d{4,5})|bindHttp\(\s*(\d{4,5})`

func scanSwift(root, dir string) ([]*Part, bool) {
	pkg := readIn(root, dir, "Package.swift")
	if pkg == "" {
		return nil, false
	}
	server := regexp.MustCompile(`vapor/vapor(?:\.git)?"|hummingbird(?:\.git)?"`).MatchString(pkg)
	var exes []string
	for _, m := range regexp.MustCompile(`(?s)\.(?:executableTarget|executable)\(\s*name:\s*"([\w.-]+)"`).FindAllStringSubmatch(pkg, -1) {
		if !checks.Contains(exes, m[1]) {
			exes = append(exes, m[1])
		}
	}
	if len(exes) == 0 && ExistsIn(root, dir, "Sources/Run/main.swift") { // Vapor's older template
		exes = []string{"Run"}
	}
	if len(exes) == 0 || strings.Contains(pkg, ".library(") && !strings.Contains(pkg, ".executable(") && !server {
		return nil, true
	}
	p := langPart(root, dir, "Package.swift", "", "swift build", ifIn(root, dir, "swift test", "Tests"))
	p.Run = "swift run " + exes[0]
	p.guess("run", "the program "+exes[0]+" in Package.swift")
	if server {
		p.portIn(root, []string{".swift"}, `(?i)\bport\b\s*(?:=|:)\s*(?:Int\s*=\s*)?(\d{4,5})`, 8080, "the usual port for a Swift server")
		if strings.Contains(pkg, "vapor/fluent") {
			p.Setup = []string{p.Run + " migrate --yes"}
			p.guess("setup", "Fluent's migrations")
		}
	}
	p.needDeps(pkg, "Package.swift", []depSvc{{`fluent-postgres-driver|postgres-nio`, "postgres"}, {`fluent-mysql-driver|mysql-nio`, "mysql"}, {`fluent-mongo-driver|MongoKitten`, "mongodb"}, {`vapor/redis|queues-redis-driver|swift-server/RediStack`, "redis"}})
	envNeeds(root, dir, p)
	return []*Part{p}, false
}

func scanClojure(root, dir string) ([]*Part, bool) {
	comment := regexp.MustCompile(`(?m);.*$`)
	lein, edn := comment.ReplaceAllString(readIn(root, dir, "project.clj"), ""), comment.ReplaceAllString(readIn(root, dir, "deps.edn"), "")
	var p *Part
	file := "project.clj"
	port := `:port\s+(?:\([^)]*?)?(\d{4,5})`
	clj := []string{".clj", ".edn"}
	switch {
	case lein != "":
		p = langPart(root, dir, file, "lein deps", "", ifIn(root, dir, "lein test", "test"))
		switch {
		case strings.Contains(lein, "lein-ring") && strings.Contains(lein, ":handler"):
			p.Run, p.Port, p.role = "lein ring server-headless", 3000, "backend"
			p.guess("run", "lein-ring in project.clj")
			p.guess("port", "lein-ring's default")
			if m := checks.Find(`:ring\s*\{[^}]*:port\s+(\d{4,5})`, lein); m != nil {
				p.Port = checks.Atoi(m[1])
				p.guess("port", file)
			}
		case regexp.MustCompile(`:main\s`).MatchString(lein):
			p.Run = "lein run"
			p.guess("run", ":main in project.clj")
			p.portIn(root, clj, port, 0, "")
		default:
			return nil, true
		}
	case edn != "":
		file = "deps.edn"
		alias := func(names ...string) string {
			for _, n := range names {
				if m := checks.Find(`(?s):`+n+`\s*\{(.*?):(main-opts|exec-fn)`, edn); m != nil && strings.Count(m[1], "{") <= strings.Count(m[1], "}")+1 {
					return map[string]string{"main-opts": "clojure -M:", "exec-fn": "clojure -X:"}[m[2]] + n
				}
			}
			return ""
		}
		p = langPart(root, dir, file, "clojure -P", "", alias("test"))
		if p.Run = alias("run", "start", "server", "serve", "main", "run-m"); p.Run != "" {
			p.guess("run", "an alias in deps.edn")
		} else if f, ns := cljMain(root, dir); ns != "" {
			p.Run = "clojure -M -m " + ns
			p.guess("run", "-main in "+f)
		} else {
			return nil, true
		}
		p.portIn(root, clj, port, 0, "")
	default:
		return nil, false
	}
	p.needDeps(lein+edn, file, []depSvc{{`org\.postgresql/postgresql`, "postgres"}, {`(?:mysql/mysql-connector-java|com\.mysql/mysql-connector-j)`, "mysql"}, {`com\.taoensso/carmine`, "redis"}, {`com\.novemberain/monger`, "mongodb"}, {`com\.novemberain/langohr`, "rabbitmq"}, {`(?:jackdaw|org\.apache\.kafka/kafka-clients)`, "kafka"}})
	envNeeds(root, dir, p)
	return []*Part{p}, false
}

// cljMain finds the namespace with a -main: the only one, or the one called main, core or server.
func cljMain(root, dir string) (file, ns string) {
	mains := map[string]string{}
	src := filepath.Join(root, dir, "src")
	filepath.WalkDir(src, func(p string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() && filepath.Ext(p) == ".clj" {
			rel, _ := filepath.Rel(root, p)
			in, _ := filepath.Rel(src, p)
			if strings.Contains(readIn(root, ".", rel), "(defn -main") {
				mains[strings.NewReplacer("/", ".", "_", "-").Replace(strings.TrimSuffix(filepath.ToSlash(in), ".clj"))] = filepath.ToSlash(rel)
			}
		}
		return nil
	})
	for _, n := range checks.SortedKeys(mains) {
		last := n[strings.LastIndex(n, ".")+1:]
		if regexp.MustCompile(`^[\w.-]+$`).MatchString(n) && (len(mains) == 1 || strings.Count(n, ".") == 1 && (last == "main" || last == "core" || last == "server")) {
			return mains[n], n
		}
	}
	return "", ""
}

func scanHaskell(root, dir string) ([]*Part, bool) {
	cabals, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), "*.cabal"))
	pkg := regexp.MustCompile(`(?m)^\s*--.*$`).ReplaceAllString(readIn(root, dir, "package.yaml"), "")
	file := "package.yaml"
	if pkg == "" && len(cabals) > 0 {
		file = filepath.Base(cabals[0])
		pkg = regexp.MustCompile(`(?m)^\s*--.*$`).ReplaceAllString(readIn(root, dir, file), "")
	}
	if pkg == "" {
		return nil, false
	}
	var exes []string
	for _, m := range regexp.MustCompile(`(?mi)^executable\s+([\w-]+)`).FindAllStringSubmatch(pkg, -1) {
		exes = append(exes, m[1])
	}
	if m := checks.Find(`(?ms)^executables:\s*\n((?:[ \t]+[^\n]*\n|\n)+)`, pkg+"\n"); m != nil {
		in := checks.Find(`^([ \t]+)`, m[1])[1]
		for _, e := range regexp.MustCompile(`(?m)^`+in+`([\w-]+):`).FindAllStringSubmatch(m[1], -1) {
			exes = append(exes, e[1])
		}
	}
	if m := checks.Find(`(?ms)^executable:\s*$`, pkg); m != nil { // hpack's short form: named after the package
		if n := checks.Find(`(?m)^name:\s*([\w-]+)`, pkg); n != nil {
			exes = append(exes, n[1])
		}
	}
	if len(exes) == 0 || regexp.MustCompile(`(?m)^library\b`).MatchString(pkg) && regexp.MustCompile(`(?i)example|demo|bench`).MatchString(exes[0]) {
		return nil, true
	}
	exe := exes[0]
	for _, e := range exes {
		if regexp.MustCompile(`(?i)server|web|api`).MatchString(e) {
			exe = e
			break
		}
	}
	tool := "cabal"
	if ExistsIn(root, dir, "stack.yaml") || aboveHas(root, dir, "stack.yaml") != "" {
		tool = "stack"
	}
	test := ""
	if regexp.MustCompile(`(?mi)^(?:test-suite\s|tests:)`).MatchString(pkg) || ExistsIn(root, dir, "test") {
		test = tool + " test"
	}
	p := langPart(root, dir, file, "", tool+" build", test)
	p.Run = tool + " run " + exe
	p.guess("run", "the program "+exe+" in "+file)
	p.portIn(root, []string{".hs"}, `\b(?:scotty|run|runEnv|simpleHTTP|runSettings|setPort|Warp\.run)\s+\(?(\d{4,5})\b|\bport\s*=\s*(\d{4,5})`, 0, "")
	if p.Port == 0 && regexp.MustCompile(`\byesod\b`).MatchString(pkg) {
		p.Port, p.role = 3000, "backend"
		p.guess("port", "Yesod's default")
	}
	p.needDeps(pkg, file, []depSvc{{`\b(?:postgresql-simple|persistent-postgresql|hasql|beam-postgres)\b`, "postgres"}, {`\b(?:mysql-simple|persistent-mysql|mysql-haskell)\b`, "mysql"}, {`\bhedis\b`, "redis"}, {`\bmongoDB\b`, "mongodb"}, {`\bamqp\b`, "rabbitmq"}, {`\bhw-kafka-client\b`, "kafka"}})
	envNeeds(root, dir, p)
	return []*Part{p}, false
}

func scanZig(root, dir string) ([]*Part, bool) {
	b := regexp.MustCompile(`(?m)^\s*//.*$`).ReplaceAllString(readIn(root, dir, "build.zig"), "")
	if b == "" {
		return nil, false
	}
	step := func(n string) string {
		if strings.Contains(b, `.step("`+n+`"`) {
			return "zig build " + n
		}
		return ""
	}
	if !strings.Contains(b, "addExecutable") || step("run") == "" {
		return nil, true
	}
	p := langPart(root, dir, "build.zig", "", "zig build", step("test"))
	p.Run = step("run")
	p.guess("run", "the run step in build.zig")
	p.portIn(root, []string{".zig"}, `(?:parseIp[46]?|resolveIp)\("[\d.:]*",\s*(\d{4,5})|\bport\b[^/\n]{0,20}?=\s*(\d{4,5})`, 0, "")
	return []*Part{p}, false
}

func scanPerl(root, dir string) ([]*Part, bool) {
	if strings.HasPrefix(filepath.ToSlash(dir)+"/", "t/") || strings.Contains(filepath.ToSlash(dir)+"/", "/t/") {
		return nil, false // t is where Perl keeps its tests, sample apps too
	}
	deps := hashComment.ReplaceAllString(readIn(root, dir, "cpanfile")+"\n"+readIn(root, dir, "Makefile.PL"), "")
	lists := ifIn(root, dir, "yes", "cpanfile", "Makefile.PL", "Build.PL", "dist.ini") != ""
	p := langPart(root, dir, "cpanfile or Makefile.PL", ifIn(root, dir, "cpanm --installdeps .", "cpanfile", "Makefile.PL", "Build.PL"), "", "")
	base := escapeGlob(filepath.Join(root, dir))
	scripts, _ := filepath.Glob(filepath.Join(base, "script", "*"))
	pls, _ := filepath.Glob(filepath.Join(base, "*.pl"))
	for _, f := range append(scripts, pls...) {
		rel, _ := filepath.Rel(filepath.Join(root, dir), f)
		rel = filepath.ToSlash(rel)
		if m := checks.Find(`(?m)^\s*(?:use|require)\s+(Mojolicious::Lite|Mojolicious::Commands)|Mojolicious::Commands->start_app`, readIn(root, dir, rel)); m != nil && regexp.MustCompile(`^[\w./-]+$`).MatchString(rel) {
			p.Run, p.Port, p.role = "morbo "+rel, 3000, "backend"
			p.guess("run", rel+": a Mojolicious app")
			p.guess("port", "morbo's default")
			break
		}
	}
	for _, f := range []string{"app.psgi", "bin/app.psgi"} {
		if p.Run == "" && ExistsIn(root, dir, f) {
			p.Run, p.Port, p.role = "plackup "+f, 5000, "backend"
			p.guess("run", f)
			p.guess("port", "plackup's default")
		}
	}
	if p.Run == "" {
		return nil, lists
	}
	if p.Test = ifIn(root, dir, "prove -lr t", "t"); p.Test != "" {
		p.guess("test", "a t folder")
	}
	p.needDeps(deps, "cpanfile", []depSvc{{`['"](?:DBD::Pg|Mojo::Pg)['"]`, "postgres"}, {`['"](?:DBD::mysql|DBD::MariaDB|Mojo::mysql)['"]`, "mysql"}, {`['"](?:Redis|Mojo::Redis|Redis::Fast)['"]`, "redis"}, {`['"]MongoDB['"]`, "mongodb"}, {`['"]Net::AMQP::RabbitMQ['"]`, "rabbitmq"}})
	envNeeds(root, dir, p)
	return []*Part{p}, false
}

func scanLua(root, dir string) ([]*Part, bool) {
	if aboveHas(root, dir, "main.lua") != "" { // a library a game carries with it
		return nil, false
	}
	p := langPart(root, dir, "", "", "", "")
	config := readIn(root, dir, "config.lua")
	switch {
	case strings.Contains(config, "lapis.config"):
		p.Run, p.Port, p.role = "lapis server", 8080, "backend"
		p.guess("run", "config.lua: a Lapis app")
		p.guess("port", "Lapis's default")
		if m := checks.Find(`\bport\s*=\s*(\d{4,5})`, config); m != nil && !servicePort(m[1]) {
			p.Port = checks.Atoi(m[1])
			p.guess("port", "config.lua")
		}
		for _, s := range []string{"postgres", "mysql"} {
			if regexp.MustCompile(`\b` + s + `\s*=\s*\{|\b` + s + `\(`).MatchString(config) {
				p.needFrom(s, "config.lua "+s)
			}
		}
	case regexp.MustCompile(`\blove\.\w+`).MatchString(readIn(root, dir, "main.lua")):
		p.Run = "love ."
		p.guess("run", "main.lua: a LÖVE game")
	default:
		rocks, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), "*.rockspec"))
		return nil, len(rocks) > 0
	}
	return []*Part{p}, false
}

func scanR(root, dir string) ([]*Part, bool) {
	if up := aboveHas(root, dir, "DESCRIPTION"); up != "" && strings.HasPrefix(readIn(root, up, "DESCRIPTION"), "Package:") {
		return nil, false // a package's samples
	}
	p := langPart(root, dir, "renv.lock", ifIn(root, dir, `Rscript -e "renv::restore(prompt=FALSE)"`, "renv.lock"), "", "")
	switch {
	case strings.Contains(readIn(root, dir, "app.R"), "shiny") || ExistsIn(root, dir, "server.R") && ExistsIn(root, dir, "ui.R"):
		p.Run, p.Port, p.role = `Rscript -e "shiny::runApp(port=3838)"`, 3838, "frontend"
		p.guess("run", "a Shiny app: app.R, or ui.R and server.R")
		p.guess("port", "chosen for Shiny, which picks a new one each time")
	case regexp.MustCompile(`(?m)^#\*`).MatchString(readIn(root, dir, "plumber.R")):
		p.Run, p.Port, p.role = `Rscript -e "plumber::pr_run(plumber::pr('plumber.R'), port=8000)"`, 8000, "backend"
		p.guess("run", "plumber.R: a Plumber API")
		p.guess("port", "chosen for Plumber, which picks a new one each time")
	default:
		return nil, strings.HasPrefix(readIn(root, dir, "DESCRIPTION"), "Package:")
	}
	src := ""
	for _, f := range []string{"app.R", "server.R", "global.R", "plumber.R"} {
		src += readIn(root, dir, f)
	}
	p.needDeps(src, "the app", []depSvc{{`RPostgres(?:QL)?\b`, "postgres"}, {`RMySQL|RMariaDB`, "mysql"}, {`\bmongolite\b`, "mongodb"}, {`\bredux\b`, "redis"}})
	envNeeds(root, dir, p)
	return []*Part{p}, false
}
