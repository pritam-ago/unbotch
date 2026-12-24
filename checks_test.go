package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

// Every check has three answers: yes, no, and "couldn't check". The third must never be told
// as a no, or as a cause.

// mongo:4.2 has no mongosh, only the old mongo shell: unbotch asks that one instead.
func TestReadyWithTheOlderTool(t *testing.T) {
	state := fakeDocker(t)
	old := serviceWait
	serviceWait = 4 * time.Second
	defer func() { serviceWait = old }()
	os.WriteFile(filepath.Join(state, "missing"), []byte("mongosh"), 0o644)
	parts := shopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(testkit.FreePort(t))+"/x\n",
		map[string]string{"docker-compose.yml": "services:\n  mongo:\n    image: mongo:4.2\n    ports:\n      - \"${MONGO_PORT:-27017}:27017\"\n"})
	typed(t, key("y\n"))
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if !strings.Contains(out, "mongo is ready") || strings.Contains(out, "isn't ready") {
		t.Errorf("the old mongo shell answers, so it's ready:\n%s", out)
	}
	if !strings.Contains(testkit.DockerCalls(t, state), " mongo --quiet") {
		t.Errorf("it should ask the old shell:\n%s", testkit.DockerCalls(t, state))
	}
}

// No tool at all in the image: the port is all that's left to try. If it answers, that's
// ready, and unbotch says how little it could check.
func TestReadyByThePortWhenNoTool(t *testing.T) {
	state := fakeDocker(t)
	old := serviceWait
	serviceWait = 4 * time.Second
	defer func() { serviceWait = old }()
	os.WriteFile(filepath.Join(state, "missing"), []byte("mongosh mongo"), 0o644)
	port := testkit.FreePort(t)
	listenOnceStarted(t, state, port)
	parts := shopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(port)+"/x\n",
		map[string]string{"docker-compose.yml": "services:\n  mongo:\n    image: mongo:4.2\n    ports:\n      - \"${MONGO_PORT:-27017}:27017\"\n"})
	typed(t, key("y\n"))
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if !strings.Contains(out, "mongo answers on port "+strconv.Itoa(port)) || !strings.Contains(out, "no mongosh or mongo") ||
		strings.Contains(out, "isn't ready") {
		t.Errorf("ready by its port, and saying that's all it could check:\n%s", out)
	}
}

// No tool and nothing on the port: say both, not just "isn't ready".
func TestNotReadyWhenNoToolAndNoPort(t *testing.T) {
	state := fakeDocker(t)
	old := serviceWait
	serviceWait = 3 * time.Second
	defer func() { serviceWait = old }()
	os.WriteFile(filepath.Join(state, "missing"), []byte("mongosh mongo"), 0o644)
	port := testkit.FreePort(t)
	parts := shopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(port)+"/x\n",
		map[string]string{"docker-compose.yml": "services:\n  mongo:\n    image: mongo:4.2\n    ports:\n      - \"${MONGO_PORT:-27017}:27017\"\n"})
	typed(t, key("y\n"))
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if !strings.Contains(out, "mongo doesn't answer on port "+strconv.Itoa(port)) || !strings.Contains(out, "no mongosh or mongo") {
		t.Errorf("what was tried, and why only the port:\n%s", out)
	}
}

// The login check can't run, or fails for a reason that isn't the login: "couldn't check",
// never "refuses the login details".
func TestLoginCouldntCheck(t *testing.T) {
	for _, c := range []struct{ name, file, content, want string }{
		{"no shell in the image", "missing", "mongosh mongo", "couldn't check the login details: its image has no mongosh or mongo"},
		{"another error", "loginerror", "", "couldn't check the login details: MongoServerSelectionError: connect ECONNREFUSED"},
	} {
		t.Run(c.name, func(t *testing.T) {
			state := fakeDocker(t)
			old, oldTries := serviceWait, loginTries
			serviceWait, loginTries = 4*time.Second, 1
			defer func() { serviceWait, loginTries = old, oldTries }()
			os.WriteFile(filepath.Join(state, c.file), []byte(c.content), 0o644)
			port := testkit.FreePort(t)
			listenOnceStarted(t, state, port)
			parts := shopParts(t, "MONGODB_URI=mongodb://admin:hunter2@127.0.0.1:"+strconv.Itoa(port)+"/x\n", nil)
			typed(t, key("y\n"))
			out := testkit.CaptureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
			if !strings.Contains(out, c.want) || strings.Contains(out, "refuses the login") || strings.Contains(out, "docker volume rm") {
				t.Errorf("want %q, and no wrong login, no advice to delete data:\n%s", c.want, out)
			}
			if strings.Contains(out+testkit.DockerCalls(t, state), "hunter2") {
				t.Errorf("the password is shown:\n%s", out)
			}
		})
	}
}

// Docker answers with an error that isn't "not running": say what it said.
func TestDockerDownOnlyWhenItIs(t *testing.T) {
	state := fakeDocker(t)
	for _, c := range []struct{ said, want string }{
		{"permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock", "this user isn't allowed to use Docker"},
		{"Error response from daemon: something unusual", "I couldn't ask Docker: Error response from daemon: something unusual"},
		{"Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?", "Docker isn't running"},
	} {
		os.WriteFile(filepath.Join(state, "infofail"), []byte(c.said), 0o644)
		if got := dockerDown(); !strings.Contains(got, c.want) {
			t.Errorf("Docker said %q: got %q, want %q", c.said, got, c.want)
		}
	}
}

// Looking a name up again: "doesn't resolve" only when the answer is that it doesn't exist.
func TestLookupAgainThreeAnswers(t *testing.T) {
	old := lookupHost
	defer func() { lookupHost = old }()
	testkit.InDir(t, t.TempDir())
	for _, c := range []struct {
		name string
		err  error
		want string
		not  string
	}{
		{"it exists now", nil, "resolves now", "doesn't resolve"},
		{"it doesn't exist", &net.DNSError{Err: "no such host", Name: "db.example.test", IsNotFound: true}, "doesn't resolve on this machine either", "couldn't look it up"},
		{"no answer", &net.DNSError{Err: "i/o timeout", Name: "db.example.test", IsTimeout: true}, "I couldn't look it up here either", "doesn't resolve"},
	} {
		t.Run(c.name, func(t *testing.T) {
			lookupHost = func(context.Context, string) ([]string, error) { return []string{"10.0.0.1"}, c.err }
			if c.err != nil {
				lookupHost = func(context.Context, string) ([]string, error) { return nil, c.err }
			}
			d := netRules(&Target{}, &Result{out: "Error: getaddrinfo ENOTFOUND db.example.test\n"})
			s := diagText(d)
			if !strings.Contains(s, c.want) || strings.Contains(s, c.not) {
				t.Errorf("want %q, not %q:\n%s", c.want, c.not, s)
			}
		})
	}
}

// When the tool that finds a port's owner can't run, unbotch doesn't know who has the port:
// it mustn't say that nobody does.
func TestPortOwnerCouldntCheck(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("on Linux the owner comes from /proc, not a tool")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	t.Setenv("PATH", t.TempDir()) // no netstat, no lsof
	d := explainPort(l.Addr().(*net.TCPAddr).Port, nil)
	s := diagText(d)
	if strings.Contains(s, "no process is listening") || !strings.Contains(s, "couldn't find out which program has it") {
		t.Errorf("unknown owner told as no owner:\n%s", s)
	}
}

// Whether a compose service was already running decides what Ctrl+C stops. If Docker can't
// say, it's treated as already running, and left running.
func TestUnknownBeforeIsLeftRunning(t *testing.T) {
	state := fakeDocker(t)
	old := serviceWait
	serviceWait = 2 * time.Second
	defer func() { serviceWait = old }()
	os.MkdirAll(filepath.Join(state, "containers"), 0o755)
	os.WriteFile(filepath.Join(state, "containers", "shop-mongo-1"), []byte("running 0"), 0o644)
	os.WriteFile(filepath.Join(state, "containers", "shop-mongo-1.port"), []byte("0"), 0o644)
	os.WriteFile(filepath.Join(state, "psfail"), []byte("2"), 0o644)
	port := testkit.FreePort(t)
	parts := shopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(port)+"/x\n",
		map[string]string{"docker-compose.yml": "services:\n  mongo:\n    image: mongo:7\n    ports:\n      - \"" + strconv.Itoa(port) + ":27017\"\n"})
	os.WriteFile(filepath.Join(state, "containers", "shop-mongo-1.port"), []byte(strconv.Itoa(port)), 0o644)
	os.WriteFile(filepath.Join(state, "containers", "shop-mongo-1.target"), []byte("27017"), 0o644)
	typed(t, key("y\n"))
	out := testkit.CaptureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	if strings.Contains(testkit.DockerCalls(t, state), "stop") {
		t.Errorf("it may have been running before: never stopped:\n%s\n%s", out, testkit.DockerCalls(t, state))
	}
	if !strings.Contains(out, "couldn't check whether mongo was already running") {
		t.Errorf("say it couldn't check:\n%s", out)
	}
}

var _ = errors.New

// listenOnceStarted answers on port once the fake docker has started something, as the
// service's published port would.
func listenOnceStarted(t *testing.T, state string, port int) {
	done := make(chan struct{})
	t.Cleanup(func() { <-done })
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			if b, _ := os.ReadFile(filepath.Join(state, "calls.log")); strings.Contains(string(b), "up -d") || strings.Contains(string(b), "run -d") {
				l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
				if err == nil {
					t.Cleanup(func() { l.Close() })
				}
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
}
