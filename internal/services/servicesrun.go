package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/term"
)

// serviceWait is how long a started service gets to accept commands. UNBOTCH_SERVICE_WAIT
// changes it, for tests.
var serviceWait = func() time.Duration {
	if d, err := time.ParseDuration(os.Getenv("UNBOTCH_SERVICE_WAIT")); err == nil {
		return d
	}
	return 90 * time.Second
}()

// winServiceLookup finds a stopped Windows service; tests replace it.
var winServiceLookup = stoppedWinService

// loginTries is how often the app's login details are tried before they count as refused.
var loginTries = 5

// startedSvc is a start unbotch up asked Docker for, recorded before it was asked: it is stopped
// at the end, or on Ctrl+C at any moment, even half done. It's never removed.
type startedSvc struct {
	file      string          // a compose file
	names     []string        // the compose services this start covers
	before    map[string]bool // those already running before: never stopped
	container string          // or unbotch's own container, not running before
}

// svcRun is one unbotch up's services. Each start is recorded before Docker is asked, and Ctrl+C
// can come at any moment: a start under way is waited for, waits end, nothing new starts, and
// what this run started is stopped.
type svcRun struct {
	mu      sync.Mutex // held from recording a start until Docker has answered
	started []startedSvc
	closed  bool
	done    chan struct{}
	once    sync.Once
	ctx     context.Context // for the commands that start things: cancelled if they don't end
	cancel  context.CancelFunc
}

func NewSvcRun() *svcRun {
	ctx, cancel := context.WithCancel(context.Background())
	return &svcRun{done: make(chan struct{}), ctx: ctx, cancel: cancel}
}

// begin records st and holds the run until end. It is false once Ctrl+C was pressed.
func (r *svcRun) begin(st startedSvc) bool {
	if r == nil {
		return true
	}
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return false
	}
	r.started = append(r.started, st)
	return true
}

func (r *svcRun) end() {
	if r != nil {
		r.mu.Unlock()
	}
}

// stopping is closed on Ctrl+C. A nil run never stops.
func (r *svcRun) stopping() <-chan struct{} {
	if r == nil {
		return nil
	}
	return r.done
}

func (r *svcRun) IsStopping() bool {
	select {
	case <-r.stopping():
		return true
	default:
		return false
	}
}

func (r *svcRun) context() context.Context {
	if r == nil {
		return context.Background()
	}
	return r.ctx
}

func (r *svcRun) Recorded() []startedSvc {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]startedSvc(nil), r.started...)
}

// Interrupt is Ctrl+C. A start under way gets Ctrl+C too and is waited for; if it hasn't ended
// within 30 seconds (or at once, when the signal didn't come from the terminal) its docker
// command is ended. Then what this run started is stopped.
func (r *svcRun) Interrupt(now bool) {
	r.once.Do(func() { close(r.done) })
	if now {
		r.cancel()
	} else {
		t := time.AfterFunc(30*time.Second, r.cancel)
		defer t.Stop()
	}
	r.mu.Lock()
	r.closed = true
	started := append([]startedSvc(nil), r.started...)
	r.mu.Unlock()
	StopServices(started)
}

// docker runs docker with args and extra environment, and gives its output.
func docker(env []string, args ...string) (string, error) {
	return dockerCtx(context.Background(), env, args...)
}

// dockerCtx gives only what docker printed on stdout: its answer. Warnings and errors go to
// stderr (Compose warns there about an obsolete version: line, for every command), so they're
// never read as an answer, like a container id. On a failure the error carries them: failText.
func dockerCtx(parent context.Context, env []string, args ...string) (string, error) {
	return checks.DockerWithin(parent, 5*time.Minute, env, args...)
}

// failText is what a failed docker command printed, for the user.
func failText(out string, err error) string {
	var d *checks.DockerErr
	if errors.As(err, &d) {
		return d.Text
	}
	return out
}

// dockerLogs is a container's last lines. A program's errors are on its stderr, which docker
// logs passes on as its own, so here both are kept.
func dockerLogs(id string) string {
	c := exec.Command("docker", "logs", "--tail", "15", id)
	b, _ := c.CombinedOutput()
	return strings.TrimSpace(string(b))
}

// dockerAnswers is how long Docker may take to say that it runs. Docker Desktop can take a while
// when it has just started, and sometimes never answers.
var dockerAnswers = 30 * time.Second

// DockerDown says why Docker isn't answering, plainly, or "" when it is.
func DockerDown() string {
	if !checks.Has("docker") {
		return "Docker isn't installed, or isn't on your PATH"
	}
	out, err := checks.DockerWithin(context.Background(), dockerAnswers, nil, "info", "--format", "{{.ServerVersion}}")
	if err == nil {
		return ""
	}
	out = failText(out, err)
	switch {
	case strings.Contains(out, "dockerDesktopLinuxEngine") || strings.Contains(out, "docker_engine"):
		return "Docker Desktop isn't running (Windows can't find its engine: open //./pipe/dockerDesktopLinuxEngine)"
	case strings.Contains(strings.ToLower(out), "permission denied"):
		return dockerNotAllowed
	case regexp.MustCompile(`(?i)cannot connect to the docker daemon|is the docker daemon running|error during connect|connection refused|no such file or directory`).MatchString(out):
		return DockerNotRunning
	}
	// Docker answered, with something else: say what, rather than guess it isn't running.
	return "I couldn't ask Docker: " + lastLines(strings.TrimSpace(out), 1)
}

const (
	DockerNotRunning = "Docker isn't running"
	dockerNotAllowed = "Docker is there, but this user isn't allowed to use Docker (permission denied on its socket): add yourself to the docker group, then log in again"
)

// waitForDocker waits, with the user, until Docker answers. Without anyone to press Enter it
// gives up at once.
func waitForDocker() bool {
	for {
		why := DockerDown()
		if why == "" {
			return true
		}
		term.Say(term.Yellow("services: ") + why + ".")
		wait := "services: start Docker Desktop (on Linux: sudo systemctl start docker), wait until it says it's running, then press Enter"
		if strings.HasPrefix(why, "I couldn't ask Docker") {
			wait = "services: once Docker answers, press Enter"
		}
		if why == "Docker isn't installed, or isn't on your PATH" || why == dockerNotAllowed || !term.Questions.Wait(wait) {
			if strings.HasPrefix(why, "Docker") && strings.Contains(why, "isn't running") {
				term.Say(term.Dim("services: not started, since Docker isn't running"))
			} else {
				term.Say(term.Dim("services: not started, since I can't use Docker"))
			}
			return false
		}
	}
}

// StartServices finds the local services the parts need that aren't answering, and offers to
// start them: always asked, even with -y. It returns what it started, to stop at the end.
func startServices(root, project string, parts []*plan.UpPart) []startedSvc {
	r := NewSvcRun()
	r.StartServices(root, project, parts)
	return r.Recorded()
}

func (r *svcRun) StartServices(root, project string, parts []*plan.UpPart) {
	var missing []plan.Need
	var dirs []string
	seen := map[string]bool{}
	for _, p := range parts {
		dirs = append(dirs, p.Folder)
		for _, n := range plan.NeedsOf(p, parts) {
			key := n.Service + ":" + strconv.Itoa(n.Port)
			if n.Remote || seen[key] || checks.Listening("127.0.0.1:"+strconv.Itoa(n.Port)) || checks.Listening("[::1]:"+strconv.Itoa(n.Port)) {
				continue
			}
			seen[key] = true
			missing = append(missing, n)
		}
	}
	if len(missing) == 0 {
		return
	}
	for _, s := range planStarts(root, project, dirs, missing, winServiceLookup) {
		if r.IsStopping() {
			return
		}
		s.run = r
		switch s.kind {
		case "winservice":
			term.Say(term.Yellow("services: ") + s.adminHint())
			if term.Questions.Wait("services: press Enter once it's started") && !s.answering() {
				term.Say(term.Yellow("services: ") + s.labels() + " still isn't answering on its port")
			}
			continue
		case "unreachable":
			term.Say(term.Yellow("services: ") + s.note)
			continue
		case "compose", "container":
			// What exists is looked at before asking, so the question names what will really
			// start. If Docker isn't running yet, that waits until it is.
			checked := s.kind == "compose" && DockerDown() == ""
			if checked && !s.keepExisting(root) {
				continue
			}
			if term.Questions.Confirm("services: "+s.question()) != term.Yes || !waitForDocker() {
				continue
			}
			if s.kind == "compose" && !checked && !s.keepExisting(root) {
				continue
			}
			if s.kind == "compose" {
				s.startCompose(root)
			} else {
				s.startContainer(root)
			}
		}
	}
}

// answering says whether every service s covers accepts connections.
func (s svcStart) answering() bool {
	for _, n := range s.needs {
		if !checks.Listening("127.0.0.1:" + strconv.Itoa(n.Port)) {
			return false
		}
	}
	return true
}

// keepExisting looks at the containers Compose already has for the services the app needs.
// One that publishes another port than the app expects can't work as it is, and replacing it
// deletes what's inside it: it is left alone, with what the user can do, and so is what was
// there only for it. It says whether anything is left to start.
func (s *svcStart) keepExisting(root string) bool {
	for _, c := range s.svcs {
		n, ok := s.wanted[c.Name]
		if !ok {
			continue
		}
		p, ok := c.PortFor(n.Service)
		if !ok {
			continue
		}
		id, known := composeIDKnown(s.file, c.Name)
		if !known {
			term.Say(term.Dim("services: I couldn't check whether " + c.Name + " already has a container; compose won't replace one that does"))
		}
		if id == "" {
			continue
		}
		ports, known := hostPortsKnown(id, p.Target)
		if known && checks.ContainsInt(ports, n.Port) {
			continue
		}
		if known {
			term.Say(term.Yellow("services: ") + s.cantUse(root, c, p, n, id, ports))
		} else {
			term.Say(term.Yellow("services: ") + fmt.Sprintf("%s already has a container, and I couldn't check which port it publishes (docker inspect failed), so it's left as it is. The app expects it on port %d.", c.Name, n.Port))
		}
		delete(s.wanted, c.Name)
		var left []plan.Need
		for _, m := range s.needs {
			if m != n {
				left = append(left, m)
			}
		}
		s.needs = left
	}
	s.fill()
	return len(s.wanted) > 0
}

// cantUse says why an existing container isn't started, and the two ways on: the app uses the
// container's port, or the user recreates the container, knowing what that deletes.
func (s svcStart) cantUse(root string, c plan.ComposeSvc, p plan.ComposePort, n plan.Need, id string, ports []int) string {
	from := ""
	if n.From != "" && n.From != "package" {
		from = " (" + n.From + ")"
	}
	if n.Usual {
		from = fmt.Sprintf(" (%s's usual port: nothing in its settings names one)", plan.ServiceLabel(n.Service))
	}
	why := "unbotch won't start it as it is (the app couldn't reach it), and won't replace it (that deletes what's inside it)."
	how := plan.ComposePortFix(root, s.file, p, n.Port)
	if how == "" {
		how = fmt.Sprintf("Change its port in %s:%d to %d.", filepath.ToSlash(plan.RelTo(root, s.file)), p.Line, n.Port)
	} else {
		how += "."
	}
	recreate := fmt.Sprintf("recreate it yourself on port %d. %s Then run: docker compose -f %s up -d --force-recreate %s\n    %s",
		n.Port, how, s.file, c.Name, keptOnRecreate(c.Name, id))
	if len(ports) == 0 {
		// One way on: say it as one.
		return fmt.Sprintf("%s already exists, but publishes no port, and the app expects it on port %d%s. %s To use it, %s",
			c.Name, n.Port, from, why, recreate)
	}
	msg := fmt.Sprintf("%s already exists on port %d, but the app expects %d%s. %s Either:\n", c.Name, ports[0], n.Port, from, why)
	if n.From != "" && n.From != "package" {
		msg += fmt.Sprintf("  - use the container's port in the app: in %s, use port %d instead of %d\n", n.From, ports[0], n.Port)
	} else {
		msg += fmt.Sprintf("  - use the container's port in the app: %d instead of %d\n", ports[0], n.Port)
	}
	return msg + "  - or " + recreate
}

// keptOnRecreate says, plainly, what of a container's data survives recreating it.
func keptOnRecreate(name, id string) string {
	out, _ := docker(nil, "inspect", "-f", "{{range .Mounts}}{{.Type}}|{{.Name}}|{{.Source}}|{{.Destination}};{{end}}", id)
	var kept []string
	for _, m := range strings.Split(strings.TrimSpace(out), ";") {
		f := strings.Split(m, "|")
		if len(f) != 4 {
			continue
		}
		switch {
		case f[0] == "bind":
			kept = append(kept, fmt.Sprintf("%s in the folder %s", f[3], f[2]))
		case f[0] == "volume" && regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(f[1]):
			kept = append(kept, fmt.Sprintf("%s in an unnamed volume (Compose carries it over when it recreates)", f[3]))
		case f[0] == "volume":
			kept = append(kept, fmt.Sprintf("%s in the volume %s", f[3], f[1]))
		}
	}
	if len(kept) == 0 {
		return fmt.Sprintf("Warning: %s has no volume: everything it stores is inside the container, and recreating it deletes that.", name)
	}
	return fmt.Sprintf("Warning: %s keeps %s; everything else it stores is inside the container, and recreating it deletes that.", name, strings.Join(kept, ", "))
}

// hostPorts are the host ports a container publishes for target, as it was made: known even
// while it's stopped.
func hostPorts(id string, target int) []int {
	p, _ := hostPortsKnown(id, target)
	return p
}

// hostPortsKnown is hostPorts, and whether Docker could be asked: with known false, no ports
// says nothing about what the container publishes.
func hostPortsKnown(id string, target int) (ports []int, known bool) {
	out, err := docker(nil, "inspect", "-f", "{{range $p, $b := .HostConfig.PortBindings}}{{$p}}={{range $b}}{{.HostIp}}:{{.HostPort}} {{end}};{{end}}", id)
	if err != nil {
		return nil, false
	}
	for _, e := range strings.Split(out, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(e), "=")
		if !ok || !strings.HasPrefix(k, strconv.Itoa(target)+"/") {
			continue
		}
		for _, b := range strings.Fields(v) {
			if p, err := strconv.Atoi(b[strings.LastIndex(b, ":")+1:]); err == nil && !checks.ContainsInt(ports, p) {
				ports = append(ports, p)
			}
		}
	}
	return ports, true
}

// startCompose starts the compose services and waits for each. What wasn't running before is
// recorded first: that, and only that, is stopped at the end or on Ctrl+C.
func (s svcStart) startCompose(root string) {
	running := map[string]bool{} // what ran before: never stopped by unbotch
	for _, n := range s.names {
		id, known := composeIDKnown(s.file, n)
		switch {
		case !known:
			running[n] = true
			term.Say(term.Dim("services: I couldn't check whether " + n + " was already running, so unbotch won't stop it at the end"))
		case id == "":
		default:
			if st := inspectState(id); st == "" {
				running[n] = true
				term.Say(term.Dim("services: I couldn't check whether " + n + " was already running, so unbotch won't stop it at the end"))
			} else if strings.HasPrefix(st, "running") {
				running[n] = true
			}
		}
	}
	if !s.run.begin(startedSvc{file: s.file, names: s.names, before: running}) {
		return
	}
	term.Say(term.Dim("services: docker " + strings.Join(s.composeArgs(), " ")))
	out, err := dockerCtx(s.run.context(), s.env, s.composeArgs()...)
	s.run.end()
	if err != nil {
		if !s.run.IsStopping() {
			term.Say(term.Red("services: docker compose failed: ") + lastLines(failText(out, err), 15))
		}
		return
	}
	for _, name := range s.names {
		if s.run.IsStopping() {
			return
		}
		id := s.composeID(name)
		c, _ := s.svc(name)
		n, wanted := s.wanted[name]
		switch {
		case wanted:
			inPort := 0 // the port it listens on inside its container, from the compose file
			if p, ok := c.PortFor(n.Service); ok {
				inPort = p.Target
			}
			// No login check: the project's compose file sets up its own users, if any.
			s.waitReady(name, id, c.Service, n.Port, inPort, nil)
		case s.deps[name]:
			// The app doesn't use it directly: Compose already started it in the order the file
			// asks for, so unbotch only says if it stopped.
			if st := strings.Fields(inspectState(id) + " - -"); st[0] == "exited" || st[0] == "dead" {
				out := dockerLogs(id)
				term.Say(term.Red("services: ") + name + " stopped with exit " + st[1] + ":\n" + out)
			} else {
				term.Say(term.Dim("services: " + name + " is " + st[0] + " (" + strings.Join(s.dependents(name), " and ") + " needs it; the app doesn't use it directly)"))
			}
		default:
			s.waitReady(name, id, c.Service, -1, 0, nil) // a one-time helper, like a job that makes a bucket: wait for it to finish
		}
	}
}

func (s svcStart) composeID(name string) string { return composeIDOf(s.file, name) }

func composeIDOf(file, name string) string {
	id, _ := composeIDKnown(file, name)
	return id
}

// composeIDKnown is composeIDOf, and whether Docker could be asked: "" with known false means
// it may or may not have a container.
func composeIDKnown(file, name string) (string, bool) {
	out, err := docker(nil, "compose", "-f", file, "ps", "-a", "-q", name)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(out), true
}

// startContainer starts unbotch's own container for the service: again if it exists, else new.
// A container or volume by that name that unbotch didn't make is left alone, and so is its own
// container when it publishes another port than the app now expects.
func (s svcStart) startContainer(root string) {
	out, _ := docker(nil, "ps", "-a", "--filter", "name=^/"+s.container+"$", "--format", "{{.Names}}")
	switch {
	case strings.TrimSpace(out) == s.container:
		l, err := docker(nil, "inspect", "-f", `{{index .Config.Labels "made-by"}}`, s.container)
		if err != nil {
			term.Say(term.Yellow("services: ") + fmt.Sprintf("a container named %s already exists, and I couldn't check who made it (docker inspect failed): it's left alone. Start %s yourself, on port %d.", s.container, s.labels(), s.port))
			return
		}
		if strings.TrimSpace(l) != "unbotch" {
			term.Say(term.Yellow("services: ") + fmt.Sprintf("a container named %s already exists, and unbotch didn't make it: it's left alone. Start %s yourself, on port %d.", s.container, s.labels(), s.port))
			return
		}
		ports, known := hostPortsKnown(s.container, s.target)
		if !known {
			term.Say(term.Yellow("services: ") + fmt.Sprintf("I couldn't check which port %s publishes (docker inspect failed): it's left as it is. The app expects port %d.", s.container, s.port))
			return
		}
		if !checks.ContainsInt(ports, s.port) {
			back := "make it publish a port again: docker rm " + s.container + ", then unbotch up"
			has := "publishes no port"
			if len(ports) > 0 {
				has = "is on port " + strconv.Itoa(ports[0])
				back = fmt.Sprintf("use port %d in the app again, or recreate it on %d: docker rm %s, then unbotch up", ports[0], s.port, s.container)
			}
			term.Say(term.Yellow("services: ") + fmt.Sprintf("%s (made by unbotch before) %s, but the app now expects %d. It's left as it is. Either %s. "+
				"Its data is in the volume %s, which docker rm doesn't touch.", s.container, has, s.port, back, s.volume))
			return
		}
		if strings.HasPrefix(inspectState(s.container), "running") {
			term.Say(term.Dim("services: " + s.container + " is already running"))
			s.waitReady(s.container, s.container, s.needs[0].Service, s.port, s.inPort(), s.secretEnv)
			s.sayPage()
			return
		}
		if !s.run.begin(startedSvc{container: s.container}) {
			return
		}
		term.Say(term.Dim("services: docker start " + s.container + "  (made by unbotch before; its data is kept)"))
		out, err := dockerCtx(s.run.context(), nil, "start", s.container)
		s.run.end()
		if err != nil {
			term.Say(term.Red("services: docker start failed: ") + lastLines(failText(out, err), 15))
			return
		}
	default:
		if s.volume == "" { // it keeps no data
		} else if l, err := docker(nil, "volume", "inspect", "-f", `{{index .Labels "made-by"}}`, s.volume); err == nil && strings.TrimSpace(l) != "unbotch" {
			term.Say(term.Yellow("services: ") + fmt.Sprintf("a volume named %s already exists, and unbotch didn't make it: unbotch won't put a database in it. Start %s yourself, on port %d.", s.volume, s.labels(), s.port))
			return
		} else if err != nil {
			if out, err := docker(nil, "volume", "create", "--label", "made-by=unbotch", s.volume); err != nil {
				term.Say(term.Red("services: docker volume create failed: ") + lastLines(failText(out, err), 15))
				return
			}
		}
		if !s.run.begin(startedSvc{container: s.container}) {
			return
		}
		term.Say(term.Dim("services: docker " + strings.Join(s.runArgs(), " ")))
		out, err := dockerCtx(s.run.context(), s.secretEnv, s.runArgs()...)
		s.run.end()
		if err != nil {
			term.Say(term.Red("services: docker run failed: ") + lastLines(scrub(failText(out, err), s.secretEnv), 15))
			return
		}
	}
	s.waitReady(s.container, s.container, s.needs[0].Service, s.port, s.inPort(), s.secretEnv)
	s.makeBuckets()
	s.sayPage()
}

// makeBuckets makes the S3 buckets the app's settings name, those that aren't there yet: without
// its bucket, an app's first upload fails.
func (s svcStart) makeBuckets() {
	if len(s.buckets) == 0 || !strings.HasPrefix(inspectState(s.container), "running") {
		return
	}
	for _, b := range s.buckets {
		dir := s.dataDir + "/" + b
		if _, err := docker(nil, "exec", s.container, "test", "-d", dir); err == nil {
			continue
		}
		if out, err := docker(nil, "exec", s.container, "mkdir", dir); err != nil {
			term.Say(term.Yellow("services: ") + "couldn't make the bucket " + b + ": " + lastLines(failText(out, err), 1))
			continue
		}
		term.Say(term.Dim("services: made the bucket " + b + ", which the app's settings name"))
	}
}

// inPort is where a ready check asks inside the container: the service's own port, or for
// Kafka the listener that answers inside it.
func (s svcStart) inPort() int {
	if s.needs[0].Service == "kafka" {
		return kafkaInside
	}
	return s.target
}

// sayPage gives the address of the web page a started service serves, like Mailpit's inbox,
// when its port is published.
func (s svcStart) sayPage() {
	if s.ui > 0 && strings.HasPrefix(inspectState(s.container), "running") && checks.ContainsInt(hostPorts(s.container, s.ui), s.ui) {
		term.Say(term.Dim(fmt.Sprintf("services: %s: http://127.0.0.1:%d", s.uiName, s.ui)))
	}
}

// scrub takes login values out of text.
func scrub(text string, env []string) string {
	for _, e := range env {
		if _, v, ok := strings.Cut(e, "="); ok && len(v) > 2 {
			text = strings.ReplaceAll(text, v, "****")
		}
	}
	return text
}

func inspectState(id string) string {
	out, _ := docker(nil, "inspect", "-f", "{{.State.Status}} {{.State.ExitCode}} {{if .State.Health}}{{.State.Health.Status}}{{end}}", id)
	return strings.TrimSpace(out)
}

// loginCommands try the app's own login details inside the container, newest tool first. They
// go in by name (UNBOTCH_LOGIN_*), never in a command line.
func loginCommands(kind string, login []string) (env []string, cmds [][]string) {
	val := func(k string) string {
		for _, e := range login {
			if n, v, _ := strings.Cut(e, "="); n == k {
				return v
			}
		}
		return ""
	}
	user, pass := "", ""
	switch kind {
	case "mongodb":
		user, pass = val("MONGO_INITDB_ROOT_USERNAME"), val("MONGO_INITDB_ROOT_PASSWORD")
		if pass == "" {
			return nil, nil
		}
		for _, sh := range []string{"mongosh", "mongo"} {
			cmds = append(cmds, []string{"sh", "-c", sh + ` --quiet -u "$UNBOTCH_LOGIN_USER" -p "$UNBOTCH_LOGIN_PASS" --authenticationDatabase admin --eval "db.runCommand({ping:1}).ok"`})
		}
	case "postgres":
		user, pass = val("POSTGRES_USER"), val("POSTGRES_PASSWORD")
		if pass == "" {
			return nil, nil
		}
		if user == "" {
			user = "postgres"
		}
		// Not 127.0.0.1: the image trusts every login from there. Its own address checks passwords.
		cmds = [][]string{{"sh", "-c", `PGPASSWORD="$UNBOTCH_LOGIN_PASS" psql -h "$(hostname -i | cut -d' ' -f1)" -U "$UNBOTCH_LOGIN_USER" -d postgres -tAc "select 1"`}}
	case "mysql":
		user, pass = val("MYSQL_USER"), val("MYSQL_PASSWORD")
		if pass == "" {
			user, pass = "root", val("MYSQL_ROOT_PASSWORD")
		}
		if pass == "" {
			return nil, nil
		}
		for _, c := range []string{"mysql", "mariadb"} {
			cmds = append(cmds, []string{"sh", "-c", `MYSQL_PWD="$UNBOTCH_LOGIN_PASS" ` + c + ` -h 127.0.0.1 -u "$UNBOTCH_LOGIN_USER" -e "select 1"`})
		}
	case "rabbitmq":
		user, pass = val("RABBITMQ_DEFAULT_USER"), val("RABBITMQ_DEFAULT_PASS")
		if pass == "" {
			return nil, nil
		}
		cmds = [][]string{{"sh", "-c", `rabbitmqctl -q authenticate_user "$UNBOTCH_LOGIN_USER" "$UNBOTCH_LOGIN_PASS"`}}
	case "redis":
		pass = val("REDIS_PASSWORD")
		if pass == "" {
			return nil, nil
		}
		cmds = [][]string{{"sh", "-c", `REDISCLI_AUTH="$UNBOTCH_LOGIN_PASS" redis-cli ping | grep -q PONG`}}
	case "clickhouse":
		user, pass = val("CLICKHOUSE_USER"), val("CLICKHOUSE_PASSWORD")
		if pass == "" {
			return nil, nil
		}
		if user == "" {
			user = "default"
		}
		cmds = [][]string{{"sh", "-c", `CLICKHOUSE_PASSWORD="$UNBOTCH_LOGIN_PASS" clickhouse-client -u "$UNBOTCH_LOGIN_USER" -q "select 1"`}}
	default:
		return nil, nil
	}
	return []string{"UNBOTCH_LOGIN_USER=" + user, "UNBOTCH_LOGIN_PASS=" + pass}, cmds
}

// waitReady waits until a started service accepts commands: its health check when it has one,
// else a command for the services unbotch knows, asked on inPort inside the container, else the
// app's port answering (port 0: its running state). A one-shot service that exits with 0 has
// done its job. Then it tries the app's login details.
func (s svcStart) waitReady(label, id, kind string, port, inPort int, login []string) {
	wait := serviceWait
	if s.kind == "container" && containerImages[kind].slow && os.Getenv("UNBOTCH_SERVICE_WAIT") == "" {
		wait *= 2
	}
	deadline := time.Now().Add(wait)
	said := false
	noTool := "" // the tools to ask it with that its image doesn't have
	for {
		st := strings.Fields(inspectState(id) + " - - -")
		state, code, health := st[0], st[1], st[2]
		ok := false
		switch {
		case state == "exited" && code == "0":
			term.Say(term.Green("services: ") + label + " ran and finished (exit 0): done")
			return
		case state == "exited" || state == "dead":
			sayStopped(label, id, code, login)
			return
		case health == "healthy":
			ok = true
		case health == "starting" && port > 0 && readyPage[kind] != "": // some images look at themselves only once in a while
			ok = pageAnswers(kind, port)
		case health == "starting" || health == "unhealthy":
		case state == "running" && readyCommands(kind, inPort) != nil && noTool == "":
			var known bool
			if ok, known, _ = askInside(nil, id, readyCommands(kind, inPort), execUser(kind)...); !known {
				noTool = toolNames(readyCommands(kind, inPort))
				continue // the port, then, at once
			}
		case state == "running" && noTool != "" && port == 0:
			term.Say(term.Yellow("services: ") + fmt.Sprintf("%s is running, but I couldn't check that it's ready: its image has no %s, and I don't know its port", label, noTool))
			return
		case state == "running" && port < 0:
		case state == "running":
			ok = port == 0 || checks.Listening("127.0.0.1:"+strconv.Itoa(port)) && (readyPage[kind] == "" || pageAnswers(kind, port))
		}
		if ok {
			break
		}
		if time.Now().After(deadline) {
			if port < 0 {
				term.Say(term.Yellow("services: ") + fmt.Sprintf("%s is still running after %s; if it's a one-time job, it hasn't finished", label, wait))
				return
			}
			if noTool != "" {
				term.Say(term.Yellow("services: ") + fmt.Sprintf("%s doesn't answer on port %d after %s, and its image has no %s to ask it more; the app may fail to connect", label, port, wait, noTool))
				return
			}
			term.Say(term.Yellow("services: ") + fmt.Sprintf("%s still isn't ready after %s; the app may fail to connect", label, wait))
			return
		}
		if !said && time.Until(deadline) < wait-5*time.Second {
			said = true
			term.Say(term.Dim("services: waiting for " + label + " to accept commands..."))
		}
		select {
		case <-s.run.stopping():
			return
		case <-time.After(time.Second):
		}
	}
	ready := label + " is ready"
	if noTool != "" {
		ready = fmt.Sprintf("%s answers on port %d (its image has no %s, so that's all I could check)", label, port, noTool)
	}
	if env, cmds := loginCommands(kind, login); cmds != nil {
		var ok, known bool
		var said string
		// A few tries: some images restart once after setting up their first user.
		for try := 0; try < loginTries; try++ {
			if ok, known, said = askInside(env, id, cmds, append(execUser(kind), "-e", "UNBOTCH_LOGIN_USER", "-e", "UNBOTCH_LOGIN_PASS")...); ok || !known {
				break
			}
			// The first setup can answer, and the container stop before the real start.
			if st := strings.Fields(inspectState(id) + " - -"); st[0] == "exited" || st[0] == "dead" {
				sayStopped(label, id, st[1], login)
				return
			}
			select {
			case <-s.run.stopping():
				return
			case <-time.After(2 * time.Second):
			}
		}
		switch {
		case !known:
			term.Say(term.Yellow("services: ") + ready + fmt.Sprintf("; I couldn't check the login details: its image has no %s", toolNames(cmds)))
			return
		case !ok && loginRefused.MatchString(said):
			msg := fmt.Sprintf("%s is up, but refuses the login details the app uses (from its .env).", label)
			if s.kind == "container" {
				msg += fmt.Sprintf(" The container was first set up with other details, and its volume %s keeps them."+
					" Use those in .env, or start over (this deletes its data): docker rm -f %s, then docker volume rm %s", s.volume, s.container, s.volume)
			}
			term.Say(term.Yellow("services: ") + msg)
			return
		case !ok:
			term.Say(term.Yellow("services: ") + ready + "; I couldn't check the login details: " + lastLines(scrub(said, login), 1))
			return
		}
	}
	term.Say(term.Green("services: ") + ready)
}

// sayStopped says that a container ended by itself, with the end of its log.
func sayStopped(label, id, code string, login []string) {
	term.Say(term.Red("services: ") + label + " stopped with exit " + code + ":\n" + scrub(dockerLogs(id), login))
}

// StopServices stops what this run started, by container id, and nothing else: not what was
// running before, and not what depends on it. It never removes a container or a volume.
func StopServices(started []startedSvc) {
	for _, st := range started {
		names, ids := []string{st.container}, []string{st.container}
		if st.container == "" {
			names, ids = nil, nil
			for _, n := range st.names {
				if id := composeIDOf(st.file, n); id != "" && !st.before[n] {
					names, ids = append(names, n), append(ids, id)
				}
			}
		}
		if len(ids) == 0 {
			continue
		}
		term.Say(term.Dim("services: stopping " + strings.Join(names, ", ") + ": docker stop " + strings.Join(ids, " ")))
		docker(nil, append([]string{"stop"}, ids...)...)
	}
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}

// existingContainer looks for the container Compose has for service name in file, and the host
// ports it publishes for target. known is false when Docker can't be asked; it never waits long.
func existingContainer(file, name string, target int) (id string, ports []int, known bool) {
	out, err := checks.DockerWithin(context.Background(), 10*time.Second, nil, "compose", "-f", file, "ps", "-a", "-q", name)
	if err != nil {
		return "", nil, false
	}
	if id = strings.TrimSpace(out); id == "" {
		return "", nil, true
	}
	ports, known = hostPortsKnown(id, target)
	return id, ports, known
}
