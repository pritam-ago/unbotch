package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// scanProject works out a plan for the folder root by reading its files. It never runs
// anything from the project: no installs, no builds, no scripts.
func scanProject(root string) *Plan {
	pl := &Plan{Name: filepath.Base(root)}
	if p := readJSONPkg(filepath.Join(root, "package.json")); p != nil && p.Name != "" {
		pl.Name = p.Name
	}
	for _, dir := range projectDirs(root) {
		parts, lib := scanDir(root, dir)
		pl.Parts = append(pl.Parts, parts...)
		if lib {
			pl.Libraries = append(pl.Libraries, dir)
		}
	}
	readmeSetup(root, pl)
	rootStartsAll(root, pl)
	uniqueNames(pl.Parts)
	linkParts(pl)
	placeNeeds(root, pl)
	for _, p := range pl.Parts {
		for _, n := range p.Needs {
			if svc, port := needName(n); port > 0 {
				pl.Rules = append(pl.Rules, PlanRule{Match: ":" + strconv.Itoa(port), Say: fmt.Sprintf("%s needs %s running on port %d", p.Name, svc, port)})
			}
		}
	}
	switch {
	case len(pl.Parts) == 0 && len(pl.Libraries) == 0:
		pl.Text = "I found nothing to run here."
	case len(pl.Parts) == 0:
		pl.Text = "I found only libraries here, nothing to run: " + strings.Join(pl.Libraries, ", ")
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
		if scanSkip[e.Name()] || strings.HasPrefix(e.Name(), ".") || strings.Count(filepath.ToSlash(rel), "/") >= 3 {
			return filepath.SkipDir
		}
		dirs = append(dirs, filepath.ToSlash(rel))
		return nil
	})
	return dirs
}

var scanSkip = map[string]bool{"node_modules": true, "vendor": true, "venv": true, "env": true, "build": true, "dist": true,
	"out": true, "target": true, "__pycache__": true, "coverage": true, "bin": true, "obj": true}

// scanDir finds the runnable parts in one folder, and says whether it holds a library instead.
func scanDir(root, dir string) ([]*Part, bool) {
	var parts []*Part
	lib := false
	for _, f := range []func(string, string) ([]*Part, bool){scanNode, scanGo, scanPython, scanJava, scanRust, scanC} {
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

func existsIn(root, dir, name string) bool {
	_, err := os.Stat(filepath.Join(root, dir, name))
	return err == nil
}

// grepIn finds re in the files of dir with one of exts, up to depth folders down.
// It returns the file (relative to root), line and submatches.
func grepIn(root, dir string, depth int, exts []string, re *regexp.Regexp) (string, int, []string) {
	var file string
	var line int
	var sub []string
	base := filepath.Join(root, dir)
	filepath.WalkDir(base, func(p string, e os.DirEntry, err error) error {
		if err != nil || file != "" {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(base, p)
		if e.IsDir() {
			if p != base && (scanSkip[e.Name()] || strings.HasPrefix(e.Name(), ".") || strings.Count(filepath.ToSlash(rel), "/") >= depth) {
				return filepath.SkipDir
			}
			return nil
		}
		if !contains(exts, filepath.Ext(p)) || testFile.MatchString(e.Name()) {
			return nil // tests start their own servers, on their own ports
		}
		if st, _ := e.Info(); st == nil || st.Size() > 1<<20 {
			return nil
		}
		b, _ := os.ReadFile(p)
		for i, l := range strings.Split(string(b), "\n") {
			if m := re.FindStringSubmatch(l); m != nil {
				r, _ := filepath.Rel(root, p)
				file, line, sub = filepath.ToSlash(r), i+1, m
				return filepath.SkipAll
			}
		}
		return nil
	})
	return file, line, sub
}

var testFile = regexp.MustCompile(`_test\.go$|\.(?:test|spec)\.[jt]sx?$|^test_.*\.py$|_test\.py$`)

func containsInt(s []int, n int) bool {
	for _, x := range s {
		if x == n {
			return true
		}
	}
	return false
}

// sortedKeys gives a map's keys in order: Go's map order changes between runs, and a plan must not.
func sortedKeys(m map[string]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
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
var servicePort = map[string]string{"postgres": "5432", "mysql": "3306", "redis": "6379", "mongodb": "27017",
	"rabbitmq": "5672", "kafka": "9092", "elasticsearch": "9200", "nats": "4222",
	"s3": "9000", "mail": "1025", "memcached": "11211", "meilisearch": "7700"}

// needFrom adds a service the part needs, with why.
func (p *Part) needFrom(service, why string) {
	if service == "" || contains(p.Needs, service) {
		return
	}
	p.Needs = append(p.Needs, service)
	sort.Strings(p.Needs)
	if old := p.Why["needs"]; old != "" {
		why = old + "; " + why
	}
	p.guess("needs", why)
}

var localURL = regexp.MustCompile(`(?i)^(mongodb(?:\+srv)?|postgres(?:ql)?|mysql|redis|amqp|kafka)://(?:[^@/]*@)?(localhost|127\.0\.0\.1|0\.0\.0\.0|host\.docker\.internal)|(?:localhost|127\.0\.0\.1):(\d{2,5})`)

// envNeeds reads local service addresses from the folder's .env, or .env.example in a fresh clone.
func envNeeds(root, dir string, p *Part) {
	for _, f := range []string{".env", ".env.example", ".env.sample", ".env.local"} {
		env := parseEnvFile(filepath.Join(root, dir, f))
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
			scheme := map[string]string{"mongodb": "mongodb", "mongodb+srv": "mongodb", "postgres": "postgres", "postgresql": "postgres",
				"mysql": "mysql", "redis": "redis", "amqp": "rabbitmq", "kafka": "kafka"}[strings.ToLower(m[1])]
			if scheme == "" {
				for _, s := range sortedKeys(servicePort) {
					if servicePort[s] == m[3] {
						scheme = s
					}
				}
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
		env := parseEnvFile(filepath.Join(root, dir, f))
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

type nodePkg struct {
	Name            string            `json:"name"`
	Version         string            `json:"version"`
	Main            string            `json:"main"`
	Proxy           string            `json:"proxy"`
	Scripts         map[string]string `json:"scripts"`
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
	Workspaces      json.RawMessage   `json:"workspaces"`
	PackageManager  string            `json:"packageManager"`
	Prisma          struct {
		Schema string `json:"schema"`
	} `json:"prisma"`
}

func readJSONPkg(path string) *nodePkg {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var p nodePkg
	if json.Unmarshal(b, &p) != nil {
		return nil
	}
	return &p
}

// allDeps is its dependencies and devDependencies together.
func (p *nodePkg) allDeps() map[string]string {
	m := map[string]string{}
	for k, v := range p.DevDependencies {
		m[k] = v
	}
	for k, v := range p.Dependencies {
		m[k] = v
	}
	return m
}

func (p *nodePkg) has(dep string) bool {
	return p.Dependencies[dep] != "" || p.DevDependencies[dep] != ""
}

var nodeServices = map[string]string{"mongoose": "mongodb", "mongodb": "mongodb", "pg": "postgres", "pg-promise": "postgres",
	"postgres": "postgres", "mysql": "mysql", "mysql2": "mysql", "redis": "redis", "ioredis": "redis", "amqplib": "rabbitmq",
	"kafkajs": "kafka", "@elastic/elasticsearch": "elasticsearch", "nats": "nats"}

// Dev servers and their usual ports.
var nodeDevPorts = []struct {
	dep, name string
	port      int
}{{"next", "Next.js", 3000}, {"nuxt", "Nuxt", 3000}, {"@angular/core", "Angular", 4200},
	{"vite", "Vite", 5173}, {"react-scripts", "Create React App", 3000}, {"@vue/cli-service", "Vue CLI", 8080}, {"gatsby", "Gatsby", 8000}}

// devServer matches a script that starts a dev server, which builds as it goes: a build step
// before it only makes every start slow. "vite build", "vite preview" and "next start" run
// built files, so they don't match.
var devServer = regexp.MustCompile(`(?:^|[\s&;|(])(?:vite(?:\s+(?:dev|serve)\b|\s+-|\s*$|\s*[&;|])|(?:next|nuxt|nuxi|remix|astro)\s+dev\b|` +
	`nodemon\b|tsx\s+watch\b|ts-node-dev\b|node\s+--watch\b|react-scripts\s+start\b|ng\s+serve\b|vue-cli-service\s+serve\b|` +
	`webpack\s+serve\b|webpack-dev-server\b|gatsby\s+develop\b)`)

var nodeTalksTo = regexp.MustCompile(`(?:localhost|127\.0\.0\.1):(\d{2,5})`)

func scanNode(root, dir string) ([]*Part, bool) {
	pkg := readJSONPkg(filepath.Join(root, dir, "package.json"))
	if pkg == nil {
		return nil, false
	}
	tool, lock := "npm", "package.json"
	if existsIn(root, dir, "package-lock.json") || existsIn(root, ".", "package-lock.json") {
		tool, lock = "npm", "package-lock.json" // with other lockfiles too, those are usually leftovers
	} else {
		for _, l := range []struct{ file, tool string }{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lockb", "bun"}, {"bun.lock", "bun"}, {"package-lock.json", "npm"}} {
			if existsIn(root, dir, l.file) || existsIn(root, ".", l.file) {
				tool, lock = l.tool, l.file
				break
			}
		}
	}
	run := func(script string) string {
		if tool == "npm" && (script == "start" || script == "test") {
			return "npm " + script
		}
		return tool + " run " + script
	}
	p := &Part{Name: partName(dir, pkg.Name), Folder: dir}
	for _, s := range []string{"dev", "start", "serve"} {
		if pkg.Scripts[s] != "" {
			p.Run, p.script = run(s), s
			p.guess("run", fmt.Sprintf("package.json script %q", s))
			break
		}
	}
	if p.Run == "" {
		return nil, true // no way to start it: a library, or a package other parts use
	}
	p.Install = tool + " install"
	p.guess("install", lock)
	nodeSetup(root, dir, pkg, p, run)
	if pkg.Scripts["build"] != "" && !devServer.MatchString(pkg.Scripts[p.script]) {
		p.Build = run("build")
		p.guess("build", `package.json script "build"`)
	}
	if t := pkg.Scripts["test"]; t != "" && !strings.Contains(t, "no test specified") && (!testRunner.MatchString(t) || hasTestFiles(filepath.Join(root, dir))) {
		p.Test = run("test")
		p.guess("test", `package.json script "test"`)
	}
	for _, dep := range sortedKeys(nodeServices) {
		if pkg.has(dep) {
			p.needFrom(nodeServices[dep], "package "+dep)
		}
	}
	schema := filepath.Join("prisma", "schema.prisma")
	if pkg.Prisma.Schema != "" { // package.json can say where it is
		schema = pkg.Prisma.Schema
	}
	if s := readIn(root, dir, schema); s != "" {
		if m := find(`provider\s*=\s*"(postgresql|mysql|mongodb)"`, s); m != nil {
			p.needFrom(map[string]string{"postgresql": "postgres", "mysql": "mysql", "mongodb": "mongodb"}[m[1]], filepath.ToSlash(schema))
		}
	}
	envNeeds(root, dir, p)

	// Which kind of program: a frontend waits for its backend.
	for _, d := range []string{"express", "fastify", "koa", "@nestjs/core", "@hapi/hapi"} {
		if pkg.has(d) {
			p.role = "backend"
		}
	}
	if p.role == "" && !pkg.has("next") && !pkg.has("nuxt") {
		for _, d := range []string{"react", "vue", "svelte", "@angular/core", "vite", "react-scripts"} {
			if pkg.has(d) {
				p.role = "frontend"
			}
		}
	}

	// The port: the dev script, .env, the server's code, then the dev server's default.
	if m := find(`(?:--port[= ]|-p )(\d{2,5})\b`, pkg.Scripts[p.script]); m != nil {
		p.Port = atoi(m[1])
		p.guess("port", "the run script")
	} else if n, why := envPort(root, dir); n > 0 {
		p.Port = n
		p.guess("port", why)
	} else if f, l, m := grepIn(root, dir, 2, []string{".js", ".ts", ".mjs", ".cjs"},
		regexp.MustCompile(`(?:\.listen\(\s*(?:process\.env\.PORT\s*(?:\|\||\?\?)\s*)?|\bPORT\b[^\n;]*?(?:\|\||\?\?|=)\s*)['"]?(\d{4,5})\b`)); f != "" {
		p.Port = atoi(m[1])
		p.guess("port", fmt.Sprintf("%s:%d", f, l))
	} else {
		for _, d := range nodeDevPorts {
			if pkg.has(d.dep) {
				p.Port = d.port
				p.guess("port", d.name+"'s default")
				break
			}
		}
	}
	if p.role == "frontend" { // where it sends API calls
		if m := nodeTalksTo.FindStringSubmatch(pkg.Proxy); m != nil {
			p.talksTo, p.talksFrom = atoi(m[1]), "package.json proxy"
		} else if f, _, m := grepIn(root, dir, 1, []string{".js", ".ts", ".mjs"}, regexp.MustCompile(`(?:target|proxy)\W.*(?:localhost|127\.0\.0\.1):(\d{2,5})`)); f != "" {
			p.talksTo, p.talksFrom = atoi(m[1]), f
		} else {
			for _, f := range []string{".env", ".env.example", ".env.local", ".env.development"} {
				env := parseEnvFile(filepath.Join(root, dir, f))
				for _, k := range sortedKeys(env) {
					if m := nodeTalksTo.FindStringSubmatch(env[k]); m != nil {
						p.talksTo, p.talksFrom = atoi(m[1]), filepath.ToSlash(filepath.Join(dir, f))
					}
				}
			}
		}
	}
	return []*Part{p}, false
}

// nodeSetup finds one-time steps: the project's own setup script, migrations, seed data.
func nodeSetup(root, dir string, pkg *nodePkg, p *Part, run func(string) string) {
	var why []string
	add := func(cmd, from string) {
		p.Setup = append(p.Setup, cmd)
		why = append(why, from)
	}
	if pkg.Scripts["setup"] != "" {
		add(run("setup"), `package.json script "setup"`)
	}
	migrated := false
	for _, s := range []string{"migrate", "db:migrate", "migrate:latest", "migration:run", "migrate:deploy"} {
		if pkg.Scripts[s] != "" {
			add(run(s), fmt.Sprintf("package.json script %q", s))
			migrated = true
			break
		}
	}
	schema := filepath.Dir(filepath.Join("prisma", "schema.prisma"))
	if pkg.Prisma.Schema != "" {
		schema = filepath.Dir(pkg.Prisma.Schema)
	}
	if !migrated && existsIn(root, dir, filepath.Join(schema, "migrations")) {
		add("npx prisma migrate deploy", filepath.ToSlash(filepath.Join(dir, schema, "migrations"))) // deploy only applies; dev can reset data
	}
	for _, s := range []string{"seed", "db:seed", "data:import"} {
		if pkg.Scripts[s] != "" {
			add(run(s), fmt.Sprintf("package.json script %q", s))
			break
		}
	}
	if len(why) > 0 {
		p.guess("setup", strings.Join(why, "; "))
	}
}

// ---- Go ----

var goServices = map[string]string{"github.com/lib/pq": "postgres", "github.com/jackc/pgx": "postgres", "gorm.io/driver/postgres": "postgres",
	"github.com/go-sql-driver/mysql": "mysql", "gorm.io/driver/mysql": "mysql", "go.mongodb.org/mongo-driver": "mongodb",
	"github.com/redis/go-redis": "redis", "github.com/go-redis/redis": "redis", "github.com/gomodule/redigo": "redis",
	"github.com/rabbitmq/amqp091-go": "rabbitmq", "github.com/streadway/amqp": "rabbitmq", "github.com/segmentio/kafka-go": "kafka",
	"github.com/IBM/sarama": "kafka", "github.com/Shopify/sarama": "kafka", "github.com/nats-io/nats.go": "nats",
	"gorm/dialects/mysql": "mysql", "gorm/dialects/postgres": "postgres"}

var goListen = regexp.MustCompile(`(?:ListenAndServe(?:TLS)?|Listen|\.Run|\.Start|Addr\s*:)\(?\s*"[^"]*:(\d{2,5})"`)

// goPortLit: an address or port kept in a variable or a config default, like
// defaultAddress = ":9090", port = "8080" or `conf:"default:0.0.0.0:3000"`.
// Ports in config files (HttpPort = 8000, server_port: 8080, port: 5001) and Go constants.
var (
	configExts  = []string{".ini", ".yml", ".yaml", ".toml", ".conf"}
	configPort  = regexp.MustCompile(`(?i)^\s*(?:http_?port|server_?port|app_?port|api_?port|port)\s*[:=]\s*["']?(\d{2,5})["']?\s*$`)
	goPortConst = regexp.MustCompile(`(?i)\b\w*port\w*\s*(?:int\s*)?=\s*(\d{4,5})\b`)
)

var goFlagPort = regexp.MustCompile(`flag\.\w+\([^\n]*"(?:port|addr|listen|http)[\w-]*"[^\n]*?"[^"\s]*?:?(\d{2,5})"`)

var goPortLit = regexp.MustCompile(`(?i)(?:addr|address|host|port|listen)\w*\W[^\n]*?"(?:default:)?[\w.\[\]]*:?(\d{4,5})"`)

func anyService(imports string) bool {
	for path := range goServices {
		if strings.Contains(imports, path) {
			return true
		}
	}
	return false
}

// mainImports follows one program's imports through the module's own packages, so programs
// sharing a go.mod each get only what they use.
func mainImports(root, dir, modPath, main string) string {
	var b strings.Builder
	seen := map[string]bool{}
	var visit func(pkg string)
	visit = func(pkg string) {
		if seen[pkg] {
			return
		}
		seen[pkg] = true
		files, _ := filepath.Glob(filepath.Join(root, dir, pkg, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, _ := os.ReadFile(f)
			for _, m := range regexp.MustCompile(`"([\w./-]+)"`).FindAllStringSubmatch(goImportBlock(string(src)), -1) {
				if modPath != "" && strings.HasPrefix(m[1], modPath+"/") {
					visit(strings.TrimPrefix(m[1], modPath+"/"))
				} else {
					b.WriteString(m[1] + "\n")
				}
			}
		}
	}
	visit(main)
	return b.String()
}

// goImportBlock gives the import lines of a Go file.
func goImportBlock(src string) string {
	if m := find(`(?s)\nimport \((.*?)\)`, "\n"+src); m != nil {
		return m[1]
	}
	var b strings.Builder
	for _, m := range regexp.MustCompile(`(?m)^import\s+.*$`).FindAllString(src, -1) {
		b.WriteString(m + "\n")
	}
	return b.String()
}

// goImports lists the import paths in a module's Go files, up to 3 folders down.
func goImports(root, dir string) string {
	var b strings.Builder
	re := regexp.MustCompile(`^\s*(?:import\s+)?(?:_\s+|\w+\s+)?"([\w./-]+)"`)
	filepath.WalkDir(filepath.Join(root, dir), func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() {
			if scanSkip[e.Name()] || strings.HasPrefix(e.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			src, _ := os.ReadFile(p)
			for _, l := range strings.Split(string(src), "\n") {
				if m := re.FindStringSubmatch(l); m != nil {
					b.WriteString(m[1] + "\n")
				}
			}
		}
		return nil
	})
	return b.String()
}

// Folders whose programs are helpers, not parts of the running project.
var goNotParts = map[string]bool{"testdata": true, "tools": true, "tooling": true, "scripts": true, "hack": true,
	"examples": true, "example": true, "_examples": true}

// scanGo makes a part of every main package in the module in dir. go run names it after its folder.
func scanGo(root, dir string) ([]*Part, bool) {
	mod := readIn(root, dir, "go.mod")
	if mod == "" {
		return nil, false
	}
	for _, seg := range strings.Split(dir, "/") {
		if goNotParts[seg] {
			return nil, false // a module of its own under tools/ or examples/ is a helper too
		}
	}
	modName, modPath := "", ""
	if m := find(`(?m)^module\s+(\S+)`, mod); m != nil {
		modPath = m[1]
		parts := strings.Split(m[1], "/")
		modName = parts[len(parts)-1]
		if len(parts) > 1 && regexp.MustCompile(`^v\d+$`).MatchString(modName) { // example.com/glow/v3 is glow
			modName = parts[len(parts)-2]
		}
	}
	var mains []string
	base := filepath.Join(root, dir)
	filepath.WalkDir(base, func(p string, e os.DirEntry, err error) error {
		if err != nil || !e.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(base, p)
		if p != base && (scanSkip[e.Name()] || goNotParts[e.Name()] || strings.HasPrefix(e.Name(), ".") ||
			existsIn(base, rel, "go.mod") || strings.Count(filepath.ToSlash(rel), "/") >= 3) {
			return filepath.SkipDir // another module has its own go.mod and is scanned on its own
		}
		if hasMain(p) {
			mains = append(mains, filepath.ToSlash(rel))
		}
		return nil
	})
	if len(mains) == 0 {
		return nil, true
	}
	var parts []*Part
	for _, m := range mains {
		p := &Part{Name: partName(filepath.ToSlash(filepath.Join(dir, m)), modName), Folder: dir, Install: "go mod download",
			Build: "go build ./...", Test: "go test ./...", Run: "go run ./" + m}
		if m == "." {
			p.Run = "go run ."
		}
		p.guess("install", "go.mod")
		p.guess("build", "go.mod")
		p.guess("test", "go.mod")
		p.guess("run", "package main in "+filepath.ToSlash(filepath.Join(dir, m)))
		direct := regexp.MustCompile(`(?m)^.*// indirect.*$`).ReplaceAllString(mod, "") // what a dependency needs, not this program
		direct += goImports(root, dir)                                                  // unless the code imports it itself, or through gorm
		if anyService(goImports(root, dir)) {                                           // the code shows its drivers: follow this program's own imports
			direct = mainImports(root, dir, modPath, m)
		}
		for _, path := range sortedKeys(goServices) {
			if strings.Contains(direct, path) {
				p.needFrom(goServices[path], "go.mod requires "+path)
			}
		}
		envNeeds(root, dir, p)
		mainDir := filepath.ToSlash(filepath.Join(dir, m))
		if f, l, sub := grepIn(root, mainDir, 1, []string{".go"}, goListen); f != "" {
			p.Port = atoi(sub[1])
			p.guess("port", fmt.Sprintf("%s:%d", f, l))
		} else if f, l, sub := grepIn(root, mainDir, 1, []string{".go"}, goFlagPort); f != "" {
			p.Port = atoi(sub[1])
			p.guess("port", fmt.Sprintf("%s:%d, a flag's default", f, l))
		} else if f, l, sub := grepIn(root, mainDir, 1, []string{".go"}, goPortLit); f != "" {
			p.Port = atoi(sub[1])
			p.guess("port", fmt.Sprintf("%s:%d", f, l))
		} else if f, l, _ := grepIn(root, mainDir, 1, []string{".go"}, regexp.MustCompile(`\.Run\(\s*\)`)); f != "" && strings.Contains(mod+readIn(root, mainDir, filepath.Base(f)), "gin-gonic/gin") {
			p.Port = 8080
			p.guess("port", fmt.Sprintf("gin's default, from %s:%d", f, l))
		} else if f, l, sub := grepIn(root, mainDir, 1, configExts, configPort); f != "" {
			p.Port = atoi(sub[1])
			p.guess("port", fmt.Sprintf("%s:%d", f, l))
		} else if n, why := envPort(root, dir); n > 0 {
			p.Port = n
			p.guess("port", why)
		} else if len(mains) == 1 { // one program: its port may be anywhere in the module
			for _, re := range []*regexp.Regexp{goPortConst, configPort} {
				exts := []string{".go"}
				if re == configPort {
					exts = configExts
				}
				if f, l, sub := grepIn(root, dir, 3, exts, re); f != "" {
					p.Port = atoi(sub[1])
					p.guess("port", fmt.Sprintf("%s:%d", f, l))
					break
				}
			}
		}
		if p.Port > 0 {
			p.role = "backend"
		}
		parts = append(parts, p)
	}
	return parts, false
}

// ---- Python ----

// sqliteDefault: the app's settings fall back to SQLite, so a database server is optional.
func sqliteDefault(root, dir string) bool {
	f, _, _ := grepIn(root, dir, 2, []string{".py"}, regexp.MustCompile(`["']sqlite:///|["']django\.db\.backends\.sqlite3["']`))
	return f != ""
}

// readReqs reads a requirements file and the files its -r lines include.
func readReqs(path string, depth int) string {
	b, err := os.ReadFile(path)
	if err != nil || depth == 0 {
		return ""
	}
	s := string(b)
	for _, m := range regexp.MustCompile(`(?m)^\s*-r\s+(\S+)`).FindAllStringSubmatch(s, -1) {
		s += "\n" + readReqs(filepath.Join(filepath.Dir(path), m[1]), depth-1)
	}
	return s
}

var pyServices = []struct{ pkg, svc string }{{"psycopg", "postgres"}, {"asyncpg", "postgres"}, {"mysqlclient", "mysql"},
	{"pymysql", "mysql"}, {"mysql-connector", "mysql"}, {"pymongo", "mongodb"}, {"motor", "mongodb"}, {"mongoengine", "mongodb"},
	{"redis", "redis"}, {"pika", "rabbitmq"}, {"kafka-python", "kafka"}, {"confluent-kafka", "kafka"}, {"nats-py", "nats"}}

func scanPython(root, dir string) ([]*Part, bool) {
	deps := ""
	for _, f := range []string{"pyproject.toml", "Pipfile", "setup.py", "setup.cfg"} {
		deps += strings.ToLower(readIn(root, dir, f))
	}
	reqs := "requirements.txt" // often only for deployment, when a requirements folder has a development file
	for _, f := range []string{"dev.txt", "development.txt", "local.txt", "dev-requirements.txt"} {
		if existsIn(root, dir, filepath.Join("requirements", f)) {
			reqs = "requirements/" + f
			break
		}
	}
	deps += strings.ToLower(regexp.MustCompile(`(?m)#.*$`).ReplaceAllString(readReqs(filepath.Join(root, dir, reqs), 3), "")) // "# via redis" isn't a package
	django := existsIn(root, dir, "manage.py")
	if deps == "" && !django {
		return nil, false
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir}
	for _, i := range []struct{ file, cmd string }{{"uv.lock", "uv sync"}, {"poetry.lock", "poetry install"}, {"pyproject.toml", ""},
		{"Pipfile", "pipenv install"}, {reqs, "pip install -r " + reqs}} {
		if !existsIn(root, dir, i.file) && !(strings.HasSuffix(i.file, ".lock") && existsIn(root, ".", i.file)) {
			continue // a uv or poetry workspace keeps one lockfile at the root
		}
		cmd := i.cmd
		if i.file == "pyproject.toml" {
			if !strings.Contains(readIn(root, dir, i.file), "[tool.poetry]") {
				continue // plain pyproject: requirements.txt, if there is one, says more
			}
			cmd = "poetry install"
		}
		p.Install = cmd
		p.guess("install", i.file)
		break
	}
	if p.Install == "" && existsIn(root, dir, "pyproject.toml") {
		p.Install = "pip install -e ."
		p.guess("install", "pyproject.toml")
	}
	if strings.Contains(deps, "pytest") || existsIn(root, dir, "pytest.ini") || existsIn(root, dir, "conftest.py") {
		p.Test = "pytest"
		p.guess("test", "pytest is a dependency or configured")
	} else if existsIn(root, dir, "tests") {
		p.Test = "pytest"
		p.guess("test", "a tests folder")
	}
	py := []string{".py"}
	switch {
	case django:
		p.Run, p.Port, p.role = "python manage.py runserver", 8000, "backend"
		p.guess("run", "manage.py: a Django project")
		p.Setup = []string{"python manage.py migrate"}
		p.guess("setup", "Django's migrations")
		p.guess("port", "Django's default")
		if !strings.Contains(deps, "pytest-django") && !existsIn(root, dir, "pytest.ini") && !existsIn(root, dir, "conftest.py") {
			p.Test = "python manage.py test"
			p.guess("test", "Django's test runner")
		}
		if f, _, m := grepIn(root, dir, 3, py, regexp.MustCompile(`ENGINE['"]?\s*[:=]\s*['"]django\.db\.backends\.(postgresql|mysql)`)); f != "" && !sqliteDefault(root, dir) {
			p.needFrom(map[string]string{"postgresql": "postgres", "mysql": "mysql"}[m[1]], f)
		}
	case strings.Contains(deps, "fastapi"):
		f, _, m := grepIn(root, dir, 3, py, regexp.MustCompile(`^(\w+)\s*=\s*FastAPI\(`))
		if f == "" { // built by a function: app = get_application(), in a file that imports FastAPI
			f, _, m = grepIn(root, dir, 3, py, regexp.MustCompile(`^(app|application)\s*=\s*\w+\(`))
			if f != "" && !strings.Contains(readIn(root, ".", f), "FastAPI") {
				f = ""
			}
		}
		if f == "" {
			return nil, true
		}
		rel, _ := filepath.Rel(dir, f)
		mod := strings.ReplaceAll(strings.TrimSuffix(filepath.ToSlash(rel), ".py"), "/", ".")
		p.Run, p.Port, p.role = "uvicorn "+mod+":"+m[1]+" --reload", 8000, "backend"
		p.guess("run", "FastAPI app in "+f)
		p.guess("port", "uvicorn's default")
	case strings.Contains(deps, "flask"):
		f, _, _ := grepIn(root, dir, 3, py, regexp.MustCompile(`\bFlask\(`))
		if f == "" {
			return nil, true
		}
		rel, _ := filepath.Rel(dir, f)
		src := readIn(root, ".", f)
		p.role, p.Port = "backend", 5000
		p.guess("port", "Flask's default")
		if strings.Contains(src, "__main__") && strings.Contains(src, ".run(") {
			p.Run = "python " + filepath.ToSlash(rel)
			if m := find(`\.run\([^)]*port\s*=\s*(\d{2,5})`, src); m != nil {
				p.Port = atoi(m[1])
				p.guess("port", f)
			}
		} else {
			mod := strings.TrimSuffix(strings.ReplaceAll(strings.TrimSuffix(filepath.ToSlash(rel), ".py"), "/", "."), ".__init__")
			if top, _, _ := grepIn(root, dir, 0, py, regexp.MustCompile(`^app\s*=\s*(?:create_app|Flask)\(`)); top != "" {
				mod = strings.TrimSuffix(filepath.Base(top), ".py") // it builds the app, with its settings
				f = top
			}
			p.Run = "flask --app " + mod + " run"
		}
		p.guess("run", "Flask app in "+f)
		for _, e := range []string{".flaskenv", ".env"} { // flask run reads FLASK_APP from these itself
			if app := parseEnvFile(filepath.Join(root, dir, e))["FLASK_APP"]; app != "" {
				p.Run = "flask run"
				p.guess("run", e+" FLASK_APP="+app)
				break
			}
		}
	default:
		for _, f := range []string{"main.py", "app.py", "run.py", "__main__.py"} {
			if strings.Contains(readIn(root, dir, f), "__main__") {
				p.Run = "python " + f
				p.guess("run", f+" runs as a script")
				break
			}
		}
		if p.Run == "" {
			return nil, existsIn(root, dir, "pyproject.toml") || existsIn(root, dir, "setup.py")
		}
	}
	sqlite, _, _ := grepIn(root, dir, 2, py, regexp.MustCompile(`["']sqlite:///|["']django\.db\.backends\.sqlite3["']`))
	for _, s := range pyServices {
		if sqlite != "" && (s.svc == "postgres" || s.svc == "mysql") {
			continue // it falls back to SQLite; the server's driver is for deployment
		}
		if regexp.MustCompile(`(?:^|[^\w.])` + regexp.QuoteMeta(s.pkg)).MatchString(deps) { // pypika isn't pika; django-redis is redis
			p.needFrom(s.svc, "package "+s.pkg)
		}
	}
	if f, _, _ := grepIn(root, dir, 3, py, regexp.MustCompile(`["']amqps?://`)); f != "" {
		p.needFrom("rabbitmq", f+" uses an amqp:// broker")
	}
	envNeeds(root, dir, p)
	if n, why := envPort(root, dir); n > 0 {
		p.Port = n
		p.guess("port", why)
	}
	return []*Part{p}, false
}

// ---- Java ----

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
		if existsIn(root, dir, "gradlew") {
			tool = "./gradlew"
		}
	} else if existsIn(root, dir, "mvnw") {
		tool = "./mvnw"
	}
	all := pom + gradle
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Build: tool + build, Test: tool + " test"}
	p.guess("build", file)
	p.guess("test", file)
	mainFile, _, _ := grepIn(root, filepath.Join(dir, "src", "main"), 8, []string{".java", ".kt"}, regexp.MustCompile(`static void main\(|^fun main\(`))
	switch {
	case strings.Contains(all, "spring-boot") || strings.Contains(all, "org.springframework.boot"):
		p.Run, p.Port, p.role = tool+" spring-boot:run", 8080, "backend"
		if pom == "" {
			p.Run = tool + " bootRun"
		}
		p.guess("run", "Spring Boot in "+file)
		p.guess("port", "Spring Boot's default")
		res := filepath.Join("src", "main", "resources")
		if m := find(`(?m)^server\.port\s*=\s*(\d+)`, readIn(root, dir, filepath.Join(res, "application.properties"))); m != nil {
			p.Port = atoi(m[1])
			p.guess("port", "application.properties")
		} else if m := find(`(?m)^server:\s*\n(?:\s+.*\n)*?\s+port:\s*(\d+)`, readIn(root, dir, filepath.Join(res, "application.yml"))); m != nil {
			p.Port = atoi(m[1])
			p.guess("port", "application.yml")
		}
		for _, f := range []string{"application.properties", "application.yml"} {
			if m := find(`jdbc:(postgresql|mysql)://(?:localhost|127\.0\.0\.1)`, readIn(root, dir, filepath.Join(res, f))); m != nil {
				p.needFrom(map[string]string{"postgresql": "postgres", "mysql": "mysql"}[m[1]], f)
			}
		}
	case pom == "" && regexp.MustCompile(`\bapplication\b|mainClass`).MatchString(gradle):
		p.Run = tool + " run"
		p.guess("run", "the application plugin in "+file)
	case pom != "" && mainFile != "" && regexp.MustCompile(`<mainClass>|Main-Class`).MatchString(pom):
		src := readIn(root, ".", mainFile)
		class := strings.TrimSuffix(filepath.Base(mainFile), filepath.Ext(mainFile))
		if m := find(`(?m)^package\s+([\w.]+)`, src); m != nil {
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

// ---- Rust and C ----

func scanRust(root, dir string) ([]*Part, bool) {
	cargo := readIn(root, dir, "Cargo.toml")
	if !strings.Contains(cargo, "[package]") {
		return nil, false // nothing, or a workspace whose members are scanned on their own
	}
	if !existsIn(root, dir, filepath.Join("src", "main.rs")) && !strings.Contains(cargo, "[[bin]]") {
		return nil, true
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Build: "cargo build", Test: "cargo test", Run: "cargo run"}
	for _, k := range []string{"build", "test", "run"} {
		p.guess(k, "Cargo.toml with a binary")
	}
	if f, l, m := grepIn(root, dir, 3, []string{".rs"}, regexp.MustCompile(`"(?:[\d.]+|localhost|\[::\])?:(\d{4,5})"`)); f != "" {
		p.Port, p.role = atoi(m[1]), "backend"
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
		m := find(`add_executable\(\s*([\w.-]+)`, cm)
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

// installIn says how a Node package manager installs in another folder.
func installIn(install, folder string) string {
	switch {
	case strings.HasPrefix(install, "yarn"):
		return "--cwd " + folder
	case strings.HasPrefix(install, "pnpm"):
		return "--dir " + folder
	}
	return "--prefix " + folder
}

var startsAll = regexp.MustCompile(`concurrently|npm-run-all|\brun-p\b|\bturbo\b|nx run-many|lerna run|--workspaces|\s-ws\b|pnpm (?:-r|--recursive)|yarn workspaces|--prefix|--filter`)

// Setup words in a README's commands: migrations, seed data, test data.
var setupWord = regexp.MustCompile(`(?i)\b(?:migrate|migrations?|seed|forge|testdata|initdb|init-db|load_initial_data|loaddata|data:import|db:setup|db upgrade|db init)\b`)

var (
	// A command: a program name and arguments, not a folder tree or prose.
	commandLike = regexp.MustCompile(`^[\w./-]+(?:\s+[^\s│├└─]+)*$`)
	// Never offered as setup: containers, and commands that undo, wipe or create migrations.
	notSetup = regexp.MustCompile(`(?i)docker|compose|kubectl|makemigrations|\b(?:down|reset|drop|rollback|destroy|fresh|new|remove|delete|undo)\b`)
)

// placeholder marks a command shown as an example, not a step: [email], {name}, YOUR_KEY, ...,
// a // comment, or the words example or e.g.
var placeholder = regexp.MustCompile(`(?i)\[[^\]]*\]|\{[^}]*\}|\byour[_-]|\.\.\.|//|\bexample\b|\be\.g\.`)

// runScript is npm, yarn or pnpm running one of the package's scripts.
var runScript = regexp.MustCompile(`^(?:npm run(?:-script)?|yarn(?: run)?|pnpm(?: run)?)\s+([\w:.-]+)`)

// scriptExists says whether cmd can run in the part's folder: a package script it names must be
// in that folder's package.json. Other commands aren't checked.
func scriptExists(root, folder, cmd string) bool {
	m := runScript.FindStringSubmatch(cmd)
	if m == nil {
		return true
	}
	pkg := readJSONPkg(filepath.Join(root, folder, "package.json"))
	return pkg != nil && pkg.Scripts[m[1]] != ""
}

// readmeSetup adds the setup commands a part's README shows, as commands in code blocks.
// Some only the README knows, like flask forge.
func readmeSetup(root string, pl *Plan) {
	for _, p := range pl.Parts {
		for _, name := range []string{"README.md", "readme.md", "README.rst", "README"} {
			text := readIn(root, p.Folder, name)
			if text == "" {
				continue
			}
			inCode := false
			for _, l := range strings.Split(text, "\n") {
				t := strings.TrimSpace(l)
				if strings.HasPrefix(t, "```") {
					inCode = !inCode
					continue
				}
				cmd := strings.TrimSpace(strings.TrimPrefix(t, "$"))
				if !(inCode || strings.HasPrefix(t, "$ ")) || !setupWord.MatchString(cmd) || !commandLike.MatchString(cmd) ||
					strings.ContainsAny(cmd, "#<>") || notSetup.MatchString(cmd) || placeholder.MatchString(cmd) ||
					!scriptExists(root, p.Folder, cmd) || contains(p.Setup, cmd) {
					continue
				}
				p.Setup = append(p.Setup, cmd)
				if from := filepath.ToSlash(filepath.Join(p.Folder, name)); !strings.Contains(p.Why["setup"], from) {
					p.guess("setup", strings.TrimPrefix(p.Why["setup"]+"; ", "; ")+from)
				}
			}
			break
		}
	}
}

// rootStartsAll: when the root's run script starts the other Node parts itself (concurrently,
// turbo, workspaces), that script is the way to run the project, and the parts aren't listed twice.
func rootStartsAll(root string, pl *Plan) {
	pkg := readJSONPkg(filepath.Join(root, "package.json"))
	var top *Part
	for _, p := range pl.Parts {
		if p.Folder == "." && p.script != "" {
			top = p
		}
	}
	if pkg == nil || top == nil || !startsAll.MatchString(pkg.Scripts[top.script]) {
		return
	}
	var keep []*Part
	var folded []string
	for _, p := range pl.Parts {
		if p == top || p.script == "" { // only Node parts are started by a Node script
			keep = append(keep, p)
			continue
		}
		folded = append(folded, p.Folder)
		for _, n := range append([]int{p.Port}, p.MorePorts...) { // the root script starts it, so its ports are the root's too
			if n > 0 && n != top.Port && !containsInt(top.MorePorts, n) {
				top.MorePorts = append(top.MorePorts, n)
				top.guess("port", top.Why["port"]+fmt.Sprintf("; %d from %s (%s)", n, p.Folder, p.Why["port"]))
			}
		}
		if len(pkg.Workspaces) == 0 && p.Install != "" { // without workspaces, each folder installs on its own
			top.Install += " && " + strings.Replace(p.Install, " install", " install "+installIn(p.Install, p.Folder), 1)
			top.guess("install", top.Why["install"]+", and "+p.Folder+" has its own package.json")
		}
		for _, n := range p.Needs {
			top.needFrom(n, p.Folder+" needs it")
		}
	}
	if len(folded) > 0 {
		pl.Parts = keep
		pl.Text = fmt.Sprintf("The root script (%s) starts the parts in %s, so they aren't listed on their own.", top.Run, strings.Join(folded, ", "))
	}
}

// testRunner is Create React App's test script, which fails with "No tests found" when there
// are none.
var testRunner = regexp.MustCompile(`\breact-scripts test\b`)

// hasTestFiles says whether dir has a test it would find, outside node_modules.
func hasTestFiles(dir string) bool {
	found := false
	filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || found {
			return filepath.SkipDir
		}
		if e.IsDir() {
			if p != dir && (notTheApp[e.Name()] || strings.HasPrefix(e.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if testFile.MatchString(e.Name()) || strings.Contains(filepath.ToSlash(p), "/__tests__/") {
			found = true
		}
		return nil
	})
	return found
}
