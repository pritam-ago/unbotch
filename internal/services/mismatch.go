package services

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// PortMismatches says where the app and a compose file disagree on a service's port, naming
// both files and lines. When a variable sets the compose port, it gives the .env line to add.
// It never edits a file.
func PortMismatches(root, dir string, ns []plan.Need) []string {
	var out []string
	files := plan.ComposeFiles(root, dir)
	for _, n := range ns {
		if n.Remote || n.From == "package" || n.From == "" {
			continue
		}
		usual, _ := strconv.Atoi(plan.ServicePort[n.Service])
	files:
		for _, f := range files {
			for _, s := range plan.ReadCompose(f) {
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
					cf := filepath.ToSlash(plan.RelTo(root, f))
					msg := fmt.Sprintf("%s expects %s on port %d (%s), but %s:%d publishes it on %d.",
						filepath.Base(filepath.Join(root, dir)), plan.ServiceLabel(n.Service), n.Port, n.From, cf, p.Line, p.Published)
					if dir == "." || dir == "" {
						msg = fmt.Sprintf("this app expects %s on port %d (%s), but %s:%d publishes it on %d.",
							plan.ServiceLabel(n.Service), n.Port, n.From, cf, p.Line, p.Published)
					}
					if fix := plan.ComposePortFix(root, f, p, n.Port); fix != "" {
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

// replacedByPortChange warns, beside advice to change a compose port, that the next docker
// compose up then replaces the service's container if it exists, and gives the way that keeps
// it. When Docker can't be asked, it says so as a possibility.
func replacedByPortChange(file, name string, p plan.ComposePort, n plan.Need) string {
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

// HowToStart says how to start a service a part needs. unbotch doesn't start it. A compose
// command it gives never replaces a container that exists: --no-recreate starts it as it is.
// One that exists on another port than the app expects can't help as it is: that's said, with
// the ways on, and the warning beside the one that loses data.
func HowToStart(dir string, n plan.Need) string {
	service := n.Service
	for d := dir; ; d = filepath.Dir(d) {
		for _, f := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
			file := filepath.Join(d, f)
			c, ok := composeFor(plan.ReadCompose(file), n)
			if !ok {
				continue
			}
			p, hasPort := c.PortFor(service)
			if id, ports, known := existingContainer(file, c.Name, p.Target); known && id != "" && hasPort && n.Port != 0 && !checks.ContainsInt(ports, n.Port) {
				return svcStart{file: file}.cantUse(d, c, p, n, id, ports)
			}
			return "Start it with: docker compose up -d --no-recreate " + c.Name + " (in " + d + "; --no-recreate starts a container that exists as it is)"
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	name := plan.ServiceNames[service]
	switch runtime.GOOS {
	case "windows":
		return "Start your " + name + " service (services.msc), or run it in Docker"
	case "darwin":
		return "Start it, for example: brew services start " + service
	}
	return "Start it, for example: sudo systemctl start " + service
}
