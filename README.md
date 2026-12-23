# unbotch

Runs your program. If it fails, unbotch works out why, checks the guess against
your actual machine, offers a fix, and runs the program again.

Everything is local: no LLM, no API, no telemetry. It only goes online when you
let it install a missing package.

![tests](https://github.com/pritam-ago/unbotch/actions/workflows/test.yml/badge.svg)

    > unbotch app.py
    KeyError: 'DATABASE_URL'

    Why it failed: the environment variable DATABASE_URL isn't set
      checked  DATABASE_URL is in your .env file, but nothing loaded that file

    Fix: load .env for this run
    Apply it and run again? [y/N] y

    connected to postgres://demo

**Status: early (0.1).** It handles common setup errors and crashes in Python,
JavaScript, Go, Java, C and C++, with basic Rust. Expect gaps, and please open an
issue with the error it missed.

## Install

    go install github.com/pritam-ago/unbotch@latest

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
[docs/scan-scores.md](docs/scan-scores.md) has every project and what went wrong.

## up
`unbotch up` starts a project's Node and Go parts from RUN.md (or from a scan when
there's none). For each part, one short line per step: check, install, setup,
build, test, run, ready.

- **Trust first.** The first time, and whenever RUN.md changes, it shows every
  command and asks. The answer is kept in your config folder, never in the
  project. -y doesn't skip this.
- **Checks.** Tools on PATH, ports free (and who holds them), two parts on one
  port, a missing .env when there's a .env.example (offered, never overwritten),
  databases answering (it says how to start one; it doesn't start it). A busy
  port gets the same fixes as plain unbotch: another port if the code reads
  PORT, or stopping its owner. When another part points at the busy port,
  stopping the owner is offered first, and the move second, with a warning.
  These are always asked, even with -y. Values that both .env and
  .env.example leave empty are listed by name, and it waits for you to fill
  them in. A part whose check warned says `check  1 warning`, not `check ok`.
- **Steps.** Install only when the lock file changed since the last install.
  Setup steps are asked about once each. A build error stops that part; a test
  failure only warns.
- **Running.** Each part runs as its own unbotch, so crashes are diagnosed as
  usual; output is labelled `server | `, and questions name their part. A part
  with `after` waits until the other part's port answers (up to 60 seconds). If
  one part fails, the others keep running (and it says so only when one is).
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
    go test ./...

To include unbotch itself in a race-detector run (it needs a C compiler):

    UNBOTCH_TEST_RACE=1 go test -race ./...

The Express + Vite test project installs packages from npm, so it runs only when
asked, and so does starting and stopping each test project 20 times:

    UNBOTCH_TEST_NODE=1 UNBOTCH_SOAK=20 go test -run TestProve ./...

New to the code? [docs/how-it-works.md](docs/how-it-works.md) walks through it.

## Adding a rule
Rules live in `diagnose.go` (every language), `languages.go` and `more_rules.go`.
A rule reads the output and returns a Diagnosis, or nil if the error isn't its
business. Add the real error text to `moreCases` in `more_rules_test.go`, or a
small broken program to `cases` in `unbotch_test.go`.

## License
MIT
