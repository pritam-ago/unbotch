package plan

import (
	"strings"
	"testing"

	"github.com/pritam-ago/unbotch/internal/testkit"
)

const phoenixMix = `defmodule Shop.MixProject do
  use Mix.Project
  def project do
    [app: :shop, version: "0.1.0", elixir: "~> 1.15", aliases: aliases(), deps: deps()]
  end
  def application do
    [mod: {Shop.Application, []}]
  end
  defp deps do
    [
      {:phoenix, "~> 1.8"},
      {:ecto_sql, "~> 3.10"},
      {:postgrex, ">= 0.0.0"},
      # {:redix, "~> 1.0"}
    ]
  end
  defp aliases do
    [setup: ["deps.get", "ecto.setup"], "ecto.setup": ["ecto.create", "ecto.migrate"]]
  end
end
`

// Small projects in the shape each language's own starter gives: mix phx.new, dart create,
// flutter create, sbt new playframework, vapor new, stack new, cabal init, zig init, lein new,
// Mojolicious's generators, love2d's wiki and shiny's template.
var moreLangPlans = []struct {
	name      string
	files     map[string]string
	want, not []string
}{
	{"phoenix", map[string]string{"mix.exs": phoenixMix, "test/a_test.exs": "", "config/dev.exs": "config :shop, ShopWeb.Endpoint,\n  http: [ip: {127, 0, 0, 1}, port: 4001],\n",
		"deps/phoenix/mix.exs": phoenixMix, "deps/phoenix/package.json": `{"scripts":{"dev":"x"}}`},
		[]string{"install mix deps.get", "setup mix ecto.setup", "run mix phx.server", "test mix test", "port 4001 from config/dev.exs:2", "needs postgres"}, []string{"redis", "support", "deps/"}},
	{"phoenix, port from a setting", map[string]string{"mix.exs": phoenixMix, "config/runtime.exs": "http: [port: String.to_integer(System.get_env(\"PORT\", \"4000\"))]"}, []string{"port 4000"}, nil},
	{"phoenix umbrella", map[string]string{"mix.exs": "def project do\n [apps_path: \"apps\", deps: []]\nend\n", "apps/web/mix.exs": "[app: :web, build_path: \"../../_build\", deps_path: \"../../deps\"]\n{:phoenix, \"~> 1.7\"}\nmod: {Web, []}\n", "apps/db/mix.exs": "build_path: \"../../_build\"\n{:myxql, \"~> 1\"}\n{:ecto_sql, \"3\"}\n"},
		[]string{"run mix phx.server", "needs mysql", "setup mix ecto.create", "setup mix ecto.migrate"}, []string{"folder apps"}},
	{"an elixir app", map[string]string{"mix.exs": "[app: :bot]\nmod: {Bot.Application, []}\n{:redix, \"~> 1.1\"}\n"}, []string{"run mix run --no-halt", "needs redis"}, nil},
	{"a hex package", map[string]string{"mix.exs": "[app: :jason, package: package()]\n"}, []string{"only libraries"}, []string{"support"}},

	{"flutter app", map[string]string{"pubspec.yaml": "name: shop\ndependencies:\n  flutter:\n    sdk: flutter\n", "lib/main.dart": "void main() {}", "android/build.gradle": "apply plugin: 'x'", "test/w_test.dart": ""},
		[]string{"install flutter pub get", "run flutter run", "test flutter test"}, []string{"port", "support", "gradle"}},
	{"dart server", map[string]string{"pubspec.yaml": "name: api\ndependencies:\n  shelf: ^1.4.0\n  postgres: ^3.0.0\n", "bin/server.dart": "final port = int.parse(Platform.environment['PORT'] ?? '8081');\n"},
		[]string{"install dart pub get", "run dart run bin/server.dart", "port 8081 from bin/server.dart:1", "needs postgres"}, nil},
	{"dart_frog", map[string]string{"pubspec.yaml": "name: api\ndependencies:\n  dart_frog: ^1.0.0\n", "routes/index.dart": ""}, []string{"run dart_frog dev", "port 8080"}, nil},
	{"dart tool", map[string]string{"pubspec.yaml": "name: greet\n", "bin/greet.dart": "void main() {}\n"}, []string{"run dart run bin/greet.dart"}, []string{"port"}},
	{"dart package", map[string]string{"pubspec.yaml": "name: http\n", "lib/http.dart": ""}, []string{"only libraries"}, []string{"support"}},

	{"play", map[string]string{"build.sbt": "lazy val root = (project in file(\".\")).enablePlugins(PlayScala)\nlibraryDependencies += \"mysql\" % \"mysql-connector-java\" % \"8\"\n", "conf/routes": "", "test/A.scala": ""},
		[]string{"run sbt run", "port 9000", "test sbt test", "needs mysql"}, nil},
	{"http4s", map[string]string{"build.sbt": "libraryDependencies += \"org.tpolecat\" %% \"skunk-core\" % \"1\"\n", "src/main/scala/a/Main.scala": "object Main extends IOApp.Simple {\n  .withPort(port\"8085\")\n}\n", "src/test/scala/A.scala": ""},
		[]string{"run sbt run", "port 8085 from src/main/scala/a/Main.scala:2", "needs postgres"}, nil},
	{"sbt with a server module", map[string]string{"build.sbt": "lazy val core = project.in(file(\"core\"))\nlazy val api = (project in file(\"server\"))\n", "server/src/main/scala/Main.scala": "@main def run() = ()\n"}, []string{"run sbt api/run"}, nil},
	{"scala library", map[string]string{"build.sbt": "name := \"cats\"\n", "src/main/scala/A.scala": "trait A\n"}, []string{"only libraries"}, []string{"support"}},

	{"vapor", map[string]string{"Package.swift": "dependencies: [.package(url: \"https://github.com/vapor/vapor.git\", from: \"4.0.0\"),\n .package(url: \"https://github.com/vapor/fluent-postgres-driver.git\", from: \"2.0.0\")],\ntargets: [\n .executableTarget(\n   name: \"App\",\n", "Tests/A/a.swift": "", "Sources/App/configure.swift": "app.http.server.configuration.port = 8090\n"},
		[]string{"build swift build", "setup swift run App migrate --yes", "run swift run App", "test swift test", "port 8090", "needs postgres"}, nil},
	{"swift tool", map[string]string{"Package.swift": "targets: [ .executableTarget(name: \"greet\") ]"}, []string{"run swift run greet"}, []string{"port"}},
	{"swift library", map[string]string{"Package.swift": "products: [.library(name: \"A\", targets: [\"A\"])]"}, []string{"only libraries"}, []string{"support"}},

	{"leiningen ring", map[string]string{"project.clj": "(defproject a \"1\" :plugins [[lein-ring \"0.12\"]] :ring {:handler a.core/app} :dependencies [[com.taoensso/carmine \"3\"]])", "test/a.clj": ""},
		[]string{"install lein deps", "run lein ring server-headless", "port 3000", "test lein test", "needs redis"}, nil},
	{"leiningen main", map[string]string{"project.clj": "(defproject a \"1\" :main ^:skip-aot a.core)", "src/a/core.clj": "(run-jetty app {:port 3005 :join? false})"}, []string{"run lein run", "port 3005"}, nil},
	{"clojure library", map[string]string{"project.clj": "(defproject a \"1\")"}, []string{"only libraries"}, []string{"support"}},
	{"deps.edn", map[string]string{"deps.edn": "{:deps {org.postgresql/postgresql {:mvn/version \"42\"}}\n :aliases {:test {:exec-fn t/run}\n :run {:main-opts [\"-m\" \"a.core\"]}}}"}, []string{"install clojure -P", "run clojure -M:run", "test clojure -X:test", "needs postgres"}, nil},

	{"stack", map[string]string{"stack.yaml": "", "package.yaml": "name: api\nexecutables:\n  api-exe:\n    main: Main.hs\ndependencies:\n- hedis\n", "test/Spec.hs": "", "app/Main.hs": "main = scotty 3001 $ do\n"},
		[]string{"build stack build", "run stack run api-exe", "test stack test", "port 3001", "needs redis"}, nil},
	{"cabal", map[string]string{"hello.cabal": "name: hello\nexecutable hello\n  main-is: Main.hs\n  build-depends: base, postgresql-simple\n"}, []string{"build cabal build", "run cabal run hello", "needs postgres"}, []string{"backend"}},
	{"haskell library", map[string]string{"lens.cabal": "name: lens\nlibrary\n"}, []string{"only libraries"}, []string{"support"}},

	{"zig", map[string]string{"build.zig": "const exe = b.addExecutable(.{});\nconst run_step = b.step(\"run\", \"Run the app\");\nb.step(\"test\", \"x\");\n", "src/main.zig": "const a = try std.net.Address.parseIp(\"127.0.0.1\", 8082);\n"},
		[]string{"build zig build", "run zig build run", "test zig build test", "port 8082"}, nil},
	{"zig library", map[string]string{"build.zig": "b.addModule(\"x\", .{});\nb.step(\"test\", \"\");"}, []string{"only libraries"}, []string{"support"}},

	{"mojolicious lite", map[string]string{"app.pl": "#!/usr/bin/env perl\nuse Mojolicious::Lite -signatures;\n", "cpanfile": "requires 'Mojolicious';\nrequires 'Mojo::Pg';\n", "t/a.t": ""},
		[]string{"install cpanm --installdeps .", "run morbo app.pl", "port 3000", "test prove -lr t", "needs postgres"}, nil},
	{"dancer", map[string]string{"Makefile.PL": "", "bin/app.psgi": ""}, []string{"run plackup bin/app.psgi", "port 5000"}, nil},
	{"cpan module", map[string]string{"Makefile.PL": "", "lib/A.pm": ""}, []string{"only libraries"}, []string{"support"}},

	{"love", map[string]string{"main.lua": "function love.draw()\nend\n"}, []string{"run love ."}, []string{"port"}},
	{"lapis", map[string]string{"nginx.conf": "listen ${{PORT}};", "app.lua": "", "config.lua": "local config = require(\"lapis.config\")\nconfig(\"development\", {\n  port = 8088,\n  postgres = { host = \"127.0.0.1\" }\n})\n"}, []string{"run lapis server", "port 8088", "needs postgres"}, nil},

	{"shiny", map[string]string{"app.R": "library(shiny)\nshinyApp(ui, server)\n", "renv.lock": "{}"}, []string{`install Rscript -e "renv::restore(prompt=FALSE)"`, `run Rscript -e "shiny::runApp(port=3838)"`, "port 3838"}, nil},
	{"plumber", map[string]string{"plumber.R": "#* @get /echo\nfunction() 1\n"}, []string{`run Rscript -e "plumber::pr_run(plumber::pr('plumber.R'), port=8000)"`, "port 8000"}, nil},
	{"r package", map[string]string{"DESCRIPTION": "Package: dplyr\nVersion: 1\n", "R/a.R": ""}, []string{"only libraries"}, nil},

	// What 50 public projects showed on 2026-12-30.
	{"a phoenix library has a mod too", map[string]string{"mix.exs": "[app: :kaffy, package: package()]\nmod: {Kaffy.Application, []}\n{:phoenix, \"~> 1.6\"}\n"}, []string{"only libraries"}, nil},
	{"an app that hex.pm has too", map[string]string{"mix.exs": "[app: :livebook, package: package(), escript: escript(), releases: releases()]\nmod: {Livebook.Application, []}\n{:phoenix, \"~> 1.6\"}\n{:postgrex, \"1\"}\n"}, []string{"run mix phx.server", "depends on postgrex"}, []string{"postgrex,"}},
	{"phoenix, a port behind the project's own helper", map[string]string{"mix.exs": "{:phoenix, \"1\"}\nmod: {A, []}\n{:ecto_ch, \"~> 0.3\"}", "config/runtime.exs": "http_port = get_int_from_path_or_env(config_dir, \"HTTP_PORT\", \"8000\")\n"}, []string{"port 8000 from config/runtime.exs:1", "needs clickhouse"}, nil},
	{"a port in a test isn't the app's", map[string]string{"Package.swift": "\"https://github.com/vapor/vapor.git\" .executableTarget(name: \"Run\")", "Tests/AppTests/a.swift": "port: 7234\n"}, []string{"port 8080"}, []string{"7234"}},
	{"a tool that shares its library", map[string]string{"Package.swift": "products: [.executable(name: \"mint\", targets: [\"Mint\"]), .library(name: \"MintKit\")]\n.executableTarget(name: \"Mint\")"}, []string{"run swift run mint"}, nil},
	{"dart_frog's own packages don't have routes", map[string]string{"pubspec.yaml": "name: dart_frog_auth\ndependencies:\n  dart_frog: ^1.0.0\n"}, []string{"only libraries"}, nil},
	{"an R package's sample apps", map[string]string{"DESCRIPTION": "Package: shinyWidgets\n", "inst/examples1/app.R": "shiny::shinyApp()"}, []string{"only libraries"}, []string{"runApp"}},
	{"a clojure main with no alias", map[string]string{"deps.edn": "{:deps {}}", "src/user_manager/main.clj": "(ns user-manager.main)\n(defn -main [& _])\n"}, []string{"run clojure -M -m user-manager.main"}, nil},
	{"a port in application.conf", map[string]string{"build.sbt": "name := \"a\"\n", "src/main/scala/S.scala": "object S extends IOApp {\n", "src/main/resources/reference.conf": "server {\n  port=8081\n}\ndb { port = 5432 }\n"}, []string{"port 8081"}, nil},
	{"mojolicious with no list of modules", map[string]string{"script/mirror": "#!/usr/bin/perl\nuse Mojolicious::Commands;\n", "lib/Mirror.pm": "", "script/mirror-daemon": "#!/bin/bash\n"}, []string{"run morbo script/mirror"}, nil},
	{"apps in a Perl module's tests", map[string]string{"Makefile.PL": "", "lib/A.pm": "", "t/a.t": "", "t/external/script/my_app": "use Mojolicious::Commands;\n", "t/external/lib/B.pm": "", "t/lib/x.pl": "use Mojolicious::Lite;\n"}, []string{"only libraries"}, []string{"morbo"}},
	{"a love library inside a game", map[string]string{"main.lua": "love.load()", "libraries/sti/main.lua": "love.draw()"}, []string{"run love ."}, []string{"libraries"}},
	{"a sphinx conf.py isn't a program", map[string]string{"go.mod": "module a\n", "main.go": "package main\nfunc main() {}\n", "docs/conf.py": "extensions = []\n", "docs/requirements.txt": "sphinx\n"}, []string{"run go run ."}, []string{"conf.py"}},
	{"a step for people coming from another program", map[string]string{"build.zig": "b.addExecutable(.{}); b.step(\"run\", \"\");", "README.md": "```\nnullclaw migrate openclaw --dry-run\n```\n"}, []string{"zig build run"}, []string{"openclaw"}},
	{"test projects are samples", map[string]string{"build.zig": "b.addExecutable(.{}); b.step(\"run\", \"\");", "test_projects/a/project.clj": "(defproject a \"1\" :main a)"}, []string{"zig build run"}, []string{"lein run"}},
	{"ktor", map[string]string{"build.gradle.kts": "plugins {\n  kotlin(\"jvm\")\n  alias(libs.plugins.ktor)\n}\napplication {\n  mainClass = \"io.ktor.server.netty.EngineMain\"\n}\n", "src/main/resources/application.yaml": "ktor:\n  deployment:\n    port: 8083\n"}, []string{"run gradle run", "port 8083"}, nil},
	{"ktor in code", map[string]string{"build.gradle.kts": "plugins {\n  id(\"io.ktor.plugin\")\n}\napplication {\n  mainClass.set(\"MainKt\")\n}\n", "src/main/kotlin/Main.kt": "fun main() {\n  embeddedServer(Netty, port = 8084, host = \"0.0.0.0\") {}\n}\n"}, []string{"port 8084 from src/main/kotlin/Main.kt:2"}, nil},
}

func TestMoreLanguagePlans(t *testing.T) {
	for _, c := range moreLangPlans {
		t.Run(c.name, func(t *testing.T) {
			raw := ScanProject(testkit.Setup(t, c.files)).Explain()
			var got strings.Builder
			for _, l := range strings.Split(raw, "\n") {
				got.WriteString(strings.Join(strings.Fields(l), " ") + "\n")
			}
			for _, w := range c.want {
				if !strings.Contains(got.String(), w) {
					t.Errorf("missing %q:\n%s", w, raw)
				}
			}
			for _, n := range c.not {
				if strings.Contains(got.String(), n) {
					t.Errorf("shouldn't have %q:\n%s", n, raw)
				}
			}
		})
	}
}
