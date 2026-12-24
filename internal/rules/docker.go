package rules

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/services"
)

func dockerRules(t *Target, r *Result) *checks.Diagnosis {
	if regexp.MustCompile(`Cannot connect to the Docker daemon|pipe[/\\]docker\w*Engine|docker daemon is not running`).MatchString(r.Out) {
		why := services.DockerDown()
		if why == "" {
			d := &checks.Diagnosis{Cause: "Docker wasn't answering, but it is now: it was probably still starting"}
			d.Check("docker info works now")
			d.Fixes = []checks.Fix{{Desc: "run it again", Safe: true, Apply: func() error { return nil }}}
			return d
		}
		if why != services.DockerNotRunning && !strings.Contains(why, "isn't running") {
			// docker info failed another way: that, not a guess.
			d := &checks.Diagnosis{Cause: "the program couldn't reach Docker"}
			d.Check("I asked too: %s", why)
			return d
		}
		d := &checks.Diagnosis{Cause: "Docker isn't running"}
		d.Check("docker info doesn't get an answer either")
		d.Advise("start Docker Desktop (on Linux: sudo systemctl start docker), wait until it says it's running, then try again")
		return d
	}
	if strings.Contains(r.Out, "\r'") || strings.Contains(r.Out, `$'\r'`) {
		d := &checks.Diagnosis{Cause: "a shell script has Windows line endings (CRLF), and Linux reads the \\r as part of each line"}
		if fs := crlfScripts(); len(fs) > 0 {
			d.Check("these have CRLF endings: %s", strings.Join(fs, ", "))
		}
		d.Advise("save it with LF endings (your editor's status bar can switch it), and add *.sh text eol=lf to .gitattributes so git keeps it that way")
		return d
	}
	return nil
}

// crlfScripts lists up to 3 shell scripts in the project with Windows line endings.
func crlfScripts() []string {
	var found []string
	checks.Walk(func(p string) bool {
		b, err := os.ReadFile(p)
		if err == nil && (filepath.Ext(p) == ".sh" || bytes.HasPrefix(b, []byte("#!"))) && bytes.Contains(b, []byte("\r\n")) {
			found = append(found, filepath.ToSlash(p))
		}
		return len(found) < 3
	})
	return found
}
