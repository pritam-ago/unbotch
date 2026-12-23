# unbotch

Runs your project; when it fails, unbotch works out why, checks the guess on your
machine, offers a fix and runs it again.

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
    server     check    ok
    client     check    ok
    server     install  npm install  (not installed by unbotch up yet)
    client     install  npm install  (not installed by unbotch up yet)
    client     wait     for server
    server     run      npm start
    server | api listening on 4000
    server     ready    http://localhost:4000
    client     run      npm run dev
    client |   VITE v5.4.21  ready in 362 ms
    client     ready    http://localhost:5173

    unbotch up: stopping every part
    unbotch up: everything stopped

It started the client after the server because `vite.config.js` points at
port 4000. Some npm and Vite output is cut.

## Install

    go install github.com/pritam-ago/unbotch@latest

You need Go 1.22 or newer. Status: early (0.4.0).

## Main commands

    unbotch [file or command]   run it; if it fails, diagnose, fix, run again
    unbotch up [part]           start every Node and Go part of a project, in order
    unbotch plan                how to run this project, worked out from its files
    unbotch init                write that plan as RUN.md
    unbotch report app.py       write unbotch-report.md to share, secrets removed

`-y` applies safe fixes without asking; `-n` only diagnoses.

## What it fixes

Packages declared but not installed, a `.env` nothing loaded, a busy port
(another port if your code reads PORT, or stopping its owner after asking), the
wrong Python, missing linker flags, and steps like `npm rebuild`. For Python,
JavaScript, TypeScript, Go, Java, C, C++ and basic Rust.

## What it explains

Crashes in your code, with the exact line, and setup problems it can't safely
fix: database passwords, DNS, certificates, Docker not running, Java versions.

## What it can't do

- Start databases. It checks whether they answer and says how to start one.
- Run parts that aren't Node or Go with `unbotch up`.
- Always read a project right. On 30 public projects it had never seen, its plan
  was fully right for 13. Check what it writes.
- Notice a wrong answer, or recognise every error. It never edits your code.

## How it works

No LLM inside: hand-written rules, each with a test, then a check on your
machine. Nothing is sent anywhere; it goes online only to install packages your
project lists.

It was built with help from Claude Code.

## Links

- [Reference](docs/reference.md): everything in detail
- [How it works](docs/how-it-works.md): a tour of the code
- [Scores](docs/scan-scores.md): the 30 plans, judged
- [Contributing](CONTRIBUTING.md): adding a rule
- [Build logs](docs/dev/)
- License: MIT
