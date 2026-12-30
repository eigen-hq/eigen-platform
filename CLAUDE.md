# CLAUDE.md

Instructions for coding agents in this repo. Codex reads the same file as `AGENTS.md`. Here stands what holds for every task. What holds for one part stands in that folder's `CLAUDE.md` (`console`, `internal`, `api`, `deploy`), which loads when you open a file there, and in the docs it names.

## The product

The platform runs a company's whole IT. The company picks its software: apps from the catalog, the office suite, its own builds. With one click it runs in a "cell" of its own (a k3s cluster), hosted by us or on its own servers (E-06). The platform operates it: sign-in, backups, updates, repairs, rollbacks. The company needs no IT department.

- **For whom (E-404).** First small and young companies without IT staff, which today end up on Microsoft 365 or Google Workspace. Who runs the cell is often not technical. Build for a company with departments, not for a team of five.
- **Service as a Software (E-95), AI first (E-710).** The platform does the IT work instead of handing people tools for it. Rules do what a rule can do, agents carry out the rest. Whatever a person can do, an AI can do for them, and a person can see, steer and undo all of it.
- **Autonomous by default (E-643).** Three things stay with a person: what they explicitly set, what costs money (within a budget set once) and what deletes data for good. People say what they want, agents make the settings. An agent's own idea to widen rights or reach outside the cell asks first. What waits today: E-690.
- **A doctor, not a waiter (E-589).** It looks before anyone asks, acts where an undo exists and tells what it did. Where it needs a yes it recommends one thing: why, and what happens without it. Never a menu without a recommendation, never "look into it" as a button: looking is our work.
- **Delightful, not just efficient.** The platform is judged like a service: also by how it felt.
- **One brain for all agents (E-78).** One identity, one model API for every provider, the cell's context, the apps' MCP tools. Each agent gets what its rights allow.
- **This repo is the platform**: the API, the MCP gateway, the agents and the console, for IT. The office UI for daily work is an app of the cell from another repo and gets nothing another app does not get (guardrail 11).

**We run software, we do not build it (E-486).** Ours: installing it from wherever it lives, sign-in, data, reach, sandbox, backups, updates, rollback. Not ours: an editor, a coding agent, project or repository management, previews per branch, pipelines for developers. The test for a feature: does it help to run what exists, or to create it? Our packer makes an app run here; it never changes what the app does.

## Stage: pre-alpha, ship features

There are no users and no paying customers. Nothing breaks for anyone, so progress counts: ship the working slice, then the next feature. Speed beats robustness and completeness, never the quality of what people see and use.

- What a cell stores moves along by itself (E-670), and the code knows only today's form, no code paths for older data. When you rename, remove or tighten something stored, `make check` says which step to add (`internal/CLAUDE.md`). Never get past that check by hand, and never move the test cell by hand instead.
- Everything else has no backward compatibility yet (E-226): the API under `/v0`, ways of older releases, retired settings. Remove such code when you meet it. This ends with the first user.

## People first, technology second

- Before you build, name the real use cases from the side of the people: an admin who is not technical, staff, an agent acting through the API. Write them into the feature's E-xx entry, with the way each one goes: where they start, what they see, what they see when it fails. A brief for a helper carries them too.
- People choose what they want in their own words ("keep this app's data in Germany"). The mechanism stays underneath, at most one click deeper.
- When technology and the person's experience pull apart, the person wins unless a guardrail forbids it. A small slice that serves a real use case beats a complete mechanism nobody asked for.
- **The test:** someone from HR, from marketing, a teacher reaches the goal without help, and would rather do it here than call someone who knows IT.

## World-class UX from the first commit

The bar is the UX of the best products, for the first slice of every feature, not "later, when there is time". No feature ships as a mechanism alone: what a person meets is designed, built and finished together with the logic. Easy is the floor, delight is the bar.

| Surface | Its rules, read before you change it | Look at your work |
|---|---|---|
| Console, sign-in pages | [docs/ui-rules.md](docs/ui-rules.md) | `make look RUN=Backups` or `PAGE=/backups` |
| Commands: `eigen`, the installation, `cellctl` | [docs/cli-rules.md](docs/cli-rules.md) | `make look CLI="apps list"` |
| API, and the tools an AI gets from it | [docs/api-rules.md](docs/api-rules.md) | `make look CLI="api show createBackup"`, then its whole answer |
| Every text: messages, mails, agents' answers, the guide, `docs/setup` | [docs/voice.md](docs/voice.md) | Cause it, read it aloud as someone from HR on a busy day |

**Never a wall of text (E-1901), on any surface.** In seconds it is clear what this is about and what to do; everything else waits behind one press. Show the thing instead of describing it. How much stands in front on each surface: [docs/voice.md](docs/voice.md).

The rules start from what is known to work and hold nobody back. A better idea beats a rule: use it, and change the rule in the same pull request.

### Start from the best, then ask whether it can be better

1. **Look first.** Before the first line, name two or three best-in-class products for this very job, not for software in general (Vercel and Render for an app's page, 1Password for people and access, Linear for a list of work, Stripe for money and for an API, GitHub's `gh` for a command, Tailscale for devices). Look at how they do it today: the order, what they leave out, the words. Take what works and note it as "Learned from".
2. **Then add what only we can.** They give people tools; our agents do the work. Where their page has a form, a filter or a button, ask what is left of it once the platform has done the job: the person steers and reviews. That part is ours to invent, the rest is not.
3. **Then ask again, every time:** can it be simpler, clearer, cleaner, more modern, more agentic, more of a delight? A yes is work to do now, a "different, but not better" is none.

### Look at your own work

You can see. So nobody else is the first to see what you built: take the picture (`make look`, 20 seconds) or the real output, and judge it before you hand it over.

1. **Look at it as the person would**: the usual state, nothing there yet, something wrong; dark, light, on a phone, in German. A guess from the code does not count as having looked.
2. **Judge it hard, and in words**: what does one see first, and is it what they came for? What would the best product for this job do better? What could go without anybody missing it? Where does a line, a gap or a word sit wrong? Write down the three weakest points. Finding none means looking again.
3. **Improve these three and look again.** Stop when what is left is taste or no longer worth the time: mostly after two or three rounds, for a small change after one.
4. **Walk it**: each use case in `make console-mock` (`http://localhost:5210`) as the person would, and fix what is awkward. No speed rule skips this. Still awkward? The report says so instead of calling it done.
5. **Show it**: the pull request and the report carry the picture, before and after for a change. Whether it feels right is for the user to say, so they see it early.

### Every message is a moment of the product

A message reaches a person when they are unsure or stuck, and decides whether they trust us. There is no "only an internal error". The whole rule: [docs/voice.md](docs/voice.md). In short:

- First make it unnecessary: solve it, do not offer what will not work, say it before the click.
- Then **what happened**, **why**, **what now**, in words a teacher understands, with one recommended step that does it. No codes, no field names, no upstream errors outside `raw`.
- **No sentence without a gain (E-1147).** Does nobody do something else without it? Delete it. "Details" beats a sentence.
- The meaning lives in the API (E-519): `errorf(status, "What happened | Why | What to do (operationId) | raw: technical text")`.

## Decide without asking

Decide like a senior engineer who knows the product. Record a real decision as an E-xx, list it in your report, and keep building.

Decide yourself:

- What follows from the product, the guardrails or earlier entries, open points (O-xx) included: record it as E-xx and delete the O-xx row. A later E-xx wins over an earlier one.
- Least privilege: a role or agent that can read or do more than it needs gets narrowed (E-63).
- Every real bug a review or a test finds, cheap edge cases included. Skip only a fix that is expensive or burdens everyone for a case almost nobody meets, and say so.
- Build the target directly, no throwaway interim steps. Prefer no new service over a new one.
- See how leading projects solve the same problem (open-source code, closed products) and take what they do better.
- One API for every client: no console-only backend logic, tokens and components reusable.
- Install the tools you need on your machine.

Ask, once, short, with your recommendation, only for:

- what customers pay, which customers come first, and what to build next when the backlog does not say;
- which apps go into the curated catalog: top products only, never one added on your own;
- a change of the console's visual direction;
- anything outside the platform on a person's machine, such as the software next to the cell on the test VPS (Docker, Tailscale, monitoring).

The platform on the test cell holds nothing of value: change it without asking, within the deploy rules under "Do not". Elsewhere, confirm before anything destructive or hard to undo.

## How we work

- The backlog (`docs/backlog.md`) is ordered by dependency. Build what it holds, no extras on the side, no MVPs, milestones or phases (E-37). A platform feature is its logic and its screen, built together.
- In the same commit: something new runs, one line in `docs/status.md`; what people do changed (a page, a label, an operation, a setting), the guide in `docs/guide/` (E-406); a decision or a new dependency, an entry in `docs/decisions.md`. An entry that replaces or narrows an earlier one is marked at the earlier one's start (`*Narrowed by E-xx.*`).
- An assumption (A-xx) turns out wrong or expensive: stop, state the finding and the alternative, do not rebuild silently.
- A request from one app is cut to the feature every app gets, or answered with the standard the app should speak (guardrail 11). Say which in the issue before building.
- When work is done, clean up: its merged branches here and on the remote, its worktree, temporary files, fully built rows of the backlog. Leave other sessions' branches and worktrees alone.

## Speed: minimal checks, straight to main

- Run only `make check`: once on the finished work, again only after a fix. It takes the packages you touched. No full suite before the merge. `make help` lists what else there is.
- Changed what a person meets? `make check` names the stories that meet it: run them before the merge, beside your other work (5 minutes, E-1650). One that breaks on `main` keeps every deploy waiting. A new promise starts with a line in `docs/stories.md`.
- Then commit, open the pull request and switch on auto-merge: `gh api -X PUT repos/eigen-hq/eigen-platform/pulls/<n>/ccr/auto_merge -f merge_method=squash` (on a computer of your own `gh pr merge <n> --auto --squash`). GitHub merges it once `check` is green, the same `make check` (E-1904), so do not wait for it; red comes back to you. `main` takes nothing else, and no push.
- **`main` tests itself (E-1440)** after every merge and each night (`docs/testing.md`, "When what runs"). Nobody waits for it. Red on `main` comes before anything else: whoever merged repairs it or takes the merge back. Only a green `main` goes to the test cell.
- **What turns up becomes a test (E-1326).** A bug is fixed together with the test that would have caught it, at the lowest place in `docs/testing.md` that can show it; it fails without the fix. No test is possible or worth it: the pull request says why in one sentence.
- **Who builds does not judge what is risky (E-1326).** `make check` names it: rights and yeses, sign-in, deleting and restoring, the installer and updates, what cells store. Then one agent with a fresh context reads the diff before the merge. It gets the aim and the diff, not your reasoning, and one task: break it, and prove each finding by a failing test or the exact way there. One round; fix what is proven, then merge. Nothing else gets a review (E-701).
- **Stop when nothing moves (E-1326).** Every wait has a limit, set before it starts. Two looks without news: find out whether the other side still lives, then go on or report. The same way failed three times: take another or report. Whoever starts a helper tells it when to stop, and stops it when what it was for is over.

## Architecture guardrails

The numbers are cited everywhere. What each means in detail: [docs/guardrails.md](docs/guardrails.md). Read 9, 11 and 12 there before you add a building block (a catalog app, an image and a dataset count too), a format or something for one app; 13 and 14 before you add an approval, a setting, an operation or anything the platform or an agent does by itself.

1. **Deterministic first.** What a rule can solve gets no LLM.
2. **The manifest is the truth.** The desired state is declared in Kubernetes resources; nobody changes running systems by hand.
3. **Agents act only through the platform API.** No direct cluster or shell access past the operator.
4. **Every change runs the same way:** snapshot, change, health check, rollback on failure, entry in the change log.
5. **One cell per customer.** No multi-tenant code inside a cluster.
6. **Compose building blocks.** Own code only for the operator, API, agents and console.
7. **Name-neutral.** No product name in identifiers, API groups, namespaces, image paths or CLI names; the technical prefix is `cell`. The one exception is `eigen`, what people type (E-1890), said only in `internal/cli/name`.
8. **No secrets in the repo.** Credentials are created in the cell and live there as Secrets.
9. **Standards, not providers (E-434).** Every outside service is reached through an open standard. A provider's own API only where none exists, as one adapter in one place, recorded as an E-xx.
10. **Run only what is used.** What the cell does not need is switched off, also what a package pulls in (E-256).
11. **100% agnostic, no exceptions (E-543).** Nothing exists for one app, one provider or one tool, Eigen Office included. The test: would an unrelated app use this exactly as written, and would it make sense if Eigen Office did not exist?
12. **Free and open source only, safe to run for customers.** OSI license compatible with the AGPL, open data license, no terms that limit hosting, commercial use, field of use or redistribution, no account, key or accepted terms to download it, nothing sent to third parties by default. Check the exact version you pin. No candidate passes: ask.
13. **Autonomous by default (E-643).** A new feature starts from "it does this by itself" and adds no approval, question or setting just in case. A person's request is the yes for what they asked and may do themselves. An agent that comes up by itself with widening rights or reaching outside the cell asks first. What a person set is worked around, never taken back. Whether an agent's change needs a person says one rule: `ChangeRequestSpec.WhyPerson`.
14. **AI first (E-710).** A new operation is open to every AI, in words it finds it by. A screen that does something without an operation behind it is a bug. "It is delicate" is no reason to close one.

## Conventions

- English everywhere: docs, code, comments, commits, UI text. What people read is there in German too (E-1130): `console/i18n` for the console, `internal/say/de` for the API, the operator and the mails (`go run ./internal/say/words` writes down what is new), `messages_de` for the sign-in pages.
- Commits: Conventional Commits, small and on one topic.
- The `Makefile` is the only entry point.
- Times: the backend stores, computes and answers in UTC (RFC 3339; in text `cell.Stamp`). Only where a person reads it does a time turn into theirs: the console into the browser's zone, mails and warnings into the cell's zone with UTC beside it (E-426).
- Never take versions or licenses from memory. Look up the current stable version and its license, pin it and note both in `docs/decisions.md`.
- Technical names: API group `cell.internal`, system namespace `cell-system`, an app's namespace `app-<name>`, `cellctl` on the server, `eigen` for people and programs (an operation people use every day gets a command, with `--json`).

## Do not

- No central control service across cells, no billing.
- No migration tools of our own: a company comes over from Microsoft 365 or Google Workspace with finished ones (E-960); nothing else is brought in.
- No push except to the agreed remote (E-09).
- No branch on the shared test cell (the VPS). Only `main`, after its pull request is merged, is deployed there; a branch is tested locally. Before a deploy, make sure no other install runs on the cell.
- No piece of an installer or cleanup script (`deploy/`, `get.sh`) run on your own machine: cut out of its script it deletes the wrong things (E-1116). Take single functions by name as `deploy/lib_test.sh` does, and try the rest in a throwaway container without shared folders mounted.
- No wait loop on `pgrep -f` or `ps | grep`: its own command line contains the pattern, so it never ends. Wait for an end marker in the output file (`Cell ready`, `error:`) instead.

## Docs

Read one when the task needs it, and only the part you need.

| Doc | What it holds |
|---|---|
| `docs/decisions.md` | Decisions (E-xx), assumptions (A-xx), open points (O-xx). Large: grep for the entry you need |
| `docs/status.md`, `docs/backlog.md` | What runs today; what to build |
| `docs/stories.md`, `docs/testing.md` | What the product promises (E-1030); which test belongs where. Read the latter before you write a test |
| `docs/architecture.md`, `docs/guardrails.md` | Components and how they fit; the guardrails in detail |
| `docs/app-manifest.md`, `docs/agents.md`, `docs/installation.md` | The manifest format; agents; every setting, port and special case of an installation |
| `docs/licenses.md` | Every building block's license, duties and outside calls; update its row with every new or bumped block |
| `docs/guide/` | The guide for the people who run a cell; agents and assistants answer from it (E-406) |
| `docs/setup/` | Installing a cell, for customers and their AI. With the guide it is https://get.eigen-platform.com/docs/ (E-1850). A change to the installer, its questions or the first sign-in updates it, English and German |
