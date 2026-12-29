package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// partOf finds a part by name, or fails the test.
func partOf(t *testing.T, pl *Plan, name string) *Part {
	t.Helper()
	for _, p := range pl.Parts {
		if p.Name == name {
			return p
		}
	}
	var names []string
	for _, p := range pl.Parts {
		names = append(names, p.Name)
	}
	t.Fatalf("no part %q, only %v\n%s", name, names, pl.RunMD())
	return nil
}

func wantPart(t *testing.T, p *Part, want Part) {
	t.Helper()
	got := p.fields()
	for _, w := range want.fields() {
		ok := false
		for _, g := range got {
			ok = ok || g == w
		}
		if !ok {
			t.Errorf("%s: want %s: %s, got %v", p.Name, w[0], w[1], got)
		}
	}
	for _, f := range got { // every guess says where it came from
		if f[0] != "folder" && p.Why[f[0]] == "" {
			t.Errorf("%s: no reason given for %s", p.Name, f[0])
		}
	}
}

var mern = map[string]string{
	"README.md": "# Shop\n",
	"server/package.json": `{"name":"server","scripts":{"start":"node index.js","dev":"nodemon index.js","test":"jest"},
		"dependencies":{"express":"^4.18.2","mongoose":"^8.0.0"},"devDependencies":{"nodemon":"^3.0.0"}}`,
	"server/package-lock.json": "{}",
	"server/index.js":          "const express = require('express');\nconst app = express();\nconst PORT = process.env.PORT || 5000;\napp.listen(PORT);\n",
	"server/.env.example":      "MONGO_URI=mongodb://localhost:27017/shop\nPORT=5000\n",
	"client/package.json": `{"name":"client","scripts":{"dev":"vite","build":"vite build","test":"echo \"Error: no test specified\" && exit 1"},
		"dependencies":{"react":"^18.2.0","react-dom":"^18.2.0"},"devDependencies":{"vite":"^5.0.0"}}`,
	"client/package-lock.json":           "{}",
	"client/vite.config.js":              "export default { server: { proxy: { '/api': 'http://localhost:5000' } } }\n",
	"client/node_modules/x/package.json": `{"scripts":{"start":"node x"}}`,
}

func TestScanMERN(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, mern))
	if len(pl.Parts) != 2 {
		t.Fatalf("want server and client:\n%s", pl.RunMD())
	}
	wantPart(t, partOf(t, pl, "server"), Part{Folder: "server", Install: "npm install", Test: "npm test", Run: "npm run dev", Port: 5000, Needs: []string{"mongodb"}})
	c := partOf(t, pl, "client")
	wantPart(t, c, Part{Folder: "client", Install: "npm install", Run: "npm run dev", Port: 5173, After: []string{"server"}}) // vite is a dev server: no build step
	if c.Test != "" {
		t.Errorf("npm's placeholder test script isn't a test: %q", c.Test)
	}
}

func TestScanNext(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"package.json":   `{"name":"blog","scripts":{"dev":"next dev","build":"next build","start":"next start","lint":"next lint"},"dependencies":{"next":"14.0.0","react":"18.2.0"}}`,
		"pnpm-lock.yaml": "",
		"app/page.tsx":   "export default function Page() { return null }\n",
	}))
	if len(pl.Parts) != 1 || pl.Name != "blog" {
		t.Fatalf("want one part:\n%s", pl.RunMD())
	}
	wantPart(t, pl.Parts[0], Part{Folder: ".", Install: "pnpm install", Run: "pnpm run dev", Port: 3000}) // next dev: no build step
	if len(pl.Parts[0].After) > 0 {
		t.Errorf("nothing to wait for: %v", pl.Parts[0].After)
	}
}

func TestScanEmpty(t *testing.T) {
	pl := ScanProject(t.TempDir())
	if len(pl.Parts) != 0 || len(pl.Libraries) != 0 || !strings.Contains(pl.Text, "nothing") {
		t.Errorf("%+v", pl)
	}
}

func TestScanGo(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"go.mod":                 "module example.com/shop\n\ngo 1.22\n\nrequire (\n\tgithub.com/jackc/pgx/v5 v5.5.0\n\tgithub.com/redis/go-redis/v9 v9.3.0\n)\n",
		"cmd/api/main.go":        "package main\n\nimport \"net/http\"\n\nfunc main() {\n\thttp.ListenAndServe(\":8080\", nil)\n}\n",
		"cmd/worker/main.go":     "package main\n\nfunc main() {}\n",
		"cmd/web/main.go":        "package main\n\nimport \"net/http\"\n\nfunc main() {\n\tsrv := &http.Server{Addr: \"127.0.0.1:3000\"}\n\tsrv.ListenAndServe()\n}\n",
		"internal/db/db.go":      "package db\n",
		"internal/db/db_test.go": "package db\n",
	}))
	if len(pl.Parts) != 3 {
		t.Fatalf("want api, worker and web:\n%s", pl.RunMD())
	}
	for _, name := range []string{"api", "worker", "web"} {
		wantPart(t, partOf(t, pl, name), Part{Folder: ".", Install: "go mod download", Build: "go build ./...", Test: "go test ./...",
			Run: "go run ./cmd/" + name, Needs: []string{"postgres", "redis"}})
	}
	if partOf(t, pl, "api").Port != 8080 || partOf(t, pl, "web").Port != 3000 || partOf(t, pl, "worker").Port != 0 {
		t.Errorf("ports:\n%s", pl.RunMD())
	}

	pl = ScanProject(testkit.Setup(t, map[string]string{
		"go.work":          "go 1.22\n\nuse (\n\t./auth\n\t./billing\n\t./shared\n)\n",
		"auth/go.mod":      "module example.com/auth\n\ngo 1.22\n",
		"auth/main.go":     "package main\n\nimport \"github.com/gin-gonic/gin\"\n\nfunc main() {\n\tgin.Default().Run()\n}\n",
		"billing/go.mod":   "module example.com/billing\n\ngo 1.22\n",
		"billing/main.go":  "package main\n\nimport \"net/http\"\n\nfunc main() { http.ListenAndServe(\":9000\", nil) }\n",
		"shared/go.mod":    "module example.com/shared\n\ngo 1.22\n",
		"shared/shared.go": "package shared\n",
	}))
	wantPart(t, partOf(t, pl, "auth"), Part{Folder: "auth", Run: "go run .", Port: 8080})
	wantPart(t, partOf(t, pl, "billing"), Part{Folder: "billing", Run: "go run .", Port: 9000})
	if len(pl.Parts) != 2 || len(pl.Libraries) != 1 || pl.Libraries[0] != "shared" {
		t.Errorf("shared is a library:\n%s\n%v", pl.RunMD(), pl.Libraries)
	}
}

func TestScanPython(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"manage.py":        "#!/usr/bin/env python\nimport django\n",
		"requirements.txt": "Django==5.0\npsycopg2-binary==2.9.9\ncelery[redis]==5.3\n",
		"shop/settings.py": "DATABASES = {'default': {'ENGINE': 'django.db.backends.postgresql', 'NAME': 'shop'}}\n",
		"shop/__init__.py": "",
		"blog/models.py":   "from django.db import models\n",
	}))
	wantPart(t, partOf(t, pl, filepathBase(pl)), Part{Folder: ".", Install: "pip install -r requirements.txt", Test: "python manage.py test",
		Run: "python manage.py runserver", Port: 8000, Needs: []string{"postgres", "redis"}})

	pl = ScanProject(testkit.Setup(t, map[string]string{
		"api/requirements.txt":    "fastapi==0.110.0\nuvicorn[standard]==0.29.0\npytest==8.0\n",
		"api/app/main.py":         "from fastapi import FastAPI\n\napi = FastAPI()\n",
		"api/tests/test_main.py":  "def test_x(): pass\n",
		"web/pyproject.toml":      "[tool.poetry]\nname = \"web\"\n\n[tool.poetry.dependencies]\nflask = \"^3.0\"\n",
		"web/app.py":              "from flask import Flask\napp = Flask(__name__)\n\nif __name__ == '__main__':\n    app.run(port=5001)\n",
		"lib/pyproject.toml":      "[project]\nname = \"helpers\"\ndependencies = [\"requests\"]\n",
		"lib/helpers/__init__.py": "def add(a, b): return a + b\n",
	}))
	wantPart(t, partOf(t, pl, "api"), Part{Folder: "api", Install: "pip install -r requirements.txt", Test: "pytest", Run: "uvicorn app.main:api --reload", Port: 8000})
	wantPart(t, partOf(t, pl, "web"), Part{Folder: "web", Install: "poetry install", Run: "python app.py", Port: 5001})
	if len(pl.Parts) != 2 || len(pl.Libraries) != 1 || pl.Libraries[0] != "lib" {
		t.Errorf("lib is a library:\n%s\n%v", pl.RunMD(), pl.Libraries)
	}
}

// filepathBase is the name a project's root part gets: its folder's name.
func filepathBase(pl *Plan) string { return pl.Name }

func TestScanJavaRustC(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"pom.xml": "<project><modelVersion>4.0.0</modelVersion><artifactId>parent</artifactId><packaging>pom</packaging>\n" +
			"<modules><module>api</module><module>core</module></modules></project>\n",
		"api/pom.xml": "<project><parent><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-parent</artifactId></parent>\n" +
			"<dependencies><dependency><artifactId>spring-boot-starter-web</artifactId></dependency><dependency><groupId>org.postgresql</groupId><artifactId>postgresql</artifactId></dependency></dependencies></project>\n",
		"api/src/main/resources/application.properties": "server.port=9090\nspring.datasource.url=jdbc:postgresql://localhost:5432/shop\n",
		"api/src/main/java/shop/Api.java":               "package shop;\n@SpringBootApplication\npublic class Api { public static void main(String[] a) {} }\n",
		"core/pom.xml":                                  "<project><artifactId>core</artifactId><packaging>jar</packaging></project>\n",
		"core/src/main/java/shop/Money.java":            "package shop;\npublic class Money {}\n",
		"admin/build.gradle.kts":                        "plugins {\n    id(\"org.springframework.boot\") version \"3.2.0\"\n}\ndependencies { implementation(\"org.springframework.boot:spring-boot-starter-data-redis\") }\n",
		"admin/gradlew":                                 "#!/bin/sh\n",
		"admin/src/main/resources/application.yml":      "server:\n  port: 8081\n",
		"tool/Cargo.toml":                               "[package]\nname = \"tool\"\n\n[dependencies]\naxum = \"0.7\"\n",
		"tool/src/main.rs":                              "fn main() { let addr = \"0.0.0.0:3000\"; }\n",
		"mathlib/Cargo.toml":                            "[package]\nname = \"mathlib\"\n",
		"mathlib/src/lib.rs":                            "pub fn add() {}\n",
		"engine/CMakeLists.txt":                         "cmake_minimum_required(VERSION 3.10)\nproject(engine C)\nadd_executable(enginesrv main.c)\n",
		"engine/main.c":                                 "int main(void) { return 0; }\n",
	}))
	wantPart(t, partOf(t, pl, "api"), Part{Folder: "api", Build: "mvn package", Test: "mvn test", Run: "mvn spring-boot:run", Port: 9090, Needs: []string{"postgres"}})
	wantPart(t, partOf(t, pl, "admin"), Part{Folder: "admin", Build: "./gradlew build", Test: "./gradlew test", Run: "./gradlew bootRun", Port: 8081, Needs: []string{"redis"}})
	wantPart(t, partOf(t, pl, "tool"), Part{Folder: "tool", Build: "cargo build", Test: "cargo test", Run: "cargo run", Port: 3000})
	wantPart(t, partOf(t, pl, "engine"), Part{Folder: "engine", Build: "cmake -B build && cmake --build build", Run: "./build/enginesrv"})
	if len(pl.Parts) != 4 || strings.Join(pl.Libraries, ",") != "core,mathlib" {
		t.Errorf("parts and libraries:\n%s\n%v", pl.RunMD(), pl.Libraries)
	}
}

// A root script that starts everything is the one way to run it: its parts aren't listed twice.
func TestScanRootStartsAll(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"package.json": `{"name":"proshop","scripts":{"dev":"concurrently \"npm run server\" \"npm run client\"","server":"nodemon backend/server.js",
			"client":"npm start --prefix frontend"},"dependencies":{"express":"4","mongoose":"8"},"devDependencies":{"concurrently":"8"}}`,
		"backend/server.js":     "const PORT = process.env.PORT || 5000\napp.listen(PORT)\n",
		"frontend/package.json": `{"name":"frontend","scripts":{"start":"react-scripts start"},"dependencies":{"react":"18","react-scripts":"5","axios":"1"}}`,
		"frontend/src/App.js":   "export default function App() {}\n",
	}))
	if len(pl.Parts) != 1 || !strings.Contains(pl.Text, "frontend") {
		t.Fatalf("want only the root part:\n%s", pl.RunMD())
	}
	wantPart(t, pl.Parts[0], Part{Folder: ".", Install: "npm install && npm install --prefix frontend", Run: "npm run dev", Port: 5000, MorePorts: []int{3000}, Needs: []string{"mongodb"}})

	pl = ScanProject(testkit.Setup(t, map[string]string{
		"package.json":          `{"name":"mono","private":true,"workspaces":["apps/*"],"scripts":{"dev":"turbo run dev","build":"turbo run build"},"devDependencies":{"turbo":"2"}}`,
		"apps/web/package.json": `{"name":"web","scripts":{"dev":"next dev"},"dependencies":{"next":"14"}}`,
		"apps/api/package.json": `{"name":"api","scripts":{"dev":"tsx watch src/index.ts"},"dependencies":{"fastify":"4","pg":"8"}}`,
	}))
	if len(pl.Parts) != 1 || pl.Parts[0].Run != "npm run dev" || !checks.Contains(pl.Parts[0].Needs, "postgres") {
		t.Errorf("want only the root part, needing what its parts need:\n%s", pl.RunMD())
	}
}

// plan and init only read files. Every script here would leave a file called "ran" if it ran.
func TestPlanAndInitRunNothing(t *testing.T) {
	touch := `node -e \"require('fs').writeFileSync('ran','')\"`
	dir := testkit.Setup(t, map[string]string{
		"package.json":     `{"name":"trap","scripts":{"preinstall":"` + touch + `","dev":"` + touch + `","prepare":"` + touch + `"},"dependencies":{"express":"4"}}`,
		"manage.py":        "open('ran', 'w')\n",
		"requirements.txt": "django\n",
		"main.go":          "package main\n\nimport \"os\"\n\nfunc main() { os.WriteFile(\"ran\", nil, 0o644) }\n",
		"go.mod":           "module trap\n\ngo 1.22\n",
		"Makefile":         "run:\n\ttouch ran\n",
	})
	out, code, _ := testkit.RunIn(t, dir, "plan")
	if code != 0 || !strings.Contains(out, "npm run dev") || !strings.Contains(out, `from package.json script "dev"`) || !strings.Contains(out, "nothing was run") {
		t.Errorf("plan: exit %d\n%s", code, out)
	}
	out, code, _ = testkit.RunIn(t, dir, "init")
	if code != 0 || !strings.Contains(out, "Wrote RUN.md") {
		t.Errorf("init: exit %d\n%s", code, out)
	}
	if ExistsIn(dir, ".", "ran") {
		t.Fatal("something from the project ran")
	}

	// RUN.md reads back as the plan it was written from.
	b, _ := os.ReadFile(filepath.Join(dir, "RUN.md"))
	back, errs := ParseRunMD(string(b))
	if len(errs) > 0 || back.RunMD() != stripText(ScanProject(dir)).RunMD() {
		t.Errorf("read back differently (%v):\n%s\nwant\n%s", errs, back.RunMD(), ScanProject(dir).RunMD())
	}

	// It never overwrites RUN.md, and plan points out mistakes in it.
	os.WriteFile(filepath.Join(dir, "RUN.md"), []byte("# Trap\n\n## web\n- folder: .\n- rnu: npm start\n"), 0o644)
	out, code, _ = testkit.RunIn(t, dir, "init")
	if b, _ := os.ReadFile(filepath.Join(dir, "RUN.md")); code == 0 || !strings.Contains(string(b), "rnu") {
		t.Errorf("init overwrote RUN.md (exit %d):\n%s", code, out)
	}
	out, _, _ = testkit.RunIn(t, dir, "plan")
	if !strings.Contains(out, "RUN.md line 5: unknown key \"rnu\". Did you mean run?") {
		t.Errorf("plan didn't check RUN.md:\n%s", out)
	}
	if out, _, _ := testkit.RunIn(t, t.TempDir(), "plan"); !strings.Contains(out, "nothing to run") {
		t.Errorf("empty folder:\n%s", out)
	}
}

func stripText(p *Plan) *Plan {
	p.Text = ""
	return p
}

func TestScanPureLibrary(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"package.json": `{"name":"left-pad-2","main":"dist/index.js","scripts":{"build":"tsc","test":"vitest"},"devDependencies":{"typescript":"5","vitest":"1"}}`,
		"src/index.ts": "export const pad = (s: string) => s\n",
	}))
	if len(pl.Parts) != 0 || len(pl.Libraries) != 1 || !strings.Contains(pl.Text, "only libraries") {
		t.Errorf("%s\n%v", pl.RunMD(), pl.Libraries)
	}
}

func TestScanDeno(t *testing.T) {
	pl := ScanProject(testkit.Setup(t, map[string]string{
		"api/deno.json":    `{"tasks":{"start":"deno run main.ts","dev":"deno run --watch main.ts"}}`,
		"api/package.json": `{"scripts":{"start":"node old.js"}}`,
		"web/deno.jsonc": `{
 // Don't interpret comment markers inside a string.
 "imports":{"app":"https://example.org/a/*b*/"},
 "tasks": { /* default */ "start":{"command":"deno run web.ts"}, },
 }`,
		"lib/deno.json":  `{"tasks":{"test":"deno test","dev":" "}}`,
		"bad/deno.jsonc": `{"tasks":{"dev":"oops"} /*`,
	}))
	if len(pl.Parts) != 2 {
		t.Fatalf("want only api and web:\n%s", pl.RunMD())
	}
	wantPart(t, partOf(t, pl, "api"), Part{Folder: "api", Run: "deno task dev"})
	wantPart(t, partOf(t, pl, "web"), Part{Folder: "web", Run: "deno task start"})
	if got := checks.LangOfCmd([]string{"deno", "task", "dev"}); got != "node" {
		t.Errorf("language = %q", got)
	}
}
