# Testing

Which test belongs where, how to run it, and the rules. Read it before you write a test. What the product promises is in [stories.md](stories.md).

## Where a test goes

Every behavior is proven once, at the lowest place in this table that can show it.

| You want to know | It goes to | Run it | Takes |
|---|---|---|---|
| A rule, a number, a text, a parser is right | a unit test beside the code: `*_test.go`, `console/unit` | `make check`, only for what you changed | seconds |
| A controller or an operation of the API does its job in Kubernetes | envtest (`apiserver.For` starts one), beside the code in `internal/controller`, `internal/api`, and only where a fake client (`fakeClient`) cannot show it: `make check` runs what needs no test API server | `make test-pkg PKG=./internal/api RUN=TestName` | up to a minute |
| Our client understands the real Keycloak, mail server with its malware scanner, S3 gateway, metrics store or database server | `TestLive…`, `TestDB…` and `TestRunSQL` beside the client | `make live-test`, `make db-test` | 100 s, 40 s |
| What a page does with an answer no cell gives when asked: a call that fails, two people at one thing, a stop in the middle | `console/tests`, on the made-up cell of `make console-mock`: the test says what the API answers (`answers`) and looks at what the page shows and sends | `make console-test RUN="stopped"` | 30 s |
| It works at all | the smoke test: a new cell, its first day, every page of the console | `make smoke` | 2 min |
| A person reaches what they came for, over every part of the cell | a story: its line in [stories.md](stories.md), its test in `console/stories` | `make stories RUN=B1` | 2 min |
| How well somebody who has never seen the product solves their problem with it | a problem: its lines in [problems.md](problems.md), its situation and check in `console/problems/of` | `make problems RUN=P5` and a test person | 5 min a run |
| What our own parts do together behind the pages: sign-in, tokens, gateways, rights, changes, deploys | `test/e2e`, which asks their interfaces | `make e2e-world RUN=TestMCPGateway`, in the world, for a test that needs no server | 1 to 10 min |
| An app of the catalog keeps what people put into it: over an update, and from its backup alone | its lines in `console/stories/keeps/apps.ts` | `make catalog-test APP=paperless`, weekly the workflow `catalog-test` | 5 to 15 min an app |
| It holds on a real machine: real apps, disks, backups, updates, restores, the firewall | `test/e2e`, `test/restore.sh`, `test/update.sh`, `test/vm` | the workflows: `nightly` runs `test/e2e` on three machines (`test/parts.sh`, E-1443), also by hand on a branch, there with `which` (`^TestGrowVolume$`) only the tests you name; `make e2e` against the cell of `KUBECONFIG` | 10 min to 2 h |
| The cell lives through an outage without help: killed parts, a power cut, no internet, no backup target, a full database, a full disk, damaged backups, failing disks, a new Longhorn and Kubernetes, no memory left, a second machine that dies | `test/outage.sh` | the workflow `outage-test`, each night on main, or by hand with the `parts` you want, on a branch too | 15 to 40 min a machine |
| A cell is stopped with its data and brought back, also when the removal is killed in the middle, and by a later release with the next major version of PostgreSQL; the same release once more starts no part of it again; it moves into a new cell, where people get into their apps with the account they had; it is deleted with its backups and exports | `test/lifecycle.sh` | the workflow `lifecycle-test`, weekly on main, on a pull request that changes `deploy/remove.sh` or `postgres_major.go`, or by hand | about 90 min |
| A cell moves to a new server that never sees the old one, with the page's code and the storage alone: accounts, apps with and without data, one built in the cell, a mailbox with its mail and its mail password; the move is called off once, and once people stay after all | `test/move.sh` | the workflow `move-test`, weekly on main, on a pull request that changes `moveout.go`, or by hand | two machines, about an hour each |
| An assistant gets to its computer, runs a program and opens a website, in the sandbox of a cell | `test/computer.sh`, the real image with a played model | the workflow `assistant-test`, each night on main and on a pull request that changes the assistant; here with gVisor in Docker | 3 min |
| It is fast and small enough | a limit in `test/perf/limits.json` | `make perf`, `test/footprint.sh` | 2 min |
| Everyone can use it, and nobody has to read a wall of text (`console/a11y/words.json`) | `console/a11y`, `console/a11y/signin`; a way without a mouse and by ear is the story itself, told with `KEYS=1` | `make a11y`, `make a11y-signin`, `make stories RUN=B1 KEYS=1` | 4 min, 1 min, 2 min |
| A page moves without a hitch | nothing holds it by itself: a graphics card is needed to see it. `console/perf/smooth.ts` opens every page, moves the pointer over it and names each late frame and what held it up | `make smooth RUN=map,storage`, on a computer with a graphics card | 10 s a page |
| A page holds still while its parts arrive | `console/steady` opens every page twice on a slow cell and names what moved and how far | `make steady RUN=Start` | 4 min, a page 10 s |
| An attacker is caught or gets nowhere | `test/detection.sh`; `test/edge.sh` asks the real ingress as a stranger; `TestOwnAppAttack` in `test/e2e`; what one person may do to another is a story | `make detection`, `make edge` | 30 s, 90 s |
| The agents do good work | `test/evals`, with a real model: costs money, so only when asked | `make evals` | minutes |

How a page or a command looks is looked at: `make look` takes the pictures, `make console-mock` is there to click through. No test of a flow runs on made-up data when a story can walk it for real.

## When what runs

Before a merge runs only what takes a few minutes. The rest runs by itself, after the merge or at night, and nobody waits for it (E-1440).

| When | What | Takes | Who looks |
|---|---|---|---|
| While you work, and once before the merge | `make check`: the packages you changed, and what the console's pages do in a browser when it changed | seconds; the operator 1 min, the console 2 min | you |
| On every pull request, on GitHub: `check` | the same `make check`, for what the pull request changes. `main` takes it only when this is green (E-1904) | up to 5 min, docs seconds; right after many merges it first waits some minutes for a free machine | whoever merges |
| Before the merge, when a person meets what you changed | the stories `make check` names, by the words they look for on a page (E-1650): `make stories RUN='B6 \|C12 '` | 5 min, the first time 10 | you |
| After every merge to `main`, on GitHub: `tests` | all Go tests, those against a test API server too; the console's, those in a browser on made-up data too; ours against the real database, sign-in, mail server, storage and ingress; the smoke test and all stories in a whole cell | 10 min, the cell 20 min | whoever merged, at the latest whoever deploys. Red comes before anything else: repaired, or the merge is taken back |
| On a pull request that changes `get.sh`: `mac-test` | the installation from a Mac over SSH, on a real one with its own bash 3.2 and tools, up to where the server takes over (`test/mac.sh`) | 1 min | whoever opened it |
| Every night on `main`: `nightly` | `test/e2e` on three real machines, all Go tests again under the race detector, everyone can use the pages (`make a11y`, `a11y-signin`), they hold still (`make steady`), speed (`make perf`) | 1 to 2 h | whoever deploys |
| Every night on `main`: `update-test`, `restore-test`, `outage-test`, `assistant-test` | an assistant works on its computer (`test/computer.sh`); a real machine: the last release takes `main`, a cell comes back from its backup, and lives through outages | 1 to 2 h | whoever deploys |
| Every Saturday on `main`: `other-times` | the platform's tests and those of each of our products on the eight days ahead, each at another hour, and half a year on (`test/other-times.sh`, E-1449); by hand with `repo` and `times` | 1 h | whoever deploys |
| Every Sunday on `main`: `catalog-test`, `first-test`, `footprint`, `lifecycle-test`, `move-test` | the catalog's apps keep what people put into them; the first customer gets from the command to their account (also on a pull request that changes what they meet); what a cell takes of a machine; a cell ends, comes back over its kept data and moves | 3 h | whoever deploys |
| On a cell where people work, our own included | only what "Beside real people" below allows | | whoever deploys |
| When it is about that | how well people solve their problems (`make problems`), how good the agents are (`make evals`), what the tests are worth (`make faults`) | | whoever asked |

**Both systems.** `update-test`, `restore-test` and `first-test` run on Ubuntu 26.04, the other tests on real machines on 24.04, so each night a cell lives on both (E-1841).

**What skips itself.** A test that needs something the computer does not have skips itself, and the run is green all the same. So whatever a Go test asks for (`STALWART_TEST_URL`) is set by the Makefile or a script in `test/`; `console/unit/runs.test.ts` fails where it is not. In `test/e2e` only the test cell shows these: `TestMachines` and `TestPlatformDatabaseFailover` (two machines), `TestMailboxes` and `TestOwnAssistant` (a public address, without which a cell has no mail server of its own), `TestAdaptedApp` (public certificates), `TestGuideAnswers`, `TestDeployCompose` and a part of `TestDeployPlacement` (an AI provider).

### Beside real people

Our own cell holds real mail, the website and its waiting list, and we test on it too (E-1840). So:

- **May run there:** a deploy of `main`; the *(real cell)* lines, walked by hand with people and apps made for it; measuring that only reads; of `test/e2e` only `TestGuideAnswers`.
- **Only on throwaway machines:** everything else of `test/e2e`, `test/outage.sh`, `test/restore.sh`, `test/lifecycle.sh`, `test/move.sh`, `test/update.sh`. They bring apps back from old backups, delete apps by name with their data, switch the second factor off for everybody, put a made-up AI model first, or stop the machine.
- **They refuse by themselves:** the scripts where a cell is or was (`test/throwaway.sh`); `test/e2e` on every cell whose domain can exist on the internet. Throwaway cells end in `.test`, `.example`, `.invalid` or `.localhost`, which never do. The list of what may run all the same is `besidePeople` in `test/e2e/held`: a test goes on it only when it changes nothing that is not its own.
- **Not yet:** `TestMailboxes` and `TestOwnAssistant` need a public address, so only such a cell shows them. They go on the list once their people sign in without the cell's sign-in rule changing for everyone.
- **Mail** goes only to the test's own people. Never many at once and never to strangers: it costs the address its good name.
- **A new test takes away what it made**, also when it fails (`t.Cleanup`), and names it `e2e-…`.

Only a `main` whose `tests` are green goes to the test cell. Every merge has a run of its own beside the others, so a red one keeps none waiting. Whoever deploys takes the newest green commit instead of waiting for a certain one: `gh api 'repos/eigen-hq/eigen-platform/actions/workflows/tests.yml/runs?branch=main&status=success&per_page=1' --jq '.workflow_runs[0].head_sha'`. Each of our products has a workflow `check` of its own: at every push and pull request its Go tests and pages in one job, its browser tests beside it, and on `main` a new version is released once both are green.

## The world

`make world` is a whole cell on your computer, in Docker, up in under two minutes and gone without a trace on Ctrl-C (`test/world`). `make smoke` and `make stories` run in it while it is up, so a story takes seconds; without one they bring up their own and take it down. Before each run they bring what you changed in the platform's programs and the console into it, so it stays up while you work. A change of the installer or of `deploy/base` comes in with the lever `release`; only one of the world itself needs a new one. A computer holds one world: a second waits until the first is gone.

- **Real:** the installer, Kubernetes, the operator, the API, the console, Eigen Start, the agents, the gateways for models and tools, Keycloak, the platform's databases, the mail server, the S3 store, the ingress, the cell's DNS. A person signs in, gets rights and mails exactly as in a customer's cell, and their own assistant connects as Claude does. Real too: our own products (CRM, ERP, HR, customer service), and restic with the cell's gateway, so the files of an app go to a storage provider and come back.
- **Played:** every other app (each one signs people in with the cell's real identity, says who it sees and keeps a few papers of the company in its volume), the cell's sign-in in front of such an app (it lets everyone in), their databases and what is backed up of them, the machine with its disk (Longhorn), certificates, Flux, CrowdSec. The internet is played too: nothing leaves your computer, every mail lands in one mailbox a test reads, the AI provider says what a test told it, so no test costs money, and a storage provider (`https://s3.provider.example`, also under Hetzner's addresses) and Microsoft 365 answer as the real ones do.
- **Real when a test asks for it:** an app of the catalog, with its database, cache, bucket and all it keeps, and what is backed up of them (the lever `real`). Heavy ones take minutes, so a story plays the app unless it is about what that app does.
- So it cannot show how a disk behaves that fails, or a firewall. That is a *(real cell)* line.
- Its night, in which a cell brings its apps new versions, is half a day away, so none comes in between while a test is at an app. A test that wants it to be night says so (the lever `update`).

A story finds the way in through `WORLD_*` variables (`test/world/levers.go`):

| Lever | Does |
|---|---|
| `POST $WORLD_CONTROL/break?namespace=app-office` | everything in it falls over and stays down; with `&workload=` one of its programs, such as `cell-system` and `keycloak`. Healed at once, it has started again |
| `POST $WORLD_CONTROL/hold?namespace=…` | what starts in it goes on starting, so a test sees the time in between |
| `POST $WORLD_CONTROL/heal?namespace=…` | ends either, without a workload for all of the namespace |
| `POST $WORLD_CONTROL/machine?memory=8Gi&disk=40Gi` | makes the machine that large; without a size it is the usual one again (32 GiB, 480 GiB) |
| `POST $WORLD_CONTROL/real?namespace=app-paperless` | what is installed there from now on runs as the real app (in a story `runsForReal`); the registries its image comes from answer the cell too. `namespace=cell-model-` does it for the models the cell runs itself, which download and answer then |
| `POST $WORLD_CONTROL/update` | the operator's nightly round of updates, now (in a story `tonightsUpdates`) |
| `POST $WORLD_CONTROL/release` | the platform takes a release (in a story `newRelease`): the installer of this checkout runs over the cell again, every step of `internal/format` over its data, and each program gets another image. It answers when all of it is in, after half a minute; what the installer said is in `bin/world/logs/release-1.log` |
| `POST $WORLD_CONTROL/looked?app=office&newest=0.1.19` | the cell asked a moment ago for new versions of the app, and this is the newest (in a story `looked`) |
| `POST $WORLD_CONTROL/monday` | the agents' weekly round through the cell, now (in a story `mondayMorning`) |
| `POST $WORLD_CONTROL/fill?namespace=app-office&percent=90` | fills what an app keeps, 0 takes it out again |
| `POST $WORLD_CONTROL/host?planName=…` | the offer of the cell's host, as `cell.ReadHosting` takes it; without a word the company runs the cell on its own |
| `POST $WORLD_CONTROL/microsoft` | the admin of the company at Microsoft 365 says yes to the move; `GET` answers whether anything was written there, `DELETE` takes the yes back |
| `POST $WORLD_CONTROL/entry?type=TXT&name=…&value=…` | an entry at a domain, as somebody makes it where they manage theirs (in a story `enters`); `DELETE` takes them all back. The cell asks the world for every name, so a missing entry is missing here too |
| `POST $WORLD_CONTROL/keep?app=office&title=…&text=…` | what people keep in a played app: its search finds it, its page shows it; without a title it is gone |
| `$WORLD_FILES/<namespace>/<claim>` | the files an app keeps, as they lie in its volume: a test deletes or changes one as a person would in the app |
| `GET $WORLD_CONTROL/mails?to=…` | the mails someone got, with the files that hang on them |
| `POST $WORLD_CONTROL/model` | what the AI says once somebody says something: `{"when": "a pattern", "turns": […]}`, in a story `modelSays`. `{{left}}` in its words is what a tool just answered under "left", and a turn with `tokens` costs something. `GET` answers what it was asked and what the tools told it (`modelSaw`) |
| `$WORLD_OUTSIDE`, `$WORLD_INSIDE` | two HTTP proxies: as somebody on the internet, and as one of the cell's pods, for whom every address inside works |
| `KUBECONFIG` | the cell's Kubernetes |

On a Linux computer with IPv6, Chromium drops all its connections each time a container starts (`ERR_NETWORK_CHANGED`), and a story fails at a different place each time. The workflows switch IPv6 off before (`sudo sysctl -w net.ipv6.conf.all.disable_ipv6=1 net.ipv6.conf.default.disable_ipv6=1`).

To try a build of our own product in it: `WORLD_IMAGES="ghcr.io/eigen-hq/eigen-crm=my-crm:dev" make world`. Go tests take the same with `world.Running` or bring up their own with `world.Up`; the tests of a server (`test/e2e`) run in it with `make e2e-world`, and the apps they install run for real there. One that shows what only a machine or a real model does says so with `notInWorld`. When something does not come up, look into `bin/world/logs`: what each part said, and in `stood.yaml` how every app, change and pod stood at the end.

## Write a story

1. Write it into [stories.md](stories.md), from the person's side: one sentence, then what they must see, one line each. If the product does not keep a line yet, end it with *(not yet)*; who builds it takes the mark away.
2. Tell it in `console/stories/*.story.ts`. Each line is quoted word for word where it is proven; a line nobody proves fails the story.

```ts
story("B6", async ({ must, as }) => {
  const page = await as(anna); // her browser, signed in; as(lea, "phone") is Lea's phone
  …
  await must("Its address does not open for her.", async () => {
    const hers = await as(lea);
    await hers.goto(app("passwords"));
    await expect(hers.getByText("Signed in as")).toBeHidden();
  });
});
```

3. `make world` in one terminal, `make stories RUN=B6` in another until it passes. It writes a trace: `npx playwright show-trace` shows every step.

A story acts as Anna, who runs the cell, Jonas, who helps her, or as Lea and Mira, who work there (`people.ts`). What one of them may do through the API or with their own assistant it asks as them: `api(page, "GET", "/v0/me/apps")`, `connectAssistant(page)`; in a product of ours, `within(page, "hr", "listStaff")`. It finds things as a person does, by role and visible name. It leaves the cell as it found it (`undo` does so also after a failure), or works with an app or a person of its own, so the others do not depend on it. Only the first day (`first-day.story.ts`) opens the cell for all.

### Without a mouse, by ear

`make stories RUN=B1 KEYS=1` tells the same story to somebody who sees nothing and has no mouse (`byKeys` of `@cell/ui/a11y`, the same for every surface of ours): each click becomes a way there with Tab and the arrows, and a press. It fails where that way does not lead, where the keyboard falls back to the top of the page after a press, and where a press says nothing to a screen reader. Run it when you changed what a story presses; there is nothing to write for it. What is said it does not judge: whether it can be understood, listen to yourself (Orca on Linux, VoiceOver on a Mac, NVDA on Windows).

The page may say a sentence a second time, in a line only a screen reader reads. So look a text up where a person sees it: `page.locator("main").getByText(…)`, or by its role.

## Measure a problem

A story proves that a way leads there. It does not say whether somebody who does not know the way finds it. `make problems RUN=P5` does (E-1300): it makes the situation in the world, opens the page the person has in front of them, and prints `READY P5 <folder>/brief.md`. Whoever plays the person gets that text and nothing else, and acts through one program, `<folder>/tu`: it shows a picture and the words on what can be pressed, and presses, types and goes back. After 25 steps it is over. Then the run looks at the cell, not at what the person believes, and says the level.

- **The person** is an AI (Sonnet) without access to the repo, this guide or the names of our buttons, or a human being at the same program. In Claude Code the agent `test-person` (`.claude/agents`) plays it, and the agent `stand-in` the AI below. The same model before and after a change.
- **The AI in the product** is a stand-in here: another agent answers through `/tmp/problems/standin/denk` what the product asks its model, one for all runs that go on side by side, and may use only the tools the product offers it. The protocol says so. While it thinks, the person's clock stands still. It ends when all runs are over, or when nobody asked for nine minutes, and then names the runs still marked as running: look whether they live, and start a new one only for those.
- **The level** comes from `level` in `console/problems/problem.ts`, by counting alone: solved in the cell or not, first press right, steps against the shortest way, turning round, words not understood, sentences and presses of their own. A problem runs three times, and the middle one counts.
- **The protocol** is `<folder>/index.html`: every step with its picture and the person's reason, so that anybody can follow why it is this level.

To tell a problem, write it into [problems.md](problems.md), then its situation and check in `console/problems/of/<surface>.ts`:

```ts
problem("V2", {
  at: () => app("crm"),                        // the page in front of her
  async given({ browser, undo }) {             // makes the situation, and takes it back
    await has(browser, "crm");
    …
    return { due };                            // what the others below need
  },
  knows: () => "…",                            // what is in her head, in her words, never in ours
  solved: async ({ due }, { answer }) =>       // looks at the cell; for a question, holds the answer against the truth
    answer.includes(due) || "she does not name the day",
  way: 2,                                      // presses and entries of the shortest way today
  first: /Sommer/,                             // what a right first press says, or where it leads
});
```

It has to work twice in the same world, and beside the other problems: take names nobody else uses, count relative to what was there. The order counts in a new world. P1 is for a cell nobody has set up: `make problems RUN=P1`, alone, and a new world after it, because the person may have set up anything (the cell's own mail server, for example) and the first day of the stories expects a cell as it comes. The first problem in a new world has that first day before it: start the next ones once its READY is there. In that new world, what a person meets without a wish (P6, P9, P12, P13) comes next, before the products are there, which have questions of their own for the first page. Problems of one app, or with the same person, run one after the other; a problem counts for every app it looks at (P11 for the ERP), and those of the CRM, the ERP and HR install it anew.

The shortest way counts what a sensible person does today, such as a yes for each of three who wait, or reading a contract before it leaves. Looking again whether it worked, or doing what the page brings up next, is no part of it: it counts as steps, since the page did not say that all is done. One step beyond the shortest way is always fine, also where that is only reading (D1).

Whoever builds a surface writes its situations and checks, and somebody else measures. Neither problem, target nor check changes to look better.

## Speed and accessibility

Both run on purpose only and need no cell. They end with a table, fail with what is wrong and where to look, and write a report a program can read. Run nothing else heavy beside them.

| | `make perf` | `make a11y` |
|---|---|---|
| One part | | `RUN=Team` |
| What is allowed | `test/perf/limits.json`, each limit with its reason. Who makes something slower on purpose raises it in the same commit | `console/a11y/known.json`. After a fix, `KNOWN=write` takes it off |
| The report | `.perf/report.json` | `.a11y/report.json`: `new`, `broken` (could not be checked), `gone` (fixed) |

Fonts are drawn differently on each system, so text close to the limit of contrast may pass on one and fail on another.

The same routes on a running cell, with GET alone; address and token are written nowhere:

```
read -rs CELL_PERF_TOKEN && export CELL_PERF_TOKEN   # an admin's access token
CELL_PERF_URL=https://api.<domain> make perf-live
```

## An app of the catalog

`console/stories/keeps` proves for each app that a company can trust it with its work. People work in the version before, with a file among it; the cell updates the app by itself, backs it up, and removes it with everything; then it brings the app back from the backup alone, and everything is there and can be worked with. The steps are the same for every app and stand in `keeps.spec.ts`. An app brings three things in `apps.ts`:

- `before`: the version before the one in the catalog. Raise it whenever the catalog's version goes up.
- `fill`: puts in what the app is for (an invoice, a signed document, a password), always with a file, and answers what it put in. It goes in over the cell's sign-in and then talks to the app as its own page does.
- `see`: finds it again, for the people who should see it, and not for those who should not.
- `fetches`, only where an app gets something from the internet at its first start, which the cell of the test does not have (Nextcloud its add-ons, Umami its countries): the test fetches it and lays it into the app's volume.

`make catalog-test APP=paperless` takes one app, in a new world or the one that is up; `KEEP=1` leaves it there to look at. A computer has room for one heavy app at a time. A new entry of the catalog gets its lines here before it goes in: they found that ERPNext did not come up after a restart, and that Documenso's description came out of a backup damaged.

## Rules

- **A new promise starts with its story, a bug with the test that would have caught it.** Then the code.
- **Nothing twice.** Look for the test that is there before you add one, and add a row to its table rather than a test beside it. When a story proves something, no browser test on made-up data proves it again. A test that never found anything another one would have missed goes.
- **Test what it does, not how.** A refactoring that changes nothing for anyone breaks no test.
- **Wait for the thing, never for time.** No `sleep`, no fixed pause: wait until what you need is there.
- **Every test runs alone, in any order, on any computer.** No internet beyond pulling images, no account, no real model. What needs one is a target of its own and says so in `make help`.
- **Red means broken.** No test is skipped, loosened or run again until it is green. One that fails now and then is a bug, in the product or in itself: find it.
- **A failure says in one sentence what a person would miss.**
- **What deletes takes only what the test made itself** (E-1034): in the world, whose `remove` reaches nothing outside `bin/world`, in a container, or in a folder of `t.TempDir` or `mktemp`. A missing name stops it: quote it, never write "all that is in `$x`" (`make check` refuses both). The tests that turn a machine into a cell (`test/update.sh`, `restore.sh`, `outage.sh`, `lifecycle.sh`, `move.sh`) start only where no folder of anybody else is mounted. Before you delete by hand, print the path and look at what is in it.
