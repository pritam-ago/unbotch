package main

import "os"

// Processes that belong to the system. Stopping them breaks the machine, not just a port.
var systemProcs = map[string]bool{"system": true, "idle": true, "registry": true, "smss": true, "csrss": true,
	"wininit": true, "services": true, "lsass": true, "svchost": true, "winlogon": true, "spoolsv": true,
	"launchd": true, "systemd": true, "init": true}

// cantStop says why unbotch won't offer to stop o, or "" if it may ask to.
func cantStop(o *owner) string {
	switch {
	case o.pid <= 4 || systemProcs[toolName(o.name)]:
		return "it's part of the system, so I won't offer to stop it"
	case o.pid == os.Getpid():
		return "that's unbotch itself"
	case procTree(o.pid)[os.Getpid()]:
		return "it started unbotch (an editor or terminal, say), so I won't offer to stop it"
	}
	return ""
}
