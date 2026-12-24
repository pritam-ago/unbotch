package checks

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Processes that belong to the system. Stopping them breaks the machine, not just a port.
var systemProcs = map[string]bool{"system": true, "idle": true, "registry": true, "smss": true, "csrss": true,
	"wininit": true, "services": true, "lsass": true, "svchost": true, "winlogon": true, "spoolsv": true,
	"launchd": true, "systemd": true, "init": true}

// cantStop says why unbotch won't offer to stop o, or "" if it may ask to.
func cantStop(o *owner) string {
	switch {
	case o.pid <= 4 || systemProcs[ToolName(o.name)]:
		return "it's part of the system, so I won't offer to stop it"
	case o.pid == os.Getpid():
		return "that's unbotch itself"
	case ProcTree(o.pid)[os.Getpid()]:
		return "it started unbotch (an editor or terminal, say), so I won't offer to stop it"
	}
	return ""
}

// stopFix offers to stop o and everything it started. It isn't Safe, so it is always asked.
func stopFix(port int, o *owner) Fix {
	return Fix{Desc: fmt.Sprintf("stop %s (PID %d) and the programs it started", o.name, o.pid),
		Apply: func() error { return stopOwner(port, o) }}
}

// stopOwner checks that o still holds port, stops it and its children, and waits for the port.
func stopOwner(port int, o *owner) error {
	if now := portOwner(port); now == nil || now.pid != o.pid || ToolName(now.name) != ToolName(o.name) {
		return fmt.Errorf("port %d's owner changed since I looked, so I stopped nothing", port)
	}
	if why := cantStop(o); why != "" {
		return fmt.Errorf("%s", why)
	}
	pids := ProcTree(o.pid)
	signal := func(kill bool) {
		for pid := range pids {
			if p, err := os.FindProcess(pid); err == nil {
				if kill || runtime.GOOS == "windows" {
					p.Kill()
				} else {
					p.Signal(syscall.SIGTERM) // let it clean up first
				}
			}
		}
	}
	signal(false)
	for i := 0; i < 50; i++ {
		if i == 30 && runtime.GOOS != "windows" {
			signal(true) // it didn't stop within 3 seconds
		}
		if BindErr(port) == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("port %d is still busy after stopping PID %d", port, o.pid)
}

// Docker's own processes, which hold the ports its containers publish.
var dockerProcs = map[string]bool{"com.docker.backend": true, "com.docker.proxy": true, "docker-proxy": true,
	"vpnkit": true, "vpnkit-bridge": true, "dockerd": true}

// dockerPS lists the containers that publish port. It only asks Docker; it changes nothing.
func dockerPS(port int) string {
	if !Has("docker") {
		return ""
	}
	out, err := DockerWithin(context.Background(), 5*time.Second, nil, "ps", "--filter", fmt.Sprintf("publish=%d", port), "--format", "{{.Names}}")
	if err != nil {
		return ""
	}
	return out
}

func containerNames(out string) string {
	return strings.Join(strings.Fields(out), ", ")
}

// Files where a port number usually means a server address.
var configExt = map[string]bool{".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".jsx": true, ".tsx": true,
	".vue": true, ".svelte": true, ".json": true, ".py": true, ".go": true, ".java": true, ".rs": true, ".yml": true,
	".yaml": true, ".toml": true, ".ini": true, ".properties": true, ".conf": true, ".html": true}

// PortMentions lists up to 3 places, outside the file skip, with an address that points at
// port, like http://localhost:5000 in a frontend's proxy setting. Other servers that only
// listen on the same port don't point at it, so they don't count.
func PortMentions(port int, skip string) []string {
	return PortMentionsIn(".", port, func(p string) bool { return filepath.Clean(p) == filepath.Clean(skip) })
}

// PointsAtPort matches an address with port in it, like http://localhost:5000.
func PointsAtPort(port int) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s'"/]*:` + strconv.Itoa(port) + `\b`)
}

// PortMentionsIn is PortMentions in the folder root, leaving out the files skip says to.
func PortMentionsIn(root string, port int, skip func(string) bool) []string {
	re := PointsAtPort(port)
	var found []string
	walkFrom(root, func(p string) bool {
		base := filepath.Base(p)
		env := strings.HasPrefix(base, ".env")
		if skip(p) || strings.HasSuffix(base, "-lock.json") || (!env && !configExt[filepath.Ext(p)]) {
			return true
		}
		if st, err := os.Stat(p); err != nil || st.Size() > 1<<20 {
			return true
		}
		for i, l := range ReadLines(p) {
			if re.MatchString(l) {
				found = append(found, fmt.Sprintf("%s:%d", filepath.ToSlash(p), i+1))
				break
			}
		}
		return len(found) < 3
	})
	return found
}
