// Package services starts the databases a project needs, says when they are ready, and stops the ones it
// started: compose, containers of its own, and Windows services. It never replaces or deletes one.
package services

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// svcStart is one way to start missing services: the project's compose file, an installed
// Windows service, or a new container.
type svcStart struct {
	kind  string      // "compose", "winservice", "container", or "unreachable": not started, note says why
	needs []plan.Need // what it starts
	run   *svcRun     // the unbotch up run it belongs to: Ctrl+C ends its waits

	// compose
	file   string
	svcs   []plan.ComposeSvc    // the file's services
	wanted map[string]plan.Need // its services the app needs, by name
	names  []string             // what starts, in the file's order: wanted, what they depend on, their one-time helpers
	deps   map[string]bool      // in names only because something there depends on it
	env    []string             // variables for this run, like MONGO_PORT=27018

	// winservice
	winName string

	// unreachable
	note string

	// container
	container, volume, image, dataDir string
	port, target                      int
	secretEnv                         []string // NAME=value login details, passed to docker by name only
	cmd                               []string // the container's command, if not the image's
}

// containerImages are the services unbotch may start in a new container, with their image,
// port and data folder.
var containerImages = map[string]struct {
	image, dataDir string
	port           int
}{
	"mongodb":  {"mongo:7", "/data/db", 27017},
	"postgres": {"postgres:16", "/var/lib/postgresql/data", 5432},
	"mysql":    {"mysql:8.4", "/var/lib/mysql", 3306},
	"redis":    {"redis:7", "/data", 6379},
}

// slug makes a name fit for a container: lower case, letters, digits and dashes.
func slug(s string) string {
	s = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(s), "-")
	if s = strings.Trim(s, "-"); s == "" {
		return "project"
	}
	return s
}

// planStarts works out how to start each missing local service: the project's compose files
// (from each part's folder up to root), then an installed Windows service (winService names
// one, or ""), then a new container for MongoDB, PostgreSQL, MySQL or Redis. What none of these
// covers is left out: unbotch only says how to start it.
func planStarts(root, project string, dirs []string, missing []plan.Need, winService func(svc string) string) []svcStart {
	var out []svcStart
	covered := map[string]bool{}
	var files []string
	for _, d := range dirs {
		for _, f := range plan.ComposeFiles(root, d) {
			if !checks.Contains(files, f) {
				files = append(files, f)
			}
		}
	}
	for _, f := range files {
		s := svcStart{kind: "compose", file: f, svcs: plan.ReadCompose(f), wanted: map[string]plan.Need{}}
		for _, n := range missing {
			if covered[n.Service] {
				continue
			}
			if c, ok := composeFor(s.svcs, n); ok {
				covered[n.Service] = true
				if note := UnreachableNote(root, f, c, n); note != "" {
					out = append(out, svcStart{kind: "unreachable", needs: []plan.Need{n}, file: f, note: note})
					continue
				}
				s.wanted[c.Name] = n
				s.needs = append(s.needs, n)
			}
		}
		if len(s.wanted) == 0 {
			continue
		}
		s.fill()
		out = append(out, s)
	}
	for _, n := range missing {
		if covered[n.Service] {
			continue
		}
		if w := winService(n.Service); w != "" {
			covered[n.Service] = true
			out = append(out, svcStart{kind: "winservice", needs: []plan.Need{n}, winName: w})
			continue
		}
		img, ok := containerImages[n.Service]
		if !ok {
			continue
		}
		covered[n.Service] = true
		name := "unbotch-" + slug(project) + "-" + n.Service
		s := svcStart{kind: "container", needs: []plan.Need{n}, container: name, volume: name + "-data", image: img.image,
			dataDir: img.dataDir, port: n.Port, target: img.port}
		s.secretEnv, s.cmd = containerLogin(root, n)
		out = append(out, s)
	}
	return out
}

// UnreachableNote says why the app couldn't reach c if it were started: it publishes no port,
// or a port written in the file that isn't the one the app expects. A port set by a variable
// isn't a problem: unbotch sets the variable to the app's port. "" when the app can reach it.
func UnreachableNote(root, f string, c plan.ComposeSvc, n plan.Need) string {
	cf := filepath.ToSlash(plan.RelTo(root, f))
	p, ok := c.PortFor(n.Service)
	if !ok || p.Published == 0 {
		target, _ := strconv.Atoi(plan.ServicePort[n.Service])
		if ok && p.Target > 0 {
			target = p.Target
		}
		return fmt.Sprintf("%s publishes no port in %s: the app %s, and couldn't reach it from outside Docker, so unbotch won't start it. "+
			"To use it, publish it in %s (under %s, ports: - \"%d:%d\").", c.Name, cf, n.Expects(), cf, c.Name, n.Port, target)
	}
	if p.Var != "" || p.Published == n.Port {
		return ""
	}
	wants := fmt.Sprintf("expects %d", n.Port)
	if n.Usual {
		wants = n.Expects()
	} else if n.From != "" && n.From != "package" {
		wants += " (" + n.From + ")"
	}
	msg := fmt.Sprintf("%s publishes port %d, but the app %s. Started like that, the app couldn't reach it, so unbotch won't start it.",
		c.Name, p.Published, wants)
	if n.Usual {
		msg += fmt.Sprintf(" To use it as it is, give the app port %d in its settings.", p.Published)
	} else if line := plan.EnvLinePort(root, n.From, n.Port, p.Published); line != "" {
		msg += fmt.Sprintf(" To use it as it is, change that line to: %s.", line)
	} else {
		msg += fmt.Sprintf(" To use it as it is, use port %d in the app.", p.Published)
	}
	return msg + fmt.Sprintf(" Or publish it on %d in %s:%d: \"%d:%d\".", n.Port, cf, p.Line, n.Port, p.Target)
}

func allIn(names []string, set map[string]bool) bool {
	for _, n := range names {
		if !set[n] {
			return false
		}
	}
	return true
}

// composeFor finds the compose service that meets n: one of its kind that publishes n's port,
// else one that publishes a port, else any.
func composeFor(svcs []plan.ComposeSvc, n plan.Need) (plan.ComposeSvc, bool) {
	best, score := plan.ComposeSvc{}, -1
	for _, c := range svcs {
		if c.Service != n.Service {
			continue
		}
		sc := 0
		if len(c.Ports) > 0 {
			sc = 1
		}
		if p, ok := c.PortFor(n.Service); ok && p.Published == n.Port {
			sc = 2
		}
		if sc > score {
			best, score = c, sc
		}
	}
	return best, score >= 0
}

func (s svcStart) svc(name string) (plan.ComposeSvc, bool) {
	for _, c := range s.svcs {
		if c.Name == name {
			return c, true
		}
	}
	return plan.ComposeSvc{}, false
}

// fill works out everything that starts with the wanted services, as Compose would start it:
// what they depend on, all the way down, and their one-time helpers, like a job that makes a
// bucket. And the variables that put a new container on the port the app expects.
func (s *svcStart) fill() {
	chosen := map[string]bool{}
	s.deps, s.env, s.names = map[string]bool{}, nil, nil
	var add func(name string, dep bool)
	add = func(name string, dep bool) {
		if chosen[name] {
			return
		}
		chosen[name], s.deps[name] = true, dep
		c, _ := s.svc(name)
		for _, d := range c.DependsOn {
			add(d, true)
		}
	}
	wanted := map[string]bool{}
	for _, c := range s.svcs {
		n, ok := s.wanted[c.Name]
		if !ok {
			continue
		}
		wanted[c.Name] = true
		add(c.Name, false)
		if p, ok := c.PortFor(n.Service); ok && p.Published != n.Port && p.Var != "" && p.VarFrom != "shell" {
			s.env = append(s.env, fmt.Sprintf("%s=%d", p.Var, n.Port))
		}
	}
	for _, c := range s.svcs {
		if !chosen[c.Name] && len(c.Ports) == 0 && len(c.DependsOn) > 0 && allIn(c.DependsOn, wanted) {
			chosen[c.Name] = true
		}
	}
	for _, c := range s.svcs {
		if chosen[c.Name] {
			s.names = append(s.names, c.Name)
		}
	}
}

// containerLogin reads the login details the app uses from the .env line the need came from,
// and gives them as the image's own settings, so the new database accepts them. Without any,
// the database is set up to need none: it listens on 127.0.0.1 only.
func containerLogin(root string, n plan.Need) (env []string, cmd []string) {
	var u *url.URL
	if file, key, ok := envSource(n.From); ok {
		for _, e := range plan.EnvEntries(filepath.Join(root, file)) {
			if e.Key == key {
				u, _ = url.Parse(e.Value)
			}
		}
	}
	user, pass, db := "", "", ""
	if u != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
		db = strings.TrimPrefix(u.Path, "/")
	}
	add := func(k, v string) {
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	switch n.Service {
	case "mongodb":
		if user != "" && pass != "" {
			add("MONGO_INITDB_ROOT_USERNAME", user)
			add("MONGO_INITDB_ROOT_PASSWORD", pass)
		}
		add("MONGO_INITDB_DATABASE", db)
	case "postgres":
		add("POSTGRES_USER", user)
		add("POSTGRES_DB", db)
		if pass != "" {
			add("POSTGRES_PASSWORD", pass)
		} else {
			add("POSTGRES_HOST_AUTH_METHOD", "trust")
		}
	case "mysql":
		add("MYSQL_DATABASE", db)
		switch {
		case user == "root" && pass != "":
			add("MYSQL_ROOT_PASSWORD", pass)
		case user != "" && pass != "":
			add("MYSQL_USER", user)
			add("MYSQL_PASSWORD", pass)
			add("MYSQL_RANDOM_ROOT_PASSWORD", "yes")
		default:
			add("MYSQL_ALLOW_EMPTY_PASSWORD", "yes")
		}
	case "redis":
		if pass != "" {
			add("REDIS_PASSWORD", pass)
			cmd = []string{"sh", "-c", `exec redis-server --requirepass "$REDIS_PASSWORD"`}
		}
	}
	return env, cmd
}

// envSource splits a need's From, "api/.env:1 DATABASE_URL", into file and key.
func envSource(from string) (file, key string, ok bool) {
	m := regexp.MustCompile(`^(\S*\.env[\w.]*):\d+ (\w+)$`).FindStringSubmatch(from)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// labels names the services a start covers, for people: "MongoDB and MinIO/S3 storage".
func (s svcStart) labels() string {
	var l []string
	for _, n := range s.needs {
		l = append(l, plan.ServiceLabel(n.Service))
	}
	switch len(l) {
	case 0:
		return ""
	case 1:
		return l[0]
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}

// question is what the user is asked before this start. It never holds login details.
func (s svcStart) question() string {
	switch s.kind {
	case "compose":
		q := fmt.Sprintf("Start %s with the project's compose file (%s: %s)", s.labels(), filepath.Base(s.file), strings.Join(s.names, ", "))
		for _, d := range s.names {
			if s.deps[d] {
				q += fmt.Sprintf("; %s starts because %s depends on it", d, strings.Join(s.dependents(d), " and "))
			}
		}
		if len(s.env) > 0 {
			q += fmt.Sprintf(", with %s for this run, so it's on the port the app expects", strings.Join(s.env, " "))
		}
		return q + "?"
	case "container":
		return fmt.Sprintf("Start %s in a new Docker container, %s, on 127.0.0.1:%d, with its data kept in the volume %s?",
			s.labels(), s.container, s.port, s.volume)
	}
	return ""
}

// dependents names what in this start depends on d, directly.
func (s svcStart) dependents(d string) []string {
	var out []string
	for _, n := range s.names {
		if c, _ := s.svc(n); checks.Contains(c.DependsOn, d) {
			out = append(out, n)
		}
	}
	return out
}

// adminHint is how to start an installed Windows service. unbotch doesn't elevate itself.
func (s svcStart) adminHint() string {
	return fmt.Sprintf("%s is installed as the Windows service %q, but it isn't running. Start it from a PowerShell opened as administrator: Start-Service %s",
		s.labels(), s.winName, s.winName)
}

// runArgs is the docker command that makes the new container. Login details go by name only
// ("-e POSTGRES_PASSWORD"): docker reads their values from its own environment.
func (s svcStart) runArgs() []string {
	a := []string{"run", "-d", "--name", s.container, "-p", fmt.Sprintf("127.0.0.1:%d:%d", s.port, s.target),
		"-v", s.volume + ":" + s.dataDir, "--label", "made-by=unbotch"}
	for _, e := range s.secretEnv {
		a = append(a, "-e", strings.SplitN(e, "=", 2)[0])
	}
	a = append(a, s.image)
	return append(a, s.cmd...)
}

// composeArgs is the docker command that starts the compose services.
// --no-recreate: a container that exists is started as it is, never replaced, even when the
// file or the variables changed since it was made; replacing it deletes what's inside it.
func (s svcStart) composeArgs() []string {
	return append([]string{"compose", "-f", s.file, "up", "-d", "--no-recreate"}, s.names...)
}

// winServices finds installed Windows services for a service kind, by their usual names.
var winServicePatterns = map[string]*regexp.Regexp{
	"mongodb":  regexp.MustCompile(`(?i)^MongoDB$`),
	"postgres": regexp.MustCompile(`(?i)^postgresql`),
	"mysql":    regexp.MustCompile(`(?i)^MySQL\d*$`),
	"redis":    regexp.MustCompile(`(?i)^(Redis|Memurai)$`),
}

// stoppedWinService names an installed Windows service for svc that isn't running, or "".
func stoppedWinService(svc string) string {
	re := winServicePatterns[svc]
	if runtime.GOOS != "windows" || re == nil {
		return ""
	}
	out, _ := checks.Quiet(10*time.Second, nil, "sc", "query", "state=", "inactive")
	for _, l := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(l), "SERVICE_NAME: "); ok && re.MatchString(strings.TrimSpace(name)) {
			return strings.TrimSpace(name)
		}
	}
	return ""
}
