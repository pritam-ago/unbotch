package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var (
	dotnetRuns = regexp.MustCompile(`Sdk="(?:Microsoft\.NET\.Sdk\.(?:Web|Worker|BlazorWebAssembly)|Aspire\.AppHost\.Sdk)|<OutputType>\s*(?:Win)?Exe\s*<`)
	// Tests, benchmarks and fuzzers aren't parts, and dotnet run alone can't start a phone app.
	dotnetTests   = regexp.MustCompile(`Microsoft\.NET\.Test\.Sdk|Sdk="MSTest\.Sdk|<(?:IsTestProject|UseMaui)>\s*true|Include="(?:TUnit|xunit\.v3|BenchmarkDotNet|SharpFuzz)"`)
	dotnetLibrary = regexp.MustCompile(`<OutputType>\s*Library\s*<`)
	dotnetSeveral = regexp.MustCompile(`<TargetFrameworks>([^<]*;[^<]*)</TargetFrameworks>`)
	netVersion    = regexp.MustCompile(`^net(\d+)\.0$`)
	aspireHost    = regexp.MustCompile(`Aspire\.AppHost\.Sdk|Include="Aspire\.Hosting\.AppHost"`)
	aspireAdd     = regexp.MustCompile(`\bAdd\w*(?:Project|App)\(\s*[^,()]+,\s*"(\.{1,2}/[^"]+)"`)
	testDir       = regexp.MustCompile(`(?i)(?:^|/)tests?(?:/|$)`)
	projectRef    = regexp.MustCompile(`<ProjectReference\s[^>]*?Include="([^"$]+)"[^>]*>`)
	runsMigrate   = regexp.MustCompile(`\.(?:Migrate|MigrateAsync|EnsureCreated|EnsureCreatedAsync)\(`)
)

var nugetServices = []struct{ pkg, svc string }{{"Npgsql", "postgres"}, {"MySqlConnector", "mysql"}, {"Pomelo.EntityFrameworkCore.MySql", "mysql"}, {"MySql.Data", "mysql"},
	{"Microsoft.EntityFrameworkCore.SqlServer", "sqlserver"}, {"Microsoft.Data.SqlClient", "sqlserver"}, {"MongoDB.Driver", "mongodb"}, {"StackExchange.Redis", "redis"},
	{"Microsoft.Extensions.Caching.StackExchangeRedis", "redis"}, {"RabbitMQ.Client", "rabbitmq"}, {"MassTransit.RabbitMQ", "rabbitmq"}, {"Confluent.Kafka", "kafka"},
	{"Elastic.Clients.Elasticsearch", "elasticsearch"}, {"NATS.Net", "nats"}, {"MeiliSearch", "meilisearch"}, {"Qdrant.Client", "qdrant"},
	{"CassandraCSharpDriver", "cassandra"}, {"Neo4j.Driver", "neo4j"}, {"MQTTnet", "mqtt"}, {"InfluxDB.Client", "influxdb"}, {"Temporalio", "temporal"}}

func scanDotnet(root, dir string) ([]*Part, bool) {
	var files []string
	for _, g := range []string{"*.csproj", "*.fsproj", "*.vbproj"} {
		fs, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), g))
		files = append(files, fs...)
	}
	if testDir.MatchString(filepath.ToSlash(dir)) {
		return nil, false
	}
	var parts []*Part
	lib := false
	for _, f := range files {
		file := filepath.Base(f)
		proj := readIn(root, dir, file)
		if !strings.Contains(proj, "<Project") || dotnetTests.MatchString(proj) {
			continue
		}
		if !dotnetRuns.MatchString(proj) || dotnetLibrary.MatchString(proj) {
			lib = true
			continue
		}
		p := &Part{Name: partName(dir, filepath.Base(root)), Folder: dir, Install: "dotnet restore", Run: "dotnet run"}
		if len(files) > 1 {
			p.Install, p.Run = "dotnet restore "+file, "dotnet run --project "+file
		}
		if v := newestFramework(proj); v != "" { // dotnet run asks which when there are several
			p.Run += " --framework " + v
		}
		at := filepath.ToSlash(filepath.Join(dir, file))
		p.guess("install", at)
		p.guess("run", at)
		if n := launchPort(readIn(root, dir, "Properties/launchSettings.json")); n > 0 {
			p.Port, p.role = n, "backend"
			p.guess("port", filepath.ToSlash(filepath.Join(dir, "Properties/launchSettings.json")))
		} else if strings.Contains(proj, `Sdk="Microsoft.NET.Sdk.Web"`) {
			p.Port, p.role = 5000, "backend"
			p.guess("port", "ASP.NET Core's default")
		}
		all := proj
		if !aspireHost.MatchString(proj) { // it starts its projects, and their services, itself
			all = withLibraries(root, dir, file, map[string]bool{})
		}
		sqlite := strings.Contains(all, "Sqlite")
		if ExistsIn(root, dir, "Migrations") && strings.Contains(proj, "EntityFrameworkCore") {
			if f, _, _ := GrepIn(root, dir, 4, []string{".cs"}, runsMigrate); f == "" {
				p.Setup = []string{"dotnet ef database update"}
				if len(files) > 1 {
					p.Setup[0] += " --project " + file
				}
				p.guess("setup", "Entity Framework's Migrations folder")
			}
		}
		named := map[string]bool{}
		for _, n := range connectionNeeds(root, dir) {
			named[n.Service] = true // FindNeeds puts it in the plan, with its port
		}
		for _, s := range nugetServices {
			from := proj
			if databases[s.svc] { // a shared library's cache or queue is often for other programs
				from = all
			}
			if !named[s.svc] && !(sqlite && databases[s.svc]) && regexp.MustCompile(`Include="`+regexp.QuoteMeta(s.pkg)+`(?:\.[\w.]+)?"`).MatchString(from) {
				p.needPkg(s.svc, "package "+s.pkg)
			}
		}
		envNeeds(root, dir, p)
		parts = append(parts, p)
	}
	return parts, lib && len(parts) == 0
}

// newestFramework is the newest .NET of a project made for several, or "".
func newestFramework(proj string) string {
	m := dotnetSeveral.FindStringSubmatch(proj)
	if m == nil {
		return ""
	}
	best, name := 0, ""
	for _, f := range strings.Split(m[1], ";") {
		if v := netVersion.FindStringSubmatch(strings.TrimSpace(f)); v != nil && checks.Atoi(v[1]) > best {
			best, name = checks.Atoi(v[1]), v[0]
		}
	}
	return name
}

// projectRefs are the project files that a project file in dir refers to, from the root.
func projectRefs(dir, proj string) []string {
	var out []string
	for _, m := range projectRef.FindAllStringSubmatch(proj, -1) {
		if !strings.Contains(m[0], `IsAspireProjectResource="false"`) {
			out = append(out, filepath.ToSlash(filepath.Join(dir, strings.ReplaceAll(m[1], `\`, "/"))))
		}
	}
	return out
}

// withLibraries is a project file and the libraries it's built with, since the database's package
// is often in one of those. Other programs it refers to have needs of their own.
func withLibraries(root, dir, file string, seen map[string]bool) string {
	at := filepath.ToSlash(filepath.Join(dir, file))
	proj := readIn(root, dir, file)
	if seen[at] || len(seen) > 0 && dotnetRuns.MatchString(proj) {
		return ""
	}
	seen[at] = true
	for _, ref := range projectRefs(dir, proj) {
		if !strings.HasPrefix(ref, "../") { // never outside the project
			proj += "\n" + withLibraries(root, filepath.Dir(ref), filepath.Base(ref), seen)
		}
	}
	return proj
}

// dotnetStartsAll leaves out the projects that another one runs: an Aspire host starts those it
// refers to, and a web project serves its Blazor pages.
func dotnetStartsAll(root string, pl *Plan) {
	started := map[string][]string{} // the starter's folder: what it starts
	by := map[string]string{}
	text := func(dir string) (s string) {
		fs, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), "*.*proj"))
		for _, f := range fs {
			s += readIn(root, dir, filepath.Base(f))
		}
		return s
	}
	runs := map[string]bool{}
	for _, p := range pl.Parts {
		runs[p.Folder] = strings.HasPrefix(p.Run, "dotnet run")
	}
	for _, p := range pl.Parts {
		if !runs[p.Folder] {
			continue
		}
		proj := text(p.Folder)
		aspire := aspireHost.MatchString(proj)
		var dirs []string
		for _, ref := range projectRefs(p.Folder, proj) {
			dirs = append(dirs, filepath.ToSlash(filepath.Dir(ref)))
		}
		if aspire {
			dirs = append(dirs, aspirePaths(root, p.Folder)...)
		}
		for _, dir := range dirs {
			if _, part := runs[dir]; !part || dir == p.Folder || by[dir] != "" || !aspire && !strings.Contains(text(dir), "Sdk.BlazorWebAssembly") {
				continue
			}
			by[dir] = p.Folder
			started[p.Folder] = append(started[p.Folder], dir)
		}
	}
	var keep []*Part
	for _, p := range pl.Parts {
		if by[p.Folder] != "" {
			continue
		}
		if s := started[p.Folder]; len(s) > 0 && runs[p.Folder] {
			verb, more := "serves", ""
			if aspireHost.MatchString(text(p.Folder)) {
				verb = "starts"
			}
			if len(s) > 3 {
				s, more = s[:3], fmt.Sprintf(" and %d more", len(s)-3)
			}
			p.guess("run", p.Why["run"]+"; it "+verb+" "+strings.Join(s, ", ")+more+" too")
		}
		keep = append(keep, p)
	}
	pl.Parts = keep
}

// aspirePaths are the folders that an Aspire host's code starts something in:
// builder.AddDotnetProject("api", "../Api").
func aspirePaths(root, dir string) []string {
	var out []string
	fs, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), "*.cs"))
	for _, f := range fs {
		for _, m := range aspireAdd.FindAllStringSubmatch(readIn(root, dir, filepath.Base(f)), -1) {
			at := filepath.Join(dir, m[1])
			if strings.HasSuffix(at, "proj") {
				at = filepath.Dir(at)
			}
			out = append(out, filepath.ToSlash(at))
		}
	}
	return out
}

// launchPort is the port of the profile dotnet run picks, the first that runs the project: its
// http address when it has one.
func launchPort(settings string) int {
	at := strings.Index(settings, `"profiles"`)
	if at < 0 {
		return 0
	}
	var profiles map[string]struct{ CommandName, ApplicationURL string }
	if json.NewDecoder(strings.NewReader(settings[at+strings.Index(settings[at:], ":")+1:])).Decode(&profiles) != nil {
		return 0
	}
	first, port := len(settings), 0
	for name, pr := range profiles { // a map has no order: the one written first counts
		if i := strings.Index(settings[at:], fmt.Sprintf("%q", name)); pr.CommandName == "Project" && i >= 0 && i < first {
			first, port = i, 0
			for _, scheme := range []string{"http://", "https://"} {
				if m := checks.Find(scheme+`[^:;/]+:(\d{2,5})`, pr.ApplicationURL); m != nil && port == 0 {
					port = checks.Atoi(m[1])
				}
			}
		}
	}
	return port
}

// Settings files with connection strings, the one that wins in development first.
var appSettings = []string{"appsettings.Development.json", "appsettings.json"}

// ConnectionString is one of an ASP.NET project's connection strings, by the file and name that
// a need's From gives.
func ConnectionString(file, name string) string {
	b, err := os.ReadFile(file)
	var c struct{ ConnectionStrings map[string]string }
	if err != nil || json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &c) != nil {
		return ""
	}
	return c.ConnectionStrings[name]
}

// ConnectionPart is one setting of a connection string, by any of its names: Username, User Id.
func ConnectionPart(s string, names ...string) string {
	for _, kv := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(kv, "=")
		for _, n := range names {
			if strings.EqualFold(strings.TrimSpace(k), n) {
				return strings.Trim(strings.TrimSpace(v), `'"`)
			}
		}
	}
	return ""
}

// connectionNeeds are the databases on this machine that the connection strings of the .NET
// project in dir name. Only the kind, the port and the setting's name are kept, never the login.
func connectionNeeds(root, dir string) []Need {
	proj := ""
	fs, _ := filepath.Glob(filepath.Join(escapeGlob(filepath.Join(root, dir)), "*.*proj"))
	for _, f := range fs {
		proj += withLibraries(root, dir, filepath.Base(f), map[string]bool{})
	}
	svc := ""
	switch { // the package says which database the strings are for
	case strings.Contains(proj, "Npgsql"):
		svc = "postgres"
	case strings.Contains(proj, "MySql"):
		svc = "mysql"
	case strings.Contains(proj, "SqlServer"), strings.Contains(proj, "SqlClient"):
		svc = "sqlserver"
	default:
		return nil
	}
	for _, file := range appSettings {
		var c struct{ ConnectionStrings map[string]string }
		if json.Unmarshal([]byte(strings.TrimPrefix(readIn(root, dir, file), "\ufeff")), &c) != nil {
			continue
		}
		for _, k := range checks.SortedKeys(c.ConnectionStrings) {
			host, port, _ := strings.Cut(strings.TrimPrefix(ConnectionPart(c.ConnectionStrings[k], "Host", "Server", "Data Source"), "tcp:"), ",")
			if host != "." && !localHost(host) {
				continue
			}
			if p := ConnectionPart(c.ConnectionStrings[k], "Port"); p != "" {
				port = p
			}
			n := Need{Service: svc, Port: checks.Atoi(port), From: filepath.ToSlash(filepath.Join(dir, file)) + " ConnectionStrings:" + k}
			if n.Port == 0 {
				n.Port = checks.Atoi(ServicePort[svc])
			}
			return []Need{n}
		}
	}
	return nil
}
