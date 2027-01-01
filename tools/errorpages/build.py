#!/usr/bin/env python3
"""Builds site/errors/ (one page per error unbotch fixed or explained in the break test),
site/errors/index.html, the doc and release pages (docs.py),
site/search.json and site/sitemap.xml. Run from the repo root: python3 tools/errorpages/build.py .

With --check SCORE.md [SCORE.md...] it builds nothing. It reads the break test's score tables
(UNBOTCH_BREAK_OUT) and fails if the pages no longer match them: a problem now fixed or explained
that has no page, or a page that claims more or less than its score."""
import html, json, os, re, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from errors import E
from covers import READS, STARTS
import docs

repo = sys.argv[1]
BASE = "https://unbotch.dev/"
FIXED = {n for n, e in E.items() if e["does"].startswith("Fixes it")}
# Which break-test cases cause the failure for real; the rest replay its error text.
REAL = {int(m.group(1)) for m in re.finditer(r"\{n: (\d+), real: true", open(os.path.join(repo, "break_test.go"), encoding="utf-8").read())}


def check(paths):
    scores, kinds = {}, {}
    for p in paths:
        if not os.path.exists(p):
            print(f"::warning::no score file at {p}, so its problems weren't checked")
            continue
        for line in open(p, encoding="utf-8"):
            m = re.match(r"\|\s*(\d+)\s*\|\s*(\w+)\s*\|\s*([A-Z' ]+?)\s*\|", line)
            if m:
                scores[int(m.group(1))] = m.group(3)
                kinds[int(m.group(1))] = m.group(2)
    if not scores:
        print("::warning::no scores found, nothing checked")
        return 0
    bad = []
    for n, s in sorted(scores.items()):
        if s in ("FIXED", "EXPLAINED") and n not in E:
            bad.append(f"problem {n} is now {s} but has no error page: add its cause, fix and what unbotch does to tools/errorpages/errors.py, then run python3 tools/errorpages/build.py .")
    for n in sorted(E):
        s = scores.get(n)
        page = "FIXED" if n in FIXED else "EXPLAINED"
        if s is None or s in ("NOT RUN", "NOT REPRODUCED"):
            print(f"::warning::problem {n} has a page but was {s or 'not scored'} in this run")
        elif s in ("WRONG", "DOESN'T KNOW"):
            bad.append(f"problem {n} has a page that says unbotch {page.lower()} it, but it scored {s}: fix the rule, or take the page out of tools/errorpages/errors.py")
        elif s != page:
            bad.append(f"problem {n}'s page says {page} but it scored {s}: update its 'does' text in tools/errorpages/errors.py")
        if n in kinds and (kinds[n] == "real") != (n in REAL):
            bad.append(f"problem {n} ran as {kinds[n]} but its page says {'real' if n in REAL else 'replayed'}: rebuild the pages")
    for b in bad:
        print(f"::error::{b}")
    print(f"checked {len(scores)} scores against {len(E)} pages: {len(bad)} out of step")
    return 1 if bad else 0


if "--check" in sys.argv:
    sys.exit(check(sys.argv[sys.argv.index("--check") + 1:]))

# Fuller titles where docs/problems.md keeps only a fragment of the message.
TITLE = {
    19: "'X' is not recognized as an internal or external command",
    59: "The table 'main.X' does not exist in the current database",
    72: "pull access denied for <image>, repository does not exist or may require 'docker login'",
    78: "connect ECONNREFUSED ::1:<port>",
    79: "dial tcp: lookup <host>: no such host",
    90: "Cannot find module '@repo/<package>'",
    101: "SyntaxError: The requested module 'node:util' does not provide an export named 'styleText'",
    104: "Express 5 says \"listening on port 3000\", then quits",
    106: "ERROR: Package 'X' requires a different Python",
    107: "the configured Python version is newer than PyO3's maximum supported version",
    108: "BrowserType.launch: Executable doesn't exist",
    109: "Could not find the GDAL library",
    110: "Could not find a package configuration file provided by \"X\"",
    111: "Compatibility with CMake < 3.5 has been removed from CMake",
    112: "Package X was not found in the pkg-config search path",
    113: "Unsupported class file major version 69",
    114: "Unable to find a suitable main class, please add a 'mainClass' property",
    115: "Bundler::PermissionError: There was an error while trying to write to",
    116: "ERR_PNPM_IGNORED_BUILDS Ignored build scripts",
    117: "The SUID sandbox helper binary was found, but is not configured correctly",
    118: "function main is undeclared in the main package",
    119: "build constraints exclude all Go files",
    120: "error NETSDK1147: the following workloads must be installed",
    121: "Your project targets multiple frameworks. Specify which framework to run using '--framework'",
    122: "Unchecked dependencies for environment dev",
    123: "More than one device connected; please specify a device with the '-d <deviceId>' flag",
    124: "error: no such module 'UIKit'",
    125: "Error in library(X) : there is no package called ‘X’",
    126: "Can't locate X.pm in @INC (you may need to install the X module)",
    127: "module 'lpeg' not found: no field package.preload['lpeg']",
    128: "error: unused local constant",
    129: "object X is not a member of package Y",
    130: "Could not load the Qt platform plugin \"xcb\" in \"\" even though it was found",
}

rows, sec = {}, None
for line in open(os.path.join(repo, "docs/problems.md"), encoding="utf-8"):
    if line.startswith("## "):
        sec = line[3:].strip()
    m = re.match(r"\|\s*(\d+)\s*\|", line)
    if m:
        cols = [c.strip() for c in line.strip().strip("|").split("|")]
        rows[int(cols[0])] = dict(section=sec, problem=cols[1], text=cols[2].strip("`"))

def esc(s):
    return html.escape(s, quote=True)

def inline(s):
    out, parts = [], s.split("`")
    for i, p in enumerate(parts):
        out.append(f"<code>{esc(p)}</code>" if i % 2 else esc(p))
    return "".join(out)

HEAD = """<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{title}</title>
<meta name="description" content="{desc}">
<link rel="canonical" href="{url}">
<link rel="icon" href="{up}favicon.ico" sizes="16x16 32x32 48x48">
<link rel="icon" href="{up}favicon-192.png" type="image/png" sizes="192x192">
<link rel="icon" href="{up}favicon.svg" type="image/svg+xml" sizes="any">
<link rel="apple-touch-icon" href="{up}apple-touch-icon.png">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#e7e4df" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="#171513" media="(prefers-color-scheme: dark)">
<meta property="og:type" content="article">
<meta property="og:title" content="{title}">
<meta property="og:description" content="{desc}">
<meta property="og:url" content="{url}">
<meta property="og:image" content="{base}og-2026-12-30.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:image" content="{base}og-2026-12-30.png">
<link rel="preload" href="{up}fonts/schibsted-grotesk-latin-800-normal.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="{up}style.css?v=18">
</head>
<body>
<header class="w top">
  <a class="logo" href="{up}">unbotch</a>
  <nav aria-label="Links"><button type="button" class="find" data-find hidden><span>Search<i> docs and errors</i></span><kbd>/</kbd></button><a href="{up}errors/">Errors</a><a href="{up}docs/">Docs</a><a href="{up}releases/">Releases</a><a href="https://github.com/pritam-ago/unbotch">GitHub</a></nav>
</header>
<main>
"""

FOOT = """</main>
<footer class="foot">
  <div class="w">
    <span>MIT licence · v{version}</span>
    <span>Made by <a href="https://www.vikaspritam.dev" rel="author">Vikas Pritam (coldpacket)</a></span>
    <a href="{up}#install">Install unbotch</a>
    <a href="https://github.com/pritam-ago/unbotch/issues">Report a missed error</a>
    <a href="{up}problems/">How it was scored</a>
    <a href="{up}releases/">Release notes</a>
    <a href="https://github.com/pritam-ago/unbotch">GitHub</a>
  </div>
</footer>
<script src="{up}site.js?v=1" data-up="{up}"></script>
</body>
</html>
"""
# The release main.go names, so a release never leaves the old number on these pages.
VERSION = re.search(r'const version = "([^"]+)"', open(os.path.join(repo, "main.go"), encoding="utf-8").read()).group(1)
FOOT = FOOT.replace("{version}", VERSION)


def title_of(n):
    return TITLE.get(n, rows[n]["text"])

out_dir = os.path.join(repo, "site/errors")
os.makedirs(out_dir, exist_ok=True)
by_sec = {}
for n in sorted(E):
    by_sec.setdefault(rows[n]["section"], []).append(n)

for n in sorted(E):
    e, r = E[n], rows[n]
    t = title_of(n)
    url = f"{BASE}errors/{e['slug']}/"
    first = e["cause"].split(". ")[0].rstrip(".") + "."
    desc = f"{first} How to fix it by hand, and what unbotch does about it."
    fixed = n in FIXED
    verdict = "unbotch fixes this" if fixed else "unbotch explains this"
    steps = "\n".join(f"    <li>{inline(s)}</li>" for s in e["fix"])
    if n in REAL:
        tested = "This was tested by causing the failure for real in a small project and running it through unbotch."
    else:
        tested = "This was tested by replaying this error's real text, not by causing the failure itself, so it shows that unbotch recognises the error."
    related = [m for m in by_sec[r["section"]] if m != n][:6]
    rel = "\n".join(f'    <li><a href="../{E[m]["slug"]}/"><code>{esc(title_of(m))}</code><span>{"fixes" if m in FIXED else "explains"}</span></a></li>' for m in related)
    tag = '<span class="tag fix">Fixes it</span>' if fixed else '<span class="tag">Explains it</span>'
    how = "caused for real in the test" if n in REAL else "its real error text replayed in the test"
    try_lines = ("<span class=\"d\"># it asks before it changes anything</span>" if fixed
                 else "<span class=\"d\"># it names the cause; the fix is yours to make</span>")
    body = f"""<section class="ehero w">
  <div>
    <p class="kicker"><a href="../">Errors</a> · {esc(r['section'])}</p>
    <h1><code>{esc(t)}</code></h1>
    <p class="lede">{esc(r['problem'])}.</p>
    <p class="verdict">{tag}<span class="lab">{how}</span></p>
  </div>
  <div class="term" aria-label="The error">
    <p class="cap"><span>what you see</span><span>{esc(r['section'])}</span></p>
<pre tabindex="0"><span class="e">{esc(t)}</span></pre>
    <p class="cap low"><span>{"unbotch fixes this" if fixed else "unbotch explains this"}</span><span>{"caused for real" if n in REAL else "real text replayed"}</span></p>
  </div>
</section>

<section class="w erows">
  <article class="row">
    <div class="row-l">
      <h2 class="tt">Why it happens</h2>
      <p>{inline(e['cause'])}</p>
    </div>
    <div class="panel fixp">
      <p class="lab">fix it by hand</p>
      <ol class="steps">
{steps}
      </ol>
    </div>
  </article>

  <article class="row">
    <div class="row-l">
      <h2 class="tt"><span>unbotch</span> {"fixes" if fixed else "explains"} it</h2>
      <p>{inline(re.sub(r'^(Fixes|Explains) it\. ', '', e['does']))}</p>
      <div class="ctas"><a class="btn pri" href="../../#install">Install unbotch</a><a class="btn" href="../../problems/#p{n}">How it was scored</a></div>
    </div>
    <div class="term" aria-label="How to try it">
      <p class="cap"><span>run your project through it</span><span>no LLM · nothing leaves your machine</span></p>
<pre tabindex="0"><span class="f">$</span> unbotch npm start
<span class="f">$</span> unbotch go run .
<span class="f">$</span> unbotch python app.py
{try_lines}</pre>
      <p class="cap low"><span>{tested}</span></p>
    </div>
  </article>
</section>
"""
    if rel:
        body += f"""
<section class="w erel">
  <p class="lab">related errors · {esc(r['section'])}</p>
  <ul class="egrid">
{rel}
  </ul>
  <p class="more"><a href="../">All {len(E)} errors →</a></p>
</section>
"""
    d = os.path.join(out_dir, e["slug"])
    os.makedirs(d, exist_ok=True)
    with open(os.path.join(d, "index.html"), "w", encoding="utf-8") as f:
        f.write(docs.new_tab(HEAD.format(title=esc(f"{t}: cause and fix"), desc=esc(desc), url=url, up="../../", base=BASE) + body + FOOT.format(up="../../")))

# The home page's chart of the errors it knows, by kind: kept in step with the pages above.
counts = sorted(by_sec.items(), key=lambda kv: -len(kv[1]))
top = max(len(ns) for _, ns in counts)
chart_rows = []
for sec_name, ns in counts:
    real = sum(1 for n in ns if n in REAL)
    fixes = sum(1 for n in ns if n in FIXED)
    note = f"fixes {fixes}, explains {len(ns) - fixes}" if fixes else f"explains {len(ns)}"
    chart_rows.append(f'      <tr><th scope="row">{esc(sec_name)}<small>{note}</small></th><td><div class="bar two" title="{real} caused for real, {len(ns) - real} replayed"><i style="width:{100 * real / top:.1f}%"></i><u style="width:{100 * (len(ns) - real) / top:.1f}%"></u></div></td><td class="v"><b>{len(ns)}</b></td></tr>')
real_all = sum(1 for n in E if n in REAL)
chart = f"""<!-- errors-chart:start -->
    <figcaption><b>The errors it knows, by kind</b><span><i class="key k1"></i>caused for real in the test <i class="key k2"></i>its real error text replayed</span></figcaption>
    <table class="chart kinds">
{chr(10).join(chart_rows)}
    </table>
    <p class="fine">From the break test: {real_all} caused for real and {len(E) - real_all} replayed. It fixes {len(FIXED)} and explains {len(E) - len(FIXED)}, each with the cause and the fix by hand. <a href="errors/">All {len(E)} errors</a></p>
<!-- errors-chart:end -->"""
# Index of all error pages
lists = []
toc = []
for s_name, ns in sorted(by_sec.items(), key=lambda kv: -len(kv[1])):
    sid = re.sub(r'[^a-z0-9]+', '-', s_name.lower()).strip('-')
    toc.append(f'<a href="#{sid}">{esc(s_name)} <span>{len(ns)}</span></a>')
    items = "\n".join(f'    <li><a href="{E[n]["slug"]}/"><code>{esc(title_of(n))}</code><span>{"fixes" if n in FIXED else "explains"} · {"caused for real" if n in REAL else "text replayed"}</span></a></li>' for n in ns)
    lists.append(f'  <h2 id="{sid}">{esc(s_name)} <span>{len(ns)}</span></h2>\n  <ul class="egrid">\n{items}\n  </ul>')
idx_chart = chart.replace(' <a href="errors/">All %d errors</a>' % len(E), "")
idx = f"""<section class="ehero solo w">
  <div>
    <p class="kicker"><a href="../">unbotch</a> · errors</p>
    <h1>{len(E)} errors unbotch knows. <span>Each with its fix.</span></h1>
    <p class="lede">Setup and start-up errors from Node, Python, Go, Java, C and C++, .NET, Docker, databases and more. Each page has the cause, the fix by hand, and what unbotch does. Only errors it fixed or explained when tested are listed.</p>
    <nav class="etoc" aria-label="Kinds">{"".join(toc)}</nav>
  </div>
</section>
<section class="w">
  <figure class="panel idx">
{idx_chart}
  </figure>
</section>
<section class="w elist">
{chr(10).join(lists)}
</section>
"""
with open(os.path.join(out_dir, "index.html"), "w", encoding="utf-8") as f:
    f.write(docs.new_tab(HEAD.format(title="Errors unbotch knows: causes and fixes", desc=esc(f"{len(E)} common setup errors from Node, Go, Docker and databases, with the cause, the fix by hand, and what unbotch does."), url=BASE + "errors/", up="../", base=BASE) + idx + FOOT.format(up="../")))

def covers(label, groups):
    rows = ""
    for name, items in groups:
        lis = "".join(f'<li><svg aria-hidden="true"><use href="icons.svg#{icon}"/></svg><span>{esc(n)}</span></li>' for n, icon in items)
        rows += f'    <div class="r"><h3>{esc(name)}</h3><ul>{lis}</ul></div>\n'
    return f'    <h2>{label} <b>{sum(not n.startswith('+') for _, items in groups for n, _ in items)}</b></h2>\n{rows}'


def put(page, name, block):
    # Replaces what's between a pair of markers in the home page, which is otherwise written by hand.
    start, end = f"<!-- {name}:start -->", f"<!-- {name}:end -->"
    return page[:page.index(start)] + block + page[page.index(end) + len(end):]


home = os.path.join(repo, "site/index.html")
page = open(home, encoding="utf-8").read()
page = put(page, "errors-chart", chart)
page = put(page, "errors-count", f"<!-- errors-count:start -->{len(E)}<!-- errors-count:end -->")
page = put(page, "covers", "<!-- covers:start -->\n" + covers("Reads errors from", READS) + covers("Starts for you", STARTS) + "<!-- covers:end -->")
for name in ("version", "footer-version"):
    page = put(page, name, f"<!-- {name}:start -->v{VERSION}<!-- {name}:end -->")
# The line above the title says what the newest release brings, so it's written by hand for each one.
if f'<p class="rel"><a href="releases/"><b>v{VERSION}</b>' not in page:
    sys.exit(f"site/index.html: the line above the title isn't about {VERSION}. Say what's new in it.")
with open(home, "w", encoding="utf-8") as f:
    f.write(docs.new_tab(page))

doc_urls, index = docs.build(repo, HEAD, FOOT, BASE, VERSION)
# What the search box looks through: each error page, then each part of the docs and each release.
# k: which kind, t: title, p: the page it's part of, u: its address from the site's top, x: its text.
errs = [dict(k="fixes" if n in FIXED else "explains", t=title_of(n), p=rows[n]["section"], u=f"errors/{E[n]['slug']}/",
             x=docs.plain(inline(f"{rows[n]['problem']}. {E[n]['cause']} {' '.join(E[n]['fix'])}"))) for n in sorted(E)]
with open(os.path.join(repo, "site/search.json"), "w", encoding="utf-8", newline="\n") as f:
    f.write("[\n" + ",\n".join(json.dumps(e, ensure_ascii=False) for e in errs + index) + "\n]\n")
urls = [BASE, BASE + "errors/"] + doc_urls + [f"{BASE}errors/{E[n]['slug']}/" for n in sorted(E)]
with open(os.path.join(repo, "site/sitemap.xml"), "w", encoding="utf-8") as f:
    f.write('<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n')
    for u in urls:
        f.write(f"  <url><loc>{u}</loc></url>\n")
    f.write("</urlset>\n")
# unbotch explain links a pasted error to its page and, when no rule knows it, gives the
# page's cause and fix: the same table, written as Go.
# Other real wordings of a page's error, for the match: the break test replays Node's for 64.
ALSO = {64: ["connect ECONNREFUSED 127.0.0.1:3306"]}
go = ["// Code generated by tools/errorpages/build.py from tools/errorpages/errors.py and docs/problems.md. DO NOT EDIT.",
      "", "package explain", "", "var pages = []page{"]
for n in sorted(E):
    e = E[n]
    fix = ", ".join(json.dumps(f.replace("`", "")) for f in e["fix"])
    go.append(f'\t{{n: {n}, text: {json.dumps(rows[n]["text"])}, also: []string{{{", ".join(json.dumps(a) for a in ALSO.get(n, []))}}}, slug: {json.dumps(e["slug"])}, fixes: {"true" if n in FIXED else "false"},')
    go.append(f'\t\tcause: {json.dumps(e["cause"].replace("`", ""))},')
    go.append(f'\t\tfix:   []string{{{fix}}}}},')
go.append("}")
with open(os.path.join(repo, "internal/explain/pages.go"), "w", encoding="utf-8", newline="\n") as f:
    f.write("\n".join(go) + "\n")
print(len(E), "pages,", len(FIXED), "fixed")
