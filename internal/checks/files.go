package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func ReadLines(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	return splitLines(b)
}

func splitLines(b []byte) []string {
	return strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
}

func Exists(p string) bool { _, err := os.Stat(p); return err == nil }

func UserFile(f string) bool {
	if f == "" || !Exists(f) {
		return false
	}
	rel := RelPath(f)
	if rel == "" {
		return false
	}
	for _, p := range strings.Split(filepath.ToSlash(rel), "/") {
		if skipDirs[p] || p == "site-packages" {
			return false
		}
	}
	return true
}

// RelPath gives f relative to the current folder, or "" if it's outside. Links are resolved
// on both sides first: on macOS the temp folder /var/... is a link to /private/var/....
func RelPath(f string) string {
	a, _ := filepath.Abs(f)
	wd, _ := os.Getwd()
	if rw, err := filepath.EvalSymlinks(wd); err == nil {
		if ra, err := filepath.EvalSymlinks(a); err == nil {
			wd, a = rw, ra
		}
	}
	rel, err := filepath.Rel(wd, a)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	return rel
}

func Find(re, s string) []string { return Pat(re).FindStringSubmatch(s) }

var skipDirs = map[string]bool{"node_modules": true, ".git": true, ".venv": true, "venv": true, "env": true,
	"target": true, "build": true, "dist": true, "__pycache__": true, "vendor": true, ".next": true}

// Walk visits project files, with a cap so huge folders stay fast.
func Walk(fn func(path string) bool) { walkFrom(".", fn) }

// walkFrom is walk in the folder root.
func walkFrom(root string, fn func(path string) bool) {
	n := 0
	filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() {
			if p != root && skipDirs[e.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if n++; n > 20000 || !fn(p) {
			return filepath.SkipAll
		}
		return nil
	})
}

func FindFile(base string) string {
	found := ""
	Walk(func(p string) bool {
		if filepath.Base(p) == base {
			found = p
		}
		return found == ""
	})
	return found
}

// FindFiles lists the files called base below this folder, at most depth folders down,
// leaving out dependencies (node_modules, vendor, .venv...).
func FindFiles(base string, depth int) []string {
	var found []string
	Walk(func(p string) bool {
		if filepath.Base(p) == base && strings.Count(filepath.ToSlash(p), "/") <= depth {
			found = append(found, p)
		}
		return len(found) < 10
	})
	return found
}

var srcExt = map[string]bool{".py": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".jsx": true,
	".tsx": true, ".go": true, ".java": true, ".c": true, ".cpp": true, ".cc": true, ".h": true, ".rs": true, ".rb": true, ".php": true,
	".cs": true, ".ex": true, ".exs": true, ".dart": true, ".kt": true, ".scala": true, ".swift": true, ".zig": true, ".hs": true, ".clj": true, ".pl": true, ".pm": true, ".lua": true, ".R": true, ".r": true}

// Grep returns the first file:line in the project's source matching re.
func Grep(re *Re) (string, int, []string) { return GrepLang(re, "") }

// GrepLang is Grep in one language's files. A big project has thousands, and hardly any can match:
// a file without the pattern's words is skipped whole, before it's cut into lines.
func GrepLang(re *Re, lang string) (string, int, []string) {
	var file string
	var line int
	var sub []string
	Walk(func(p string) bool {
		if !srcExt[filepath.Ext(p)] || (lang != "" && LangOfExt(p) != lang) {
			return true
		}
		if st, err := os.Stat(p); err != nil || st.Size() > 1<<20 {
			return true
		}
		b, err := os.ReadFile(p)
		if err != nil || !re.InFile(b) {
			return true
		}
		for i, l := range splitLines(b) {
			if m := re.FindStringSubmatch(l); m != nil {
				file, line, sub = p, i+1, m
				return false
			}
		}
		return true
	})
	return file, line, sub
}

func FileNames(dir string) []string {
	es, _ := os.ReadDir(dir)
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func ParseEnvFile(p string) map[string]string {
	m := map[string]string{}
	for _, l := range ReadLines(p) {
		l = strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(l, "\ufeff")), "export ")
		k, v, ok := strings.Cut(l, "=")
		k = strings.TrimSpace(k)
		if !ok || strings.HasPrefix(k, "#") || k == "" {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) > 1 && (v[0] == '"' || v[0] == '\'') && strings.IndexByte(v[1:], v[0]) >= 0 {
			v = v[1 : 1+strings.IndexByte(v[1:], v[0])]
		} else if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		m[k] = v
	}
	return m
}

func Distance(a, b string) int {
	x, y := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	prev := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur := make([]int, len(y)+1)
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			c := 1
			if x[i-1] == y[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(y)]
}

func Closest(want string, have []string) string {
	best, bd := "", max(1, len(want)/3)+1
	for _, h := range have {
		if h == want {
			continue
		}
		d := Distance(want, h)
		if filepath.Ext(want) == "" { // './utls' should find utils.js
			d = min(d, Distance(want, strings.TrimSuffix(h, filepath.Ext(h))))
		}
		if d < bd {
			best, bd = h, d
		}
	}
	return best
}

var ident = regexp.MustCompile(`[A-Za-z_$][\w$]*`)

// ClosestIdent looks for a likely spelling among the names used in a file.
func ClosestIdent(want, file string) string {
	seen := map[string]bool{}
	var names []string
	for _, l := range ReadLines(file) {
		for _, w := range ident.FindAllString(l, -1) {
			if !seen[w] {
				seen[w] = true
				names = append(names, w)
			}
		}
	}
	return Closest(want, names)
}

// NotTheApp are folders that hold someone else's code, or what a build made.
var NotTheApp = map[string]bool{"node_modules": true, ".git": true, "dist": true, "build": true, ".next": true,
	"vendor": true, "venv": true, ".venv": true, "coverage": true, "out": true}

func Contains(s []string, x string) bool {
	for _, v := range s {
		if filepath.Clean(v) == filepath.Clean(x) {
			return true
		}
	}
	return false
}

func Atoi(s string) int { n := 0; fmt.Sscan(s, &n); return n }

func ContainsInt(s []int, n int) bool {
	for _, x := range s {
		if x == n {
			return true
		}
	}
	return false
}

// SortedKeys gives a map's keys in order: Go's map order changes between runs, and a plan must not.
func SortedKeys(m map[string]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
