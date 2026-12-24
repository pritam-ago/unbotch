package services

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/testkit"
)

// What to start for the missing services: the project's compose file first, one entry per file
// naming all it covers, with its one-shot helpers, and a port variable for this run when the
// app expects another port. The rest: a new container, for the four databases unbotch knows.
func TestPlanStarts(t *testing.T) {
	root := testkit.Gumbo(t, map[string]string{
		"worker/package.json": `{"name":"worker","dependencies":{"pg":"8","ioredis":"5","kafkajs":"2"}}`,
	})
	missing := []plan.Need{
		{Service: "mongodb", Port: 27018, From: "server/.env:2 MONGODB_URI"},
		{Service: "s3", Port: 9000, From: "server/.env:3 S3_ENDPOINT"},
		{Service: "postgres", Port: 5433, From: "worker/w.js:1"},
		{Service: "redis", Port: 6379, From: "package"},
		{Service: "kafka", Port: 9092, From: "package"},
	}
	starts := planStarts(root, "Folder Gumbo", []string{"server", "worker"}, missing, func(string) string { return "" })
	if len(starts) != 3 {
		t.Fatalf("compose for mongodb and s3; containers for postgres and redis; nothing for kafka: %+v", starts)
	}
	c := starts[0]
	if c.kind != "compose" || strings.Join(c.names, ",") != "minio,createbucket,mongo" || !checks.Contains(c.env, "MONGO_PORT=27018") {
		t.Errorf("compose: %+v", c)
	}
	if q := c.question(); !strings.Contains(q, "MongoDB") || !strings.Contains(q, "MinIO") || !strings.Contains(q, "MONGO_PORT=27018") {
		t.Errorf("one question naming them all: %q", q)
	}
	pg := starts[1]
	if pg.kind != "container" || pg.container != "unbotch-folder-gumbo-postgres" || pg.port != 5433 || pg.target != 5432 ||
		pg.volume != "unbotch-folder-gumbo-postgres-data" || pg.image == "" {
		t.Errorf("postgres container: %+v", pg)
	}
	if r := starts[2]; r.kind != "container" || r.container != "unbotch-folder-gumbo-redis" {
		t.Errorf("redis container: %+v", r)
	}
	for _, s := range starts {
		for _, a := range s.runArgs() {
			if strings.Contains(a, "0.0.0.0") {
				t.Errorf("127.0.0.1 only: %q", s.runArgs())
			}
		}
	}
}

// A Windows service that's installed but stopped comes before a new container.
func TestPlanStartsWindowsService(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"api/package.json": `{"name":"api","dependencies":{"mongoose":"7"}}`})
	starts := planStarts(root, "shop", []string{"api"}, []plan.Need{{Service: "mongodb", Port: 27017, From: "package"}},
		func(svc string) string { return map[string]string{"mongodb": "MongoDB"}[svc] })
	if len(starts) != 1 || starts[0].kind != "winservice" || starts[0].winName != "MongoDB" {
		t.Fatalf("%+v", starts)
	}
	if h := starts[0].adminHint(); !strings.Contains(h, "Start-Service MongoDB") || !strings.Contains(h, "admin") {
		t.Errorf("show the admin command, don't elevate: %q", h)
	}
}

// Login details for a new container come from .env, by name: never in its command line.
func TestContainerLogin(t *testing.T) {
	root := testkit.Setup(t, map[string]string{"api/.env": "DATABASE_URL=postgres://shop:s3cret-pw@localhost:5432/shopdb\n"})
	ns := plan.FindNeeds(root, "api", []string{"postgres"}, nil)
	starts := planStarts(root, "shop", []string{"api"}, ns, func(string) string { return "" })
	if len(starts) != 1 {
		t.Fatalf("%+v", starts)
	}
	s := starts[0]
	args := strings.Join(s.runArgs(), " ")
	if strings.Contains(args, "s3cret-pw") || strings.Contains(args, "shop:") {
		t.Errorf("no login details in the command line: %s", args)
	}
	env := strings.Join(s.secretEnv, "\n")
	for _, w := range []string{"POSTGRES_USER=shop", "POSTGRES_PASSWORD=s3cret-pw", "POSTGRES_DB=shopdb"} {
		if !strings.Contains(env, w) || !strings.Contains(args, "-e "+strings.SplitN(w, "=", 2)[0]) {
			t.Errorf("%s passed by name: %s / %q", w, args, s.secretEnv)
		}
	}
	if q := s.question(); strings.Contains(q, "s3cret") {
		t.Errorf("not in the question either: %q", q)
	}
}
