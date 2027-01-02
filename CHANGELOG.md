# Changelog

What changed in each release of unbotch. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org/). Full notes for each release are in
[docs/releases](docs/releases) and on the [releases page](https://github.com/pritam-ago/unbotch/releases).

## [Unreleased]

### Faster

- Explaining an error in a big project: a refused connection in one with 3,000 source files took 6 s
  and takes 0.2 s. Files that can't hold what a rule looks for are passed over whole.
- Reading a long log: about 6 times faster at 1 MB, and more known errors no longer slow it down.
- After a program that ran fine, unbotch is done about 0.06 s sooner on Linux: it reads npm's version from its
  files, and no longer starts npm to ask.
- unbotch itself starts in about half the time.

### Fixed

- A crash that no rule knows is told as unknown in Python, Go, Java, Rust, Ruby, PHP and .NET too,
  as it was in Node. `unbotch explain` no longer repeats it as what it means, and `--json` no longer
  says `known`.

## [0.11.1] - 2027-01-01

`install.sh` can be checked before it runs, and three answers are better.

### Added

- Each release has `install.sh` as a download, and `SHA256SUMS` covers it. The README shows how to
  check the script before running it.

### Fixed

- `--json` lists a port once when the server holds it for both IPv4 and IPv6.
- A crash under nodemon is told as the known cause, not as a likely one.
- Node's `ENOSPC: no space left on device` is told as a full disk, in a run and in
  `unbotch explain`. The file watcher limit, which has the same code, is still told apart.
- When Docker never answers, unbotch waits 30 seconds, not 5 minutes, and says that it didn't answer.
  Nothing of that `docker` call is left running: on Windows it kept the project's folder from being
  deleted.

### Docs and website

- The website is at [unbotch.dev](https://unbotch.dev/). Links to the old address go to the new one.
- The home page shows the newest version, and the scores include 0.11.0's.
- The site's icon also comes as ICO and PNG, because Google's search results can't use the SVG one.
- The install steps page has one block for each system, with its downloads, steps and commands to
  copy, and commands that check a download and run as pasted.
- The home page says how often unbotch is right in one plain line above the score table.

## [0.11.0] - 2026-12-30

unbotch for coding agents: the diagnosis as JSON, and a skill file that tells an agent when to ask for it.

### Added

- `unbotch --json <command>` runs a command, applies no fix, and prints the cause, the line,
  what was checked and the fixes as JSON instead of the program's output, with secrets taken out. A
  server that comes up is stopped and reported as listening. `unbotch explain` has `--json` too.
- A skill for coding agents, [skills/unbotch/SKILL.md](skills/unbotch/SKILL.md): one file that tells
  Claude Code, Cursor and others to ask unbotch when a command fails.

### Changed

- `-n` names the fix it knows, and still doesn't apply it.

### Fixed

- `unbotch report` takes out a password in an address with no user name, like `redis://:password@host`,
  and the values of C and C++ variables it reads with gdb.

### Docs and website

- The home page lists languages and services in a table by kind.
- The scores are the current ones, and say what they count. The held-back score is 10 of 28, from before
  any rule was written for those problems; the 13 of 28 shown before counted three that were
  answered only after later changes. On the 62 problems with rules, 0.10.0 gets 61.
  [docs/problems.md](docs/problems.md) has the scores of each release.
- The home page counts all 111 errors, and 34 services: a compose file isn't one. The README no longer
  says `unbotch up` can't run C and C++, which it does since 0.10.0.

## [0.10.0] - 2026-12-30

Ten more languages, 20 more services, and the errors of 449 public projects. unbotch still asks before it installs or creates anything.

### Added

- Ten more languages: Elixir, Dart and Flutter, Scala, Swift, Clojure, Haskell, Zig, Perl, Lua and R.
  unbotch runs their files, explains 85 of their errors and Kotlin's, plans their projects (Phoenix,
  Flutter, Play, Vapor, Shiny and more) with the port and the services they need, and starts them with
  `unbotch up`. Ktor apps get their port in a plan too.
- `unbotch up` can start 19 more services in a container of its own: SQL Server, Cassandra, Neo4j,
  CouchDB, ArangoDB, SurrealDB, DynamoDB, InfluxDB, Typesense, Weaviate, Chroma, MQTT, Temporal,
  LocalStack, Vault, Consul, etcd, ZooKeeper and Gotenberg. Each takes the login or token in the app's
  settings. `unbotch plan` finds them by their clients and addresses.
- A project with OpenSearch's client gets OpenSearch, which Elasticsearch's image can't stand in
  for. One whose migrations create PostGIS or TimescaleDB gets a PostgreSQL that has it.
- When a project needs pnpm, yarn or bun and it isn't installed, `unbotch up` and a failed command
  offer to install it, in the version the project asks for. They ask first, always.
- A project installed with the wrong package manager is recognised: npm on `workspace:` or
  `catalog:`, a script that only allows pnpm, or yarn 1 on a yarn 4 project. The fix runs the right one.
- A missing pytest, uvicorn, flask and other Python tools: unbotch runs the one in the project's
  environment, or offers to install it there. uv, Poetry and Pipenv are offered through pipx.
- Failing tests: for vitest, jest, mocha, Node's own runner, pytest, unittest and go test, unbotch
  says how many failed, which came first and where. It also knows when a runner found no tests, and
  which plugin brings a pytest fixture that's missing.
- TypeScript and mypy errors: the first error in your own code, how many there are, and what the
  usual ones need, like missing `@types` packages or a tsconfig setting.
- An import that webpack, Vite, Rollup or esbuild can't resolve: whether the package is missing
  from package.json or only from node_modules, or which file has the closest name.
- Apps that check their settings at the start (envalid, zod, t3-env, joi, class-validator,
  pydantic-settings): unbotch lists the settings that aren't set.
- A package.json script that runs itself, packages locked to the closed registry.npm.taobao.org,
  and MongoDB's old driver failing to connect.
- C and C++ libraries: when CMake, Meson, pkg-config, the linker or the compiler can't find one, unbotch
  names the package to install for 70 common libraries, with apt, Homebrew or vcpkg. It also explains a
  CMake that's too old or too new, a part of a CMake project built by itself, an empty git submodule, a
  build folder that was moved, and a makefile with spaces for a Tab.
- C and C++ projects in `unbotch up`. A plan reads CMake (programs in subfolders too), Meson, autotools and
  makefiles, with their tests, the port and databases the code uses, and git submodules that are empty.
- Errors from 199 public projects that unbotch ran and didn't know: Maven modules that need another module
  built first (with the command that builds it), Spring Boot libraries, old Gradle, Groovy and Lombok
  on a new Java, .NET Framework projects off Windows, packages locked to an old PHP, Pest, missing parts
  of Erlang, a program that opens a window where there's no screen, and more.
- 20 more: a command line tool run without the command or arguments it wants, cargo with several programs,
  a crate that needs protoc, libclang or CMake, functions newer than this Node, types too new for the
  project's TypeScript, a WPF app off Windows, a program Python tried to start, an OCaml library.
- The failing test is named in ten more runners: cargo test, minitest, RSpec, PHPUnit, Maven, Gradle,
  dotnet test, bun test, GoogleTest and CTest, and in Perl's, Elixir's, Swift's and Dart's.
- 25 more errors from public projects: packages whose versions don't fit together, a package that's too
  old for this Python or only for Windows, Playwright without its browsers, Jest's module names and
  environment, a package of the project that wasn't built, which task failed in Turborepo, Nx or pnpm,
  Flutter with several devices, cabal without its package list, code that only builds on Apple's systems.
- 65 more from 250 other public projects: gems that go to a folder your user can't write in, packages too
  old for Python 3.13 and 3.14, what a pytest plugin or `uv run` is missing, pnpm's newer refusals (build
  scripts, a version published in a less trusted way), a .NET workload or version to choose, OpenGL and
  other libraries a build names itself, a tool the makefile runs, keys of the wrong length, Qt and
  Electron on Linux, Hugo, Umi and sbt, and a program run without what it needs to be given.

### Fixed

- When an app opens another port than the plan says, `unbotch up` reads the address in its output and
  calls it ready there, where it used to wait forever.
- `unbotch up` stops tests that take over a minute and starts the app: some projects' tests held it back
  for five minutes or more.
- The port of React Router and Remix apps comes from Vite's config, Astro 1 and 2 use 3000, and Wrangler
  uses 8787. Expo and React Native apps have Metro's 8081.
- Sample apps in a Perl module's tests were planned as programs, and so were a project generator's own
  template folders, a .NET web library, and a Go file that a build tag keeps out of a library.
- A .NET project made for several versions is started with `--framework`, as dotnet run asks for one.
- PyQt5 in the requirements was called a misspelling of PyQt6, and lines that pip, uv and Bun begin
  with `error:` were called compile errors.
- `unbotch plan` builds a Maven module together with the project's modules it needs, and no longer
  calls a library for Spring Boot apps an app.
- A Spring Boot app that failed to start while Maven ended with exit 0 is explained, and `unbotch up`
  says when a part ends by itself before its port answers.
- A dev server's proxy to port 9000 was taken for S3 storage, and a test helper's database for the app's.
- A Rust project with several programs is planned with `--bin`, as cargo run alone would refuse.
- .NET parts that share a project are built one after another in `unbotch up`: started together, they
  stopped each other's builds.
- An error a Bun program stopped on was called a compile error.
- When Node only says that a command it ran failed, the cause is read from what that command printed.
- A .NET stack trace with `openPermissions` in it was read as a refused file, whatever the real error was.
- A folder that's only a part of a CMake project, or a Flutter app's runner, was planned as a program.
- A Java class name with "eAcces" and a line number in it was read as a port already in use.
- A missing pnpm was taken for a typo of npm, and `-y` ran npm in its place, which broke pnpm
  workspaces. The project's packages are now installed with the project's own package manager.
- For a missing `dotenv`, `run-s`, `biome`, `tauri` and 20 more commands, the advice names the
  package that has the command, not one with the command's name.
- A JavaScript SyntaxError passed on by Vite was called Python's.
- A line of a command's output in a README, like `Valid migrations: 4/8`, was planned as a setup step.
- A database container that answers during its first setup and then stops is no longer called ready:
  `unbotch up` gives its exit code and the end of its log.

### Docs and website

- The website has search on every page (press `/` or Ctrl+K). It finds error pages, docs and
  releases, and you can paste a whole error into it.
- [Release notes](https://pritam-ago.github.io/unbotch/releases/) are on the website, with every
  change in each release.
- 25 more error pages, for problems found in real projects: Python, C and C++, Java, .NET, Go, Ruby,
  pnpm, Electron, Qt and eight more languages.
- The home page shows what each main command prints. In the docs, the list at the side marks the
  part you're reading. Links to GitHub open in a new tab.

## [0.9.0] - 2026-12-30

`unbotch up` runs Python, Java, Rust, Ruby, PHP and .NET projects. It still asks before it installs or creates anything.

### Added

- `unbotch up` runs Python, Java and Rust parts too. A Python part runs in its virtual environment,
  and gets a new .venv when it has none; uv, Poetry and Pipenv projects use their own. Maven and
  Gradle wrappers work on Windows, and when they lost their executable bit.
- `unbotch plan` reads Ruby and PHP projects, and `unbotch up` runs them: Rails, Sinatra, Rack
  and Jekyll; Laravel, and any site with a public/index.php or index.php, on PHP's own server.
  Their migrations are setup steps, asked first. Laravel's app key is only made when .env has
  none. Redis and MySQL count as needs only when Laravel's settings choose them.
- `unbotch plan` reads .NET projects, and `unbotch up` runs them: ASP.NET Core, Blazor, workers
  and console apps. The port comes from launchSettings.json, and the databases from the connection
  strings and packages. An Aspire host stands for the projects it starts.
- .NET errors are explained: compile errors at their line, packages and versions NuGet doesn't
  have, an SDK or runtime that isn't installed, a missing HTTPS certificate or `dotnet ef`, an
  empty connection string, and the line where a program crashed.
- Four refusals that were called a file permission problem get their real cause: Docker's socket, a
  git server that doesn't take your SSH key, a port below 1024, and a port Windows has reserved.
- Trusting a plan with `composer install` covers the scripts Composer runs by itself.
- `unbotch up` can start S3 storage, ClickHouse and Qdrant in a container of its own. S3 storage
  takes the access keys in the app's .env, and gets the buckets it names. `unbotch plan` knows
  ClickHouse's and Qdrant's Node and Python clients and their addresses.
- A compose file that pulls minio/minio or minio/mc is told those images are gone from Docker Hub.
- `unbotch up` does more of the first-time setup, asking first: it fills in an empty JWT_SECRET,
  SESSION_SECRET, SECRET_KEY or the like in .env with a random value, copies a config file that
  git ignores from its sample (config/database.yml from database.yml.sample), and asks about all
  the one-time setup steps in one question.
- When two parts share a .env, `unbotch up` asks about it once.
- When its port is busy, `unbotch up` can move a Spring Boot, Django, Flask, uvicorn, Rails, Rack,
  Jekyll, Laravel, `php -S` or .NET part to another one, without its code reading PORT.
- A Tauri desktop app is one part, started with Tauri's own dev command (`npm run tauri dev`), and
  `unbotch up` says when Rust is missing. Its src-tauri folder was a second program before, and
  its page ran without its window. Trusting the plan covers Tauri's beforeDevCommand.
- `unbotch up` says how to install uv, Poetry or Pipenv when a project needs one that's missing.
- Ruby and PHP errors are explained: gems or Composer packages that aren't installed, the wrong
  Ruby or PHP version, a missing PHP extension or database driver, Rails migrations that haven't
  run, a leftover Rails server.pid, Laravel without an APP_KEY or its SQLite file, and the line
  where a script crashed. `unbotch app.rb` and `unbotch app.php` run a script, and plain `unbotch`
  starts a Rails or Laravel project.
- Python: psycopg2 that can't build, a package with no release for this Python, uvicorn given the
  wrong module (it offers the right one), Flask that can't find the app, an old poetry.lock, and
  uv, Poetry or Pipenv not installed.
- Rust: no C linker, openssl-sys without OpenSSL's files, and a Rust too old for a package.
- `next start` without a build is explained, and it offers to build first. node-gyp without Python
  says which Python to give it.
- The website's footer and the README name the author, Vikas Pritam (coldpacket), with a link to
  his site.
- `unbotch plan` lists a service as `optional`, with why, when the project runs without it: Redis
  or Kafka that's used only when a setting names it, PostgreSQL beside SQLite, or the many database
  drivers of a monitoring tool. `unbotch up` says it doesn't start them. RUN.md has the same
  `optional:` line, and you can write it yourself.
- Plans take a program's port, and what it waits for, from the compose file when the code doesn't
  say, and from vite.config (through .env too), viper and cobra flags, uvicorn's settings,
  Rust's clap and Rocket, application.yaml, and config files like config.toml.sample.
- Plans name what they leave out: example folders, and programs the root script doesn't start.

### Fixed

- A failed build or test in `unbotch up` gets the same explanation as a failed run. Before, only a
  few install problems were explained there.
- `unbotch up` gives every address a part opens, not only the first: a root script can start an API
  on 5000 and its site on 3000.
- An `@/` import whose alias nothing sets up says so, names the file when it exists, and gives the
  mapping that finds it.
- An `@/` import of a file that .gitignore keeps out of git says so, with the line. A `lib/` line
  meant for Python does this to a web app's lib folder. The alias is also looked up in the
  web app's own folder when a root script starts it.
- A root script that starts only dev servers, like `concurrently` with `next dev` and nodemon, is no
  longer preceded by a production build of them.
- When a port is busy and nothing was done about it, `unbotch up` says how to free it, like the
  `Stop-Service` line for a Windows service, and which line of .env sets the port.
- `unbotch up` offers another port when Go code reads PORT through a helper like
  `getEnv("PORT", "8080")`, a struct tag or viper, and not when .env would win over it.
- A part whose backend can't start is skipped before anything of it is installed or built, and no
  services are started for it. It no longer says a part "stopped" when it never started.
- A five-digit default port in Go code no longer loses its first digit.
- unbotch no longer gives the command to kill a program it says it won't stop.
- A package.json `setup` script that runs `git checkout` or `git reset` is no longer a setup step:
  it would move your clone to another version.
- A Go program whose server is a subcommand (`web`, `serve` or `server`) is run with it.
- When Windows itself holds a port (PID 4), often for IIS, unbotch says so and how to stop that. It
  used to suggest `taskkill /PID 4 /F`, which can't work.
- A busy port reported by PHP's server is read as that port, not as part of the time before it.
- A refused connection from Laravel or Ruby now names the address and the service.
- Java release checks label the visible runtime as older, the requested release, or newer,
  without implying that a newer JDK necessarily supports an old release.
- Plans of real projects had parts, ports and needs that were wrong: `next dev --turbo` was taken
  for Turborepo, a root script was said to start parts it doesn't, code generators and helpers
  under `internal/` counted as programs, a frontend's address on port 9000 counted as S3, a
  database's port or a Playwright config's port counted as the app's, and one migration was listed
  twice. Gradle libraries, scripts that only rebuild a library and `prisma migrate dev` no longer
  count as programs. A database in another package of a workspace is now found. Projects with uv, Poetry or Pipenv now get `uv run`, `poetry run` or `pipenv run`, and
  Maven or Gradle modules get the wrapper from the folder above.
- When two goroutines use the same Go map at once, the line from Go's race detector is no longer
  left out at random. Go's own check could stop the program before the detector printed anything,
  in about one run in eight, so unbotch now tries again within the same time limit.

## [0.8.0] - 2026-12-29

`-y` no longer installs packages without asking: see Changed.

### Added

- Spring Boot's `Failed to configure a DataSource: 'url' attribute is not specified` is
  explained: it names the JDBC driver in the build and gives the spring.datasource.url line for
  it. When a profile's settings (like application-dev.properties) have the URL and no profile is
  active, it offers to run with SPRING_PROFILES_ACTIVE set to it, for this run only.
- `unbotch doctor` checks the machine, with no project needed: git, Node.js and npm, Python
  with pip and venv, Java and javac, Go, whether Docker is running, PATH folders with tools in
  them that aren't on PATH, and which program holds ports 3000, 5173, 5432, 8000 and 8080.
  It names what's broken (like Windows' Microsoft Store python, or java and javac from two
  installs) with the fix, changes nothing, exits 1 when something installed is broken, and
  has `--json`.
- When a project uses pgvector (its client package, a migration that creates the vector
  extension, or a Prisma schema that lists it), `unbotch up` starts PostgreSQL from
  pgvector/pgvector:pg16 instead of the official image, which doesn't have the extension.
- `unbotch explain` says what an error means with no program to run: pass the text, pipe a
  log in (`npm run dev 2>&1 | unbotch explain`) or name a log file. It uses the same rules
  as a real run, links the error's page on the website, falls back to the page's cause and
  fix when no rule knows it, and says plainly when it doesn't recognise the error.
- Beginner mode: `--learn` (or `UNBOTCH_LEARN=1`) adds one plain line for each word in the
  output that may be new, like PATH, a port, a lockfile, a venv or the JDK, once a run.
  Without it, the output is unchanged.
- `No module named 'distutils'` (Python 3.12 and newer removed it) says whether your code or a
  package imports it, and offers to install setuptools into the Python that ran, which brings a
  stand-in for it (asked, with how to undo it).
- Seven more of the scored setup problems are explained: a pnpm `--filter` that matches no
  package (it lists the workspace's real names), an `@/` path alias nothing sets up (it reads
  tsconfig.json or jsconfig.json), a Node module like `fs` bundled for the browser (it names the
  file and the client component it comes through), next/image's unlisted host (it gives the
  `remotePatterns` line), and pnpm's unmet peers (it names which package wants which version).
  `next dev` logging these while it keeps serving is noticed too.
- A failed native build (node-gyp) says whether Python, make and a C++ compiler are installed,
  and when they are, that the package's own code didn't build on this Node. It and pnpm's peer
  clash are explained inside a setup script or `npm rebuild` too, not only in an install.
- `unbotch up` can start seven more services in a container of its own, when the project has no
  compose file for them: RabbitMQ (its data kept under a fixed host name, the app's login and
  vhost from its amqp:// URL, checked once it's up), Kafka (one KRaft node, no ZooKeeper, that
  tells clients the app's own port), Elasticsearch (single node, security off, 512 MB heap),
  NATS (with JetStream), Meilisearch, Memcached and Mailpit. Mailpit's inbox and RabbitMQ's
  management page are published on their usual ports when those are free, and their address is
  shown. Memcached and Mailpit keep no data, so they get no volume. `unbotch plan` also knows
  more of their client packages: meilisearch, memjs and amqp-connection-manager (Node),
  elasticsearch, meilisearch, pymemcache and aio-pika (Python), and the Elasticsearch,
  Meilisearch and memcache modules (Go).
- `unbotch setup` reads what a project needs (Node, Python, Go, Java with Maven or Gradle,
  Rust, pnpm or Yarn, Docker and the databases it connects to, with the versions its files
  ask for), shows what this machine lacks, and installs it through winget, scoop, Homebrew,
  apt or dnf after showing the exact commands and asking. It never runs anything from the
  project, says when it uses sudo, checks that apt or dnf would install a new enough version,
  and leaves pinned Node versions and starting databases to you. `unbotch setup <folder>`
  looks at every repository under a folder. `--yes` installs without asking, except
  with sudo; `--dry-run` only shows the commands.
- `unbotch services` lists the containers `unbotch up` made, for every project: image, running
  or not, the address it's on and the volume its data is in. `unbotch services logs <name>`
  shows the last lines of one's log, and `stop` and `start` take names (or a part of one). It
  never removes a container or volume, and says how to.
- Six more PostgreSQL and Docker setup errors are explained, from real output: a role that
  doesn't exist (with the `createuser` command, and whether it's your own login name), no server
  on PostgreSQL's local socket (and, when one answers on 127.0.0.1:5432, to connect over TCP
  instead), an extension like pgvector the server doesn't have (with the Docker image that has
  it), `docker compose` with no compose file here (naming the one in a folder below),
  a container name already taken (its state, and never removed for you), and an image with no
  build for this machine's platform (`platform: linux/amd64` on Apple Silicon).
- Projects just made with a starter command now run with a plain `unbotch`: Vite (React, Vue,
  Svelte, vanilla), Create React App, Angular, Next.js, Nuxt, SvelteKit, Astro and React Router.
  Before they were installed, unbotch only said to run `npm install`; now it offers to, as it
  already did on Windows.
- Flask and FastAPI apps that only define their app, as in each one's first tutorial page, are
  served (`python -m flask --app app run`, `python -m uvicorn main:app --reload`) instead of
  run with `python app.py`, which ended at once and was reported as working.
- `unbotch plan` reads more small projects: Express's hello world (no start script, so
  `node index.js`), Astro's port (4321), React Router's and Parcel's dev servers, a port set in
  lower case (`const port = 3000`, `port: ... || '3001'` in vite.config), a Python script with a
  requirements.txt and no `__main__`, and a folder with only one script.
- A folder that is only a web page (index.html) gets how to open or serve it, and a folder above
  the project (`frontend/` inside it) gets the `cd` to make, instead of "I can't tell how to run
  this folder".
- Spring Boot with Gradle starts with `bootRun`, and "Task 'run' not found" in a Spring Boot
  project offers it. Gradle's "Cannot find a Java installation" names the Java release
  build.gradle asks for and the two ways on.

- Mistakes people learning to code often make are explained: a Node too old for a package (it
  reads the package's "engines", since npm only warns when it installs), a server that says
  it's listening and quits because the port was taken (Express 5's hello world), a package name
  one letter off in package.json, npm run from the folder above the project, and a typed
  command one letter off (`nmp`, `pyhton`), with a fix to run the right one.

### Changed

- A project in a language unbotch can't run (Ruby, PHP, Elixir, .NET, Dart, Swift, Scala and
  others) is named, with the file that shows it, instead of "nothing to run" or "only
  libraries". When it's beside parts unbotch can run, `unbotch plan` says it was left out.
- `unbotch setup` is marked experimental.
- The README and site say how the scores were made: which problems had rules written for them,
  that three held-back ones have rules now, that most cases replay the error text, and how wide
  the range is for 30 projects.
- `-y` no longer installs packages without asking. `npm install` and `pip install` download code
  and can run install scripts, so they're asked about, with a line that says so, as are
  `npm rebuild` and `prisma generate`. `-y` still applies fixes that change only this run, like
  a free port or a variable from .env. ([#80](https://github.com/pritam-ago/unbotch/issues/80))
- `-y` also asks when a cause is only likely, or when nothing on this machine could be checked for
  it. ([#77](https://github.com/pritam-ago/unbotch/issues/77))

### Security

- `unbotch explain` no longer runs the project's own `.venv` Python to see whether a module is
  installed or which version it is. It looks at the environment's files, so an error explained in
  a folder you don't trust runs nothing from it.
- `unbotch up` asks again when a script behind a trusted command changes: npm scripts, install
  hooks, shell scripts and makefiles. Before, only a changed command did. It shows those scripts
  with the question. Every project is asked about once more after this update.
- `unbotch report` takes out values from .env files in every folder of the project, not only the
  top one, and leaves out the values of Python variables, which can be personal data.
- `unbotch setup --yes` still asks before it uses sudo.

### Fixed

- unbotch no longer says what it didn't see. A port that is free now is no longer said to have
  been "busy a moment ago": it says the error reports it taken, and that it's free here now.
- Another port through PORT isn't offered when the command, its npm script or a settings file
  (Vite, Nuxt, Angular, webpack, Spring) sets the port itself: it names the place to change.
- A problem the program coped with is no longer blamed for the crash that came after it. When a
  program prints "port 3000 is in use, using 3001 instead" and then stops on another error, the
  cause is the error it stopped on, and the earlier line is only mentioned, with no fix offered
  for it. When the output doesn't show which of two errors stopped the program, the cause is
  marked "likely, not certain", and `-y` doesn't apply its fix without asking.
- A misspelled package name is never installed. `import reqeusts`, `flsk` in requirements.txt,
  `require('expres')` and `expresss` in package.json now get the package they were probably
  meant to be (one letter off a bundled list of popular PyPI and npm names) and the line to
  fix, instead of an offer to install the misspelled name, which could fetch a look-alike
  package published to catch that typo. An install that would fetch such a name asks first,
  even with -y, and says which name looks wrong. npm's 404 and pip's "No matching
  distribution" say the same.
- `python -m flask` and `python -m uvicorn` without the package installed (`python3: No module
  named flask`) are now recognised, and uvicorn's reloader, which keeps running when the app
  can't import a package, is diagnosed while it runs.

- A bare `unbotch` in a folder with nothing it knows how to run shows its help and exits 0,
  instead of an error with exit code 2 (winget's check runs it like that). In a project folder
  it still runs the project, and an unknown option or a missing file still exits 2.
- When `npm ci` fails because package-lock.json is out of date, unbotch no longer passes on
  npm's own `npm ci` as advice to run again. It suggests `npm install`, then committing the
  updated lock file.
- `unbotch report` no longer hides a package and its version, like `ms@2.1.3`, as if it were an
  email address. Real email addresses are still taken out.
- Advice a program gives in quotes after "run", "try" or "use", like Prisma's
  `Please run "prisma generate"` or pnpm's `use "pnpm install --no-frozen-lockfile"`, is now
  passed on. The pattern that reads it never matched before. npm's `Run "npm help ci"` and other
  help commands are left out.
- When a Java build asks for a release its compiler doesn't support, unbotch no longer assumes
  the JDK is too old. It checks the Java in JAVA_HOME and on PATH, and when they are all newer it
  says the JDK may have dropped that old release. Contributed by Pablo-Loyola-Tantaruna.
  ([#107](https://github.com/pritam-ago/unbotch/pull/107), closes
  [#98](https://github.com/pritam-ago/unbotch/issues/98))

- Java compiler errors such as `Source option 7 is no longer supported. Use 8 or later.`
  now explain the unsupported release and recommend the minimum supported source/target
  level or a compatible older JDK, even if no Java version can be checked.

### Docs and website

- A new scored set, [starters](docs/scores/starters.md): plain `unbotch` on projects just made
  with each framework's starter command (Vite, Create React App, Angular, Next.js, Nuxt,
  SvelteKit, Astro, React Router, Spring Boot, Django) and tutorials' first pages (Express,
  Flask, FastAPI), and on the mistakes people learning to code make. The `starters` workflow
  (manual) makes them fresh and scores them again.
- "Use it in CI" in the README and on the website: the
  [unbotch GitHub Action](https://github.com/marketplace/actions/unbotch), with a step to copy.
- winget manifests for 0.7.0 in `packaging/winget`.
- Website: the CI section shows a real job summary from `unbotch report --github` (its step
  example matches it, and Copy and Marketplace line up), install
  commands wrap on phones instead of being cut off, and error pages line up their error band
  with the text.
- Website home page laid out like Bun's: the scores beside the headline, an install switcher
  (Homebrew, Script, Scoop, Go), a row for each main command with its real output, and a
  chart of the errors it knows by kind, built from the error pages.
- The docs the website linked to on GitHub are pages on the site now, built from the repo:
  the 100 problems, the 30 projects, the reference, how it works, adding a language, the steps
  for each system and what it can't do yet.
- The error pages and the errors index use the home page's layout: the error beside the title,
  the cause and the fix by hand side by side, and the errors grouped by kind with the chart.
- Fewer empty gaps on the site: the errors index puts its chart under the heading, doc pages use
  the full width with a side list of sections or other docs, short lists show in columns, and
  the footer sits at the bottom of short pages.
- Website home page: `unbotch doctor` and `unbotch explain` (with `--learn`) with real output,
  the seven new services `up` can start, and `unbotch services` in the command list, each
  marked as coming in the next release.
- Website: `unbotch setup` in the command list, the starters score beside the other scores, and
  a page for it built from docs/scores/starters.md.

## [0.7.0] - 2026-12-29

`unbotch report` works in CI, for the unbotch GitHub Action.

### Added

- `unbotch report --github <command>` for GitHub Actions: it writes why the step failed to the
  job summary and puts one annotation on the line that broke. A step that passes adds nothing.
  `--out file` writes the report somewhere other than unbotch-report.md.
  ([#115](https://github.com/pritam-ago/unbotch/pull/115))
- `unbotch report` reads a shell step like `bash -c "cd web && npm ci && npm test"` command by
  command, so the rules for `npm ci` still apply inside it. ([#115](https://github.com/pritam-ago/unbotch/pull/115))
- Linux's file watcher limit (`ENOSPC: System limit for number of file watchers reached`) is
  named as what it is, with the machine's `fs.inotify.max_user_watches`, instead of "the disk is
  full". For Node dev servers it runs with polling for this run and gives the sysctl that makes
  the fix permanent. ([#75](https://github.com/pritam-ago/unbotch/pull/75))
- `go: inconsistent vendoring` names the first module that differs and offers `go mod vendor`,
  always asked, since it replaces the vendor folder. ([#75](https://github.com/pritam-ago/unbotch/pull/75))
- `pull access denied for <image>` names the image. When a compose service builds that image, it
  says to run `docker compose build`; otherwise it says to check the name and tag, or log in to the
  registry. Contributed by maxlongartist. ([#74](https://github.com/pritam-ago/unbotch/pull/74))

### Changed

- `go mod tidy` always asks first, even with `-y`, and says it rewrites go.mod and go.sum.
  ([#76](https://github.com/pritam-ago/unbotch/pull/76))

### Fixed

- `unbotch report` keeps the program's stdout whatever the tool, so `go test` and `pytest`
  failures, which print there, are seen. ([#115](https://github.com/pritam-ago/unbotch/pull/115))
- Stopping a port's owner now waits until every program it started has ended, not only until the
  port is free. ([#84](https://github.com/pritam-ago/unbotch/pull/84))

### Docs and website

- A new website, with a page for each of the 64 errors unbotch fixes or explains, each saying how
  it was tested. CI keeps the pages in step with the scores.
  ([#85](https://github.com/pritam-ago/unbotch/pull/85), [#88](https://github.com/pritam-ago/unbotch/pull/88),
  [#90](https://github.com/pritam-ago/unbotch/pull/90), [#110](https://github.com/pritam-ago/unbotch/pull/110))
- winget manifests in `packaging/winget`, a guide to adding a language, issue forms, a code of
  conduct and this changelog.

## [0.6.0] - 2026-12-27

The first stable release with services in `unbotch up`. It has the features of 0.6.0 beta 1,
with the code reorganized into internal packages (no new features).

### Added

- `try-it/`: two small projects broken on purpose, to see unbotch work in a minute.
- A one-line install for macOS and Linux (`install.sh`, which checks the checksum) and a
  Homebrew tap: `brew install pritam-ago/tap/unbotch`.

### Changed

- `go install …@latest` and the download links now get 0.6.0.

## [0.6.0-beta.1] - 2026-12-24

A test release.

### Added

- `unbotch up` starts the services an app needs: MongoDB, PostgreSQL, MySQL and Redis, from the
  project's compose file, a container of its own or a Windows service. It always asks first, even
  with `-y`, never replaces a container that exists, and Ctrl+C stops only what it started.
- It won't start a service the app can't reach, and says which line to change: a compose port
  the app doesn't use, or a `.env` that names a compose service only reachable inside Docker.
- Every check says yes, no, or "I couldn't check".
- "Running, but its database isn't connected", with the reason.
- Installs show their progress, explain pinned Node versions, peer conflicts, lock files and
  failed native builds, and offer the package manager's own way past the problem as a question.
- A missing `.env` is offered from the example file next to it; `node --env-file=.env` is handled.
- npm script errors: a tool that isn't installed, and an unclosed quote, with the script line.
- A new look: colours from the website at 4.5:1 contrast (`UNBOTCH_BACKGROUND=dark` or `light`),
  ✓ and ✕ marks, and no colour in pipes, files, CI or with `NO_COLOR`.

### Changed

- A later step that fails for a cause already found says it's the same cause.
- A port nobody named is said as the service's usual port, never as what the app expects.

## [0.4.0] - 2026-12-23

The first public release.

### Added

- `unbotch <command>` runs a program, and when it fails, diagnoses why, checks the guess on the
  machine, offers a fix and runs it again. It keeps watching a program that stays running.
- Freeing a busy port by stopping its owner, asked first.
- Rules for common setup errors, each tested with real error text.
- `unbotch report`: a report to share, with secrets taken out.
- `unbotch plan` and `unbotch init`: how to run a project, read from its files, and a RUN.md.
- `unbotch up`: starts every part of a project, in order.
- Windows support: questions in a real console, working colours, Ctrl+C with npm.

[Unreleased]: https://github.com/pritam-ago/unbotch/compare/v0.11.1...HEAD
[0.11.1]: https://github.com/pritam-ago/unbotch/compare/v0.11.0...v0.11.1
[0.11.0]: https://github.com/pritam-ago/unbotch/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/pritam-ago/unbotch/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/pritam-ago/unbotch/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/pritam-ago/unbotch/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/pritam-ago/unbotch/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/pritam-ago/unbotch/compare/v0.6.0-beta.1...v0.6.0
[0.6.0-beta.1]: https://github.com/pritam-ago/unbotch/compare/v0.4.0...v0.6.0-beta.1
[0.4.0]: https://github.com/pritam-ago/unbotch/releases/tag/v0.4.0
