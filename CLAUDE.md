# CLAUDE.md

Instructions for coding agents in this repo. Codex reads the same file as `AGENTS.md`.

## The product (read this first)

The platform runs a company's whole IT. The company picks the software it wants: apps from the curated catalog, the office suite, or its own builds. With one click it runs in a "cell" of the company's own (a k3s cluster), hosted by us or on the company's own servers (E-06). From then on the platform operates it: sign-in, backups, updates, repairs, rollbacks. The company needs no IT department.

- **Who it is for (E-404).** First: small and young companies without IT staff, which today end up on Microsoft 365 or Google Workspace by default. The person who runs the cell is often not technical. Build identity, rights and screens for a company with departments, not for a team of five. The problems we believe it solves for them: A-29 to A-35 in `docs/decisions.md`.
- **Service as a Software (E-95).** The platform does the IT work; it does not hand people tools to do it themselves. The operator does what a rule can do (guardrail 1). Agents do the rest, and they carry it out, not only propose it: a change the platform can undo applies itself. A person decides only what an undo cannot bring back, what reaches outside the cell, what costs money and what widens rights. What applies itself today, what a person's request is enough for and what waits: E-690.
- **Autonomous by default (E-643).** The platform works fully on its own. A person decides only what they explicitly set, what costs money (within a budget set once) and what deletes data for good. People shape the platform, not the other way round: they tell the agents what they want, and the agents make the settings. Where E-95 above lets more wait for a person, this is the direction. For a feature: guardrail 13.
- **A doctor, not a waiter (E-589).** A waiter brings what is ordered. A doctor examines you, says what is wrong in words you understand, recommends the treatment that works and stays until you are well, because you cannot judge it yourself. The platform with its agents is the doctor. It looks before anyone asks and acts where an undo exists, then tells what it did. Where a person's yes is needed it recommends one thing: why, and what happens without it. Never a menu without a recommendation, never "look into it" as a button: looking is our work. People review, agree and steer; their effort is the cost we keep lowest.
- **Delightful, not just efficient.** "Truly good service isn't just efficient. It's delightful." The platform is a service and is judged like one: not only whether the job got done, but how it felt to the person. Efficient but cold is not done. What that means for every screen and answer is the main UX goal below.
- **One brain for all agents (E-78).** One identity, one provider-agnostic model API, the cell's context and the apps' MCP tools. Each agent, ours or a person's own assistant, gets what its rights allow.
- **This repo and the office UI.** This repo is the platform, the API, the MCP gateway, the agents and the console: technical operation, for IT. The office UI, where staff do their daily work, lives in another repo and is an app of the cell like any other; it reaches the platform only through the API. It gets nothing another app does not get (guardrail 11).

## The line: we run software, we do not build it (E-486)

This line is thin, and we are close to it. Keep it in sight with every feature.

- **Ours:** running software a company uses or offers: install it from wherever it lives, sign-in, data, reach, sandbox, backups, updates, rollback.
- **Not ours:** making software. No editor, no coding agent, no project or repository management, no previews per branch, no pipelines for developers. People build with the tools they like; the code lives in any Git host, the Forgejo from the catalog included.
- **The test:** does it help to run what exists, or to create it? Then it is ours, or it is not. Our packer makes an app run here; it never changes what the app does.

## Stage: pre-alpha, ship features

**We are pre-alpha: the product does not really work yet, and there are no users and no paying customers.** Nothing breaks for anyone when something is unstable, so stability does not matter yet. What matters is progress: build features, fast.

- What a cell stores moves along by itself (E-670), and it costs one line. The code knows only today's form: no code paths for older data. When a change renames, removes or tightens something stored (a manifest field, a setting, an export's file, an object in `deploy/base`, an agent tool), `make check` fails and says which step to add at the end of `internal/format/steps.go`, such as `{Rename("App", "spec.needs.db", "spec.needs.database")}`. Additions need nothing: the check notes them in `internal/format/shapes`, commit that along. Never edit a step or a shape by hand to get past the check, and never move the test cell by hand instead.
- Everything else has no backward compatibility yet (E-226): the API under `/v0`, the ways of older releases, retired settings. Remove such code when you meet it.
- Pre-alpha ends with the first user. From then on the API keeps its promises too.
- Speed beats robustness and completeness, never the quality of what people see and use (see "World-class UX from the first commit"). Ship the working slice, then the next feature.
- This changes once there are paying customers. Until then, do not slow down for robustness nobody needs yet.

## Customer value first, technology second

The platform is deep technical work, and that makes it easy to ship mechanisms instead of value. Every feature starts from the people who use it.

- Before you build, name the real use cases from their side: an IT admin at a small company who is often not technical, staff in the office UI, an agent acting through the API. Write them into the feature's E-xx entry.
- Cut the feature by those use cases, not by the mechanism. People choose what they want in their own words ("keep this app's data in Germany", "run it only on machines we trust"). The mechanism (node selectors, drains, ingress routes, DNS records) stays underneath, at most one click deeper.
- The test: someone without IT knowledge (from HR, from marketing, a teacher) reaches the goal with the console and the agents, without help. A working mechanism alone is not done.
- When the technology and the person's experience pull apart, the person wins unless a guardrail forbids it.
- A small slice that serves a real use case beats a complete mechanism nobody asked for.

## World-class UX from the first commit

The bar is the UX of the best products (which ones: "Start from the best" below): people enjoy opening the console because it makes their task easy. Easy is the floor, delight is the bar ("Delightful, not just efficient" above). This is a quality bar, not a look to copy, and it holds for the first slice of every feature, not "later, when there is time". A screen that only works is not done, and neither is a command or an operation that only works.

### Every surface is designed

People and their AI meet the platform in the console, in a terminal, through the API and in the guide. All of them are designed, with one voice and the same words for the same things. Read the rules of a surface before you change it; its folder loads them or names them.

| Surface | Its rules | Look at your work |
|---|---|---|
| Console, sign-in pages | [docs/ui-rules.md](docs/ui-rules.md) | `make look RUN=Backups` or `PAGE=/backups` |
| Commands: `eigen`, the installation, `cellctl` | [docs/cli-rules.md](docs/cli-rules.md) | `make look CLI="apps list"` |
| API, and the tools an AI gets from it | [docs/api-rules.md](docs/api-rules.md) | `make look CLI="api show createBackup"`, then its whole answer |

The rules are there to start from what is known to work, not to hold anybody back. A better idea beats a rule: use it, and change the rule in the same pull request. What a program can judge is a test; all else is judgment.

### Start from the best, then ask whether it can be better

Good design needs judgment and stays partly a matter of taste. So we do not invent the wheel again: whatever a person meets (a page, a form, a setup, a mail, a command, an operation of the API, a page of the guide, an agent's answer) starts from the products that do exactly this best and that people already know.

1. **Look first.** Before the first line, name two or three best-in-class products for this very job, not for software in general (Vercel and Render for an app's page, 1Password for people and access, Linear for a list of work, Stripe for money and for an API, GitHub's `gh` for a command, Tailscale for devices). Look at how they do it today: the order, what they leave out, the words. Take what works and note it as "Learned from".
2. **Then add what only we can.** They give people tools; our agents do the work (E-95, guardrail 14). Where their page has a form, a filter or a button, ask what is left of it once the platform has already done the job: the person steers and reviews. That part is ours to invent, the rest is not.
3. **Then ask again, every time:** can it be simpler, clearer, cleaner, more modern, more agentic, more of a delight? A yes is work to do now, a "different, but not better" is none.

### Look at your own work

You can see. So nobody else is the first to see what you built: take the picture (`make look`, 20 seconds) or the real output, and judge it before you hand it over.

1. **Look at it as the person would**: the usual state, nothing there yet, something wrong; dark, light, on a phone, in German. A guess from the code does not count as having looked.
2. **Judge it hard, and in words**: what does one see first, and is it what they came for? What would the best product for this job do better? What could go without anybody missing it? Where does a line, a gap or a word sit wrong? Write down the three weakest points. Finding none means looking again, not that there are none.
3. **Improve these three and look again.** Stop when what is left is taste or no longer worth the time: mostly after two or three rounds, for a small change after one. Going in circles is no quality.
4. **Show it**: the pull request and the report carry the picture, before and after for a change. Whether it feels right is for the user to say, so they see it early.

### The main goal: it feels like a great person helping you

Removing friction is enough for simple tasks. IT work is rarely simple: requests come vague, half-right and in the person's own words, people change their minds and make mistakes, and today that is where they end up calling someone who knows IT. To replace that call, the platform has to look and feel like a great service person, not like a machine. This is the main goal of every screen, every agent answer and everything a person's assistant gets.

- **Room for the mess of real use.** Take a vague or half-wrong request and work out what is meant from its context; ask back once, patiently, when it stays unclear. Forgive the wrong term, the typo and the wrong click: undo is everywhere and nothing is lost. A person's mistake is something to fix with them, never something to point out.
- **Relatable.** Talk about their goal in their words, the way a colleague would, not the way a system logs.
- **Adapts to the person.** Notice who is asking (someone from HR, or the company's IT partner) and match depth, words and pace. Remember what they said and how they like to work, and never ask twice.
- **Recommends like a doctor (E-589).** Before a screen asks something, ask whether the platform could have done it itself: then it does, and the screen says so. What is left to ask comes as one recommendation with its reason, a yes that carries it out, and what happens without it. Other ways stay one click deeper.
- **Thinks ahead and closes the loop.** Offer the next thing they will need before they ask. Finish with what was done and what changed for them, and own a mistake of its own.
- **Soul.** A magical, intuitive interface and one thoughtful, consistent personality across the console, the agents and people's assistants. Warmth that helps; never decoration, or jokes that slow someone down. Get the small moments right: a setup finished, a problem solved overnight, a kind word when something failed.

The test: would the person rather do this with the platform than call someone who knows IT? If not, it is not done.

### Every message is a moment of the product

A message (an error, a warning, a notice, a success, an empty state, a wait, a mail, an agent's answer) reaches a person when they are unsure, stuck or worried. That is when they decide whether they trust us, and we compete for that trust with companies that have thousands of people and billions in funding. One message nobody can understand, or that looks like a default warning box, can cost us a customer. So a message gets the same care as a main screen: it is designed and written, never left over from the code. This holds for every change, from the first commit, and there is no "only an internal error": whatever the API, the operator or an app's part can say, a person or their agent reads at some point.

**First, make it unnecessary.** The best message is the one nobody has to read. Before writing one, ask in this order: can the platform solve it by itself; can it not offer what will not work; can it say so before the click instead of after it? Only what is left becomes a message.

**Then answer three questions, in this order, in words a teacher understands:**

1. **What happened**, for this person: one short headline about their thing by the name they know ("This export is too old to bring in"), not about our code.
2. **Why**, as one clear cause, and what it means for them: what still works, that nothing is lost, or what is.
3. **What now**: one recommended step as a button that does it, then at most two other ways. A message without a way out is a bug. If only time helps, say how long; if only someone else can do it, say who.

**No sentence without a gain (E-1147).** This holds for every text: the console, our products, mails, messages. Before a sentence stays, name what the person learns or decides by it. Nothing? Delete it; shorter is not enough. One word is better than a sentence: "Details" says that one can read it and need not ("This is the task, for whoever wants to read it here:" says no more).

- **Goes:** what the title, the button or the picture beside it says already; what the page is for or how to look at it ("Here you watch each one come in"); comfort nobody needed ("Nobody has to notice first"); what everyone knows how to do ("Press one to see …"); a second sentence that says the first again; "Gladly", "simply", "at a glance" as a filler. An empty state is often its title and its button.
- **Stays:** what somebody needs before a click that costs money, deletes, gives rights or takes long; what is lost and what is not when something failed; why, in a recommendation; how long to wait.
- **The test:** cover the sentence with a finger. Does anyone now do something else, or ask? If not, it goes.

**Words that never reach a person outside Details:** format numbers, status codes, codes such as `conflict`, file, folder and resource names, field names, API operations, Go or upstream errors, "invalid", "failed to", "unexpected". They go into `raw`, one click deeper, for agents and IT. A chain of clauses with colons is not a sentence. No blame, no "oops", no exclamation marks.

**Meaning lives in the API, not in the console** (E-519), because agents and people's own assistants read the same: `error`, `detail` and `next` carry the three answers, `code` is specific (`export-too-old`, not `conflict`), `next` names the `operation` that does the step. In Go it is one line: `errorf(status, "What happened | Why | What to do (operationId) | raw: technical text")`. `TestMessagesReadLikeAPerson` in `make check` refuses internal words and lets the number of old one-sentence texts only fall (E-730). A console that rewrites a bad message hides it from everyone else.

**The test before you hand over:** cause each message you added or touched, look at it in both tones, and read it aloud as someone from HR on a busy day. Do they know what happened, why, and what to press? If they would call someone, it is not done.

No feature ships as a mechanism alone. Whatever a person meets (a console screen, an agent's answer, what their own assistant gets) is designed, built and finished together with the logic, in the same piece of work.

- Plan the experience before the code: for each use case, what the person wants to reach, where they start, each step they take, what they see, and what they see when it fails. Write it next to the mechanism in the feature's E-xx entry or backlog row. A brief for another session or a subagent carries it too, never the mechanism alone.
- Start from the question the person brings to the screen, then the picture that answers it: a map, a chart, a diagram before text. High level first; logs, diffs and raw data one deliberate click deeper.
- Overviews, not dumps: a long list becomes a summary that opens to every detail (twelve variables, three secrets, two to enter; one click shows them all). Show what people recognize: the product's logo wherever a known product, tool, framework or service appears (grow the set in `console/src/lib/logos`), a file tree with icons per type instead of a list of paths, file contents with syntax highlighting, steps as connected phases one can open.
- Every item on a screen leads to an action: open it, fix it, or hand it to an agent from the ask box right there, with that item as context.
- Wherever an agent speaks, the person can answer: its text sits in the task conversation with a reply box and answer blocks, never as read-only output.
- An agent's answer shows what it understood, the causes it checked (confirmed and ruled out, with evidence), its plan, and a receipt that proves the result. Numbers come from the platform, never from the model.
- A failure says what failed, why in plain words, and what to do next (try again, adjust, ask the agent), with the evidence one click deeper. Never a raw error alone, never only "I can't". How it reads and looks: "Every message is a moment of the product" above. The shape is E-519: the API answers `error`, `code`, `detail`, `next`, `evidence` and `raw`; the operator writes messages with `cell.Failure`, `cell.TimedOut` and `cell.Took` (never `5m0s`); the console shows them with `Failure.svelte`.
- Done means walked: go through each use case in `make console-mock` (`http://localhost:5210`) as the person would, not only from picture to picture, and fix what is awkward before you hand over. This is design work, not testing, and no speed rule skips it. If the use is still awkward, the report says so instead of calling the feature done.

## Decide without asking

Decide like a senior engineer who knows the product. Record a real decision as an E-xx, list it in your report, and keep building.

Decide yourself:

- Anything whose answer follows from the product, the guardrails or earlier entries. A later E-xx wins over an earlier one; the start of an entry names the ones that replaced or narrowed it.
- Open points (O-xx) whose answer follows from the above: record them as E-xx and delete the O-xx row.
- Least privilege: a role or agent that can read or do more than it needs gets narrowed (E-63).
- Every real bug a review or a test finds, cheap edge cases included. Skip only a fix that is expensive or burdens everyone for a case almost nobody meets, and say so.
- Build the target directly, no throwaway interim steps. Prefer no new service over a new one.
- Look at how leading projects solve the same problem (read open-source code, observe closed products) and take what they do better; note it as "Learned from" in the backlog row or the E-xx.
- One API for every client: no console-only backend logic, tokens and components reusable, so mobile and desktop clients and a look per customer can follow.
- Install the tools you need on your machine.

Ask, once, short, with your recommendation, only for:

- what customers pay, which customers come first, and what to build next when the backlog does not say;
- which apps go into the curated catalog: top products only, never one added on your own;
- a change of the console's visual direction;
- anything outside the platform on a person's machine, such as the software next to the cell on the test VPS (Docker, Tailscale, monitoring).

The platform on the test cell holds nothing of value: change it without asking, within the deploy rules under "Do not". Elsewhere, confirm before anything destructive or hard to undo.

## Docs (read on demand, not up front)

Read a doc when the task needs it, and only the part you need. Never read all of them at the start.

| Doc | What it holds |
|---|---|
| `docs/status.md` | What runs today, one line per capability |
| `docs/stories.md` | What the product promises its people, line by line; `make stories` proves it (E-1030) |
| `docs/testing.md` | Which test belongs where, how to run it, the rules. Read it before you write a test |
| `docs/ui-rules.md` | How to lay out a page and a form: eighteen rules with their evidence. Read it before you build or change a screen (E-1340) |
| `docs/cli-rules.md`, `docs/api-rules.md` | How a command and an operation are designed. Read them before you add or change one (E-1900) |
| `docs/architecture.md` | Components and how they fit |
| `docs/app-manifest.md` | The app manifest format |
| `docs/backlog.md` | Features to build, platform vs. office UI |
| `docs/decisions.md` | Decisions (E-xx), assumptions (A-xx), open points (O-xx). Large: grep for the entry you need |
| `docs/licenses.md` | Every building block's license, duties and outside calls (guardrail 12); update its row with every new or bumped block |
| `docs/guide/` | The guide for the people who run a cell, by task; embedded in the release and answered from by the agents and people's assistants (E-406) |
| `docs/setup/` | Installing a cell, for customers and their AI: server, reverse DNS, domain, first day. With the guide it is the public site https://get.eigen-platform.com/docs/, built by `docs/site` (E-1850). A change to the installer, its questions or the first sign-in updates it, English and German |
| `docs/agents.md`, `docs/installation.md` | Agents; every setting, port and special case of an installation |

## How we work

- Features are in `docs/backlog.md`, with the line between the platform (technical operation) and the office UI (the work). A platform feature includes its logic and its screen in the console; both are built together. The console shows only what the API delivers.
- When something new runs: one line in `docs/status.md` (what runs, which test or demo step shows it).
- A change to what people do (a page, label or flow of the console, an API operation, a setting) updates the guide in `docs/guide/` in the same commit: the agents and people's assistants answer from it (E-406). Write only what runs; its test fails when the guide names an API operation, a console page or a console label that no longer exists.
- A new architecture decision or a new dependency: an entry in `docs/decisions.md`.
- Clean up when work is done: delete its merged branches locally and on the remote, remove its worktree, delete temporary files, and delete fully built rows from `docs/backlog.md` (`docs/status.md` holds what runs). Leave other sessions' branches and worktrees alone.
- Assumptions (A-xx) may be used. If one turns out wrong or expensive: stop, state the finding and the alternative, do not rebuild silently.
- When a new entry replaces, narrows, refines or amends an earlier one, mark the earlier one at its start in the same commit (`*Narrowed by E-xx.*`).
- A request from one app (an issue "requested by Eigen Office", a placeholder one manifest wants) is cut to the generic feature every app gets, or answered with the standard the app should speak instead (guardrail 11). Say which in the issue before building.
- Build what the backlog holds, no extras on the side. No MVPs, milestones or phases (E-37): the backlog is ordered by dependency.

## Speed: minimal checks, straight to main

- Run only `make check`: format, vet, lint, unit tests and build for the packages the change touched, never their dependents; it must finish within a few minutes. Run it once on the finished work and again only after a fix. No full suite before the merge: `main` runs it by itself after it (E-1440). Helpers when useful: `make test-pkg PKG=... RUN=...` (envtest), `make look` (pictures of a page or a command), `make console-mock` (the console to click through, `http://localhost:5210`).
- Changed what a person meets? `make check` names the stories that meet it and the command that walks them in a whole cell: run it before the merge, beside your other work (5 minutes, E-1650). It starts Docker by itself, in a cloud session too, where `docker info` finds none running. One that breaks on `main` keeps every deploy waiting. A new promise starts with a line in `docs/stories.md`.
- When the work is done, commit, open the pull request and merge it into `main` yourself.
- **`main` tests itself (E-1440):** after every merge the workflow `tests` runs everything a computer can run, each night `nightly` and the runs on real machines (`docs/testing.md`, "When what runs"). Nobody waits for it. Red on `main` comes before anything else: whoever merged repairs it or takes the merge back. Only a green `main` goes to the test cell, so whoever deploys looks first; what only a real machine shows turns up there.
- **What turns up becomes a test (E-1326).** A bug found on the test cell, in a review or by a test person is fixed together with the test that would have caught it, at the lowest place in `docs/testing.md` that can show it; the test fails without the fix. Only a real machine shows it: a line in `test/e2e` or `test/outage.sh`. No test is possible or worth it: the pull request says why in one sentence.
- **Who builds does not judge what is risky (E-1326).** `make check` names it: larger changes to rights and yeses, sign-in, deleting and restoring, the installer and updates, and to what cells store. Then one agent with a fresh context reads the diff before the merge. It gets the aim and the diff, not your reasoning, and one task: break it, and prove each finding by a failing test or the exact way there. One round, no second; fix what is proven, then merge. Nothing else gets a review (E-701).
- **Stop when nothing moves (E-1326).** Every wait has an end and a limit, set before it starts. Two looks without news: stop waiting, find out whether the other side still lives, then go on or report. The same way failed three times: take another or report, never a fourth try. Whoever starts a helper tells it when to stop, and stops it when what it was for is over. An idle agent is not free: each look sends its whole conversation again.

## Architecture guardrails

1. Deterministic first. What a rule can solve gets no LLM.
2. The manifest is the truth. The desired state is declared in Kubernetes resources; nobody changes running systems by hand.
3. Agents act only through the platform API. No direct cluster or shell access past the operator.
4. Every change runs the same way: snapshot, change, health check, rollback on failure, entry in the change log.
5. One cell per customer. No multi-tenant code inside a cluster.
6. Compose building blocks instead of building new ones. Own code only for the operator, API, agents and console.
7. Name-neutral. No product name in identifiers, API groups, namespaces, image paths or CLI names; the technical prefix is `cell`. The one exception is what people type every day: `eigen` (E-1890), said only in `internal/cli/name`.
8. No secrets in the repo. Credentials are created in the cell and live there as Secrets.
9. Standards, not providers (E-434). Our code reaches every outside service and building block through an open standard (ACME, OIDC, OAuth, MCP, A2A, S3, SMTP, the model API, Kubernetes) and works with every provider that follows it, so no cell and no customer is tied to a provider. Where it makes sense, the cell also runs the building block itself as an option (mail, databases, S3 storage, the model), so a company needs no outside provider at all. Provider names appear only as display data (logos, names, setup steps). One provider's own API is used only where no standard exists, as one adapter in one place, recorded as an E-xx with its trade-off. Replacing a building block changes its settings or that adapter, never its callers.
10. Run only what is used. A service the cell does not need is switched off, also one a package pulls in (rpcbind with nfs-common, E-256): every listener costs memory and is one more thing reachable from outside.
11. 100% agnostic, no exceptions. Every feature works the same for every app, every provider and every tool: not 80%, not 90%, all of it. We promise the open source IT operations platform for any software; a platform that slowly fits one app (Eigen Office included) breaks that promise.
    - No format, contract, schema, field, placeholder, claim, tool name or code path that exists for one app or one tool. Eigen Office is a catalog app like Forgejo or Nextcloud and gets nothing they do not get.
    - Open standards first (OIDC, SCIM, MCP, CalDAV and iCalendar, JSCalendar, WebDAV, S3, SMTP and IMAP, OpenAPI). Where none fits, the platform gives generic access to each app's own interface as the person, and the consumer (an app, an agent) adapts to that interface. The platform never builds a translation layer for one consumer.
    - A format of our own only when no standard exists and several unrelated apps need it: defined and documented in this repo, never in an app's repo, and named neutrally (guardrail 7).
    - The test before building: would an unrelated app (Nextcloud, Odoo, a company's own build) use this exactly as written, and would it still make sense if Eigen Office did not exist? If not, it does not go into the platform.
12. Free and open source only, safe to run for customers. A major selection criterion, checked before features or fit: every building block the platform ships or pulls (tool, library, image, plugin, rule set, dataset, catalog app) must be one we may run for paying customers inside an AGPL platform, without legal or regulatory risk.
    - Code under an OSI-approved license, data under an open data license (CC0, CC BY, ODbL), compatible with the AGPL.
    - Nothing whose terms limit hosting for others, commercial use, field of use or redistribution: no BSL, SSPL, Elastic License, Commons Clause, "sustainable use" or "fair code" licenses, no vendor EULA (MaxMind GeoLite2, for example), no download that needs an account, a key or accepted terms. A free tier of a proprietary product is not open source.
    - No telemetry or calls home to a third party by default: a cell sends nothing out that its admin did not switch on (data protection).
    - Check the license of the exact version you pin, since projects relicense; record license and version in the E-xx, and meet its duties (attribution, notices, source offer).
    - If no candidate passes, say so and ask; never pick one that does not.
13. Autonomous by default (E-643). Everything the platform can decide, it decides and carries out itself: what runs, where it runs, how much it gets, when it changes. Three things stay with a person: what they explicitly set, what costs money (they set a budget once, and within it the platform books by itself) and what deletes data for good.
    - Explicitly set means a person chose it: a site or machine for an app, a version to hold, a size, a window, Ask first for an agent. A default is not a choice, and neither is a value the platform or an agent wrote. A setting said to an agent in plain words counts the same as one made on a screen. The platform works around such a choice and never takes it back, least of all unnoticed; when it gets in the way, the platform says so and recommends one change.
    - Widening rights or reaching outside the cell: a person's request is the yes, without a second approval, for what they asked and may do themselves. An agent that comes up with it itself asks first.
    - A rule decides what can be known beforehand (guardrail 1); agents decide the rest. One machine or several, small or large: the platform sorts it out, and nobody has to know.
    - Keep it simple. A new feature starts from "it does this by itself" and adds no approval, question or setting just in case. More guardrails come when use shows they are needed.
    - One rule says what an agent's change needs a person for: `ChangeRequestSpec.WhyPerson` (E-690). A new kind of change goes in there, with the reason a person reads; no approval of its own beside it.

14. AI first (E-710). We are an AI services company: AI does the whole job of the IT department. Everything a person can do in the platform, an AI must be able to do for them: their own assistant over MCP, the cell's agents, and agents of other systems over A2A. And everything an AI can do, a person can see, steer and undo. This holds for every feature from its first commit; no one should have to ask for it again.
    - A new operation is open to every AI by default: `findOperation` and `callOperation` reach it without any work. Describe it in words an AI finds it by, and put into `x-asked` how people ask for it in other words (E-1201). Give it a tool of its own (`x-assistant`, `x-agent`) only when it is used often.
    - The harness guides, it is no prison (E-760). An agent's prompt holds only what it cannot know. What is special about your feature, and its tools, goes into a topic (`internal/agent/topics`), which the agent opens when it needs it; what the API enforces and says is not repeated there.
    - A screen that does something without an operation of the API behind it is a bug: no AI reaches it.
    - Close one (`x-closed`, with the reason) only when no person could want an AI to do it, such as an agent's own bookkeeping. "It is delicate" is no reason. Say instead what stays with the person: `x-needs-yes` (cannot be undone, costs money), `x-credential` (only they enter it), `x-for-person` (only they read the answer), `x-opens` (gives rights or reach). `TestEverythingIsOpenToAI` fails on anything else.
    - A check in a handler never refuses an assistant for being one (`c.Via != ""`). It refuses an app acting for a person (`ViaApp`) where the person must have meant it.

## Conventions

- Language: English everywhere, for a global audience: docs, code, identifiers, comments, commits and UI text. What people read is there in German too (E-1130): the console's words beside its source (`console/i18n`, E-1133), what the API, the operator and the mails say in `internal/say/de` (E-1134; `go run ./internal/say/words` writes down what is new), the sign-in pages' in `messages_de`.
- Commits: Conventional Commits, small and on one topic.
- Go: current stable version, `gofmt`, `go vet`, `golangci-lint` (all in `make check`).
- Tests: unit tests next to the code, controllers with envtest, end to end against a local cell.
- The `Makefile` is the only entry point (`make help` lists the targets).
- Times: the backend stores, computes and answers in UTC (RFC 3339; in text `cell.Stamp`, "2006-01-02 15:04 UTC"). Only where a person reads it does a time turn into theirs: the console into the browser's zone, mails and warning channels into the cell's zone with UTC beside it (E-426).
- Never take versions or licenses from memory. When adding a building block, look up its current stable version and its license (guardrail 12), pin it and note both in `docs/decisions.md`. The research notes there show that several building blocks changed a lot recently.

## Technical names

| What | Name |
|---|---|
| API group of our own resources | `cell.internal` (placeholder, defined in one place) |
| System namespace | `cell-system` |
| Namespace per app | `app-<name>` |
| CLI on the server | `cellctl` |
| CLI for people and programs | `eigen` (`internal/cli`); a new API operation people use every day gets a command, with `--json` |

## Do not

- No central control service across cells, no billing.
- No migration tools of our own: a company comes over from Microsoft 365 or Google Workspace with finished ones (E-960); nothing else is brought in.
- No push except to the agreed remote (E-09).
- No wait loop on `pgrep -f`/`ps | grep` for a process (an install, a test run): the loop's own command line contains the pattern, matches itself and never ends. Wait for an end marker in the output file (`Cell ready`, `error:`) instead.
- No piece of an installer or cleanup script (`deploy/`, `get.sh`) run on your own machine: cut out of its script it deletes the wrong things (E-1116). Take single functions by name as `deploy/lib_test.sh` does, and try the rest in a throwaway container without shared folders mounted.
- No branch on the shared test cell (the VPS). Only `main`, after its pull request is merged, is deployed there; a branch is tested locally. Before a deploy, make sure no other install runs on the cell.
