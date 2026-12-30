---
name: unbotch
description: Finds out why a command failed by checking this machine, with no guessing. Use when a program, dev server, build, install or test command fails or won't start, above all for setup problems - a refused database connection (Postgres, MySQL, MongoDB, Redis), Docker not running, a busy port, missing packages, a missing .env or variable, or a wrong Node, Python, Java or Go version. Also use before reading a long error log.
---

# unbotch

unbotch runs a command, matches its error against tested rules, checks the guess on this machine
(is the port open, who holds it, is the package installed) and prints the cause as short JSON. It
runs offline and has no AI in it.

## When a command fails

Run the same command through it:

    unbotch --json npm run dev

It runs the command once more and changes nothing itself, but the command does whatever it always
does. If running it again could do harm (a deploy, a migration, sending something), pass the error
text you already have instead:

    unbotch explain --json "Error: connect ECONNREFUSED 127.0.0.1:5432"

If tools themselves seem missing or broken, check the machine: `unbotch doctor --json`.

Run it in the folder the command belongs to. For several commands: `unbotch --json bash -c "cd web && npm test"`.

## Reading the answer

- `result`: `passed`, `failed`, `listening` (a server came up, and unbotch stopped it again: start it
  yourself if you need it running) or `stopped`.
- `diagnosis.confidence`:
  - `known`: act on `cause`. `checked` is what was confirmed on this machine. If `checked` is
    missing, confirm the cause with one quick look before a big change.
  - `likely`: a lead. Check it before you act.
  - `unknown`: no rule knows this error. Don't treat `cause` as a diagnosis. Read `output_tail` and
    debug as you normally would.
- `diagnosis.file`, `line`, `source`: where it broke.
- `diagnosis.try`: what to do.
- `diagnosis.fixes`: fixes it knows and has not made. With `ask_first: false`, `apply` is a command
  that makes the fix for one run. With `ask_first: true` the fix installs, stops or changes something
  (`does` says what): do it yourself only if the user's request covers it, else ask them.

Then run `unbotch --json` with the same command again. If the cause is the same after your fix, the
fix was wrong: undo it and don't repeat it. If the cause is new, the first problem is solved.

## Rules

- Never stop another program, delete a container or volume, or change a password just because the
  answer mentions it. Ask the user.
- Don't use `-y` except as given in `apply`.
- `unbotch up` and `unbotch setup` ask questions only a person should answer. Suggest them; don't run them.
- A failing assertion in the project's own tests is a code problem: debug it normally.

## If it isn't there

- `unbotch: command not found`: tell the user it can be installed (https://github.com/pritam-ago/unbotch#install)
  and carry on without it. Don't install it unasked.
- `unknown option --json`: this version is too old for it. Use `unbotch -n <command>`, which prints the same as text.
