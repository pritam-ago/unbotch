# How unbotch works

A walk through the code in the order it runs, for someone new to Go. Each Go idea
is explained the first time it shows up.

The code is in packages. In Go, a package is a folder, and every file in it can use
every other file's names directly, as if they were one big file. main.go is alone in
the top folder; the rest is under `internal/`, which Go lets only unbotch import:

- **term**: what you see and answer in a terminal: colours, questions, the Windows console;
- **checks**: ports, processes, files and tools, and what a `Diagnosis` and a `Fix` are;
- **plan**: reading a project, what it needs, RUN.md, trust;
- **services**: starting and stopping databases;
- **rules**: reading errors, one file per language or tool;
- **run**: picking the command, running it, watching it, the fix loop, the report;
- **up**: unbotch up;
- **testkit**: what the tests share. It's never in the program.

Each one imports only packages above it in this list, never below, since Go doesn't allow
two packages to import each other. Names starting with a capital letter (`Diagnose`, `Fix`)
are visible to other packages; lowercase ones (`portRule`, `watch`) only inside their own.
From outside, the package's name comes first: rules.Diagnose, term.Say.

## 1. main.go: the front door

`main()` is where every Go program starts. It reads the options (`-y`, `-n`), then
looks at the first word:

- `port`, `plan`, `init`, `report` each go to their own command;
- anything else is something to run. `Resolve` (in run/detect.go) turns it into a
  `Target`, and `Loop` runs it.

`Loop` is the heart of unbotch: **run → diagnose → fix → run again**, at most 9
rounds. Each round:

1. `runOnce(t)` runs the program and returns a `*Result` (exit code, last output).
2. If it worked, print what fixed it, if anything, and stop.
3. Otherwise `rules.Diagnose(t, r)` returns a `*Diagnosis`: the cause, facts it checked,
   advice, and possible `Fix`es.
4. `ChooseFix` (in checks/diagnosis.go) picks a fix: under `-y` the first safe one; otherwise
   it asks about each in turn, and a no moves on to the next. It gives up when all
   are refused, or when nobody is there to answer.
5. `fix.Apply()` changes the Target (a flag, an environment variable, a command)
   or runs something (`npm install`). Then go round again.

Go idea: **pointers**. `*Target` means "a pointer to a Target". Functions that
receive `t *Target` change the same Target the loop holds, so a fix that sets
`t.Cmd[0] = "g++"` is seen by the next run.

Go idea: **closures**. `Fix.Apply` is a `func() error` stored in a struct. Rules
build it on the spot, like `func() error { t.setEnv("PORT", "5001"); return nil }`,
and it remembers `t` from where it was made.

## 2. run/detect.go: what to run

`Resolve` handles `NAME=value` arguments (so bash-style variables work on Windows),
a file (`app.py` → `python app.py`), or a command as given. With no arguments,
`detectProject` looks for go.mod, package.json, manage.py, Cargo.toml, pom.xml and
so on, and picks the usual command. It also finds the right Python (a `.venv` in
the folder first) and npm, yarn or pnpm from the lockfile.

## 3. run/run.go: running the program

`Target` is what we run; `Result` is what happened.

`execProgram` starts the program with Go's `os/exec`. Its output goes to your terminal as
usual, and a copy of stderr (and of stdout for npm, make and similar tools, which
print errors there) goes into a `Tail`: a buffer that keeps the last 256-512 KB,
since errors are nearly always at the end.

For Python, `execProgram` also puts `hook.py` on PYTHONPATH as `sitecustomize`, a file
Python runs at startup. On a crash, the hook saves the local variables of the
crashing line to a JSON file, which is how unbotch can say "`i` was 7".

Go idea: **goroutines and channels**. `go func() { ... }()` runs a function at the
same time as the rest. `execProgram` starts two while the program runs: one for Ctrl+C,
one for the watcher (next section). A channel (`done := make(chan struct{})`) is
how they're told to stop: `close(done)` wakes everyone waiting on `<-done`.
`execProgram` then waits on `<-watched`, so nothing the watcher prints can appear after
the program's end.

On Windows npm, pnpm and yarn are .cmd files. After Ctrl+C their cmd.exe asks
"Terminate batch job (Y/N)?", though the program has already stopped.
`endBatchQuestion` waits until nothing but cmd.exe is left of the program, then
ends it. It goes by what is still running, not by the question's words, which
depend on Windows' language.

Go idea: **mutex**. The watcher reads the `Tail` while the program writes to it.
Two goroutines touching the same memory at once is a data race, so every access
takes `t.mu.Lock()` first. `go test -race` checks for races; see [reference.md](reference.md#build-and-test).

Go idea: **go:embed**. The line `//go:embed hook.py` above `var pyHook string`
puts hook.py's text into the program when it's built, so unbotch is a single file.

## 4. run/watch.go and run/live.go: while it runs

`watch` wakes up every second while the program runs:

- If new output says a setting is missing and `.env` has a value for it, it prints
  one hint (`envHint`).
- If the new lines match `liveTrigger` (nodemon crashes, failed builds, refused
  connections, database errors), it diagnoses them with `liveDiagnosis` and prints
  the result once per cause. With `-y` and a safe fix, it stops our own program
  (`StopTree`) and returns, so the loop can apply the fix and restart.
- When unbotch picked the command itself and stderr is a terminal, it reports the
  program's address (`ownPorts`) or that it's still quiet after 15 seconds.

`ownPorts` needs the program's whole process tree: `go run` starts the real program
as a child of `go`. That's `ProcTree`, which comes in two files in checks: proctree_windows.go
and proctree_other.go.

Go idea: **build constraints**. A file ending in `_windows.go` is only compiled on
Windows. A file starting with the line `//go:build !windows` is compiled
everywhere else. Both define `ProcTree`, and exactly one of them is in each build.
The same goes for bind_windows.go and bind_other.go.

## 5. rules/diagnose.go: the rules

A rule is a function with this shape:

    type rule func(t *Target, r *Result) *Diagnosis

It reads the output and returns a Diagnosis, or `nil` ("not mine"). `Diagnose`
builds a list of rules (some for every language, then the language's own) and
returns the first answer. If none answers, it says "I don't recognise this error,
so I won't guess".

Rules check their guess on the machine before saying it. `refused` connects to the
address itself. `portRule` asks the system which process holds the port. The DNS
rule looks the name up again. That's what the `checked` lines in the output are.

`Where` finds the line of your own code in a stack trace. `UserFile` decides what
counts as yours: inside the current folder, not in node_modules or site-packages.

Go idea: **regular expressions**. Most rules use `checks.Find(pattern, text)`, which
returns the parts in `(...)` groups, or `nil`. Patterns are written in backticks
(`` `like this` ``), Go's raw strings, so backslashes don't need doubling.

Hundreds of patterns are asked about the same output, and one or two match. So a pattern here is a
`checks.Re` (checks/re.go), not Go's own `regexp.Regexp`. It works out which words every match must
have, looks for those first, and is only compiled when one is there. For a long output, `lowText` first
notes which three letters in a row it has: a word with others can't be in it, so that rule is
passed over without reading the output again. `Grep` does the same with your project's files.

**crash.go** decides which part of the output the rules read first. A program can print a
problem it copes with and then stop on another one. `ending` finds the crash Node, Python, Go,
Java or Rust printed as the program died, and `findCause` asks the rules about that. What came
before is only mentioned (`Earlier`). When there's no such crash, and another error follows the
one a rule knows, the diagnosis is marked `Likely`.

## 6. rules/python.go, node.go and the rest: rules per language

Each language has its own file: python.go, node.go, go.go, java.go, c.go and rust.go.
db.go, net.go and docker.go hold the rules for databases, the network and Docker, whatever
the language. Many files have two functions, like `pythonRules` and `pythonMore`: `Diagnose`
says in which order they're asked. Each `if` in them is one rule, written from real error
text that its test case in more_rules_test.go repeats.

## 7. checks/probe.go, stop.go and bind_*.go: ports and processes

`ExplainPort` says why a port can't be opened: who holds it (`portOwner` reads
netstat, /proc or lsof), whether that's another copy of the same program
(`progNames`), Docker, a Windows service, or a range Windows reserved.
`describeOwner` turns that into advice and, when it's safe to ask, a fix that stops
the owner (`stopFix` in stop.go). The fix checks the owner again right before
stopping, and `cantStop` refuses system processes, unbotch itself and anything
that started unbotch.

`bindErr` tests whether a port is free. On Windows it reads the list of listening
ports and binds without listening, because listening on the network makes Windows
Firewall ask the user about unbotch.

## 8. checks/diagnosis.go and term: what you see

`Diagnosis` and `Fix` are defined in checks/diagnosis.go, and `Print` turns a Diagnosis into the
`Why it failed:` block with the code snippet, `checked` and `try` lines.
Everything unbotch says goes to stderr, so your program's stdout can still be
piped.

The rest is in term. `IsTTY` (tty_windows.go, tty_other.go) says whether a file is a terminal, which
decides whether questions are asked and colours used. On Windows it asks
`GetConsoleMode`, which only works on a real console. Comparing with NUL, as on
Linux and macOS, doesn't work there: Go gives a console and NUL the same empty
file ID. `coloursWork` (color_windows.go) switches on escape codes in the console,
which a classic console window has off. If Windows refuses (the legacy console,
or Windows before 10), colours stay off.

## 9. run/report.go: unbotch report

`Report` runs the program once without fixing anything, builds the text
(`reportText`) and passes it through `redact`, which takes out secrets and
personal details. See the comments on `redact` for the list.

## 10. plan/plan.go and scan.go: unbotch plan and init

`ScanProject` walks the project up to 3 folders deep and asks each detector
(`scanNode`, `scanGo`, `scanPython`, `scanJava`, `scanRust`, `scanC`) about each
folder. A detector returns the parts it found, or says the folder is a library.
Every guess is stored with where it came from (`p.guess("port", "server/.env PORT")`).
Then:

- `rootStartsAll` folds parts into a root script that starts them all;
- `linkParts` makes a frontend wait for its backend;
- each need gets a "when it fails" rule.

A part's `Setup` holds one-time steps (from scripts, migrations folders, or commands in
the README's code blocks), and `Port` plus `MorePorts` its ports.

plan.go holds the `Plan` type, `RunMD` (writing RUN.md), `ParseRunMD` (reading it
back, with line numbers in errors) and the `plan` and `init` commands. Nothing here
runs anything from the project: it only reads files.

## 11. term/ask.go: questions

Every yes/no question goes through one small interface:

    type asker interface {
        Confirm(question string) Answer
        Wait(msg string) bool
    }

Go idea: **interfaces**. Any type with these methods is an `asker`. In real use
it's `Terminal`, which reads a line from your keyboard. When unbotch up runs a part,
it's `parentAsker`, which sends the question to unbotch up and reads the answer
back. Tests use a terminal fed from a string. The code that asks never knows which
it has.

## 12. unbotch up

In reading order:

- **up/up.go**: `UpCommand` loads the plan (`loadPlan`: RUN.md, or a scan), picks the
  parts, puts them in `after` order (`upOrder`), and prints the steps for `-n`.
- **plan/trust.go**: `AskTrust` shows the commands and asks; the answer is a line in
  `trusted.txt` in your config folder: the plan's SHA-256 hash and the folder.
- **Ready without a port**: `watchReady` waits for `programRunning`, a process in the
  part's tree that isn't unbotch, a shell or a Go build tool (`notTheProgram`,
  using `ProcTreeNames`), then 3 more seconds. This can't work for Node: npm and the
  build it runs are both `node`, so `npm run build && node worker.js` counts as
  ready while it builds. [reference.md](reference.md#up) says to add a port or a `build` line instead.
- **up/upcheck.go**: `checkPart`: tools, ports, .env, databases. A busy port goes to
  `fixBusyPort`, which offers another port (when `ReadsPort` finds the part reading
  PORT) and `stopFix`, asking each time even under -y. When `pointsAt` finds other
  parts' files or env lines naming the busy port, `stopFix` goes first, and the move
  second, with that warning. `emptyInBoth` lists
  .env values the user is meant to fill in; `term.Questions.Wait` waits for Enter.
  Each warning goes through `Warn`, so the summary line can count them.
  `HowToStart` reads the compose file to say how to start a database.
- **up/upsteps.go**: `preparePart`: install (only when `needsInstall` says the lock file
  changed), setup steps (asked once each), build, test. State lives in
  `marker` files in the config folder.
- **up/upmany.go**: `startParts` runs the parts. Each `running` part has two channels:
  `ready` closes when its port answers, `stopped` when it ends. A part with `after`
  waits on its dependency's channels with `select`, which waits on whichever
  happens first: ready, stopped, Ctrl+C, or 60 seconds. `pump` labels each output
  line and passes questions to the `broker`, whose mutex makes sure only one
  question is on screen at a time.
- **up/uprun.go**: `childUnbotch` builds the command that runs a part as its own
  unbotch; `stopChild` gives it 5 seconds after Ctrl+C, then ends its tree.
- **up/job_windows.go**, **up/job_other.go**, **up/pdeath_linux.go**: what makes the programs
  stop if unbotch up is killed. Go idea: `syscall.NewLazyDLL` calls a Windows
  function Go has no wrapper for, here `CreateJobObjectW`.

## 13. Services: what a part needs, and starting them

- **plan/needs.go**: `FindNeeds` gives a part's needs, each with its port and where it
  was found:
  - addresses in its .env (`addressesIn` skips any `user:pass@`; `X_HOST` and
    `X_PORT` pairs count);
  - default addresses in its source (`sourceAddresses`);
  - its packages, at the usual port, unless an address already places them.

  Remote hosts are kept apart. `ComposeFiles` finds compose files from a part's
  folder up to the root; `readCompose` reads their services, ports and
  depends_on, working out `${VAR:-default}` as Compose does (`expandVar`).
  `PortMismatches` names both files and lines when the app and compose disagree,
  and the .env line that fixes it.
- **checks/dualbind.go**: on Windows, `DoubleHeld` reads `netstat -ano` for a port held by
  two programs on different addresses.
- **services/remote.go**: `remoteState` tries a remote host once, within 3 seconds, and
  `dialState` words what went wrong.
- **services/services.go**: `planStarts` picks how to start each missing service: compose,
  a Windows service, or a new container (`containerLogin` reads login details from
  the .env line, to pass by name). `composeFor` picks the compose service that
  publishes the app's port; `fill` works out everything Compose will start with
  it (depends_on all the way down, and one-time helpers), all named in the
  question. Compose runs with `--no-recreate`.
- **services/servicesrun.go**: `StartServices` looks at what exists (`keepExisting`), asks,
  waits for Docker, starts, waits until each accepts commands (`waitReady`), tries
  the app's login on its own containers, and returns the container ids it
  started. An existing container on another port is left alone, and `cantUse`
  says what to do, with `keptOnRecreate` naming what a recreate would delete.
  `startContainer` won't touch a container or volume with its name that it
  didn't make (the made-by=unbotch label). `StopServices` stops those ids, and
  nothing else: `docker compose stop` would also stop what depends on them.
  `svcRun` records each start before Docker is asked; `startParts` catches Ctrl+C
  from the start, and during setup `Interrupt` waits for a start under way, ends
  the waits, and stops what was recorded. `existingContainer` lets the advice
  (`HowToStart`, `replacedByPortChange`, `dockerCost`) say when a command would
  replace a container that exists.

## 14. When it runs, and when no rule knows

- **run/watch.go**: `triggerWindows` explains each new error line on its own, so a
  second error isn't hidden behind the first.
- **rules/advice.go**: `programSuggests` finds commands the program itself tells you to
  run, from tools a project uses only.
- **rules/patterns.go**: `patternRules` explains families of problems worded many ways
  (can't reach the database, SRV lookups, ES modules, Windows npm scripts, ...).
- **run/lastgood.go**: after a run that works, `recordGood` keeps a snapshot in the
  config folder; `diagnoseWithChanges` adds, when no rule knows an error, the
  first error line and `changesSince` that run.

## 15. Tests

Go idea: **tests**. Files ending in `_test.go` are only built by `go test`. Each
`func TestXxx(t *testing.T)` is a test; `t.Errorf` marks it failed and carries on,
and `t.Fatalf` stops it.

- `testkit.Main`, called by every package's `TestMain`, puts a stand-in docker that always
  fails first on PATH, so no test reaches a real Docker. docker_hidden_test.go fails if a
  package leaves it out. `testkit.Bin` builds the real unbotch once per package. Many tests
  run it on a small made-up project (`testkit.Setup` writes the files into a temp folder) and
  check its output, like a user would see it.
- `cases` is a table of broken programs with what the output must and mustn't say.
- more_rules_test.go feeds real error text straight to `Diagnose`.
- scan_test.go and scanfix_test.go scan made-up projects.
- loop_test.go answers questions through a terminal reading a string, and gives the
  loop a fake `Runner`, so it can be tested without running programs.
- prove_test.go starts the two projects in `testdata/` with unbotch up, in the
  situations that go wrong, and checks that nothing is left behind after each stop.
- console_windows_test.go and console_ctrlc_windows_test.go run unbotch in a real
  Windows console: a pseudo console (`CreatePseudoConsole`, in
  conpty_windows_test.go), answered by typing, Ctrl+C included. They check every
  question with yes and no, colours (also with escape codes off, as in a classic
  window), and Ctrl+C with npm and pnpm.
- needs_test.go and services*_test.go use made-up projects and a fake docker
  (internal/testkit/testdata/fakedocker) that logs every call. realservices_linux_test.go runs real
  databases, and a made-up project with a compose file, only in CI on Linux.
- break_test.go breaks one thing per case and scores unbotch: FIXED, EXPLAINED,
  DOESN'T KNOW or WRONG. It runs only in CI, since it answers questions itself.
- Tests never depend on this machine. They use ports they just found free, and
  stop only processes they started themselves.
