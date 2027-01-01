package rules

import (
	"path/filepath"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

func dbRules(t *Target, r *Result) *checks.Diagnosis {
	if strings.Contains(r.Out, "MongoDB Atlas cluster") && strings.Contains(r.Out, "IP") {
		d := &checks.Diagnosis{Cause: "MongoDB Atlas refused this computer: its IP address isn't on the cluster's access list"}
		d.Advise("in Atlas: Network Access, Add IP Address, Add Current IP Address. A home IP can change, so this comes back")
		return d
	}
	if m := checks.Find(`password authentication failed for user "([^"]+)"|Access denied for user '([^']+)'@|bad auth|Authentication failed\.|P1000: Authentication failed|SQLSTATE\[28000\]`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "the database is running, but it refused the user name or password"}
		if u := m[1] + m[2]; u != "" {
			d.Cause += " (user " + u + ")"
		}
		if k := dbURLVar(); k != "" {
			d.Check("the connection settings are in .env as %s (value not shown)", k)
		}
		d.Advise("compare the user and password with the database's own. In a URL, a password with @, # or / must be URL-encoded")
		return d
	}
	if m := checks.Find(`database "([^"]+)" does not exist|Unknown database '([^']+)'`, r.Out); m != nil {
		name := m[1] + m[2]
		d := &checks.Diagnosis{Cause: "the database server is up, but it has no database called " + name}
		d.Advise("create it (PostgreSQL: createdb %s, MySQL: CREATE DATABASE %s;), or run the project's setup script if it has one", name, name)
		return d
	}
	if m := checks.Find("relation \"([^\"]+)\" does not exist|no such table: ([\\w.]+)|Table '([^']+)' doesn't exist|The table `([^`]+)` does not exist", r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "the database has no table " + m[1] + m[2] + m[3] + m[4] + " yet, so the migrations probably haven't run"}
		if cmd := migrateCommand(); cmd != nil {
			d.Check("this project migrates with: %s", strings.Join(cmd, " "))
			d.Fixes = []checks.Fix{{Desc: "run the migrations (" + strings.Join(cmd, " ") + ")", Does: "changes the database",
				Apply: func() error { return checks.Loud(cmd[0], cmd[1:]...) }}}
		} else {
			d.Advise("run the project's migration command. I couldn't find one here")
		}
		return d
	}
	return nil
}

// dbURLVar names the .env variable that holds a database address, never its value.
func dbURLVar() string {
	for k, v := range checks.ParseEnvFile(".env") {
		if strings.Contains(v, "://") && checks.Pat(`(?i)DATABASE|DB|MONGO|POSTGRES|MYSQL|SQL`).MatchString(k) {
			return k
		}
	}
	return ""
}

// migrateCommand finds how this project creates its tables. Commands that can wipe data,
// like prisma migrate dev, are never chosen.
func migrateCommand() []string {
	if p, _ := checks.ReadPkg(); p != nil {
		for _, k := range []string{"migrate", "db:migrate", "migrate:latest", "migration:run", "db:push"} {
			if p.Scripts[k] != "" {
				return []string{checks.NpmTool(), "run", k}
			}
		}
	}
	switch {
	case checks.Exists("artisan"):
		return []string{"php", "artisan", "migrate"}
	case checks.Exists(filepath.Join("bin", "rails")):
		return []string{"ruby", "bin/rails", "db:migrate"}
	case checks.Exists("manage.py"):
		return []string{checks.Python(), "manage.py", "migrate"}
	case checks.Exists(filepath.Join("prisma", "schema.prisma")):
		return []string{"npx", "--no", "prisma", "migrate", "deploy"}
	case checks.Exists("alembic.ini"):
		return []string{"alembic", "upgrade", "head"}
	case checks.Exists("knexfile.js") || checks.Exists("knexfile.ts"):
		return []string{"npx", "--no", "knex", "migrate:latest"}
	case checks.Exists(".sequelizerc"):
		return []string{"npx", "--no", "sequelize-cli", "db:migrate"}
	}
	return nil
}
