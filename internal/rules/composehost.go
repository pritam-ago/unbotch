package rules

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
)

// composeNameRule: a program run on this machine looked up a compose service's name.
func composeNameRule(t *Target, r *Result) *checks.Diagnosis {
	host := lookupFailed(r.Out)
	file, c, ok := plan.ComposeHost(".", ".", host)
	if !ok {
		return nil
	}
	from := plan.EnvKeyNaming(".", ".", host)
	port := 0
	if m := plan.FromLine.FindStringSubmatch(from); m != nil {
		if v := plan.EnvValue(".", m[1], m[2]); v != "" {
			if pm := regexp.MustCompile(`(?:^|//|@)` + regexp.QuoteMeta(host) + `:(\d+)`).FindStringSubmatch(v); pm != nil {
				port, _ = strconv.Atoi(pm[1])
			}
		}
	}
	if port == 0 {
		port, _ = strconv.Atoi(plan.ServicePort[c.Service])
	}
	note := plan.ComposeNameNote(".", ".", file, c, host, port, from)
	cause, rest, _ := strings.Cut(note, ". ")
	d := &checks.Diagnosis{Cause: cause}
	if rest != "" {
		d.Advise("%s", rest)
	}
	return d
}
