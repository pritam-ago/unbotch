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

    -y   apply safe fixes without asking
    -n   only diagnose

## What it fixes itself
- packages that are declared but not installed (pip into a .venv, npm, yarn, pnpm, go mod)
- a .env file that nothing loaded
- a busy port, if your code reads PORT
- the wrong Python, missing linker flags, C or Go files left out of the build

## What it explains, for you to fix
Crashes in your own code, with the exact line. For Python it also shows the
variables on that line. For C and C++ it rebuilds with memory checks (or uses
gdb) to find the line of a segfault. For Go map races it runs the race detector.

## What it can't do
- Notice a wrong answer. If the program exits normally, unbotch stays quiet.
- Edit your source code. It never does.
- Recognise every error. When it doesn't know, it says so.

## Good to know
- It runs your program again after a fix, and sometimes once more to find a
  crash. Don't use it on something that charges cards or runs migrations.
- `-y` never installs a package that isn't already in your project files,
  because misspelled package names are a real way to get malware.
- It never kills processes. It tells you the command.

## Build and test
    go build .
    go test

## Adding a rule
Rules live in `diagnose.go` (every language) and `languages.go`. A rule reads
the output and returns a Diagnosis, or nil if the error isn't its business. Add
a small broken program to `cases` in `unbotch_test.go` with it.

## License
MIT
