package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// upSay prints one short line for a part's step.
func upSay(p *upPart, step, msg string) {
	say(fmt.Sprintf("%-10s %-8s %s", p.Name, step, msg))
}

// checkPart checks what a part needs before it starts. It returns why the part can't start,
// or "", and prints warnings for the rest. taken holds the ports earlier parts claimed.
func checkPart(p *upPart, taken map[int]string) string {
	// Tools: the first word of each command.
	seen := map[string]bool{}
	for _, cmd := range append([]string{p.Install, p.Build, p.Test, p.Run}, p.Setup...) {
		f := strings.Fields(cmd)
		if len(f) == 0 || seen[f[0]] || strings.ContainsAny(f[0], `/\`) {
			continue
		}
		seen[f[0]] = true
		if !has(f[0]) {
			return f[0] + " isn't installed, or isn't on your PATH"
		}
	}
	if p.kind == "node" && !has("node") {
		return "node isn't installed, or isn't on your PATH"
	}

	// Ports: free, and not wanted by another part.
	for _, port := range append([]int{p.Port}, p.MorePorts...) {
		if port == 0 {
			continue
		}
		if other := taken[port]; other != "" {
			return fmt.Sprintf("%s wants port %d too. Give one of them another port in RUN.md", other, port)
		}
		if bindErr(port) != nil {
			d := explainPort(port, nil)
			return fmt.Sprintf("port %d is busy: %s", port, strings.Join(append([]string{d.Cause}, d.Checks...), "; "))
		}
		taken[port] = p.Name
	}

	// .env: offered from .env.example, never overwritten.
	env, example := filepath.Join(p.dir, ".env"), filepath.Join(p.dir, ".env.example")
	if !exists(env) && exists(example) {
		if questions.confirm(p.Name+": there's no .env, only .env.example. Create .env from it?") == yes {
			if err := copyNew(example, env); err != nil {
				upSay(p, "check", yellow("couldn't create .env: ")+err.Error())
			} else {
				upSay(p, "check", "created .env from .env.example. Fill in its values if they're placeholders")
			}
		} else {
			upSay(p, "check", yellow("no .env: ")+"the app may miss its settings")
		}
	}

	// Databases: say how to start one that isn't answering. Never start it.
	for _, n := range p.Needs {
		port := servicePort[n]
		if port == "" || listening("127.0.0.1:"+port) || listening("[::1]:"+port) {
			continue
		}
		upSay(p, "check", yellow(n+" isn't answering on port "+port+". ")+howToStart(p.dir, n))
	}
	return ""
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
	"rabbitmq": "RabbitMQ", "kafka": "Kafka", "elasticsearch": "Elasticsearch", "nats": "NATS"}

// howToStart says how to start a service a part needs. unbotch doesn't start it.
func howToStart(dir, service string) string {
	for d := dir; ; d = filepath.Dir(d) {
		for _, f := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
			s := strings.Join(readLines(filepath.Join(d, f)), "\n")
			svc := find(`(?ms)^services:\n(.*?)(?:^\S|\z)`, s+"\n")
			if svc == nil {
				continue
			}
			img := map[string]string{"postgres": "postgres", "mysql": "mysql|mariadb", "redis": "redis", "mongodb": "mongo",
				"rabbitmq": "rabbitmq", "kafka": "kafka", "elasticsearch": "elasticsearch", "nats": "nats"}[service]
			if m := find(`(?m)^  ([\w.-]+):\s*\n(?:    .*\n)*?    image:\s*["']?(?:[\w./-]*/)?(?:`+img+`)\b`, svc[1]); m != nil {
				return "Start it with: docker compose up -d " + m[1] + " (in " + d + ")"
			}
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
