package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// need is a service a part needs, and where that was found. Host and From never hold login
// details: only a host name, a port, and a file, line and key.
type need struct {
	Service string // a key of servicePort, like "mongodb" or "s3"
	Host    string // "" for this machine
	Port    int
	Remote  bool   // on another machine: nothing to start here
	Compose string // Host is a service in this compose file: an address only inside Docker's network
	From    string // "server/.env:2 MONGODB_URI", "worker/w.js:1", "package", "docker-compose.yml"
	ByPort  bool   // only the port says which service: "usually"
	Usual   bool   // nothing names the port: it's the service's usual one, a guess
}

// expects says which port the app wants the service on, and how that's known: from a setting,
// or, when nothing names one, the service's usual port, said as that.
func (n need) expects() string {
	if n.Usual {
		return fmt.Sprintf("would use %s's usual port, %d (nothing in its settings names a port)", serviceLabel(n.Service), n.Port)
	}
	if n.From == "" {
		return fmt.Sprintf("expects %s on port %d", serviceLabel(n.Service), n.Port)
	}
	return fmt.Sprintf("expects %s on port %d (%s)", serviceLabel(n.Service), n.Port, n.From)
}

func (n need) String() string {
	s := serviceLabel(n.Service)
	if n.ByPort {
		s = "usually " + s
	}
	if n.Compose != "" {
		return fmt.Sprintf("%s at %s:%d (a service in %s)", s, n.Host, n.Port, n.Compose)
	}
	if n.Remote {
		return fmt.Sprintf("%s at %s:%d", s, n.Host, n.Port)
	}
	if n.Usual {
		return fmt.Sprintf("%s on its usual port, %d", s, n.Port)
	}
	return fmt.Sprintf("%s on port %d", s, n.Port)
}

// serviceKinds says how to recognise each service: its URL schemes and its images.
var serviceKinds = []struct {
	name    string
	schemes []string
	images  []string // the image's name, after any registry and owner
}{
	{"mongodb", []string{"mongodb", "mongodb+srv"}, []string{"mongo", "mongodb-community-server"}},
	{"postgres", []string{"postgres", "postgresql", "postgis"}, []string{"postgres", "postgis", "timescaledb"}},
	{"mysql", []string{"mysql", "mariadb", "mysqlx"}, []string{"mysql", "mariadb"}},
	{"redis", []string{"redis", "rediss"}, []string{"redis", "redis-stack", "valkey", "keydb"}},
	{"rabbitmq", []string{"amqp", "amqps"}, []string{"rabbitmq"}},
	{"kafka", []string{"kafka"}, []string{"kafka", "cp-kafka", "redpanda"}},
	{"elasticsearch", nil, []string{"elasticsearch", "opensearch"}},
	{"nats", []string{"nats"}, []string{"nats"}},
	{"s3", []string{"s3"}, []string{"minio"}},
	{"mail", []string{"smtp", "smtps"}, []string{"mailpit", "mailhog"}},
	{"memcached", []string{"memcached", "memcache"}, []string{"memcached"}},
	{"meilisearch", nil, []string{"meilisearch"}},
}

func serviceOfScheme(scheme string) string {
	for _, k := range serviceKinds {
		if contains(k.schemes, strings.ToLower(scheme)) {
			return k.name
		}
	}
	return ""
}

func serviceOfImage(image string) string {
	name := image
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.IndexAny(name, ":@"); i >= 0 {
		name = name[:i]
	}
	for _, k := range serviceKinds {
		if contains(k.images, strings.ToLower(name)) {
			return k.name
		}
	}
	return ""
}

// serviceAtPort names the service a port usually belongs to, or "".
func serviceAtPort(port int) string {
	for _, s := range sortedKeys(servicePort) {
		if servicePort[s] == strconv.Itoa(port) {
			return s
		}
	}
	return ""
}

// serviceLabel is a service's name for people.
func serviceLabel(s string) string {
	if n := serviceNames[s]; n != "" {
		return n
	}
	return s
}

// localHost says whether a host name means this machine.
func localHost(h string) bool {
	h = strings.Trim(strings.ToLower(h), "[]")
	return h == "localhost" || strings.HasPrefix(h, "127.") || h == "0.0.0.0" || h == "::1" || h == "::" || h == "host.docker.internal"
}

var (
	// scheme://[login@]host[:port]: the login is skipped, never kept.
	urlAddr = regexp.MustCompile(`(?i)\b([a-z][a-z0-9+.-]*)://(?:[^@/\s'"]*@)?(\[[0-9a-f:.]+\]|[a-z0-9._-]+)(?::(\d{2,5}))?`)
	// host:port with no scheme, for local hosts only.
	bareAddr = regexp.MustCompile(`(?i)(?:^|[^\w./@:-])(localhost|127\.0\.0\.1|0\.0\.0\.0|\[::1\]):(\d{2,5})\b`)
	// an object with host and port, like { host: 'localhost', port: 1025 }
	hostPortPair = regexp.MustCompile(`(?i)host\s*:\s*['"](localhost|127\.0\.0\.1)['"]\s*,\s*port\s*:\s*(\d{2,5})\b`)
)

// addressesIn finds service addresses in s. A service is known by its scheme, or else by its
// port ("usually"). keyHint is the setting's name, which can say what an http address is for.
func addressesIn(s, keyHint string) []need {
	var found []need
	for _, m := range urlAddr.FindAllStringSubmatch(s, -1) {
		scheme, host := strings.ToLower(m[1]), m[2]
		port, _ := strconv.Atoi(m[3])
		svc := serviceOfScheme(scheme)
		byPort := false
		if svc == "" && regexp.MustCompile(`(?i)S3|MINIO|BUCKET`).MatchString(keyHint) && (scheme == "http" || scheme == "https") {
			svc = "s3"
		}
		if svc == "" {
			if port == 0 {
				continue
			}
			if svc, byPort = serviceAtPort(port), true; svc == "" {
				continue
			}
		}
		if port == 0 {
			if scheme == "mongodb+srv" || svc == "s3" {
				port = map[string]int{"mongodb": 27017, "s3": 443}[svc]
			} else {
				port, _ = strconv.Atoi(servicePort[svc])
			}
		}
		if svc == "s3" && !localHost(host) && port == 443 {
			continue // AWS itself: nothing to check or start
		}
		n := need{Service: svc, Port: port, ByPort: byPort}
		if !localHost(host) || scheme == "mongodb+srv" {
			n.Remote, n.Host = true, strings.ToLower(host)
		}
		found = append(found, n)
	}
	if len(found) > 0 {
		return found
	}
	for _, re := range []*regexp.Regexp{bareAddr, hostPortPair} {
		for _, m := range re.FindAllStringSubmatch(s, -1) {
			port, _ := strconv.Atoi(m[2])
			if svc := serviceAtPort(port); svc != "" {
				found = append(found, need{Service: svc, Port: port, ByPort: true})
			}
		}
	}
	return found
}

// envEntry is one line of a .env file.
type envEntry struct {
	key, value string
	line       int
}

// envEntries reads a .env file with line numbers, as parseEnvFile does.
func envEntries(p string) []envEntry {
	var out []envEntry
	for i, l := range readLines(p) {
		if kv := parseEnvFile1(l); kv != nil {
			out = append(out, envEntry{kv[0], kv[1], i + 1})
		}
	}
	return out
}

// parseEnvFile1 parses one .env line into key and value, or nil.
func parseEnvFile1(l string) []string {
	l = strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(l, "\ufeff")), "export ")
	k, v, ok := strings.Cut(l, "=")
	k = strings.TrimSpace(k)
	if !ok || strings.HasPrefix(k, "#") || k == "" {
		return nil
	}
	v = strings.TrimSpace(v)
	if len(v) > 1 && (v[0] == '"' || v[0] == '\'') && strings.IndexByte(v[1:], v[0]) >= 0 {
		v = v[1 : 1+strings.IndexByte(v[1:], v[0])]
	} else if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return []string{k, v}
}

// envFilesOf are the .env files a part reads, most specific first; a fresh clone has only an
// example.
var envFilesOf = []string{".env.local", ".env.development.local", ".env.development", ".env", ".env.example", ".env.sample"}

// findNeeds works out the services the part in dir (relative to root) needs: from addresses in
// its .env, default addresses in its source, its packages (names, at their usual port) and the
// compose files above it. Addresses of the project's own parts (partPorts) aren't services.
func findNeeds(root, dir string, names []string, partPorts []int) []need {
	byService := map[string]need{}
	var remote []need
	add := func(n need) {
		if containsInt(partPorts, n.Port) && !n.Remote {
			return
		}
		if n.Remote {
			if f, _, ok := composeHost(root, dir, n.Host); ok {
				n.Compose = f
			}
			for _, r := range remote {
				if r.Service == n.Service && r.Host == n.Host && r.Port == n.Port {
					return
				}
			}
			remote = append(remote, n)
			return
		}
		if _, ok := byService[n.Service]; !ok {
			byService[n.Service] = n
		}
	}
	rel := func(f string) string { return filepath.ToSlash(filepath.Join(dir, f)) }

	// 1. .env files: the first one with settings counts, as dotenv loads just one.
	for _, f := range envFilesOf {
		entries := envEntries(filepath.Join(root, dir, f))
		if len(entries) == 0 {
			continue
		}
		hosts := map[string]envEntry{}
		for _, e := range entries {
			for _, n := range addressesIn(e.value, e.key) {
				n.From = fmt.Sprintf("%s:%d %s", rel(f), e.line, e.key)
				add(n)
			}
			if strings.HasSuffix(e.key, "_HOST") {
				hosts[strings.TrimSuffix(e.key, "_HOST")] = e
			}
		}
		for _, e := range entries { // X_HOST and X_PORT
			h, ok := hosts[strings.TrimSuffix(e.key, "_PORT")]
			port, err := strconv.Atoi(e.value)
			if !strings.HasSuffix(e.key, "_PORT") || !ok || err != nil {
				continue
			}
			svc := serviceAtPort(port)
			if svc == "" {
				continue
			}
			n := need{Service: svc, Port: port, ByPort: true, From: fmt.Sprintf("%s:%d %s and %s", rel(f), h.line, h.key, e.key)}
			if !localHost(h.value) {
				n.Remote, n.Host = true, strings.ToLower(h.value)
			}
			add(n)
		}
		break
	}

	// 2. Default addresses in the source, for what .env didn't say.
	sourceAddresses(filepath.Join(root, dir), func(file string, line int, n need) {
		n.From = fmt.Sprintf("%s:%d", rel(file), line)
		add(n)
	})

	// 3. Packages and RUN.md: the usual port, unless an address already says where it is.
	for _, s := range names {
		placed := false
		for _, r := range remote {
			placed = placed || r.Service == s
		}
		if p, err := strconv.Atoi(servicePort[s]); err == nil && !placed {
			add(need{Service: s, Port: p, From: "package", Usual: true})
		}
	}

	var keys []string
	for s := range byService {
		keys = append(keys, s)
	}
	sort.Strings(keys)
	var out []need
	for _, s := range keys {
		out = append(out, byService[s])
	}
	sort.Slice(remote, func(i, j int) bool { return remote[i].Service+remote[i].Host < remote[j].Service+remote[j].Host })
	return append(out, remote...)
}

var sourceExts = []string{".js", ".mjs", ".cjs", ".ts", ".mts", ".cts", ".jsx", ".tsx", ".go", ".py"}

// sourceAddresses finds service addresses written in quotes in a part's source, three folders
// deep, outside tests and dependencies.
func sourceAddresses(dir string, found func(file string, line int, n need)) {
	quoted := regexp.MustCompile("['\"`]([^'\"`\\s]*(?:://|localhost:|127\\.0\\.0\\.1:)[^'\"`\\s]*)['\"`]")
	filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if e.IsDir() {
			if p != dir && (scanSkip[e.Name()] || strings.HasPrefix(e.Name(), ".") || strings.Count(filepath.ToSlash(rel), "/") >= 2) {
				return filepath.SkipDir
			}
			return nil
		}
		if !contains(sourceExts, filepath.Ext(p)) || testFile.MatchString(e.Name()) {
			return nil
		}
		if st, _ := e.Info(); st == nil || st.Size() > 512<<10 {
			return nil
		}
		for i, l := range readLines(p) {
			var ns []need
			for _, m := range quoted.FindAllStringSubmatch(l, -1) {
				ns = append(ns, addressesIn(m[1], "")...)
			}
			if len(ns) == 0 {
				ns = addressesIn(l, "") // { host: 'localhost', port: 1025 }
				ns = onlyByPair(ns, l)
			}
			for _, n := range ns {
				found(filepath.ToSlash(rel), i+1, n)
			}
		}
		return nil
	})
}

// onlyByPair keeps what a whole line gave only when it's a host and port pair.
func onlyByPair(ns []need, line string) []need {
	if hostPortPair.MatchString(line) {
		return ns
	}
	return nil
}

// ---- compose files ----

var composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"}

// composeFiles lists the compose files in dir (relative to root) and each folder above it, up to
// root: the nearest first.
func composeFiles(root, dir string) []string {
	var out []string
	root = filepath.Clean(root)
	for d := filepath.Clean(filepath.Join(root, dir)); ; d = filepath.Dir(d) {
		for _, n := range composeNames {
			if f := filepath.Join(d, n); exists(f) {
				out = append(out, f)
			}
		}
		if d == root || filepath.Dir(d) == d || !strings.HasPrefix(d, root) {
			break
		}
	}
	return out
}

// relTo is p relative to root, or p.
func relTo(root, p string) string {
	if r, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return p
}

type composePort struct {
	Host              string
	Published, Target int
	Line              int
	Var, VarFrom      string // the variable that set Published, and where from: shell, .env or default
}

type composeSvc struct {
	Name, Image, Service string // Service: what the image is, like "mongodb"
	Line                 int
	Ports                []composePort
	DependsOn            []string
}

// readCompose reads the services of a compose file, with their published ports worked out as
// Compose does: the shell's variables, then the .env beside the file, then the default.
func readCompose(file string) []composeSvc {
	lines := readLines(file)
	env := parseEnvFile(filepath.Join(filepath.Dir(file), ".env"))
	indent := func(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }
	var out []composeSvc
	var cur *composeSvc
	inServices, svcIndent, inPorts, portsIndent := false, -1, false, 0
	inDeps, depsIndent, depIndent := false, 0, -1
	var long *composePort
	for i, raw := range lines {
		l := strings.TrimRight(raw, "\r")
		body := strings.TrimSpace(l)
		if body == "" || strings.HasPrefix(body, "#") {
			continue
		}
		ind := indent(l)
		if ind == 0 {
			inServices = strings.HasPrefix(body, "services:")
			cur, inPorts = nil, false
			continue
		}
		if !inServices {
			continue
		}
		if svcIndent < 0 {
			svcIndent = ind
		}
		if ind == svcIndent && strings.HasSuffix(body, ":") {
			out = append(out, composeSvc{Name: strings.TrimSuffix(body, ":"), Line: i + 1})
			cur, inPorts, inDeps, long = &out[len(out)-1], false, false, nil
			continue
		}
		if cur == nil {
			continue
		}
		if inDeps {
			if ind <= depsIndent {
				inDeps = false
			} else {
				if depIndent < 0 {
					depIndent = ind
				}
				if item, ok := strings.CutPrefix(body, "- "); ok { // - minio
					cur.DependsOn = append(cur.DependsOn, strings.Trim(strings.TrimSpace(stripComment(item)), `"'`))
				} else if ind == depIndent && strings.HasSuffix(body, ":") { // minio:  (with a condition below)
					cur.DependsOn = append(cur.DependsOn, strings.TrimSuffix(body, ":"))
				}
				continue
			}
		}
		if inPorts && ind <= portsIndent {
			inPorts, long = false, nil
		}
		if k, v, _ := strings.Cut(body, ":"); !inPorts && k == "depends_on" {
			if f := strings.TrimSpace(stripComment(v)); strings.HasPrefix(f, "[") {
				for _, d := range strings.Split(strings.Trim(f, "[]"), ",") {
					cur.DependsOn = append(cur.DependsOn, strings.Trim(strings.TrimSpace(d), `"'`))
				}
			} else {
				inDeps, depsIndent, depIndent = true, ind, -1
			}
			continue
		}
		if inPorts && ind <= portsIndent {
			inPorts, long = false, nil
		}
		k, v, _ := strings.Cut(body, ":")
		v = stripComment(v)
		switch {
		case !inPorts && k == "image":
			cur.Image = strings.Trim(strings.TrimSpace(v), `"'`)
			cur.Service = serviceOfImage(cur.Image)
		case !inPorts && k == "ports":
			if f := strings.TrimSpace(v); strings.HasPrefix(f, "[") { // ports: ["8025:8025", "1025:1025"]
				for _, item := range strings.Split(strings.Trim(f, "[]"), ",") {
					if p, ok := shortPort(strings.Trim(strings.TrimSpace(item), `"'`), env, i+1); ok {
						cur.Ports = append(cur.Ports, p)
					}
				}
				continue
			}
			inPorts, portsIndent = true, ind
		case inPorts && strings.HasPrefix(body, "- "):
			item := strings.TrimSpace(strings.TrimPrefix(stripComment(body), "- "))
			if ik, iv, ok := strings.Cut(item, ":"); ok && regexp.MustCompile(`^\w+$`).MatchString(ik) && !regexp.MustCompile(`^\d`).MatchString(ik) {
				cur.Ports = append(cur.Ports, composePort{Line: i + 1}) // long syntax: - target: 6379
				long = &cur.Ports[len(cur.Ports)-1]
				longField(long, ik, iv, env)
				continue
			}
			if p, ok := shortPort(strings.Trim(item, `"'`), env, i+1); ok {
				cur.Ports = append(cur.Ports, p)
			}
			long = nil
		case inPorts && long != nil:
			longField(long, k, v, env)
		}
	}
	for i := range out {
		if out[i].Ports != nil {
			for j := range out[i].Ports {
				if out[i].Ports[j].Published == 0 {
					out[i].Ports[j].Published = out[i].Ports[j].Target
				}
			}
		}
	}
	return out
}

func stripComment(s string) string {
	if i := strings.Index(s, " #"); i >= 0 {
		return s[:i]
	}
	return s
}

func longField(p *composePort, k, v string, env map[string]string) {
	v = strings.Trim(strings.TrimSpace(v), `"'`)
	val, name, from := expandVar(v, env)
	n, _ := strconv.Atoi(val)
	switch strings.TrimSpace(k) {
	case "target":
		p.Target = n
	case "published":
		p.Published, p.Var, p.VarFrom = n, name, from
	case "host_ip":
		p.Host = val
	}
}

var composeVar = regexp.MustCompile(`\$\{(\w+)(?:(:?-)([^}]*))?\}|\$(\w+)`)

// expandVar fills in variables as Compose does. It returns the result, and the variable used
// and where its value came from: "shell", ".env" or "default".
func expandVar(s string, env map[string]string) (out, name, from string) {
	out = composeVar.ReplaceAllStringFunc(s, func(m string) string {
		g := composeVar.FindStringSubmatch(m)
		v := g[1] + g[4]
		name = v
		val, set := os.LookupEnv(v)
		if set && (val != "" || g[2] != ":-") {
			from = "shell"
			return val
		}
		if ev, ok := env[v]; ok && (ev != "" || g[2] != ":-") {
			from = ".env"
			return ev
		}
		from = "default"
		return g[3]
	})
	return out, name, from
}

// shortPort reads "[host:]published:target[/proto]", "target", or a range's first port.
func shortPort(s string, env map[string]string, line int) (composePort, bool) {
	s, name, from := expandVar(s, env)
	s = strings.SplitN(s, "/", 2)[0]
	parts := strings.Split(s, ":")
	if strings.HasPrefix(s, "[") { // [::1]:5432:5432
		if i := strings.Index(s, "]:"); i > 0 {
			parts = append([]string{s[:i+1]}, strings.Split(s[i+2:], ":")...)
		}
	}
	first := func(x string) int { n, _ := strconv.Atoi(strings.SplitN(x, "-", 2)[0]); return n }
	p := composePort{Line: line, Var: name, VarFrom: from}
	switch len(parts) {
	case 1:
		p.Target = first(parts[0])
		p.Published = p.Target
	case 2:
		p.Published, p.Target = first(parts[0]), first(parts[1])
	case 3:
		p.Host, p.Published, p.Target = parts[0], first(parts[1]), first(parts[2])
	default:
		return p, false
	}
	return p, p.Target > 0
}

// portMismatches says where the app and a compose file disagree on a service's port, naming
// both files and lines. When a variable sets the compose port, it gives the .env line to add.
// It never edits a file.
func portMismatches(root, dir string, ns []need) []string {
	var out []string
	files := composeFiles(root, dir)
	for _, n := range ns {
		if n.Remote || n.From == "package" || n.From == "" {
			continue
		}
		usual, _ := strconv.Atoi(servicePort[n.Service])
	files:
		for _, f := range files {
			for _, s := range readCompose(f) {
				if s.Service != n.Service {
					continue
				}
				for _, p := range s.Ports {
					if p.Target != usual && len(s.Ports) > 1 {
						continue
					}
					if p.Published == n.Port {
						break files // they agree
					}
					cf := filepath.ToSlash(relTo(root, f))
					msg := fmt.Sprintf("%s expects %s on port %d (%s), but %s:%d publishes it on %d.",
						filepath.Base(filepath.Join(root, dir)), serviceLabel(n.Service), n.Port, n.From, cf, p.Line, p.Published)
					if dir == "." || dir == "" {
						msg = fmt.Sprintf("this app expects %s on port %d (%s), but %s:%d publishes it on %d.",
							serviceLabel(n.Service), n.Port, n.From, cf, p.Line, p.Published)
					}
					if fix := composePortFix(root, f, p, n.Port); fix != "" {
						msg += " " + fix + "."
					} else {
						msg += fmt.Sprintf(" Change one of them so they match.")
					}
					msg += replacedByPortChange(f, s.Name, p, n)
					out = append(out, msg)
					break files
				}
			}
		}
	}
	return out
}

// composePortFix says how to make a compose file publish p on port instead, when a variable sets
// it: the line to add or change, and where. "" when the port is written in the file itself.
func composePortFix(root, f string, p composePort, port int) string {
	envFile := filepath.ToSlash(relTo(root, filepath.Join(filepath.Dir(f), ".env")))
	switch p.VarFrom {
	case "default":
		return fmt.Sprintf("It takes that port from %s, which isn't set. To publish it on %d, add this line to %s (the .env beside %s): %s=%d",
			p.Var, port, envFile, filepath.Base(f), p.Var, port)
	case ".env":
		return fmt.Sprintf("It takes that port from %s in %s (the .env beside %s). To publish it on %d, set it there: %s=%d",
			p.Var, envFile, filepath.Base(f), port, p.Var, port)
	case "shell":
		return fmt.Sprintf("It takes that port from %s, set in your shell. To publish it on %d: %s=%d", p.Var, port, p.Var, port)
	}
	return ""
}

// needName splits a RUN.md need, "mongodb" or "mongodb:27018", into the service and its port:
// the usual one when none is given.
func needName(s string) (string, int) {
	svc, p, ok := strings.Cut(strings.TrimSpace(s), ":")
	port, err := strconv.Atoi(p)
	if !ok || err != nil {
		port, _ = strconv.Atoi(servicePort[svc])
	}
	return svc, port
}

// partPorts lists the ports the parts serve on.
func partPorts(parts []*Part) []int {
	var ports []int
	for _, p := range parts {
		if p.Port > 0 {
			ports = append(ports, p.Port)
		}
		ports = append(ports, p.MorePorts...)
	}
	return ports
}

// placeNeeds fills in each part's needs from findNeeds: a port when it isn't the usual one, and
// remote services apart.
func placeNeeds(root string, pl *Plan) {
	ports := partPorts(pl.Parts)
	for _, p := range pl.Parts {
		ns := findNeeds(root, p.Folder, p.Needs, ports)
		old := p.Why["needs"]
		p.Needs, p.Remote = nil, nil
		var why []string
		for _, n := range ns {
			if n.Remote {
				r := fmt.Sprintf("%s at %s:%d", n.Service, n.Host, n.Port)
				if n.Compose != "" {
					r += " (a service in " + n.Compose + ")"
				}
				p.Remote = append(p.Remote, r)
				continue
			}
			name := n.Service
			if strconv.Itoa(n.Port) != servicePort[n.Service] {
				name += ":" + strconv.Itoa(n.Port)
			}
			p.Needs = append(p.Needs, name)
			if n.From != "package" {
				why = append(why, n.From)
			}
		}
		if old != "" {
			why = append([]string{old}, why...)
		}
		if len(p.Needs) > 0 {
			p.guess("needs", strings.Join(why, "; "))
		}
		if len(p.Remote) > 0 {
			p.guess("remote", "its .env")
		}
	}
}

// needsOf works out what an unbotch up part needs, from RUN.md's needs and its files.
func needsOf(p *upPart, all []*upPart) []need {
	var parts []*Part
	for _, q := range all {
		parts = append(parts, q.Part)
	}
	var names []string
	for _, n := range p.Needs {
		svc, _ := needName(n)
		names = append(names, svc)
	}
	root := p.root
	if root == "" {
		root = filepath.Dir(p.dir)
	}
	ns := findNeeds(root, p.Folder, names, partPorts(append(parts, p.Part)))
	for _, n := range p.Needs { // RUN.md's own port, where the files don't say
		svc, port := needName(n)
		if !strings.Contains(n, ":") {
			continue // "mongodb" names no port: still only the usual one
		}
		for i := range ns {
			if ns[i].Service == svc && ns[i].From == "package" {
				ns[i].Port, ns[i].From, ns[i].Usual = port, "RUN.md", false
			}
		}
	}
	return ns
}

// replacedByPortChange warns, beside advice to change a compose port, that the next docker
// compose up then replaces the service's container if it exists, and gives the way that keeps
// it. When Docker can't be asked, it says so as a possibility.
func replacedByPortChange(file, name string, p composePort, n need) string {
	keep := fmt.Sprintf("use port %d in the app instead", p.Published)
	if n.From != "" && n.From != "package" {
		keep = fmt.Sprintf("use port %d in the app instead (%s)", p.Published, n.From)
	}
	id, ports, known := existingContainer(file, name, p.Target)
	switch {
	case !known:
		return fmt.Sprintf(" Warning: if %s already exists in Docker, the next docker compose up after that change replaces it, deleting what it keeps outside a volume; to keep it as it is, %s.", name, keep)
	case id == "":
		return ""
	}
	on := ""
	if len(ports) > 0 {
		on = fmt.Sprintf(" on port %d", ports[0])
		keep = strings.Replace(keep, strconv.Itoa(p.Published), strconv.Itoa(ports[0]), 1)
	}
	return fmt.Sprintf(" But %s already exists in Docker%s: after that change, the next docker compose up replaces it. %s To keep it as it is, %s.",
		name, on, keptOnRecreate(name, id), keep)
}
