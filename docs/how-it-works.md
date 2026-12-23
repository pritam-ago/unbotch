# How unbotch works

A walk through the code in the order it runs, for someone new to Go. Each Go idea
is explained the first time it shows up.

All the `.go` files in the top folder belong to one package, `package main`. In Go,
a package is a folder, and every file in it can use every other file's names
directly, as if they were one big file. So `diagnose.go` can call `readLines` from
`ui.go` without importing anything. Names starting with a capital letter (`Plan`,
`Fix`) would be visible to other packages; lowercase ones (`diagnose`, `tail`)
wouldn't. Here there are no other packages, so the difference is only a hint about
what matters.

## 1. main.go: the front door

`main()` is where every Go program starts. It reads the options (`-y`, `-n`), then
looks at the first word:

- `port`, `plan`, `init`, `report` each go to their own command;
- anything else is something to run. `resolve` (in detect.go) turns it into a
  `Target`, and `loop` runs it.

`loop` is the heart of unbotch: **run → diagnose → fix → run again**, at most 9
rounds. Each round:

1. `t.run()` runs the program and returns a `*Result` (exit code, last output).
2. If it worked, print what fixed it, if anything, and stop.
3. Otherwise `diagnose(t, r)` returns a `*Diagnosis`: the cause, facts it checked,
   advice, and possible `Fix`es.
4. Pick the first fix not tried yet. A `Safe` fix runs without asking under `-y`;
   any other is asked about with `ask`.
5. `fix.Apply()` changes the Target (a flag, an environment variable, a command)
   or runs something (`npm install`). Then go round again.

Go idea: **pointers**. `*Target` means "a pointer to a Target". Functions that
receive `t *Target` change the same Target the loop holds, so a fix that sets
`t.Cmd[0] = "g++"` is seen by the next run.

Go idea: **closures**. `Fix.Apply` is a `func() error` stored in a struct. Rules
build it on the spot, like `func() error { t.setEnv("PORT", "5001"); return nil }`,
and it remembers `t` from where it was made.

## 2. detect.go: what to run

`resolve` handles `NAME=value` arguments (so bash-style variables work on Windows),
a file (`app.py` → `python app.py`), or a command as given. With no arguments,
`detectProject` looks for go.mod, package.json, manage.py, Cargo.toml, pom.xml and
so on, and picks the usual command. It also finds the right Python (a `.venv` in
the folder first) and npm, yarn or pnpm from the lockfile.

## 3. run.go: running the program

`Target` is what we run; `Result` is what happened.

`exec` starts the program with Go's `os/exec`. Its output goes to your terminal as
usual, and a copy of stderr (and of stdout for npm, make and similar tools, which
print errors there) goes into a `tail`: a buffer that keeps the last 256-512 KB,
since errors are nearly always at the end.

For Python, `exec` also puts `hook.py` on PYTHONPATH as `sitecustomize`, a file
Python runs at startup. On a crash, the hook saves the local variables of the
crashing line to a JSON file, which is how unbotch can say "`i` was 7".

Go idea: **goroutines and channels**. `go func() { ... }()` runs a function at the
same time as the rest. `exec` starts two while the program runs: one for Ctrl+C,
one for the watcher (next section). A channel (`done := make(chan struct{})`) is
how they're told to stop: `close(done)` wakes everyone waiting on `<-done`.
`exec` then waits on `<-watched`, so nothing the watcher prints can appear after
the program's end.

Go idea: **mutex**. The watcher reads the `tail` while the program writes to it.
Two goroutines touching the same memory at once is a data race, so every access
takes `t.mu.Lock()` first. `go test -race` checks for races; see the README.

Go idea: **go:embed**. The line `//go:embed hook.py` above `var pyHook string`
puts hook.py's text into the program when it's built, so unbotch is a single file.

## 4. watch.go and live.go: while it runs

`watch` wakes up every second while the program runs:

- If new output says a setting is missing and `.env` has a value for it, it prints
  one hint (`envHint`).
- If the new lines match `liveTrigger` (nodemon crashes, failed builds, refused
  connections, database errors), it diagnoses them with `liveDiagnosis` and prints
  the result once per cause. With `-y` and a safe fix, it stops our own program
  (`stopTree`) and returns, so the loop can apply the fix and restart.
- When unbotch picked the command itself and stderr is a terminal, it reports the
  program's address (`ownPorts`) or that it's still quiet after 15 seconds.

`ownPorts` needs the program's whole process tree: `go run` starts the real program
as a child of `go`. That's `procTree`, which comes in two files: proctree_windows.go
and proctree_other.go.

Go idea: **build constraints**. A file ending in `_windows.go` is only compiled on
Windows. A file starting with the line `//go:build !windows` is compiled
everywhere else. Both define `procTree`, and exactly one of them is in each build.
The same goes for bind_windows.go and bind_other.go.

## 5. diagnose.go: the rules

A rule is a function with this shape:

    type rule func(t *Target, r *Result) *Diagnosis

It reads the output and returns a Diagnosis, or `nil` ("not mine"). `diagnose`
builds a list of rules (some for every language, then the language's own) and
returns the first answer. If none answers, it says "I don't recognise this error,
so I won't guess".

Rules check their guess on the machine before saying it. `refused` connects to the
address itself. `portRule` asks the system which process holds the port. The DNS
rule looks the name up again. That's what the `checked` lines in the output are.

`where` finds the line of your own code in a stack trace. `userFile` decides what
counts as yours: inside the current folder, not in node_modules or site-packages.

Go idea: **regular expressions**. Most rules use `find(pattern, text)`, which
returns the parts in `(...)` groups, or `nil`. Patterns are written in backticks
(`` `like this` ``), Go's raw strings, so backslashes don't need doubling.

## 6. languages.go and more_rules.go: rules per language

languages.go has the first rules for Python, Node, Go, Java, C and Rust. more_rules.go
adds groups: `nodeMore`, `dbRules`, `netRules`, `dockerRules`, `goMore`,
`pythonMore`, `javaMore`. Each `if` in them is one rule, written from real error
text that its test case in more_rules_test.go repeats.

## 7. probe.go, stop.go and bind_*.go: ports and processes

`explainPort` says why a port can't be opened: who holds it (`portOwner` reads
netstat, /proc or lsof), whether that's another copy of the same program
(`progNames`), Docker, a Windows service, or a range Windows reserved.
`describeOwner` turns that into advice and, when it's safe to ask, a fix that stops
the owner (`stopFix` in stop.go). The fix checks the owner again right before
stopping, and `cantStop` refuses system processes, unbotch itself and anything
that started unbotch.

`bindErr` tests whether a port is free. On Windows it reads the list of listening
ports and binds without listening, because listening on the network makes Windows
Firewall ask the user about unbotch.

## 8. ui.go: what you see

`Diagnosis` and `Fix` are defined here, and `print` turns a Diagnosis into the
`Why it failed:` block with the code snippet, `checked` and `try` lines.
Everything unbotch says goes to stderr, so your program's stdout can still be
piped.

## 9. report.go: unbotch report

`report` runs the program once without fixing anything, builds the text
(`reportText`) and passes it through `redact`, which takes out secrets and
personal details. See the comments on `redact` for the list.

## 10. plan.go and scan.go: unbotch plan and init

`scanProject` walks the project up to 3 folders deep and asks each detector
(`scanNode`, `scanGo`, `scanPython`, `scanJava`, `scanRust`, `scanC`) about each
folder. A detector returns the parts it found, or says the folder is a library.
Every guess is stored with where it came from (`p.guess("port", "server/.env PORT")`).
Then:

- `rootStartsAll` folds parts into a root script that starts them all;
- `linkParts` makes a frontend wait for its backend;
- each need gets a "when it fails" rule.

plan.go holds the `Plan` type, `RunMD` (writing RUN.md), `parseRunMD` (reading it
back, with line numbers in errors) and the `plan` and `init` commands. Nothing here
runs anything from the project: it only reads files.

## 11. Tests

Go idea: **tests**. Files ending in `_test.go` are only built by `go test`. Each
`func TestXxx(t *testing.T)` is a test; `t.Errorf` marks it failed and carries on,
and `t.Fatalf` stops it.

- `TestMain` in unbotch_test.go builds the real unbotch once. Most tests then run
  it on a small made-up project (`setup` writes the files into a temp folder) and
  check its output, like a user would see it.
- `cases` is a table of broken programs with what the output must and mustn't say.
- more_rules_test.go feeds real error text straight to `diagnose`.
- scan_test.go and scanfix_test.go scan made-up projects.
- Tests never depend on this machine. They use ports they just found free, and
  stop only processes they started themselves.
