package rules

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
	"github.com/pritam-ago/unbotch/internal/testkit/upkit"
)

// Looking a name up again: "doesn't resolve" only when the answer is that it doesn't exist.
func TestLookupAgainThreeAnswers(t *testing.T) {
	old := lookupHost
	defer func() { lookupHost = old }()
	testkit.InDir(t, t.TempDir())
	for _, c := range []struct {
		name string
		err  error
		want string
		not  string
	}{
		{"it exists now", nil, "resolves now", "doesn't resolve"},
		{"it doesn't exist", &net.DNSError{Err: "no such host", Name: "db.example.test", IsNotFound: true}, "doesn't resolve on this machine either", "couldn't look it up"},
		{"no answer", &net.DNSError{Err: "i/o timeout", Name: "db.example.test", IsTimeout: true}, "I couldn't look it up here either", "doesn't resolve"},
	} {
		t.Run(c.name, func(t *testing.T) {
			lookupHost = func(context.Context, string) ([]string, error) { return []string{"10.0.0.1"}, c.err }
			if c.err != nil {
				lookupHost = func(context.Context, string) ([]string, error) { return nil, c.err }
			}
			d := netRules(&Target{}, &Result{Out: "Error: getaddrinfo ENOTFOUND db.example.test\n"})
			s := upkit.DiagText(d)
			if !strings.Contains(s, c.want) || strings.Contains(s, c.not) {
				t.Errorf("want %q, not %q:\n%s", c.want, c.not, s)
			}
		})
	}
}
