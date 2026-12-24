package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Task 10: unbotch up on two small projects in testdata, in the situations that go wrong.

// copyProject copies testdata/name to a temp folder, writes its RUN.md from RUN.md.tmpl with
// vars filled in, and trusts it, as if the user had said yes once.
func copyProject(t *testing.T, name string, vars map[string]string) string {
	dst := t.TempDir()
	src := filepath.Join("testdata", name)
	filepath.WalkDir(src, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || e.Name() == "RUN.md.tmpl" {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		b, _ := os.ReadFile(p)
		os.MkdirAll(filepath.Join(dst, filepath.Dir(rel)), 0o755)
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	b, err := os.ReadFile(filepath.Join(src, "RUN.md.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	runmd := string(b)
	for k, v := range vars {
		runmd = strings.ReplaceAll(runmd, "{{"+k+"}}", v)
	}
	for _, m := range regexpAll(`\{\{\w+\}\}\n?`, runmd) {
		runmd = strings.Replace(runmd, m, "", 1)
	}
	os.WriteFile(filepath.Join(dst, "RUN.md"), []byte(runmd), 0o644)
	if os.Getenv("UNBOTCH_CONFIG_DIR") == "" || !strings.HasPrefix(os.Getenv("UNBOTCH_CONFIG_DIR"), os.TempDir()) {
		t.Setenv("UNBOTCH_CONFIG_DIR", t.TempDir())
	}
	if err := trust(dst, planHash(runmd)); err != nil {
		t.Fatal(err)
	}
	return dst
}

func regexpAll(re, s string) []string { return regexp.MustCompile(re).FindAllString(s, -1) }

// goProject copies the Go project with fresh ports. extra fills its {{API_ENV}} and {{WORKER_ENV}} slots.
func goProject(t *testing.T, extra map[string]string) (dir string, api, web int) {
	if !has("go") {
		t.Skip("go not installed")
	}
	api, web = testkit.FreePorts(t)
	vars := map[string]string{"API": strconv.Itoa(api), "WEB": strconv.Itoa(web)}
	for k, v := range extra {
		vars[k] = v
	}
	return copyProject(t, "goservices", vars), api, web
}

// noneLeft waits up to 10s for the tree's processes and the ports to be gone; it says what's left.
func noneLeft(tree map[int]bool, ports ...int) []string {
	var left []string
	for i := 0; i < 100; i++ {
		left = nil
		for pid := range tree {
			if testkit.Alive(pid) {
				left = append(left, "PID "+strconv.Itoa(pid))
			}
		}
		for _, p := range ports {
			if listening("127.0.0.1:" + strconv.Itoa(p)) {
				left = append(left, "port "+strconv.Itoa(p))
			}
		}
		if left == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return left
}

// stopUp interrupts unbotch up like Ctrl+C, and says what's left behind.
func stopUp(t *testing.T, up interface {
	Wait() error
}, pid int, ports ...int) []string {
	time.Sleep(time.Second) // let late children start, so they're in the snapshot
	tree := procTree(pid)
	if err := testkit.Interrupt(pid); err != nil {
		t.Skip("can't send Ctrl+C here: ", err)
	}
	up.Wait()
	return noneLeft(tree, ports...)
}

func TestProveCleanStart(t *testing.T) {
	dir, api, web := goProject(t, nil)
	up, out := startUpUntil(t, dir, testkit.NewGroup(), "web        ready")
	text := waitOut(t, out, "api    | api serving", "worker | worker running", "web    | web serving") // labels line up
	if strings.Index(text, "api        ready") > strings.Index(text, "worker     run") {
		t.Errorf("worker started before api was ready:\n%s", text)
	}
	if left := stopUp(t, up, up.Process.Pid, api, web); left != nil {
		t.Errorf("left behind: %v", left)
	}
}

func TestProvePortInUse(t *testing.T) {
	dir, api, web := goProject(t, nil)
	holder := listenOn(t, api)
	up, out := startUpUntil(t, dir, testkit.NewGroup(), "web        skipped")
	text := waitOut(t, out, "port "+strconv.Itoa(api)+" is busy", "api stopped, so worker isn't started")
	if strings.Contains(text, "api        run") {
		t.Errorf("api ran on a busy port:\n%s", text)
	}
	up.Wait()
	holder.Close()
	if left := noneLeft(map[int]bool{}, web); left != nil || up.ProcessState.ExitCode() == 0 {
		t.Errorf("exit %d, left behind %v", up.ProcessState.ExitCode(), left)
	}
}

func TestProveMissingEnv(t *testing.T) {
	dir, api, web := goProject(t, map[string]string{"API_ENV": "- env: NEED_TOKEN=1\n"})
	os.WriteFile(filepath.Join(dir, "api", ".env.example"), []byte("API_TOKEN=changeme\n"), 0o644)
	up, out := startUpUntil(t, dir, testkit.NewGroup(), "api        stopped")
	text := waitOut(t, out, "no .env", "API_TOKEN isn't set", ".env.example", "api stopped, so web isn't started")
	if !strings.Contains(text, "API_TOKEN") || existsIn(dir, "api", ".env") {
		t.Errorf("without anyone to say yes, .env isn't created, and the crash is explained:\n%s", text)
	}
	up.Wait()
	if left := noneLeft(map[int]bool{}, api, web); left != nil {
		t.Errorf("left behind: %v", left)
	}
}

func TestProveCrashDuringStart(t *testing.T) {
	dir, api, web := goProject(t, map[string]string{"WORKER_ENV": "- env: CRASH=1\n"})
	up, out := startUpUntil(t, dir, testkit.NewGroup(), "worker     stopped")
	text := waitOut(t, out, "web        ready", "the queue name is missing")
	if !strings.Contains(text, "The other parts keep running") || !listening("127.0.0.1:"+strconv.Itoa(api)) {
		t.Errorf("api and web should keep running:\n%s", text)
	}
	if left := stopUp(t, up, up.Process.Pid, api, web); left != nil {
		t.Errorf("left behind: %v", left)
	}
}

func TestProveSlowDependency(t *testing.T) {
	t.Run("ready in time", func(t *testing.T) {
		dir, api, web := goProject(t, map[string]string{"API_ENV": "- env: DELAY=4s\n"})
		up, out := startUpUntil(t, dir, testkit.NewGroup(), "web        ready")
		text, _ := out.snapshot()
		if s := string(text); strings.Index(s, "api        ready") > strings.Index(s, "web        run") {
			t.Errorf("web didn't wait for api:\n%s", s)
		}
		if left := stopUp(t, up, up.Process.Pid, api, web); left != nil {
			t.Errorf("left behind: %v", left)
		}
	})
	t.Run("not ready within the limit", func(t *testing.T) {
		t.Setenv("UNBOTCH_WAIT_LIMIT", "2s")
		dir, api, web := goProject(t, map[string]string{"API_ENV": "- env: DELAY=10s\n"})
		up, out := startUpUntil(t, dir, testkit.NewGroup(), "web        ready")
		text := waitOut(t, out, "api still isn't ready after 2s (port "+strconv.Itoa(api)+" doesn't answer). Starting web anyway")
		if ready := strings.Index(text, "api        ready"); ready >= 0 && ready < strings.Index(text, "Starting web anyway") {
			t.Errorf("web should start before api is ready:\n%s", text)
		}
		if left := stopUp(t, up, up.Process.Pid, api, web); left != nil {
			t.Errorf("left behind: %v", left)
		}
	})
}

func TestProveTwoPartsOnePort(t *testing.T) {
	if !has("go") {
		t.Skip("go not installed")
	}
	p := testkit.FreePort(t)
	dir := copyProject(t, "goservices", map[string]string{"API": strconv.Itoa(p), "WEB": strconv.Itoa(p)})
	up, out := startUpUntil(t, dir, testkit.NewGroup(), "api        ready")
	text := waitOut(t, out, "api wants port "+strconv.Itoa(p)+" too")
	if strings.Contains(text, "web        run") {
		t.Errorf("web shouldn't run:\n%s", text)
	}
	if left := stopUp(t, up, up.Process.Pid, p); left != nil {
		t.Errorf("left behind: %v", left)
	}
}

// The Express + Vite project installs packages from npm, so it runs only when asked:
// UNBOTCH_TEST_NODE=1.
func expressVite(t *testing.T) (dir string, server, client int) {
	if os.Getenv("UNBOTCH_TEST_NODE") == "" || !has("npm") {
		t.Skip("set UNBOTCH_TEST_NODE=1 to run: it installs express and vite from npm")
	}
	server, client = testkit.FreePorts(t)
	return copyProject(t, "expressvite", map[string]string{"SERVER": strconv.Itoa(server), "CLIENT": strconv.Itoa(client)}), server, client
}

func TestProveExpressVite(t *testing.T) {
	dir, server, client := expressVite(t)
	up, out := startUpLong(t, dir, "client     ready")
	r, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/hello", client))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if !strings.Contains(string(b), "from express") {
		t.Errorf("the client's proxy should reach the server, got %q", b)
	}
	text, _ := out.snapshot()
	if s := string(text); strings.Index(s, "server     ready") > strings.Index(s, "client     run") {
		t.Errorf("client started before server was ready:\n%s", s)
	}
	if left := stopUp(t, up, up.Process.Pid, server, client); left != nil {
		t.Errorf("left behind: %v", left)
	}
}

// startUpLong is startUpUntil with time for npm install: 5 minutes.
func startUpLong(t *testing.T, dir, until string) (*exec.Cmd, *tail) {
	var out tail
	c := newUpCmd(dir, &out)
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stopTree(c.Process.Pid) })
	for i := 0; i < 3000; i++ {
		if b, _ := out.snapshot(); strings.Contains(string(b), until) {
			return c, &out
		}
		time.Sleep(100 * time.Millisecond)
	}
	b, _ := out.snapshot()
	t.Fatalf("no %q after 5 minutes:\n%s", until, b)
	return nil, nil
}

// Start and stop each project many times (UNBOTCH_SOAK=20), counting clean stops: no process
// and no port left behind.
func TestProveSoak(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("UNBOTCH_SOAK"))
	if n == 0 {
		t.Skip("set UNBOTCH_SOAK=20 to start and stop each project 20 times")
	}
	soak := func(t *testing.T, dir, last string, ports ...int) {
		clean := 0
		for i := 1; i <= n; i++ {
			var out tail
			c := newUpCmd(dir, &out)
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
			ready := false
			for j := 0; j < 3000 && !ready; j++ {
				b, _ := out.snapshot()
				ready = strings.Contains(string(b), last)
				time.Sleep(100 * time.Millisecond)
			}
			left := stopUp(t, c, c.Process.Pid, ports...)
			if ready && left == nil {
				clean++
			} else {
				b, _ := out.snapshot()
				t.Errorf("run %d: ready %v, left behind %v\n%s", i, ready, left, b)
				stopTree(c.Process.Pid)
			}
		}
		t.Logf("%d of %d starts and stops were clean: every part ready, then no process and no port left", clean, n)
	}
	t.Run("goservices", func(t *testing.T) {
		dir, api, web := goProject(t, nil)
		soak(t, dir, "web        ready", api, web)
	})
	t.Run("expressvite", func(t *testing.T) {
		dir, server, client := expressVite(t)
		soak(t, dir, "client     ready", server, client)
	})
}
