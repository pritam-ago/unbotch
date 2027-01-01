package rules

import (
	"strconv"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var (
	dockerRefused = checks.Rx(`(?i)permission denied[^\n]*docker(?:\.sock| daemon socket)|docker\.sock[^\n]*permission denied|EACCES[^\n]*docker\.sock`)
	sshRefused    = checks.Rx(`(?m)(?:[\w.-]+@)([\w.-]+): Permission denied \([^)\n]*publickey`)
	portRefused   = checks.Rx(`(?i)listen EACCES[^\n]*?:(\d+)\s*(?:\n|$)|listen tcp[46]? [^\n]*?:(\d+): bind: (?:permission denied|An attempt was made to access a socket)`)
	portForbidden = checks.Rx(`(?i)An attempt was made to access a socket in a way forbidden|WinError 10013\b`)
)

// accessRefused explains the refusals that aren't about a file: Docker's socket, a git server and a port.
func accessRefused(out, goos string) *checks.Diagnosis {
	if dockerRefused.MatchString(out) {
		d := &checks.Diagnosis{Cause: "Docker is there, but your user has no permission to use it"}
		d.Advise("on Linux, add yourself to the docker group: sudo usermod -aG docker $USER, then log out and in again. Its members can do anything on this machine, as root can")
		d.Advise("or run this one command with sudo")
		return d
	}
	if m := sshRefused.FindStringSubmatch(out); m != nil {
		d := &checks.Diagnosis{Cause: m[1] + " didn't accept an SSH key from this machine"}
		d.Advise("see which account it takes you for: ssh -T git@%s", m[1])
		d.Advise("no key yet? Make one with ssh-keygen -t ed25519, and add the .pub file's text to your account's SSH keys")
		d.Advise("or use the repository's https:// address, which needs no key")
		return d
	}
	port := 0
	if m := portRefused.FindStringSubmatch(out); m != nil {
		port = checks.Atoi(m[1] + m[2])
	}
	if port == 0 && !portForbidden.MatchString(out) {
		return nil
	}
	if goos != "windows" && !portForbidden.MatchString(out) {
		if port >= 1024 {
			d := &checks.Diagnosis{Cause: "the system refused port " + strconv.Itoa(port) + " to this program"}
			d.Advise("try another port. If that works, security software or a system policy keeps this one")
			return d
		}
		d := &checks.Diagnosis{Cause: "port " + strconv.Itoa(port) + " needs administrator rights, as ports below 1024 do on Linux"}
		d.Advise("use a higher port while you work on it, like 8080")
		return d
	}
	d := &checks.Diagnosis{Cause: "Windows has the port reserved or blocked"}
	if port > 0 {
		d.Cause = "Windows has port " + strconv.Itoa(port) + " reserved or blocked"
	}
	if port == 80 || port == 443 {
		d.Advise("Windows' own web server (IIS) often has it. Stopping that takes administrator rights: iisreset /stop")
	}
	d.Advise("see the reserved ones: netsh interface ipv4 show excludedportrange protocol=tcp")
	d.Advise("use another port, outside those. Hyper-V, WSL and Docker reserve some at each start-up; security software can block one too")
	return d
}
