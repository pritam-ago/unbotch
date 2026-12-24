package main

// Real databases in real containers. Only in CI on Linux, where the runner has Docker:
// UNBOTCH_TEST_DOCKER=1 and CI must both be set, so this never runs on someone's own machine.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

type realDB struct {
	service, url string
	write, read  string // shell commands inside the container, using its own login settings
}

var realDBs = []realDB{
	{"mongodb", "mongodb://admin:first-pw@127.0.0.1:PORT/shop",
		`mongosh --quiet -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin --eval 'db.getSiblingDB("shop").k.insertOne({v:42})'`,
		`mongosh --quiet -u "$MONGO_INITDB_ROOT_USERNAME" -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin --eval 'db.getSiblingDB("shop").k.findOne().v'`},
	{"postgres", "postgres://shop:first-pw@127.0.0.1:PORT/shopdb",
		`psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "create table k(v int); insert into k values (42)"`,
		`psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -tAc "select v from k"`},
	{"mysql", "mysql://shop:first-pw@127.0.0.1:PORT/shopdb",
		`MYSQL_PWD="$MYSQL_PASSWORD" mysql -u "$MYSQL_USER" "$MYSQL_DATABASE" -e "create table k(v int); insert into k values (42)"`,
		`MYSQL_PWD="$MYSQL_PASSWORD" mysql -u "$MYSQL_USER" "$MYSQL_DATABASE" -N -e "select v from k"`},
	{"redis", "redis://default:first-pw@127.0.0.1:PORT",
		`REDISCLI_AUTH="$REDIS_PASSWORD" redis-cli set k 42`,
		`REDISCLI_AUTH="$REDIS_PASSWORD" redis-cli get k`},
}

func realDocker(t *testing.T) {
	if os.Getenv("UNBOTCH_TEST_DOCKER") != "1" || os.Getenv("CI") == "" {
		t.Skip("real containers only in CI: UNBOTCH_TEST_DOCKER=1")
	}
	if dockerDown() != "" {
		t.Fatal("Docker isn't running on this CI runner")
	}
	old := winServiceLookup
	winServiceLookup = func(string) string { return "" }
	t.Cleanup(func() { winServiceLookup = old })
}

// realProject writes a project whose api part uses db at a free port.
func realProject(t *testing.T, db realDB, name string) (parts []*upPart, port int, container string) {
	port = testkit.FreePort(t)
	root := filepath.Join(t.TempDir(), name)
	os.MkdirAll(filepath.Join(root, "api"), 0o755)
	os.WriteFile(filepath.Join(root, "api", "package.json"), []byte(`{"name":"api"}`), 0o644)
	os.WriteFile(filepath.Join(root, "api", ".env"), []byte("DB_URL="+strings.Replace(db.url, "PORT", strconv.Itoa(port), 1)+"\n"), 0o644)
	p := &upPart{Part: &Part{Name: "api", Folder: "api", Run: "node a.js"}, kind: "node", dir: filepath.Join(root, "api"), root: root}
	container = "unbotch-" + slug(name) + "-" + db.service
	t.Cleanup(func() { // CI only: leave the runner clean
		exec.Command("docker", "rm", "-f", container).Run()
		exec.Command("docker", "volume", "rm", container+"-data").Run()
	})
	return []*upPart{p}, port, container
}

func inContainer(t *testing.T, container, sh string) string {
	t.Helper()
	var out []byte
	var err error
	for i := 0; i < 30; i++ { // the first write can come a moment before the user is made
		out, err = exec.Command("docker", "exec", container, "sh", "-c", sh).CombinedOutput()
		if err == nil {
			return strings.TrimSpace(string(out))
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("docker exec %s: %v\n%s", container, err, out)
	return ""
}

func TestRealServices(t *testing.T) {
	realDocker(t)
	for _, db := range realDBs {
		t.Run(db.service, func(t *testing.T) {
			parts, port, container := realProject(t, db, "real "+db.service)
			root := parts[0].root

			// First start: a new container, ready when it accepts commands.
			typed(t, key("y\n"))
			start := time.Now()
			var started []startedSvc
			out := testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
			if !strings.Contains(out, container+" is ready") || !listening("127.0.0.1:"+strconv.Itoa(port)) {
				t.Fatalf("first start (%s):\n%s", time.Since(start), out)
			}
			t.Logf("%s ready after %s", db.service, time.Since(start).Round(time.Second))
			if strings.Contains(out, "first-pw") {
				t.Errorf("a password in the output:\n%s", out)
			}
			inContainer(t, container, db.write)

			// Stop: stopped, not removed; the volume stays.
			stopServices(started)
			if st := inspectState(container); !strings.HasPrefix(st, "exited") {
				t.Errorf("stopped, not removed: %q", st)
			}
			if err := exec.Command("docker", "volume", "inspect", container+"-data").Run(); err != nil {
				t.Errorf("the volume is kept: %v", err)
			}

			// Reuse: docker start, and the data is still there.
			typed(t, key("y\n"))
			out = testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
			if !strings.Contains(out, "docker start "+container) || !strings.Contains(out, "is ready") {
				t.Errorf("reused:\n%s", out)
			}
			if v := inContainer(t, container, db.read); !strings.Contains(v, "42") {
				t.Errorf("data kept: %q", v)
			}
			stopServices(started)

			// Wrong password: the volume keeps the first one; explained, nothing removed.
			env := filepath.Join(root, "api", ".env")
			b, _ := os.ReadFile(env)
			os.WriteFile(env, []byte(strings.Replace(string(b), "first-pw", "other-pw", 1)), 0o644)
			typed(t, key("y\n"))
			out = testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
			if !strings.Contains(out, "refuses the login details") {
				t.Errorf("wrong password:\n%s", out)
			}
			stopServices(started)
		})
	}
}

// Ctrl+C during unbotch up stops the container this run started, and removes nothing.
func TestRealServicesCtrlC(t *testing.T) {
	realDocker(t)
	if !has("script") || !has("node") {
		t.Skip("needs script and node")
	}
	db := realDBs[3] // redis: the quickest to start
	parts, port, container := realProject(t, db, "ctrlc shop")
	root := parts[0].root
	runmd := "# ctrlc shop\n\n## api\n- folder: api\n- run: node a.js\n- needs: redis:" + strconv.Itoa(port) + "\n"
	os.WriteFile(filepath.Join(root, "RUN.md"), []byte(runmd), 0o644)
	os.WriteFile(filepath.Join(root, "api", "a.js"), []byte("console.log('api up'); setInterval(() => {}, 1000)\n"), 0o644)
	cfg := t.TempDir()
	t.Setenv("UNBOTCH_CONFIG_DIR", cfg)
	if err := trust(root, planHash(runmd)); err != nil {
		t.Fatal(err)
	}
	// script gives unbotch a real terminal, so it can ask; "y" answers the one question.
	c := exec.Command("script", "-qec", testkit.Bin()+" up", "/dev/null")
	c.Dir = root
	c.Env = append(os.Environ(), "UNBOTCH_CONFIG_DIR="+cfg)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, _ := c.StdinPipe()
	var out tail
	c.Stdout, c.Stderr = &out, &out
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-c.Process.Pid, syscall.SIGKILL) })
	waitOut(t, &out, "Start Redis in a new Docker container")
	stdin.Write([]byte("y\n"))
	waitOut(t, &out, "api up")
	if !strings.HasPrefix(inspectState(container), "running") {
		t.Fatalf("the container runs:\n%s", func() string { b, _ := out.snapshot(); return string(b) }())
	}
	stdin.Write([]byte{3}) // Ctrl+C, typed at the terminal
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("unbotch up didn't end after Ctrl+C")
	}
	b, _ := out.snapshot()
	t.Logf("the terminal showed:\n%s", b) // evidence: this test is quick when the image is cached
	if st := inspectState(container); !strings.HasPrefix(st, "exited") {
		t.Errorf("stopped after Ctrl+C, not removed (%q):\n%s", st, b)
	}
	if err := exec.Command("docker", "volume", "inspect", container+"-data").Run(); err != nil {
		t.Errorf("the volume is kept: %v", err)
	}
}

// The whole story on a made-up project laid out like a real one: a client, a server that needs
// MongoDB on a port that isn't the usual one and MinIO, and a compose file one folder up whose
// MongoDB port comes from ${MONGO_PORT:-27017}. Nothing runs at first and MONGO_PORT isn't set.
// unbotch up, answered yes in a real terminal, must end with every part answering.
func TestRealGumbo(t *testing.T) {
	realDocker(t)
	if !has("script") || !has("node") {
		t.Skip("needs script and node")
	}
	mongo, minio, server, client := testkit.FreePort(t), testkit.FreePort(t), testkit.FreePort(t), testkit.FreePort(t)
	ms, mn, sv, cl := strconv.Itoa(mongo), strconv.Itoa(minio), strconv.Itoa(server), strconv.Itoa(client)
	root := filepath.Join(t.TempDir(), "gumbo")
	files := map[string]string{
		// minio/minio and minio/mc are gone from Docker Hub: Bitnami's legacy images still pull.
		"docker-compose.yml": `services:
  minio:
    image: bitnamilegacy/minio:2025.7.23-debian-12-r5
    environment:
      MINIO_ROOT_USER: minioadmin
      MINIO_ROOT_PASSWORD: minioadmin
    ports:
      - "${MINIO_PORT:-9000}:9000"
    volumes:
      - minio-data:/bitnami/minio/data
  createbucket:
    image: bitnamilegacy/minio-client:2025.7.21-debian-12-r3
    depends_on:
      - minio
    environment:
      MC_CONFIG_DIR: /tmp/.mc
    entrypoint: >
      /bin/sh -c "until mc alias set local http://minio:9000 minioadmin minioadmin; do sleep 1; done && mc mb --ignore-existing local/gumbo"
  mongo:
    image: mongo:7
    ports:
      # Override if you already run mongod on 27017:
      #   MONGO_PORT=27018 docker compose up -d
      - "${MONGO_PORT:-27017}:27017"
    volumes:
      - mongo-data:/data/db
volumes:
  minio-data:
  mongo-data:
`,
		"server/package.json": `{"name":"server","scripts":{"dev":"node server.js"},"dependencies":{"mongoose":"7"}}`,
		"server/.env":         "PORT=" + sv + "\nMONGODB_URI=mongodb://127.0.0.1:" + ms + "/gumbo\nS3_ENDPOINT=http://127.0.0.1:" + mn + "\n",
		"server/server.js": `const net = require('net'), http = require('http')
const env = Object.fromEntries(require('fs').readFileSync('.env', 'utf8').trim().split('\n').map(l => l.split('=')))
const port = a => +new URL(a).port
const reach = p => new Promise((ok, no) => { const s = net.connect(p, '127.0.0.1', () => { s.end(); ok() }); s.on('error', no) })
Promise.all([reach(port(env.MONGODB_URI)), reach(port(env.S3_ENDPOINT))]).then(() => {
  http.createServer((q, s) => s.end('ok')).listen(+env.PORT, '127.0.0.1', () => console.log('server up'))
}, e => { console.error(e.message); console.error('Is MongoDB running? ` + "`docker compose up -d`" + ` starts one locally.'); process.exit(1) })
`,
		"client/package.json": `{"name":"client","scripts":{"dev":"node client.js"}}`,
		"client/.env":         "NEXT_PUBLIC_API_BASE_URL=http://localhost:" + sv + "\n",
		"client/client.js":    "require('http').createServer((q, s) => s.end('client')).listen(" + cl + ", '127.0.0.1', () => console.log('client up'))\n",
	}
	for name, body := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755)
		os.WriteFile(filepath.Join(root, name), []byte(body), 0o644)
	}
	compose := filepath.Join(root, "docker-compose.yml")
	t.Cleanup(func() { exec.Command("docker", "compose", "-f", compose, "down", "-v").Run() }) // CI only
	runmd := "# gumbo\n\n## server\n- folder: server\n- run: node server.js\n- port: " + sv + "\n- needs: mongodb, s3\n\n" +
		"## client\n- folder: client\n- run: node client.js\n- port: " + cl + "\n- after: server\n"
	os.WriteFile(filepath.Join(root, "RUN.md"), []byte(runmd), 0o644)
	cfg := t.TempDir()
	t.Setenv("UNBOTCH_CONFIG_DIR", cfg)
	if err := trust(root, planHash(runmd)); err != nil {
		t.Fatal(err)
	}
	c := exec.Command("script", "-qec", testkit.Bin()+" up", "/dev/null")
	c.Dir = root
	c.Env = append(os.Environ(), "UNBOTCH_CONFIG_DIR="+cfg)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, _ := c.StdinPipe()
	var out tail
	c.Stdout, c.Stderr = &out, &out
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-c.Process.Pid, syscall.SIGKILL) })
	text := waitOut(t, &out, "Start MongoDB and MinIO/S3 storage with the project's compose file")
	for _, w := range []string{"MONGO_PORT=" + ms, "docker-compose.yml:", "server/.env:2 MONGODB_URI"} {
		if !strings.Contains(text, w) {
			t.Errorf("before starting, the port difference and its .env line: missing %q:\n%s", w, text)
		}
	}
	stdin.Write([]byte("y\n"))
	text = waitOut(t, &out, "server up", "client up")
	for _, w := range []string{"createbucket ran and finished (exit 0): done", "mongo is ready", "minio is ready"} {
		if !strings.Contains(text, w) {
			t.Errorf("missing %q:\n%s", w, text)
		}
	}
	if !listening("127.0.0.1:"+sv) || !listening("127.0.0.1:"+cl) {
		t.Errorf("every part answers:\n%s", text)
	}
	stdin.Write([]byte{3}) // Ctrl+C
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case <-done:
	case <-time.After(90 * time.Second):
		t.Fatal("unbotch up didn't end after Ctrl+C")
	}
	b, _ := out.snapshot()
	t.Logf("the terminal showed:\n%s", b)
	ps, _ := exec.Command("docker", "compose", "-f", compose, "ps", "-a", "--format", "{{.Service}} {{.State}}").CombinedOutput()
	if strings.Contains(string(ps), "running") || !strings.Contains(string(ps), "mongo") {
		t.Errorf("stopped, not removed:\n%s", ps)
	}
}

// The data loss seen on a real machine, with real containers: compose has cache (no volume, its
// port from ${CACHE_PORT:-have}) depending on helperdb. Both exist, stopped, with data inside
// cache. unbotch must never replace cache, must name everything it starts, and must stop on the
// way out exactly what it started.
func TestRealComposeKeepsExisting(t *testing.T) {
	realDocker(t)
	have, want := testkit.FreePort(t), testkit.FreePort(t)
	root := filepath.Join(t.TempDir(), "keep-"+strconv.Itoa(have))
	os.MkdirAll(filepath.Join(root, "api"), 0o755)
	compose := filepath.Join(root, "docker-compose.yml")
	os.WriteFile(compose, []byte(testkit.KeepCompose(have)), 0o644)
	os.WriteFile(filepath.Join(root, "api", "package.json"), []byte(`{"name":"api"}`), 0o644)
	env := filepath.Join(root, "api", ".env")
	expect := func(port int) {
		os.WriteFile(env, []byte("REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(port)+"\n"), 0o644)
	}
	parts := []*upPart{{Part: &Part{Name: "api", Folder: "api", Run: "node a.js"}, kind: "node", dir: filepath.Join(root, "api"), root: root}}
	dc := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("docker", append([]string{"compose", "-f", compose}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker compose %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() { exec.Command("docker", "compose", "-f", compose, "down", "-v").Run() }) // CI only
	dc("up", "-d")
	cache, helper := dc("ps", "-a", "-q", "cache"), dc("ps", "-a", "-q", "helperdb")
	dc("exec", "cache", "sh", "-c", "echo kept > /marker") // data inside the container, in no volume
	dc("stop")
	state := func(id string) string { return strings.Fields(inspectState(id) + " -")[0] }
	kept := func(when string) {
		t.Helper()
		if id := dc("ps", "-a", "-q", "cache"); id != cache {
			t.Fatalf("%s: cache was replaced (%s, was %s)", when, id, cache)
		}
		out, err := exec.Command("docker", "cp", cache+":/marker", "-").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "kept") {
			t.Fatalf("%s: the data inside cache is gone: %v %s", when, err, out)
		}
	}

	// The app expects another port: nothing starts, nothing is replaced, and it says what to do.
	expect(want)
	typed(t, key("y\n"))
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(root, filepath.Base(root), parts)) })
	t.Logf("other port:\n%s", out)
	kept("other port")
	if state(cache) != "exited" || state(helper) != "exited" {
		t.Errorf("other port: nothing should start: cache %s, helperdb %s", state(cache), state(helper))
	}
	for _, s := range []string{"cache already exists on port " + strconv.Itoa(have), "--force-recreate cache", "recreating it deletes that"} {
		if !strings.Contains(out, s) {
			t.Errorf("other port: missing %q", s)
		}
	}

	// The app expects the container's port: both start, both are named, both stop after.
	expect(have)
	q := typed(t, key("y\n"))
	var started []startedSvc
	out = testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
	t.Logf("same port:\n%s", out)
	if len(q.asked) != 1 || !strings.Contains(q.asked[0], "cache") || !strings.Contains(q.asked[0], "helperdb") {
		t.Errorf("same port: one question naming both: %q", q.asked)
	}
	kept("same port")
	if state(cache) != "running" || state(helper) != "running" || !listening("127.0.0.1:"+strconv.Itoa(have)) {
		t.Errorf("same port: both run: cache %s, helperdb %s", state(cache), state(helper))
	}
	stopServices(started)
	if state(cache) != "exited" || state(helper) != "exited" {
		t.Errorf("same port: both stopped after, since this run started both: cache %s, helperdb %s", state(cache), state(helper))
	}

	// helperdb was already running: it is left running.
	dc("start", "helperdb")
	typed(t, key("y\n"))
	out = testkit.CaptureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
	stopServices(started)
	kept("helperdb running before")
	if state(cache) != "exited" || state(helper) != "running" {
		t.Errorf("helperdb running before: cache %s (want exited), helperdb %s (want running):\n%s", state(cache), state(helper), out)
	}
}

// realCompose writes a project whose api part needs redis on port app, with this compose file,
// and removes its containers and volumes at the end (CI only).
func realCompose(t *testing.T, name, compose string, app int) (root string, parts []*upPart, dc func(args ...string) string) {
	root = filepath.Join(t.TempDir(), name+"-"+strconv.Itoa(app))
	os.MkdirAll(filepath.Join(root, "api"), 0o755)
	file := filepath.Join(root, "docker-compose.yml")
	os.WriteFile(file, []byte(compose), 0o644)
	os.WriteFile(filepath.Join(root, "api", "package.json"), []byte(`{"name":"api"}`), 0o644)
	os.WriteFile(filepath.Join(root, "api", ".env"), []byte("REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(app)+"\n"), 0o644)
	parts = []*upPart{{Part: &Part{Name: "api", Folder: "api", Run: "node a.js"}, kind: "node", dir: filepath.Join(root, "api"), root: root}}
	dc = func(args ...string) string {
		t.Helper()
		out, err := exec.Command("docker", append([]string{"compose", "-f", file}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker compose %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	t.Cleanup(func() { exec.Command("docker", "compose", "-f", file, "down", "-v").Run() })
	return root, parts, dc
}

// Ctrl+C in a real terminal while unbotch up is starting services: while it waits for one to be
// ready, and while docker compose itself is still working with only some started. Either way,
// what this run started is stopped.
func TestRealCtrlCWhileStartingServices(t *testing.T) {
	realDocker(t)
	if !has("script") || !has("node") {
		t.Skip("needs script and node")
	}
	never := "    healthcheck:\n      test: [\"CMD\", \"false\"]\n      interval: 1s\n      retries: 1000\n"
	for _, c := range []struct{ name, compose, waitFor string }{
		{"waiting for a service", "services:\n  helperdb:\n    image: alpine:3.20\n    command: [\"sleep\", \"infinity\"]\n" +
			"  cache:\n    image: redis:7\n    ports:\n      - \"APP:6379\"\n" + never + "    depends_on:\n      - helperdb\n",
			"waiting for cache to accept commands"},
		{"compose still working", "services:\n  helperdb:\n    image: redis:7\n" + never +
			"  cache:\n    image: redis:7\n    ports:\n      - \"APP:6379\"\n    depends_on:\n      helperdb:\n        condition: service_healthy\n",
			""},
	} {
		t.Run(c.name, func(t *testing.T) {
			app := testkit.FreePort(t)
			root, _, dc := realCompose(t, "ctrlc", strings.ReplaceAll(c.compose, "APP", strconv.Itoa(app)), app)
			runmd := "# ctrlc\n\n## api\n- folder: api\n- run: node a.js\n- needs: redis:" + strconv.Itoa(app) + "\n"
			os.WriteFile(filepath.Join(root, "RUN.md"), []byte(runmd), 0o644)
			os.WriteFile(filepath.Join(root, "api", "a.js"), []byte("setInterval(() => {}, 1000)\n"), 0o644)
			cfg := t.TempDir()
			t.Setenv("UNBOTCH_CONFIG_DIR", cfg)
			if err := trust(root, planHash(runmd)); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("script", "-qec", testkit.Bin()+" up", "/dev/null")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "UNBOTCH_CONFIG_DIR="+cfg)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			stdin, _ := cmd.StdinPipe()
			var out tail
			cmd.Stdout, cmd.Stderr = &out, &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
			waitOut(t, &out, "Start Redis with the project's compose file")
			stdin.Write([]byte("y\n"))
			if c.waitFor != "" {
				waitOut(t, &out, c.waitFor)
			} else {
				for i := 0; !strings.Contains(dc("ps", "--format", "{{.Service}} {{.State}}"), "helperdb running"); i++ {
					if i > 120 {
						t.Fatal("helperdb never started")
					}
					time.Sleep(time.Second)
				}
				time.Sleep(2 * time.Second) // compose is now waiting for helperdb to be healthy
			}
			stdin.Write([]byte{3}) // Ctrl+C, typed at the terminal
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case <-done:
			case <-time.After(90 * time.Second):
				t.Fatal("unbotch up didn't end after Ctrl+C")
			}
			b, _ := out.snapshot()
			t.Logf("the terminal showed:\n%s", b)
			if ps := dc("ps", "-a", "--format", "{{.Service}} {{.State}}"); strings.Contains(ps, "running") {
				t.Errorf("started by this run, still running after Ctrl+C:\n%s", ps)
			}
		})
	}
}

// What unbotch up's checks say, followed as written where there's no warning beside it, must
// keep the existing container and what's inside it.
func TestRealAdviceKeepsExisting(t *testing.T) {
	realDocker(t)
	have, want := testkit.FreePort(t), testkit.FreePort(t)
	root, parts, dc := realCompose(t, "advice", testkit.KeepCompose(have), want)
	dc("up", "-d")
	cache := dc("ps", "-a", "-q", "cache")
	dc("exec", "cache", "sh", "-c", "echo kept > /marker")
	dc("stop")
	withInput(t, "")
	out := testkit.CaptureStderr(t, func() { checkPart(parts[0], parts, map[int]string{}) })
	t.Logf("the checks said:\n%s", out)
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		near := strings.Join(lines[i:min(i+3, len(lines))], "\n")
		if strings.Contains(near, "Warning") || strings.Contains(near, "already exists") {
			continue // the user is told what it costs
		}
		if m := regexp.MustCompile(`add this line to (\S+) \(the \.env beside \S+\): (\w+=\d+)`).FindStringSubmatch(l); m != nil {
			f, _ := os.OpenFile(filepath.Join(root, m[1]), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			f.WriteString(m[2] + "\n")
			f.Close()
		}
		for _, c := range regexp.MustCompile(`docker compose[^()\n]*?(?:\s\(in |$)`).FindAllString(l, -1) {
			c = strings.TrimSuffix(strings.TrimSpace(c), " (in")
			t.Logf("following: %s", c)
			sh := exec.Command("sh", "-c", c)
			sh.Dir = root
			sh.CombinedOutput()
		}
	}
	if id := dc("ps", "-a", "-q", "cache"); id != cache {
		t.Fatalf("following the advice replaced cache (%s, was %s)", id, cache)
	}
	if b, err := exec.Command("docker", "cp", cache+":/marker", "-").CombinedOutput(); err != nil || !strings.Contains(string(b), "kept") {
		t.Fatalf("following the advice lost the data inside cache: %v %s", err, b)
	}
}

// A service listening on another port inside its container is asked on that port; a dependency
// the app doesn't use holds nothing up.
func TestRealReadyOnTheContainersOwnPort(t *testing.T) {
	realDocker(t)
	app := testkit.FreePort(t)
	_, parts, _ := realCompose(t, "ownport", portCompose(app), app)
	root := parts[0].root
	typed(t, key("y\n"))
	start := time.Now()
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(root, filepath.Base(root), parts)) })
	t.Logf("after %s:\n%s", time.Since(start).Round(time.Second), out)
	if time.Since(start) > 45*time.Second || !strings.Contains(out, "cache is ready") || strings.Contains(out, "isn't ready") {
		t.Errorf("cache should be ready quickly, asked on 7000, with helperdb not waited on")
	}
}

// Real Compose warns on stderr about the obsolete "version:" line, for every command. With no
// containers yet, the service must start.
func TestRealComposeVersionLine(t *testing.T) {
	realDocker(t)
	app := testkit.FreePort(t)
	_, parts, dc := realCompose(t, "version", "version: '3'\n"+testkit.KeepCompose(app), app)
	root := parts[0].root
	typed(t, key("y\n"))
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(root, filepath.Base(root), parts)) })
	t.Logf("%s", out)
	if strings.Contains(out, "already exists") || !strings.Contains(out, "cache is ready") {
		t.Errorf("nothing existed, so cache should start")
	}
	if ps := dc("ps", "-a", "--format", "{{.Service}} {{.State}}"); !strings.Contains(ps, "cache exited") {
		t.Errorf("started, then stopped at the end:\n%s", ps)
	}
}
