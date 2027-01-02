// A fake docker for unbotch's tests: it keeps containers as files in $FAKE_DOCKER and logs every
// call, so tests see what unbotch ran without touching a real Docker.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var dir = os.Getenv("FAKE_DOCKER")

func file(name string) string { return filepath.Join(dir, name) }

func exists(name string) bool { _, err := os.Stat(file(name)); return err == nil }

func read(name string) string { b, _ := os.ReadFile(file(name)); return strings.TrimSpace(string(b)) }

func write(name, s string) {
	os.MkdirAll(filepath.Dir(file(name)), 0o755)
	os.WriteFile(file(name), []byte(s), 0o644)
}

func logf(f string, a ...any) {
	l, _ := os.OpenFile(file("calls.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	fmt.Fprintf(l, f+"\n", a...)
	l.Close()
}

func flag(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// envNames logs which -e NAME settings were passed, and whether docker would find a value.
func envNames(args []string) {
	for i, a := range args {
		if a == "-e" && i+1 < len(args) {
			n := args[i+1]
			if _, ok := os.LookupEnv(n); ok {
				logf("ENV %s set", n)
			} else {
				logf("ENV %s unset", n)
			}
		}
	}
}

func main() {
	if dir == "" {
		fmt.Fprintln(os.Stderr, "fake docker: FAKE_DOCKER isn't set")
		os.Exit(99)
	}
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "hold" { // what a docker that never answers has started
		time.Sleep(time.Minute)
		return
	}
	logf("%s", strings.Join(args, " "))
	if len(args) == 0 {
		return
	}
	if args[0] != "info" && exists("down") {
		fmt.Fprintln(os.Stderr, "error during connect: open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified.")
		os.Exit(1)
	}
	switch args[0] {
	case "info":
		if exists("infohangs") || exists("infoleaves") { // a process that docker started in its own folder
			c := exec.Command(os.Args[0], "hold")
			c.Stdout, c.Stderr = os.Stdout, os.Stderr
			if err := c.Start(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(98)
			}
			wd, _ := os.Getwd()
			write("held", strconv.Itoa(c.Process.Pid)+" "+wd)
			if exists("infohangs") { // no answer
				c.Wait()
			}
		}
		if f := read("infofail"); f != "" { // Docker answers, but with an error unbotch must not guess about
			fmt.Fprintln(os.Stderr, f)
			os.Exit(1)
		}
		if exists("down") {
			fmt.Fprintln(os.Stderr, `error during connect: Get "http://%2F%2F.%2Fpipe%2FdockerDesktopLinuxEngine/v1.47/info": open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified.`)
			os.Exit(1)
		}
		fmt.Println("27.3.1")
	case "ps":
		name := strings.TrimSuffix(strings.TrimPrefix(flag(args, "--filter"), "name=^/"), "$")
		if exists("containers/" + name) {
			fmt.Println(name)
		}
	case "run":
		envNames(args)
		n := flag(args, "--name")
		if exists("containers/" + n) {
			fmt.Fprintf(os.Stderr, "docker: Error response from daemon: Conflict. The container name \"/%s\" is already in use.\n", n)
			os.Exit(125)
		}
		write("containers/"+n, "running 0")
		if p := strings.Split(flag(args, "-p"), ":"); len(p) == 3 {
			write("containers/"+n+".port", p[1])
			write("containers/"+n+".target", p[2])
		}
		if flag(args, "--label") == "made-by=unbotch" {
			write("containers/"+n+".label", "unbotch")
		}
		if v := strings.Split(flag(args, "-v"), ":")[0]; v != "" && !exists("volumes/"+v) {
			write("volumes/"+v, "") // docker run makes a missing volume, without labels
		}
		fmt.Println("0123456789ab")
	case "volume":
		v := args[len(args)-1]
		switch args[1] {
		case "inspect":
			if !exists("volumes/" + v) {
				fmt.Fprintf(os.Stderr, "Error response from daemon: get %s: no such volume\n", v)
				os.Exit(1)
			}
			if l := read("volumes/" + v); l != "" {
				fmt.Println(l)
			} else {
				fmt.Println("<no value>")
			}
		case "create":
			label := ""
			if flag(args, "--label") == "made-by=unbotch" {
				label = "unbotch"
			}
			write("volumes/"+v, label)
			fmt.Println(v)
		}
	case "start":
		write("containers/"+args[1], "running 0")
	case "stop":
		for _, n := range args[1:] {
			write("containers/"+n, "exited 0")
		}
	case "inspect":
		n, f := args[len(args)-1], flag(args, "-f")
		switch {
		case strings.Contains(f, "PortBindings"):
			if p := read("containers/" + n + ".port"); p != "" {
				fmt.Printf("%s/tcp=:%s ;\n", read("containers/"+n+".target"), p)
			}
		case strings.Contains(f, "Mounts"):
			fmt.Println(read("containers/" + n + ".mounts"))
		case strings.Contains(f, "made-by"):
			fmt.Println(read("containers/" + n + ".label"))
		default:
			fmt.Println(read("containers/" + n))
		}
	case "exec":
		envNames(args)
		c := ""
		for i := 1; i < len(args); i++ {
			if args[i] == "-e" {
				i++
				continue
			}
			c = args[i]
			break
		}
		// "missing" lists tools the image doesn't have, like mongosh in mongo:4.2.
		if cmd := args[len(args)-1]; exists("missing") {
			first := ""
			for i := 1; i < len(args); i++ {
				if args[i] == c && i+1 < len(args) {
					first = args[i+1]
					break
				}
			}
			for _, tool := range strings.Fields(read("missing")) {
				if first == tool {
					fmt.Fprintf(os.Stderr, "OCI runtime exec failed: exec failed: unable to start container process: exec: %q: executable file not found in $PATH: unknown\n", tool)
					os.Exit(126)
				}
				if first == "sh" && (strings.HasPrefix(cmd, tool+" ") || strings.Contains(cmd, " "+tool+" ")) {
					fmt.Fprintf(os.Stderr, "sh: 1: %s: not found\n", tool)
					os.Exit(127)
				}
			}
		}
		if exists("stopsearly") && strings.Contains(strings.Join(args, " "), "UNBOTCH_LOGIN") {
			write("containers/"+c, "exited 14")
			fmt.Fprintf(os.Stderr, "Error response from daemon: container %s is not running\n", c)
			os.Exit(1)
		}
		if exists("loginerror") && strings.Contains(strings.Join(args, " "), "UNBOTCH_LOGIN") {
			fmt.Fprintln(os.Stderr, "MongoServerSelectionError: connect ECONNREFUSED 127.0.0.1:27017")
			os.Exit(1)
		}
		if n, _ := strconv.Atoi(read("notready-" + c)); n > 0 {
			write("notready-"+c, strconv.Itoa(n-1))
			fmt.Fprintln(os.Stderr, "not ready yet")
			os.Exit(1)
		}
		if in := read("containers/" + c + ".inport"); in != "" {
			asked := ""
			for _, f := range [][2]string{{"redis-cli", "-p"}, {"mongosh", "--port"}, {"pg_isready", "-p"}, {"mysqladmin", "-P"}} {
				if contains(args, f[0]) {
					asked = map[string]string{"redis-cli": "6379", "mongosh": "27017", "pg_isready": "5432", "mysqladmin": "3306"}[f[0]]
					if p := flag(args, f[1]); p != "" {
						asked = p
					}
				}
			}
			if asked != "" && asked != in {
				fmt.Fprintf(os.Stderr, "Could not connect to 127.0.0.1:%s: Connection refused\n", asked)
				os.Exit(1)
			}
		}
		if exists("badlogin") && strings.Contains(strings.Join(args, " "), "UNBOTCH_LOGIN") {
			fmt.Fprintln(os.Stderr, "Authentication failed.")
			os.Exit(1)
		}
		fmt.Println("1")
	case "compose":
		f, rest := flag(args, "-f"), args[3:]
		if b, _ := os.ReadFile(f); strings.Contains(string(b), "\nversion:") || strings.HasPrefix(string(b), "version:") {
			// Like Compose v2: a warning on stderr, for every command, whatever it outputs.
			fmt.Fprintf(os.Stderr, "time=\"2026-12-24T10:00:00Z\" level=warning msg=\"%s: the attribute `version` is obsolete, it will be ignored, please remove it to avoid potential confusion\"\n", f)
		}
		project := filepath.Base(filepath.Dir(f))
		switch rest[0] {
		case "up":
			for _, k := range []string{"MONGO_PORT"} {
				if v, ok := os.LookupEnv(k); ok {
					logf("COMPOSE_ENV %s=%s", k, v)
				}
			}
			svcs := readCompose(f)
			noRecreate := false
			var names []string
			for _, a := range rest[1:] {
				if a == "--no-recreate" {
					noRecreate = true
				} else if !strings.HasPrefix(a, "-") {
					names = append(names, a)
				}
			}
			// Like Compose: what's named, and what it depends on, first.
			var order []string
			var add func(n string)
			add = func(n string) {
				for _, o := range order {
					if o == n {
						return
					}
				}
				for _, d := range svcs[n].deps {
					add(d)
				}
				order = append(order, n)
			}
			for _, n := range names {
				add(n)
			}
			for _, n := range order {
				c := "containers/" + project + "-" + n + "-1"
				state := "running 0"
				if strings.Contains(" "+read("oneshot")+" ", " "+n+" ") {
					state = "exited 0"
				}
				port := strconv.Itoa(svcs[n].port)
				if svcs[n].port == 0 {
					port = ""
				}
				if exists(c) && read(c+".port") != port && !noRecreate {
					// The settings changed: Compose replaces the container, and what was inside it is gone.
					logf("RECREATE %s", n)
					os.Remove(file(c + ".data"))
					write(c+".id", read(c+".id")+"x")
				}
				if !exists(c) || read(c+".port") != port && !noRecreate {
					write(c+".port", port)
					write(c+".target", strconv.Itoa(svcs[n].target))
					if !exists(c + ".id") {
						write(c+".id", "id-"+n)
					}
				}
				if in := svcs[n].inport; in != 0 {
					write(c+".inport", strconv.Itoa(in))
				}
				write(c, state)
				for exists("hold-after-" + n) { // compose still working, like waiting for a dependency to be healthy
					time.Sleep(100 * time.Millisecond)
				}
			}
		case "ps":
			if n, _ := strconv.Atoi(read("psfail")); n > 0 { // Docker slow to answer, a few times
				write("psfail", strconv.Itoa(n-1))
				fmt.Fprintln(os.Stderr, "Error response from daemon: i/o timeout")
				os.Exit(1)
			}
			n := rest[len(rest)-1]
			if exists("containers/" + project + "-" + n + "-1") {
				fmt.Println(project + "-" + n + "-1")
			}
		case "stop":
			for _, n := range rest[1:] {
				write("containers/"+project+"-"+n+"-1", "exited 0")
			}
		}
	}
}

type fakeSvc struct {
	port, target int
	inport       int // the port the service listens on inside its container
	deps         []string
}

// readCompose reads just enough of a compose file: each service's first published port, with
// ${VAR:-default} from the environment, and what it depends on.
func readCompose(f string) map[string]fakeSvc {
	b, _ := os.ReadFile(f)
	out := map[string]fakeSvc{}
	cur, inPorts, inDeps := "", false, false
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		body := strings.TrimSpace(l)
		ind := len(l) - len(strings.TrimLeft(l, " "))
		switch {
		case body == "":
		case ind == 2 && strings.HasSuffix(body, ":"):
			cur, inPorts, inDeps = strings.TrimSuffix(body, ":"), false, false
			out[cur] = fakeSvc{}
		case ind == 4 && strings.HasPrefix(body, "command:"):
			if f := strings.Fields(strings.NewReplacer("[", " ", "]", " ", ",", " ", `"`, " ").Replace(body)); len(f) > 0 {
				for i, a := range f {
					if a == "--port" && i+1 < len(f) {
						s := out[cur]
						s.inport, _ = strconv.Atoi(f[i+1])
						out[cur] = s
					}
				}
			}
			inPorts, inDeps = false, false
		case ind == 4:
			inPorts, inDeps = body == "ports:", body == "depends_on:"
		case cur != "" && strings.HasPrefix(body, "- ") && inDeps:
			s := out[cur]
			s.deps = append(s.deps, strings.TrimSpace(body[2:]))
			out[cur] = s
		case cur != "" && strings.HasPrefix(body, "- ") && inPorts && out[cur].target == 0:
			p := strings.Trim(strings.TrimSpace(body[2:]), `"`)
			i := strings.LastIndex(p, ":")
			pub, target := p[:i], p[i+1:]
			if strings.HasPrefix(pub, "${") {
				v, def, _ := strings.Cut(strings.Trim(pub, "${}"), ":-")
				pub = def
				if e, ok := os.LookupEnv(v); ok {
					pub = e
				}
			}
			s := out[cur]
			s.port, _ = strconv.Atoi(pub)
			s.target, _ = strconv.Atoi(target)
			if s.inport == 0 {
				s.inport = s.target
			}
			out[cur] = s
		}
	}
	return out
}

func contains(s []string, x string) bool {
	for _, v := range s {
		if v == x {
			return true
		}
	}
	return false
}
