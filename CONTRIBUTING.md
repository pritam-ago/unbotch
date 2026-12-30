# Contributing to unbotch

Thanks for helping. **Rules are what unbotch needs most.** A rule turns one kind of
error into a diagnosis and, when it's safe, a fix. Every error it doesn't know is
one more person reading a stack trace alone.

Before a big change (a new command, a new language, a change to how fixes are
asked about), please [open an issue](https://github.com/pritam-ago/unbotch/issues/new/choose) first, so we can
agree on it before you spend the time. Small rules and fixes can go straight to a
pull request.

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).

Adding a language or framework? [docs/adding-a-language.md](docs/adding-a-language.md)
lists every piece and where it lives.

## What makes a good rule

- **It starts from real error text**, copied from a real run, not written from
  memory. Take out your name, paths and anything secret.
- **It checks before it claims.** If the machine can confirm the guess (a file
  exists, a port is held, a version is installed), check it and say what you
  found.
- **Its fix is small and honest.** A fix marked `Safe` changes only this run: an
  environment variable, a flag. Anything that downloads, deletes or changes a
  file is asked about, even with `-y`: leave `Safe` out, and say what it does in `Does`
  (`checks.Installs`, or your own words). A test lists every safe fix. unbotch never edits source code, and never
  deletes your files.
- **It explains when it can't fix.** A rule with no fix and a clear sentence
  of advice is still a good rule.
- **It stays quiet otherwise.** A rule that fires on the wrong error is worse
  than no rule.

## Where rules live

In `internal/rules/`:

- `diagnose.go`: rules for every language (ports, `.env`, missing files), and the order
  rules are asked in.
- `python.go`, `node.go`, `go.go`, `java.go`, `c.go`, `rust.go`: one file per language.
- `db.go`, `net.go`, `docker.go`: databases, network and Docker.

A rule is a function `func(t *Target, r *Result) *checks.Diagnosis`. It reads the
program's output in `r.Out` and returns a `Diagnosis`, or `nil` if the error
isn't its business. The first rule that returns one wins.

Rules are asked about the error the program stopped on before anything it printed earlier
(`crash.go` cuts the output in two), so a warning it coped with isn't taken for the cause. If
your rule's error text is something programs often log and survive, add a program that does so
to `decoys` in `crash_test.go`.

## A full example, step by step

The error: on Windows, Python opens text files with the system's own encoding
unless told otherwise, so reading a UTF-8 file fails. Today unbotch only
explains this. This example adds a fix for one run: `PYTHONUTF8=1`. (It isn't in
unbotch yet. If you'd like to add it for real, it's a fine first pull request.)

### 1. Get the real error text

Reproduce it and copy the output:

    > python app.py
    Traceback (most recent call last):
      File "C:\shop\app.py", line 2, in <module>
        print(f.read())
              ^^^^^^^^
      File "C:\Python312\Lib\encodings\cp1252.py", line 23, in decode
        return codecs.charmap_decode(input,self.errors,decoding_table)[0]
    UnicodeDecodeError: 'charmap' codec can't decode byte 0x9d in position 18: character maps to <undefined>

### 2. Write the test, and watch it fail

Add a case to `moreCases` in `internal/rules/more_rules_test.go`. `want` must appear in the
diagnosis, and `fix` in the first fix offered (`""` means it may only explain):

```go
{name: "python charmap", lang: "python", out: "Traceback (most recent call last):\n  File \"app.py\", line 2, in <module>\n    print(f.read())\n          ^^^^^^^^\n  File \"encodings\\cp1252.py\", line 23, in decode\n    return codecs.charmap_decode(input,self.errors,decoding_table)[0]\nUnicodeDecodeError: 'charmap' codec can't decode byte 0x9d in position 18: character maps to <undefined>\n",
	want: "Windows' own encoding", fix: "PYTHONUTF8=1"},
```

Then a test that a near miss stays quiet. Bytes that aren't text fail with
`'utf-8' codec can't decode`, and UTF-8 mode wouldn't help there:

```go
// Bytes that aren't text at all: UTF-8 mode wouldn't help, so the charmap rule stays quiet.
func TestCharmapRuleQuiet(t *testing.T) {
	out := "Traceback (most recent call last):\n  File \"app.py\", line 2, in <module>\n    print(f.read())\nUnicodeDecodeError: 'utf-8' codec can't decode byte 0xff in position 0: invalid start byte\n"
	d := Diagnose(&Target{Lang: "python", Cmd: []string{"python", "app.py"}}, &Result{Exit: 1, Out: out})
	for _, f := range d.Fixes {
		if strings.Contains(f.Desc, "PYTHONUTF8") {
			t.Errorf("offered %q for bytes that aren't text", f.Desc)
		}
	}
}
```

Run them. The new case must fail before you write the rule. If it passes, the
test isn't testing your rule:

    > go test -run "TestMoreRules/python_charmap|TestCharmapRuleQuiet" ./internal/rules
    --- FAIL: TestMoreRules (0.00s)
        --- FAIL: TestMoreRules/python_charmap (0.00s)
            more_rules_test.go:89: want "Windows' own encoding" in:
                the file isn't in the text encoding Python assumed (UnicodeDecodeError: 'charmap' codec can't decode byte 0x9d in position 18: character maps to <undefined>)

                open it with open(path, encoding="utf-8")
            more_rules_test.go:96: want the fix "PYTHONUTF8=1", got []
    FAIL

### 3. Write the rule

At the top of `pythonMore` in `internal/rules/python.go`:

```go
if strings.Contains(r.Out, "UnicodeDecodeError: 'charmap' codec can't decode") {
	d := &checks.Diagnosis{Cause: "the file is most likely UTF-8, but Python read it with Windows' own encoding, because open() was given none"}
	d.Fixes = []checks.Fix{{Desc: "run with PYTHONUTF8=1, so Python reads files as UTF-8", Safe: true,
		Keep:  `pass encoding="utf-8" to open()`,
		Apply: func() error { t.setEnv("PYTHONUTF8", "1"); return nil }}}
	return d
}
```

`Safe: true` because it changes only this run's environment. `Keep` tells the
user how to fix it for good. Use `d.Check(...)` for facts you confirmed on the
machine and `d.Advise(...)` for things only the user can do.

Run the tests again; both pass:

    > go test -run "TestMoreRules|TestCharmapRuleQuiet" ./internal/rules
    ok      github.com/pritam-ago/unbotch/internal/rules    8.462s

### 4. Try it for real

    > go build . && .\unbotch.exe -y app.py
    ...
    Why it failed: the file is most likely UTF-8, but Python read it with Windows' own encoding, because open() was given none
      app.py:2
           1 | with open("notes.txt") as f:
      >    2 |     print(f.read())
           3 |

    Fixing: run with PYTHONUTF8=1, so Python reads files as UTF-8

    > [PYTHONUTF8] python app.py
    He said “hello”

    Working. What fixed it:
      - run with PYTHONUTF8=1, so Python reads files as UTF-8
        to make it permanent: pass encoding="utf-8" to open()

### 5. Before the pull request

    gofmt -l .
    go vet ./...
    go test -p 1 ./...

CI runs these on Windows, Linux and macOS. In the pull request, paste the real
error text and say where it came from (tool and version).

### 6. Its page on the site

Every problem in [docs/problems.md](docs/problems.md) that unbotch fixes or explains has
a page under [site/errors/](https://pritam-ago.github.io/unbotch/errors/), so people who
search the error text find the fix. If your rule makes a problem score `FIXED` or
`EXPLAINED` in the break test, add its entry to `tools/errorpages/errors.py`: the cause,
the fix by hand, and what unbotch does, in plain words. Say only what the score shows.
Then rebuild the pages and commit `site/`:

    python3 tools/errorpages/build.py .

The same command rebuilds the rest of the site from the repo: the doc pages, the search index,
the release notes (from `CHANGELOG.md` and `docs/releases/`) and the home page's lists of
languages and services (from `tools/errorpages/covers.py`).

CI checks both: the `error-pages` job fails if `site/` wasn't rebuilt, and the `break`
job fails if a problem is now fixed or explained with no page, or a page says more or
less than its score.

## Errors in programs that keep running

Dev servers that log an error and carry on are handled in `internal/run/live.go`. Their
cases are `liveErrors` in `live_test.go` beside it, and `liveHealthy` lists healthy output
full of the word "error" that must never trigger anything. Add to both.

## Other help

- **An error it missed, or a wrong diagnosis:** open an issue with the output of
  `unbotch report`. Read it for secrets before you post it.
- **A project `unbotch plan` reads wrong:** an issue with the project's link and
  what the plan got wrong.

New to the code? [docs/how-it-works.md](docs/how-it-works.md) walks through it.
