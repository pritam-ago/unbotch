package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// keepCompose is the case seen on a real machine: cache has no volume and takes its port from
// ${CACHE_PORT:-have}; it depends on helperdb, which publishes nothing.
func keepCompose(have int) string {
	return "services:\n" +
		"  helperdb:\n    image: alpine:3.20\n    command: [\"sleep\", \"infinity\"]\n" +
		"  cache:\n    image: redis:7\n    ports:\n      - \"${CACHE_PORT:-" + strconv.Itoa(have) + "}:6379\"\n    depends_on:\n      - helperdb\n"
}

// fakeExisting makes a compose container in the fake docker, as if made before.
func fakeExisting(state, name, st string, port, target int, data string) {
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

func fakeRead(state, name string) string {
	b, _ := os.ReadFile(filepath.Join(state, "containers", name))
	return strings.TrimSpace(string(b))
}

// The app expects another port than the existing, stopped cache container has. Starting it as it
// is wouldn't work, and recreating it loses what's inside: unbotch does neither, says why, and
// gives the two ways out.
func TestComposeKeepsExistingOnOtherPort(t *testing.T) {
	state := fakeDocker(t)
	have, want := freeTestPort(t), freeTestPort(t)
	parts := shopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(want)+"\n", map[string]string{"docker-compose.yml": keepCompose(have)})
	project := filepath.Base(parts[0].root)
	cache, helper := project+"-cache-1", project+"-helperdb-1"
	fakeExisting(state, cache, "exited 0", have, 6379, "kept")
	fakeExisting(state, helper, "exited 0", 0, 0, "")
	typed(t, key("y\n"))
	out := captureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	calls := dockerCalls(t, state)
	if strings.Contains(calls, "RECREATE") || fakeRead(state, cache+".data") != "kept" || fakeRead(state, cache+".id") != "id-"+cache {
		t.Errorf("the existing container was replaced, and its data lost:\n%s\n%s", calls, out)
	}
	if strings.Contains(calls, " up ") || fakeRead(state, cache) != "exited 0" || fakeRead(state, helper) != "exited 0" {
		t.Errorf("nothing starts: cache can't work as it is, and helperdb is only there for it:\n%s", calls)
	}
	h, w := strconv.Itoa(have), strconv.Itoa(want)
	for _, s := range []string{
		"cache already exists on port " + h + ", but the app expects " + w,
		"api/.env:1 REDIS_URL", "use port " + h,
		"add this line to .env (the .env beside docker-compose.yml): CACHE_PORT=" + w,
		"docker compose -f " + filepath.Join(parts[0].root, "docker-compose.yml") + " up -d --force-recreate cache",
		"cache has no volume: everything it stores is inside the container, and recreating it deletes that",
	} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q:\n%s", s, out)
		}
	}
}

// Everything that will start is named in the question, depends_on included; nothing is replaced;
// at the end, what this run started is stopped and what was already running is left alone.
func TestComposeStartsWithDependencies(t *testing.T) {
	for _, helperRunning := range []bool{false, true} {
		t.Run("helperdb running "+strconv.FormatBool(helperRunning), func(t *testing.T) {
			state := fakeDocker(t)
			have := freeTestPort(t)
			parts := shopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(have)+"\n", map[string]string{"docker-compose.yml": keepCompose(have)})
			project := filepath.Base(parts[0].root)
			cache, helper := project+"-cache-1", project+"-helperdb-1"
			fakeExisting(state, cache, "exited 0", have, 6379, "kept")
			fakeExisting(state, helper, map[bool]string{true: "running 0", false: "exited 0"}[helperRunning], 0, 0, "")
			q := typed(t, key("y\n"))
			var started []startedSvc
			out := captureStderr(t, func() { started = startServices(parts[0].root, "shop", parts) })
			if len(q.asked) != 1 || !strings.Contains(q.asked[0], "cache") || !strings.Contains(q.asked[0], "helperdb") {
				t.Errorf("one question naming everything that starts: %q", q.asked)
			}
			calls := dockerCalls(t, state)
			if !strings.Contains(calls, "up -d --no-recreate") || strings.Contains(calls, "RECREATE") || fakeRead(state, cache+".data") != "kept" {
				t.Errorf("started as it is, never replaced:\n%s\n%s", calls, out)
			}
			if fakeRead(state, cache) != "running 0" || fakeRead(state, helper) != "running 0" {
				t.Errorf("both run:\n%s", calls)
			}
			stopServices(started)
			if fakeRead(state, cache) != "exited 0" {
				t.Errorf("cache, started by this run, is stopped:\n%s", dockerCalls(t, state))
			}
			if want := map[bool]string{true: "running 0", false: "exited 0"}[helperRunning]; fakeRead(state, helper) != want {
				t.Errorf("helperdb should be %q after the run, is %q:\n%s", want, fakeRead(state, helper), dockerCalls(t, state))
			}
			if c := dockerCalls(t, state); strings.Contains(c, " rm") || strings.Contains(c, "down") {
				t.Errorf("nothing removed:\n%s", c)
			}
		})
	}
}

// depends_on is read wherever it is in a service, after ports too.
func TestComposeDependsOnAfterPorts(t *testing.T) {
	root := setup(t, map[string]string{"docker-compose.yml": keepCompose(6379)})
	svcs := readCompose(filepath.Join(root, "docker-compose.yml"))
	if len(svcs) != 2 || svcs[1].Name != "cache" || len(svcs[1].DependsOn) != 1 || svcs[1].DependsOn[0] != "helperdb" || len(svcs[1].Ports) != 1 {
		t.Errorf("cache depends on helperdb: %+v", svcs)
	}
}

// Two services of one kind: the one that publishes the app's port meets the need, not the first.
func TestComposeForPrefersThePublishedPort(t *testing.T) {
	root := setup(t, map[string]string{"docker-compose.yml": "services:\n" +
		"  queue:\n    image: redis:7\n" +
		"  testcache:\n    image: redis:7\n    ports:\n      - \"6390:6379\"\n" +
		"  cache:\n    image: redis:7\n    ports:\n      - \"6380:6379\"\n"})
	svcs := readCompose(filepath.Join(root, "docker-compose.yml"))
	for port, want := range map[int]string{6380: "cache", 6390: "testcache", 6400: "testcache"} {
		if c, _ := composeFor(svcs, need{Service: "redis", Port: port}); c.Name != want {
			t.Errorf("port %d: %s, want %s", port, c.Name, want)
		}
	}
}

// Docker starts only after the question: what exists is looked at then, before anything starts.
func TestComposeKeepsExistingWhenDockerStartsLate(t *testing.T) {
	state := fakeDocker(t)
	have, want := freeTestPort(t), freeTestPort(t)
	parts := shopParts(t, "REDIS_URL=redis://127.0.0.1:"+strconv.Itoa(want)+"\n", map[string]string{"docker-compose.yml": keepCompose(have)})
	project := filepath.Base(parts[0].root)
	cache := project + "-cache-1"
	fakeExisting(state, cache, "exited 0", have, 6379, "kept")
	fakeExisting(state, project+"-helperdb-1", "exited 0", 0, 0, "")
	down := filepath.Join(state, "down")
	os.WriteFile(down, nil, 0o644)
	q := typed(t, key("y\n"), func() string { os.Remove(down); return "\n" })
	out := captureStderr(t, func() { stopServices(startServices(parts[0].root, "shop", parts)) })
	calls := dockerCalls(t, state)
	if len(q.asked) != 1 || !strings.Contains(q.asked[0], "helperdb starts because cache depends on it") {
		t.Errorf("asked, naming both: %q", q.asked)
	}
	if strings.Contains(calls, " up ") || strings.Contains(calls, "RECREATE") || fakeRead(state, cache+".data") != "kept" || !strings.Contains(out, "cache already exists on port") {
		t.Errorf("once Docker runs, the existing cache is seen and left alone:\n%s\n%s", calls, out)
	}
}
