package rules

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// A name one letter off a popular package is far more often a typo than a real package, and
// installing it is how typosquatted packages get in: someone publishes "reqeusts" with malware
// in it, waiting for the slip. So a name close to one of these is never offered for install;
// unbotch names the package it was probably meant to be instead.

// popularPy are often-used Python packages, by the name you import and the name pip installs.
var popularPy = strings.Fields(`requests numpy pandas flask django fastapi uvicorn pydantic sqlalchemy scipy matplotlib
seaborn sklearn scikit-learn torch torchvision tensorflow keras opencv-python pillow beautifulsoup4 bs4 lxml pyyaml yaml
dotenv python-dotenv redis pymongo psycopg2 psycopg2-binary psycopg boto3 botocore pytest rich click typer tqdm httpx
aiohttp celery jinja2 werkzeug gunicorn openai anthropic transformers selenium scrapy pygame streamlit gradio plotly
nltk spacy sympy networkx paramiko cryptography bcrypt passlib alembic marshmallow attrs arrow pendulum pytz dateutil
python-dateutil markdown openpyxl pyautogui discord tweepy websockets psutil colorama termcolor tabulate pydub moviepy
imageio joblib xgboost lightgbm statsmodels langchain pyjwt mysqlclient pymysql flask-cors flask-sqlalchemy
djangorestframework pyttsx3 pyinstaller setuptools wheel virtualenv attr jwt`)

// popularNpm are often-used npm packages.
var popularNpm = strings.Fields(`express react react-dom next vue axios lodash mongoose dotenv cors nodemon jsonwebtoken
bcrypt bcryptjs body-parser socket.io socket.io-client uuid moment dayjs chalk commander yargs typescript ts-node tsx vite
webpack eslint prettier jest vitest mocha chai supertest mysql2 pg sequelize prisma redis ioredis multer cookie-parser
express-session passport helmet morgan winston zod joi yup react-router-dom redux react-redux tailwindcss postcss
autoprefixer sass styled-components framer-motion three chart.js cheerio puppeteer playwright node-fetch firebase stripe
nodemailer sharp openai graphql mongodb knex fastify koa svelte nuxt astro concurrently cross-env rimraf
express-validator validator date-fns formik react-hook-form swr zustand clsx`)

// likelyTypo is the popular package that name is probably a misspelling of: a letter
// dropped, doubled or changed inside the name, or two letters swapped ("reqeusts", "flsk",
// "expresss"). "" when name is itself one of them, or close to none. A letter added at the
// front or a new one at the end makes another real name as often as a typo (preact, dotenvx),
// so those don't count, and names under 4 letters are left alone.
func likelyTypo(name string, popular []string) string {
	n := strings.ToLower(name)
	if len(n) < 4 {
		return ""
	}
	for _, p := range popular {
		if norm(p) == norm(n) {
			return ""
		}
	}
	for _, p := range popular {
		if len(p) < 4 {
			continue
		}
		if swapped(n, p) || oneOff(n, p) {
			return p
		}
	}
	return ""
}

// oneOff says whether a is b with one letter changed, dropped, or doubled, but not with a new
// letter in front or a different one at the end.
func oneOff(a, b string) bool {
	if checks.Distance(a, b) != 1 {
		return false
	}
	switch {
	case len(a) == len(b): // one letter changed, but PyQt5 is not a slip for PyQt6
		for i := range a {
			if a, b := strings.ToLower(a), strings.ToLower(b); a[i] != b[i] {
				return !(isDigit(a[i]) && isDigit(b[i]))
			}
		}
		return false
	case len(a) < len(b): // one dropped
		return true
	}
	// one added: only a doubled letter ("expresss"), not a prefix or a new last letter
	for i := 1; i < len(a); i++ {
		if a[:i]+a[i+1:] == b && a[i] == a[i-1] {
			return true
		}
	}
	return false
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// swapped says whether a and b differ only by two letters next to each other trading places.
func swapped(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i+1 < len(a); i++ {
		if a[:i]+string(a[i+1])+string(a[i])+a[i+2:] == b {
			return true
		}
	}
	return false
}

// reqLine finds the requirements file and line that names pkg (as pip reads names), or "".
func reqLine(pkg string) (string, int) {
	fs, _ := filepath.Glob("requirements*.txt")
	for _, f := range fs {
		for i, l := range checks.ReadLines(f) {
			if m := reqName.FindStringSubmatch(strings.SplitN(l, "#", 2)[0]); m != nil && norm(m[1]) == norm(pkg) {
				return f, i + 1
			}
		}
	}
	return "", 0
}

// reqTypo finds a name in a requirements file that is close to pkg, the package the code
// imports: "flsk" for flask.
func reqTypo(pkg string) (file, name string, line int) {
	fs, _ := filepath.Glob("requirements*.txt")
	for _, f := range fs {
		for i, l := range checks.ReadLines(f) {
			m := reqName.FindStringSubmatch(strings.SplitN(l, "#", 2)[0])
			if m == nil || norm(m[1]) == norm(pkg) {
				continue
			}
			if likelyTypo(m[1], []string{pkg}) != "" {
				return f, m[1], i + 1
			}
		}
	}
	return "", "", 0
}

// reqName is the package name at the start of a requirements line.
var reqName = regexp.MustCompile(`^\s*([A-Za-z0-9][\w.\-]*)`)

// lookalikes lists the names a project asks to install that are a letter off a popular
// package, as "expresss (express?)": in package.json for npm, in requirements files for pip.
// An install that would fetch one is asked about, never run by itself.
func lookalikes(lang string) []string {
	var out []string
	add := func(name string, popular []string) {
		if want := likelyTypo(name, popular); want != "" {
			out = append(out, name+" ("+want+"?)")
		}
	}
	if lang == "python" {
		fs, _ := filepath.Glob("requirements*.txt")
		for _, f := range fs {
			for _, l := range checks.ReadLines(f) {
				if m := reqName.FindStringSubmatch(strings.SplitN(l, "#", 2)[0]); m != nil && !strings.HasPrefix(strings.TrimSpace(l), "-") {
					add(m[1], popularPy)
				}
			}
		}
		return out
	}
	if p, _ := checks.ReadPkg(); p != nil {
		for _, deps := range []map[string]string{p.Dependencies, p.DevDependencies} {
			for _, name := range checks.SortedKeys(deps) {
				add(name, popularNpm)
			}
		}
	}
	return out
}

// guardInstall makes an install fix ask first, and says why, when the project lists a
// look-alike of a popular package: the install would fetch it.
func guardInstall(d *checks.Diagnosis, lang string) {
	l := lookalikes(lang)
	if len(l) == 0 {
		return
	}
	file := "package.json also lists"
	if lang == "python" {
		file = "the requirements also list"
	}
	d.Check("%s %s: one letter off a popular package, so check it before installing", file, strings.Join(l, ", "))
	for i := range d.Fixes {
		d.Fixes[i].Safe = false
	}
}
