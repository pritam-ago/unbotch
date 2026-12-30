# Common setup and run problems

The 100 setup and run problems this list covers, for Node (MERN, Next.js) and Go projects, and 5 more
(101 to 105) found on 2026-12-29 by running fresh starter projects (Vite, Next.js, Angular, Express,
Flask, Spring Boot and others) the way someone learning to code would. 25 more (106 to 130) are errors unbotch didn't
know in 449 public projects it was run on, on 2026-12-30: Python, C and C++, Java, .NET, Ruby, Go and
eight more languages. Those 30 are scored as work on.

**Where the error text comes from.** Each error text was searched on GitHub issues, and is shown
only where it was found word for word in the linked issue, its title or a comment. Where it
wasn't found, the entry says **unverified**: the text is a search phrase, not a quote.

**How often.** From how many GitHub issues mention the text: common (2000 or more), sometimes
(300 to 1999), rare (under 300). It's a rough measure: short texts match more issues.

**What unbotch can do**, judged from how the problem shows up: **FIX** (it can change the
setup to fix it, asking first), **EXPLAIN** (it can say the cause; the change is yours), or
**CAN'T SEE** (it happens where unbotch doesn't look, like the browser).

**Work on / held back.** A random 70 are worked on; 30 are held back to score once, untouched.
The split was made with a fixed seed (20261223) and committed before any work on them.

**No longer held back in full.** The held-back score, 10 of 28 fixed or explained and 3 wrong, was
taken on 2026-12-23, before any rule was written for them. Since then 6, 9, 14, 22, 44, 69, 72, 84, 86 and
97 have had rules or fixes that cover them, so a higher score on this set now doesn't show how unbotch
does on a problem it hasn't seen. A new set will be drawn for that.

**The scores, by release.** Fixed or explained, from the `break` job in CI, on Windows. Of the first 100, 10 can't
be scored there: they need a browser, the network or another Node.js, or don't fail on that machine.
Problems 101 to 130 were added later and aren't in this table; 0.11.0 explains all 30.

| Version | Rules written for them (62) | Held back (28) |
|---|---|---|
| First scoring, 2026-12-23 | 51, wrong 1 | **10, wrong 3** |
| 0.6.0 | 51, wrong 1 | 11, wrong 3 |
| 0.7.0 | 52, wrong 1 | 12, wrong 3 |
| 0.8.0 | 60, wrong 1 | 14, wrong 3 |
| 0.9.0 | 61, wrong 0 | 18, wrong 0 |
| 0.10.0 | 61, wrong 0 | 20, wrong 0 |
| 0.11.0 | 61, wrong 0 | 20, wrong 0 |

Only the 10 is a score on problems it hadn't seen.

**What "explained" means.** The answer had at least one word a right answer needs. It's a check a
program can make, not a person's judgement. Most problems replay the error text, which tests that
unbotch recognises it, not that it checks the machine well.

## Ports

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 1 | A port is already in use | `listen EADDRINUSE: address already in use` | [issue](https://github.com/shardeum/bug-reporting/issues/742) | common | FIX | work on |
| 2 | No permission to listen on a port | `Error: listen EACCES: permission denied` | [issue](https://github.com/ecomfe/tempad-dev/issues/204) | sometimes | EXPLAIN | work on |
| 3 | Create React App finds its port taken | `Something is already running on port 3000` | unverified | common | FIX | work on |
| 4 | Go: address already in use | `bind: address already in use` | [issue](https://github.com/Chaguar/orderer/issues/1489) | common | FIX | held back |
| 5 | Windows: only one program may use a socket address | `Only one usage of each socket address (protocol/network address/port) is normally permitted` | [issue](https://github.com/2E0LXY/ultimate-meshcore/issues/8) | common | FIX | held back |
| 6 | Windows: a port is reserved or blocked | `attempt was made to access a socket` | [issue](https://github.com/atc0005/check-cert/issues/200) | sometimes | EXPLAIN | held back |
| 7 | Vite's port is taken (strictPort) | `Error: Port 5173 is already in use` | unverified | common | FIX | work on |

## Packages

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 8 | A module can't be found at run time | `Error: Cannot find module` | [issue](https://github.com/raycast/extensions/issues/35271) | common | FIX | work on |
| 9 | A bundler can't resolve an import | `Module not found: Error: Can't resolve` | [issue](https://github.com/angular/angular-cli/issues/4551) | common | EXPLAIN | held back |
| 10 | npm can't resolve peer dependencies (ERESOLVE) | `npm ERR! code ERESOLVE` | [issue](https://github.com/lanternwillow775/p53/issues/116) | common | EXPLAIN | held back |
| 11 | npm can't find a file (ENOENT), often no package.json | `npm ERR! code ENOENT` | [issue](https://github.com/beautifier/js-beautify/issues/1247) | common | EXPLAIN | work on |
| 12 | npm: the script doesn't exist | `npm ERR! missing script: start` | [issue](https://github.com/dolanmiu/MMM-awesome-alexa/issues/146) | sometimes | EXPLAIN | work on |
| 13 | npm: the lock file's integrity check fails | `npm ERR! code EINTEGRITY` | [issue](https://github.com/capitalone/react-native-pathjs-charts/issues/172) | sometimes | FIX | held back |
| 14 | npm: no version matches (ETARGET) | `npm ERR! code ETARGET` | [issue](https://github.com/angular/angular-cli/issues/9113) | common | EXPLAIN | held back |
| 15 | npm: a package isn't on the registry (404) | `npm ERR! 404 Not Found - GET` | [issue](https://github.com/teambiteam/deepnest-core/issues/1) | common | EXPLAIN | work on |
| 16 | pnpm: the lock file is out of date | `ERR_PNPM_OUTDATED_LOCKFILE` | [issue](https://github.com/fallow-rs/fallow/issues/7400) | sometimes | FIX | held back |
| 17 | pnpm: unmet peer dependencies | `ERR_PNPM_PEER_DEP_ISSUES` | [issue](https://github.com/pnpm/pnpm/issues/4684) | rare | EXPLAIN | work on |
| 18 | A tool from node_modules isn't installed (next: not found) | `sh: 1: next: not found` | [issue](https://github.com/hindsightai/flywheel/issues/29) | rare | FIX | work on |
| 19 | Windows: a command isn't recognized | `is not recognized as an internal or external command` | [issue](https://github.com/DigitalDesignDude/DS-Game-Maker-5-Setup/issues/11) | common | EXPLAIN | work on |
| 20 | tsx isn't installed | `command not found: tsx` | unverified | rare | FIX | work on |
| 21 | A native package rebuild with node-gyp fails | `node-gyp rebuild` | [issue](https://github.com/m-software-engineering/heat-tracker/issues/68) | common | EXPLAIN | work on |
| 22 | node-gyp can't find Python | `gyp ERR! find Python` | [issue](https://github.com/actions-on-google/user-engagement-codelab-nodejs/issues/3) | common | EXPLAIN | held back |
| 23 | A native module was built for another Node.js version | `was compiled against a different Node.js version using NODE_MODULE_VERSION` | unverified | sometimes | FIX | work on |
| 24 | sharp can't load on this platform | `Could not load the "sharp" module` | [issue](https://github.com/janhq/jan/issues/9020) | sometimes | FIX | work on |
| 25 | Rollup's platform package is missing (npm optional dependencies) | `Error: Cannot find module '@rollup/rollup-linux-x64-gnu'` | [issue](https://github.com/Guilhermefonseca2021/burguer-menu/issues/1) | rare | FIX | work on |
| 26 | The installed Node.js is outside the package's engines range | `The engine "node" is incompatible with this module` | [issue](https://github.com/railwayapp-templates/strapi/issues/125) | common | EXPLAIN | work on |
| 116 | pnpm won't run a package's install script | `ERR_PNPM_IGNORED_BUILDS` | [issue](https://github.com/KmrAnish04/Easy-Reachout-AI/issues/10) | sometimes | EXPLAIN | work on |

## Versions

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 27 | OpenSSL 3: digital envelope routines unsupported (old webpack) | `error:0308010C:digital envelope routines::unsupported` | [issue](https://github.com/webpack/webpack/issues/14532) | common | FIX | work on |
| 28 | ES import in a CommonJS file | `SyntaxError: Cannot use import statement outside a module` | [issue](https://github.com/fell-lucas/chrome-extension-template-preact-vite/issues/5) | common | EXPLAIN | work on |
| 29 | require() of an ES module | `Error [ERR_REQUIRE_ESM]: require() of ES Module` | [issue](https://github.com/danielgindi/js-i18n/issues/12) | common | EXPLAIN | work on |
| 30 | require in an ES module | `ReferenceError: require is not defined in ES module scope` | [issue](https://github.com/Kitware/CDash/issues/4314) | sometimes | EXPLAIN | work on |
| 31 | Optional chaining on an old Node.js | `SyntaxError: Unexpected token '?'` | unverified | common | EXPLAIN | work on |
| 32 | ES module import can't find a file (missing extension) | `Error [ERR_MODULE_NOT_FOUND]: Cannot find module` | [issue](https://github.com/Azure/azure-sdk-for-js/issues/38822) | common | EXPLAIN | work on |
| 33 | Node.js can't run .ts files directly | `TypeError [ERR_UNKNOWN_FILE_EXTENSION]: Unknown file extension ".ts"` | [issue](https://github.com/TypeStrong/ts-node/issues/1997) | sometimes | EXPLAIN | work on |
| 34 | A package requires a newer Node.js | `requires Node.js version` | [issue](https://github.com/Zacknetic/HomebridgeMagicHome-DynamicPlatform/issues/150) | common | EXPLAIN | work on |
| 35 | fetch isn't defined (Node.js before 18) | `ReferenceError: fetch is not defined` | [issue](https://github.com/safak/chatgpt-clone/issues/7) | sometimes | EXPLAIN | work on |
| 36 | go.mod needs a newer Go | `go: go.mod requires go >=` | [issue](https://github.com/NadeeshaMedagama/go_repo_sync_micro/issues/68) | common | FIX | held back |
| 37 | Go: no main module here | `go: cannot find main module` | [issue](https://github.com/daetal-us/getld/issues/1) | sometimes | EXPLAIN | work on |
| 38 | Go: go.mod not found | `go.mod file not found in current directory or any parent directory` | [issue](https://github.com/community-scripts/ProxmoxVE/issues/19578) | sometimes | EXPLAIN | held back |
| 39 | Go: missing go.sum entry | `missing go.sum entry for module providing package` | [issue](https://github.com/blanketops/environments-tests/issues/82#issuecomment-7249465411) | sometimes | FIX | held back |
| 40 | Go: a package isn't in GOROOT (wrong import path) | `is not in GOROOT` | [issue](https://github.com/hakluke/hakrawler/issues/158) | sometimes | EXPLAIN | work on |
| 41 | Go: go.mod needs updates (go mod tidy) | `go: updates to go.mod needed` | [issue](https://github.com/arran4/goa4web/issues/3248) | sometimes | FIX | work on |
| 42 | Go: inconsistent vendoring | `go: inconsistent vendoring` | [issue](https://github.com/openSUSE/obs-service-go_modules/issues/16) | sometimes | FIX | work on |
| 43 | Go: no required module provides a package | `no required module provides package` | [issue](https://github.com/OctopusLian/filestore-server/issues/2) | sometimes | FIX | work on |

## .env

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 44 | Mongoose: the connection string is undefined | `MongooseError: The 'uri' parameter to 'openUri()' must be a string, got "undefined"` | [issue](https://github.com/RubensMario/personal-finapp/issues/1) | rare | FIX | held back |
| 45 | JWT: the secret isn't set | `secretOrPrivateKey must have a value` | [issue](https://github.com/ONLYOFFICE/DocumentServer/issues/938) | rare | FIX | work on |
| 46 | Prisma: DATABASE_URL isn't set | `Environment variable not found: DATABASE_URL` | [issue](https://github.com/stevekinney/cypress/issues/14) | rare | FIX | work on |
| 47 | Env validation fails at start | `Invalid environment variables` | [issue](https://github.com/Changyi-Li/monitorerp-kb/issues/71) | common | EXPLAIN | work on |
| 48 | NEXT_PUBLIC_ variables are fixed at build time | `NEXT_PUBLIC_ environment variables` | unverified | sometimes | CAN'T SEE | work on |

## Databases

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 49 | MongoDB isn't running (ECONNREFUSED) | `MongooseServerSelectionError: connect ECONNREFUSED` | [issue](https://github.com/Sank6/Discord-Bot-List/issues/369) | rare | FIX | work on |
| 50 | MongoDB Atlas: bad auth | `MongoServerError: bad auth : authentication failed` | [issue](https://github.com/Nikhilthadani/MERN-Travel-Diaries/issues/1) | rare | EXPLAIN | work on |
| 51 | MongoDB: the connection string has the wrong scheme | `MongoParseError: Invalid scheme` | [issue](https://github.com/ShakirFarhan/Realtime-Chat/issues/7#issuecomment-2562132195) | rare | EXPLAIN | work on |
| 52 | MongoDB Atlas: SRV lookup fails | `querySrv ENOTFOUND` | [issue](https://github.com/takatakca/takatakbackend/issues/7) | rare | EXPLAIN | work on |
| 53 | Mongoose buffers queries until timeout (no connection) | `Operation 'users.findOne()' buffering timed out after 10000ms` | [issue](https://github.com/labring/FastGPT/issues/906) | rare | FIX | work on |
| 54 | MongoDB Atlas: can't connect to the cluster (IP access list) | `MongooseServerSelectionError: Could not connect to any servers in your MongoDB Atlas cluster` | [issue](https://github.com/Automattic/mongoose/issues/13988) | rare | EXPLAIN | work on |
| 55 | PostgreSQL: password authentication failed | `password authentication failed for user` | [issue](https://github.com/sjdodge123/Raid-Ledger/issues/2424) | common | EXPLAIN | work on |
| 56 | PostgreSQL isn't running | `connect ECONNREFUSED 127.0.0.1:5432` | [issue](https://github.com/punchcard-cms/punchcard/issues/31) | sometimes | FIX | work on |
| 57 | Prisma: can't reach the database server | `P1001: Can't reach database server` | [issue](https://github.com/prisma/orm/issues/8878) | rare | FIX | work on |
| 58 | Prisma: authentication failed | `P1000: Authentication failed against database server` | [issue](https://github.com/Hendrixer/fullstack-music/issues/8) | rare | EXPLAIN | work on |
| 59 | A table doesn't exist yet (migrations not run) | `The table 'main` | [issue](https://github.com/WebDevSimplified/next-13-todo-list/issues/7) | common | FIX | work on |
| 60 | MySQL: access denied | `ER_ACCESS_DENIED_ERROR` | [issue](https://github.com/vishwajit-vm/create-strutvane/issues/28) | sometimes | EXPLAIN | work on |
| 61 | MySQL 8: client doesn't support the auth plugin | `ER_NOT_SUPPORTED_AUTH_MODE` | [issue](https://github.com/formulahendry/vscode-mysql/issues/79) | sometimes | EXPLAIN | work on |
| 62 | Redis isn't running | `Error: connect ECONNREFUSED 127.0.0.1:6379` | [issue](https://github.com/JaviPege/sailarr-installer/issues/10) | sometimes | FIX | work on |
| 63 | Redis: a password is required | `NOAUTH Authentication required` | [issue](https://github.com/higress-group/higress/issues/3560) | sometimes | EXPLAIN | held back |
| 64 | MySQL refused the connection | `SQLSTATE[HY000] [2002] Connection refused` | [issue](https://github.com/nateyk/linket/issues/633) | sometimes | FIX | work on |

## Docker

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 65 | Docker isn't running (Linux, macOS) | `Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?` | [issue](https://github.com/githedgehog/fabricator/issues/2386) | common | FIX | held back |
| 66 | Docker Desktop isn't running (Windows) | `open //./pipe/dockerDesktopLinuxEngine: The system cannot find the file specified` | [issue](https://github.com/Bluesyspyder/toyshop/issues/1#issuecomment-7420692118) | sometimes | FIX | held back |
| 67 | Docker: the published port is already allocated | `Bind for 0.0.0.0:5432 failed: port is already allocated` | [issue](https://github.com/docker/compose/issues/4950) | rare | FIX | held back |
| 68 | Docker Desktop: ports are not available | `ports are not available: exposing port TCP` | [issue](https://github.com/Architecture-Studio-IT/ASIT-v2/issues/50) | sometimes | EXPLAIN | work on |
| 69 | Docker: no permission to use the daemon socket | `permission denied while trying to connect to the Docker daemon socket` | [issue](https://github.com/microsoft/AI-Red-Teaming-Playground-Labs/issues/55) | sometimes | EXPLAIN | held back |
| 70 | Docker: an entrypoint script has Windows line endings | `exec /usr/local/bin/docker-entrypoint.sh: no such file or directory` | [issue](https://github.com/ignisda/ryot/issues/797) | rare | EXPLAIN | work on |
| 71 | docker compose: a service isn't running | `service "mongo" is not running` | unverified | rare | FIX | held back |
| 72 | Docker: an image can't be pulled | `pull access denied for` | [issue](https://github.com/Deke1Yahav/agents-hive/issues/113) | common | EXPLAIN | held back |

## Network

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 73 | A host name doesn't exist (ENOTFOUND) | `getaddrinfo ENOTFOUND` | [issue](https://github.com/rorar/immich-unraid-manual/issues/9) | common | EXPLAIN | work on |
| 74 | A host name lookup fails temporarily (EAI_AGAIN) | `getaddrinfo EAI_AGAIN` | [issue](https://github.com/idolago94/israeli-supermarkets-api/issues/37) | common | EXPLAIN | work on |
| 75 | TLS: a proxy or antivirus intercepts certificates | `unable to get local issuer certificate` | [issue](https://github.com/vox-browser/vox/issues/97) | common | EXPLAIN | work on |
| 76 | TLS: self-signed certificate in the chain | `self-signed certificate in certificate chain` | [issue](https://github.com/openai/codex/issues/68849) | common | EXPLAIN | work on |
| 77 | Browser: blocked by CORS policy | `has been blocked by CORS policy` | [issue](https://github.com/Wanghongw/jwtDemos/issues/1) | common | CAN'T SEE | work on |
| 78 | localhost resolves to IPv6 (::1) but the server is on IPv4 | `connect ECONNREFUSED ::1:` | [issue](https://github.com/IrosTheBeggar/mStream/issues/351) | common | FIX | work on |
| 79 | Go: a host name lookup fails | `dial tcp: lookup` | [issue](https://github.com/openrung/openrung/issues/341) | common | EXPLAIN | held back |

## Permissions

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 80 | No permission to write a folder (EACCES) | `EACCES: permission denied, mkdir` | [issue](https://github.com/jenkinsci/docker-slaves-plugin/issues/55) | common | EXPLAIN | work on |
| 81 | Windows: a file is locked (EPERM on rename) | `EPERM: operation not permitted, rename` | [issue](https://github.com/Nexus-Mods/Vortex/issues/3762) | common | EXPLAIN | held back |
| 82 | PowerShell: running scripts is disabled | `cannot be loaded because running scripts is disabled on this system` | [issue](https://github.com/stackbit/unibit/issues/11) | sometimes | EXPLAIN | work on |
| 83 | Windows: a file is busy or locked (EBUSY) | `EBUSY: resource busy or locked` | [issue](https://github.com/moshfeu/vscode-compare-folders/issues/281) | common | EXPLAIN | held back |
| 84 | git: SSH key not accepted | `permission denied (publickey)` | unverified | common | CAN'T SEE | held back |

## TypeScript

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 85 | TypeScript: a module can't be found (TS2307) | `error TS2307: Cannot find module` | [issue](https://github.com/jslno/node-zugferd/issues/155) | common | EXPLAIN | work on |
| 86 | TypeScript: a name can't be found (TS2304) | `error TS2304: Cannot find name` | [issue](https://github.com/khiyarusa/Atomia/issues/40) | common | EXPLAIN | held back |
| 87 | TypeScript: a type definition package is missing | `error TS2688: Cannot find type definition file for` | [issue](https://github.com/Brooooooklyn/learning-rxjs/issues/25) | sometimes | FIX | work on |

## Monorepos

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 88 | pnpm workspace: a package isn't in the workspace | `ERR_PNPM_WORKSPACE_PKG_NOT_FOUND` | [issue](https://github.com/celtrix-os/Celtrix/issues/332) | rare | EXPLAIN | held back |
| 89 | pnpm --filter matches nothing | `No projects matched the filters` | [issue](https://github.com/webstudio-is/webstudio/issues/5423) | rare | EXPLAIN | work on |
| 90 | Monorepo: an internal package isn't built or linked | `Cannot find module '@repo/` | unverified | sometimes | EXPLAIN | work on |
| 91 | A path alias (@/...) isn't set up | `Module not found: Can't resolve '@` | [issue](https://github.com/bytedance/deer-flow/issues/2307) | common | EXPLAIN | work on |
| 92 | turbo isn't installed | `turbo: command not found` | [issue](https://github.com/FlyFission/Control-Rod/issues/469) | rare | FIX | work on |

## Next.js

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 93 | React: hydration failed | `Error: Hydration failed because the initial UI does not match` | [issue](https://github.com/pmndrs/zustand/issues/938) | sometimes | CAN'T SEE | work on |
| 94 | React: server and client text differ | `Text content does not match server-rendered HTML` | [issue](https://github.com/LLLongA/food_order/issues/1) | rare | CAN'T SEE | held back |
| 95 | Next.js: a server-only module in client code | `Module not found: Can't resolve 'fs'` | [issue](https://github.com/i18next/next-i18next/issues/935) | sometimes | EXPLAIN | work on |
| 96 | next/image: the host isn't configured | `Error: Invalid src prop` | [issue](https://github.com/nrwl/nx/issues/4990) | rare | EXPLAIN | work on |
| 97 | next start without a build | `Could not find a production build in the` | [issue](https://github.com/getsentry/sentry-javascript/issues/6782) | rare | FIX | held back |

## Windows

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 98 | Windows: VAR=value before a command in npm scripts | `'NODE_ENV' is not recognized as an internal or external command` | [issue](https://github.com/burakorkmez/twitter-clone/issues/2) | sometimes | FIX | work on |
| 99 | A path is too long | `ENAMETOOLONG` | [issue](https://github.com/oven-sh/bun/issues/49604) | common | EXPLAIN | held back |
| 100 | A shell script has Windows line endings | `$'\r': command not found` | [issue](https://github.com/spivanatalie64/acreetionos-plasma/issues/12) | common | EXPLAIN | held back |

## Starters and beginners

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 101 | Node is too old for a package, and it crashes inside it | `does not provide an export named 'styleText'` | [issue](https://github.com/zernie/testbud/issues/757) | rare | EXPLAIN | work on |
| 102 | Gradle: a Spring Boot project has no run task | `Task 'run' not found in root project` | [issue](https://github.com/grails-samples/grails-petclinic/issues/29) | sometimes | EXPLAIN | work on |
| 103 | Gradle wants a Java release that isn't installed (toolchain) | `Cannot find a Java installation on your machine` | [issue](https://github.com/skiptools/skip/issues/161) | rare | EXPLAIN | work on |
| 104 | Express 5 says it's listening, then quits: the port was taken | `app.listen() error behavior is different in Express 4 vs. 5, if port is occupied` | [issue](https://github.com/expressjs/express/issues/6191) | rare | EXPLAIN | work on |
| 105 | A misspelled package name, which could install a look-alike (typosquatting) | `No matching distribution found for reqeusts` | [issue](https://github.com/pypa/pip/issues/10421) | rare | EXPLAIN | work on |

## Python

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 106 | A Python package wants another Python | `requires a different Python` | [issue](https://github.com/liyingyanUCAS/WoTE/issues/30) | common | EXPLAIN | work on |
| 107 | A package written in Rust is too old for a new Python (PyO3) | `is newer than PyO3's maximum supported version` | [issue](https://github.com/todbot/CircuitPython_Custom/issues/2) | sometimes | EXPLAIN | work on |
| 108 | Playwright's browsers were never downloaded | `Executable doesn't exist at` | [issue](https://github.com/BigThunderSR/node-red-contrib-onstar2/issues/428) | rare | EXPLAIN | work on |
| 109 | GeoDjango can't find GDAL | `Could not find the GDAL library` | [issue](https://github.com/makinacorpus/django-leaflet/issues/299) | rare | EXPLAIN | work on |

## C and C++

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 110 | CMake can't find a library | `Could not find a package configuration file provided by` | [issue](https://github.com/ros-drivers/transport_drivers/issues/101) | common | EXPLAIN | work on |
| 111 | An older project and CMake 4 | `Compatibility with CMake < 3.5 has been removed from CMake` | [issue](https://github.com/greenbone/boreas/issues/104) | sometimes | EXPLAIN | work on |
| 112 | pkg-config doesn't know a library | `was not found in the pkg-config search path` | [issue](https://github.com/NixOS/nixpkgs/issues/436677) | common | EXPLAIN | work on |

## Java and .NET

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 113 | Gradle is too old for this Java | `Unsupported class file major version` | [issue](https://github.com/Akman/jpackage-maven-plugin/issues/23) | common | EXPLAIN | work on |
| 114 | Spring Boot's Maven plugin finds nothing to run | `Unable to find a suitable main class` | [issue](https://github.com/kakawait/uaa-behind-zuul-sample/issues/38) | rare | EXPLAIN | work on |
| 120 | .NET needs a workload | `the following workloads must be installed` | [issue](https://github.com/dotnet/aspnetcore/issues/36579) | rare | EXPLAIN | work on |
| 121 | dotnet run wants to know which .NET version | `Your project targets multiple frameworks` | [issue](https://github.com/loic-sharma/BaGet/issues/608) | rare | EXPLAIN | work on |

## Ruby

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 115 | Bundler may not write in the system's gems folder | `There was an error while trying to write to` | [issue](https://github.com/simp/bolt-pulp3/issues/50) | rare | EXPLAIN | work on |

## Desktop apps

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 117 | Electron's sandbox on Linux | `The SUID sandbox helper binary was found, but is not configured correctly` | [issue](https://github.com/electron/electron/issues/42510) | sometimes | EXPLAIN | work on |
| 130 | Qt can't open a window on Linux | `Could not load the Qt platform plugin` | [issue](https://github.com/kangabru/color-identifier/issues/2) | common | EXPLAIN | work on |

## Go

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 118 | Go finds no main function | `function main is undeclared in the main package` | [issue](https://github.com/turnforge/lilbattle/issues/205) | rare | EXPLAIN | work on |
| 119 | Every Go file is for another system | `build constraints exclude all Go files in` | [issue](https://github.com/mumax/mumax3-fft/issues/2) | sometimes | EXPLAIN | work on |

## More languages

| # | Problem | Error text | Source | How often | unbotch | Set |
|---|---|---|---|---|---|---|
| 122 | Elixir's dependencies aren't there | `Unchecked dependencies for environment` | [issue](https://github.com/intellij-elixir/intellij-elixir/issues/4822) | rare | EXPLAIN | work on |
| 123 | Flutter has several places to run the app | `More than one device connected; please specify a device` | [issue](https://github.com/amake/flutter.el/issues/27) | rare | EXPLAIN | work on |
| 124 | Swift code that needs Apple's system | `no such module 'UIKit'` | [issue](https://github.com/emacs-lsp/lsp-sourcekit/issues/17) | rare | EXPLAIN | work on |
| 125 | An R package isn't installed | `there is no package called` | [issue](https://github.com/amitvkulkarni/ProjectManagement/issues/1) | common | EXPLAIN | work on |
| 126 | A Perl module isn't installed | `in @INC (you may need to install the` | [issue](https://github.com/oodler577/p5-PETSGI/issues/2) | common | EXPLAIN | work on |
| 127 | A Lua module isn't installed | `module 'lpeg' not found` | [issue](https://github.com/martanne/vis/issues/1404) | rare | EXPLAIN | work on |
| 128 | Zig refuses an unused constant | `error: unused local constant` | [issue](https://github.com/ZystemOS/pluto/issues/336) | sometimes | EXPLAIN | work on |
| 129 | Scala can't find a library's package | `is not a member of package` | [issue](https://github.com/lihaoyi/test/issues/1950) | common | EXPLAIN | work on |

## Counts

| | FIX | EXPLAIN | CAN'T SEE |
|---|---|---|---|
| work on (100) | 26 | 71 | 3 |
| held back (30) | 12 | 16 | 2 |

Verified: 121 of 130. Unverified: 9.
