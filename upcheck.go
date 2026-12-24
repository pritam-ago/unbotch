package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// upSay prints one short line for a part's step.
func upSay(p *upPart, step, msg string) {
	mark := ""
	if theme.depth != depthNone { // marks come with colour, so a verdict never rests on colour alone
		mark = stepMark(step, msg)
	}
	say(partLabel(p.Name, 10) + " " + dim(fmt.Sprintf("%-8s", step)) + " " + mark + msg)
}

// stepMark is a check mark or a cross, and a space, for the steps that end well or badly.
func stepMark(step, msg string) string {
	plain := ansi.ReplaceAllString(msg, "")
	switch {
	case step == "ready" && !strings.Contains(plain, "isn't connected"), step == "check" && plain == "ok",
		strings.HasPrefix(plain, "passed"):
		return markOK() + " "
	case step == "skipped", step == "stopped" && !strings.HasPrefix(plain, "exit 0"),
		strings.Contains(plain, "failed"), strings.Contains(plain, "isn't connected"):
		return markBad() + " "
	}
	return ""
}

// warn prints a warning from a part's check, and counts it.
func (p *upPart) warn(msg string) {
	upSay(p, "check", msg)
	p.warnings++
}

// checkSummary is the check line after the checks: ok, or how many warnings.
func checkSummary(warnings int) string {
	switch warnings {
	case 0:
		return "ok"
	case 1:
		return yellow("1 warning")
	}
	return yellow(fmt.Sprintf("%d warnings", warnings))
}

// checkPart checks what a part needs before it starts. It returns why the part can't start,
// or "", and prints warnings for the rest. taken holds the ports earlier parts claimed.
func checkPart(p *upPart, all []*upPart, taken map[int]string) string {
	// Tools: the first word of each command.
	seen := map[string]bool{}
	for _, cmd := range append([]string{p.Install, p.Build, p.Test, p.Run}, p.Setup...) {
		f := strings.Fields(cmd)
		if len(f) == 0 || seen[f[0]] || strings.ContainsAny(f[0], `/\`) {
			continue
		}
		seen[f[0]] = true
		if !has(f[0]) {
			if f[0] == "pnpm" || f[0] == "yarn" {
				root := p.root
				if root == "" {
					root = filepath.Dir(p.dir)
				}
				node := nodeVersionNow()
				how := managerInstall(f[0], node, packageManagerField(root, p.dir))
				if !strings.HasPrefix(how, "npm ") && !strings.HasPrefix(how, "corepack ") {
					return f[0] + " isn't installed, or isn't on your PATH. " + how
				}
				if node != "" {
					how += ", for Node " + node
				}
				return f[0] + " isn't installed, or isn't on your PATH. To install it: " + how
			}
			return f[0] + " isn't installed, or isn't on your PATH"
		}
	}
	if p.kind == "node" && !has("node") {
		return "node isn't installed, or isn't on your PATH"
	}

	// Ports: free, and not wanted by another part. A busy one gets the fixes plain unbotch offers.
	for i, port := range append([]int{p.Port}, p.MorePorts...) {
		if port == 0 {
			continue
		}
		if other := taken[port]; other != "" {
			return fmt.Sprintf("%s wants port %d too. Give one of them another port in RUN.md", other, port)
		}
		if bindErr(port) != nil {
			d := explainPort(port, nil)
			why := fmt.Sprintf("port %d is busy: %s", port, strings.Join(append([]string{d.Cause}, d.Checks...), "; "))
			upSay(p, "check", yellow(why))
			if !fixBusyPort(p, all, port, i == 0, d, taken) {
				return fmt.Sprintf("port %d is busy, and nothing was changed", port)
			}
			if i == 0 {
				port = p.Port // it may have moved
			}
		}
		taken[port] = p.Name
	}

	// .env: offered from a sample beside it (.env.example, .env.sample, ...), in the part's
	// folder or a folder it runs, never overwritten.
	for _, s := range envSamplesNear(p.dir) {
		env, example := s.target, s.sample
		tgt, smp := relSlash(p.dir, env), relSlash(p.dir, example)
		if !exists(env) {
			if questions.confirm(fmt.Sprintf("%s: there's no %s, only %s. Create %s from it?", p.Name, tgt, smp, tgt)) == yes {
				if err := copyNew(example, env); err != nil {
					p.warn(yellow("couldn't create "+tgt+": ") + err.Error())
				} else {
					upSay(p, "check", "created "+tgt+" from "+smp+". Fill in its values if they're placeholders")
				}
			} else {
				p.warn(yellow("no "+tgt+": ") + "the app may miss its settings")
			}
		}
		if names := emptyInBoth(env, example); len(names) > 0 {
			list := strings.Join(names, ", ")
			if questions.wait(p.Name + ": fill in " + list + " in " + tgt + ", then press Enter") {
				if names = emptyInBoth(env, example); len(names) > 0 {
					p.warn(yellow("still empty in " + tgt + ": " + strings.Join(names, ", ")))
				}
			} else {
				p.warn(yellow("empty in "+tgt+": "+list) + ". Fill them in if the app needs them")
			}
		}
	}

	// Services: what it needs, where the app and compose disagree, and what isn't answering.
	ns := needsOf(p, all)
	var list []string
	for _, n := range ns {
		list = append(list, n.String())
	}
	if len(list) > 0 {
		upSay(p, "needs", strings.Join(list, ", "))
	}
	root := p.root
	if root == "" {
		root = filepath.Dir(p.dir)
	}
	checkRemote(p, ns)
	for _, m := range portMismatches(root, p.Folder, ns) {
		p.warn(yellow("ports differ: ") + m)
	}
	for _, n := range ns {
		port := strconv.Itoa(n.Port)
		if !n.Remote {
			if msg := doubleHeld(n.Port); msg != "" {
				p.warn(yellow(serviceLabel(n.Service)+": ") + msg)
			}
		}
		if n.Remote || listening("127.0.0.1:"+port) || listening("[::1]:"+port) {
			continue
		}
		p.warn(yellow(notAnswering(n)+". ") + howToStart(p.dir, n))
	}
	return ""
}

// emptyInBoth lists the names .env leaves empty that .env.example leaves empty too: values
// the user is meant to fill in. Only names: values are never shown.
func emptyInBoth(env, example string) []string {
	if !exists(env) || !exists(example) {
		return nil
	}
	have, want := parseEnvFile(env), parseEnvFile(example)
	var names []string
	for k, v := range have {
		if w, ok := want[k]; ok && v == "" && w == "" {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	return names
}

// copyNew copies a file to a path that must not exist yet.
func copyNew(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(b)
	return err
}

var serviceNames = map[string]string{"postgres": "PostgreSQL", "mysql": "MySQL", "redis": "Redis", "mongodb": "MongoDB",
	"rabbitmq": "RabbitMQ", "kafka": "Kafka", "elasticsearch": "Elasticsearch", "nats": "NATS",
	"s3": "MinIO/S3 storage", "mail": "Mailpit/MailHog (mail)", "memcached": "Memcached", "meilisearch": "Meilisearch"}

// howToStart says how to start a service a part needs. unbotch doesn't start it. A compose
// command it gives never replaces a container that exists: --no-recreate starts it as it is.
// One that exists on another port than the app expects can't help as it is: that's said, with
// the ways on, and the warning beside the one that loses data.
func howToStart(dir string, n need) string {
	service := n.Service
	for d := dir; ; d = filepath.Dir(d) {
		for _, f := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
			file := filepath.Join(d, f)
			c, ok := composeFor(readCompose(file), n)
			if !ok {
				continue
			}
			p, hasPort := c.portFor(service)
			if id, ports, known := existingContainer(file, c.Name, p.Target); known && id != "" && hasPort && n.Port != 0 && !containsInt(ports, n.Port) {
				return svcStart{file: file}.cantUse(d, c, p, n, id, ports)
			}
			return "Start it with: docker compose up -d --no-recreate " + c.Name + " (in " + d + "; --no-recreate starts a container that exists as it is)"
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	name := serviceNames[service]
	switch runtime.GOOS {
	case "windows":
		return "Start your " + name + " service (services.msc), or run it in Docker"
	case "darwin":
		return "Start it, for example: brew services start " + service
	}
	return "Start it, for example: sudo systemctl start " + service
}

// fixBusyPort offers what plain unbotch offers for a busy port: another port, if it's the
// part's main port and its code reads PORT, and stopping the owner, with all of stopOwner's
// checks. Another port comes first, unless another part points at the busy one: then stopping
// the owner comes first, and the move is asked second, with that warning. It always asks, even
// with -y. It returns true once the part can start.
func fixBusyPort(p *upPart, all []*upPart, port int, main bool, d *Diagnosis, taken map[int]string) bool {
	type offer struct {
		Fix
		warnings []string // shown just before it's asked
	}
	var offers []offer
	for _, f := range d.Fixes {
		offers = append(offers, offer{Fix: f})
	}
	if main && !strings.Contains(p.Run, "PORT=") {
		if f, n, _ := grepIn(p.dir, ".", 3, srcExts, readsPort); f != "" {
			if free := freeFor(port, all, taken); free > 0 {
				var warnings []string
				for _, m := range pointsAt(p, all, port) {
					warnings = append(warnings, fmt.Sprintf("%s points at port %d: it would still use the old port", m, port))
				}
				move := offer{Fix: Fix{Desc: fmt.Sprintf("run on port %d instead (your code reads PORT: %s:%d)", free, f, n),
					Apply: func() error {
						p.Port, p.Env = free, setVar(p.Env, "PORT", strconv.Itoa(free))
						p.warnings += len(warnings) // they still point at the old port
						return nil
					}}, warnings: warnings}
				if len(warnings) == 0 {
					offers = append([]offer{move}, offers...)
				} else {
					offers = append(offers, move)
				}
			}
		}
	}
	for _, o := range offers {
		for _, w := range o.warnings {
			upSay(p, "check", yellow(w))
		}
		switch questions.confirm(p.Name + ": " + o.Desc + "?") {
		case yes:
			if err := o.Apply(); err != nil {
				upSay(p, "check", red("that didn't work: ")+err.Error())
				return false
			}
			upSay(p, "check", green("done: ")+o.Desc)
			return true
		case noOne:
			upSay(p, "check", dim("no fix applied: run unbotch up in a terminal to answer"))
			return false
		}
	}
	return false
}

var srcExts = []string{".js", ".mjs", ".cjs", ".ts", ".jsx", ".tsx", ".go", ".py", ".java"}

// freeFor finds a free port after port that no part has claimed or plans to use.
func freeFor(port int, all []*upPart, taken map[int]string) int {
	used := func(n int) bool {
		if taken[n] != "" {
			return true
		}
		for _, q := range all {
			if q.Port == n || containsInt(q.MorePorts, n) {
				return true
			}
		}
		return false
	}
	for f := freePort(port); f > 0; f = freePort(f) {
		if !used(f) {
			return f
		}
	}
	return 0
}

// pointsAt lists where the other parts point at port: their config files and their env lines.
func pointsAt(p *upPart, all []*upPart, port int) []string {
	var found []string
	inside := func(path, dir string) bool {
		rel, err := filepath.Rel(dir, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	for _, q := range all {
		if q == p || filepath.Clean(q.dir) == filepath.Clean(p.dir) {
			continue
		}
		for _, f := range portMentionsIn(q.dir, port, func(f string) bool { return inside(f, p.dir) }) {
			rel, _ := filepath.Rel(q.dir, f)
			found = append(found, fmt.Sprintf("%s (%s)", q.Name, filepath.ToSlash(filepath.Join(q.Folder, rel))))
		}
		for _, e := range q.Env {
			if pointsAtPort(port).MatchString(e) {
				k, _, _ := strings.Cut(e, "=")
				found = append(found, fmt.Sprintf("%s (its env %s)", q.Name, k))
			}
		}
	}
	return found
}

// setVar sets k=v in env, replacing an earlier k.
func setVar(env []string, k, v string) []string {
	for i, e := range env {
		if strings.HasPrefix(e, k+"=") {
			env[i] = k + "=" + v
			return env
		}
	}
	return append(env, k+"="+v)
}

// notAnswering says a local service isn't answering on its port, and how that port is known.
func notAnswering(n need) string {
	switch {
	case n.Usual:
		return fmt.Sprintf("%s isn't answering on its usual port, %d (nothing in its settings names a port)", serviceLabel(n.Service), n.Port)
	case n.From != "package" && n.From != "":
		return fmt.Sprintf("%s isn't answering on port %d (%s)", serviceLabel(n.Service), n.Port, n.From)
	}
	return fmt.Sprintf("%s isn't answering on port %d", serviceLabel(n.Service), n.Port)
}
