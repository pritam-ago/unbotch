package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

func needOf(t *testing.T, ns []Need, service string) Need {
	t.Helper()
	for _, n := range ns {
		if n.Service == service {
			return n
		}
	}
	t.Fatalf("no %s in %+v", service, ns)
	return Need{}
}

func TestNeedsFromEnvSourceAndPackages(t *testing.T) {
	root := testkit.Gumbo(t, map[string]string{
		"worker/package.json": `{"name":"worker","scripts":{"start":"node w.js"},"dependencies":{"pg":"8","ioredis":"5"}}`,
		"worker/w.js": "const pg = process.env.PG_URL || 'postgres://localhost:5433/jobs'\n" +
			"const mail = { host: 'localhost', port: 1025 }\nconst search = 'http://127.0.0.1:7700'\n",
		"worker/.env": "REDIS_URL=rediss://default:pw@cache.example.com:6380\nCACHE_HOST=127.0.0.1\nCACHE_PORT=11211\n",
	})
	server := FindNeeds(root, "server", []string{"mongodb"}, []int{3000, 5000})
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

	worker := FindNeeds(root, "worker", []string{"postgres", "redis"}, []int{3000, 5000})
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
	if m := needOf(t, FindNeeds(root, "api", []string{"mongodb"}, []int{4000}), "mongodb"); m.Port != 27017 || m.From != "package" {
		t.Errorf("usual port: %+v", m)
	}
	if ns := FindNeeds(testkit.Setup(t, map[string]string{"a/.env": "PORT=4000\nAPI=http://localhost:4000\n"}), "a", nil, []int{4000}); len(ns) != 0 {
		t.Errorf("nothing needed: %+v", ns)
	}
}

func TestComposeFilesUpToRoot(t *testing.T) {
	root := testkit.Gumbo(t, map[string]string{"server/compose.yaml": "services:\n  cache:\n    image: redis:7\n"})
	var got []string
	for _, f := range ComposeFiles(root, "server") {
		got = append(got, filepath.ToSlash(RelTo(root, f)))
	}
	if strings.Join(got, " ") != "server/compose.yaml docker-compose.yml" {
		t.Errorf("the part's folder first, then each parent up to the root: %q", got)
	}
	if fs := ComposeFiles(filepath.Join(root, "server"), "."); len(fs) != 1 {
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
	port := func(svc string, target int) ComposePort {
		t.Helper()
		for _, s := range ReadCompose(f) {
			if s.Name == svc {
				for _, p := range s.Ports {
					if p.Target == target {
						return p
					}
				}
			}
		}
		t.Fatalf("no %s %d", svc, target)
		return ComposePort{}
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
	for _, s := range ReadCompose(f) {
		if s.Name == "mail" && s.Service != "mail" || s.Name == "pg" && s.Service != "postgres" {
			t.Errorf("service from the image: %+v", s)
		}
	}
}

func TestComposeImageExpandsVariables(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{
		"docker-compose.yml": "services:\n  api:\n    image: acme/api:${TAG:-latest}\n    build: .\n",
	})
	t.Setenv("TAG", "")
	svcs := ReadCompose(filepath.Join(dir, "docker-compose.yml"))
	if len(svcs) != 1 || svcs[0].Image != "acme/api:latest" || !svcs[0].Build {
		t.Errorf("image variables and build: %+v", svcs)
	}
}

func TestComposeNestedBuildKeyIgnored(t *testing.T) {
	dir := testkit.Setup(t, map[string]string{
		"docker-compose.yml": "services:\n  api:\n    image: acme/api:latest\n    labels:\n      build: nightly\n    build: .\n",
	})
	svcs := ReadCompose(filepath.Join(dir, "docker-compose.yml"))
	if len(svcs) != 1 || !svcs[0].Build {
		t.Errorf("direct build should still set Build: %+v", svcs)
	}
	dir = testkit.Setup(t, map[string]string{
		"docker-compose.yml": "services:\n  api:\n    image: acme/api:latest\n    labels:\n      build: nightly\n",
	})
	svcs = ReadCompose(filepath.Join(dir, "docker-compose.yml"))
	if len(svcs) != 1 || svcs[0].Build {
		t.Errorf("nested label build must not set Build: %+v", svcs)
	}
}

func TestServiceByPort(t *testing.T) {
	for port, want := range map[int]string{9000: "s3", 1025: "mail", 11211: "memcached", 7700: "meilisearch", 5432: "postgres", 8080: ""} {
		if got := serviceAtPort(port); got != want {
			t.Errorf("port %d: %q, want %q", port, got, want)
		}
	}
	if !strings.Contains(ServiceLabel("s3"), "MinIO") || !strings.Contains(ServiceLabel("mail"), "Mailpit") {
		t.Errorf("labels: %q %q", ServiceLabel("s3"), ServiceLabel("mail"))
	}
}

// plan shows each need with its port, and remote ones apart; RUN.md keeps both.
func TestPlanShowsNeeds(t *testing.T) {
	root := testkit.Gumbo(t, map[string]string{
		"worker/package.json": `{"name":"worker","scripts":{"start":"node w.js"},"dependencies":{"ioredis":"5"}}`,
		"worker/w.js":         "console.log('w')\n",
		"worker/.env":         "REDIS_URL=rediss://default:pw@cache.example.com:6380\n",
	})
	pl := ScanProject(root)
	server := partOf(t, pl, "server")
	if !checks.Contains(server.Needs, "mongodb:27018") || !checks.Contains(server.Needs, "s3") {
		t.Errorf("server needs: %q", server.Needs)
	}
	if w := partOf(t, pl, "worker"); len(w.Needs) != 0 || len(w.Remote) != 1 || w.Remote[0] != "redis at cache.example.com:6380" {
		t.Errorf("worker: needs %q, remote %q", w.Needs, w.Remote)
	}
	md := pl.RunMD()
	if strings.Contains(md, "pw") || strings.Contains(md, "hunter2") {
		t.Errorf("no login details in RUN.md:\n%s", md)
	}
	back, errs := ParseRunMD(md)
	if len(errs) > 0 {
		t.Fatalf("RUN.md doesn't read back: %v\n%s", errs, md)
	}
	if s := partOf(t, back, "server"); !checks.Contains(s.Needs, "mongodb:27018") {
		t.Errorf("read back: %q", s.Needs)
	}
	if w := partOf(t, back, "worker"); len(w.Remote) != 1 {
		t.Errorf("read back remote: %q", w.Remote)
	}
}

// depends_on is read wherever it is in a service, after ports too.
func TestComposeDependsOnAfterPorts(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"docker-compose.yml": testkit.KeepCompose(6379)})
	svcs := ReadCompose(filepath.Join(root, "docker-compose.yml"))
	if len(svcs) != 2 || svcs[1].Name != "cache" || len(svcs[1].DependsOn) != 1 || svcs[1].DependsOn[0] != "helperdb" || len(svcs[1].Ports) != 1 {
		t.Errorf("cache depends on helperdb: %+v", svcs)
	}
}

// A line passed over quickly must be one that gives no address when it's read in full.
func TestLinesPassedOverHoldNoAddress(t *testing.T) {
	for _, l := range []string{`const u = "redis://cache:6379"`, `x = 'localhost:5432'`, "`127.0.0.1:27017`", `{ Host: 'LocalHost', Port: 1025 }`, `{host:"127.0.0.1", port:6379}`} {
		if !mayHoldAddress(l) {
			t.Errorf("passed over %s", l)
		}
	}
	if mayHoldAddress("const express = require('express')") {
		t.Error("an ordinary line isn't passed over")
	}
}
