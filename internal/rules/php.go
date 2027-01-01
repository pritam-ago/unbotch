package rules

import (
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// phpFuncs says which extension brings a function, by the start of its name.
var phpFuncs = []struct{ prefix, ext string }{{"mb_", "mbstring"}, {"curl_", "curl"}, {"imagecreate", "gd"}, {"imagepng", "gd"}, {"imagejpeg", "gd"},
	{"simplexml_", "xml"}, {"xml_", "xml"}, {"utf8_", "xml"}, {"bc", "bcmath"}, {"mysqli_", "mysqli"}, {"pg_", "pgsql"}, {"intl", "intl"}, {"numfmt_", "intl"},
	{"openssl_", "openssl"}, {"sodium_", "sodium"}, {"gmp_", "gmp"}, {"ldap_", "ldap"}, {"pcntl_", "pcntl"}, {"zip_", "zip"}, {"ctype_", "ctype"}, {"token_", "tokenizer"}}

func phpRules(t *Target, r *Result) *checks.Diagnosis {
	install := checks.Fix{Desc: "install the project's packages (composer install)", Does: checks.Installs,
		Apply: func() error { return checks.Loud("composer", "install") }}
	notInstalled := func(d *checks.Diagnosis) *checks.Diagnosis {
		switch {
		case !checks.Exists("composer.json"):
			d.Advise("run composer install in the folder with composer.json")
		case checks.Has("composer"):
			d.Check("this project has composer.json, and no vendor folder")
			d.Fixes = []checks.Fix{install}
		default:
			d.Check("this project has composer.json, but Composer isn't installed")
			d.Advise("install Composer (getcomposer.org), then: composer install")
		}
		return d
	}
	if checks.Pat(`Failed opening required '[^'\n]*vendor[\\/]autoload\.php'`).MatchString(r.Out) {
		d := &checks.Diagnosis{Cause: "the project's PHP packages aren't installed: vendor/autoload.php is missing"}
		if checks.Exists("vendor/autoload.php") {
			d.Check("this folder has vendor/autoload.php, so the path in the require line is wrong")
			return d
		}
		return notInstalled(d)
	}
	if m := checks.Find(`requires? PHP extension ext-(\w+)[^\n]*missing from your system|requires ext-(\w+) [^\n]*missing from your system`, r.Out); m != nil {
		return phpExt(m[1]+m[2], "the project needs the PHP extension "+m[1]+m[2]+", and this PHP doesn't have it")
	}
	if m := checks.Find(`dependencies require a PHP version "([^"]+)"\.(?: You are running ([\d.]+\d))?`, r.Out); m != nil {
		return phpVersion(m[1], m[2])
	}
	if m := checks.Find(`requires php (\S+) but your php version \(([\d.]+\d)[^)]*\) does not satisfy`, r.Out); m != nil {
		return phpVersion(m[1], m[2])
	}
	if strings.Contains(r.Out, "No application encryption key has been specified") {
		d := &checks.Diagnosis{Cause: "Laravel has no APP_KEY, the key it encrypts cookies and sessions with"}
		if !checks.Exists("artisan") {
			d.Advise("in the project's folder: php artisan key:generate")
			return d
		}
		if !checks.Exists(".env") {
			d.Check("there's no .env here, which is where the key goes")
			d.Advise("copy .env.example to .env, then: php artisan key:generate")
			return d
		}
		d.Check(".env is here, and its APP_KEY is empty or missing")
		d.Fixes = []checks.Fix{{Desc: "make one (php artisan key:generate)", Does: "writes APP_KEY in .env",
			Apply: func() error { return checks.Loud("php", "artisan", "key:generate") }}}
		return d
	}
	if m := checks.Find(`Database file at path \[([^\]\n]+)\] does not exist`, r.Out); m != nil {
		path := m[1]
		d := &checks.Diagnosis{Cause: "Laravel's SQLite database file doesn't exist yet: " + rubyRel(path)}
		if checks.Exists("artisan") && !checks.Exists(path) && strings.HasSuffix(path, ".sqlite") && !strings.HasPrefix(rubyRel(path), "..") && rubyRel(path) != path {
			d.Check("it belongs in this project, and nothing is there")
			d.Fixes = []checks.Fix{{Desc: "create it empty and run the migrations", Does: "creates " + rubyRel(path) + " and its tables",
				Apply: func() error {
					f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
					if err != nil {
						return err
					}
					f.Close()
					return checks.Loud("php", "artisan", "migrate")
				}}}
		} else {
			d.Advise("create the file, or fix DB_DATABASE in .env, then: php artisan migrate")
		}
		return d
	}
	if strings.Contains(r.Out, "could not find driver") && checks.Pat(`PDOException|QueryException|\bPDO\b`).MatchString(r.Out) {
		kind := ""
		if m := checks.Find(`Connection: (\w+)`, r.Out); m != nil {
			kind = m[1]
		} else {
			kind = checks.ParseEnvFile(".env")["DB_CONNECTION"]
		}
		ext := map[string]string{"mysql": "pdo_mysql", "mariadb": "pdo_mysql", "pgsql": "pdo_pgsql", "sqlite": "pdo_sqlite", "sqlsrv": "pdo_sqlsrv"}[kind]
		if ext == "" {
			d := &checks.Diagnosis{Cause: "PHP has no driver for the database this code opens"}
			d.Advise("see which it has: php -m | grep pdo. MySQL needs pdo_mysql, PostgreSQL pdo_pgsql, SQLite pdo_sqlite")
			return d
		}
		return phpExt(ext, "PHP has no driver for "+kind+": the extension "+ext+" isn't on")
	}
	if m := checks.Find(`Call to undefined function (?:[\w\\]+\\)?(\w+)\(\)`, r.Out); m != nil {
		for _, f := range phpFuncs {
			if strings.HasPrefix(m[1], f.prefix) && (f.prefix != "bc" || checks.Contains([]string{"bcadd", "bcsub", "bcmul", "bcdiv", "bcmod", "bcpow", "bccomp", "bcscale", "bcsqrt", "bcpowmod"}, m[1])) {
				return phpAt(phpExt(f.ext, "PHP doesn't have "+m[1]+"(): it comes with the extension "+f.ext), r.Out)
			}
		}
		d := &checks.Diagnosis{Cause: "the code calls " + m[1] + "(), and no function has that name"}
		d.Advise("check the spelling, and that the file defining it is loaded")
		return phpAt(d, r.Out)
	}
	if m := checks.Find(`Class "([\w\\]+)" not found`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "PHP can't find the class " + m[1]}
		if checks.Exists("composer.json") && !checks.Exists("vendor") {
			return phpAt(notInstalled(d), r.Out)
		}
		if strings.Contains(m[1], `\`) {
			d.Advise("check the namespace and the use line. If you just added the class: composer dump-autoload")
		} else {
			d.Advise("it may need a use line at the top of the file, with the class's namespace")
		}
		return phpAt(d, r.Out)
	}
	if m := checks.Find(`(?m)^(?:PHP )?Parse error:\s+(?:syntax error, )?(.+) in (\S.*?) on line (\d+)\s*$`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "PHP can't read this file: " + m[1], File: m[2], Line: checks.Atoi(m[3])}
		if strings.Contains(m[1], `expecting "," or ";"`) || strings.Contains(m[1], `expecting ";"`) {
			d.Advise("a semicolon is probably missing at the end of the line before")
		}
		return d
	}
	if m := checks.Find(`(?m)^(?:PHP )?Fatal error:\s+Uncaught ([\w\\]+): (.+?) in (\S.*?):(\d+)\s*$`, r.Out); m != nil {
		return phpAt(&checks.Diagnosis{Cause: m[1] + ": " + m[2]}, r.Out)
	}
	return nil
}

// phpAt puts the line of the user's own code in d.
func phpAt(d *checks.Diagnosis, out string) *checks.Diagnosis {
	for _, m := range checks.Pat(`(?m)(?: in |^#\d+ )([^\s()]+\.php)(?::|\()(\d+)`).FindAllStringSubmatch(out, -1) {
		if checks.UserFile(m[1]) {
			d.File, d.Line = m[1], checks.Atoi(m[2])
			break
		}
	}
	return d
}

func phpVersion(want, have string) *checks.Diagnosis {
	d := &checks.Diagnosis{Cause: "the project's packages need PHP " + want}
	if have != "" {
		d.Cause += ", and this is PHP " + have
	}
	d.Advise("use a PHP that fits %s for this project, then: composer install", want)
	return d
}

// phpExt says how to turn on a PHP extension here.
func phpExt(ext, cause string) *checks.Diagnosis {
	d := &checks.Diagnosis{Cause: cause}
	if checks.Has("php") {
		out, err := checks.Quiet(10*time.Second, nil, "php", "-m")
		if err == nil && regexp.MustCompile(`(?mi)^`+regexp.QuoteMeta(ext)+`\s*$`).MatchString(out) {
			d.Check("the php on your PATH has %s, so another PHP ran this, like a web server's", ext)
			return d
		}
		if err == nil {
			d.Check("php -m doesn't list %s", ext)
		}
	}
	pkg := map[string]string{"pdo_mysql": "mysql", "mysqli": "mysql", "pdo_pgsql": "pgsql", "pdo_sqlite": "sqlite3"}[ext]
	if pkg == "" {
		pkg = ext
	}
	switch runtime.GOOS {
	case "windows":
		d.Advise("in php.ini (php --ini shows where), take the ; off the line extension=%s, then run again", ext)
	case "darwin":
		d.Advise("Homebrew's PHP has the common ones built in. For others: pecl install %s", ext)
	default:
		d.Advise("on Debian and Ubuntu: sudo apt install php-%s. Other systems name the package much the same", pkg)
	}
	return d
}
