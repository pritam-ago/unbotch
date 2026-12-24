# Real projects, third score

Ten new public projects, chosen by the rule in `ci/real-projects-third.txt` before any was tried,
run once with `unbotch up` in the real-projects workflow (run 51475920557, on the branch with
every fix up to the light-terminal colours). Each log was read and judged by hand: did it start,
and was what unbotch said right, partly right, or wrong. Nothing was changed after seeing them.

| # | Project | Started? | What unbotch said | Judged |
|---|---|---|---|---|
| 1 | orifmilod/iCinema | yes (5000, 3000) | backend "running, but its database isn't connected": MONGO_URL isn't set (right). The install's peer conflict named jest-watch-typeahead and jest as the pair; the real one was react-redux 6 wanting react 16, with react 17 in the project | **wrong** (one false detail) |
| 2 | shamahoque/mern-mediastream | no | Node 13.12.0 pinned, this is Node 22; the build then failed on "the same cause the install found"; use Node 13 | right, with next step |
| 3 | SamiurRahmanMukul/Hotel-Room-Booking-System | frontend yes | backend: nodemon isn't in package.json, with the install command | right, with next step |
| 4 | aelassas/movinin | no | wouldn't start Mongo on 27018 when the app expects 27017, with the line to change (right); the setup step then failed with no reason, and the tests ran to the time limit | partly |
| 5 | mohammed-bahumaish/prisma-editor | no | listed DATABASE_URL and NEXTAUTH_SECRET as empty; the app then stopped on exactly those, not linked; "db isn't ready" was true (its password variable is unset) but not explained | partly |
| 6 | mongodb-labs/full-stack-fastapi-mongodb | frontend yes | the Python backend is skipped: "unbotch up runs Node and Go parts only" | partly |
| 7 | unilei/kerkerker | yes (3000) | its .env values are empty (right); "the app expects MongoDB on port 27017" is a guess from the package, said as fact | partly |
| 8 | DavideViolante/Angular-Full-Stack | yes (3000), database connected | started Mongo from its compose file | really works |
| 9 | madlabsinc/mevn-cli | nothing to run | "I found only libraries here, nothing to run": it's a command-line tool | right |
| 10 | misa-j/social-network | not tried | the plan found no port, so the workflow stopped it at once | partly |

**Score:** 1 really works, 3 right with the next step, 5 partly, 1 wrong. 4 of 10 work or give
the correct reason; the goal was 0 wrong.

The second list, run again on the same code for comparison (run 51475941257, not counted): the
two answers that were wrong there before are now right. node-express-mongoose-demo gets "mongo
is a service in docker-compose.yml: that name only works inside Docker's network", and mean's
Mongo isn't started on a port the app can't reach, with the ports line to add.
