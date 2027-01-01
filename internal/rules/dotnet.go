package rules

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pritam-ago/unbotch/internal/checks"
)

var (
	csError     = checks.Rx(`(?m)^\s*((?:[A-Za-z]:)?[^\s(:][^(:\n]*\.(?:cs|fs|cshtml|razor))\((\d+),\d+(?:,\d+,\d+)?\): error ((?:CS|FS|RZ)\d+): (.+?)(?: \[[^\]\n]*\])?\s*$`)
	dotnetCrash = checks.Rx(`(?m)^Unhandled exception\. ([\w.]+?)(?: \(0x[0-9A-Fa-f]+\))?: (.*)$`)
	dotnetFrame = checks.Rx(`(?m)^\s+at .+ in (.+?):line (\d+)\s*$`)
)

func dotnetRules(t *Target, r *Result) *checks.Diagnosis {
	if m := checks.Find(`Requested SDK version: (\S+)\s+global\.json file: ([^\r\n]+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "global.json asks for the .NET SDK " + m[1] + ", which isn't installed"}
		if have := checks.Pat(`(?m)^(\d+\.\d+\.\d+\S*) \[`).FindAllStringSubmatch(r.Out, -1); len(have) > 0 {
			var vs []string
			for _, h := range have {
				vs = append(vs, h[1])
			}
			d.Check("the SDKs it found: %s", strings.Join(vs, ", "))
		}
		d.Advise("install that SDK from https://dotnet.microsoft.com/download (several versions live side by side)")
		d.Advise(`or let a newer one do: "rollForward": "latestMajor" beside the version in %s, which changes it for everyone on the project`, rubyRel(m[2]))
		return d
	}
	if m := checks.Find(`error NETSDK1045: The current \.NET SDK does not support targeting (\.NET(?: \w+)? [\d.]+?)\.? `, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "the project targets " + m[1] + ", and the .NET SDK here is older than that"}
		d.Advise("install the SDK for %s from https://dotnet.microsoft.com/download. Older ones can stay", m[1])
		return d
	}
	if m := checks.Find(`You must install or update \.NET to run this application\.[\s\S]*?Framework: '([\w.]+)', version '(\d+)\.[^']*'`, r.Out); m != nil {
		what := "the .NET " + m[2] + " runtime"
		if m[1] == "Microsoft.AspNetCore.App" {
			what = "the ASP.NET Core " + m[2] + " runtime"
		}
		d := &checks.Diagnosis{Cause: "the program was built for " + what + ", which isn't installed"}
		if h := checks.Pat(`(?m)^\s+(\d+\.\d+\.\d+\S*) at \[`).FindAllStringSubmatch(r.Out, -1); len(h) > 0 {
			d.Check("the newest one it found is %s", h[len(h)-1][1])
		}
		d.Advise("install %s from https://dotnet.microsoft.com/download/dotnet/%s.0", what, m[2])
		d.Advise("or try it on the newer one: set DOTNET_ROLL_FORWARD=Major for this run")
		return d
	}
	if strings.Contains(r.Out, "Couldn't find a project to run.") {
		d := &checks.Diagnosis{Cause: "there's no .NET project in this folder"}
		if ps := dotnetProjects("."); len(ps) > 0 {
			d.Check("projects below it: %s", strings.Join(ps, ", "))
			d.Advise("name the one to run: dotnet run --project %s", ps[0])
		} else {
			d.Advise("go to the folder with the .csproj file, or name it: dotnet run --project path/to/it")
		}
		return d
	}
	if strings.Contains(r.Out, "Specify which project file to use because") || strings.Contains(r.Out, "error MSB1011:") {
		d := &checks.Diagnosis{Cause: "this folder has more than one project file, and dotnet can't choose"}
		if fs, _ := filepath.Glob("*.csproj"); len(fs) > 0 {
			d.Check("they are: %s", strings.Join(fs, ", "))
			d.Advise("name one: dotnet run --project %s", fs[0])
		} else {
			d.Advise("name one: dotnet run --project <file>")
		}
		return d
	}
	if m := checks.Find(`error NU1101: Unable to find package (\S+?)\. No packages exist with this id in source\(s\): ([^\r\n\[]+)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: "NuGet has no package called " + m[1]}
		d.Check("dotnet looked in: %s", strings.TrimSpace(m[2]))
		d.Advise("check the name on nuget.org. If it's a private package, its source has to be in nuget.config")
		return d
	}
	if m := checks.Find(`error NU1102: Unable to find package (\S+) with version \(([^)]+)\)`, r.Out); m != nil {
		d := &checks.Diagnosis{Cause: m[1] + " has no version that fits " + m[2]}
		if n := checks.Find(`Nearest version: (\S+)`, r.Out); n != nil {
			d.Check("the nearest is %s", n[1])
		}
		d.Advise("change its Version in the .csproj file to one that exists")
		return d
	}
	if m := checks.Find(`but (dotnet-[\w-]+) does not exist`, r.Out); m != nil && strings.Contains(r.Out, "the specified command or file was not found") {
		cmd := strings.Replace(m[1], "-", " ", 1)
		d := &checks.Diagnosis{Cause: cmd + " is a tool of its own, and it isn't installed"}
		b, _ := os.ReadFile(filepath.Join(".config", "dotnet-tools.json"))
		switch {
		case strings.Contains(string(b), `"`+m[1]+`"`):
			d.Check("the project lists it in .config/dotnet-tools.json")
			d.Advise("install the project's tools: dotnet tool restore")
		case m[1] == "dotnet-ef":
			d.Advise("install it: dotnet tool install --global dotnet-ef")
		default:
			d.Advise("check that %s is spelled right. If it is, look it up on nuget.org, then: dotnet tool install --global %s", cmd, m[1])
		}
		return d
	}
	if strings.Contains(r.Out, "Unable to configure HTTPS endpoint. No server certificate was specified") {
		d := &checks.Diagnosis{Cause: "the app serves HTTPS too, and this machine has no developer certificate for it"}
		d.Advise("make one: dotnet dev-certs https")
		if runtime.GOOS != "linux" {
			d.Advise("so that browsers accept it: dotnet dev-certs https --trust")
		}
		d.Advise("or run it on HTTP only: dotnet run --launch-profile http")
		return d
	}
	if m := csError.FindStringSubmatch(r.Out); m != nil {
		return csharpError(m)
	}
	return dotnetException(r)
}

// csharpError is the first compile error, in words where a beginner needs them.
func csharpError(m []string) *checks.Diagnosis {
	msg := m[4]
	d := &checks.Diagnosis{Cause: "it doesn't compile: " + msg, File: m[1], Line: checks.Atoi(m[2])}
	name := ""
	if n := checks.Find(`'([^']+)'`, msg); n != nil {
		name = n[1]
	}
	switch m[3] {
	case "CS0103":
		d.Cause = "nothing here is called " + name
		d.Advise("check its spelling, and that it's declared before this line in the same block. A class from elsewhere needs a using line")
	case "CS0246", "CS0234":
		d.Cause = "the compiler doesn't know " + name
		d.Advise("if it's this project's own, add the using line for its namespace")
		d.Advise("if it comes from a package, find the package on nuget.org, then: dotnet add package <its name>")
	case "CS1002":
		d.Cause = "a semicolon is missing"
	case "CS1003", "CS1513", "CS1514", "CS1525", "CS1026", "CS1022":
		d.Cause = "a syntax error: " + strings.TrimPrefix(msg, "Syntax error, ")
		d.Advise("look at this line and the one above it: often a missing semicolon or bracket")
	}
	return d
}

func dotnetException(r *Result) *checks.Diagnosis {
	m := dotnetCrash.FindStringSubmatch(r.Out)
	if m == nil {
		return nil
	}
	kind := m[1][strings.LastIndex(m[1], ".")+1:]
	if kind == "FileNotFoundException" || kind == "DirectoryNotFoundException" || kind == "UnauthorizedAccessException" || strings.Contains(m[2], "address already in use") {
		return nil // the shared rules do these better
	}
	d := &checks.Diagnosis{Cause: kind + ": " + strings.TrimSpace(m[2])}
	for _, f := range dotnetFrame.FindAllStringSubmatch(r.Out, -1) {
		if checks.UserFile(f[1]) {
			d.File, d.Line = f[1], checks.Atoi(f[2])
			break
		}
	}
	switch {
	case kind == "NullReferenceException":
		d.Cause = "something is null where a real value was expected"
		d.Advise("look at each value before a dot on that line. The compiler's CS8602 warnings point at the places")
	case strings.Contains(m[2], "The ConnectionString property has not been initialized"), strings.Contains(m[2], "Parameter 'connectionString'"):
		d.Cause = "the database's connection string is empty"
		d.Advise("the setting it reads isn't there. Look in appsettings.Development.json, the user secrets (dotnet user-secrets list) and the variable it reads, like ConnectionStrings__Default")
	case kind == "SqlException" && strings.Contains(m[2], "error occurred while establishing a connection to SQL Server"):
		d.Cause = "SQL Server didn't answer at the address in the connection string"
		d.Advise("check that it's running, and the Server= part of the connection string (its usual port is 1433)")
		if runtime.GOOS != "windows" {
			d.Advise("(localdb) in it works on Windows only")
		}
	}
	return d
}

// dotnetProjects are the project folders below dir that run, not libraries or tests.
func dotnetProjects(dir string) []string {
	var out []string
	for _, glob := range []string{"*/*.csproj", "*/*/*.csproj"} {
		fs, _ := filepath.Glob(filepath.Join(dir, glob))
		for _, f := range fs {
			b, _ := os.ReadFile(f)
			if s := string(b); checks.Pat(`Sdk="Microsoft\.NET\.Sdk\.(?:Web|Worker|BlazorWebAssembly)|<OutputType>\s*(?:Win)?Exe`).MatchString(s) {
				out = append(out, filepath.ToSlash(filepath.Dir(f)))
			}
		}
	}
	return out
}
