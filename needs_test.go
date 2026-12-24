package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// A made-up project laid out like a real one: a Next.js client, a tsx server, MongoDB on a port
// that isn't the usual one, MinIO, and a compose file one folder up from the server.
func gumbo(t *testing.T, extra map[string]string) string {
	files := map[string]string{
		"docker-compose.yml": "services:\n" +
			"  minio:\n    image: minio/minio:latest\n    ports:\n      - \"9000:9000\" # S3 API\n      - \"9001:9001\"\n" +
			"  createbucket:\n    image: minio/mc:latest\n    depends_on:\n      - minio\n" +
			"  mongo:\n    image: mongo:7\n    ports:\n      # MONGO_PORT=27018 docker compose up -d\n      - \"${MONGO_PORT:-27017}:27017\"\n" +
			"volumes:\n  mongo-data:\n",
		"server/package.json": `{"name":"server","scripts":{"dev":"tsx watch server.ts"},"dependencies":{"mongoose":"7","@aws-sdk/client-s3":"3","express":"4"}}`,
		"server/.env": "PORT=3000\nMONGODB_URI=mongodb://admin:hunter2@127.0.0.1:27018/gumbo?authSource=admin\n" +
			"S3_ENDPOINT=http://127.0.0.1:9000\nJWT_SECRET=s3cr3t-value\n",
		"server/server.ts":    "import 'dotenv/config'\nmongoose.connect(process.env.MONGODB_URI!)\napp.listen(process.env.PORT || 3000)\n",
		"client/package.json": `{"name":"client","scripts":{"dev":"next dev -p 5000"},"dependencies":{"next":"14"}}`,
		"client/.env":         "NEXT_PUBLIC_API_BASE_URL=http://localhost:3000\n",
	}
	for k, v := range extra {
		files[k] = v
	}
	return testkit.Setup(t, files)
}

func needOf(t *testing.T, ns []need, service string) need {
	t.Helper()
	for _, n := range ns {
		if n.Service == service {
			return n
		}
	}
	t.Fatalf("no %s in %+v", service, ns)
	return need{}
}

func TestNeedsFromEnvSourceAndPackages(t *testing.T) {
	root := gumbo(t, map[string]string{
		"worker/package.json": `{"name":"worker","scripts":{"start":"node w.js"},"dependencies":{"pg":"8","ioredis":"5"}}`,
		"worker/w.js": "const pg = process.env.PG_URL || 'postgres://localhost:5433/jobs'\n" +
			"const mail = { host: 'localhost', port: 1025 }\nconst search = 'http://127.0.0.1:7700'\n",
		"worker/.env": "REDIS_URL=rediss://default:pw@cache.example.com:6380\nCACHE_HOST=127.0.0.1\nCACHE_PORT=11211\n",
	})
	server := findNeeds(root, "server", []string{"mongodb"}, []int{3000, 5000})
	m := needOf(t, server, "mongodb")
	if m.Port != 27018 || m.Remote || m.From != "server/.env:2 MONGODB_URI" {
		t.Errorf("mongodb from .env, on its own port: %+v", m)
	}
	s3 := needOf(t, server, "s3")
	if s3.Port != 9000 || !strings.Contains(s3.From, "S3_ENDPOINT") {
		t.Errorf("an S3 endpoint on 9000: %+v", s3)
	}
	for _, n := range server {
		if n.Port == 3000 || n.Port == 5000 {
			t.Errorf("an address of one of the project's own parts isn't a service: %+v", n)
		}
	}

	worker := findNeeds(root, "worker", []string{"postgres", "redis"}, []int{3000, 5000})
	if pg := needOf(t, worker, "postgres"); pg.Port != 5433 || pg.From != "worker/w.js:1" {
		t.Errorf("postgres from a default address in the source: %+v", pg)
	}
	if r := needOf(t, worker, "redis"); !r.Remote || r.Host != "cache.example.com" || r.Port != 6380 {
		t.Errorf("redis is remote: %+v", r)
	}
	if mc := needOf(t, worker, "memcached"); mc.Port != 11211 || !strings.Contains(mc.From, "CACHE_HOST") {
		t.Errorf("memcached from a HOST and PORT pair: %+v", mc)
	}
	needOf(t, worker, "meilisearch")
	needOf(t, worker, "mail")
	for _, n := range append(server, worker...) {
		if strings.Contains(n.From+n.Host, "hunter2") || strings.Contains(n.From+n.Host, "admin") || strings.Contains(n.From+n.Host, "pw") {
			t.Errorf("no login details: %+v", n)
		}
	}
}

// Packages alone: the usual port, and a healthy project that names nothing stays quiet.
func TestNeedsUsualPortAndQuiet(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"api/package.json": `{"name":"api","dependencies":{"mongoose":"7"}}`, "api/.env": "PORT=4000\n"})
	if m := needOf(t, findNeeds(root, "api", []string{"mongodb"}, []int{4000}), "mongodb"); m.Port != 27017 || m.From != "package" {
		t.Errorf("usual port: %+v", m)
	}
	if ns := findNeeds(testkit.Setup(t, map[string]string{"a/.env": "PORT=4000\nAPI=http://localhost:4000\n"}), "a", nil, []int{4000}); len(ns) != 0 {
		t.Errorf("nothing needed: %+v", ns)
	}
}

func TestComposeFilesUpToRoot(t *testing.T) {
	root := gumbo(t, map[string]string{"server/compose.yaml": "services:\n  cache:\n    image: redis:7\n"})
	var got []string
	for _, f := range composeFiles(root, "server") {
		got = append(got, filepath.ToSlash(relTo(root, f)))
	}
	if strings.Join(got, " ") != "server/compose.yaml docker-compose.yml" {
		t.Errorf("the part's folder first, then each parent up to the root: %q", got)
	}
	if fs := composeFiles(filepath.Join(root, "server"), "."); len(fs) != 1 {
		t.Errorf("nothing above the root: %q", fs)
	}
}

func TestComposePorts(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{
		"docker-compose.yml": "services:\n" +
			"  mongo:\n    image: mongo:7\n    ports:\n      - \"${MONGO_PORT:-27017}:27017\"\n" +
			"  pg:\n    image: postgres:16\n    ports:\n      - 127.0.0.1:5433:5432\n" +
			"  cache:\n    image: redis:7\n    ports:\n      - target: 6379\n        published: \"6380\"\n" +
			"  mail:\n    image: axllent/mailpit\n    ports: [\"8025:8025\", \"1025:1025\"]\n",
	})
	f := filepath.Join(dir, "docker-compose.yml")
	port := func(svc string, target int) composePort {
		t.Helper()
		for _, s := range readCompose(f) {
			if s.Name == svc {
				for _, p := range s.Ports {
					if p.Target == target {
						return p
					}
				}
			}
		}
		t.Fatalf("no %s %d", svc, target)
		return composePort{}
	}
	if p := port("mongo", 27017); p.Published != 27017 || p.Var != "MONGO_PORT" || p.VarFrom != "default" || p.Line != 5 {
		t.Errorf("unset: the default: %+v", p)
	}
	os.WriteFile(filepath.Join(dir, ".env"), []byte("MONGO_PORT=27019\n"), 0o644)
	if p := port("mongo", 27017); p.Published != 27019 || p.VarFrom != ".env" {
		t.Errorf(".env beside the compose file: %+v", p)
	}
	t.Setenv("MONGO_PORT", "27020")
	if p := port("mongo", 27017); p.Published != 27020 || p.VarFrom != "shell" {
		t.Errorf("the shell wins: %+v", p)
	}
	if p := port("pg", 5432); p.Published != 5433 || p.Host != "127.0.0.1" {
		t.Errorf("host:published:target: %+v", p)
	}
	if p := port("cache", 6379); p.Published != 6380 {
		t.Errorf("long syntax: %+v", p)
	}
	if p := port("mail", 1025); p.Published != 1025 {
		t.Errorf("flow list: %+v", p)
	}
	for _, s := range readCompose(f) {
		if s.Name == "mail" && s.Service != "mail" || s.Name == "pg" && s.Service != "postgres" {
			t.Errorf("service from the image: %+v", s)
		}
	}
}

// The app and the compose file disagree on MongoDB's port: say so before starting, naming both
// files and lines, and the .env line that would fix it. Nothing is edited.
func TestComposePortMismatch(t *testing.T) {
	root := gumbo(t, nil)
	before, _ := os.ReadFile(filepath.Join(root, "docker-compose.yml"))
	ns := findNeeds(root, "server", []string{"mongodb"}, []int{3000, 5000})
	msgs := portMismatches(root, "server", ns)
	if len(msgs) != 1 {
		t.Fatalf("one mismatch, for mongodb: %q", msgs)
	}
	for _, w := range []string{"server/.env:2", "27018", "docker-compose.yml:15", "27017", "MONGO_PORT=27018", ".env beside docker-compose.yml"} {
		if !strings.Contains(msgs[0], w) {
			t.Errorf("missing %q in %q", w, msgs[0])
		}
	}
	if after, _ := os.ReadFile(filepath.Join(root, "docker-compose.yml")); string(after) != string(before) || existsIn(root, ".", ".env") {
		t.Error("nothing is edited or created")
	}
	// The same project with MONGO_PORT set: quiet.
	os.WriteFile(filepath.Join(root, ".env"), []byte("MONGO_PORT=27018\n"), 0o644)
	if msgs := portMismatches(root, "server", ns); len(msgs) != 0 {
		t.Errorf("ports agree now: %q", msgs)
	}
}

func TestServiceByPort(t *testing.T) {
	for port, want := range map[int]string{9000: "s3", 1025: "mail", 11211: "memcached", 7700: "meilisearch", 5432: "postgres", 8080: ""} {
		if got := serviceAtPort(port); got != want {
			t.Errorf("port %d: %q, want %q", port, got, want)
		}
	}
	if !strings.Contains(serviceLabel("s3"), "MinIO") || !strings.Contains(serviceLabel("mail"), "Mailpit") {
		t.Errorf("labels: %q %q", serviceLabel("s3"), serviceLabel("mail"))
	}
}

// plan shows each need with its port, and remote ones apart; RUN.md keeps both.
func TestPlanShowsNeeds(t *testing.T) {
	root := gumbo(t, map[string]string{
		"worker/package.json": `{"name":"worker","scripts":{"start":"node w.js"},"dependencies":{"ioredis":"5"}}`,
		"worker/w.js":         "console.log('w')\n",
		"worker/.env":         "REDIS_URL=rediss://default:pw@cache.example.com:6380\n",
	})
	pl := scanProject(root)
	server := partOf(t, pl, "server")
	if !contains(server.Needs, "mongodb:27018") || !contains(server.Needs, "s3") {
		t.Errorf("server needs: %q", server.Needs)
	}
	if w := partOf(t, pl, "worker"); len(w.Needs) != 0 || len(w.Remote) != 1 || w.Remote[0] != "redis at cache.example.com:6380" {
		t.Errorf("worker: needs %q, remote %q", w.Needs, w.Remote)
	}
	md := pl.RunMD()
	if strings.Contains(md, "pw") || strings.Contains(md, "hunter2") {
		t.Errorf("no login details in RUN.md:\n%s", md)
	}
	back, errs := parseRunMD(md)
	if len(errs) > 0 {
		t.Fatalf("RUN.md doesn't read back: %v\n%s", errs, md)
	}
	if s := partOf(t, back, "server"); !contains(s.Needs, "mongodb:27018") {
		t.Errorf("read back: %q", s.Needs)
	}
	if w := partOf(t, back, "worker"); len(w.Remote) != 1 {
		t.Errorf("read back remote: %q", w.Remote)
	}
}

// unbotch up's check lists what a part needs, says where the app and compose disagree, and
// which service isn't answering on the port the app really uses.
func TestUpCheckNeeds(t *testing.T) {
	mongo, s3 := testkit.FreePort(t), testkit.FreePort(t)
	root := gumbo(t, map[string]string{
		"server/.env": "PORT=3000\nMONGODB_URI=mongodb://u:p@127.0.0.1:" + itoa(mongo) + "/x\nS3_ENDPOINT=http://127.0.0.1:" + itoa(s3) + "\n",
	})
	holder := listenOn(t, s3) // MinIO answers; MongoDB doesn't
	defer holder.Close()
	p := &upPart{Part: &Part{Name: "server", Folder: "server", Run: "node server.js", Port: testkit.FreePort(t), Needs: []string{"mongodb"}},
		kind: "node", dir: filepath.Join(root, "server"), root: root}
	withInput(t, "")
	var why string
	out := testkit.CaptureStderr(t, func() { why = checkPart(p, []*upPart{p}, map[int]string{}) })
	for _, w := range []string{"needs", "MongoDB on port " + itoa(mongo), "docker-compose.yml:15", "MONGO_PORT=" + itoa(mongo),
		"MongoDB isn't answering on port " + itoa(mongo), "server/.env:2 MONGODB_URI"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q:\n%s", w, out)
		}
	}
	if strings.Contains(out, "isn't answering on port "+itoa(s3)) || strings.Contains(out, "u:p") {
		t.Errorf("MinIO answers; no login details:\n%s", out)
	}
	if why != "" {
		t.Errorf("warnings don't stop the part: %q", why)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
