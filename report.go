package main

import (
	"net/url"
	"os"
	"os/user"
	"regexp"
	"sort"
	"strings"
)

// removed counts what redact took out, so the report can say so.
type removed struct{ env, secrets, urls, names int }

// .env values that tell what's going on without giving anything away.
var harmless = regexp.MustCompile(`(?i)^(\d+|true|false|yes|no|on|off|null|none|development|production|test|staging|local|localhost|debug|info|warn|error)$`)

var (
	privateKey = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?-----END [A-Z ]*PRIVATE KEY-----`)
	urlLogin   = regexp.MustCompile(`([a-zA-Z][\w+.-]*://[^:/\s@]+):([^@/\s]+)@`)
	tokens     = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,}|npm_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|` +
		`[sr]k_(?:live|test)_[A-Za-z0-9]{10,}|sk-(?:ant-|proj-)?[A-Za-z0-9_-]{20,}|xox[abprs]-[A-Za-z0-9-]{10,}|AIza[\w-]{30,}|` +
		`eyJ[\w-]+\.eyJ[\w-]+\.[\w-]+)`)
	authHeader = regexp.MustCompile(`(?i)\b((?:Bearer|Basic|Token)\s+)[\w.~+/=-]{6,}`)
	keyValue   = regexp.MustCompile(`(?i)\b(password|passwd|pwd|secret|client_secret|token|access_token|refresh_token|api[_-]?key|apikey|auth_token|credentials?|private[_-]?key)(["']?\s*[:=]\s*["']?)([^\s"'&,;}]+)`)
	usersPath  = regexp.MustCompile(`(?i)\b([A-Z]:[\\/]+Users[\\/]+)([^\\/\s"'<>:]+)`)
	unixHome   = regexp.MustCompile(`(/(?:home|Users)/)([^/\s"'<>:]+)`)
	email      = regexp.MustCompile(`\b[\w.+-]+@[\w-]+(?:\.[\w-]+)+\b`)
)

// redact removes secrets and personal details from s: .env values, secret-looking
// environment variables, passwords in URLs, tokens and keys, the user's name in paths,
// the computer's name and email addresses.
func redact(s string, env map[string]string) (string, removed) {
	var n removed
	replace := func(re *regexp.Regexp, with string, count *int) {
		s = re.ReplaceAllStringFunc(s, func(m string) string {
			*count++
			return re.ReplaceAllString(m, with)
		})
	}
	replace(privateKey, "<private key removed>", &n.secrets)
	replace(urlLogin, "$1:<redacted>@", &n.urls)

	// Values from .env and from secret-looking variables, also in their URL-encoded forms.
	var vals []string
	for _, v := range env {
		if len(v) >= 4 && !harmless.MatchString(v) {
			vals = append(vals, v)
		}
	}
	secretName := regexp.MustCompile(`(?i)TOKEN|SECRET|PASSWORD|PASSWD|KEY|AUTH|CREDENTIAL|PRIVATE|SESSION|COOKIE`)
	for _, e := range os.Environ() {
		if k, v, _ := strings.Cut(e, "="); secretName.MatchString(k) && len(v) >= 6 {
			vals = append(vals, v)
		}
	}
	sort.Slice(vals, func(i, j int) bool { return len(vals[i]) > len(vals[j]) }) // longest first
	for _, v := range vals {
		for _, form := range []string{v, url.QueryEscape(v), url.PathEscape(v), strings.ReplaceAll(url.QueryEscape(v), "+", "%20")} {
			if c := strings.Count(s, form); c > 0 {
				s = strings.ReplaceAll(s, form, "<redacted>")
				n.env += c
			}
		}
	}
	replace(tokens, "<redacted>", &n.secrets)
	replace(authHeader, "$1<redacted>", &n.secrets)
	replace(keyValue, "$1$2<redacted>", &n.secrets)

	// Personal details: the home folder, user names in paths, the user and computer names.
	if home, err := os.UserHomeDir(); err == nil && len(home) > 3 {
		for _, h := range []string{home, strings.ReplaceAll(home, `\`, "/")} {
			if c := strings.Count(strings.ToLower(s), strings.ToLower(h)); c > 0 {
				s = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(h)).ReplaceAllString(s, "~")
				n.names += c
			}
		}
	}
	replace(usersPath, "$1<user>", &n.names)
	replace(unixHome, "$1<user>", &n.names)
	names := map[string]string{}
	if u, err := user.Current(); err == nil {
		names[u.Username[strings.LastIndexAny(u.Username, `\/`)+1:]], names[u.Name] = "<user>", "<user>"
	}
	if h, err := os.Hostname(); err == nil {
		names[h] = "<computer>"
	}
	for name, with := range names {
		if len(name) >= 3 {
			replace(regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(name)+`\b`), with, &n.names)
		}
	}
	replace(email, "<email>", &n.names)
	return s, n
}
