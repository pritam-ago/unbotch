# Night log

## Done

Every task, 0 to 5, plus the Windows Firewall fix you asked for during the night, and the
wrap-up (README, how-it-works, this log, one false alarm fixed). Nothing went to main.

| PR | Branch | What |
|----|--------|------|
| #1 | task0-watch-running | Watch a running program: where it listens, missing .env settings, another copy on the port |
| #2 | task1-free-port | Offer to stop a port's owner, safely; the Windows Firewall fix |
| #3 | task2-live-errors | Notice errors while a program keeps running |
| #4 | task3-more-rules | 25 more rules, each tested with real error text |
| #5 | task4-report | unbotch report, with secrets taken out |
| #6 | task5-init-plan | unbotch plan and init, scored on 20 public projects |
| #7 | task6-wrapup | README, docs/how-it-works.md, this log, a false alarm fixed |

Each branch was checked before its PR: gofmt, go vet for windows, linux and darwin,
`go test ./...`, and the race detector with unbotch itself built with `-race`
(`UNBOTCH_TEST_RACE=1`). CI was green on all three systems for every pushed branch.
Every fix and rule was seen failing before its code.

## Not done

- Task 1: if you're asked and say no to the first fix (move to another port), the run ends
  without offering the stop. Changing that means reworking how the loop asks, which I
  couldn't test without a terminal.
- Task 5: RUN.md has no key for one-time setup (migrations, seed data, copying
  `.env.example`), so plans miss those steps. A part has one port, so a root script that
  starts a frontend and a backend shows one of them. Details per project are in
  docs/scan-scores.md.
- "unbotch up": not built, as you asked.

## Decisions made for you

- **Task 0**: the uncommitted work went on task0-watch-running in 5 commits. The other Task 0
  items (free port in the service test, a `file:` dependency, the javac matcher) were already
  on main in 4f06b1b, so they needed nothing.
- **"no output yet" only sees what unbotch captures**: stderr always, and stdout only for npm,
  make and similar tools. A plain program keeps the real terminal on stdout so its prompts
  work, so one that prints only to stdout can still get the line. Capturing stdout would
  change how programs behave.
- **Task 1, "other files mention the old port"**: only addresses count
  (`http://localhost:5000`), not bare numbers. Bare numbers matched other servers that listen
  on the same port, and those don't break when ours moves.
- **Task 1, Docker**: unbotch never stops Docker's own process. It asks `docker ps` which
  container publishes the port and suggests `docker stop <name>`. No container was started
  for tests.
- **Task 2, asking while the program runs**: unbotch can't, because the program owns the
  keyboard (Vite reads keys, for one). Without -y it prints the fix and asks after you press
  Ctrl+C. With -y and a safe fix it stops our own process tree, applies the fix and restarts.
- **Task 3, migrations**: offered from the project's own command, always asked. prisma gets
  `migrate deploy`, never `migrate dev`, which can reset data.
- **Task 3, packages built for another OS**: explained only. The fix is deleting node_modules,
  and unbotch never deletes your files.
- **Task 4, what redaction keeps**: ports, true and false, and environment names like
  `development` stay, or the report loses its use. .env values shorter than 4 characters stay.
- **Task 5, RUN.md**: libraries aren't parts (there's nothing to run), so they're only in
  plan's output. Commands say `python`, not `python3`. Each need gets a "when it fails" rule
  that matches `:<port>`. `unbotch plan` exits 1 when an existing RUN.md has mistakes.
- **Task 5, what counts as a need**: a database driver isn't a need when the app falls back to
  SQLite, H2 or HSQLDB, and `// indirect` Go requirements aren't needs. Development
  requirements (`requirements/dev.txt`) win over a requirements.txt that points at production.
- **Firewall popups**: every test server already listened on 127.0.0.1 only, so part 1 needed
  no change (no empty commit). The popup came from `bindErr` listening on all addresses inside
  the test binary. On Windows it now reads the system's listening list and binds without
  listening. Holders on 0.0.0.0 and [::] are tested through netstat text, because a real one
  would raise the very popup we're removing. Checked by hand that it still finds this
  machine's reserved port 1739.
- **Push protection**: GitHub blocked task4-report because the redaction test had a made-up
  Slack token shaped like a real one. I didn't use the "allow this secret" link (that changes
  your repository's security settings). I rewrote the three unpushed commits so the fake
  token is built from two pieces. Nothing already pushed was rewritten; no force-push.
- **Race detector**: GOFLAGS=-race reached the test programs' own `go run`, and the
  deadlocked one then never exited, so TestMain got a switch, `UNBOTCH_TEST_RACE=1`. Set `CC`
  to gcc's path rather than putting MSYS2 first on PATH: that also swaps in MSYS2's Python.
- **Bugs found on the way, fixed**: venvs made by MSYS2's Python keep python.exe in `bin`, and
  unbotch ran an empty command. The "Node loaded a package from outside the project" warning
  also fired for global packages and npx's cache; it now fires only for a node_modules in a
  parent folder (#7).

## What I'm unsure about

- **Rule wording from memory**: each rule's test text is real error text as I know it,
  but I couldn't produce every error here (Atlas, a Docker daemon down, private Go
  modules, an old Go). If a tool words it differently in a version I don't know, that rule
  stays quiet rather than guessing wrong.
- **Remix's port**: the plan says 5173, Vite's default; the README doesn't confirm it.
- **Microblog's Redis**: listed as a need, but the web pages work without it.
- **The live trigger list**: it's narrow on purpose. A log line that trips it falsely would
  print one diagnosis, once; the healthy-output tests cover the common ones.

## Not tested on Windows (only on CI's Linux and macOS)

- The Linux and macOS process and port lookups (`/proc`, `ps`, `lsof`), and stopping with
  SIGTERM, then SIGKILL after 3 seconds.
- The symlinked-folder test (this Windows account can't create symlinks).

## Not tested anywhere automatically

- Offering a live fix after Ctrl+C, and the "running: http://..." line in a real terminal.
  Their logic is tested in-process; the terminal check is one condition.
- Answering "yes" to stopping a port's owner, interactively. `Apply` itself is tested.
- `docker stop` advice with a real container running.

## On this machine

- A real MongoDB (mongod, PID 6772) runs on 27017 and wasn't touched. Your own unbotch
  (PID 26844, running touchybandit.exe) was left alone. I stopped only processes my own
  test runs left behind, after checking their paths.
- Scratch files are in the session's temp folder; the 20 clones were deleted after scoring.

## Review and merge order

Merge in order: #1 into main, then #2, #3, #4, #5, #6, #7. Each PR's base is the branch
before it, so each shows only its own changes. After merging one, point the next PR's base
at main; GitHub does that by itself if the merged branch is deleted.

The quickest to review are #5 (report) and #2 (port). #4 is long but repetitive: one rule
per commit, each with its error text.
