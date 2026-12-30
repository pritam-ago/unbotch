package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Wrong plans found on public projects (docs/scores/scan-scores.md), each as a small made-up one.
// want is a line of the printed plan, spaces squeezed; not is text it must not have.
var realPlans = []struct {
	name      string
	files     map[string]string
	want, not []string
}{
	{"a service used only when its setting is there is optional", map[string]string{
		"package.json": `{"name":"stats","scripts":{"dev":"next dev"},"dependencies":{"next":"16","redis":"5","kafkajs":"2","pg":"8"}}`,
		"src/redis.ts": "const enabled = !!process.env.REDIS_URL;\n",
		"src/kafka.ts": "const enabled = Boolean(process.env.KAFKA_URL && process.env.KAFKA_BROKER);\n"},
		[]string{"needs postgres", "optional kafka, redis", "used only when REDIS_URL is set, src/redis.ts:1"}, []string{`":6379"`}},
	{"a template's own files aren't the project", map[string]string{
		"tool.py": "print(1)\n", "requirements.txt": "cookiecutter\n",
		"{{cookiecutter.project_name}}/pyproject.toml": "[project]\nname = \"{{ cookiecutter.project_name }}\"\n", "{{cookiecutter.project_name}}/main.py": "print(1)\n",
		"templates/Gemfile": "gem 'nesta'\n<% if @options['vlad'] %>gem 'vlad'<% end %>\n", "templates/config.ru": "run App\n"},
		nil, []string{"cookiecutter.project_name", "folder templates"}},
	{"a program for several .NET versions", map[string]string{
		"Api.csproj": `<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup><TargetFrameworks>net9.0;net10.0;net8.0</TargetFrameworks></PropertyGroup></Project>`},
		[]string{"run dotnet run --framework net10.0"}, nil},
	{"a web library in .NET", map[string]string{
		"Mvc.csproj": `<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup><TargetFramework>net10.0</TargetFramework><OutputType>Library</OutputType></PropertyGroup></Project>`},
		[]string{"only libraries"}, []string{"dotnet run"}},
	{"a program behind a build tag, in a library's folder", map[string]string{
		"go.mod": "module x.com/gocql\n\ngo 1.24\n", "session.go": "package gocql\n", "gen.go": "//go:build genhostinfo\n\npackage main\n\nfunc main() {}\n"},
		[]string{"only libraries"}, []string{"go run ."}},
	{"a Maven module its parent doesn't list", map[string]string{
		"pom.xml": "<project><artifactId>all</artifactId><modules><module>core</module></modules></project>", "core/pom.xml": "<project><artifactId>core</artifactId></project>",
		"bench/pom.xml":              "<project><artifactId>bench</artifactId><build><plugins><plugin><groupId>org.springframework.boot</groupId><artifactId>spring-boot-maven-plugin</artifactId></plugin></plugins></build><dependencies><dependency><groupId>x</groupId><artifactId>core</artifactId></dependency></dependencies></project>",
		"bench/src/main/java/B.java": "@SpringBootApplication\nclass B { public static void main(String[] a) {} }\n"},
		[]string{"folder bench"}, []string{"-pl :bench"}},
	{"a service the code insists on is needed", map[string]string{
		"package.json": `{"name":"q","scripts":{"start":"node a.js"},"dependencies":{"redis":"5"}}`,
		"a.js":         "if (!process.env.REDIS_URL) throw new Error('set REDIS_URL');\n"},
		[]string{"needs redis"}, []string{"optional"}},
	{"one database driver is a need", map[string]string{
		"package.json": `{"name":"api","scripts":{"start":"node a.js"},"dependencies":{"mongoose":"8"}}`},
		[]string{"needs mongodb"}, []string{"optional"}},
	{"SQLite beside server drivers makes them optional", map[string]string{
		"go.mod":  "module x.com/memo\n\ngo 1.24\n\nrequire (\n\tgithub.com/lib/pq v1.10.9\n\tgithub.com/go-sql-driver/mysql v1.8.1\n\tmodernc.org/sqlite v1.33.0\n)\n",
		"main.go": "package main\n\nimport (\n\t_ \"github.com/lib/pq\"\n\t_ \"github.com/go-sql-driver/mysql\"\n)\n\nfunc main() {\n\trootCmd.Flags().Int(\"port\", 8081, \"port of server\")\n}\n"},
		[]string{"optional mysql, postgres", "port 8081"}, []string{"\nneeds"}},
	{"an address in .env settles which database", map[string]string{
		"package.json": `{"name":"cms","scripts":{"start":"node a.js"},"dependencies":{"pg":"8","mysql2":"3"}}`,
		".env.example": "DATABASE_URL=postgres://u:p@localhost:5432/cms\n"},
		[]string{"needs postgres", "optional mysql"}, nil},
	{"a tool with many clients needs none", map[string]string{
		"package.json": `{"name":"kuma","scripts":{"start":"node a.js"},"dependencies":{"pg":"8","mysql2":"3","mongodb":"6","redis":"5","kafkajs":"2"}}`},
		[]string{"optional kafka, mongodb, mysql, postgres, redis"}, []string{"needs"}},
	{"Flask config decides an optional service", map[string]string{
		"requirements.txt": "flask\nelasticsearch\nredis\n",
		"app.py":           "from flask import Flask\napp = Flask(__name__)\napp.es = Elasticsearch([app.config['ELASTICSEARCH_URL']]) \\\n    if app.config['ELASTICSEARCH_URL'] else None\n"},
		[]string{"needs redis", "optional elasticsearch"}, nil},
	{"a frontend's API address on 9000 isn't S3, nor the backend's", map[string]string{
		"pyproject.toml": "[project]\nname='m'\ndependencies=['fastapi','uvicorn']\n", "uv.lock": "",
		"m/app.py":                "from fastapi import FastAPI\nimport uvicorn\napp = FastAPI()\n\ndef main():\n    uvicorn.run(\n        \"app:app\",\n        port=settings.API_PORT,\n    )\n",
		"m/settings.py":           "class S:\n    API_PORT: int = 9000\n",
		"frontend/package.json":   `{"scripts":{"dev":"nuxt dev"},"dependencies":{"nuxt":"3"}}`,
		"frontend/nuxt.config.ts": "export default { apiUrl: process.env.API_URL || \"http://localhost:9000\" }\n"},
		[]string{"run uv run uvicorn m.app:app --reload --port 9000", "port 9000 from m/settings.py:2 API_PORT"}, []string{"s3", "needs"}},
	{"MinIO is still found by its setting's name", map[string]string{
		"package.json": `{"name":"up","scripts":{"start":"node a.js"}}`, ".env": "S3_ENDPOINT=http://localhost:9000\n"},
		[]string{"needs s3"}, nil},
	{"vite.config's port, through .env", map[string]string{
		"package.json": `{"name":"mono","scripts":{"start":"pnpm --dir app start"},"devDependencies":{"vite":"7"}}`, "pnpm-lock.yaml": "", "pnpm-workspace.yaml": "packages: [app, docs]\n",
		".env.development": "VITE_APP_PORT=3001\n", "app/package.json": `{"name":"app","scripts":{"start":"vite"},"devDependencies":{"vite":"7"}}`,
		"app/vite.config.mts": "export default defineConfig(() => {\n  return {\n    server: {\n      port: Number(envVars.VITE_APP_PORT || 3000),\n    },\n    preview: { port: 4000 },\n  };\n});\n",
		"docs/package.json":   `{"name":"docs","scripts":{"start":"docusaurus start --port 3003"}}`},
		[]string{"port 3001 from .env.development VITE_APP_PORT, read in app/vite.config.mts:4", "Programs pnpm run start doesn't start, left out: docs"}, []string{"5173", "4000"}},
	{"a root script starts only the parts it names", map[string]string{
		"package.json": `{"name":"t","scripts":{"dev":"concurrently \"npm run api\" \"npm run web\"","api":"node server.js","web":"vite"},"devDependencies":{"vite":"7"}}`,
		"server.js":    "app.listen(3001)\n", "worker/package.json": `{"scripts":{"start":"node w.js"}}`},
		[]string{"folder worker"}, []string{"starts the parts"}},
	{"next dev --turbo isn't Turborepo", map[string]string{
		"package.json":         `{"name":"n","scripts":{"dev":"next dev --turbo"},"dependencies":{"next":"16"}}`,
		"playwright.config.ts": "const PORT = process.env.PORT || 3008;\n", "tool/package.json": `{"scripts":{"start":"node t.js"}}`},
		[]string{"port 3000 from Next.js's default", "folder tool"}, []string{"3008", "starts the parts"}},
	{"example folders are left out", map[string]string{
		"package.json": `{"name":"lib","scripts":{"start":"node a.js"}}`, "examples/one/package.json": `{"scripts":{"dev":"next dev"},"dependencies":{"next":"16"}}`,
		"extra/push-examples/js/package.json": `{"scripts":{"start":"node i.js"}}`},
		[]string{"Examples, left out: examples/one, extra/push-examples/js"}, []string{"folder examples"}},
	{"only examples: they are what there is to run", map[string]string{"examples/one/package.json": `{"scripts":{"dev":"next dev"},"dependencies":{"next":"16"}}`},
		[]string{"folder examples/one"}, nil},
	{"one Django migrate, however the README writes it", map[string]string{
		"manage.py": "", "requirements.txt": "django\n", "README.md": "```\n./manage.py migrate\npython3 manage.py migrate\n```\n"},
		[]string{"setup python manage.py migrate"}, []string{"./manage.py", "python3"}},
	{"a README line that goes on to start the app isn't setup", map[string]string{
		"package.json": `{"name":"r","scripts":{"start":"node a.js"}}`, "README.md": "```\nnpx prisma db seed\nnpm ci && npx prisma migrate deploy && node dist/main.js\n```\n"},
		[]string{"setup npx prisma db seed"}, []string{"dist/main.js"}},
	{"code generators and internal helpers aren't parts", map[string]string{
		"go.mod": "module x.com/g\n\ngo 1.24\n", "gen.go": "package main\n\n//go:generate go run ./tables -o t.go\n",
		"cmd/g/main.go": "package main\n\nfunc main() {}\n", "tables/main.go": "package main\n\nfunc main() {}\n", "internal/doc/main.go": "package main\n\nfunc main() {}\n"},
		[]string{"run go run ./cmd/g"}, []string{"tables", "internal/doc", "go run . "}},
	{"compose knows the services' ports and order, and ./mvnw is at the root", map[string]string{
		"pom.xml": "<project><modules><module>shop-config</module><module>shop-api</module></modules></project>", "mvnw": "",
		"shop-config/pom.xml": "<project><artifactId>spring-boot</artifactId></project>", "shop-api/pom.xml": "<project><artifactId>spring-boot</artifactId></project>",
		"docker-compose.yml": "services:\n  config:\n    image: shop/config\n    ports:\n    - 8888:8888\n  api:\n    image: shop/api\n    depends_on:\n    - config\n    ports:\n     - 9999:8081\n"},
		[]string{"run ../mvnw spring-boot:run", "port 8888 from docker-compose.yml:5, its container's port", "port 8081 from docker-compose.yml:11", "after shop-config from docker-compose.yml depends_on"}, nil},
	{"clap's default port", map[string]string{
		"Cargo.toml": "[package]\nname='m'\n", "src/main.rs": "fn main() {}\n",
		"src/args.rs": "struct A {\n    #[arg(default_value = \"9\")]\n    pub depth: u16,\n\n    #[arg(\n        long = \"port\",\n        default_value = \"8080\"\n    )]\n    pub port: u16,\n}\n"},
		[]string{"port 8080 from src/args.rs:7"}, nil},
	{"Rust: Rocket's port, and the feature build.rs asks for", map[string]string{
		"Cargo.toml": "[package]\nname='v'\n[dependencies]\nrocket = \"0.5\"\n", "src/main.rs": "fn main() {}\n",
		"build.rs": "compile_error!(\"To build with previous defaults do: cargo build --features sqlite\");\n"},
		[]string{"run cargo run --features sqlite", "build cargo build --features sqlite", "port 8000 from Rocket's default"}, nil},
	{"Gradle libraries aren't programs", map[string]string{
		"gradlew": "", "api/build.gradle": "plugins {\n    id 'java-library'\n}\ndependencies { api 'org.springframework.boot:spring-boot-starter' }\n",
		"platform/application/build.gradle":               "plugins {\n    id 'java-platform'\n    alias(libs.plugins.spring.boot) apply false\n}\n",
		"application/build.gradle":                        "plugins {\n    id 'java'\n    alias(libs.plugins.spring.boot)\n}\ndependencies { implementation 'org.springframework.boot:spring-boot' }\n",
		"application/src/main/resources/application.yaml": "server:\n  port: 8090\n"},
		[]string{"run ../gradlew bootRun", "port 8090 from application.yaml"}, []string{"folder api", "folder platform/application"}},
	{"Gradle's application plugin", map[string]string{"build.gradle": "plugins {\n    id 'application'\n}\n"}, []string{"run gradle run"}, nil},
	{"the port in the config file's own section, not the database's", map[string]string{
		"go.mod": "module x.com/l\n\ngo 1.24\n\nrequire github.com/lib/pq v1.12.3\n", "cmd/main.go": "package main\n\nimport _ \"github.com/lib/pq\"\n\nfunc main() {}\n",
		"dev/config.toml": "[db]\nport = 5432\n", "config.toml.sample": "[app]\naddress = \"localhost:9000\"\n\n[db]\nport = 5432\n"},
		[]string{"port 9000 from config.toml.sample:2", "needs postgres"}, nil},
	{"an address kept as a default in a Go config package", map[string]string{
		"go.mod": "module x.com/m\n\ngo 1.24\n", "main.go": "package main\n\nfunc main() {}\n", "internal/config/options.go": "package config\n\nvar listen = []string{\"127.0.0.1:8080\"}\n"},
		[]string{"port 8080 from internal/config/options.go:3"}, nil},
	{"a workspace's Prisma package: its database, and not a part", map[string]string{
		"package.json": `{"name":"w","workspaces":["apps/*","packages/*"]}`, "yarn.lock": "",
		"apps/web/package.json":         `{"name":"@w/web","scripts":{"dev":"next dev"},"dependencies":{"next":"16","@w/db":"*"}}`,
		"apps/phone/package.json":       `{"name":"@w/phone","scripts":{"start":"expo start"},"dependencies":{"expo":"54","@w/db":"*"}}`,
		"packages/db/package.json":      `{"name":"@w/db","scripts":{"dev":"prisma migrate dev"}}`,
		"packages/db/schema.prisma":     "datasource db {\n  provider = \"postgresql\"\n}\n",
		"packages/button/package.json":  `{"name":"@w/button","scripts":{"dev":"vite build --watch"}}`,
		"packages/builder/package.json": `{"name":"@w/builder","scripts":{"dev":"tsc --watch","start":"node dist/a.js"}}`},
		[]string{"needs postgres from packages/db/schema.prisma\n\nbuilder", "run yarn run start", "Libraries, nothing to run: ., packages/button, packages/db"}, []string{"folder packages/db", "folder packages/button"}},
	{"manage.py in a folder, requirements.txt above it", map[string]string{
		"requirements.txt": "django\ndjango-rq\npsycopg\n", "site/manage.py": ""},
		[]string{"install pip install -r ../requirements.txt", "needs postgres, redis"}, nil},
	{"the services a program has engines for aren't needs, and its settings have the port", map[string]string{
		"requirements.txt": "flask\n", "searx/webapp.py": "from flask import Flask\napp = Flask(__name__)\nif __name__ == '__main__':\n    app.run()\n",
		"searx/settings.yml": "general:\n  debug: false\nserver:\n  port: 8888\nredis:\n  port: 6379\n", "searx/engines/elasticsearch.py": "base_url = 'http://localhost:9200'\n"},
		[]string{"port 8888 from searx/settings.yml:4"}, []string{"needs"}},
	{"a setup script that moves the clone to a release isn't a step", map[string]string{
		"package.json": `{"name":"k","scripts":{"dev":"node a.js","setup":"npm run get","get":"git checkout 2.5.12 && npm ci --omit dev"}}`},
		[]string{"run npm run dev"}, []string{"setup"}},
	{"a Go program whose server is a subcommand", map[string]string{
		"go.mod": "module x.com/g\n\ngo 1.24\n\nrequire github.com/urfave/cli/v3 v3.0.0\n", "cmd/g/main.go": "package main\n\nimport \"github.com/urfave/cli/v3\"\n\nvar webCommand = cli.Command{\n\tName:        \"web\",\n\tUsage: \"Start the web server\",\n}\n\nfunc main() {}\n"},
		[]string{"run go run ./cmd/g web from package main in cmd/g, and its web command"}, nil},
	{"a cobra program that serves", map[string]string{
		"go.mod": "module x.com/g\n\ngo 1.24\n\nrequire github.com/spf13/cobra v1.8.0\n", "main.go": "package main\n\nfunc main() {}\n", "cmd/serve.go": "package cmd\n\nimport \"github.com/spf13/cobra\"\n\nvar serveCmd = &cobra.Command{\n\tUse:   \"serve [flags]\",\n}\n"},
		[]string{"run go run . serve "}, nil},
	{"a cobra program without a server", map[string]string{
		"go.mod": "module x.com/g\n\ngo 1.24\n\nrequire github.com/spf13/cobra v1.8.0\n", "main.go": "package main\n\nfunc main() {}\n", "cmd/a.go": "package cmd\n\nvar x = &cobra.Command{\n\tUse: \"list\",\n}\n"},
		[]string{"run go run . from"}, nil},
	{"README steps: written two ways, for tests, or for making migrations", map[string]string{
		"package.json": `{"name":"o","scripts":{"dev":"node a.js","db:migrate":"sequelize db:migrate","db:create-migration":"sequelize migration:create"}}`, "yarn.lock": "",
		"README.md": "```\nyarn db:create-migration --name my-migration\nyarn db:migrate\nyarn db:migrate --env test\n```\n"},
		[]string{"setup yarn run db:migrate"}, []string{"yarn db:"}},
	{"an address that only shows the form isn't a server", map[string]string{
		"package.json": `{"name":"i","scripts":{"start":"node a.js"},"dependencies":{"pg":"8"}}`, "a.js": "const help = 'postgresql://user:password@host:5432/app';\nconst max = port || 65535;\n"},
		[]string{"needs postgres"}, []string{"remote", "65535"}},
	{"a database's port in a script isn't the program's", map[string]string{
		"package.json": `{"name":"d","scripts":{"dev":"node a.js"}}`, "scripts/check.ts": "const port = url.port || \"5432\";\n"},
		nil, []string{"port 5432"}},
}

// A dev server's proxy on port 9000 is the project's own API, not MinIO (libredesk), and the
// addresses a test helper uses aren't the app's.
func TestAddressesThatAreNotNeeds(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"web/package.json": `{"scripts":{"dev":"vite"}}`, "web/vite.config.js": "export default { server: { proxy: { '/api': { target: 'http://127.0.0.1:9000' } } } }\nconst ws = process.env.WS || 'ws://127.0.0.1:9000'\n",
		"api/go.mod": "module a\n", "api/internal/testutil/db.go": "const dsn = \"postgres://a:b@localhost:5433/x\"\n"})
	if ns := FindNeeds(root, "web", nil, []int{5173}); len(ns) > 0 {
		t.Errorf("web: %+v", ns)
	}
	if ns := FindNeeds(root, "api", nil, nil); len(ns) > 0 {
		t.Errorf("api: %+v", ns)
	}
}

func TestMavenModules(t *testing.T) {
	root := testkit.Setup(t, map[string]string{
		"pom.xml":                   "<project><groupId>cn.li</groupId><artifactId>all</artifactId><modules><module>core</module><module>api</module></modules><properties><x>spring-boot</x></properties></project>",
		"mvnw":                      "",
		"core/pom.xml":              "<project><parent><groupId>cn.li</groupId><artifactId>all</artifactId></parent><artifactId>core</artifactId><dependencies><dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter</artifactId></dependency></dependencies></project>",
		"core/src/main/java/A.java": "class A {}\n",
		"api/pom.xml":               "<project><parent><groupId>cn.li</groupId><artifactId>all</artifactId></parent><artifactId>api</artifactId><dependencies><dependency><groupId>cn.li</groupId><artifactId>core</artifactId></dependency></dependencies><build><plugins><plugin><artifactId>spring-boot-maven-plugin</artifactId></plugin></plugins></build></project>",
		"api/src/main/java/B.java":  "@SpringBootApplication\nclass B { public static void main(String[] a) {} }\n",
	})
	got := ScanProject(root).Explain()
	for _, w := range []string{"../mvnw -f ../pom.xml -pl :api -am install -DskipTests", "../mvnw spring-boot:run", "Libraries, nothing to run: core"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q:\n%s", w, got)
		}
	}
}

func TestRealPlans(t *testing.T) {
	for _, c := range realPlans {
		t.Run(c.name, func(t *testing.T) {
			raw := ScanProject(testkit.Setup(t, c.files)).Explain()
			var lines []string
			for _, l := range strings.Split(raw, "\n") {
				lines = append(lines, strings.Join(strings.Fields(l), " "))
			}
			got := strings.Join(lines, "\n") + "\n"
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q:\n%s", w, raw)
				}
			}
			for _, n := range c.not {
				if strings.Contains(got, n) {
					t.Errorf("shouldn't have %q:\n%s", n, raw)
				}
			}
		})
	}
}

// RUN.md keeps the optional services, and reads them back.
func TestOptionalInRunMD(t *testing.T) {
	pl, errs := ParseRunMD("# x\n## api\n- run: node a.js\n- needs: postgres\n- optional: redis, kafka\n")
	if len(errs) > 0 || strings.Join(pl.Parts[0].Optional, " ") != "redis kafka" || !strings.Contains(pl.RunMD(), "- optional: redis, kafka\n") {
		t.Errorf("%v\n%s", errs, pl.RunMD())
	}
}

// The default in getEnv("PORT", "18080") is the port, all five digits, unless the program loads
// a .env that sets PORT.
func TestScanGoPortDefault(t *testing.T) {
	src := "package main\n\nimport \"net/http\"\n\nfunc main() { http.ListenAndServe(\":\"+getEnv(\"PORT\", \"18080\"), nil) }\n"
	for _, c := range []struct {
		name, mod string
		port      int
	}{
		{"nothing loads .env", "", 18080},
		{"godotenv loads it", "\nrequire github.com/joho/godotenv v1.5.1\n", 9100},
	} {
		pl := ScanProject(testkit.Setup(t, map[string]string{"go.mod": "module app\n\ngo 1.22\n" + c.mod, "main.go": src, ".env": "PORT=9100\n"}))
		if len(pl.Parts) != 1 || pl.Parts[0].Port != c.port {
			t.Errorf("%s: want port %d:\n%s", c.name, c.port, pl.RunMD())
		}
	}
}
