package rules

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
	"github.com/pritam-ago/unbotch/internal/plan"
	"github.com/pritam-ago/unbotch/internal/services"
)

var pullAccessDenied = checks.Rx(`(?i)pull access denied for ([^\s,]+)`)

func dockerRules(t *Target, r *Result) *checks.Diagnosis {
	if m := pullAccessDenied.FindStringSubmatch(r.Out); m != nil {
		image := strings.Trim(m[1], `"'`)
		if file, service, ok := composeBuildFor(image); ok {
			d := &checks.Diagnosis{Cause: fmt.Sprintf(
				"Docker tried to pull %s before it was built: the %s service in %s builds this image locally",
				image, service, file)}
			d.Check("%s service %s sets image %s and has a build section", file, service, image)
			d.Advise("build it locally first with `docker compose build` (or `docker compose up --build`)")
			return d
		}
		if checks.Pat(`^(?:docker\.io/)?minio/(?:minio|mc)$`).MatchString(image) {
			d := &checks.Diagnosis{Cause: image + " is gone from Docker Hub, so the login Docker suggests won't help"}
			d.Advise("use another S3 server's image in the compose file, like versity/versitygw, with its own settings")
			d.Advise("or, when the compose file isn't yours to change: start S3 storage another way, on the port the app expects")
			return d
		}
		d := &checks.Diagnosis{Cause: fmt.Sprintf(
			"Docker couldn't pull %s: the repository doesn't exist, the name or tag may be mistyped, or the image may be private",
			image)}
		login := "docker login"
		if host := registryHost(image); host != "" {
			login += " " + host
		}
		d.Advise("check the image name and tag for a typo; if it is private, run `%s` first (unbotch never logs in for you)", login)
		return d
	}
	if checks.Pat(`Cannot connect to the Docker daemon|pipe[/\\]docker\w*Engine|docker daemon is not running`).MatchString(r.Out) {
		why := services.DockerDown()
		if why == "" {
			d := &checks.Diagnosis{Cause: "the error says Docker wasn't answering, but it answers now"}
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

func composeBuildFor(image string) (file, service string, ok bool) {
	for _, f := range plan.ComposeFiles(".", ".") {
		for _, svc := range plan.ReadCompose(f) {
			if svc.Build && svc.Image != "" &&
				(svc.Image == image || imageRepository(svc.Image) == imageRepository(image)) {
				return f, svc.Name, true
			}
		}
	}
	return "", "", false
}

func imageRepository(image string) string {
	image = strings.TrimSpace(strings.Trim(image, `"'`))
	if i := strings.Index(image, "@"); i >= 0 {
		image = image[:i]
	}
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		image = image[:i]
	}
	return image
}

func registryHost(image string) string {
	host, _, found := strings.Cut(imageRepository(image), "/")
	if found && (strings.Contains(host, ".") || strings.Contains(host, ":") || host == "localhost") {
		return host
	}
	return ""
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
