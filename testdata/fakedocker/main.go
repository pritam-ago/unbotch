// A fake docker for unbotch's tests: it keeps containers as files in $FAKE_DOCKER and logs every
// call, so tests see what unbotch ran without touching a real Docker.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
		write("containers/"+flag(args, "--name"), "running 0")
		fmt.Println("0123456789ab")
	case "start":
		write("containers/"+args[1], "running 0")
	case "stop":
		for _, n := range args[1:] {
			write("containers/"+n, "exited 0")
		}
	case "inspect":
		fmt.Println(read("containers/" + args[len(args)-1]))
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
		if n, _ := strconv.Atoi(read("notready-" + c)); n > 0 {
			write("notready-"+c, strconv.Itoa(n-1))
			fmt.Fprintln(os.Stderr, "not ready yet")
			os.Exit(1)
		}
		if exists("badlogin") && strings.Contains(strings.Join(args, " "), "UNBOTCH_LOGIN") {
			fmt.Fprintln(os.Stderr, "Authentication failed.")
			os.Exit(1)
		}
		fmt.Println("1")
	case "compose":
		f, rest := flag(args, "-f"), args[3:]
		project := filepath.Base(filepath.Dir(f))
		switch rest[0] {
		case "up":
			for _, k := range []string{"MONGO_PORT"} {
				if v, ok := os.LookupEnv(k); ok {
					logf("COMPOSE_ENV %s=%s", k, v)
				}
			}
			for _, n := range rest[2:] {
				state := "running 0"
				if strings.Contains(" "+read("oneshot")+" ", " "+n+" ") {
					state = "exited 0"
				}
				write("containers/"+project+"-"+n+"-1", state)
			}
		case "ps":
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
