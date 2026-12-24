package services

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/term"
)

// dialState says why a connection failed, in words: "" when it didn't.
func dialState(err error) string {
	var dns *net.DNSError
	var ne net.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &dns) && dns.IsNotFound:
		return "the name doesn't exist"
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		return "no answer"
	case errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(strings.ToLower(err.Error()), "refused"):
		return "refused"
	}
	return "can't reach it"
}

// RemoteLimit is how long a remote host gets to answer, name lookup included.
const RemoteLimit = 3 * time.Second

// remoteState tries host:port once, within RemoteLimit, and says what went wrong, or "".
func remoteState(host string, port int) string {
	ctx, cancel := context.WithTimeout(context.Background(), RemoteLimit)
	defer cancel()
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err == nil {
		c.Close()
	}
	return dialState(err)
}

// CheckRemote tries the remote services a part uses, all at once, and warns about each that
// doesn't answer. It never stops the part: the network may just be slow.
func CheckRemote(p *plan.UpPart, ns []plan.Need) {
	var remote []plan.Need
	for _, n := range ns {
		switch {
		case n.Compose != "":
			root := p.Root
			if root == "" {
				root = filepath.Dir(p.Dir)
			}
			if file, c, ok := plan.ComposeHost(root, p.Folder, n.Host); ok {
				p.Warn(term.Yellow(plan.ServiceLabel(n.Service)+" at "+n.Host+":"+strconv.Itoa(n.Port)) + ": " + plan.ComposeNameNote(root, p.Folder, file, c, n.Host, n.Port, n.From))
			}
		case n.Remote:
			remote = append(remote, n)
		}
	}
	states := make([]string, len(remote))
	var wg sync.WaitGroup
	for i, n := range remote {
		wg.Add(1)
		go func(i int, n plan.Need) { defer wg.Done(); states[i] = remoteState(n.Host, n.Port) }(i, n)
	}
	wg.Wait()
	for i, n := range remote {
		if states[i] != "" {
			p.Warn(term.Yellow(fmt.Sprintf("%s at %s:%d: %s", plan.ServiceLabel(n.Service), n.Host, n.Port, states[i])) +
				". It's on another machine, so I can't start it: check the address in .env, and your network")
		}
	}
}
