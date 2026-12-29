package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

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

func ReadJSONPkg(path string) *nodePkg {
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

// AllDeps is its dependencies and devDependencies together.
func (p *nodePkg) AllDeps() map[string]string {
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
	if p := scanDeno(root, dir); p != nil {
		return []*Part{p}, false
	}
	pkg := ReadJSONPkg(filepath.Join(root, dir, "package.json"))
	if pkg == nil {
		return nil, false
	}
	tool, lock := "npm", "package.json"
	if ExistsIn(root, dir, "package-lock.json") || ExistsIn(root, ".", "package-lock.json") {
		tool, lock = "npm", "package-lock.json" // with other lockfiles too, those are usually leftovers
	} else {
		for _, l := range []struct{ file, tool string }{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lockb", "bun"}, {"bun.lock", "bun"}, {"package-lock.json", "npm"}} {
			if ExistsIn(root, dir, l.file) || ExistsIn(root, ".", l.file) {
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
	for _, dep := range checks.SortedKeys(nodeServices) {
		if pkg.has(dep) {
			p.needFrom(nodeServices[dep], "package "+dep)
		}
	}
	schema := filepath.Join("prisma", "schema.prisma")
	if pkg.Prisma.Schema != "" { // package.json can say where it is
		schema = pkg.Prisma.Schema
	}
	if s := readIn(root, dir, schema); s != "" {
		if m := checks.Find(`provider\s*=\s*"(postgresql|mysql|mongodb)"`, s); m != nil {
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
	if m := checks.Find(`(?:--port[= ]|-p )(\d{2,5})\b`, pkg.Scripts[p.script]); m != nil {
		p.Port = checks.Atoi(m[1])
		p.guess("port", "the run script")
	} else if n, why := envPort(root, dir); n > 0 {
		p.Port = n
		p.guess("port", why)
	} else if f, l, m := GrepIn(root, dir, 2, []string{".js", ".ts", ".mjs", ".cjs"},
		regexp.MustCompile(`(?:\.listen\(\s*(?:process\.env\.PORT\s*(?:\|\||\?\?)\s*)?|\bPORT\b[^\n;]*?(?:\|\||\?\?|=)\s*)['"]?(\d{4,5})\b`)); f != "" {
		p.Port = checks.Atoi(m[1])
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
			p.talksTo, p.talksFrom = checks.Atoi(m[1]), "package.json proxy"
		} else if f, _, m := GrepIn(root, dir, 1, []string{".js", ".ts", ".mjs"}, regexp.MustCompile(`(?:target|proxy)\W.*(?:localhost|127\.0\.0\.1):(\d{2,5})`)); f != "" {
			p.talksTo, p.talksFrom = checks.Atoi(m[1]), f
		} else {
			for _, f := range []string{".env", ".env.example", ".env.local", ".env.development"} {
				env := checks.ParseEnvFile(filepath.Join(root, dir, f))
				for _, k := range checks.SortedKeys(env) {
					if m := nodeTalksTo.FindStringSubmatch(env[k]); m != nil {
						p.talksTo, p.talksFrom = checks.Atoi(m[1]), filepath.ToSlash(filepath.Join(dir, f))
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
	if !migrated && ExistsIn(root, dir, filepath.Join(schema, "migrations")) {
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
			if p != dir && (checks.NotTheApp[e.Name()] || strings.HasPrefix(e.Name(), ".")) {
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
