package plan

import (
	"fmt"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// General mistakes found by scanning 20 public projects (docs/scan-scores.md), each as a
// small made-up project. check returns what's wrong, or "".
var scanFixes = []struct {
	name  string
	files map[string]string
	check func(*Plan) string
}{
	{"folded parts keep their installs", map[string]string{
		"package.json":      `{"name":"shop","scripts":{"dev":"concurrently \"npm run server\" \"npm run client\"","server":"node backend/server.js","client":"npm start --prefix frontend"},"dependencies":{"express":"4"}}`,
		"package-lock.json": "{}", "frontend/package.json": `{"scripts":{"start":"react-scripts start"},"dependencies":{"react":"18"}}`},
		func(pl *Plan) string {
			return wantField(pl, "shop", "install", "npm install && npm install --prefix frontend")
		}},
	{"port at the end of a chain", map[string]string{
		"package.json": `{"name":"hs","scripts":{"start":"node app.js"},"dependencies":{"express":"4"}}`,
		"app.js":       "app.set('port', process.env.PORT || process.env.OPENSHIFT_NODEJS_PORT || 8080);\n"},
		func(pl *Plan) string { return wantField(pl, "hs", "port", "8080") }},
	{"prisma schema elsewhere", map[string]string{
		"package.json":             `{"name":"rw","scripts":{"start":"node dist/main.js"},"dependencies":{"@prisma/client":"4"},"prisma":{"schema":"src/prisma/schema.prisma"}}`,
		"src/prisma/schema.prisma": "datasource db {\n  provider = \"postgresql\"\n  url = env(\"DATABASE_URL\")\n}\n"},
		func(pl *Plan) string { return wantField(pl, "rw", "needs", "postgres") }},
	{"setup script before the first run", map[string]string{
		"package.json": `{"name":"remix","scripts":{"setup":"prisma generate && prisma migrate deploy","dev":"remix vite:dev"},"dependencies":{"@remix-run/node":"2"}}`},
		func(pl *Plan) string { return wantField(pl, "remix", "setup", "npm run setup") }},
	{"bun's text lockfile", map[string]string{
		"package.json": `{"name":"b","scripts":{"dev":"vite"},"devDependencies":{"vite":"5"}}`, "bun.lock": "{}"},
		func(pl *Plan) string { return wantField(pl, "b", "install", "bun install") }},
	{"no ports from test files", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {}\n",
		"main_test.go": "package main\n\nimport \"net/http\"\n\nfunc TestX() { http.ListenAndServe(\":4444\", nil) }\n"},
		func(pl *Plan) string { return wantField(pl, "x", "port", "") }},
	{"indirect requirements aren't needs", map[string]string{
		"go.mod":  "module x\n\ngo 1.22\n\nrequire (\n\tgithub.com/jackc/pgx/v5 v5.5.0\n\tgithub.com/go-sql-driver/mysql v1.7.1 // indirect\n)\n",
		"main.go": "package main\n\nfunc main() {}\n"},
		func(pl *Plan) string { return wantField(pl, "x", "needs", "postgres") }},
	{"go port in a variable", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\nconst defaultAddress = \":9090\"\n\nfunc main() {}\n"},
		func(pl *Plan) string { return wantField(pl, "x", "port", "9090") }},
	{"tools aren't services", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n", "cmd/api/main.go": "package main\n\nfunc main() {}\n",
		"tools/gen/main.go": "package main\n\nfunc main() {}\n", "examples/hello/main.go": "package main\n\nfunc main() {}\n"},
		func(pl *Plan) string {
			if len(pl.Parts) != 1 {
				return "want only api"
			}
			return ""
		}},
	{"a Makefile run target in a Go project", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {}\n", "Makefile": "run:\n\tgo run .\n"},
		func(pl *Plan) string {
			if len(pl.Parts) != 1 {
				return "the Makefile isn't another part"
			}
			return ""
		}},
	{"requirements in a folder", map[string]string{
		"requirements.txt": "-r requirements/common.txt\n", "requirements/common.txt": "flask==3.0\npsycopg2==2.9\n",
		"flasky.py": "from app import create_app\napp = create_app()\n", "app/__init__.py": "from flask import Flask\ndef create_app():\n    return Flask(__name__)\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "needs", "postgres") }},
	{"FLASK_APP and packages", map[string]string{
		"requirements.txt": "flask\n", ".flaskenv": "FLASK_APP=microblog.py\n", "microblog.py": "from app import app\n",
		"app/__init__.py": "from flask import Flask\napp = Flask(__name__)\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "run", "flask run") }},
	{"uv lockfile at the root", map[string]string{
		"pyproject.toml": "[tool.uv.workspace]\nmembers = [\"backend\"]\n", "uv.lock": "",
		"backend/pyproject.toml": "[project]\nname = \"app\"\ndependencies = [\"fastapi\"]\n", "backend/app/main.py": "from fastapi import FastAPI\napp = FastAPI()\n"},
		func(pl *Plan) string { return wantField(pl, "backend", "install", "uv sync") }},
	{"in-memory database by default", map[string]string{
		"pom.xml": "<project><parent><artifactId>spring-boot-starter-parent</artifactId></parent><dependencies>" +
			"<dependency><artifactId>h2</artifactId></dependency><dependency><artifactId>postgresql</artifactId><scope>runtime</scope></dependency></dependencies></project>\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "needs", "") }},
	{"examples don't make a maven project a program", map[string]string{
		"pom.xml":                            "<project><artifactId>lib</artifactId><packaging>jar</packaging></project>\n",
		"src/main/java/x/examples/Demo.java": "package x.examples;\npublic class Demo { public static void main(String[] a) {} }\n"},
		func(pl *Plan) string {
			if len(pl.Parts) != 0 {
				return "it's a library"
			}
			return ""
		}},
	{"development requirements, not production", map[string]string{
		"manage.py": "", "requirements.txt": "-r requirements/production.txt\n", "requirements/base.txt": "Django==5.0\n",
		"requirements/production.txt": "-r base.txt\npsycopg2==2.9\nredis==5.0\n", "requirements/development.txt": "-r base.txt\ndjango-debug-toolbar\n"},
		func(pl *Plan) string {
			if m := wantField(pl, pl.Name, "install", "pip install -r requirements/development.txt"); m != "" {
				return m
			}
			return wantField(pl, pl.Name, "needs", "")
		}},
	{"a top-level file builds the Flask app", map[string]string{
		"requirements.txt": "flask\n", "flasky.py": "import os\nfrom app import create_app\n\napp = create_app(os.getenv('FLASK_CONFIG') or 'default')\n",
		"app/__init__.py": "from flask import Flask\n\ndef create_app(config):\n    return Flask(__name__)\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "run", "flask --app flasky run") }},
	{"nats is a service", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n\nrequire github.com/nats-io/nats.go v1.56.0\n", "main.go": "package main\n\nfunc main() {}\n"},
		func(pl *Plan) string { return wantField(pl, "x", "needs", "nats") }},
	{"SQLite by default", map[string]string{
		"requirements.txt": "flask\npsycopg2\n", "app.py": "from flask import Flask\napp = Flask(__name__)\n",
		"config.py": "import os\nSQLALCHEMY_DATABASE_URI = os.environ.get('DATABASE_URL') or 'sqlite:///app.db'\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "needs", "") }},
	{"HTTP_PORT in .env.example", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n", "cmd/app/main.go": "package main\n\nfunc main() {}\n", ".env.example": "PG_PORT=5432\nHTTP_PORT=8080\n"},
		func(pl *Plan) string { return wantField(pl, "app", "port", "8080") }},
	{"several lockfiles: npm's own wins", map[string]string{
		"package.json": `{"name":"two","scripts":{"dev":"node s.js"}}`, "package-lock.json": "{}", "pnpm-lock.yaml": ""},
		func(pl *Plan) string { return wantField(pl, "two", "install", "npm install") }},
	{"a backend's port from its frontend's proxy", map[string]string{
		"package.json":          `{"name":"chat","scripts":{"start":"node server.js"},"dependencies":{"express":"4"}}`,
		"server.js":             "app.listen(process.env.PORT)\n",
		"frontend/package.json": `{"scripts":{"start":"react-scripts start"},"proxy":"http://127.0.0.1:5000","dependencies":{"react":"18","react-scripts":"5"}}`},
		func(pl *Plan) string { return wantField(pl, "chat", "port", "5000") }},
	{"go port as a flag default", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n", "app.go": "package main\n\nimport \"flag\"\n\nfunc main() {\n\tflag.StringVar(&port, \"port\", getEnv(\"WHOAMI_PORT_NUMBER\", \"80\"), \"port\")\n}\n"},
		func(pl *Plan) string { return wantField(pl, "x", "port", "80") }},
	{"go port in a config file or constant", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n", "cmd/server/main.go": "package main\n\nfunc main() {}\n",
		"internal/config/config.go": "package config\n\nconst defaultServerPort = 8080\n"},
		func(pl *Plan) string { return wantField(pl, "server", "port", "8080") }},
	{"a driver used through gorm's dialect", map[string]string{
		"go.mod":  "module x\n\ngo 1.12\n\nrequire (\n\tgithub.com/go-sql-driver/mysql v1.4.1 // indirect\n\tgithub.com/jinzhu/gorm v1.9.0\n)\n",
		"main.go": "package main\n\nimport _ \"github.com/jinzhu/gorm/dialects/mysql\"\n\nfunc main() {}\n"},
		func(pl *Plan) string { return wantField(pl, "x", "needs", "mysql") }},
	{"a separate module under tools", map[string]string{
		"svc/go.mod": "module svc\n\ngo 1.22\n", "svc/main.go": "package main\n\nfunc main() {}\n",
		"tools/c4/go.mod": "module c4\n\ngo 1.22\n", "tools/c4/main.go": "package main\n\nfunc main() {}\n"},
		func(pl *Plan) string {
			if len(pl.Parts) != 1 {
				return "the tool module isn't a part"
			}
			return ""
		}},
	{"a module's major version isn't its name", map[string]string{
		"go.mod": "module charm.land/glow/v3\n\ngo 1.22\n", "main.go": "package main\n\nfunc main() {}\n"},
		func(pl *Plan) string { return wantField(pl, "glow", "run", "go run .") }},
	{"a FastAPI app built by a function", map[string]string{
		"pyproject.toml": "[tool.poetry]\nname = \"rw\"\n\n[tool.poetry.dependencies]\nfastapi = \"*\"\n",
		"app/main.py":    "from fastapi import FastAPI\n\ndef get_application() -> FastAPI:\n    return FastAPI()\n\napp = get_application()\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "run", "uvicorn app.main:app --reload") }},
	{"a Flask app not named __name__", map[string]string{
		"requirements.txt": "Flask==3.0\n", ".flaskenv": "FLASK_APP=bluelog\n",
		"bluelog/__init__.py": "from flask import Flask\n\ndef create_app():\n    app = Flask('bluelog')\n    return app\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "run", "flask run") }},
	{"Django falls back to SQLite", map[string]string{
		"manage.py": "", "requirements.txt": "Django\npsycopg2-binary\n",
		"app/settings.py": "DATABASES = {'default': {'ENGINE': os.environ.get('SQL_ENGINE', 'django.db.backends.sqlite3')}}\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "needs", "") }},
	{"RabbitMQ from an amqp:// URL", map[string]string{
		"manage.py": "", "requirements.txt": "Django\ncelery\n",
		"settings/config.py": "CELERY_BROKER_URL = f\"amqp://{user}:{pw}@{host}:5672/taiga\"\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "needs", "rabbitmq") }},
	{"comments in requirements aren't packages", map[string]string{
		"manage.py": "", "requirements.txt": "Django==5.0\n    # via redis-py-cluster\nkombu==5.0\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "needs", "") }},
	{"Django tested with pytest", map[string]string{
		"manage.py": "", "requirements.txt": "Django\n", "pytest.ini": "[pytest]\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "test", "pytest") }},
	{"setup steps the README names", map[string]string{
		"requirements.txt": "flask\n", ".flaskenv": "FLASK_APP=blog\n", "blog/__init__.py": "from flask import Flask\napp = Flask('blog')\n",
		"README.md": "# Blog\n\n```\n$ pip install -r requirements.txt\n$ flask forge\n$ flask run\n```\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "setup", "flask forge") }},
	{"each Go program needs what it imports", map[string]string{
		"go.mod":            "module shop\n\ngo 1.22\n\nrequire (\n\tgithub.com/lib/pq v1.10.0\n\tgithub.com/rabbitmq/amqp091-go v1.9.0\n)\n",
		"cmd/api/main.go":   "package main\n\nimport _ \"shop/internal/db\"\n\nfunc main() {}\n",
		"internal/db/db.go": "package db\n\nimport _ \"github.com/lib/pq\"\n",
		"cmd/proxy/main.go": "package main\n\nimport \"net/http\"\n\nfunc main() { http.ListenAndServe(\":5000\", nil) }\n"},
		func(pl *Plan) string {
			if m := wantField(pl, "api", "needs", "postgres"); m != "" {
				return m
			}
			return wantField(pl, "proxy", "needs", "")
		}},
	{"pypika isn't pika", map[string]string{
		"requirements.txt": "fastapi\npypika==0.48\n", "main.py": "from fastapi import FastAPI\napp = FastAPI()\n"},
		func(pl *Plan) string { return wantField(pl, pl.Name, "needs", "") }},
	{"only safe setup commands from a README", map[string]string{
		"go.mod": "module x\n\ngo 1.22\n", "cmd/server/main.go": "package main\n\nfunc main() {}\n",
		"README.md": "# x\n\n```\n├── migrations           database migrations\n└── testdata             test data scripts\n```\n\n```shell\nmake testdata\nmake migrate\nmake migrate-down\nmake migrate-reset\nmake migrate-new\n```\n"},
		func(pl *Plan) string {
			p := pl.Parts[0]
			if got := strings.Join(p.Setup, " | "); got != "make testdata | make migrate" {
				return "setup: " + got
			}
			if p.Why["setup"] != "README.md" {
				return "why: " + p.Why["setup"]
			}
			return ""
		}},
}

func TestScanFixes(t *testing.T) {
	for _, c := range scanFixes {
		t.Run(c.name, func(t *testing.T) {
			pl := ScanProject(testkit.Setup(t, c.files))
			if msg := c.check(pl); msg != "" {
				t.Errorf("%s\n%s", msg, pl.RunMD())
			}
		})
	}
}

// wantField checks one field of a part; want "" means it must be empty.
func wantField(pl *Plan, part, key, want string) string {
	for _, p := range pl.Parts {
		if p.Name != part {
			continue
		}
		got := ""
		for _, f := range p.fields() {
			if f[0] == key {
				got = f[1]
			}
		}
		if got != want {
			return fmt.Sprintf("%s: want %s %q, got %q", part, key, want, got)
		}
		return ""
	}
	var names []string
	for _, p := range pl.Parts {
		names = append(names, p.Name)
	}
	return fmt.Sprintf("no part %q, only %s", part, strings.Join(names, ", "))
}

// The same project always gives the same plan, reasons included: init twice writes the same file.
func TestScanIsStable(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{
		"go.mod":              "module x\n\ngo 1.22\n\nrequire (\n\tgithub.com/jackc/pgx/v5 v5.5.0\n\tgithub.com/redis/go-redis/v9 v9.3.0\n\tgithub.com/rabbitmq/amqp091-go v1.9.0\n)\n",
		"main.go":             "package main\n\nfunc main() {}\n",
		"web/package.json":    `{"scripts":{"dev":"node s.js"},"dependencies":{"express":"4","pg":"8","ioredis":"5","mongoose":"8"}}`,
		"py/requirements.txt": "flask\npsycopg2\nredis\npymongo\n", "py/app.py": "from flask import Flask\napp = Flask(__name__)\n",
	})
	first := ScanProject(dir).Explain()
	for i := 0; i < 20; i++ {
		if again := ScanProject(dir).Explain(); again != first {
			t.Fatalf("scan %d differs:\n%s\nfirst:\n%s", i+2, again, first)
		}
	}
}

// One-time steps a project needs before it first runs: migrations and seed data.
func TestScanSetup(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"package.json":         `{"name":"shop","scripts":{"dev":"next dev","db:seed":"tsx seed.ts","setup":"node setup.js"},"dependencies":{"next":"14","@prisma/client":"5"}}`,
		"prisma/schema.prisma": "datasource db {\n  provider = \"postgresql\"\n}\n",

		"prisma/migrations/0001_init/migration.sql": "CREATE TABLE x();\n",
	}))
	got := partOf(t, pl, "shop").Setup
	if strings.Join(got, " | ") != "npm run setup | npx prisma migrate deploy | npm run db:seed" || pl.Parts[0].Install != "npm install" {
		t.Errorf("setup %q, install %q", got, pl.Parts[0].Install)
	}
	pl = ScanProject(testkit.Setup(t, map[string]string{"manage.py": "", "requirements.txt": "django\n"}))
	if s := pl.Parts[0].Setup; len(s) != 1 || s[0] != "python manage.py migrate" {
		t.Errorf("django: %q", s)
	}
	// A root script that starts the frontend too: both ports.
	pl = ScanProject(testkit.Setup(t, map[string]string{
		"package.json":          `{"name":"p","scripts":{"dev":"concurrently \"node server.js\" \"npm start --prefix frontend\""},"dependencies":{"express":"4"}}`,
		"server.js":             "app.listen(5000)\n",
		"frontend/package.json": `{"scripts":{"start":"react-scripts start"},"dependencies":{"react":"18","react-scripts":"5"}}`,
	}))
	if m := wantField(pl, "p", "port", "5000, 3000"); m != "" {
		t.Error(m)
	}
}

// A dev server builds as it goes: a build step before it only makes every start slow. Anything
// that runs built files keeps it.
func TestScanNoBuildForDevServers(t *testing.T) {
	for _, c := range []struct {
		dev   string
		build bool
	}{
		{"vite", false},
		{"vite --host", false},
		{"next dev", false},
		{"next dev --turbo", false},
		{"nodemon server.js", false},
		{"tsx watch src/index.ts", false},
		{"ts-node-dev src/index.ts", false},
		{"node --watch server.js", false},
		{"react-scripts start", false},
		{"ng serve", false},
		{"nuxt dev", false},
		{"webpack serve", false},
		{"next start", true},
		{"vite preview", true},
		{"node dist/index.js", true},
		{"tsx src/index.ts", true},
	} {
		pl := ScanProject(testkit.Setup(t, map[string]string{
			"package.json": `{"name":"app","scripts":{"dev":"` + c.dev + `","build":"tsc"}}`,
		}))
		if got := partOf(t, pl, "app").Build != ""; got != c.build {
			t.Errorf("dev %q: build step %v, want %v", c.dev, got, c.build)
		}
	}
}
