# How well `unbotch plan` reads real projects

**Seen and unseen.** The first set below (20 projects) is *seen*: the fixes were made for those
projects, so their score flatters the scanner. The real measure is the *unseen* sets in the
next section, chosen and committed before any scan.

## Unseen set A: chosen before scanning

Picked and committed on 2026-12-23, before any of them was cloned or scanned. They'll be
scored with the code exactly as it is at this commit, with no changes, and that's the real
score. Then general fixes may follow, and a third set (B) of 10 new projects is scored once,
with no fixes after it.

**How each plan is judged**, decided now, against the project's README (or its config when the
README says nothing). A plan is **fully right** only if all of these hold:
- every runnable part is found, and nothing extra;
- install, run and port are right for each part;
- the needed services are all there, and none is made up;
- the one-time setup steps the README lists are there.

A plan that misses only a setup step counts as **not** fully right. Otherwise it's **partly
right**, or **wrong** if a part is missing or its run command is wrong.

MERN or Next.js:
1. bradtraversy/proshop-v2
2. bradtraversy/mern-tutorial
3. burakorkmez/mern-ecommerce
4. piyush-eon/mern-chat-app
5. shadcn-ui/next-template
6. vercel/nextjs-postgres-auth-starter

Go:
7. traefik/whoami
8. eddycjy/go-gin-example
9. qiangxue/go-rest-api
10. ThreeDotsLabs/wild-workouts-go-ddd-example
11. charmbracelet/glow
12. thangchung/go-coffeeshop

Python:
13. nsidnev/fastapi-realworld-example-app
14. testdrivenio/django-on-docker
15. greyli/bluelog
16. taigaio/taiga-back

Java:
17. spring-guides/gs-rest-service
18. jhipster/jhipster-sample-app
19. callicoder/spring-boot-mysql-rest-api-tutorial
20. apache/commons-lang

Replaced before scanning, without looking at their contents: helloflask/bluelog (gone; its
author's greyli/bluelog instead), square/okhttp (it now resolves to another owner's
repository), and saleor/saleor (very large; taigaio/taiga-back instead).

### Set A result: 7 of 20 fully right (unseen, no code changes)

Scanned with the code at commit 5a38381, exactly as committed with the list above. **This is
the real score: 7 fully right, 11 partly right, 2 wrong.** The seen set's 13 of 20 was
flattered by fixes made for those projects.

| # | Project (commit) | Verdict | What's wrong |
|---|------------------|---------|--------------|
| 1 | proshop-v2 (e23e3a8) | partly | says pnpm: pnpm-lock.yaml sorts first, but package-lock.json is there too and the README uses npm |
| 2 | mern-tutorial (2580969) | right | |
| 3 | mern-ecommerce (3cccaac) | right | the README documents build and start; the plan's dev commands, ports, MongoDB and Redis are right |
| 4 | mern-chat-app (ae4103f) | partly | backend port missed (only from the environment; the frontend's proxy says 5000); yarn, where the README says npm |
| 5 | next-template (d117bd0) | right | |
| 6 | nextjs-postgres-auth-starter (fde8ecf) | right | |
| 7 | whoami (1ce75d0) | partly | port 80 missed: a flag default, two digits |
| 8 | go-gin-example (4f5174c) | partly | MySQL missed: its driver is `// indirect` in go.mod but used through gorm's dialect; port 8000 in conf/app.ini missed |
| 9 | go-rest-api (c310133) | partly | port in config/local.yml missed; README setup (make db-start, make testdata) missing |
| 10 | wild-workouts (8ecfcdf) | partly | the three services are right; tools/c4 listed as a part; Firestore unknown; ports from env missing; README runs it with docker-compose |
| 11 | glow (6ede681) | right | a command-line program, so `go run .` is right; but the part is named v3, after the module's /v3 |
| 12 | go-coffeeshop (22d3319) | partly | the six services are right; ports (from config) missing; proxy and web wrongly need PostgreSQL and RabbitMQ (one shared go.mod) |
| 13 | fastapi-realworld (029eb77) | wrong | "only libraries": the app is `app = get_application()`, not a `FastAPI(` line |
| 14 | django-on-docker (26be9cd) | partly | "needs" PostgreSQL though its settings fall back to sqlite3; README runs it with docker-compose and .env.dev |
| 15 | bluelog (18859a4) | wrong | "only libraries": `Flask('bluelog')`, not `Flask(__name__)`, so .flaskenv was never read; setup `flask forge` missing |
| 16 | taiga-back (105f952) | partly | PostgreSQL right; RabbitMQ (Celery's amqp broker) missed; Redis doubtful; tests use pytest (pytest.ini), not manage.py test |
| 17 | gs-rest-service (331517b) | partly | a guide with four alternative copies; the README runs only `complete`, but all four are listed to start together, all on 8080 |
| 18 | jhipster-sample-app (cd6f935) | right | Angular on 4200 after Spring on 8080; dev uses in-memory H2 |
| 19 | spring-boot-mysql tutorial (842e644) | partly | run, port and MySQL right; the README's "create the database" step missing |
| 20 | commons-lang (9f8fbc0) | right | a library |

Most common mistakes: ports kept in config files or flags (5 projects); needs wrong both
ways (6); apps found only by a narrow pattern (2 missed entirely); setup steps only the
README knows (4).

## Unseen set B: chosen before scanning, scored once

After set A's score, the scanner got 17 general fixes (each with its own made-up test in
scanfix_test.go, seen failing first). Set A is *seen* from then on. Set B is 10 more new
projects, listed here and committed before any of them was cloned. They'll be scanned once,
with the code at this commit, judged by the same rule as set A, and there will be **no fixes
after it**.

**Gate for Task 9**: if fewer than 5 of these 10 are fully right (a plan missing only a setup
step counts as not right), unbotch up won't be started.

1. vercel/chatbot (Next.js; was vercel/ai-chatbot)
2. adrianhajdin/project_3D_developer_portfolio (Vite, React)
3. ixartz/Next-js-Boilerplate (Next.js)
4. go-chi/chi (Go)
5. benbjohnson/wtf (Go; instead of pocketbase/pocketbase, archived and very large)
6. gofiber/boilerplate (Go)
7. miguelgrinberg/flask-celery-example (Python)
8. cookiecutter/cookiecutter (Python)
9. khoubyari/spring-boot-rest-example (Java)
10. spring-petclinic/spring-petclinic-rest (Java)

### Set B result: 6 of 10 fully right (unseen, scanned once, no fixes after)

Scanned once with the code at commit c56d795. **6 fully right, 4 partly right, 0 wrong.** The
gate for unbotch up (5 of 10) is passed.

**One judgement decides the gate, so it's stated here.** Creating a `.env` file is counted as
configuration, not as a setup step: Task 7 defined setup as one-time steps like migrations and
seed data, unbotch up checks `.env` on its own, and set A was judged the same way. If a
README's "create a .env file" counted as a setup step, the chatbot and the 3D portfolio would
fail, and set B would score **4 of 10, under the gate**.

| # | Project (commit) | Verdict | What's wrong |
|---|------------------|---------|--------------|
| 1 | vercel/chatbot (a8989b5) | right | pnpm install, db:migrate as setup, dev on 3000, PostgreSQL and Redis as .env.example lists (the port came from playwright.config.ts, which happens to agree) |
| 2 | 3D developer portfolio (9985e4b) | right | its README also has you create a .env (see above) |
| 3 | Next-js-Boilerplate (bdb82ed) | partly | port 3008 from playwright.config.ts (README: 3000); "needs" PostgreSQL though its dev script starts a file-based database itself |
| 4 | go-chi/chi (7a71d40) | right | a library; its _examples left out |
| 5 | benbjohnson/wtf (05bc90c) | partly | wtfd, the server, has no port; wtf (a client) and wtf-storybook (a dev tool) are listed as parts |
| 6 | gofiber/boilerplate (c1d7e56) | right | port 3000 from a flag default |
| 7 | flask-celery-example (76f785e) | partly | the Celery worker, a second process in the README, is missing |
| 8 | cookiecutter (c88fbe9) | partly | a command-line tool and library: `python __main__.py` works, but it's used as `cookiecutter <template>` |
| 9 | spring-boot-rest-example (c10defe) | right | port 8090, in-memory H2 |
| 10 | spring-petclinic-rest (476026a) | right | port 9966, in-memory H2 |

Still wrong most often: ports taken from test configs (playwright), helper programs (clients,
dev tools, workers) told apart from the main one, and background workers that need their
own process.

### All the scores

| Set | Seen or unseen | Fully right |
|-----|----------------|-------------|
| First 20 (below), after the fixes made for them | seen | 13 of 20 |
| Set A, before any fix for it | **unseen** | **7 of 20** |
| Set A, after its 17 fixes (re-judged quickly) | seen | about 12 of 20 |
| Set B, scanned once, no fixes after | **unseen** | **6 of 10** (4 of 10 if creating .env counted as setup) |
| Set C, larger projects, scanned once | **unseen** | **1 of 10** |
| Set D, Ruby and PHP, scanned once | **unseen** | **4 of 10** |
| Set E, .NET, scanned once | **unseen** | **0 of 10** |
| Set F, mixed, scanned once | **unseen** | **1 of 6** |

Sets A and B together are the README's 13 of 30, and sets C to F its 6 of 36. Counting only the Ruby,
PHP and .NET projects of C to F, it's 4 of 22. All were unseen when scored; none is any more.

## Unseen set C: larger projects, chosen before scanning

Picked and committed on 2026-12-29, after the fixes for 0.9 and before any of them was cloned
or scanned. Sets A and B were mostly small apps and starters; these are larger programs people
host themselves. Scanned once with the code at commit bf7a048, judged by the same rules.

1. outline/outline
2. linkwarden/linkwarden
3. ether/etherpad-lite
4. requarks/wiki
5. miniflux/v2
6. knadh/listmonk
7. searxng/searxng
8. netbox-community/netbox
9. dani-garcia/vaultwarden
10. halo-dev/halo

### Set C result: 1 of 10 fully right (unseen, scanned once)

**1 fully right, 8 partly right, 1 wrong.** Larger projects are much harder than sets A and B:
their ports, drivers and helper packages sit further from where a scan looks first.

| # | Project (commit) | Verdict | What was wrong |
|---|------------------|---------|----------------|
| 1 | outline (797cab9) | partly | migration listed four times, once for tests and once to make a new one |
| 2 | linkwarden (3bfe4e5) | partly | PostgreSQL missing (its schema is in another package); the Prisma package listed as a part |
| 3 | etherpad (847f800) | right | `pnpm run dev` on 9001, no database needed |
| 4 | wiki (67b8d24) | partly | backend's port missing; an address shown in a help text taken as a remote database |
| 5 | miniflux (39078c5) | partly | port 8080 missing |
| 6 | listmonk (f1ab9b3) | partly | the database's port taken as the app's, which also hid that it needs PostgreSQL |
| 7 | searxng (66aa12c) | partly | port 5000 (its settings say 8888); search engines it can query listed as needs |
| 8 | netbox (f0c1444) | partly | no install step (requirements.txt is a folder up); Redis missing |
| 9 | vaultwarden (967a1c7) | wrong | `cargo run` stops: build.rs asks for `--features sqlite`; port missing |
| 10 | halo (8ce189d) | partly | port 8080 (it's 8090); eight libraries listed as parts |

General fixes followed for every row except parts of wiki's, so set C now counts as seen.
Each has a small test in internal/plan/realplans_test.go. The next score needs new projects.

## Unseen set D: Ruby and PHP, chosen before scanning

Ten known Rails, Laravel and Symfony projects, picked by name before `unbotch plan` had seen any
of them, and scanned once with the code at 5b73d9b. Judged by reading each project's own files, not by
running them.

| Project | Commit | Result | What was wrong |
|---|---|---|---|
| mastodon/mastodon | aa68118 | right | |
| forem/forem | e249916 | right | |
| monicahq/monica | f2c5ab2 | right | |
| firefly-iii/firefly-iii | 37a3ffe | right | |
| chatwoot/chatwoot | efb09ab | partly | Elasticsearch as a need: a search gem it can run without |
| lobsters/lobsters | 3e3dd89 | partly | nothing says config/database.yml has to be copied from its sample |
| huginn/huginn | 9f08167 | partly | MySQL missing: its adapter is behind a setting |
| BookStackApp/BookStack | 173fd86 | partly | MySQL missing: only the config names it |
| koel/koel | ced42e9 | partly | the JavaScript part was said to need MySQL |
| symfony/demo | 2057831 | partly | no test command: phpunit.dist.xml wasn't known |

General fixes followed for every row except lobsters's, so set D now counts as seen.

## Unseen set E: .NET, chosen before scanning

Ten known .NET projects, picked by name before `unbotch plan` had seen any of them, and scanned
once with the first version of its .NET support. Judged by reading each project's own files, not
by running them.

| Project | Commit | Result | What was wrong |
|---|---|---|---|
| gothinkster/aspnetcore-realworld-example-app | dc4c19f | partly | it needs a signing key that `make run-local` makes, and that puts it on port 5050 |
| nopSolutions/nopCommerce | ed8c087 | partly | nothing says it needs a database, which its installer asks for |
| jellyfin/jellyfin | 8d9b2e8 | partly | two fuzzing programs listed as parts |
| dotnet-architecture/eShopOnWeb | 4da8212 | partly | its Blazor pages listed apart from the web project that serves them |
| Jackett/Jackett | 92ce2d3 | partly | the port, and Windows-only and updater programs listed as parts |
| kgrzybek/modular-monolith-with-ddd | 91c8ef2 | partly | SQL Server missing |
| jasontaylordev/CleanArchitecture | daf46a6 | partly | listed what its Aspire host starts, and a test host |
| ardalis/CleanArchitecture | 871e44b | partly | the same, and a README example of adding a migration as a setup step |
| dotnet/eShop | f75cb1d | partly | the same, and tests that use MSTest's SDK as parts |
| bitwarden/server | 3d2177d | partly | the same, and a benchmark as a part |

General fixes followed for all but nopCommerce, Jackett, the realworld app and modular-monolith-with-ddd, so set E now
counts as seen.

## Unseen set F: mixed, chosen before scanning

Picked by name and scanned once with the code at e384df8, before 0.9.0. Twelve were picked, but six
turned out to have been scanned in an earlier set, so only the other six count. Judged by reading
each project's own files, not by running them.

| Project | Commit | Result | What was wrong |
|---|---|---|---|
| tiangolo/sqlmodel | a33a1f8 | right | |
| flarum/flarum | c367542 | partly | nothing says it needs a database, which its installer asks for |
| paperless-ngx/paperless-ngx | 720ddf5 | partly | its worker, which reads the documents, is missing |
| redmine/redmine | f4920e4 | partly | nothing says config/database.yml has to be copied from its sample |
| sissbruecker/linkding | 33a9c58 | partly | the script that bundles its front end is missing |
| TandoorRecipes/recipes | d82c940 | partly | Redis as a need, and its front end has to start first |

No fixes were made for these, so set F can still be scored again, but isn't unseen any more.

## Seen set: the projects the first fixes were made for

20 public projects, cloned with `git clone --depth 1` into a temporary folder outside this
repository, scanned with `unbotch plan`, and then deleted. Nothing in them was installed,
built or run. Each plan was judged against the project's own README (or, where the README
says nothing, its config files).

The scan was run twice: once to find mistakes, then again after fixing them. Every fix is
general, never a special case for one project. Each has its own made-up test in
`scanfix_test.go`, and was seen failing first.

## Summary

- **Before the fixes:** 6 of 20 plans were fully right.
- **After:** 13 are fully right, 3 more are right except for a one-time setup step
  (RUN.md has no key for those yet), and 4 are partly right. None is wholly wrong.
- **What it can't do yet:** setup steps (migrations, seed data, copying `.env.example`)
  aren't captured, and a part has only one port, so a root script that starts both a
  frontend and a backend shows only one of them.

## The 21 general fixes the scan led to

1. Parts started by a root script keep their own install when there are no workspaces (proshop).
2. A port at the end of a fallback chain, `PORT || OTHER || 8080` (hackathon-starter).
3. The Prisma schema where package.json says it is (Node RealWorld).
4. A `setup` script runs after the install (Remix indie stack).
5. `bun.lock`, bun's text lockfile (FastAPI template).
6. Test files don't give ports (gin RealWorld took one from a `_test.go`).
7. Only direct Go requirements are needs, not `// indirect` ones (go-clean-template).
8. Go ports kept in variables and config defaults (go-clean-arch, gin RealWorld, ardanlabs).
9. Go programs under tools, scripts and examples folders aren't parts (ardanlabs).
10. A Makefile `run` target is a C part only next to C or C++ sources (go-clean-template, ardanlabs).
11. Python requirements included with `-r` (flasky).
12. `FLASK_APP` from `.flaskenv`, and a package's `__init__` named as the package (microblog).
13. uv and poetry lockfiles at the project root (FastAPI template).
14. With H2 or HSQLDB in the build, database servers are optional (petclinic).
15. A plain Maven project is a program only if its build names a main class (gson).
16. Development requirements, not every file in `requirements/` (bakerydemo, flasky).
17. The top-level file that builds the Flask app is what `flask --app` names (flasky).
18. The same project always gives the same plan (Go's map order made reasons move).
19. NATS is a known service (go-clean-template).
20. A `sqlite:///` fallback makes PostgreSQL and MySQL drivers optional (microblog).
21. A program's port from `HTTP_PORT`, `SERVER_PORT` and similar (go-clean-template).

## Project by project

### Node

**bradtraversy/proshop_mern** (1d20b5b). Right. The README installs in the root and in
`frontend`, then `npm run dev` starts both with concurrently, backend on 5000, with MongoDB.
The plan has one part running `npm run dev`, install
`npm install && npm install --prefix frontend` (fix 1; before, it missed the frontend
install), port 5000 and mongodb. The frontend's port 3000 isn't shown: a part has one port.

**adrianhajdin/project_mern_memories** (9c2c416). Right from the start. Client (Create React
App, 3000) and server (5000, MongoDB), each `npm install` and `npm start`, as the README
says. The client waits for the server, from its package.json proxy.

**sahat/hackathon-starter** (45829bb). Right. `npm install`, `npm start`, MongoDB, port 8080
as the README says. The port was missed before fix 2.

**hagopj13/node-express-boilerplate** (179ae84). Right from the start. `yarn install`,
`yarn dev`, port 3000 from `.env.example`, MongoDB, `yarn test`. The README's
`cp .env.example .env` step isn't captured.

**gothinkster/node-express-realworld-example-app** (30b68e1). Right except a setup step.
`npm install`, `npm start` (which is `nx serve`, as the README runs), port 3000, PostgreSQL
(found after fix 3). The README's `npx prisma migrate deploy` isn't captured.

**shadcn-ui/taxonomy** (298a885). Right from the start. `pnpm install`, `pnpm dev`, Next.js
on 3000, MySQL from the Prisma schema. The README's database is PlanetScale, a hosted
MySQL, so "needs mysql" means a MySQL URL rather than a local server.

**remix-run/indie-stack** (56abb93). Partly right. `npm install && npm run setup`, then
`npm run dev`, which matches the README after fix 4. SQLite, so no needs. The port (5173,
Vite's default) is a guess the README doesn't confirm, and `remix.init`, the template's own
init script, is listed as a library, which is noise.

### Go

**gothinkster/golang-gin-realworld-example-app** (de2be2a). Right. `go run .` (the README
runs `go run hello.go`, the same package), port 8080 from `hello.go`, SQLite. Before fix 6
the port came from a test file.

**bxcodec/go-clean-arch** (e06c6d0). Right except a setup step. `go run ./app`, port 9090
(fix 8), MySQL. The README's own way is `make up` with docker compose, and it needs
`article.sql` loaded into MySQL first, which the plan can't express.

**evrone/go-clean-template** (6ec2e3e). Right. `go run ./cmd/app` (what `make run` does),
port 8080 from `.env.example` (fix 21), PostgreSQL, RabbitMQ and NATS: the services
`make compose-up` starts. Before fixes 7, 10 and 19 it also "needed" MongoDB and MySQL
(indirect test dependencies), missed NATS, and listed `make run` as a second part.

**spf13/cobra** (7e34714). Right from the start: a library, nothing to run.

**ardanlabs/service** (1bb579c). Partly right. Services auth (6000), sales (3000) and
metrics (4010) with PostgreSQL, and the admin frontend (pnpm, Vite), match the code's
defaults. The tools under `api/tooling` aren't listed any more (fix 9). But the README runs
everything in a local Kubernetes cluster (`make dev-up`), and running the services with
`go run` also needs keys and config the plan doesn't know.

### Python

**wagtail/bakerydemo** (b9db427). Right except a setup step.
`pip install -r requirements/development.txt` (the README's command, after fix 16), then
`python manage.py runserver` on 8000, SQLite. The README's `migrate` and `load_initial_data`
steps aren't captured. After fix 11 alone, the plan wrongly said PostgreSQL and Redis,
from the production requirements; fix 16 corrected that.

**fastapi/full-stack-fastapi-template** (7578e89). Partly right. The root part (`bun install`,
`bun run dev`, which starts the frontend) and the backend (`uv sync`, uvicorn on 8000,
PostgreSQL) match the development guide, after fixes 5 and 13. But:
- the frontend's port 5173 isn't shown (it's folded into the root part);
- the root part lists PostgreSQL, which is really the backend's;
- Mailpit isn't known;
- the backend's prestart (migrations) isn't captured;
- nothing says the frontend should wait for the backend.

**miguelgrinberg/microblog** (a975ef6). Partly right. The README only points to the
tutorial. `flask run` with `FLASK_APP` from `.flaskenv` (fix 12), port 5000, and SQLite by
default (fix 20) are right. Redis is listed because the app uses it for background jobs.
The web pages work without it, so "needs" is too strong there.

**psf/requests** (76dfda3). Right from the start: a library.

**miguelgrinberg/flasky** (3beedd6). Partly right. Before the fixes it found nothing to run.
Now: `pip install -r requirements/dev.txt`, `flask --app flasky run` on 5000 (fixes 11, 16
and 17). The test command is wrong: flasky's own is `flask test`, a custom command; pytest
would find its unittest tests, but that's not what the project uses.

### Java

**spring-projects/spring-petclinic** (3be767b). Right. `./mvnw spring-boot:run` on 8080,
nothing needed. Before fix 14 it "needed" MySQL and PostgreSQL, which are optional profiles
next to the default in-memory H2.

**gothinkster/spring-boot-realworld-example-app** (ee17e31). Right from the start.
`./gradlew bootRun` on 8080, SQLite, as the README says.

**google/gson** (e44a74a). Right: libraries only. Before fix 15 the example and benchmark
`main()` methods in `extras` and `metrics` made them parts.
