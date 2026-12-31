# unbotch

Runs a project you just cloned. When it breaks, unbotch checks your machine, tells you why
in one line and fixes the setup. No LLM inside, nothing sent anywhere.

![unbotch up on a project with no .env: it offers to create one, installs both parts, starts the server, then the client](docs/demo.gif)

**[Website](https://unbotch.dev/)** · ![tests](https://github.com/pritam-ago/unbotch/actions/workflows/test.yml/badge.svg) · [![release](https://img.shields.io/github/v/release/pritam-ago/unbotch)](https://github.com/pritam-ago/unbotch/releases/latest)

When something breaks, it checks before it says why. Here another program holds the port
(real output, Windows):

    > unbotch node server.js
    Error: listen EADDRINUSE: address already in use 127.0.0.1:8000

    Why it failed: port 8000 is already in use
      checked  python.exe (PID 10640) is listening on it
      checked  your code reads the PORT variable (server.js:3)
      try      if you don't need it: taskkill /PID 10640 /F
    Fix: run on port 8001 instead
    Apply it and run again? [y/N] y

    Fixing: run on port 8001 instead
    > [PORT=8001] node server.js
    listening on 8001

## Try it in a minute

Install it on macOS or Linux with [Homebrew](https://brew.sh) or one line of shell
([Windows](#install) uses Scoop):

    brew install pritam-ago/tap/unbotch
    # or
    curl -fsSL https://raw.githubusercontent.com/pritam-ago/unbotch/main/install.sh | sh

Then run it on a project that's broken on purpose:

    git clone --depth 1 https://github.com/pritam-ago/unbotch
    cd unbotch/try-it/mern
    unbotch up

That one is an Express API and a Vite app with the `.env` missing and nothing installed.
[try-it](try-it/README.md) has a Python one too, and how to try a busy port.

## Why not just ask an AI?

For an error nobody has written a rule for, an AI agent will often do better. For the
everyday setup failures, unbotch is the quicker, safer first step:

| | unbotch | Pasting the error into a chatbot | An AI coding agent |
| --- | --- | --- | --- |
| Looks at your machine | Yes: who holds the port, which Python ran, what's installed | No, it guesses from the text | Yes, by running commands |
| Speed | Milliseconds, offline | Seconds, plus copy and paste | Tens of seconds |
| Your code leaves your machine | Never | Yes | Yes |
| Same error, same answer | Yes: rules, each with a test | Not always | Not always |
| Changes your code | Never | Suggests changes | Yes |

## What a run looks like

A folder with an Express `server/` and a Vite `client/`, no config, first run
(real output, Windows):

    > unbotch up
    unbotch up will run these commands (from a scan of this folder (there's no RUN.md), new or changed since you last said yes):
      client     install  npm install
      client     run      npm run dev
      server     install  npm install
      server     run      npm start
    Run them? [y/N] y
    client     wait     for server
    server     run      npm start
    server | api listening on 4000
    server     ready    http://localhost:4000
    client     run      npm run dev
    client |   VITE v5.4.21  ready in 362 ms
    client     ready    http://localhost:5173

    unbotch up: stopping every part
    unbotch up: everything stopped

The client waits: `vite.config.js` points at the server's port.

Some output is cut from the demos.

## Install

**Windows, with [Scoop](https://scoop.sh)** (the easiest way; it puts unbotch on your PATH and
checks the download's checksum):

    scoop bucket add unbotch https://github.com/pritam-ago/scoop-unbotch
    scoop install unbotch/unbotch

**macOS or Linux, with [Homebrew](https://brew.sh):**

    brew install pritam-ago/tap/unbotch

**macOS or Linux, without Homebrew** (installs to `~/.local/bin` after checking the download's
checksum; add `-s -- --global` after `sh` for `/usr/local/bin`):

    curl -fsSL https://raw.githubusercontent.com/pritam-ago/unbotch/main/install.sh | sh

To check `install.sh` itself before running it, download it and `SHA256SUMS` from the
latest release, verify the checksum, then run it. This catches a corrupted download, not a
tampered release, since the checksums are in the same release:

    curl -fsSLO https://github.com/pritam-ago/unbotch/releases/latest/download/install.sh
    curl -fsSLO https://github.com/pritam-ago/unbotch/releases/latest/download/SHA256SUMS
    grep ' install.sh$' SHA256SUMS | sha256sum -c - && sh install.sh

On macOS, where `sha256sum` is usually not installed:

    grep ' install.sh$' SHA256SUMS | shasum -a 256 -c - && sh install.sh

Or, on any system, no Go needed, pick the file for your computer:

| Your computer | Download |
| --- | --- |
| Windows (most PCs, Intel or AMD) | [windows-amd64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-windows-amd64.zip) |
| Windows on ARM (Snapdragon) | [windows-arm64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-windows-arm64.zip) |
| Mac with Apple chip (M1 or newer) | [darwin-arm64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-darwin-arm64.tar.gz) |
| Mac with Intel | [darwin-amd64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-darwin-amd64.tar.gz) |
| Linux (most PCs) | [linux-amd64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-linux-amd64.tar.gz) |
| Linux on ARM | [linux-arm64](https://github.com/pritam-ago/unbotch/releases/latest/download/unbotch-linux-arm64.tar.gz) |

It's a terminal tool, so don't double-click it: unpack it, open a terminal in
that folder and run it. The file isn't signed, so Windows may warn you and macOS
may block it. The steps for each system are below.

### Steps for each system

**Windows**, with the .zip:

1. Right-click the .zip and choose **Extract All**.
2. Open the new folder, then the `unbotch-v0.11.0-windows-amd64` folder inside it (`arm64` on ARM). Right-click an empty spot there and choose **Open in Terminal**.
3. Run `.\unbotch -v`. It answers `unbotch 0.11.0`.

To run it from any folder, paste this in the same terminal, then open a new one and run `unbotch -v`:

    mkdir ~\bin -Force; move unbotch.exe ~\bin
    [Environment]::SetEnvironmentVariable('Path', [Environment]::GetEnvironmentVariable('Path', 'User') + ";$HOME\bin", 'User')

Windows may warn you, because the file isn't signed.

**Mac**, with the .tar.gz:

1. Double-click the .tar.gz in Downloads. That only unpacks it (Safari may have done it already).
2. Open **Terminal**, type `cd` and a space, drag the new folder into the window and press Return.
3. Run `./unbotch -v`. It answers `unbotch 0.11.0`.

If macOS blocks it, because the file isn't signed: click Done. Open System Settings › Privacy &
Security, scroll down to Security and click **Open Anyway** (it's there for about an hour), then
enter your login password. Run `./unbotch -v` again and click **Open**.

To run it from any folder:

    sudo mkdir -p /usr/local/bin && sudo mv unbotch /usr/local/bin/

**Linux**, with the .tar.gz:

1. Right-click the .tar.gz and choose **Extract Here**, or run `tar -xzf unbotch-*.tar.gz`.
2. Open a terminal in the new folder, or `cd` into it.
3. Run `./unbotch -v`. It answers `unbotch 0.11.0`.

To run it from any folder:

    sudo mv unbotch /usr/local/bin/

**To check a download by hand**, run this in the folder with the download, then compare the hash it prints with the file's
line in [SHA256SUMS](https://github.com/pritam-ago/unbotch/releases/latest/download/SHA256SUMS). Capital letters don't matter.

| System | Command |
| --- | --- |
| Windows (PowerShell) | `Get-FileHash unbotch-*.zip` |
| Mac | `shasum -a 256 unbotch-*.tar.gz` |
| Linux | `sha256sum unbotch-*.tar.gz` |

**With Go 1.22 or newer**, one command builds and installs it:

    go install github.com/pritam-ago/unbotch@latest

Status: early. The latest release is 0.11.0: [release notes and checksums](https://github.com/pritam-ago/unbotch/releases/latest).

## Main commands

    unbotch [file or command]   run it; if it fails, diagnose, fix, run again
    unbotch up [part]           start every part of a project, in order
    unbotch plan                how to run this project, worked out from its files
    unbotch init                write that plan as RUN.md
    unbotch report app.py       write unbotch-report.md to share, secrets removed
    unbotch doctor              check this machine: runtimes, PATH, Docker, busy ports
    unbotch explain "error..."  what an error means, with no program to run
    unbotch setup [folder]      (experimental) install what a project needs, through your package manager

`-y` applies fixes that change only this run, like a port or a variable, without asking (installs still ask); `-n` only diagnoses. `--learn` is beginner mode: it
adds a plain line for each word that may be new, like PATH, a port or a lockfile.

## Use it with a coding agent

`unbotch --json <command>` runs a command, applies no fix, and prints the cause, the line,
what it checked and the fix as a few lines of JSON instead of the whole log. unbotch has no AI in
it: the agent uses it as a tool, and does the fixing under its own permission questions.

[skills/unbotch/SKILL.md](skills/unbotch/SKILL.md) tells the agent when to do that. Put that one
file in your project, or in your home folder for every project:

    .claude/skills/unbotch/SKILL.md     Claude Code, and Cursor reads it too
    .agents/skills/unbotch/SKILL.md     Cursor and other agents

## Use it in CI

The [unbotch GitHub Action](https://github.com/marketplace/actions/unbotch) runs a step, and
when it fails, writes why in the job summary and marks the line that broke. It needs no token
or permissions, and a step that passes adds nothing:

    - uses: pritam-ago/unbotch-action@v1
      with:
        run: npm test

It explains setup failures, like an out-of-date lock file or a missing environment variable,
not a failing test. It runs on Linux and macOS runners.

## What it fixes

Packages declared but not installed, a `.env` nothing loaded, a busy port, the
wrong Python, missing linker flags, steps like `npm rebuild`. Most of its fixes are for
Python, JavaScript, TypeScript, Go, Java, C and C++; for the other languages it mostly explains.

## What it covers

| Language | Diagnoses errors | `unbotch plan` reads | `unbotch up` starts |
| --- | --- | --- | --- |
| JavaScript, TypeScript | Yes, most rules | Next.js, Vite, Create React App, Express, NestJS, Fastify, Koa, Angular, Vue, Nuxt, Svelte, Gatsby; npm, yarn, pnpm, Bun | Yes |
| Go | Yes, most rules | Main packages and the services they use | Yes |
| Python | Yes | Django, FastAPI, Flask; pip, uv, Poetry, Pipenv | Yes |
| Java, Kotlin | Some | Maven, Gradle, Spring Boot, Ktor | Yes |
| C, C++ | Crashes, builds, missing libraries | CMake, Meson, autotools, make | Yes |
| Rust | Compile errors, a missing linker or OpenSSL, an old Rust | Cargo | Yes |
| Ruby | Bundler, Rails start-up, common crashes | Rails, Sinatra, Rack, Jekyll | Yes |
| PHP | Composer, Laravel start-up, missing extensions | Laravel, `public/index.php`, `index.php` | Yes |
| C#, F# (.NET) | Compile errors, NuGet, a missing SDK or runtime, start-up crashes | ASP.NET Core, Blazor, Aspire, console apps | Yes |
| Elixir | Mix and Hex, start-up settings, common crashes | Phoenix, umbrella projects, Mix apps | Yes |
| Dart, Flutter | pub, compile errors, common crashes | Flutter, Dart Frog, Shelf, Jaspr | Yes |
| Scala | sbt, compile errors, common crashes, Java's too | Play, http4s, sbt and Scala CLI apps | Yes |
| Swift | Package.swift, compile errors, common crashes | Vapor, Hummingbird, command-line tools | Yes |
| Clojure | Compile errors, a missing library, Java's crashes | Leiningen, deps.edn aliases, Ring | Yes |
| Haskell | Compile errors, common crashes | Stack, Cabal, Yesod | Yes |
| Zig | Compile errors, panics | build.zig's run and test steps | Yes |
| Perl | Missing modules, common crashes | Mojolicious, Dancer, PSGI apps | Yes |
| Lua | Missing modules, common crashes | LÖVE, Lapis | Yes |
| R | Missing packages, common errors | Shiny, Plumber, renv | Yes |
| Deno | Not yet | Not yet | Not yet |

Services `unbotch up` can start in a container of its own: MongoDB, PostgreSQL, MySQL, Redis,
RabbitMQ, Kafka, Elasticsearch, NATS, Meilisearch, Memcached, Mailpit (for mail), S3 storage,
ClickHouse, Qdrant, SQL Server, Cassandra, Neo4j, CouchDB, ArangoDB, SurrealDB, DynamoDB, InfluxDB,
OpenSearch, Typesense, Weaviate, Chroma, MQTT, Temporal, LocalStack, Vault, Consul, etcd, ZooKeeper
and Gotenberg. Anything else, from the project's compose file. Want one of the "not yet"s?
[Adding a language](docs/adding-a-language.md) lists the pieces, and the [issues labelled by language](https://github.com/pritam-ago/unbotch/issues?q=is%3Aopen+label%3Atracking)
say what's being worked on.

## What it explains

Crashes in your code, with the exact line, and setup problems it can't safely
fix, like a wrong database password or Docker not running. When no rule knows
an error, it shows the first error line, and what changed since the program last
worked (packages, tool versions, .env names, commits), as facts, not a guess.

How often is it right? On [100 common setup problems](docs/problems.md): of 62 its
rules were written for, 0.11.0 fixes or explains 61, and is wrong on none. 28 were held
back and scored before any rule was written for them: it fixed or explained only 10,
and was wrong 3 times. Ten of those get a better answer now, so that set no longer shows
how it does on problems it hasn't seen. Some problems were caused for real; most
replay the real error text, and "explained" means the answer had a word a right
answer needs, not that a person judged it.

## What it can't do

- Start a service without asking. `unbotch up`
  offers to start what a project needs: with the project's compose file, or a
  new container for one of the services above. The question names
  everything that will start, including what those depend on. Ctrl+C at any
  moment, even while they start, stops what it started.
- Replace or remove a container or volume. A container that exists but can't
  work as it is, like one on another port, is left alone, and unbotch says what
  you can do. A command it suggests that could replace one carries a warning
  saying what would be lost. When it ends, it stops what it started and nothing
  else.
- Run Deno parts with `unbotch up`, or a language that isn't in the table above.
- Always read a project right: on 30 public projects it had never seen, its plan
  was fully right for 13. With 30 projects, the true rate could be anywhere from
  27% to 61%. On 36 harder ones (10 larger, 10 in Ruby and PHP, 10 in
  .NET, 6 mixed) it was fully right for 6, before the fixes that followed.
- Notice a wrong answer, or recognise every error. It never edits your code.

## How it works

No LLM inside: plain rules, each with a test, then a check on your machine.
Nothing is sent anywhere. It asks before it installs anything.

## Did it help?

If unbotch got a project of yours running, a star on this repo helps other developers find
it. If it missed your error, [open an issue](https://github.com/pritam-ago/unbotch/issues/new/choose)
with the error text, and it can become a rule.

## Links

- [Reference](docs/reference.md): everything in detail
- [How it works](docs/how-it-works.md): a tour of the code
- [Scores](docs/scores/README.md): 30 plans and three runs on real projects, judged
- [Problems](docs/problems.md): 100 common setup problems and 30 found in real projects, and what unbotch does
- [Contributing](CONTRIBUTING.md): adding a rule
- [Changelog](CHANGELOG.md): what changed in each release
- [Security](SECURITY.md): reporting a problem privately
- [Code of conduct](CODE_OF_CONDUCT.md)
- License: MIT

Made by [Vikas Pritam (coldpacket)](https://www.vikaspritam.dev)
