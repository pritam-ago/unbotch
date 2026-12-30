package rules

import (
	"context"
	"errors"
	"net"
	"regexp"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/services"
)

// ipv6Local: Node 17 and newer try localhost as ::1 first. A server that only listens on
// 127.0.0.1 then refuses, though it's running. Checked on this machine before saying so.
func ipv6Local(t *Target, r *Result) *checks.Diagnosis {
	m := checks.Find(`(?:ECONNREFUSED|refused)[^\n]*?(?:\[::1\]|::1):(\d{2,5})`, r.Out)
	if m == nil || !checks.Listening("127.0.0.1:"+m[1]) || checks.Listening("[::1]:"+m[1]) {
		return nil
	}
	d := &checks.Diagnosis{Cause: "localhost means ::1 (IPv6) here, but the server only listens on 127.0.0.1 (IPv4)"}
	d.Check("I connected to 127.0.0.1:%s fine, and ::1:%s refused", m[1], m[1])
	d.Advise("use 127.0.0.1:%s instead of localhost:%s in the address", m[1], m[1])
	return d
}

func netRules(t *Target, r *Result) *checks.Diagnosis {
	if host := lookupFailed(r.Out); host != "" {
		d := &checks.Diagnosis{Cause: "it couldn't find the address of " + host}
		switch found, known := lookupAgain(host); {
		case found:
			d.Check("%s resolves now, so the lookup may have failed only for a while", host)
			d.Fixes = []checks.Fix{{Desc: "run it again", Safe: true, Apply: func() error { return nil }}}
			return d
		case !known:
			d.Check("I couldn't look it up here either: this machine's DNS didn't answer")
			d.Advise("check that you're online (and on the VPN, if it's a company address), then run it again")
			return d
		}
		d.Check("I looked it up too: %s doesn't resolve on this machine either", host)
		d.Advise("check the spelling, and that you're online (and on the VPN, if it's a company address)")
		return d
	}
	if regexp.MustCompile(`SELF_SIGNED_CERT_IN_CHAIN|self[- ]signed certificate|unable to get local issuer certificate|UNABLE_TO_VERIFY_LEAF_SIGNATURE|CERTIFICATE_VERIFY_FAILED|certificate signed by unknown authority|PKIX path building failed`).MatchString(r.Out) {
		d := &checks.Diagnosis{Cause: "the server's HTTPS certificate isn't signed by an authority this program trusts"}
		d.Check("a company proxy or antivirus that inspects HTTPS, or a server with its own certificate, does this")
		d.Advise("get that root certificate and point the program at it: NODE_EXTRA_CA_CERTS (Node), REQUESTS_CA_BUNDLE or SSL_CERT_FILE (Python), SSL_CERT_FILE (Go on Linux), the JDK truststore (Java)")
		d.Advise("don't turn certificate checks off: that lets anyone in between read and change the traffic")
		return d
	}
	return nil
}

// lookupHost looks a name up on this machine; tests replace it.
var lookupHost = net.DefaultResolver.LookupHost

// lookupAgain looks host up here. found: it resolves; known false: the lookup itself got no
// answer, so whether the name exists is unknown.
func lookupAgain(host string) (found, known bool) {
	ctx, cancel := context.WithTimeout(context.Background(), services.RemoteLimit)
	defer cancel()
	_, err := lookupHost(ctx, host)
	var dns *net.DNSError
	switch {
	case err == nil:
		return true, true
	case errors.As(err, &dns) && dns.IsNotFound:
		return false, true
	}
	return false, false
}

// lookupFailed finds the host name a failed DNS lookup was for.
func lookupFailed(out string) string {
	m := checks.Find(`getaddrinfo (?:ENOTFOUND|EAI_AGAIN) ([\w.-]+)|lookup ([\w.-]+)(?: on [^\s]+:\d+)?: (?:no such host|server misbehaving)|([\w-]+(?:\.[\w-]+)+): Name or service not known|could not translate host name "([^"]+)"|UnknownHostException: ([\w.-]+)|tcp connect \(([\w.-]+):\d+\): non-existing domain`, out)
	if m == nil {
		return ""
	}
	return m[1] + m[2] + m[3] + m[4] + m[5] + m[6]
}
