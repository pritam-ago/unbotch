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

func ExistsIn(root, dir, name string) bool {
	_, err := os.Stat(filepath.Join(root, dir, name))
	return err == nil
}

// GrepIn finds re in the files of dir with one of exts, up to depth folders down.
// It returns the file (relative to root), line and submatches.
func GrepIn(root, dir string, depth int, exts []string, re *regexp.Regexp) (string, int, []string) {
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
		if !checks.Contains(exts, filepath.Ext(p)) || testFile.MatchString(e.Name()) {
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
	"s3": "9000", "mail": "1025", "memcached": "11211", "meilisearch": "7700"}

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

var localURL = regexp.MustCompile(`(?i)^(mongodb(?:\+srv)?|postgres(?:ql)?|mysql|redis|amqp|kafka)://(?:[^@/]*@)?(localhost|127\.0\.0\.1|0\.0\.0\.0|host\.docker\.internal)|(?:localhost|127\.0\.0\.1):(\d{2,5})`)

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
			scheme := map[string]string{"mongodb": "mongodb", "mongodb+srv": "mongodb", "postgres": "postgres", "postgresql": "postgres",
				"mysql": "mysql", "redis": "redis", "amqp": "rabbitmq", "kafka": "kafka"}[strings.ToLower(m[1])]
			if scheme == "" {
				for _, s := range checks.SortedKeys(ServicePort) {
					if ServicePort[s] == m[3] {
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
