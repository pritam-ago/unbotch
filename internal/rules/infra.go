package rules

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// PostgreSQL and Docker setup errors that aren't about a missing service or a password: a role
// that doesn't exist, no server on the local socket, an extension the server doesn't have, no
// compose file here, a container name already taken, an image with no build for this machine.
// Each is explained; none is fixed, since each fix is a choice only the user can make.
func infraRules(t *Target, r *Result) *checks.Diagnosis {
	for _, f := range []rule{pgRoleMissing, pgNoSocket, pgExtension, composeNoFile, containerNameTaken, noManifest} {
		if d := f(t, r); d != nil {
			return d
		}
	}
	return nil
}

func pgRoleMissing(t *Target, r *Result) *checks.Diagnosis {
	m := checks.Find(`FATAL:\s+role "([^"]+)" does not exist`, r.Out)
	if m == nil {
		return nil
	}
	d := &checks.Diagnosis{Cause: fmt.Sprintf("PostgreSQL has no user (role) called %q", m[1])}
	if u, err := user.Current(); err == nil && filepath.Base(u.Username) == m[1] {
		d.Check("%q is your own login name: with no user in the connection settings, PostgreSQL logs in as you", m[1])
	}
	d.Advise("put a user that exists in the connection string (a fresh install has postgres), or make this one: %s", createUser(m[1]))
	return d
}

func createUser(name string) string {
	if runtime.GOOS == "linux" {
		return "sudo -u postgres createuser --superuser " + name
	}
	return "createuser --superuser " + name + " (run as a user that can, like postgres)"
}

func pgNoSocket(t *Target, r *Result) *checks.Diagnosis {
	m := checks.Find(`connection to server on socket "([^"]+)" failed: No such file or directory`, r.Out)
	if m == nil {
		return nil
	}
	d := &checks.Diagnosis{Cause: "no PostgreSQL server is running on this machine's local socket (" + m[1] + ")"}
	if checks.Listening("127.0.0.1:5432") {
		d.Cause = "the connection went to PostgreSQL's local socket, and there's no server on it, but one answers on 127.0.0.1:5432"
		d.Check("something listens on 127.0.0.1:5432, often PostgreSQL in Docker, which a socket can't reach")
		d.Advise("connect over TCP: set the host to localhost (host=localhost, PGHOST=localhost or postgres://user:pass@localhost:5432/db)")
		return d
	}
	d.Check("nothing answers on 127.0.0.1:5432 either")
	switch runtime.GOOS {
	case "darwin":
		d.Advise("start it: brew services start postgresql (or open Postgres.app); unbotch up can also start one in Docker")
	default:
		d.Advise("start it: sudo systemctl start postgresql; unbotch up can also start one in Docker")
	}
	return d
}

// extensionImages: Docker images that have an extension the official postgres image lacks.
var extensionImages = map[string]string{"vector": "pgvector/pgvector:pg16", "postgis": "postgis/postgis:16-3.4", "timescaledb": "timescale/timescaledb:latest-pg16"}

func pgExtension(t *Target, r *Result) *checks.Diagnosis {
	m := checks.Find(`extension "([^"]+)" is not available`, r.Out)
	if m == nil {
		return nil
	}
	ext := m[1]
	d := &checks.Diagnosis{Cause: fmt.Sprintf("this PostgreSQL doesn't have the %s extension installed, and the code runs CREATE EXTENSION %s", ext, ext)}
	if f := checks.Find(`Could not open extension control file "([^"]+)"`, r.Out); f != nil {
		d.Check("PostgreSQL looked for %s and it isn't there", f[1])
	}
	if img := extensionImages[ext]; img != "" {
		d.Advise("in Docker, use the image %s instead of postgres (in the compose file, or a new container); its data folder is the same", img)
	}
	if ext == "vector" {
		d.Advise("on this machine: brew install pgvector, or apt install postgresql-16-pgvector (match your PostgreSQL version)")
	}
	return d
}

var composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}

func composeNoFile(t *Target, r *Result) *checks.Diagnosis {
	if !strings.Contains(r.Out, "no configuration file provided: not found") {
		return nil
	}
	d := &checks.Diagnosis{Cause: "docker compose found no compose file in this folder"}
	var found []string
	filepath.WalkDir(".", func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() && p != "." && (strings.Count(filepath.ToSlash(p), "/") >= 2 || strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !e.IsDir() && checks.Contains(composeNames, e.Name()) {
			found = append(found, filepath.ToSlash(p))
		}
		return nil
	})
	switch {
	case len(found) == 1:
		d.Check("there's one in %s", found[0])
		d.Advise("run it there (cd %s), or name it: docker compose -f %s up", filepath.ToSlash(filepath.Dir(found[0])), found[0])
	case len(found) > 1:
		d.Check("there are some in folders below: %s", strings.Join(found, ", "))
		d.Advise("name the one you want: docker compose -f %s up", found[0])
	default:
		d.Check("none in the folders below it either (looked for %s)", strings.Join(composeNames, ", "))
		d.Advise("run it from the project's folder, the one with the compose file. Without one, unbotch up can start what the app needs on its own")
	}
	return d
}

var nameTaken = checks.Rx(`Conflict\. The container name "/([^"]+)" is already in use by container "([0-9a-f]{12})[0-9a-f]*"`)

func containerNameTaken(t *Target, r *Result) *checks.Diagnosis {
	m := nameTaken.FindStringSubmatch(r.Out)
	if m == nil {
		return nil
	}
	name := m[1]
	d := &checks.Diagnosis{Cause: fmt.Sprintf("a container named %s already exists, so Docker won't make another with that name", name)}
	state := ""
	if out, err := checks.Quiet(5*time.Second, nil, "docker", "inspect", "-f", "{{.State.Status}}", name); err == nil {
		state = strings.TrimSpace(out)
		d.Check("%s (%s) is %s", name, m[2], state)
	}
	if state == "running" {
		d.Advise("it's already running: to use it as it is, there's nothing to start")
	} else {
		d.Advise("to use it as it is: docker start %s", name)
	}
	d.Advise("to make a new one, the old one has to go first: docker rm %s. That deletes everything inside it that isn't in a volume; I won't do it for you", name)
	return d
}

func noManifest(t *Target, r *Result) *checks.Diagnosis {
	m := checks.Find(`no matching manifest for ([\w/.-]+) in the manifest list entries`, r.Out)
	if m == nil {
		return nil
	}
	d := &checks.Diagnosis{Cause: fmt.Sprintf("the image has no build for %s, this machine's platform", m[1])}
	if strings.Contains(m[1], "arm64") {
		d.Check("this is an ARM machine (Apple Silicon, or an ARM server), and the image was only built for Intel and AMD (amd64)")
		d.Advise("run the amd64 build under emulation (slower): --platform linux/amd64, or platform: linux/amd64 under the service in the compose file")
		d.Advise("or look for a newer tag of the image: many have an arm64 build now")
		return d
	}
	d.Advise("use a tag of the image that has a %s build, or --platform with one it has", m[1])
	return d
}
