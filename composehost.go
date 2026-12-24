package main

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// composeNameRule: a program run on this machine looked up a compose service's name.
func composeNameRule(t *Target, r *Result) *checks.Diagnosis {
	host := lookupFailed(r.out)
	file, c, ok := composeHost(".", ".", host)
	if !ok {
		return nil
	}
	from := envKeyNaming(".", ".", host)
	port := 0
	if m := fromLine.FindStringSubmatch(from); m != nil {
		if v := envValue(".", m[1], m[2]); v != "" {
			if pm := regexp.MustCompile(`(?:^|//|@)` + regexp.QuoteMeta(host) + `:(\d+)`).FindStringSubmatch(v); pm != nil {
				port, _ = strconv.Atoi(pm[1])
			}
		}
	}
	if port == 0 {
		port, _ = strconv.Atoi(servicePort[c.Service])
	}
	note := composeNameNote(".", ".", file, c, host, port, from)
	cause, rest, _ := strings.Cut(note, ". ")
	d := &checks.Diagnosis{Cause: cause}
	if rest != "" {
		d.Advise("%s", rest)
	}
	return d
}
