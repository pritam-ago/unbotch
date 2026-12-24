package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A compose service's name (mongo, redis) is an address only inside Docker's network. In .env
// it works for the app run by Compose, not for the app run on this machine, where the name
// doesn't exist: that's neither another machine nor a DNS problem.

// composeHost finds host among the services of the compose files from dir up to root.
func composeHost(root, dir, host string) (file string, svc composeSvc, ok bool) {
	if host == "" || strings.Contains(host, ".") {
		return "", composeSvc{}, false
	}
	for _, f := range composeFiles(root, dir) {
		for _, c := range readCompose(f) {
			if strings.EqualFold(c.Name, host) {
				return filepath.ToSlash(relTo(root, f)), c, true
			}
		}
	}
	return "", composeSvc{}, false
}

// publishedFor is the port on this machine that c publishes for target, the port the app asks
// for inside Docker's network; 0 when it publishes none.
func publishedFor(c composeSvc, target int) int {
	for _, p := range c.Ports {
		if p.Target == target && p.Published > 0 {
			return p.Published
		}
	}
	if p, ok := c.portFor(c.Service); ok {
		return p.Published
	}
	return 0
}

// envKeyNaming finds the .env line in dir whose value uses host as an address: "file:line KEY",
// as a need's From, or "".
func envKeyNaming(root, dir, host string) string {
	re := regexp.MustCompile(`(?i)(?:^|//|@|,)` + regexp.QuoteMeta(host) + `(?::\d+|/|$|,|\?)`)
	for _, name := range envFilesOf {
		f := filepath.Join(root, dir, name)
		for i, l := range readLines(f) {
			k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
			if ok && !strings.HasPrefix(k, "#") && re.MatchString(strings.Trim(strings.TrimSpace(v), `"'`)) {
				return fmt.Sprintf("%s:%d %s", filepath.ToSlash(filepath.Join(dir, name)), i+1, strings.TrimSpace(k))
			}
		}
	}
	return ""
}

var fromLine = regexp.MustCompile(`^(\S+):(\d+) (\w+)$`)

// envLineWith is the .env line from names ("api/.env:2 MONGO_URI"), with host (and its port)
// replaced by newHost:port. A password in it shows as ****: never printed. "" when from isn't
// one line of a file.
func envLineWith(root, from, host, newHost string, port int) string {
	m := fromLine.FindStringSubmatch(from)
	if m == nil {
		return ""
	}
	n, _ := strconv.Atoi(m[2])
	lines := readLines(filepath.Join(root, filepath.FromSlash(m[1])))
	if n < 1 || n > len(lines) {
		return ""
	}
	k, v, ok := strings.Cut(strings.TrimSpace(lines[n-1]), "=")
	if !ok {
		return ""
	}
	v = strings.Trim(strings.TrimSpace(v), `"'`)
	addr := newHost
	if port > 0 {
		addr += ":" + strconv.Itoa(port)
	}
	re := regexp.MustCompile(`(?i)(^|//|@|,)` + regexp.QuoteMeta(host) + `\b(?::\d+)?`)
	v = re.ReplaceAllString(v, "${1}"+addr)
	v = regexp.MustCompile(`(//[^:@/]+:)[^@/]+@`).ReplaceAllString(v, "${1}****@")
	return strings.TrimSpace(k) + "=" + v
}

// envLinePort is the .env line from names, with port oldPort changed to newPort, any password
// shown as ****; "" when from isn't one line of a file, or the line has no such port.
func envLinePort(root, from string, oldPort, newPort int) string {
	m := fromLine.FindStringSubmatch(from)
	if m == nil {
		return ""
	}
	v := envValue(root, m[1], m[2])
	re := regexp.MustCompile(`:` + strconv.Itoa(oldPort) + `\b`)
	if !re.MatchString(v) {
		return ""
	}
	v = re.ReplaceAllString(v, ":"+strconv.Itoa(newPort))
	v = regexp.MustCompile(`(//[^:@/]+:)[^@/]+@`).ReplaceAllString(v, "${1}****@")
	return m[3] + "=" + v
}

// composeNameNote says that host, a compose service, only works inside Docker's network, and
// what to use outside it: the .env line with localhost and the port the service publishes.
func composeNameNote(root, dir, file string, c composeSvc, host string, port int, from string) string {
	msg := fmt.Sprintf("%s is a service in %s: that name only works inside Docker's network.", host, file)
	pub := publishedFor(c, port)
	if from == "" {
		from = envKeyNaming(root, dir, host)
	}
	key := "the app's settings"
	if m := fromLine.FindStringSubmatch(from); m != nil {
		key = m[3] + " in " + m[1]
	}
	if pub == 0 {
		target := port
		if target == 0 {
			target, _ = strconv.Atoi(servicePort[c.Service])
		}
		return msg + fmt.Sprintf(" %s publishes no port for %s, so nothing outside Docker can reach it. Publish one in %s (under %s, ports: - \"%d:%d\"), then use localhost:%d in %s",
			file, host, file, host, target, target, target, key)
	}
	if line := envLineWith(root, from, host, "localhost", pub); line != "" {
		if strings.Contains(line, "****") {
			return msg + fmt.Sprintf(" Outside it, use localhost and the port it publishes, %d. In %s: %s (keep your password where **** is)", pub, strings.SplitN(from, ":", 2)[0], line)
		}
		return msg + fmt.Sprintf(" Outside it, use localhost and the port it publishes, %d. In %s: %s", pub, strings.SplitN(from, ":", 2)[0], line)
	}
	return msg + fmt.Sprintf(" Outside it, use localhost:%d, the port it publishes, in %s", pub, key)
}

// composeNameRule: a program run on this machine looked up a compose service's name.
func composeNameRule(t *Target, r *Result) *Diagnosis {
	host := lookupFailed(r.out)
	file, c, ok := composeHost(".", ".", host)
	if !ok {
		return nil
	}
	from := envKeyNaming(".", ".", host)
	port := 0
	if m := fromLine.FindStringSubmatch(from); m != nil {
		if v := envValue(".", m[1], m[2]); v != "" {
			if pm := regexp.MustCompile(`(?:^|//|@)` + regexp.QuoteMeta(host) + `:(\d+)`).FindStringSubmatch(v); pm != nil {
				port, _ = strconv.Atoi(pm[1])
			}
		}
	}
	if port == 0 {
		port, _ = strconv.Atoi(servicePort[c.Service])
	}
	note := composeNameNote(".", ".", file, c, host, port, from)
	cause, rest, _ := strings.Cut(note, ". ")
	d := &Diagnosis{Cause: cause}
	if rest != "" {
		d.advise("%s", rest)
	}
	return d
}

// envValue is the value on line n of file (relative to root).
func envValue(root, file, n string) string {
	i, _ := strconv.Atoi(n)
	lines := readLines(filepath.Join(root, filepath.FromSlash(file)))
	if i < 1 || i > len(lines) {
		return ""
	}
	_, v, _ := strings.Cut(lines[i-1], "=")
	return strings.Trim(strings.TrimSpace(v), `"'`)
}

// envSettingsFor names the .env settings in this folder that hold path, or a path inside it, or
// a folder it's inside: "UPLOAD_DIR in .env". Only names: values are never shown.
func envSettingsFor(path string) []string {
	clean := func(p string) string { return strings.TrimRight(filepath.ToSlash(p), "/") }
	path = clean(path)
	if len(path) < 2 {
		return nil
	}
	var out []string
	for _, name := range envFilesOf {
		for _, l := range readLines(name) {
			k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
			v = clean(strings.Trim(strings.TrimSpace(v), `"'`))
			if !ok || strings.HasPrefix(k, "#") || len(v) < 2 {
				continue
			}
			if v == path || strings.HasPrefix(v, path+"/") || strings.HasPrefix(path, v+"/") {
				if s := strings.TrimSpace(k) + " in " + name; !contains(out, s) && len(out) < 3 {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// tracePathToEnv adds to d the .env settings a path comes from, and what to do about them.
func tracePathToEnv(d *Diagnosis, path string) {
	if s := envSettingsFor(path); len(s) > 0 {
		d.check("that path comes from %s", strings.Join(s, ", "))
		d.advise("set it to a folder this user can create and write to, like one inside the project")
	}
}
