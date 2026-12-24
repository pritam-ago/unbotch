package testkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakeDockerDir holds the fake docker, built once.
var fakeDockerDir = sync.OnceValues(func() (string, error) {
	dir := filepath.Join(kitDir, "fakedocker")
	return dir, buildFakeDocker(filepath.Join(dir, exeName("docker")))
})

// FakeDocker puts a fake docker first on PATH for this test, with its own state folder, and
// returns that folder. Nothing reaches a real Docker.
func FakeDocker(t *testing.T) string {
	t.Helper()
	dir, err := fakeDockerDir()
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DOCKER", state)
	if p, err := exec.LookPath("docker"); err != nil || filepath.Dir(p) != dir {
		t.Fatalf("the fake docker isn't the one found: %s %v", p, err)
	}
	return state
}

func DockerCalls(t *testing.T, state string) string {
	b, err := os.ReadFile(filepath.Join(state, "calls.log"))
	if err != nil {
		t.Fatalf("the fake docker was never called: %v", err)
	}
	return string(b)
}

// KeepCompose is the case seen on a real machine: cache has no volume and takes its port from
// ${CACHE_PORT:-have}; it depends on helperdb, which publishes nothing.
func KeepCompose(have int) string {
	return "services:\n" +
		"  helperdb:\n    image: alpine:3.20\n    command: [\"sleep\", \"infinity\"]\n" +
		"  cache:\n    image: redis:7\n    ports:\n      - \"${CACHE_PORT:-" + strconv.Itoa(have) + "}:6379\"\n    depends_on:\n      - helperdb\n"
}

// FakeExisting makes a compose container in the fake docker, as if made before.
func FakeExisting(state, name, st string, port, target int, data string) {
	c := filepath.Join(state, "containers", name)
	os.MkdirAll(filepath.Dir(c), 0o755)
	os.WriteFile(c, []byte(st), 0o644)
	os.WriteFile(c+".id", []byte("id-"+name), 0o644)
	if port > 0 {
		os.WriteFile(c+".port", []byte(strconv.Itoa(port)), 0o644)
		os.WriteFile(c+".target", []byte(strconv.Itoa(target)), 0o644)
	}
	if data != "" {
		os.WriteFile(c+".data", []byte(data), 0o644)
	}
}

func FakeRead(state, name string) string {
	b, _ := os.ReadFile(filepath.Join(state, "containers", name))
	return strings.TrimSpace(string(b))
}
