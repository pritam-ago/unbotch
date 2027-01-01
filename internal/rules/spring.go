package rules

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

// springRules: Spring Boot's own start-up failures.
func springRules(t *Target, r *Result) *checks.Diagnosis {
	if !strings.Contains(r.Out, "Failed to configure a DataSource: 'url' attribute is not specified") {
		return nil
	}
	d := &checks.Diagnosis{Cause: "Spring Boot found a database driver but no database to connect to: spring.datasource.url isn't set"}
	driver := springDriver()
	if driver != "" {
		d.Check("the build includes the %s driver, so Spring Boot tries to set up a database", driver)
	}
	res := filepath.Join("src", "main", "resources")
	var profiles, files []string
	for _, f := range append(globs(res, "application-*.properties"), globs(res, "application-*.y*ml")...) {
		if hasDatasourceURL(f) {
			base := strings.TrimPrefix(filepath.Base(f), "application-")
			profiles = append(profiles, strings.TrimSuffix(base, filepath.Ext(base)))
			files = append(files, filepath.ToSlash(f))
		}
	}
	switch {
	case len(profiles) == 1:
		p := profiles[0]
		d.Check("%s sets spring.datasource.url, but only for the %q profile, which isn't active", files[0], p)
		d.Fixes = []checks.Fix{{Desc: "run with SPRING_PROFILES_ACTIVE=" + p, Safe: true,
			Keep:  "set spring.profiles.active=" + p + " in application.properties, or the variable in your run configuration",
			Apply: func() error { t.setEnv("SPRING_PROFILES_ACTIVE", p); return nil }}}
	case len(profiles) > 1:
		d.Check("these profiles set spring.datasource.url: %s. None is active", strings.Join(profiles, ", "))
		d.Advise("pick one: SPRING_PROFILES_ACTIVE=%s", profiles[0])
	default:
		url := map[string]string{"PostgreSQL": "jdbc:postgresql://localhost:5432/app", "MySQL": "jdbc:mysql://localhost:3306/app",
			"MariaDB": "jdbc:mariadb://localhost:3306/app", "SQL Server": "jdbc:sqlserver://localhost:1433;databaseName=app"}[driver]
		if url == "" {
			url = "jdbc:<database>://localhost:<port>/<name>"
		}
		d.Advise("set it in src/main/resources/application.properties: spring.datasource.url=%s, with spring.datasource.username and spring.datasource.password (or SPRING_DATASOURCE_URL and the rest as variables)", url)
		d.Advise("for a quick start with no database server, add the H2 dependency: Spring Boot then makes an in-memory database")
	}
	return d
}

// springDriver names the JDBC driver in pom.xml or build.gradle(.kts), for people.
func springDriver() string {
	var b strings.Builder
	for _, f := range []string{"pom.xml", "build.gradle", "build.gradle.kts"} {
		for _, l := range checks.ReadLines(f) {
			b.WriteString(l + "\n")
		}
	}
	text := b.String()
	for _, d := range []struct{ re, name string }{
		{`org\.postgresql|postgresql:postgresql`, "PostgreSQL"}, {`mysql-connector`, "MySQL"}, {`mariadb-java-client`, "MariaDB"},
		{`mssql-jdbc`, "SQL Server"}, {`ojdbc`, "Oracle"},
	} {
		if regexp.MustCompile(d.re).MatchString(text) {
			return d.name
		}
	}
	return ""
}

func globs(dir, pat string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, pat))
	return m
}

var datasourceURL = checks.Rx(`(?m)^\s*(?:spring\.datasource\.url\s*[=:]|url\s*:\s*\S*jdbc:)`)

func hasDatasourceURL(f string) bool {
	return datasourceURL.MatchString(strings.Join(checks.ReadLines(f), "\n"))
}
