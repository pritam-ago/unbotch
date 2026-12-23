package main

// Real databases in real containers. Only in CI on Linux, where the runner has Docker:
// UNBOTCH_TEST_DOCKER=1 and CI must both be set, so this never runs on someone's own machine.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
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
	port = freeTestPort(t)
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
			out := captureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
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
			out = captureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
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
			out = captureStderr(t, func() { started = startServices(root, filepath.Base(root), parts) })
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
	c := exec.Command("script", "-qec", bin+" up", "/dev/null")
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
