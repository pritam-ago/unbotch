# Turns the repo's own docs (docs/*.md and two README sections) into pages on the site, so the
# site links to its own copy and the copy never drifts: build.py rebuilds them, and CI fails if
# site/ wasn't rebuilt after a doc changed. It reads the plain Markdown these docs use: headings,
# paragraphs, lists (nested by two spaces), tables, indented code, `code`, **bold**, *em*, links.
# A list whose items all open with a bold term becomes a ruled term list, and an indented block of
# "command   what it does" lines becomes a table of commands.
import html, os, re

REPO_URL = "https://github.com/pritam-ago/unbotch"

# Each doc: where it comes from, where it goes on the site, its title and a one-line description.
DOCS = [
    dict(src="docs/problems.md", out="problems", title="The 100 problems",
         desc="The 100 common setup and run problems unbotch is scored on, with each one's error text, where it was seen, and what unbotch can do."),
    dict(src="docs/scores/scan-scores.md", out="projects", title="The 30 projects",
         desc="How well unbotch plan reads public projects it had never seen, project by project, and how each plan was judged."),
    dict(src="docs/scores/starters.md", out="starters", title="Starters",
         desc="unbotch on projects just made with a starter command (Vite, Next.js, Angular, Flask, Spring Boot and more), run the way a beginner would, before and after."),
    dict(src="docs/reference.md", out="docs", title="Reference",
         desc="Everything unbotch does, in detail: every command, option and what it looks at."),
    dict(src="docs/how-it-works.md", out="how-it-works", title="How unbotch works",
         desc="A walk through unbotch's code in the order it runs, for someone new to Go."),
    dict(src="docs/adding-a-language.md", out="adding-a-language", title="Adding a language",
         desc="The pieces a new language needs in unbotch: rules, the planner, tests and a try-it project."),
    dict(src="README.md", section="### Steps for each system", out="install", title="Steps for each system", find="Install, step by step",
         desc="Install unbotch from a downloaded binary on Windows, macOS or Linux, step by step."),
    dict(src="README.md", section="## What it can't do", out="limits", title="What it can't do yet",
         desc="What unbotch doesn't do: what it never changes, what it can't run yet, and where it gets things wrong."),
]

# A link to one of these files points at its page on the site; any other file in the repo
# points at GitHub.
PAGE_OF = {d["src"]: d["out"] for d in DOCS if "section" not in d}


def esc(s):
    return html.escape(s, quote=True)


def slug(text):
    # GitHub's anchors: lowercase, punctuation dropped, spaces to hyphens.
    t = re.sub(r"<[^>]+>", "", text).lower()
    t = re.sub(r"[^\w\- ]", "", t)
    return t.strip().replace(" ", "-")


def resolve(href, src):
    if re.fullmatch(re.escape(REPO_URL) + r"/releases(/latest)?", href):
        return "../releases/"
    if re.match(r"^[a-z]+:", href) or href.startswith("#"):
        return href
    path, _, frag = href.partition("#")
    full = os.path.normpath(os.path.join(os.path.dirname(src), path)).replace("\\", "/")
    if full in PAGE_OF:
        return f"../{PAGE_OF[full]}/" + (f"#{frag}" if frag else "")
    if full == "README.md":
        return REPO_URL + (f"#{frag}" if frag else "")
    return f"{REPO_URL}/blob/main/{full}" + (f"#{frag}" if frag else "")


def inline(s, src):
    # The code goes in last, so bold or a link can have some inside it.
    codes = []

    def keep(m):
        codes.append(f"<code>{esc(m.group(1))}</code>")
        return f"\0{len(codes) - 1}\0"

    p = esc(re.sub(r"`([^`]*)`", keep, s))
    p = re.sub(r"\[([^\]]+)\]\(([^)\s]+)\)", lambda m: f'<a href="{esc(resolve(html.unescape(m.group(2)), src))}">{m.group(1)}</a>', p)
    p = re.sub(r'(?<![\w">=/])(https?://[^\s<,)]*[^\s<,).:])', r'<a href="\1">\1</a>', p)
    p = re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", p)
    p = re.sub(r"(?<![\w*])\*(?!\s)(.+?)(?<!\s)\*(?![\w*])", r"<em>\1</em>", p)
    return re.sub(r"\0(\d+)\0", lambda m: codes[int(m.group(1))], p)


def md(text, src, rows_ids=False, prefix=""):
    lines = text.split("\n")
    out, i, toc = [], 0, []
    para = []

    def flush():
        if para:
            out.append("<p>" + inline(" ".join(x.strip() for x in para), src) + "</p>")
            para.clear()

    while i < len(lines):
        ln = lines[i]
        m = re.match(r"^(#{1,4}) (.+)$", ln)
        if m:
            flush()
            lvl = len(m.group(1))
            txt = inline(m.group(2), src)
            sid = prefix + slug(m.group(2))
            if lvl == 2:
                toc.append((sid, txt))
            out.append(f'<h{lvl} id="{sid}">{txt}</h{lvl}>')
            i += 1
            continue
        if ln.startswith("|"):
            flush()
            tbl = []
            while i < len(lines) and lines[i].startswith("|"):
                tbl.append([c.strip() for c in lines[i].strip().strip("|").split("|")])
                i += 1
            head, body = tbl[0], [r for r in tbl[1:] if not all(re.match(r"^:?-+:?$", c) for c in r)]
            h = "".join(f"<th>{inline(c, src)}</th>" for c in head)
            rws = []
            for r in body:
                rid = f' id="p{r[0]}"' if rows_ids and r and r[0].isdigit() else ""
                rws.append(f"<tr{rid}>" + "".join(f"<td>{inline(c, src)}</td>" for c in r) + "</tr>")
            out.append(f'<div class="tbl"><table><thead><tr>{h}</tr></thead><tbody>{"".join(rws)}</tbody></table></div>')
            continue
        if re.match(r"^ {4}\S", ln) or (ln.startswith("    ") and ln.strip()):
            flush()
            code = []
            while i < len(lines) and (lines[i].startswith("    ") or (not lines[i].strip() and i + 1 < len(lines) and lines[i + 1].startswith("    "))):
                code.append(lines[i][4:])
                i += 1
            table = command_table(code, src)
            if table:
                out.append(table)
                continue
            out.append('<pre class="code" tabindex="0"><code>' + esc("\n".join(code)) + "</code></pre>")
            continue
        if re.match(r"^(\s*)([-*]|\d+\.) ", ln):
            flush()
            items = []  # (indent, ordered, text)
            while i < len(lines):
                lm = re.match(r"^(\s*)([-*]|\d+\.) (.*)$", lines[i])
                if lm:
                    items.append([len(lm.group(1)), lm.group(2).rstrip('.') if lm.group(2)[0].isdigit() else None, lm.group(3)])
                elif lines[i].strip() and lines[i].startswith(" ") and items:
                    items[-1][2] += " " + lines[i].strip()
                else:
                    break
                i += 1
            out.append(render_list(items, src))
            continue
        if not ln.strip():
            flush()
            i += 1
            continue
        para.append(ln)
        i += 1
    flush()
    return "\n".join(out), toc


def command_table(code, src):
    # "unbotch up [part]   start the project's parts": the command, then two or more spaces, then
    # what it does. Only when every line is one, so sample output stays as it was printed.
    rows = [re.match(r"^\s*((?:unbotch|-)\S*(?: \S+)*)\s{2,}(\S.*)$", ln) for ln in code if ln.strip()]
    if len(rows) < 4 or not all(rows):
        return ""
    trs = []
    for m in rows:
        cmd = re.sub(r"^unbotch\b", "<b>unbotch</b>", esc(m.group(1)))
        cmd = re.sub(r"(\[[^\]]+\])", r"<i>\1</i>", cmd)
        trs.append(f'<tr><th scope="row"><code>{cmd}</code></th><td>{inline(m.group(2), src)}</td></tr>')
    return '<table class="cmds"><tbody>' + "".join(trs) + "</tbody></table>"


def term_list(items, src):
    # "**Ports:** 3000, 5173..." in every item: the term on the left, what it says on the right.
    if len(items) < 3 or any(ind != items[0][0] or o for ind, o, _ in items):
        return ""
    ms = [re.match(r"^\*\*(.+?)\*\*[:.,]?\s*(.*)$", t, re.S) for _, _, t in items]
    if not all(m and len(m.group(1)) <= 32 for m in ms):
        return ""
    dl = []
    for m in ms:
        rest = re.sub(r";$", "", m.group(2))
        if not rest:
            return ""
        if not re.match(r"(unbotch|npm|npx|pip|git|python3)\b", rest):
            rest = rest[0].upper() + rest[1:]
        dl.append(f"<div><dt>{inline(m.group(1).rstrip(':.'), src)}</dt><dd>{inline(rest, src)}</dd></div>")
    return '<dl class="defs">' + "".join(dl) + "</dl>"


def render_list(items, src):
    terms = term_list(items, src)
    if terms:
        return terms
    html_out, stack = [], []  # stack of (indent, tag)
    flat = len({ind for ind, _, _ in items}) == 1
    short = flat and len(items) >= 4 and all(len(re.sub(r"[`*\[\]]|\(.*?\)", "", t)) <= 48 for _, _, t in items)
    cls = ' class="cols"' if short else ""
    for ind, ordered, text in items:
        tag = "ol" if ordered else "ul"
        start = f' start="{ordered}" style="counter-reset: n {int(ordered) - 1}"' if ordered and ordered != "1" else ""
        while stack and ind < stack[-1][0]:
            html_out.append(f"</li></{stack.pop()[1]}>")
        if not stack or ind > stack[-1][0]:
            html_out.append(f"<{tag}{start}{cls if not stack else ''}>")
            stack.append((ind, tag))
        else:
            html_out.append("</li>")
        html_out.append("<li>" + inline(text, src))
    while stack:
        html_out.append(f"</li></{stack.pop()[1]}>")
    return "".join(html_out)


def section(text, heading):
    # The lines under a README heading, up to the next heading of the same or a higher level.
    lvl = len(heading.split(" ")[0])
    lines = text.split("\n")
    start = lines.index(heading) + 1
    end = len(lines)
    for j in range(start, len(lines)):
        m = re.match(r"^(#{1,6}) ", lines[j])
        if m and len(m.group(1)) <= lvl:
            end = j
            break
    return "\n".join(lines[start:end]).strip()


def systems(text):
    # The install steps name each system in bold, which reads well in a README. On a page of its
    # own each one is a heading, so the list at the side can follow them.
    text = re.sub(r"^\*\*(\w+)\*\*, with the (\S+?):$", r"## \1\n\nFrom the \2 file:", text, flags=re.M)
    text = re.sub(r"^\*\*To (check a download) by hand\*\*, r", r"## Check a download\n\nR", text, flags=re.M)
    text = re.sub(r"^\*\*With Go (.+?)\*\*, one", r"## With Go\n\nWith Go \1, one", text, flags=re.M)
    return re.sub(r"^Status: .*(?:\n.+)*", "", text, flags=re.M)  # the page's foot has the release


# The downloads each system's block starts with. The names are the release's own.
DOWNLOADS = dict(windows=("zip", [("Most PCs", "amd64"), ("ARM", "arm64")]),
                 mac=("tar.gz", [("Apple chip", "arm64"), ("Intel", "amd64")]),
                 linux=("tar.gz", [("Most PCs", "amd64"), ("ARM", "arm64")]))
ICONS = {"mac": "apple", "with-go": "go"}


def install(body):
    # Each heading and what follows it becomes one outlined block: the downloads beside the name,
    # the steps, then the commands in a black band with a Copy button.
    def copy(what):
        return f'<button type="button" class="copy" data-copy hidden>Copy<span class="vh"> {what}</span></button>'

    parts, out = re.split(r'<h2 id="([^"]+)">(.*?)</h2>\n', body), []
    for sid, name, rest in zip(parts[1::3], parts[2::3], parts[3::3]):
        links = ""
        if sid in DOWNLOADS:
            ext, files = DOWNLOADS[sid]
            goos = "darwin" if sid == "mac" else sid
            links = '<div class="sys-dl">' + "".join(
                f'<a data-dl="{goos}-{arch}" href="{REPO_URL}/releases/latest/download/unbotch-{goos}-{arch}.{ext}" aria-label="Download for {name}, {label}">{label}<small>{ext}</small></a>'
                for label, arch in files) + "</div>"
            rest = re.sub(r"^<p>From the .*?</p>\n", "", rest)
        icon = ICONS.get(sid, sid)
        svg = f'<svg aria-hidden="true"><use href="../icons.svg#{icon}"/></svg>' if links or sid in ICONS else ""
        rest = re.sub(r'<p>((?:(?!</p>).)*)</p>\n<pre class="code" tabindex="0">(.*?)</pre>',
                      lambda m: f'<div class="sys-cmd step"><p>{m.group(1)}</p>{copy("the command for " + name if links else "the Go command")}<pre tabindex="0">{m.group(2)}</pre></div>', rest, flags=re.S)
        rest = re.sub(r"<p>((?:Windows may warn|If macOS blocks).*?)</p>", r'<p class="sys-warn">\1</p>', rest)
        rest = rest.replace("<li>", "<li><span>").replace("</li>", "</span></li>")
        rows = re.findall(r"<tr><td>(.*?)</td><td>(<code>.*?</code>)</td></tr>", rest)
        if rows:
            trs = "".join(f'<tr><th scope="row">{k}</th><td><pre tabindex="0">{c}</pre></td><td class="c">{copy("the command for " + k)}</td></tr>' for k, c in rows)
            rest = re.sub(r'<div class="tbl">.*?</div>', lambda m: f'<table class="ways">{trs}</table>', rest, flags=re.S)
        out.append(f'<section class="sys" aria-labelledby="{sid}">\n<header><h2 id="{sid}">{svg}{name}</h2>{links}</header>\n{rest.strip()}\n</section>')
    return "\n".join(out)


def limits(body):
    # Each limit's first sentence, up to its full stop or colon, is what it can't do.
    def one(m):
        t = m.group(1)
        k = re.match(r"((?:<code>.*?</code>|[^.:<]|\.(?=\w))+)([.:])\s*(.*)$", t, re.S)
        if not k:
            return m.group(0)
        rest = k.group(3)
        return f"<li><strong>{k.group(1)}</strong>" + (f"<span>{rest[0].upper() + rest[1:]}</span>" if rest else "") + "</li>"
    return re.sub(r"<li>(.*?)</li>", one, body, flags=re.S).replace("<ul>", '<ul class="nots">', 1)


# ---------- the release notes ----------
# docs/releases/vX.md is a release's notes and CHANGELOG.md its full list and its date. A new
# release needs nothing here: add both files' parts and rebuild.
def releases(repo, version):
    log = open(os.path.join(repo, "CHANGELOG.md"), encoding="utf-8").read()
    heads = list(re.finditer(r"^## \[(\d[^\]]*)\] - (\d{4})-(\d\d)-(\d\d)$", log, re.M))
    months = "January February March April May June July August September October November December".split()
    nav, arts, found = [], [], []
    for i, h in enumerate(heads):
        v = h.group(1)
        end = heads[i + 1].start() if i + 1 < len(heads) else len(log)
        changes = re.split(r"^\[[^\]]+\]: http", log[h.end():end], maxsplit=1, flags=re.M)[0].strip()
        sid = "v" + v.replace(".", "-")
        src = f"docs/releases/v{v}.md"
        full = ""
        if os.path.exists(os.path.join(repo, src)):
            notes = open(os.path.join(repo, src), encoding="utf-8").read()
            notes = re.sub(r"^## .+\n+", "", notes, count=1)
            notes = re.sub(r"^The full list is in \[CHANGELOG.*\n?", "", notes, flags=re.M).strip()
            body, _ = md(notes, src, prefix=sid + "-")
            changes_html, _ = md(changes, "CHANGELOG.md", prefix=sid + "-all-")
            n = len(re.findall(r"^- ", changes, re.M))
            full = f'\n<details class="full"><summary>Every change in {esc(v)} <span>{n}</span></summary>\n{changes_html}\n</details>'
        else:
            body, _ = md(changes, "CHANGELOG.md", prefix=sid + "-")
        body = body.replace("<p>", '<p class="lede">', 1)
        tag = '<span class="tag fix">Latest</span>' if v == version else '<span class="tag">Test release</span>' if "-" in v else ""
        day = f"{int(h.group(4))} {months[int(h.group(3)) - 1]} {h.group(2)}"
        nav.append((sid, f"{esc(v)} <small>{int(h.group(4))} {months[int(h.group(3)) - 1][:3]}</small>"))
        arts.append(f"""<section class="release" aria-labelledby="{sid}">
<header><h2 id="{sid}">{esc(v)}</h2>{tag}<p><time datetime="{h.group(2)}-{h.group(3)}-{h.group(4)}">{day}</time><a href="{REPO_URL}/releases/tag/v{v}">Downloads and checksums</a></p></header>
{body}{full}
</section>""")
        found.append((v, sid, body))
    return nav, "\n".join(arts), found


# ---------- the search index ----------
def plain(h):
    h = re.sub(r"<thead>.*?</thead>", "", h)
    return re.sub(r"\s+", " ", html.unescape(re.sub(r"<[^>]+>", " ", re.sub(r"</?(?:code|strong|em|b|i|a)\b[^>]*>", "", h)))).strip()


def entries(kind, title, url, body):
    # One entry for the page and one for each heading in it, so a result lands on the right part.
    parts = re.split(r'<h[23] id="([^"]+)">(.*?)</h[23]>', body)
    out = [dict(k=kind, t=title, u=url, x=plain(parts[0]))]
    for i in range(1, len(parts), 3):
        out.append(dict(k=kind, p=title, t=plain(parts[i + 1]), u=f"{url}#{parts[i]}", x=plain(parts[i + 2])))
    return out


def nav_of(toc):
    return '  <nav class="toc" aria-label="On this page"><span class="lab">on this page</span>' + "".join(f'<a href="#{s}">{t}</a>' for s, t in toc) + "</nav>\n"


def build(repo, head, foot, base, version):
    urls, index = [], []

    def write(d, page, script=""):
        out = os.path.join(repo, "site", d["out"])
        os.makedirs(out, exist_ok=True)
        with open(os.path.join(out, "index.html"), "w", encoding="utf-8") as f:
            f.write(new_tab(head.format(title=f"{d['title']} · unbotch", desc=esc(d["desc"]), url=f"{base}{d['out']}/", up="../", base=base) + page + foot.format(up="../").replace("</body>", script + "</body>")))
        urls.append(f"{base}{d['out']}/")

    for d in DOCS:
        text = open(os.path.join(repo, d["src"]), encoding="utf-8").read()
        if "section" in d:
            text = section(text, d["section"])
        else:
            text = re.sub(r"^# .+\n+", "", text, count=1)  # the page gives its own title
        if d["out"] == "install":
            text = systems(text)
        body, toc = md(text, d["src"], rows_ids=d["out"] == "problems")
        words = body  # what search reads, without the buttons
        if d["out"] == "limits":
            words = body = limits(body)
        if d["out"] == "install":
            body = install(body)
        if d["out"] == "problems":
            words = body = re.sub(r"<td>(FIX|EXPLAIN|CAN&#x27;T SEE)</td>", lambda m: f'<td><span class="tag{" fix" if m.group(1) == "FIX" else ""}">{m.group(1)}</span></td>', body)
        src_url = f"{REPO_URL}/blob/main/{d['src']}"
        if "section" in d:
            src_url = REPO_URL + "#" + slug(d["section"].lstrip("# "))
        nav = nav_of(toc) if len(toc) >= 3 else ""
        side = ""
        if not nav:
            others = "".join(f'<a href="../{o["out"]}/">{esc(o["title"])}</a>' for o in DOCS if o["out"] != d["out"])
            side = f'  <aside class="doc-side" aria-label="More docs"><span class="lab">more docs</span>{others}<a href="../errors/">The errors it knows</a><a href="../releases/">Release notes</a></aside>\n'
        write(d, f"""<article class="doc w{' has-toc' if nav else ' has-side'}">
  <header class="doc-h">
    <p class="kicker"><a href="../">unbotch</a> · from <a href="{src_url}">{esc(d['src'])}</a></p>
    <h1>{esc(d['title'])}</h1>
  </header>
{nav}  <div class="doc-b">
{body}
  </div>
{side}</article>
""", '<script src="../sections.js?v=13"></script>\n' if d["out"] == "install" else "")
        index += entries("docs", d.get("find", d["title"]), d["out"] + "/", words)

    toc, arts, found = releases(repo, version)
    d = dict(out="releases", title="Release notes", desc="What changed in each release of unbotch, newest first, with every change listed.")
    write(d, f"""<article class="doc w has-toc rels">
  <header class="doc-h">
    <p class="kicker"><a href="../">unbotch</a> · {len(found)} releases</p>
    <h1>Release notes</h1>
  </header>
{nav_of(toc).replace("On this page", "Releases").replace("on this page", "releases")}  <div class="doc-b">
{arts}
  </div>
</article>
""")
    index.append(dict(k="releases", t="Release notes", u="releases/", x=d["desc"]))
    for v, sid, body in found:
        index.append(dict(k="releases", p="Release notes", t=f"unbotch {v}", u=f"releases/#{sid}", x=plain(body)))
    return urls, index


def new_tab(page):
    # Every link to GitHub opens in a new tab, except a download, which never leaves the page.
    def one(m):
        a = re.sub(r' (?:target|rel)="(?:_blank|noopener)"', "", m.group(0))
        return a if "/releases/latest/download/" in a else a[:-1] + ' target="_blank" rel="noopener">'
    return re.sub(r'<a [^>]*href="https://github\.com/[^"]*"[^>]*>', one, page)
