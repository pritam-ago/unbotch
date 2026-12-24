package main

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// fakeDocker is the fake docker, with no Windows service found either, so none is ever started.
func fakeDocker(t *testing.T) string {
	t.Helper()
	state := testkit.FakeDocker(t)
	old := winServiceLookup
	winServiceLookup = func(string) string { return "" }
	t.Cleanup(func() { winServiceLookup = old })
	return state
}

// typed is someone at a terminal, one action per read.
func typed(t *testing.T, steps ...func() string) *counting {
	in := typing(steps)
	q := &counting{term: &terminal{in: &in, tty: true}}
	old := questions
	questions = q
	t.Cleanup(func() { questions = old })
	return q
}

func key(s string) func() string { return func() string { return s } }

// shopParts is a project with one part whose .env names services at free ports.
func shopParts(t *testing.T, env string, files map[string]string) []*upPart {
	all := map[string]string{"api/package.json": `{"name":"api"}`, "api/.env": env}
	for k, v := range files {
		all[k] = v
	}
	root := testkit.Setup(t, all)
	p := &upPart{Part: &Part{Name: "api", Folder: "api", Run: "node a.js"}, kind: "node", dir: filepath.Join(root, "api"), root: root}
	return []*upPart{p}
}

func TestStartComposeServices(t *testing.T) {
	state := fakeDocker(t)
	mongo, s3 := testkit.FreePort(t), testkit.FreePort(t)
	parts := shopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(mongo)+"/x\nS3_ENDPOINT=http://127.0.0.1:"+strconv.Itoa(s3)+"\n",
		map[string]string{"docker-compose.yml": "services:\n" +
			"  minio:\n    image: minio/minio\n    ports:\n      - \"${MINIO_PORT:-9000}:9000\"\n" +
			"  createbucket:\n    image: minio/mc\n    depends_on:\n      minio:\n        condition: service_started\n" +
			"  mongo:\n    image: mongo:7\n    ports:\n      - \"${MONGO_PORT:-27017}:27017\"\n"})
	os.WriteFile(filepath.Join(state, "oneshot"), []byte("createbucket"), 0o644)
	go func() { // MinIO answers on the app's port once compose has started it
		for i := 0; i < 200; i++ {
			if b, _ := os.ReadFile(filepath.Join(state, "calls.log")); strings.Contains(string(b), "up -d") {
				l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(s3))
				if err == nil {
					t.Cleanup(func() { l.Close() })
				}
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
	q := typed(t, key("y\n"))
	var started []startedSvc
	out := testkit.CaptureStderr(t, func() { started = startServices(parts[0].root, "shop", parts) })
	if len(q.asked) != 1 || !strings.Contains(q.asked[0], "MongoDB") || !strings.Contains(q.asked[0], "MinIO") {
		t.Errorf("one question naming both: %q", q.asked)
	}
	calls := testkit.DockerCalls(t, state)
	for _, w := range []string{"up -d --no-recreate minio createbucket mongo", "COMPOSE_ENV MONGO_PORT=" + strconv.Itoa(mongo)} {
		if !strings.Contains(calls, w) {
			t.Errorf("missing %q in calls:\n%s", w, calls)
		}
	}
	for _, w := range []string{"createbucket ran and finished (exit 0): done", "mongo is ready", "minio is ready"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q:\n%s", w, out)
		}
	}
	stopServices(started)
	calls = testkit.DockerCalls(t, state)
	project := filepath.Base(parts[0].root)
	if !strings.Contains(calls, "stop "+project+"-minio-1 "+project+"-createbucket-1 "+project+"-mongo-1") || strings.Contains(calls, " rm") || strings.Contains(calls, "down") {
		t.Errorf("stop what was started, remove nothing:\n%s", calls)
	}
}

func TestStartServicesAskedNo(t *testing.T) {
	state := fakeDocker(t)
	parts := shopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(testkit.FreePort(t))+"/x\n", nil)
	typed(t, key("n\n"))
	testkit.CaptureStderr(t, func() { startServices(parts[0].root, "shop", parts) })
	if b, _ := os.ReadFile(filepath.Join(state, "calls.log")); len(b) != 0 {
		t.Errorf("no means nothing runs:\n%s", b)
	}
}

// A new container: login details by name only, reused next time, stopped and never removed.
func TestStartContainerReuseAndStop(t *testing.T) {
	state := fakeDocker(t)
	p := strconv.Itoa(testkit.FreePort(t))
	parts := shopParts(t, "DATABASE_URL=postgres://shop:s3cret-pw@localhost:"+p+"/shopdb\n", nil)
	typed(t, key("y\n"))
	var started []startedSvc
	out := testkit.CaptureStderr(t, func() { started = startServices(parts[0].root, "Shop App", parts) })
	calls := testkit.DockerCalls(t, state)
	if !strings.Contains(calls, "run -d --name unbotch-shop-app-postgres -p 127.0.0.1:"+p+":5432 -v unbotch-shop-app-postgres-data:/var/lib/postgresql/data") ||
		!strings.Contains(calls, "ENV POSTGRES_PASSWORD set") || !strings.Contains(out, "is ready") {
		t.Errorf("a new container:\n%s\n%s", calls, out)
	}
	if strings.Contains(calls+out, "s3cret") {
		t.Errorf("a login value reached a command line or the output:\n%s\n%s", calls, out)
	}
	stopServices(started)
	typed(t, key("y\n"))
	testkit.CaptureStderr(t, func() { started = startServices(parts[0].root, "Shop App", parts) })
	stopServices(started)
	calls = testkit.DockerCalls(t, state)
	if strings.Count(calls, "run -d") != 1 || !strings.Contains(calls, "start unbotch-shop-app-postgres") || strings.Count(calls, "stop unbotch-shop-app-postgres") != 2 {
		t.Errorf("reused, and stopped each time:\n%s", calls)
	}
	if strings.Contains(calls, " rm ") || strings.Contains(calls, "volume rm") {
		t.Errorf("nothing removed:\n%s", calls)
	}
}

// Docker isn't running: say so plainly, wait for Enter, then carry on. With nobody there, give up.
func TestDockerNotRunning(t *testing.T) {
	state := fakeDocker(t)
	down := filepath.Join(state, "down")
	os.WriteFile(down, nil, 0o644)
	parts := shopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(testkit.FreePort(t))+"/x\n", nil)
	q := typed(t, key("y\n"), func() string { os.Remove(down); return "\n" })
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if !strings.Contains(out, "Docker Desktop isn't running") || len(q.waited) != 1 || !strings.Contains(testkit.DockerCalls(t, state), "run -d") {
		t.Errorf("waited for Docker, then started it (waited %q):\n%s", q.waited, out)
	}

	os.WriteFile(down, nil, 0o644)
	os.Remove(filepath.Join(state, "calls.log"))
	typed(t, key("y\n"))
	out = testkit.CaptureStderr(t, func() { startServices(parts[0].root, "shop2", parts) })
	if !strings.Contains(out, "not started, since Docker isn't running") || strings.Contains(testkit.DockerCalls(t, state), "run -d") {
		t.Errorf("nobody to press Enter: give up:\n%s", out)
	}
}

func TestStartContainerWrongLoginAndSlowStart(t *testing.T) {
	state := fakeDocker(t)
	old, oldTries := serviceWait, loginTries
	serviceWait, loginTries = 20*time.Second, 1
	defer func() { serviceWait, loginTries = old, oldTries }()
	os.WriteFile(filepath.Join(state, "badlogin"), nil, 0o644)
	os.WriteFile(filepath.Join(state, "notready-unbotch-shop-mongodb"), []byte("3"), 0o644)
	parts := shopParts(t, "MONGODB_URI=mongodb://admin:hunter2@127.0.0.1:"+strconv.Itoa(testkit.FreePort(t))+"/x\n", nil)
	typed(t, key("y\n"))
	start := time.Now()
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if time.Since(start) < 2*time.Second {
		t.Errorf("a slow start is waited for (%s):\n%s", time.Since(start), out)
	}
	for _, w := range []string{"refuses the login details", "docker volume rm unbotch-shop-mongodb-data"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q:\n%s", w, out)
		}
	}
	calls := testkit.DockerCalls(t, state)
	if strings.Contains(calls, "volume rm") || strings.Contains(calls+out, "hunter2") {
		t.Errorf("only suggested, never run; no password shown:\n%s", calls)
	}
}

var _ = io.EOF

// A compose service unbotch can't ping counts as ready only once the app's port answers.
func TestComposeServiceReadyMeansPortAnswers(t *testing.T) {
	state := fakeDocker(t)
	old := serviceWait
	serviceWait = 3 * time.Second
	defer func() { serviceWait = old }()
	s3 := testkit.FreePort(t)
	parts := shopParts(t, "S3_ENDPOINT=http://127.0.0.1:"+strconv.Itoa(s3)+"\n",
		map[string]string{"docker-compose.yml": "services:\n  minio:\n    image: minio/minio\n    ports:\n      - \"${MINIO_PORT:-9000}:9000\"\n"})
	typed(t, key("y\n"))
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if strings.Contains(out, "minio is ready") || !strings.Contains(out, "minio still isn't ready") {
		t.Errorf("running, but nothing answers on its port:\n%s", out)
	}
	testkit.DockerCalls(t, state)
}
