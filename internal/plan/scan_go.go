package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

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
	if m := checks.Find(`(?s)\nimport \((.*?)\)`, "\n"+src); m != nil {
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
	if m := checks.Find(`(?m)^module\s+(\S+)`, mod); m != nil {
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
			ExistsIn(base, rel, "go.mod") || strings.Count(filepath.ToSlash(rel), "/") >= 3) {
			return filepath.SkipDir // another module has its own go.mod and is scanned on its own
		}
		if checks.HasMain(p) {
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
		for _, path := range checks.SortedKeys(goServices) {
			if strings.Contains(direct, path) {
				p.needFrom(goServices[path], "go.mod requires "+path)
			}
		}
		envNeeds(root, dir, p)
		mainDir := filepath.ToSlash(filepath.Join(dir, m))
		if f, l, sub := GrepIn(root, mainDir, 1, []string{".go"}, goListen); f != "" {
			p.Port = checks.Atoi(sub[1])
			p.guess("port", fmt.Sprintf("%s:%d", f, l))
		} else if f, l, sub := GrepIn(root, mainDir, 1, []string{".go"}, goFlagPort); f != "" {
			p.Port = checks.Atoi(sub[1])
			p.guess("port", fmt.Sprintf("%s:%d, a flag's default", f, l))
		} else if f, l, sub := GrepIn(root, mainDir, 1, []string{".go"}, goPortLit); f != "" {
			p.Port = checks.Atoi(sub[1])
			p.guess("port", fmt.Sprintf("%s:%d", f, l))
		} else if f, l, _ := GrepIn(root, mainDir, 1, []string{".go"}, regexp.MustCompile(`\.Run\(\s*\)`)); f != "" && strings.Contains(mod+readIn(root, mainDir, filepath.Base(f)), "gin-gonic/gin") {
			p.Port = 8080
			p.guess("port", fmt.Sprintf("gin's default, from %s:%d", f, l))
		} else if f, l, sub := GrepIn(root, mainDir, 1, configExts, configPort); f != "" {
			p.Port = checks.Atoi(sub[1])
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
				if f, l, sub := GrepIn(root, dir, 3, exts, re); f != "" {
					p.Port = checks.Atoi(sub[1])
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

// sqliteDefault: the app's settings fall back to SQLite, so a database server is optional.
func sqliteDefault(root, dir string) bool {
	f, _, _ := GrepIn(root, dir, 2, []string{".py"}, regexp.MustCompile(`["']sqlite:///|["']django\.db\.backends\.sqlite3["']`))
	return f != ""
}
