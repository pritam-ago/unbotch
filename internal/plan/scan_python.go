package plan

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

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
		if ExistsIn(root, dir, filepath.Join("requirements", f)) {
			reqs = "requirements/" + f
			break
		}
	}
	deps += strings.ToLower(regexp.MustCompile(`(?m)#.*$`).ReplaceAllString(readReqs(filepath.Join(root, dir, reqs), 3), "")) // "# via redis" isn't a package
	django := ExistsIn(root, dir, "manage.py")
	if deps == "" && !django {
		return nil, false
	}
	p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir}
	for _, i := range []struct{ file, cmd string }{{"uv.lock", "uv sync"}, {"poetry.lock", "poetry install"}, {"pyproject.toml", ""},
		{"Pipfile", "pipenv install"}, {reqs, "pip install -r " + reqs}} {
		if !ExistsIn(root, dir, i.file) && !(strings.HasSuffix(i.file, ".lock") && ExistsIn(root, ".", i.file)) {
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
	if p.Install == "" && ExistsIn(root, dir, "pyproject.toml") {
		p.Install = "pip install -e ."
		p.guess("install", "pyproject.toml")
	}
	if strings.Contains(deps, "pytest") || ExistsIn(root, dir, "pytest.ini") || ExistsIn(root, dir, "conftest.py") {
		p.Test = "pytest"
		p.guess("test", "pytest is a dependency or configured")
	} else if ExistsIn(root, dir, "tests") {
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
		if !strings.Contains(deps, "pytest-django") && !ExistsIn(root, dir, "pytest.ini") && !ExistsIn(root, dir, "conftest.py") {
			p.Test = "python manage.py test"
			p.guess("test", "Django's test runner")
		}
		if f, _, m := GrepIn(root, dir, 3, py, regexp.MustCompile(`ENGINE['"]?\s*[:=]\s*['"]django\.db\.backends\.(postgresql|mysql)`)); f != "" && !sqliteDefault(root, dir) {
			p.needFrom(map[string]string{"postgresql": "postgres", "mysql": "mysql"}[m[1]], f)
		}
	case strings.Contains(deps, "fastapi"):
		f, _, m := GrepIn(root, dir, 3, py, regexp.MustCompile(`^(\w+)\s*=\s*FastAPI\(`))
		if f == "" { // built by a function: app = get_application(), in a file that imports FastAPI
			f, _, m = GrepIn(root, dir, 3, py, regexp.MustCompile(`^(app|application)\s*=\s*\w+\(`))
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
		f, _, _ := GrepIn(root, dir, 3, py, regexp.MustCompile(`\bFlask\(`))
		if f == "" {
			return nil, true
		}
		rel, _ := filepath.Rel(dir, f)
		src := readIn(root, ".", f)
		p.role, p.Port = "backend", 5000
		p.guess("port", "Flask's default")
		if strings.Contains(src, "__main__") && strings.Contains(src, ".run(") {
			p.Run = "python " + filepath.ToSlash(rel)
			if m := checks.Find(`\.run\([^)]*port\s*=\s*(\d{2,5})`, src); m != nil {
				p.Port = checks.Atoi(m[1])
				p.guess("port", f)
			}
		} else {
			mod := strings.TrimSuffix(strings.ReplaceAll(strings.TrimSuffix(filepath.ToSlash(rel), ".py"), "/", "."), ".__init__")
			if top, _, _ := GrepIn(root, dir, 0, py, regexp.MustCompile(`^app\s*=\s*(?:create_app|Flask)\(`)); top != "" {
				mod = strings.TrimSuffix(filepath.Base(top), ".py") // it builds the app, with its settings
				f = top
			}
			p.Run = "flask --app " + mod + " run"
		}
		p.guess("run", "Flask app in "+f)
		for _, e := range []string{".flaskenv", ".env"} { // flask run reads FLASK_APP from these itself
			if app := checks.ParseEnvFile(filepath.Join(root, dir, e))["FLASK_APP"]; app != "" {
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
			return nil, ExistsIn(root, dir, "pyproject.toml") || ExistsIn(root, dir, "setup.py")
		}
	}
	sqlite, _, _ := GrepIn(root, dir, 2, py, regexp.MustCompile(`["']sqlite:///|["']django\.db\.backends\.sqlite3["']`))
	for _, s := range pyServices {
		if sqlite != "" && (s.svc == "postgres" || s.svc == "mysql") {
			continue // it falls back to SQLite; the server's driver is for deployment
		}
		if regexp.MustCompile(`(?:^|[^\w.])` + regexp.QuoteMeta(s.pkg)).MatchString(deps) { // pypika isn't pika; django-redis is redis
			p.needFrom(s.svc, "package "+s.pkg)
		}
	}
	if f, _, _ := GrepIn(root, dir, 3, py, regexp.MustCompile(`["']amqps?://`)); f != "" {
		p.needFrom("rabbitmq", f+" uses an amqp:// broker")
	}
	envNeeds(root, dir, p)
	if n, why := envPort(root, dir); n > 0 {
		p.Port = n
		p.guess("port", why)
	}
	return []*Part{p}, false
}
