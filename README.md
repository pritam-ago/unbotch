# unbotch

Runs your project; when it fails, unbotch works out why, checks the guess on your
machine, offers a fix and runs it again.

**[Website](https://pritam-ago.github.io/unbotch/)**

![tests](https://github.com/pritam-ago/unbotch/actions/workflows/test.yml/badge.svg)

## Demo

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

Something broken: another program holds the port.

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

Some output is cut from both demos.

## Install

**Windows, with [Scoop](https://scoop.sh)** (the easiest way; it puts unbotch on your PATH and
checks the download's checksum):

    scoop bucket add unbotch https://github.com/pritam-ago/scoop-unbotch
    scoop install unbotch/unbotch

Or, on any system, no Go needed, pick the file for your computer:

| Your computer | Download |
| --- | --- |
| Windows (most PCs, Intel or AMD) | [windows-amd64](https://github.com/pritam-ago/unbotch/releases/download/v0.4.0/unbotch-v0.4.0-windows-amd64.zip) |
| Windows on ARM (Snapdragon) | [windows-arm64](https://github.com/pritam-ago/unbotch/releases/download/v0.4.0/unbotch-v0.4.0-windows-arm64.zip) |
| Mac with Apple chip (M1 or newer) | [darwin-arm64](https://github.com/pritam-ago/unbotch/releases/download/v0.4.0/unbotch-v0.4.0-darwin-arm64.tar.gz) |
| Mac with Intel | [darwin-amd64](https://github.com/pritam-ago/unbotch/releases/download/v0.4.0/unbotch-v0.4.0-darwin-amd64.tar.gz) |
| Linux (most PCs) | [linux-amd64](https://github.com/pritam-ago/unbotch/releases/download/v0.4.0/unbotch-v0.4.0-linux-amd64.tar.gz) |
| Linux on ARM | [linux-arm64](https://github.com/pritam-ago/unbotch/releases/download/v0.4.0/unbotch-v0.4.0-linux-arm64.tar.gz) |

It's a terminal tool, so don't double-click it: unpack it, open a terminal in
that folder and run `.\unbotch -v` (Windows) or `./unbotch -v`. The file isn't
signed, so Windows may warn you and macOS may block it. The
[website](https://pritam-ago.github.io/unbotch/#install) has the steps for each
system, and how to put it on your PATH.

Or with Go 1.22+:

    go install github.com/pritam-ago/unbotch@latest

Status: early. The latest release is 0.4.0. **Try the 0.6.0 beta**, with services
started by `unbotch up`: [release notes and files](https://github.com/pritam-ago/unbotch/releases/tag/v0.6.0-beta.1),
`scoop install unbotch/unbotch-beta` (after `scoop uninstall unbotch`), or
`go install github.com/pritam-ago/unbotch@v0.6.0-beta.1`.

## Main commands

    unbotch [file or command]   run it; if it fails, diagnose, fix, run again
    unbotch up [part]           start every Node and Go part of a project, in order
    unbotch plan                how to run this project, worked out from its files
    unbotch init                write that plan as RUN.md
    unbotch report app.py       write unbotch-report.md to share, secrets removed

`-y` applies safe fixes without asking; `-n` only diagnoses.

## What it fixes

Packages declared but not installed, a `.env` nothing loaded, a busy port, the
wrong Python, missing linker flags, steps like `npm rebuild`. For Python,
JavaScript, TypeScript, Go, Java, C, C++ and basic Rust.

## What it explains

Crashes in your code, with the exact line, and setup problems it can't safely
fix, like a wrong database password or Docker not running. When no rule knows
an error, it shows the first error line, and what changed since the program last
worked (packages, tool versions, .env names, commits), as facts, not a guess.

How often is it right? On [100 common setup problems](docs/problems.md), broken
on purpose: of 62 it worked on, it fixed or explained 51, and was wrong once. Of
28 it never saw, it fixed or explained only 10, and was wrong 3 times.

## What it can't do

- Start a service without asking. `unbotch up` (on main, not released yet)
  offers to start what a project needs: with the project's compose file, or a
  new container for MongoDB, PostgreSQL, MySQL or Redis. The question names
  everything that will start, including what those depend on. Ctrl+C at any
  moment, even while they start, stops what it started.
- Replace or remove a container or volume. A container that exists but can't
  work as it is, like one on another port, is left alone, and unbotch says what
  you can do. A command it suggests that could replace one carries a warning
  saying what would be lost. When it ends, it stops what it started and nothing
  else.
- Run parts that aren't Node or Go with `unbotch up`.
- Always read a project right: on 30 public projects it had never seen, its plan
  was fully right for 13.
- Notice a wrong answer, or recognise every error. It never edits your code.

## How it works

No LLM inside: plain rules, each with a test, then a check on your machine.
Nothing is sent anywhere. It installs packages your project already lists, and
asks before installing anything else.

Idea, design and real-world testing by @pritam-ago. Much of the code was written
with Claude Code.

## Links

- [Reference](docs/reference.md): everything in detail
- [How it works](docs/how-it-works.md): a tour of the code
- [Scores](docs/scores/README.md): 30 plans and three runs on real projects, judged
- [Problems](docs/problems.md): 100 common setup problems, and what unbotch does
- [Contributing](CONTRIBUTING.md): adding a rule
- License: MIT
