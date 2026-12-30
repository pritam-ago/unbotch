# unbotch reference

Everything unbotch does, in detail. The [README](../README.md) is the short version.

## Use

    unbotch                     detect the project in this folder and run it
    unbotch app.py              one file: .py .js .ts .go .java .c .cpp .rs
    unbotch npm run dev         any command
    unbotch PORT=3000 go run .  bash-style variables, on Windows too
    unbotch port 8080           what is blocking this port?
    unbotch doctor              check this machine, no project needed
    unbotch explain "error..."  what an error means, with nothing to run
    unbotch setup [folder]      (experimental) install what this project needs and this machine lacks
    unbotch plan [folder]       how to run this project, worked out from its files
    unbotch init [folder]       write that as RUN.md
    unbotch up [part]           start the project's parts, in order
    unbotch services            the containers unbotch up made: list, logs, stop, start
    unbotch report app.py       run it once and write unbotch-report.md to share

    -y   apply fixes that change only this run (installs still ask)
    -n   only diagnose, and name the fix
    --json   only diagnose, and print it as JSON
    --learn  beginner mode: a plain line for each new word

In a folder with nothing it knows how to run, a bare `unbotch` shows this help
and exits 0. An unknown option, or a file or command it can't start, exits 2.

## What it fixes itself
- packages that are declared but not installed (pip into a .venv, npm, yarn, pnpm, go mod),
  as in a project just made with a starter (npm create vite, create-react-app, ng new)
- a Flask or FastAPI file that only defines its app: it's served (flask run, uvicorn), since
  `python app.py` would end at once
- a .env file that nothing loaded
- a busy port, if your code reads PORT: it runs on a free one for that run
- the wrong Python, missing linker flags, C or Go files left out of the build
- a few setup steps with one clear fix: `npm rebuild` after a Node upgrade,
  `prisma generate`, JAVA_HOME for one run, Node's `--openssl-legacy-provider`

When a fix is offered and you say no, the next one is offered; it stops when
you've refused them all.

## What it asks about first, even with -y
- Stopping the program that holds a port, with everything it started. It checks
  that the same program still holds the port right before stopping it. It won't
  offer to stop system processes, unbotch itself, or the editor or terminal it
  runs in. For a Windows service or a Docker container it gives the command.
- Running your project's own database migrations when a table is missing.
- Moving to another port when other files point at the old one.
- Installing packages (`npm install`, `pip install -r`): it downloads them, and a package can
  run its own install script. The question says so.
- Rebuilding native packages, generating Prisma's client, creating a .env from its sample, and
  anything else that changes more than this run.
- A fix for a cause that is only likely, or that nothing on this machine could confirm.

When package.json or a requirements file lists a name one letter off a popular package
(`reqeusts`, `expresss`), it names the one it was probably meant to be. A misspelled name in an import or an error is never offered for install at all.

## What it explains, for you to fix
Crashes in your own code, with the exact line. For Python it also shows the
variables on that line. For C and C++ it rebuilds with memory checks (or uses
gdb) to find the line of a segfault. For Go map races it runs the race detector.

It also explains common setup problems: database passwords, missing databases,
Atlas IP lists, localhost reaching IPv6, DNS failures, Docker service names used
outside Docker, untrusted HTTPS certificates (it never suggests turning the check
off), Docker not running, Windows line endings in shell scripts, Go versions,
cgo, private Go modules, pip needing a compiler, JAVA_HOME and Java versions.
When it can only explain, it says so.

More, explained by pattern: a refused connection names the service the app
expects on that port (from .env or the source, whatever the port); "can't reach
the database" in its many forms (Prisma P1001, Mongoose buffering timeouts);
logins refused (Prisma P1000 too); MongoDB addresses in the wrong form; failed
mongodb+srv:// lookups; MySQL 8's login method; a DNS server that didn't answer
(EAI_AGAIN); require() of an ES-module-only package; NAME=value in a Windows npm
script; PowerShell's script policy; a missing @types package; container scripts
with Windows line endings; a PostgreSQL role that doesn't exist, no server on
its local socket, or an extension like pgvector it doesn't have; `docker compose`
with no compose file here; a container name already taken; an image with no
build for this machine. A command the program itself suggests (like
`docker compose up -d`) is shown as its own advice.

When no rule knows an error, it shows the first line that reads as an error, your
own file and line, and what changed since the program last worked: packages,
tool versions, .env names (never values), git commits, a port it no longer
listens on. These are facts, not necessarily the cause. The record of the last
run that worked is kept in unbotch's config folder, not in your project.

[problems.md](problems.md) lists 100 common setup problems, and how it scored on
them.

## While a program keeps running
- Started with plain `unbotch` in a terminal, it says `running: http://localhost:N`
  once the program listens, or that it's still starting if it's quiet for 15s.
- Dev servers that log an error and carry on (nodemon, Vite, webpack, tsc --watch,
  apps that can't reach their database) get a diagnosis, once per cause. With -y
  and a safe fix it restarts the program; otherwise it asks after you press Ctrl+C.
- If the output says a setting is missing and your .env has it, it says once
  that the app didn't load .env, without showing the value.

## plan and init
`unbotch plan` reads a project (up to 3 folders deep) and works out each part
that can run: install, one-time setup steps (migrations, seed data), build, test,
run, its ports, what it needs (databases, from packages and .env) and what it
waits for. It says where each guess came from. `unbotch init` writes that as
RUN.md, and never overwrites one. Neither runs anything from the project.
A service the project runs without is `optional`, not a need: one that's used only
when a setting names it, a server database beside SQLite, or a tool's many clients.
The plan says why, and `unbotch up` doesn't start it.
A part run by a dev server (vite, next dev, nodemon, tsx watch and the like)
gets no build step, since the server builds as it goes; a part that runs built
files (next start, node dist/...) keeps it.

How good are the guesses? On 30 public projects it had never seen, a plan was
fully right for 13 (7 of 20, then 6 of 10 after fixes). On 36 harder ones
(larger, or in Ruby, PHP and .NET) it was fully right for 6, before the fixes that followed. Check what it writes.
[scan-scores.md](scores/scan-scores.md) has every project and what went wrong.

## up
`unbotch up` starts a project's parts from RUN.md (or from a scan when there's none), in every
language the README's table says yes to. For each part, one short line per step: check, install, setup,
build, test, run, ready.

- **Trust first.** The first time, and whenever RUN.md or a script its commands
  lead to changes (npm scripts and install hooks, shell scripts, makefiles), it
  shows every command and those scripts, and asks. The answer is kept in your config folder, never in the
  project. -y doesn't skip this.
- **Python.** Commands run in the active virtual environment, else the part's or the
  project's own (.venv, venv or env). When there's none, `pip install` gets a new .venv
  in the part's folder. uv, Poetry and Pipenv projects use the one their tool keeps.
- **Java.** On Windows `./mvnw` and `./gradlew` run as mvnw.cmd and gradlew.bat, and
  elsewhere a wrapper that isn't executable runs through sh. A Spring Boot part skips the
  separate build step, since running it builds it.
- **Ruby.** `bundle install` runs again when Gemfile.lock changes. Rails gets `db:prepare` as a
  setup step (`db:create db:migrate` before Rails 6). It runs `bin/rails server`, not `bin/dev`.
- **PHP.** Laravel gets `migrate` as a setup step, and `key:generate` only while .env has no
  APP_KEY: a second key would lock the app out of what the first one encrypted. Without a
  framework, PHP's own server runs public/index.php or index.php on port 8000.
- **Elixir.** `mix deps.get` runs again when mix.lock changes. Phoenix gets its `ecto.setup` alias, or
  `ecto.create` and `ecto.migrate`, as a setup step.
- **Dart, Scala, Swift, Clojure, Haskell, Zig, Perl, Lua, R.** They run with the language's own tool:
  `dart` or `flutter`, `sbt`, `swift`, `lein` or `clojure`, `stack` or `cabal`, `zig`, `morbo` or
  `plackup`, `love` or `lapis`, and `Rscript`. When it's missing, unbotch says where to get it.
- **.NET.** `dotnet restore`, then `dotnet run`, on the port in Properties/launchSettings.json.
  The databases come from the ConnectionStrings in appsettings.json and the project's packages;
  a container it starts gets the login from the connection string. SQL Server isn't started for
  you, since its image needs its licence accepted. An Aspire host stands for the projects it
  starts. `dotnet ef database update` is a setup step when the project has migrations and doesn't
  run them itself.
- **Tauri.** The page and src-tauri are one part, run with the project's Tauri dev script, or
  `npx tauri dev` when it only has the package. It needs Rust.
- **Checks.** Tools on PATH, ports free (and who holds them), two parts on one
  port, a missing .env when there's a .env.example (offered, never overwritten),
  and what each part needs (below). A busy
  port gets the same fixes as plain unbotch: another port if the code reads
  PORT or its framework takes one (Spring Boot, Django, Flask, uvicorn, Rails, Rack, Jekyll, Laravel, `php -S`), or stopping its owner. When another part points at the busy port,
  stopping the owner is offered first, and the move second, with a warning.
  These are always asked, even with -y. When none is taken, it says how to free the port, and
  the parts that wait for this one are skipped before their install and build. Values that both .env and
  .env.example leave empty are listed by name, and it waits for you to fill
  them in. A part whose check warned says `check  1 warning`, not `check ok`.
- **Failed steps.** A build or test that fails is explained like a failed run, from the folder it
  failed in. A failed install or build stops the part; a failed test only warns.
- **First-time setup.** Three things it can do for you, each asked first. A secret the app
  makes up for itself (JWT_SECRET, SESSION_SECRET, SECRET_KEY, NEXTAUTH_SECRET and the like)
  that .env and its example leave empty gets a random value, made on this computer and never
  shown. A key that comes from another company, like STRIPE_SECRET_KEY, is still yours to fill
  in. A config file that's missing and that git ignores is copied from its sample
  (database.yml.sample, config.example.json), never over a file. And several one-time setup
  steps are one question; after a no, each is asked by itself.
- **Needs.** Each part's needs, with their real ports: addresses in its .env
  (X_HOST and X_PORT pairs too), default addresses in its source, then its
  packages at the usual port. Remote hosts are listed apart. Compose files are
  read from the part's folder up to the project's, with ports worked out as
  Compose does (`${MONGO_PORT:-27017}`: your shell, then the .env beside the
  compose file, then the default). Where the app and compose disagree on a port,
  it says so before starting, naming both files and lines, and the .env line
  that fixes it. Remote hosts are tried once each (3 seconds): the name doesn't
  exist, no answer, or refused; a warning, never a stop. On Windows it warns
  when two programs hold a service's port (a local one on 127.0.0.1 and Docker on
  0.0.0.0), naming both.
- **Services.** For a local service that isn't answering, it offers, always
  asking, even with -y: the project's compose file (one question naming every
  service that will start: what the app needs, what those depend on, all the way
  down, and their one-time helpers; with a port variable for this run when a new
  container must be on another port); an installed Windows service (it shows the
  admin command, and waits); or a new container for MongoDB, PostgreSQL, MySQL,
  Redis (PostgreSQL from pgvector/pgvector when the project uses pgvector), RabbitMQ,
  Kafka (one KRaft node that tells clients the app's port),
  Elasticsearch (single node, security off), NATS (with JetStream), Meilisearch,
  Memcached, Mailpit, ClickHouse, Qdrant or S3 storage (versity/versitygw, since MinIO's
  images are gone from Docker Hub; with the app's own keys, and the buckets its .env names
  made in it), named unbotch-<project>-<service>, on 127.0.0.1 only, its
  data in a named volume labelled made-by=unbotch (Memcached and Mailpit keep
  none, so they get none), Mailpit's inbox on 8025 and RabbitMQ's management page
  on 15672 when those ports are free, login details from .env passed by name
  (never in a command line), and reused next time. It also starts SQL Server (only when the
  app logs in as sa with a password its image accepts; the question names Microsoft's licence),
  Cassandra, Neo4j, CouchDB, ArangoDB, SurrealDB, DynamoDB, InfluxDB, Typesense, Weaviate,
  Chroma, MQTT (Mosquitto, no login), Temporal, LocalStack, Vault, Consul, etcd, ZooKeeper and
  Gotenberg. A project with OpenSearch's client gets OpenSearch, and one whose migrations
  create the postgis or timescaledb extension gets a PostgreSQL that has it.
- **Extras.** A client for MQTT, Typesense, Weaviate, InfluxDB, etcd or ZooKeeper is listed as
  optional until an address in the settings or the code names a server: many apps have one only
  for notifications, search or metrics. Weaviate, Chroma, DynamoDB, SurrealDB and Gotenberg use
  ports many programs do (3000, 8000, 8080), so it takes the setting's name, like
  WEAVIATE_URL, to tell.
- **Existing containers.** Compose runs with `--no-recreate`: a container that
  exists is started as it is, never replaced. Before asking, unbotch looks at
  them. One that publishes another port than the app expects isn't started or
  replaced; unbotch says so and gives two ways on: use the container's port in
  the app (the .env line), or recreate it yourself (the line to add and the
  command), with a warning saying what isn't in a volume and would be lost. A
  container or volume with unbotch's name that unbotch didn't make is left
  alone, and so is its own container when the app now expects another port.
- **Docker commands in advice.** None can replace an existing container without
  the warning beside it. "Start it with" uses `docker compose up -d
  --no-recreate`; advice to change a compose port says when the container
  exists that the next `up` replaces it, with what would be lost and the way that
  keeps it (or warns that it may, when Docker can't be asked); a command the
  program suggests is passed on with what it can delete or replace. Ready means it accepts commands (a health check,
  mongosh ping, pg_isready, ...), or for others that its port answers; a
  one-time job must finish with 0. If Docker isn't running it says so and waits
  for Enter. At the end, or on Ctrl+C at any moment (while it waits for a service,
  or while docker compose is still working with only some started), it stops, by
  container id, exactly what this run started: not what was running before, and
  not what depends on it. Each start is recorded before Docker is asked to do it.
  The ready check asks on the port the compose file says the service listens on
  inside its container; a service started only because another depends on it
  isn't waited for. It never
  runs a command that removes a container, volume, network or image.
- **Steps.** Install only when the lock file changed since the last install.
  Setup steps are asked about once each. A build error stops that part; a test
  failure only warns, and tests that take over a minute are stopped, so that they
  don't hold the app back.
- **Running.** Each part runs as its own unbotch, so crashes are diagnosed as
  usual; output is labelled `server | `, and questions name their part. A part
  with `after` waits until the other part's port answers (up to 60 seconds). If
  one part fails, the others keep running (and it says so only when one is).
  A part that opens another port than the plan's is ready at the address its own
  output gives. When a part's port hasn't opened after 20 seconds of its program running, it
  says so once, with the part's last error line.
- **Parts without a port** count as ready once their own program has kept
  running for 3 seconds. For Go, time spent compiling (`go run`) doesn't count.
  For Node it can't tell a build from the program, because npm runs as node: a
  part run as `npm run build && node worker.js` counts as ready while it is
  still building, even if the build then fails. Give such a part a port, or move
  the build to a `- build: npm run build` line in RUN.md: a build there must
  succeed before the part runs, and the parts waiting for it don't start if it
  fails.
- **Stopping.** Ctrl+C stops every part and everything they started. If unbotch
  itself is killed, its programs stop too (a job object on Windows; elsewhere a
  pipe each child watches, plus Linux's parent-death signal).

`unbotch up api` starts one part; `unbotch up -n` prints the steps and runs nothing.

## services

The containers `unbotch up` made stay after it ends (stopped, with their data),
so the next run can use them again. `unbotch services` shows them, for every
project, from Docker's `made-by=unbotch` label:

    CONTAINER               IMAGE        STATE    ADDRESS         DATA IN
    unbotch-shop-memcached  memcached:1  exited   -               -
    unbotch-shop-redis      redis:7      running  127.0.0.1:6390  unbotch-shop-redis-data

- `unbotch services logs <name>` prints the last 50 lines of its log (`-n 200`
  for more).
- `unbotch services stop` stops every one that's running; `stop <name>...` only
  those. `unbotch services start <name>` starts one again, with its data.
- A name can be a part of the container's name, like `redis`, when it matches
  only one. When it matches more, nothing is done and the matches are listed.
- It never removes a container or a volume. It gives the `docker rm` and
  `docker volume rm` commands, and says the second deletes the data.

## report
`unbotch report` runs the program once, fixes nothing, and writes
unbotch-report.md: system, tool versions, command, error and diagnosis. Secrets
and personal details are taken out (.env values, tokens, passwords in URLs, your
name in paths). Read it before you share it. unbotch never sends it anywhere.

`--out file` writes the report somewhere else. It keeps the program's normal output too,
whatever the tool, since `go test` and `pytest` print their failures there.

In GitHub Actions, `unbotch report --github <command>` writes why the step failed to the
step's job summary (after anything earlier steps wrote) and prints one `::error` annotation,
on the line that broke when it's in the checkout. A step that passes adds nothing, and an
error unbotch doesn't recognise gets no annotation. The exit code is the command's own.
A shell step works too: in `bash -ec "cd web && npm ci && npm test"`, unbotch looks at each
command in turn, so the rules for `npm ci` still apply.

## --json
`unbotch --json <command>` is for scripts and coding agents. It runs the command and applies
no fix, like `-n`, and prints one JSON object on standard output. The program's own output isn't printed.

    {
      "unbotch": "0.11.0",
      "command": "node app.js",
      "result": "failed",
      "exit": 1,
      "diagnosis": {
        "confidence": "known",
        "cause": "it couldn't connect to 127.0.0.1:5432 (PostgreSQL's usual port)",
        "checked": ["I tried connecting too: refused, so no server is running there"],
        "try": ["start PostgreSQL, or point your app at the right address"]
      }
    }

- **result** is `passed`, `failed`, `listening` or `stopped`. A server that listens for 3 seconds
  has come up: unbotch stops it, gives its `ports` and exits 0. One that reports a problem and gets
  no further in 5 seconds is stopped too, and is `failed`. Commands that test, build or install are
  left to end by themselves. `stopped` means it was cut short: anything still running after 100
  seconds is stopped, and `note` says so. `--timeout 10m` before the command gives it longer.
- **confidence** is `known` (a rule knows this error), `likely`, or `unknown`: no rule knows it, and
  the cause only repeats the program's error. When it isn't `known`, `output_tail` has the last 40
  lines. `checked` is what was confirmed on this machine; it can be empty.
- To find the line of a crash in C or C++, or of a Go map race, unbotch runs the program again, as
  it does without `--json`.
- **fixes** are ones unbotch could make; it makes none here. `ask_first` is false only for a fix
  that changes a single run, and `apply` then says how to have unbotch make it.
- Values of secret-looking names in .env files and the environment, passwords in addresses, tokens
  and crashed variables' values are taken out. Paths and other settings stay, so read it before you
  post it anywhere; `unbotch report` is the one made for sharing.
- The exit code is the program's own (1 for a problem in a program that kept running).

`unbotch explain --json` gives `known`, the same `diagnosis`, and the error's `page`. A cause that
comes only from a page is `likely`. `unbotch doctor --json` is described below.

The [skill file](../skills/unbotch/SKILL.md) tells Claude Code, Cursor and other agents when to use these.

## doctor
`unbotch doctor` checks the machine itself, with no project needed, the way you'd check a
new laptop or a classroom computer. It only looks: it never installs, starts or stops
anything.

- **Tools:** git, Node.js and npm, Python with pip and venv, Java and javac, Go, and whether
  Docker is running. Each gets its version and where it is.
- **What it calls broken:** a tool that is installed but can't work. The python that is only
  Windows' Microsoft Store shortcut, Python without pip or venv (Debian and Ubuntu leave both
  out), java and javac from two different installs, JAVA_HOME pointing at a folder with no
  Java, npm missing beside Node, or a user that isn't allowed to use Docker.
- **What it warns about:** python3 with no python command, python being Python 2, two
  Pythons on PATH, a JRE without javac, Node older than 18, Docker installed but not running,
  and a tool installed in its usual folder (like C:\Program Files\nodejs or /usr/local/go/bin)
  that isn't on PATH.
- **PATH:** folders that have tools in them but aren't on PATH, so whatever was installed
  there seems to vanish: Go's bin (go install), npm's global folder (npm install -g), pip's
  user folder and ~/.local/bin, Homebrew's /opt/homebrew/bin, and ~/.cargo/bin.
- **Ports:** 3000, 5173, 5432, 8000 and 8080, and which program holds each one that's taken.

Each problem has its fix under it, for you to run. A tool that isn't installed isn't a
problem: you may not need it. It exits 1 when something installed is broken, and 0
otherwise. `unbotch doctor --json` prints the same as JSON, for scripts.

## explain
`unbotch explain` says what an error means when there's no program for unbotch to run: an
error from a tutorial, a CI log, or a friend's screenshot typed out. Give it the text in
any of three ways:

    unbotch explain "Error: listen EADDRINUSE: address already in use :::3000"
    npm run dev 2>&1 | unbotch explain
    unbotch explain build.log

With no argument and nothing piped in, it asks you to paste the error. It reads the end of a
long log, where the error is.

It uses the same rules as a real run, so the checks look at this machine and this folder:
run it in the project where the error happened when you can. When a rule knows a fix,
explain names it but doesn't apply it; run the command through unbotch to get it. When the
error has a page on the site, it links to it, and when no rule knows the error but a page
does, it gives the page's cause and fix. When nothing knows it, it says so and doesn't
guess. It exits 0 when it knew the error, 1 when it didn't, and 2 when there was no text.

## setup
**Experimental.** It has been tested on few machines, so read the commands it shows before you
answer, and expect its output to change.

`unbotch setup` reads what a project needs, compares it with this machine, and installs
what's missing through the system's package manager, after showing the exact commands and
asking. It only reads the project's files: nothing in the project runs, and the installs run
from your home folder, not from the project.

- **What it reads:** Node from package.json (and its `engines`), `.nvmrc` and `.node-version`;
  pnpm or Yarn from the lock file or `packageManager`; Python from requirements.txt,
  pyproject.toml (`requires-python`), Pipfile, `.python-version` and runtime.txt; Go from
  go.mod (`go` and `toolchain`); Java from pom.xml and build.gradle (the release they compile
  for), with Maven or Gradle when there's no mvnw or gradlew; Rust from Cargo.toml;
  `.tool-versions`; Docker from a compose file; and the databases the project connects to
  (PostgreSQL, MySQL, Redis, MongoDB), as `unbotch plan` finds them. A database a compose
  file runs needs Docker, not a database of its own, and so do RabbitMQ, Kafka and the other
  services `unbotch up` starts in a container.
- **What it compares with:** the versions `unbotch doctor` finds. Each need is ok, missing,
  old (older than the project asks for), other (a pin like `.nvmrc` that a newer version may
  not satisfy), broken (like Python without pip), or stopped (a database or Docker that's
  installed but not running).
- **How it installs:** with winget (or scoop) on Windows, Homebrew on macOS, and apt or dnf on
  Linux. It never downloads an installer itself. On Linux it uses sudo, says so first, and
  runs `apt-get update` before apt installs. Before an apt or dnf install of a version the
  project needs, it checks what apt or dnf would install, and when that's too old it says so
  instead of installing it.
- **What stays yours:** a pinned Node version (use a version manager like fnm or nvm),
  starting a database or Docker, anything the package manager has no package for (it names
  the site, and for databases the `docker run` line), and any agreement winget or an
  installer shows.

It asks once for all the commands. Answer no and it asks for each one. `--yes` (or `-y`)
installs without asking, except with sudo, which is always asked about, and `--dry-run` (or `-n`) only shows the commands. With nobody to
ask, it installs nothing. `unbotch setup ~/code` looks at every repository under a folder and
puts their needs together, the newest version each one asks for. It exits 0 when nothing is
missing or everything chosen installed, and 1 when something is still to do.

## Beginner mode
`--learn`, or `UNBOTCH_LEARN=1` in the environment, adds one plain line for each word in
unbotch's output that someone learning to code may not know yet: PATH, a port, localhost, a
process and its PID, a lockfile, dependencies, a peer dependency, a package manager, an npm
script, a venv, an environment variable, the JDK and the JRE, JAVA_HOME, a Go module, Docker,
sudo, line endings and certificates. Each word is explained once a run, under the diagnosis,
`doctor`, `explain` or `plan` output that used it, and under the line that used it in
`unbotch up`. Without it, the output is exactly as before.

    unbotch --learn npm start
    unbotch doctor --learn
    unbotch explain --learn "Error: listen EADDRINUSE: address already in use :::3000"

The words and their lines are in one place, `internal/learn/learn.go`, for anyone who wants
to add one.

## What it can't do
- Notice a wrong answer. If the program exits normally, unbotch stays quiet.
- Edit your source code. It never does.
- Recognise every error. When it doesn't know, it says so.

## Good to know
- It runs your program again after a fix, and sometimes once more to find a
  crash. Don't use it on something that charges cards.
- `-y` never installs anything by itself: it asks. A misspelled package name is a real way to
  get malware, and so is an install script.
- On Windows it checks ports without listening on the network, so Windows
  Firewall doesn't ask about it.
- On Windows, colours need a console that understands escape codes. unbotch
  switches them on; in the legacy console, which can't, it shows no colours.
  `NO_COLOR=1` turns them off anywhere.
- On Windows, after Ctrl+C, npm's batch file may ask "Terminate batch job
  (Y/N)?". Once your program has stopped, unbotch ends it for you, so nothing is
  left waiting.

## Build and test
    go build .
    go test -p 1 ./...

To include unbotch itself in a race-detector run (it needs a C compiler):

    UNBOTCH_TEST_RACE=1 go test -race -p 1 ./...

The Express + Vite test project installs packages from npm, so it runs only when
asked, and so does starting and stopping each test project 20 times:

    UNBOTCH_TEST_NODE=1 UNBOTCH_SOAK=20 go test -run TestProve ./...

Some tests run only in CI: real databases in real containers (the `services`
job, on Linux), and the break harness that scores unbotch on broken projects
(the `break` job, on Windows), since it answers unbotch's questions by itself.
The `real-projects` workflow tries `unbotch up` on public projects, run by hand
from GitHub's Actions tab.

New to the code? [how-it-works.md](how-it-works.md) walks through it.

## Adding a rule
See [CONTRIBUTING.md](../CONTRIBUTING.md): a step-by-step guide with a full example.

## How it looks

Colours match the website: orange for what to do next, mint for what was checked or is ready,
red for what failed, yellow for what needs a look, and sage for details. Normal text keeps the
terminal's own colour, so it reads on dark and light backgrounds. In `unbotch up` each part has
its own label colour, in RUN.md's order, and finished steps get a ✓ or ✕ (+ or x where those
can't show), so nothing rests on colour alone. A program's own output is never recoloured.

- Full colour where the terminal supports it, then 256, then 16 colours.
- No colour in a pipe or a file, in CI, with `NO_COLOR`, or for `TERM=dumb`. `unbotch report`
  never has any.
- `UNBOTCH_THEME=caddy` (the default), `basic` (the 16 classic colours) or `none`.
- Every colour reaches a contrast of 4.5:1 against the background. No shade does that on
  white and on the dark greys terminals use, so there are three sets: for a dark background,
  for a light one, and, when unbotch can't tell, one that reaches 4.5:1 on white and on black
  (on dark grey it's about 3.1 to 4.3:1). It knows the background when the terminal sets
  `COLORFGBG` (rxvt, Konsole, iTerm2 and others), or when you say: `UNBOTCH_BACKGROUND=dark`
  or `light`.
- `unbotch -v` and `-h` show Caddy, the robot from the website, only in a terminal. Piped,
  they print what they always have.

Screenshots, dark ones with `UNBOTCH_BACKGROUND=dark` and light ones with `light`: [error](screenshots/error-dark.png) ([light](screenshots/error-light.png)),
[fix](screenshots/fix-dark.png) ([light](screenshots/fix-light.png)),
[unbotch up](screenshots/up-dark.png) ([light](screenshots/up-light.png)),
[unbotch -v](screenshots/version-dark.png) ([light](screenshots/version-light.png)).
