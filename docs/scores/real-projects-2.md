# Real projects: the second run

After the fixes for what the first run showed, `unbotch up` ran once more, on branch `cra-tests-nodemon` at 7c5ce42. It ran on two lists:
- **The new ten:** chosen by a rule written down before any search, and committed before any was tried ([ci/real-projects-new.txt](../../ci/real-projects-new.txt)). Run [51425796959](https://github.com/pritam-ago/unbotch/actions/runs/51425796959).
- **The old ten**, from the first run. Run [51425826686](https://github.com/pritam-ago/unbotch/actions/runs/51425826686).

Only the new ten count. Each run used Linux runners, answered "y" to every question, and had no secrets. I read every log and judged it by hand. Nothing was fixed after seeing the scores.

The goal for the new ten was 0 wrong, and at least 8 that either really work or give the correct reason and next step.

## The new ten: the score

**Missed.**
- **Really work:** 0. One project answers on its port, but its database is very likely not connected.
- **Correct reason and next step:** 1.
- **Wrong:** 2.
- **Partly right:** 7.

| # | Project | Did it start? | Where it stopped | What unbotch said | Judged |
|---|---|---|---|---|---|
| 1 | jigar-sable/instagram-mern | No | `sh: 1: nodemon: not found`. nodemon isn't a dependency | Named it, said package.json doesn't list it, and gave the install command | **Right**: correct reason and next step |
| 2 | aelassas/bookcars | Partly: mobile up; backend crashed; admin and frontend not | Backend: `EACCES: permission denied, mkdir '/var/www/cdn'`, a path from its sample .env. Also its compose file publishes MongoDB on 27018, and the app expects 27017 | The refused path and its line, but not the setting to change. It warned that the ports differ, then started Compose's MongoDB and called it ready, though the app couldn't reach it | Partly right |
| 3 | shamahoque/mern-marketplace | No | `yarn run build`: the project pins Node 13.12.0 | Explained the pin and offered yarn's way past it for the install. The build then failed on the same pin, with no explanation | Partly right |
| 4 | georgesimos/cinema-plus | No | node-sass's native build fails on Node 22 | "a package builds native code, and that build failed", needing a compiler or a version for this Node. It didn't name node-sass; the root build failure went unexplained | Partly right |
| 5 | Dokploy/dokploy | No | pnpm isn't on the runner; the Go agent needs DOKPLOY_URL | Both right, but no way to get pnpm | Partly right |
| 6 | Portabase/portabase | No | pnpm isn't on the runner | Right, but no way to get pnpm | Partly right |
| 7 | marclou/mailcheap | No | `npm install` was still running at the 15-minute limit. Many secrets are empty in `.env` | Created .env from the sample and listed the empty secrets. Nothing while the install ran | Partly right |
| 8 | linnovate/mean | No | Compose's `mongo:4.2` publishes no port; `yarn install` was still running at the limit | "mongo still isn't ready after 1m30s". False: the ready check uses `mongosh`, which mongo 4.2 doesn't have | **Wrong** |
| 9 | madhums/node-express-mongoose-demo | Started, but its port never opened | `.env` points at `mongo:27017`, a Compose service name that only resolves inside Compose's network | "MongoDB at mongo:27017 … is on another machine". Then: "EAI_AGAIN: a failure for now, not a wrong name; check that you're online". The name is the problem: start the compose file's mongo and use 127.0.0.1 | **Wrong** |
| 10 | afteracademy/nodejs-backend-architecture-typescript | Yes, port 3000 answers | MongoDB and Redis at Compose names (`mongo`, `redis`). Its tests couldn't reach the database, so the app very likely can't either | Flagged both as unreachable, but called them "on another machine" | Partly right. Not counted as really working |

## The old ten (not counted)

Every part started in 4 of the old ten (3 in the first run):
- **hoangvvo and FaztWeb** run as before.
- **Yogndrr and RishiBakshii:** their backends answer. unbotch now says, correctly, "running, but its database isn't connected", and names the setting (`MONGO_URL`) the code passes.

Elsewhere:
- **Explained now:**
  - mern-crud's `node --env-file=.env` with no .env, listing the settings the code reads;
  - HuXn's open quote in its dev script;
  - raj074's nodemon missing from package.json;
  - the pinned Node in mern-social.
- **Samples found:** `server/.env.example` in mohamedsamara and `backend/.env.sample` in wanderlust, both offered as .env.
- **Wanderlust:** the install was still running at the limit. In the first run it took about a minute.
- **RishiBakshii:** the peer-conflict detail named the wrong pair ("@emotion/react wants react >=16.8.0, the project has react@17.0.2", which isn't a conflict). It took the first peer line npm printed, not the conflicting one.

## What the new ten show, most common first

1. **Compose service names as hosts** (`mongo:27017`, `redis:6379`) in a sample .env (2: #9, #10). unbotch calls them another machine, or a DNS hiccup. The cause is that they only resolve inside Compose's network.
2. **Installs that run long show nothing** (2 new and 1 old: #7, #8, wanderlust). The install's output is kept until it ends, so a slow or stuck install is silent.
3. **pnpm missing, with no way to get it** (2: #5, #6). `corepack enable` or `npm install -g pnpm` would be the step.
4. **The explanation stops at the first failure of a kind** (2: #3, #4). A later step failing for the same reason (a build after the install) gets only "failed, so it won't run".
5. **Ready checks that assume a modern image** (1: #8). `mongosh` isn't in mongo 4.x, so a ready database is called not ready.
6. **A path from a sample .env the user can't create** (1: #2). The refused path is named, but not the setting it comes from.

The logs, cleaned of colour codes and echoed answers, are kept outside the repository. The raw logs are on each workflow run.
