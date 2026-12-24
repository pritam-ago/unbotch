package services

import (
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/plan"
)

// A check has three answers: yes, no, and "couldn't check". A check that couldn't run is
// never told as a no, or as a cause: unbotch says what it couldn't check, and why.

// notThere says whether a command failed because its program isn't there (in a container's
// image, say), rather than because it ran and answered no.
func notThere(out string, err error) bool {
	if err == nil {
		return false
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && (ee.ExitCode() == 126 || ee.ExitCode() == 127) {
		return true
	}
	return regexp.MustCompile(`executable file not found|: not found|command not found|No such file or directory`).MatchString(out)
}

// readyCommands are commands inside a container that work once the service accepts commands,
// newest tool first: older images have only the older one (mongo:4.2 has mongo, not mongosh).
// port is where it listens inside the container; 0 means its usual one.
func readyCommands(kind string, port int) [][]string {
	p := plan.ServicePort[kind]
	if port != 0 {
		p = strconv.Itoa(port)
	}
	switch kind {
	case "mongodb":
		ping := "db.runCommand({ping:1}).ok"
		return [][]string{{"mongosh", "--quiet", "--port", p, "--eval", ping}, {"mongo", "--quiet", "--port", p, "--eval", ping}}
	case "postgres":
		return [][]string{{"pg_isready", "-h", "127.0.0.1", "-p", p, "-q"}}
	case "mysql":
		return [][]string{{"mysqladmin", "ping", "-h", "127.0.0.1", "-P", p, "--silent"}, {"mariadb-admin", "ping", "-h", "127.0.0.1", "-P", p, "--silent"}}
	case "redis":
		return [][]string{{"redis-cli", "-p", p, "ping"}, {"valkey-cli", "-p", p, "ping"}}
	}
	return nil
}

// readyCommand is the newest of readyCommands.
func readyCommand(kind string, port int) []string {
	if c := readyCommands(kind, port); c != nil {
		return c[0]
	}
	return nil
}

// toolNames names the programs of a list of commands, for "its image has no mongosh or mongo".
func toolNames(cmds [][]string) string {
	var n []string
	for _, c := range cmds {
		if c[0] == "sh" {
			n = append(n, strings.Fields(strings.TrimLeft(regexp.MustCompile(`^(?:\w+="[^"]*" )+`).ReplaceAllString(c[2], ""), " "))[0])
		} else {
			n = append(n, c[0])
		}
	}
	return strings.Join(n, " or ")
}

// askInside runs each command in the container until one is there to answer. It says yes or
// no from the first that ran; with none there, known is false.
func askInside(env []string, id string, cmds [][]string, extra ...string) (ok, known bool, said string) {
	for _, c := range cmds {
		args := append(append([]string{"exec"}, extra...), id)
		out, err := docker(env, append(args, c...)...)
		text := failText(out, err)
		if notThere(text, err) {
			continue
		}
		return err == nil, true, text
	}
	return false, false, ""
}

// loginRefused says whether a failed login check failed on the login details themselves.
var loginRefused = regexp.MustCompile(`(?i)authentication failed|password authentication failed|access denied|WRONGPASS|NOAUTH|invalid username|invalid password|AuthenticationFailed|login failed|bad auth`)
