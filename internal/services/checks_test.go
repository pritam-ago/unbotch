package services

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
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
	parts := upkit.ShopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(testkit.FreePort(t))+"/x\n",
		map[string]string{"docker-compose.yml": "services:\n  mongo:\n    image: mongo:4.2\n    ports:\n      - \"${MONGO_PORT:-27017}:27017\"\n"})
	upkit.Typed(t, upkit.Key("y\n"))
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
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
	parts := upkit.ShopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(port)+"/x\n",
		map[string]string{"docker-compose.yml": "services:\n  mongo:\n    image: mongo:4.2\n    ports:\n      - \"${MONGO_PORT:-27017}:27017\"\n"})
	upkit.Typed(t, upkit.Key("y\n"))
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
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
	parts := upkit.ShopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(port)+"/x\n",
		map[string]string{"docker-compose.yml": "services:\n  mongo:\n    image: mongo:4.2\n    ports:\n      - \"${MONGO_PORT:-27017}:27017\"\n"})
	upkit.Typed(t, upkit.Key("y\n"))
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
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
			parts := upkit.ShopParts(t, "MONGODB_URI=mongodb://admin:hunter2@127.0.0.1:"+strconv.Itoa(port)+"/x\n", nil)
			upkit.Typed(t, upkit.Key("y\n"))
			out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
			if !strings.Contains(out, c.want) || strings.Contains(out, "refuses the login") || strings.Contains(out, "docker volume rm") {
				t.Errorf("want %q, and no wrong login, no advice to delete data:\n%s", c.want, out)
			}
			if strings.Contains(out+testkit.DockerCalls(t, state), "hunter2") {
				t.Errorf("the password is shown:\n%s", out)
			}
		})
	}
}

// The first setup answers, then the container stops: it isn't ready, and its log says why.
func TestStoppedAfterItAnswered(t *testing.T) {
	state := fakeDocker(t)
	old := serviceWait
	serviceWait = 4 * time.Second
	defer func() { serviceWait = old }()
	os.WriteFile(filepath.Join(state, "stopsearly"), nil, 0o644)
	port := testkit.FreePort(t)
	listenOnceStarted(t, state, port)
	parts := upkit.ShopParts(t, "MONGODB_URI=mongodb://admin:hunter2@127.0.0.1:"+strconv.Itoa(port)+"/x\n", nil)
	upkit.Typed(t, upkit.Key("y\n"))
	start := time.Now()
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
	if !strings.Contains(out, "stopped with exit 14") || strings.Contains(out, "is ready") || strings.Contains(out, "couldn't check the login") {
		t.Errorf("it stopped, so it isn't ready:\n%s", out)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("kept asking a stopped container for %s", took)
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
		if got := DockerDown(); !strings.Contains(got, c.want) {
			t.Errorf("Docker said %q: got %q, want %q", c.said, got, c.want)
		}
	}
}

// Docker never answers: at the limit nothing of it is left, and it never ran in the project's
// folder, which Windows couldn't delete then.
func TestDockerThatNeverAnswers(t *testing.T) {
	state := fakeDocker(t)
	os.WriteFile(filepath.Join(state, "infohangs"), nil, 0o644)
	project := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	os.Chdir(project)
	defer os.Chdir(wd)
	start := time.Now()
	_, err = checks.DockerWithin(context.Background(), 3*time.Second, nil, "info")
	if took := time.Since(start); err == nil || took > 20*time.Second {
		t.Errorf("a limit of 3s, but it took %s: %v", took, err)
	}
	pid, folder := heldByDocker(t, state)
	if a, err := os.Stat(folder); err != nil {
		t.Error(err)
	} else if b, _ := os.Stat(project); os.SameFile(a, b) {
		t.Error("docker info ran in the project's folder")
	}
	mustEnd(t, pid)
}

// Docker ends well, but something it started goes on and holds its output: that is stopped too,
// and it's no success.
func TestDockerThatLeavesAProcess(t *testing.T) {
	state := fakeDocker(t)
	os.WriteFile(filepath.Join(state, "infoleaves"), nil, 0o644)
	out, err := checks.DockerWithin(context.Background(), 30*time.Second, nil, "info")
	if !errors.Is(err, exec.ErrWaitDelay) || out != "27.3.1" {
		t.Errorf("got %q and %v, want what docker said and %v", out, err, exec.ErrWaitDelay)
	}
	pid, _ := heldByDocker(t, state)
	mustEnd(t, pid)
	if got, want := DockerDown(), "I couldn't ask Docker: docker info ended, but something it had started did not"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	pid, _ = heldByDocker(t, state)
	mustEnd(t, pid)
}

// heldByDocker is the process the fake docker started, and the folder it runs in.
func heldByDocker(t *testing.T, state string) (int, string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(state, "held"))
	if err != nil {
		t.Fatal(err)
	}
	pid, folder, _ := strings.Cut(string(b), " ")
	n, _ := strconv.Atoi(pid)
	return n, folder
}

// mustEnd fails the test, and stops pid, when pid doesn't end by itself.
func mustEnd(t *testing.T, pid int) {
	t.Helper()
	name := "?"
	for i := 0; i < 50 && name != ""; i++ { // a killed process takes a moment to go
		time.Sleep(100 * time.Millisecond)
		_, names := checks.ProcTreeNames(pid)
		name = names[pid]
	}
	if name != "" {
		t.Errorf("%s, which docker had started, still runs", name)
		checks.StopTree(pid)
	}
}

// What the user reads then is that Docker didn't answer, not that it isn't running.
func TestDockerDownWhenItNeverAnswers(t *testing.T) {
	state := fakeDocker(t)
	old := dockerAnswers
	dockerAnswers = 3 * time.Second
	defer func() { dockerAnswers = old }()
	os.WriteFile(filepath.Join(state, "infohangs"), nil, 0o644)
	if got, want := DockerDown(), "I couldn't ask Docker: docker info didn't answer within 3s"; got != want {
		t.Errorf("got %q, want %q", got, want)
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
	parts := upkit.ShopParts(t, "MONGODB_URI=mongodb://127.0.0.1:"+strconv.Itoa(port)+"/x\n",
		map[string]string{"docker-compose.yml": "services:\n  mongo:\n    image: mongo:7\n    ports:\n      - \"" + strconv.Itoa(port) + ":27017\"\n"})
	os.WriteFile(filepath.Join(state, "containers", "shop-mongo-1.port"), []byte(strconv.Itoa(port)), 0o644)
	os.WriteFile(filepath.Join(state, "containers", "shop-mongo-1.target"), []byte("27017"), 0o644)
	upkit.Typed(t, upkit.Key("y\n"))
	out := testkit.CaptureStderr(t, func() { StopServices(startServices(parts[0].Root, "shop", parts)) })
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
