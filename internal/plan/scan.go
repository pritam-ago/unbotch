package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// ScanProject works out a plan for the folder root by reading its files. It never runs
// anything from the project: no installs, no builds, no scripts.
func ScanProject(root string) *Plan {
	pl := &Plan{Name: filepath.Base(root)}
	if p := ReadJSONPkg(filepath.Join(root, "package.json")); p != nil && p.Name != "" {
		pl.Name = p.Name
	}
	for _, dir := range projectDirs(root) {
		parts, lib := scanDir(root, dir)
		pl.Parts = append(pl.Parts, parts...)
		if lib {
			pl.Libraries = append(pl.Libraries, dir)
		}
	}
	leaveOutExamples(pl)
	readmeSetup(root, pl)
	rootStartsAll(root, pl)
	dotnetStartsAll(root, pl)
	uniqueNames(pl.Parts)
	composePorts(root, pl)
	linkParts(pl)
	placeNeeds(root, pl)
	for _, p := range pl.Parts {
		for _, n := range p.Needs {
			if svc, port := needName(n); port > 0 {
				pl.Rules = append(pl.Rules, PlanRule{Match: ":" + strconv.Itoa(port), Say: fmt.Sprintf("%s needs %s running on port %d", p.Name, svc, port)})
			}
		}
	}
	if len(pl.Parts) == 0 && len(pl.Libraries) == 0 {
		looseRoot(root, pl)
	}
	switch {
	case len(pl.Parts) == 0 && len(pl.Libraries) == 0 && pl.Text != "": // a web page: looseRoot said so
	case len(pl.Parts) == 0 && len(pl.Libraries) == 0:
		pl.Text = "I found nothing to run here."
	case len(pl.Parts) == 0:
		pl.Text = "I found only libraries here, nothing to run: " + strings.Join(pl.Libraries, ", ")
	}
	if len(pl.Parts) == 0 {
		if s := Unsupported(root, false); s != "" {
			pl.Text = s
		}
	} else if s := Unsupported(root, true); s != "" {
		pl.Text = strings.TrimSpace(pl.Text + "\n" + s)
	}
	return pl
}

// projectDirs lists root and its folders up to 3 deep, without dependencies, build output and VCS data.
func projectDirs(root string) []string {
	dirs := []string{"."}
	filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err != nil || !e.IsDir() || p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if templateFolder(root, rel, e.Name()) || scanSkip[e.Name()] || strings.HasPrefix(e.Name(), ".") || strings.Count(filepath.ToSlash(rel), "/") >= 3 ||
			e.Name() == "deps" && ExistsIn(filepath.Dir(p), ".", "mix.exs") { // Elixir's packages
			return filepath.SkipDir
		}
		dirs = append(dirs, filepath.ToSlash(rel))
		return nil
	})
	return dirs
}

// templateFolder: a project generator's own files, with holes to fill in, aren't a project yet:
// cookiecutter's {{cookiecutter.name}} folders, and a Gemfile or package.json with <% %> in it.
func templateFolder(root, dir, name string) bool {
	if strings.Contains(name, "{{") || strings.Contains(name, "<%") {
		return true
	}
	for _, f := range []string{"Gemfile", "package.json", "pyproject.toml", "go.mod", "Cargo.toml", "composer.json", "pom.xml"} {
		if s := readIn(root, dir, f); strings.Contains(s, "<%") && strings.Contains(s, "%>") {
			return true
		}
	}
	return false
}

var scanSkip = map[string]bool{"node_modules": true, "vendor": true, "venv": true, "env": true, "build": true, "dist": true,
	"out": true, "target": true, "__pycache__": true, "coverage": true, "bin": true, "obj": true,
	"_build": true, "dist-newstyle": true, "zig-cache": true, "zig-out": true, "Pods": true, "renv": true}

// scanDir finds the runnable parts in one folder, and says whether it holds a library instead.
func scanDir(root, dir string) ([]*Part, bool) {
	var parts []*Part
	lib := false
	for _, f := range []func(string, string) ([]*Part, bool){scanNode, scanGo, scanPython, scanJava, scanRust, scanRuby, scanPHP, scanDotnet, scanC,
		scanElixir, scanDart, scanScala, scanSwift, scanClojure, scanHaskell, scanZig, scanPerl, scanLua, scanR} {
		ps, l := f(root, dir)
		parts, lib = append(parts, ps...), lib || l
	}
	return parts, lib && len(parts) == 0
}

// ---- reading files ----

func readIn(root, dir, name string) string {
	p := filepath.Join(root, dir, name)
	if st, err := os.Stat(p); err != nil || st.IsDir() || st.Size() > 1<<20 {
		return ""
	}
	b, _ := os.ReadFile(p)
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func ExistsIn(root, dir, name string) bool {
	_, err := os.Stat(filepath.Join(root, dir, name))
	return err == nil
}

// GrepIn finds re in the files of dir with one of exts, up to depth folders down.
// It returns the file (relative to root), line and submatches.
func GrepIn(root, dir string, depth int, exts []string, re *regexp.Regexp) (string, int, []string) {
	return grepWhere(root, dir, depth, exts, re, nil)
}

// grepPort is GrepIn for the port a program listens on, which re's groups hold: it passes over
// the ports databases and brokers use, since a line with one says where that service is. 65535 is the highest port, so it's a limit.
func grepPort(root, dir string, depth int, exts []string, re *regexp.Regexp) (string, int, []string) {
	return grepWhere(root, dir, depth, exts, re, func(m []string) bool { return !servicePort(strings.Join(m[1:], "")) })
}

// servicePort: port = "5432" is where a database is, not where this program listens.
func servicePort(port string) bool {
	return checks.Contains([]string{"5432", "3306", "27017", "6379", "5672", "9092", "9200", "11211", "4222", "7700", "1025", "2525", "65535"}, port)
}

func grepWhere(root, dir string, depth int, exts []string, re *regexp.Regexp, ok func([]string) bool) (string, int, []string) {
	var file string
	var line int
	var sub []string
	base := filepath.Join(root, dir)
	quick := checks.Pat(re.String())
	filepath.WalkDir(base, func(p string, e os.DirEntry, err error) error {
		if err != nil || file != "" {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(base, p)
		if e.IsDir() {
			if p != base && (scanSkip[e.Name()] || testsDir.MatchString(e.Name()) || strings.HasPrefix(e.Name(), ".") || strings.Count(filepath.ToSlash(rel), "/") >= depth) {
				return filepath.SkipDir
			}
			return nil
		}
		if !checks.Contains(exts, filepath.Ext(p)) || testFile.MatchString(e.Name()) {
			return nil // tests start their own servers, on their own ports
		}
		if st, _ := e.Info(); st == nil || st.Size() > 1<<20 {
			return nil
		}
		b, _ := os.ReadFile(p)
		if !quick.InFile(b) {
			return nil
		}
		for i, l := range strings.Split(string(b), "\n") {
			if m := re.FindStringSubmatch(l); m != nil && (ok == nil || ok(m)) {
				r, _ := filepath.Rel(root, p)
				file, line, sub = filepath.ToSlash(r), i+1, m
				return filepath.SkipAll
			}
		}
		return nil
	})
	return file, line, sub
}

var testFile = regexp.MustCompile(`_test\.go$|\.(?:test|spec)\.[jt]sx?$|^test_.*\.py$|_test\.py$|^(?:playwright|cypress|jest|vitest|karma)\.config\.`)

// testsDir holds tests, whose ports and addresses aren't the program's.
var testsDir = regexp.MustCompile(`^(?:[Tt]ests?|__tests__|spec)$`)

// exampleDir is a folder of samples: they show how to use the project, they aren't its parts.
var exampleDir = regexp.MustCompile(`(?i)^(?:[\w-]*[-_])?(?:examples?|samples|fixtures|testdata|test_projects|eg|__brick__)$`)

// leaveOutExamples drops the parts in example folders, when the project has others, and says so.
func leaveOutExamples(pl *Plan) {
	var keep []*Part
	var left []string
	for _, p := range pl.Parts {
		ex := false
		for _, seg := range strings.Split(p.Folder, "/") {
			ex = ex || exampleDir.MatchString(seg)
		}
		if ex {
			left = append(left, p.Folder)
		} else {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 || len(left) == 0 {
		return
	}
	pl.Parts = keep
	pl.Examples = left
}

func partName(dir, fallback string) string {
	if dir == "." {
		if fallback != "" {
			return fallback
		}
		return "app"
	}
	return filepath.Base(dir)
}

func uniqueNames(parts []*Part) {
	seen := map[string]int{}
	for _, p := range parts {
		if seen[p.Name]++; seen[p.Name] > 1 {
			p.Name = fmt.Sprintf("%s-%d", p.Name, seen[p.Name])
		}
	}
}

// ---- what a part needs ----

// Services by the name plans use, with their usual port.
var ServicePort = map[string]string{"postgres": "5432", "mysql": "3306", "redis": "6379", "mongodb": "27017",
	"rabbitmq": "5672", "kafka": "9092", "elasticsearch": "9200", "nats": "4222",
	"s3": "9000", "mail": "1025", "memcached": "11211", "meilisearch": "7700", "clickhouse": "8123", "qdrant": "6333", "sqlserver": "1433",
	"cassandra": "9042", "neo4j": "7687", "couchdb": "5984", "mqtt": "1883", "typesense": "8108", "influxdb": "8086", "etcd": "2379",
	"consul": "8500", "vault": "8200", "localstack": "4566", "temporal": "7233", "arangodb": "8529", "zookeeper": "2181",
	"weaviate": "8080", "chroma": "8000", "dynamodb": "8000", "surrealdb": "8000", "gotenberg": "3000"}

// needFrom adds a service the part needs, with why.
func (p *Part) needFrom(service, why string) {
	if service == "" || checks.Contains(p.Needs, service) {
		return
	}
	p.Needs = append(p.Needs, service)
	sort.Strings(p.Needs)
	if old := p.Why["needs"]; old != "" {
		why = old + "; " + why
	}
	p.guess("needs", why)
}

var localURL = regexp.MustCompile(`(?i)^(mongodb(?:\+srv)?|postgres(?:ql)?|mysql|redis|amqp|kafka|clickhouse)://(?:[^@/]*@)?(localhost|127\.0\.0\.1|0\.0\.0\.0|host\.docker\.internal)|(?:localhost|127\.0\.0\.1):(\d{2,5})`)

// envNeeds reads local service addresses from the folder's .env, or .env.example in a fresh clone.
func envNeeds(root, dir string, p *Part) {
	for _, f := range []string{".env", ".env.example", ".env.sample", ".env.local"} {
		env := checks.ParseEnvFile(filepath.Join(root, dir, f))
		var keys []string
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			m := localURL.FindStringSubmatch(env[k])
			if m == nil {
				continue
			}
			scheme := serviceOfScheme(m[1])
			if scheme == "" {
				scheme = serviceAtPort(checks.Atoi(m[3]))
			}
			if n := addressesIn(env[k], k); len(n) > 0 && m[1] == "" {
				scheme = n[0].Service // the setting's name can say more than the port
			}
			p.needFrom(scheme, filepath.ToSlash(filepath.Join(dir, f))+" "+k)
		}
		if len(env) > 0 {
			return
		}
	}
}

// envPort reads PORT from the folder's .env files.
func envPort(root, dir string) (int, string) {
	for _, f := range []string{".env", ".env.example", ".env.sample", ".env.local"} {
		env := checks.ParseEnvFile(filepath.Join(root, dir, f))
		for _, k := range []string{"PORT", "HTTP_PORT", "SERVER_PORT", "APP_PORT", "API_PORT", "WEB_PORT"} { // the program's own, not a database's
			if n, err := strconv.Atoi(env[k]); err == nil && n > 0 {
				return n, filepath.ToSlash(filepath.Join(dir, f)) + " " + k
			}
		}
	}
	return 0, ""
}

// ---- which part waits for which ----

// linkParts makes each frontend start after the backend it talks to.
func linkParts(pl *Plan) {
	var backends []*Part
	for _, p := range pl.Parts {
		if p.role == "backend" {
			backends = append(backends, p)
		}
	}
	for _, p := range pl.Parts { // a backend that only reads its port from the environment: where its frontend sends calls
		if p.role == "frontend" && p.talksTo > 0 && len(backends) == 1 && backends[0].Port == 0 {
			backends[0].Port = p.talksTo
			backends[0].guess("port", p.talksFrom+" sends API calls there")
		}
	}
	for _, p := range pl.Parts {
		if p.role != "frontend" || len(backends) == 0 {
			continue
		}
		for _, b := range backends {
			if b.Port > 0 && p.talksTo == b.Port {
				p.After = []string{b.Name}
				p.guess("after", fmt.Sprintf("%s points at port %d, where %s runs", p.talksFrom, b.Port, b.Name))
			}
		}
		if len(p.After) == 0 && len(backends) == 1 {
			p.After = []string{backends[0].Name}
			p.guess("after", "it's a frontend, and "+backends[0].Name+" is the only backend here")
		}
	}
}

// ---- Node ----

// ---- Go ----

// ---- Python ----

// ---- Java ----

// ---- Rust and C ----

// looseRoot reads a folder with no project files at all, as people learning to code often have:
// one script (hello.py, script.js), or a web page that only needs a browser.
func looseRoot(root string, pl *Plan) {
	page := ExistsIn(root, ".", "index.html")
	for _, l := range []struct{ ext, cmd string }{{".py", "python "}, {".js", "node "}} {
		if l.ext == ".js" && page {
			continue // a page's scripts run in the browser, not in Node
		}
		if f, why := loneScript(root, ".", l.ext); f != "" {
			if o, _ := loneScript(root, ".", map[string]string{".py": ".js", ".js": ".py"}[l.ext]); o != "" && !page {
				continue // a .py and a .js: which one is the program isn't clear
			}
			p := &Part{Name: partName(".", filepath.Base(root)), Folder: ".", Run: l.cmd + f}
			p.guess("run", why)
			pl.Parts = append(pl.Parts, p)
			return
		}
	}
	if page {
		pl.Text = "This is a web page (index.html) with nothing to start: open index.html in a browser.\n" +
			"If it loads files with fetch() or uses JavaScript modules, serve the folder instead:\n" +
			"python -m http.server 8000, then open http://localhost:8000"
	}
}

// loneScript is the one file with ext in dir, leaving out tests and config files, and where the
// guess came from; "" when there's none, or several and none is called main or app.
func loneScript(root, dir, ext string) (string, string) {
	var found []string
	es, _ := os.ReadDir(filepath.Join(root, dir))
	for _, e := range es {
		n := e.Name()
		if e.IsDir() || filepath.Ext(n) != ext || strings.HasPrefix(n, "test_") || strings.Contains(n, ".test.") ||
			strings.Contains(n, ".config.") || n == "setup.py" || n == "conftest.py" || n == "manage.py" || n == "conf.py" {
			continue
		}
		found = append(found, n)
	}
	if len(found) == 1 {
		return found[0], found[0] + ", the only " + map[string]string{".py": "Python", ".js": "JavaScript"}[ext] + " file here"
	}
	for _, n := range []string{"main" + ext, "app" + ext} {
		for _, f := range found {
			if f == n {
				return n, n + ", the usual name for the file a program starts from"
			}
		}
	}
	return "", ""
}
