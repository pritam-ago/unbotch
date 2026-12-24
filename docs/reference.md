# unbotch reference

Everything unbotch does, in detail. The [README](../README.md) is the short version.

## Use

    unbotch                     detect the project in this folder and run it
    unbotch app.py              one file: .py .js .ts .go .java .c .cpp .rs
    unbotch npm run dev         any command
    unbotch PORT=3000 go run .  bash-style variables, on Windows too
    unbotch port 8080           what is blocking this port?
    unbotch plan [folder]       how to run this project, worked out from its files
    unbotch init [folder]       write that as RUN.md
    unbotch up [part]           start the project's Node and Go parts, in order
    unbotch report app.py       run it once and write unbotch-report.md to share

    -y   apply safe fixes without asking
    -n   only diagnose

## What it fixes itself
- packages that are declared but not installed (pip into a .venv, npm, yarn, pnpm, go mod)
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
- Anything that downloads or changes more than this run.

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
with Windows line endings. A command the program itself suggests (like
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
A part run by a dev server (vite, next dev, nodemon, tsx watch and the like)
gets no build step, since the server builds as it goes; a part that runs built
files (next start, node dist/...) keeps it.

How good are the guesses? On 30 public projects it had never seen, a plan was
fully right for 13 (7 of 20, then 6 of 10 after fixes). Check what it writes.
[scan-scores.md](scores/scan-scores.md) has every project and what went wrong.

## up
`unbotch up` starts a project's Node and Go parts from RUN.md (or from a scan when
there's none). For each part, one short line per step: check, install, setup,
build, test, run, ready.

- **Trust first.** The first time, and whenever RUN.md changes, it shows every
  command and asks. The answer is kept in your config folder, never in the
  project. -y doesn't skip this.
- **Checks.** Tools on PATH, ports free (and who holds them), two parts on one
  port, a missing .env when there's a .env.example (offered, never overwritten),
  and what each part needs (below). A busy
  port gets the same fixes as plain unbotch: another port if the code reads
  PORT, or stopping its owner. When another part points at the busy port,
  stopping the owner is offered first, and the move second, with a warning.
  These are always asked, even with -y. Values that both .env and
  .env.example leave empty are listed by name, and it waits for you to fill
  them in. A part whose check warned says `check  1 warning`, not `check ok`.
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
  admin command, and waits); or a new container for MongoDB, PostgreSQL, MySQL or
  Redis, named unbotch-<project>-<service>, on 127.0.0.1 only, its data in a
  named volume labelled made-by=unbotch, login details from .env passed by name
  (never in a command line), and reused next time.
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
  failure only warns.
- **Running.** Each part runs as its own unbotch, so crashes are diagnosed as
  usual; output is labelled `server | `, and questions name their part. A part
  with `after` waits until the other part's port answers (up to 60 seconds). If
  one part fails, the others keep running (and it says so only when one is).
  When a part's port hasn't opened after 20 seconds of its program running, it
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

## report
`unbotch report` runs the program once, fixes nothing, and writes
unbotch-report.md: system, tool versions, command, error and diagnosis. Secrets
and personal details are taken out (.env values, tokens, passwords in URLs, your
name in paths). Read it before you share it. unbotch never sends it anywhere.

## What it can't do
- Notice a wrong answer. If the program exits normally, unbotch stays quiet.
- Edit your source code. It never does.
- Recognise every error. When it doesn't know, it says so.

## Good to know
- It runs your program again after a fix, and sometimes once more to find a
  crash. Don't use it on something that charges cards.
- `-y` never installs a package that isn't already in your project files,
  because misspelled package names are a real way to get malware.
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
