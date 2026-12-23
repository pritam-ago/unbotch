# Night log 2

*A log written by Claude Code at the end of an overnight working session, kept as a record of
how unbotch was built and what was decided. Details about the machine and its owner are taken out.*

## Results

All four tasks are done, in six stacked PRs on top of last night's #7. Nothing went to main.

| PR | Branch | What |
|----|--------|------|
| #8 | task7-loose-ends | The next fix after a no; questions behind an interface; RUN.md setup steps and several ports |
| #9 | task8-honest-score | Scores on 30 unseen projects, and 17 general fixes in between |
| #10 | task9-up-one | unbotch up for one part |
| #11 | task9-up-many | unbotch up for several parts |
| #12 | task10-prove-it | Two test projects, six scenarios, 20 starts and stops each |
| #13 | task11-wrapup | README, how-it-works, this log |

Merge in that order, after last night's #1 to #7.

- **20 starts and stops on Windows**: the Go project with 3 services, 20 of 20 clean; the
  Express + Vite project, 20 of 20 clean. "Clean" means every part was ready, and after
  the stop no process from its tree and no port was left. A system-wide search afterwards
  found no stray node, esbuild, go or test processes.
- **Six scenarios** (clean start, port in use, missing .env, crash during start, slow
  dependency, two parts on one port) pass on Windows, Linux and macOS in CI.
- **Killing unbotch up** leaves nothing behind on all three systems. With the Windows job
  object switched off, the same test finds three processes and the port left over, so the
  test does check what it claims to.
- **Checks**: every branch passed gofmt, go vet for windows, linux and darwin, `go test ./...`
  and the race detector locally, and CI on all three systems.

## Unseen scores

The plans unbotch writes, judged against each project's README, with the rule decided
before scanning. Details in docs/scan-scores.md.

- **Set A**, 20 new projects, before any fix for them: **7 of 20** fully right.
- **Set B**, 10 more, scanned once, no fixes after: **6 of 10** fully right.

That passes the gate (5 of 10), with one judgement. Creating a `.env` file counts as
configuration, not a setup step: Task 7's definition of setup is migrations and seed
data, and set A was judged the same way. If a README's "create .env" counted as setup, set
B would be **4 of 10**, under the gate, and unbotch up wouldn't have been started. It's a
judgement call, so it's stated here.

For comparison, the seen set (the projects last night's fixes were made for) was 13 of 20.

## What isn't tested

- **Questions typed at a real terminal** during unbotch up: the asker, the broker and the
  parent protocol are tested with text in place of a keyboard, not with a person.
- **The Express + Vite test and the soak** run only when asked (`UNBOTCH_TEST_NODE=1`,
  `UNBOTCH_SOAK=20`), because they download from npm and take minutes. I ran them on Windows
  only; on Linux and macOS, CI runs the six Go scenarios.
- **Databases**: unbotch up only checks whether they answer, and the "how to start it" text
  is tested for a compose file and its absence. No real database was started (as asked).
- **32-bit Windows**: the job object's settings are laid out for 64-bit.
- **A part that isn't Node or Go** is skipped with a note; nothing more.
- **A Node part without a port that builds before it runs** (`npm run build && node
  worker.js`) counts as ready while it builds: npm and the build are both `node`, and
  there's no reliable way to tell them apart. An experiment, a 2-second build that then
  fails, counted as ready after 611 ms and again after 684 ms. The README says to give
  such a part a port or a `build` line; a test shows a failed `build` line stops the part
  and the parts waiting for it.

## Decisions

### Task 7
- Saying no to a fix offers the next one. The end of input (no terminal, or stdin closed)
  stops asking at once, since nobody is there to say yes to the next. A refused fix isn't
  offered again in later rounds.
- The earlier "setup script" fix glued `npm run setup` onto the install line. It's a setup
  step now, and that fixture test checks the setup key.
- A root script that starts other parts takes their ports (proshop: 5000, 3000), so that
  fixture test now expects both, which is stricter.
- `Port` stays the main port and `MorePorts` holds the rest, so the scanner and old RUN.md
  files work unchanged.

### Task 8
- The `.env` judgement above.
- Not fixed, on purpose: telling a guide's starting copy from its finished one
  (gs-rest-service's initial and complete) would need folder-name rules close to
  special-casing. unbotch up's "two parts on one port" check catches it at run time.
- Projects swapped before scanning, without looking inside:
  - helloflask/bluelog (gone) for greyli/bluelog;
  - square/okhttp (resolves to another owner) for apache/commons-lang;
  - saleor/saleor (very large) for taigaio/taiga-back;
  - vercel/ai-chatbot for vercel/chatbot (renamed);
  - pocketbase (archived, very large) for benbjohnson/wtf.
- A README setup reader I added picked up a folder-tree drawing, and `make migrate-down` and
  `migrate-reset`, on the rescan of set A. Fixed, with a test, before set B: only
  command-shaped lines, never ones that undo, reset, drop or create migrations.
- One unpushed commit got an empty message (an encoding error while printing it). I amended
  its message before pushing, and the commit script now refuses empty messages.

### Task 9
- `after` waits up to 60 seconds for the other part's port. Then it says what it waits for
  and starts anyway, since a slow dependency is more likely than a broken one. If the other
  part stopped, the part isn't started.
- A part without a port counts as ready once it has kept running for 3 seconds. A test
  caught that it used to count as ready at once, so a dependent started before it crashed.
- Trust covers RUN.md, or the scanned plan's text when there's no RUN.md. `-n` needs no
  trust, since it runs nothing. Install and setup state live in the config folder too.
- Install, setup, build and test run one part at a time, so their output stays readable; the
  parts then run together.
- The program a part runs gets no stdin: stdin carries the answers to its questions.
- If unbotch up is killed: on Windows it puts itself in a job object; on Linux and macOS each
  child unbotch watches a pipe from unbotch up (fd 3), plus the parent-death signal on Linux.
- Proving the kill test, I switched the job object off and the test hung on output pipes
  held by the leftovers. I stopped that run and the three processes it left (all from that
  run, checked by path). The tests now remember their whole tree and stop exactly those PIDs,
  and have a time limit on their wait.

### Task 10
- The Express + Vite test and the 20-times soak are opt-in, so CI stays fast and offline.
- `UNBOTCH_WAIT_LIMIT` shortens the 60-second wait, for tests.
- The scenario tests were written after unbotch up, so they check behaviour that already
  existed. Two failed first because of mistakes in the tests (label padding, reading the
  output too early), not in unbotch. The `env` gap they exposed was fixed test-first.

### Task 12 (follow-up fixes): the test that failed once
- **Which tests.** A full run after the six fixes failed once. Two more verbose full runs
  found it: TestUpSamePortAndFailedDependency and TestUpOthersKeepRunningOnlyIfTrue both
  failed in the same run (run 1).
- **Why. The cause was in unbotch, not the tests.** A part without a port counted as ready
  3 seconds after unbotch started it. With `go run`, compiling is part of that time. Under
  the full suite's load the build took over 3 seconds, so a program that crashed as soon as
  it ran had already counted as ready, and the part waiting for it started. The logs show
  `app run` after `db run` and before `db stopped`. A user on a slow machine or with a cold
  build cache would see the same thing.
- **Fix.** The 3 seconds now start when the part's own program runs: a process in its tree
  that isn't unbotch, a shell or a Go build tool. TestPortlessReadyNotWhileBuilding
  reproduces the failure without depending on load: a stand-in `go` process stays alive
  past the ready time, then fails. It failed before the fix and passes after.
- **Counts, after the fix:**
  - alone: 0 failures in 50 runs;
  - beside the full suite: 0 failures in 20 runs;
  - the full suite: 8 passes, 0 failures (6 in a loop stopped by low memory, 2 beside the
    20 runs).
- **My own mistake.** My first script for the 20 runs ran from the wrong folder, so those
  runs never started. Its suite loop never stopped, and the system ended it for low memory.
  Its 20 "failures" are not counted above. I fixed the script and ran the 20 again.

## 10 things to try by hand

Set up the Go test project once, in PowerShell, from the repo folder with task11-wrapup
checked out (main doesn't have unbotch up until these PRs are merged):

    $p = "$env:TEMP\unbotch-try"; Copy-Item -Recurse testdata\goservices $p
    (Get-Content $p\RUN.md.tmpl) -replace '{{API}}','18501' -replace '{{WEB}}','18502' -notmatch '{{' | Set-Content $p\RUN.md
    go build -o $p\unbotch.exe .; cd $p

Below, `unbotch` means `.\unbotch.exe`.

1. `unbotch -n up`: you should see each part's numbered steps, api first, and "Nothing will
   run". Nothing starts.
2. `unbotch up`: the first time it lists every command and asks "Run them? [y/N]". Say y.
   You should see `api check ok`, `api run go run .`, labelled output (`api    | api
   serving`), then `api ready http://localhost:18501`, and worker and web starting after.
3. Ctrl+C, then `netstat -ano | findstr :1850`: "stopping every part", "everything stopped",
   and netstat shows nothing on 18501 or 18502.
4. `unbotch up` again: no question this time, since RUN.md hasn't changed.
5. Change a run line in RUN.md, then `unbotch up`: it asks again, showing the new command.
6. Start it, then end only unbotch up itself from another window (its children are also
   called unbotch.exe, so pick it by command line):
   `Get-CimInstance Win32_Process -Filter "Name='unbotch.exe'" | ? CommandLine -like '* up' | % { Stop-Process -Id $_.ProcessId -Force }`.
   The api, worker and web go away with it, and 18501 is free.
7. Hold the port first: `python -m http.server 18501 --bind 127.0.0.1`, then `unbotch up`.
   You should see `api check port 18501 is busy: ... python.exe (PID ...) is listening on
   it`, then `api: stop python.exe (PID ...) and the programs it started?`. Say n: since
   worker's env API_URL points at port 18501, the move comes second, after that warning:
   `api: run on port 18503 instead (your code reads PORT: ...)?`. Say n again: `api
   stopped, so worker isn't started` (and web).
8. `unbotch up wbe`: `no part called "wbe". Did you mean web?`
9. Add `- env: CRASH=1` under worker in RUN.md, then `unbotch up` (it asks again, since RUN.md
   changed): the worker's error, unbotch's diagnosis of it, `worker stopped exit 2. The
   other parts keep running`, and api and web still ready.
10. In any Node project with a busy port and code that reads PORT, run `unbotch server.js`
    in a terminal and say n to "run on port N instead": it should then offer "stop ... (PID
    N) and the programs it started" as the next fix, instead of ending.
