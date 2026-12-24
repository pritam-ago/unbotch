# Real projects: the first run

`unbotch up` ran on 10 public MERN and Next.js projects, chosen and committed before any was tried ([ci/real-projects.txt](../../ci/real-projects.txt)). The run was [51407843833](https://github.com/pritam-ago/unbotch/actions/runs/51407843833), on main at 5e5e85b, on Linux runners. It answered "y" to every question, with no secrets or .env values added.

A project counts as **runs** when every port in unbotch's plan answers within 15 minutes. Nothing in unbotch was changed to make a project pass. The scores are as they came out.

**Score: 3 of 10 run.** Of the 3, one has a backend running without its database (Yogndrr), so the app itself works in 2.

| # | Project | Every part started? | Where it stopped | What unbotch said | Right? | Cause |
|---|---|---|---|---|---|---|
| 1 | mohamedsamara/mern-ecommerce | No (0 of 1) | A setup step taken from a README example: `npm run seed:db [email] [password] // This is just an example.`, which fails: missing script | "mongo already exists … won't start it as it is". Nothing existed: Compose's warning about the obsolete `version:` line was read as a container ID. The setup step came from README prose | **Wrong** | unbotch |
| 2 | shamahoque/mern-social | No (0 of 1) | `yarn install`: the project requires Node exactly 13.12.0 (`engines`); the runner has 22 | "install failed, so it won't run", with no reason given | Partly: true, but no cause | The project |
| 3 | cefjoeii/mern-crud | No (0 of 2) | The server runs `node --env-file=.env`; the project has no `.env` and no example. react-src was skipped: both parts want port 3000 | "I don't recognise this error"; "mern-crud wants port 3000 too" | Partly: the port clash is right; the .env failure isn't explained | The project (no .env, no example) |
| 4 | Yogndrr/MERN-School-Management-System | **Yes** (2 of 2), every port answers | The backend runs without a database: `MongooseError: The uri parameter … got "undefined"` (no backend `.env` in the project) | Nothing about that error | Partly: everything it said was right; it missed the database error | Missing secret or .env value |
| 5 | HuXn-WebDev/MERN-E-Commerce-Store | No (0 of 1) | `npm run dev`: `sh: Syntax error: Unterminated quoted string`. The project's dev script lacks a closing quote | "I don't recognise this error" | Partly: honest, but didn't point at the script | The project |
| 6 | krishnaacharyaa/wanderlust | No: frontend up (5173), backend crashed | Backend: `JWT_SECRET is not defined` | Named the variable and its line, but said "it isn't in a .env file here either" without pointing at `backend/.env.sample`. Also "the program itself suggests: npx tsx server.ts" (nodemon's own command line, not advice). The plan expects port 8080 from the sample, which isn't in effect | Partly | Missing secret (a sample exists) |
| 7 | raj074/mern-social-media | No (0 of 2) | `sh: 1: nodemon: not found`: nodemon isn't a dependency (expected installed globally). The client waits for it, so it was skipped | "I don't recognise this error" | Partly: honest, but a missing tool should be explained | The project |
| 8 | RishiBakshii/mern-ecommerce | No: backend up (8000), frontend didn't install | Frontend: `npm install` ERESOLVE peer-dependency conflict. The backend runs with `MONGO_URI` undefined (no .env, no example) | "install failed, so it won't run"; nothing about the database error | Partly | The project (peer conflict), plus a missing secret |
| 9 | hoangvvo/nextjs-mongodb-app | **Yes** (1 of 1) | n/a | Started MongoDB in a container; the page compiled and served | Yes | n/a |
| 10 | FaztWeb/nextjs-mongodb-crud | **Yes** (1 of 1) | n/a | Same | Yes | n/a |

By cause:
- **unbotch:** 1 (#1).
- **The project:** 5 (#2, #3, #5, #7, #8).
- **A missing secret or .env value:** 2 (#4, #6), and also in #8.
- **Ran:** 2 with nothing in the way (#9, #10), plus #4.

What unbotch said:
- **Right:** 2.
- **Partly right:** 7. Usually it's true but stops short of the cause.
- **Wrong:** 1.

## Problems seen in more than one project
Most common first:

1. **A missing .env value isn't traced to where it would come from** (4: #3, #4, #6, #8). It misses a sample in a subfolder (#6), a missing `.env` named by `node --env-file` (#3), and a database address that's undefined (#4, #8).
2. **A database error while the app keeps running isn't noticed** (2: #4, #8). `MongooseError: The uri parameter to openUri() must be a string, got "undefined"` printed while the port answered, so the part looked ready.
3. **Shell errors inside npm scripts get "I don't recognise this error"** (3: #3, #5, #7). These are `node: .env: not found`, `Unterminated quoted string`, and `nodemon: not found`.
4. **An install failure isn't explained** (2: #2, #8). One is a Node version pinned in `engines`, the other an ERESOLVE peer-dependency conflict. npm and yarn name the way out themselves (`--legacy-peer-deps`, `--ignore-engines`).
5. **Create React App's `npm test` runs as a test step and fails with "No tests found"** (2: #4, #7). Only a warning, but noise.

One project only, but likely common elsewhere:
- **A compose file with `version:`** makes Compose print a warning that unbotch reads as a container ID (#1). Many compose files have that line.
- **A setup step taken from README prose** (#1).

## Problems found in the harness, fixed before this run
- **Runners shut down:** the script answered with `yes y`, an endless stream the terminal echoes into the log. In two runs, every runner where unbotch was busy shut down about 35 seconds in. With one answer a second (#36), the log stays at a few KB and the runners stay up.
- **Lost output:** unbotch's output only went to a file uploaded at the end, so a dead runner kept nothing. It now goes into the job's log as it happens (#35).
- **Wait longer than the job:** the 15-minute wait counted rounds and could outlast the job. It now ends by the clock (#35).
