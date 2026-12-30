# Backlog

All features in one list, without phases (E-37). The order within an area follows the dependencies.

"Learned from" names the project a row takes its design from: we compared our features with leading projects (2026-12-02) and kept only what they do better and what fits.

## Direction (E-78)

An agentic operations platform for any software. It runs the apps of a company, and it gives agents one shared brain over them: context collected in the platform where it can be, MCP tools of the apps where it cannot, each agent getting what its permissions allow. Model access is a core part and provider-agnostic. The work happens in the office UI, an app of the cell like any other: everything it gets from the platform, every app can get.

Every feature is thought through to how it is used in the end: by IT in the console, by staff in the office UI and in the apps' own clients, by agents through the API.

## The boundary

- **Platform and console: technical operation.** Run, monitor, back up, check and approve apps. Here IT sees what happens in the cell and decides everything that applies to more than one person.
- **Office UI: the work.** All employees use the apps there and ask for new ones. The office UI lives in separate repos.
- **The seam:** requests from the office UI arrive through the platform API. What affects only one person runs restricted, without approval. What applies to everyone goes through the approval by IT in the console. The platform enforces which app may see which data.

Status:

- **running**: logic and UI are there (`status.md`)
- **API running**: the logic is there (platform API); the UI is still missing
- **open**: logic and UI are built together, once the feature is next

What the console shows comes from the API. Without an endpoint there is no UI, not even one with sample data.

## Platform and console

### Foundation

| Feature | Status | Depends on |
|---|---|---|

### Approvals

| Feature | Status | Depends on |
|---|---|---|
| Four-eyes principle | deliberately not now (E-49): an admin may approve their own change, the change log shows who approved | |

### Apps in operation

| Feature | Status | Depends on |
|---|---|---|
| A hosted company says what it does while its cell is being built (E-680 left it open): the sign-up asks the setup's first question during the 15 to 20 minutes of waiting and hands the answer to the cell, which opens with its apps under way | open | |
| An app works in another app while nobody is signed in (a nightly sync, an import): no person to act as and no token to exchange, so it needs a grant of its own beside E-529's per-person one (E-535 left it open) | deliberately not now (2026-12-13) | |
| Support tiers (built-in, integrated, generic, custom-built, adapted) | deliberately not now (2026-12-13) | |
| Apps and connected tools tell a person's assistant when something happened (MCP Events, SEP-3415, beta since November 2026): the platform asks each app and tool the person works in which events it has, subscribes by webhook at the API, checks the signature and passes a nudge on as it does for mail (E-1654), and renews it before it ends. Use case: a task somebody gave her in Office is known within seconds. First to find out: whether the gateway lets `events/*` through | when the first app speaks it (eigen-office#14) | |
| Unified data views, tasks first (eigen-platform#604): one view of a kind of data collected across every app that holds it (Vikunja, Forgejo, Nextcloud Tasks, an own app), for agents, people's assistants and apps alike. Spec it first, with tasks as the only kind in scope: which open standard the view follows (iCalendar VTODO over CalDAV, JSCalendar, the JMAP tasks draft), how each app's data gets in (the app speaks the standard; else an adapter per app in this repo, as the knowledge connectors), as the person with their rights, writes back, conflicts, paging. The format lives in this repo, never in an app's (guardrail 11). Since E-920 the data of any app is already read, found by meaning and asked with filters; what is left is one shape for a kind of data across apps, and writing | to spec (2026-12-14) | |
| Grant another app's tools by kind, not only by name (eigen-platform#605): an app uses the tools of every app that holds a kind of data (every task app), now and later, without a grant per app. Bigger idea, needs thought first: a grant that grows by itself when an app is installed weakens least privilege and the admin's one approval; how the admin sees and stops each app it newly covers (In and out, a notice), and what defines the kind (the job list of E-464, or the unified view above) | deliberately not now (2026-12-14) | Unified data views |
| The packer reads Helm charts too, not only Compose files: for an app that exists only as a chart, an agent reads its values and README (E-52) | deliberately not now (2026-12-13) | |

### The new console

The console is built anew from the user's design (2026-12-13, the artifact "Eigen Console: Design-Tokens"; E-552, E-559, E-577 to E-583). Open is what its API does not have yet.

| Feature | Status | Depends on |
|---|---|---|
| What the console could show once the platform has it (E-583, E-605): what a catalog app would replace, "instead of Slack" (a field per catalog entry, written per app) | open | |
| The ask box offers what the person asking may do: "Take back the last change" and "No updates tonight, please" stand there for somebody who may only read, too, and the agent then has to say no (seen while telling story D6) | open | |
| The copy a restore test puts up is no app of the company: while it runs, "Eigen Office (restore test)" stands under In and out and in Storage with "4 people" (seen while telling story D6) | open | |

### Building blocks (E-230)

Infrastructure the cell runs for apps, agents and outside clients, so nobody operates it themselves: one contract per block (credentials per client, health, update with rollback, backup when it holds data, change log); a new block is installed when its first client needs it. The platform limits nothing: a block serves one app or many and runs once or several times; it shows what a block needs and how full the machines are. Postgres, MariaDB or MySQL per app, the cache and a bucket per app are built; models are under Models. New blocks come in the order apps need them.

| Feature | Status | Depends on |
|---|---|---|
| Outside clients for a queue: another server or a laptop reaches the cell's queue on a port of the cell's address (E-214) with credentials of its own, over TLS, in the mesh by default, public only when a person approves; models, PostgreSQL, MariaDB and MySQL have it (E-231, E-370, E-372, E-418) | deliberately not now (2026-12-13): too heavy for the small test server | Message queue for apps |
| Message queue for apps (AMQP, or the protocol the first app that needs one speaks) | deliberately not now (2026-12-13): too heavy for the small test server | |
| Event streaming for apps (the Kafka protocol) | deliberately not now (2026-12-13): too heavy for the small test server | |
| Stores for data a plain relational database handles badly, chosen by the problem and not by the product: (1) records without a fixed form, different from entry to entry; (2) relations over many steps (who worked with whom, which part is in which product, what a failure affects); (3) search by meaning, for assistants and recommendations; (4) quick search over a lot of text, typos included; (5) measurements over time, many per second; (6) reports over millions of rows. Use cases: someone builds an app with an AI assistant, says what it should do and never picks a database, and the app gets a store that fits, with backup, restore and updates like every other; an admin installs a finished app that needs such a store and it just runs, instead of the packer turning it away. How: first what the cell's Postgres can do, by itself or with an extension, as that adds nothing to run; an engine of its own only where Postgres falls short at the sizes our customers reach, or where a finished app speaks only that engine's protocol. The packer reads from the source which of these problems an app has. Every new store follows the contract of the building blocks (E-230) and has a license that lets us run it for customers | deliberately not now (2026-12-13): too heavy for the small test server; open: which problem comes first follows from the first apps that have it | |

### Own and adapted apps

They are written outside, with the tools people like; the platform runs them (E-486).

| Feature | Status | Depends on |
|---|---|---|
| Own apps for everyone, in a sandbox (gate 2 of E-191). Use case: someone in marketing has built a small tool with an AI assistant and says "put it on our cell"; minutes later it runs at an address only they can open, without an admin, and whatever is wrong with it harms nobody else. It is the personal app that exists (E-189, E-362) inside a boundary; built: E-488, E-490 to E-494, E-500. Left before an admin switches own apps to `everyone`: a second domain on the cell. The walls hold: `TestOwnAppAttack` passed on a throwaway machine with one (2026-12-27) and runs there each night. Learned from: Sandstorm (each app reaches only what it was granted), and tools that put the review where an app is shared, not where it is built | open | |
| A cell that signs its own certificates reads its own Git host. Use case: a company tries the platform inside its own network, without a public address, puts its changed copy of a project into the cell's Forgejo and gives the platform that address. Today the answer is "signed by an authority nobody knows", and own and adapted apps have no way in. The cell's authority is in the ConfigMap `cell-ca`: the API can read it in addition to the public ones, and the sources Flux reads get it as `ca.crt` in their Secret. `TestAdaptedApp` skips on such a cell until then, so nothing but a cell with public certificates can run it (found 2026-12-27 on the throwaway machines) | open | |
| User namespaces (`hostUsers: false`) for every app: root in a container is nobody on the machine. Works on our machines with volumes of one machine, fails on volumes several machines share (NFS cannot map ids, checked 2026-12-11), so a rule has to know which apps have one; no boundary for strangers' code, that is the sandbox (E-490) | open | NFS with idmapped mounts |

### Monitoring and observability

| Feature | Status | Depends on |
|---|---|---|
| Disk per app: how much space each app's data takes, with a history like its CPU and memory (CPU and memory per app and machine, E-87, and disk per machine, E-266, run) | deliberately not now (2026-12-13) | |
| Mail per day on the cell's own mail server: in, out, bounced and spam, as the console's new design draws them (E-533 left it open). Switch on Stalwart's Prometheus endpoint through its settings (one ensure rule in `internal/stalwart`), add the mail server as a target of the `cell` scrape job with a keep-regex for its delivery and spam counters, and read the increase per UTC day from VictoriaMetrics. First check at `STALWART_COMMIT` which counters the build without the enterprise code has and what they are called; the oldest day sits at the 30-day retention edge | deliberately not now (2026-12-13) | |
| Findings with an agent action beyond duplicate apps (those are on What they do, E-464): for example an app nobody signed in to for 30 days, with Ops proposing what to do about it | deliberately not now (2026-12-13) | |

### Backups and data

| Feature | Status | Depends on |
|---|---|---|
| Sign-in to a copy of an app that signs in by OIDC: the copy reaches the identity alone (E-318), but a sign-in on it is not proven | open | |
| Moving in as the first person: who makes the first account over the link with the address or name they had on the old cell counts as "here already" (`movePeople`), so their old account stays behind and their apps take them for somebody else, for good (E-650 names the reason). The new cell should see that it is the same person, whose account did nothing yet but sign in and start the move, and give them the old one; until then the guide says to use another address (found reading the code for our own move, 2026-12-30) | open; small | on the move page, no question |

### Audit and security

| Feature | Status | Depends on |
|---|---|---|
| Post-quantum tunnels between machines: flannel `wireguard-native` is classical WireGuard (Curve25519), open to traffic recorded now and decrypted later where it crosses the internet. Switch once WireGuard or flannel offers a post-quantum handshake or a rotating pre-shared key in the style of Rosenpass (E-249) | open, waits on upstream | WireGuard, flannel |
| Post-quantum mesh for people: Headscale and the Tailscale clients use classical WireGuard and Noise. Update once Tailscale ships a post-quantum handshake (E-249) | open, waits on upstream | Tailscale, Headscale |
| Post-quantum signatures: ML-DSA for the cell's certificates (cert-manager, Let's Encrypt), the cell CA, Keycloak's token signatures and the release signature (`ssh-ed25519` in `get.sh`) once the Web PKI, OpenSSH and the libraries offer it (E-249) | open, waits on upstream | Web PKI, cert-manager, Keycloak, OpenSSH |
| The sensor cuts off an app whose web server hands each connection to a program as its input and output (busybox `httpd`, inetd, CGI), as a reverse shell does: the rule should tell a connection the app took from one it opened. Seen in the update test (2026-12-22); static pages in tiny images are served this way | open | Falco (`fd.is_server`) |
| A sensor alert keeps the verdict "harmless" after an admin allows the capability for good, where "allowed" is expected (`test/e2e/sensor_test.go`, live test 2026-12-13); whether the product or the test is wrong is not known yet | open | |
| The summary an auditor reads names changes and actions as the code does (`install`, `createUser`) and people by their sign-in names. It should read as the console does: "Installed Nextcloud", "Anna Weber" (`internal/api/evidence.go`; found telling C7, 2026-12-27) | open | |
| While a new version of the platform goes in, the console and Eigen Start did not answer several times for up to 15 seconds each (test cell, 2026-12-29, 02:33 to 02:36, seen from outside). Too short for the record (E-1258), long enough to be noticed: find out what the requests wait for | open | |
| Files past the malware scanner's limits by number and depth (10,000 files in an archive, archives nested more than sixteen deep) pass unseen, so malware as the last of 10,001 files gets in. Refusing them (`AlertExceedsMax`, the front telling the names apart) also stops ordinary archives of source code and photos; raising the numbers costs time instead, which has its own bound now. Weigh which does less harm (E-1473) | open | |
| A large catalog image stays unchecked for malware on a small machine: reading the assistant's image (1.2 GB) runs short at 512 MiB, and the second try waits for 1 GiB that a full machine never has free (E-613; seen on the test cell, 2026-12-28); two assistants at work kept the scan waiting there for hours the next night (seen 2026-12-29), and whether anyone is told is not checked. The release knows every catalog image by its digest: it could check them once and bring the list of their packages along, so no cell reads them itself | open | OSV, SBOM attestations |
| A build whose base image a registry holds back for a while ("429 Too Many Requests") fails at once and shows the registry's words. It should wait and try again by itself, and say so in plain words when that did not help: neither the source nor the person is the cause (`internal/controller/build.go`, `unbuilt`; seen in `outage-test`, 2026-12-30) | open | |

### Before the first customer cell (E-52)

| Feature | Status | Depends on |
|---|---|---|
| A domain for the addresses of the cells we host (`<company>.<domain>`), so the naming service can start (E-55, E-443), and with it the release naming that service by default (`CELL_NAMES_URL`), so every cell gets its ports checked from outside (E-538). Use case: a company without a domain, or one that only wants to try us, has a working address with certificates minutes after ordering. Rules: "eigen" in the name, cheap, apart from the brand domains, at a registrar that takes own nameservers with glue records. Free on 2026-12-11: eigenhome.com, eigencell.net, eigenapps.net, eigencell.de. With it: the delegation, an outside provider that holds a copy of the zone as the fallback (E-452), the higher limit at Let's Encrypt for it (E-475, some weeks ahead), and a first cell that gets its address and certificate this way | open: the name and the purchase are a person's decision | |
| Backward compatibility, what is left (what a cell stores moves along since E-670): the API keeps its promises from `/v1` on, with a guard over operations, inputs and answers; JSON in the platform database under the same guard; keys of plain-text settings and Secrets in apps' namespaces; the update test (E-750) also from the oldest supported release, not only the one before | open: with the first user | |
| Our own cell goes back from deploys of `main` to releases (E-750, E-1840). A cell deployed from a git clone in `/opt/cell` takes no release by itself, and the install command refuses it (`get.sh`, `deploy/update.sh`), so nobody but the nightly `update-test` walks the customers' way. To do: try the way back once on a throwaway machine (the release cut from the commit that runs, in place of the clone, data and settings kept), then write it down | open: before the first customer | |
| `TestMailboxes` and `TestOwnAssistant` run on a cell with people: their test people sign in with a second factor of their own instead of switching it off for everyone (`passwordOnly`), then both go on the list in `test/e2e/held` (E-1840) | open | |

### Identity

| Feature | Status | Depends on |
|---|---|---|
| Person changes with approval | open | |

### Agents

How people work with agents is in `agents.md`, the design in `architecture.md` (Agent harness), the reasons in E-88 to E-90. Each feature counts as running only with its check: the scripted-model tests (a fake of the model API) for everything around the model, `make e2e` for the flow through the API, Playwright for the console. A change of the prompt, the tools or the model is measured with `make evals` (E-770).

### Models

A core part of the platform, not an add-on (E-78): agents and apps reach models only through the cell's gateway, in one open API, so a provider can be swapped without changing an agent or an app.

| Feature | Status | Depends on |
|---|---|---|
| Model failover inside one call for apps and keys from outside, which today see the failing calls before a provider pauses; weights between providers. The ordered list, the pause and a model for long conversations run (E-201, E-280). Learned from: LiteLLM (router) | deliberately not now (2026-12-13) | |
| Soft budget, the line in the task: a task says in its answer that its budget is nearly used (the mail to the admins is built, E-176). Learned from: LiteLLM | deliberately not now (2026-12-13) | |
| System 1 decision models: a small, fast model answers a typed question (pick 1 of K, yes or no, a score) with probabilities in one pass and hands over to the full agent below a calibrated threshold. Only where fuzzy input must become a typed answer; a decision a rule can make stays a rule (guardrail 1). First candidate: a gate before the operator's diagnose task (transient, known cause, or needs the full agent); then sorting asks to agent, kind and app; screening logs and manifests for prompt injection only as an extra layer. Why not now: no volume, so nothing to save, and measured savings are small (arXiv 2610.02267: a claimed 23.9 % saving was 4.3 % once the gate's own tokens counted, a strict threshold cost 4.7 % more); confidence needs calibration per decision from real runs (26 % of an open model's answers at 0.9 or more were wrong, a 5 % miss target became up to 17 % on new data, about 50 runs per workflow, arXiv 2611.23751); not a safety gate (the open model missed about half of the injections hidden in documents); the wire API is unknown, an endpoint of its own would be a second adapter (guardrail 9, E-88, E-94); the strongest model is hosted only, against own models and EU hosting (E-48); its confidence is never a platform number (`agents.md`) and never decides an irreversible step (E-95). Meanwhile Model per task gives a simple task a smaller chat model through the same API, and the transcripts (E-98) already keep the typed steps a calibration needs. Revisit when paying cells make model cost or latency measurable: an open model behind the gateway as one more provider, judged by its miss rate on held-out runs and its full cost | deliberately not now | `make evals` (E-770) |
| Live voice: speech to speech on its own realtime connection; the transcript lands in the task | deliberately not now (2026-12-13) | |
| GPU machines: driver and container runtime set up by install and join, GPUs visible to the cluster, the operator places GPU apps and models on those machines, the console shows the GPUs per machine | deliberately not now (2026-12-13); open: no GPU to test on yet | |
| A shorter start for agents on the cell's own model: today every ask reads about 12,000 tokens of prompt and tools first, minutes on processors (E-1560); fewer tools and one shared beginning for all agents, which the model keeps | open: measure what a small model needs of the tools first | |
| Open models that see pictures and read PDFs: the second file of a Gemma or Qwen (mmproj) loaded beside the first (E-1560), so a task with a picture works without a provider | open: measure the memory and the seconds a picture takes on processors first | |
| The search by meaning answers in German as well as in English. Use case: someone types "Dienstleister für einen Tag Zugriff geben" and gets the page about outside support first. On a real machine six of the 52 questions of `TestKnowledgeMeaning` miss their answer (2026-12-27, `missed` in `test/e2e/testdata/knowledge.json`), four of them are about the cell, and the guide's pages stand there in English alone. To measure first: the guide's pages in German too, then how much farther away a page of the guide counts (E-489) | open | |
| A model call sent while the gateway rolls out after a change of the model settings hangs until the client gives up; rare, agents retry (live test 2026-12-13) | deliberately not now (2026-12-13) | |

### Learning across hosted cells (E-574)

The platform gets better from what the cells we host see: attacks, agent work, what fixed what. First for managed hosting; a self-hosted cell can join by its admin's choice. The cell sends only what its admin switched on (E-548), stripped of people, companies, names, addresses and content before it leaves; the pipeline that learns from it lives with our hosting, outside this repo (E-450), and its results come back to every cell as an ordinary release. The data and what we learn from it are ours; the platform stays AGPL.

| Feature | Status | Depends on |
|---|---|---|
| A cell shares what it learned, anonymized. Use case: the admin of a hosted cell reads on the cell's settings, in plain words, what it shares (attack patterns, agent work as typed steps, outcomes) and what never leaves (people, mail, files, app data, names, addresses), sees an example of the last batch, and can switch it off; a self-hosted admin switches it on there. The cell strips identities and content itself, by rule, before anything leaves; the receiving end is an open standard (OTLP or plain HTTPS), never a provider's API | open: waits for hosted cells with real traffic | A domain for the cells we host |
| Defenses that learn from every cell: attack patterns (paths probed, payload shapes, rates, sources by network, which bans held) counted across cells; a pattern seen in several cells becomes a protection rule (E-541) in the next release, so a new cell is protected against what hit the others. Use case: a scan that hits ten cells on Monday is blocked on all of them by Wednesday, and the protection page says the rule came from what other cells saw | open | A cell shares what it learned |
| The agents learn from their own runs: the transcripts' typed steps (E-98) of many cells show which causes, plans and tools fixed a kind of problem and which failed or were undone; the winners become harness changes, prompts, runbook notes and eval scenarios, each measured on the evals before it ships. Use case: the ops agent fixes a broken app in one turn where it once needed four, because the fix that worked in other cells is now its first guess | open | A cell shares what it learned |
| Our own operations model: a small open model fine-tuned on the shared, anonymized runs, behind the cell's gateway as one more provider (E-88), chosen per task where it beats a general model on the evals at less cost. Whether self-hosted cells get its weights is O-96 | open | The agents learn from their own runs, GPU machines |

### Distributed cell

One cluster across all machines, WireGuard in between (E-42); network for people through a mesh of its own (E-43); machines are added through the console (E-44). Running (`status.md`): machines with state, join command from the console, hardware load per machine with its apps, WireGuard between the machines, the mesh for people (E-56), apps moved off a lost machine (E-229) and a second copy of an app's data in another site (E-244, E-350). The rest is open.

- Add a machine over SSH from the console, building on the join command
- Latency per site
- An update that gives stored data another form while a machine with an API pod is switched off: the job waits two minutes for that pod, which nobody ends, and the update goes back (E-1580). It should count a pod on a machine that is gone as gone, once nothing there can write any more
- An update cut off while it gave stored data another form, whose way back failed too, and then a newer release instead of the same one again (E-670): only what the first had changed gets the newer one's steps. It should go back first and then forward like any other update
- Access for people through the mesh: the console shows how a device joins; the mesh joined to the company network (apps already reach office devices, E-419)
- Mesh shown on the test cell (built, not yet checked there): a device logs in through the browser (E-56); a client outside the cell joins and reaches the cell's apps; an app with reach "company network and mesh" refuses an internet client and admits a mesh device (E-528); a personal app's database reaches only its owner's devices (E-431)

### Self-hosting

| Feature | Status | Depends on |
|---|---|---|
| Cell across two servers without a private network (node traffic over public addresses, firewall per server) | running, not yet verified (E-61) | |
| Order a machine at the company's own provider from the console (Hetzner, IONOS, the large clouds), for a company that runs its own cell: the Machines page offers the size the cell needs (E-357), the company's own account at the provider pays, the machine joins by itself. No standard exists for ordering machines, so it is an adapter per provider (guardrail 9); to weigh: OpenTofu's providers or Kubernetes' Cluster API underneath. Not decided whether we want it: look again once our own hosting provides machines by itself | open: undecided | |
| The installer says in words that a registry gives no more images for now, and when to go on: today it stops after its minutes with "ImagePullBackOff". An installation takes about 35 images, most of them from Docker Hub, which gives an address without an account only so many within some hours, so a second try the same day, or an office with several, can meet it (seen once in a weekly run, 2026-12-27, the limit suspected, not proven). To weigh: the images of the platform's own parts from our own registry (E-1451 asks a busy registry again, but Kubernetes pulls these) | open | |

### The platform's own development on a cell

The platform's own development and releases run on a cell, as the first real user of it.

| Feature | Status | Depends on |
|---|---|---|
| Docker-based CI jobs (`container:`, `services:`) and a sandbox for critical jobs, in the catalog's Forgejo (E-306) | open; the sandbox runtime runs (E-490) | |
| Image registry in the cell (Forgejo's container registry; Zot or Harbor if it falls short) | open | |
| Releases, install address and platform images served from the cell | open | Image registry in the cell |

### The code itself (E-1464)

Each of these is worth it when somebody works at that place anyway, not on its own.

| Feature | Status | Depends on |
|---|---|---|
| One class for "an action and what became of it" in the console: `Doing` takes over from `Act` and from about 100 places that write busy, failed and again by hand. First take the reload out of its `try`: should a reload ever throw, "Try again" would send the action twice (`console/src/lib/doing.svelte.ts`) | open | |
| `Start.svelte` in two: the page, and one card that waits for an answer with its states and texts | open | |
| The mock server's answers in one file per area with the API's types; today one function of 2,400 lines that returns `unknown` | open | |
| `BackupTargetReconciler.check` in two: testing a place, and switching the cell to it under the lock | open | |
| Eigen Start sends a change again by itself while the platform updates itself or the sign-in restarts (503 `updating` and `sign-in-away`, E-1580, E-1056), as the console does (`src/lib/api/patient.ts` there); today the person reads why and presses again | open; seconds, a few times a year | |
| Eigen Start takes the console's core (reading, freshness, errors) from `@cell/ui` instead of its own copies | open; the two have different licenses, so whoever owns both decides first | |
| The platform's shared mailboxes in the kit of our own apps; ERP, HR and Service call them by hand | open | |
| A page left open rests everywhere (E-1126): `make perf` looks at Apps and Changes only, where 25 style calculations a second are allowed. Storage does 58 (its bubbles), Mail 55 and Team 32 (a picture drawn at every frame), Start 48 and Updates 35 (the agent's face while it works) | open; a laptop's battery, nothing anybody sees | |
| No reason of the console's own where the API has one: about 30 changes ("restarted from the console", "installed from the catalog") say to everyone why in the language of whoever pressed, while the API's own words are read in the reader's (E-1134). Done for access; the others are in `console/src` at `reason:` | open | |
| Rights and settings read once per request in CRM, ERP and Service; 150 to 280 ms per page with some thousand entries, nothing to feel in a small company | open | |
| The first call after an update that hung for 15 s (one of 1,700 on the test cell, seen once): probably the new API asking an identity that restarts, at a pod that is just gone. Waiting 5 s instead was built and taken back: whoever clicked came in no sooner, and Eigen Start and the agents' writes, which do not repeat such a call, would have failed. Worth it once it is seen again: ask anew instead of waiting less | open | |
| The watch for new commits skips a deploy whose app is removed: `watchCommits` (`internal/api/commits.go`) never looks whether the app still exists, so once its repository is gone too, the API log gets an ERROR every five minutes for good (seen on the test cell, 2026-12-28) | open | |
| An update of an assistant that rests is not counted as checked: with its person away nothing of it runs (`Resting`), and the change still ends as "app healthy with the change; 1 of 1 checks passed" (seen on the test cell, 2026-12-28). Say that it was not tried, and check it once it wakes | open | |
| Two apps from the same commit of the same repository, with the same Dockerfile and settings, are built once (seen on the test cell, E-1259); today one waits for the other and the layers are not shared, so it costs time, not stability | open | |
| The API holds the past as the operator does since E-1781: the long texts of what is over as hashes, the whole change read where someone opens it. Each of its two copies had 236 MB of 512 on the test cell (2026-12-30) with 1,212 changes | open: half its reads show a change whole, so each needs a look | |
| Deploys leave the cluster like changes and tasks (E-1057): they stay for as long as the cell runs, 1.5 MB on the test cell after a month | open | |
| A second copy somebody asked for takes the room of those the platform made by itself (E-1675); today it waits while they fill the disk. `shortOf` in `internal/controller/makeway.go` would count it, on machines the app may be on only | open | |

### Device management (E-575)

The cell manages the company's laptops and phones the way it manages its apps, for a company without IT staff: a device joins once with the person's company sign-in, and from then on the platform sets it up, keeps it updated and encrypted, installs what the person's role needs, holds it to the company's rules, and locks or wipes it when it is lost or the person leaves. Agents do the work; a person decides only what an undo cannot bring back (a wipe). Mechanism through open standards and open building blocks (guardrails 9 and 12): Apple's MDM protocol, Windows MDM (OMA-DM), osquery for what a device reports; Android has no open standard, so it is one adapter (guardrail 9) or deferred. Every building block's license is checked before it is picked.

| Feature | Status | Depends on |
|---|---|---|
| Macs join like Linux computers (E-830). Use case: someone with a MacBook downloads one file, opens it, and the Mac has the company's apps and is locked when lost. Our program needs its Mac half (`device.System`) and a signed, notarized package; lock and erase of a Mac are only reliable through Apple's MDM (NanoMDM), which also brings iPhones and iPads | waits for a person: an Apple Developer account (for signing and notarizing), its MDM vendor certificate, and a push certificate per company (E-624) | |
| Windows computers join the same way (E-830): our program's Windows half, apps through winget, updates, screen lock, BitLocker seen, lock and erase | waits for a person: a code signing certificate (without it Windows warns before the file opens) | |
| Android phones for work | waits for a person: a Google account for Android Enterprise; one adapter, since no open standard exists (guardrail 9) | |
| New builds of the program on computers are signed by our release, and a computer takes no other: whoever takes over a cell then cannot run their own program on the company's computers (E-830) | open | release signing |
| Only computers of the company may sign in to company apps, for companies that want it (E-830): the sign-in asks the computer, not only the person | open; not asked for yet | |
| When a person is locked or removed, their computers are handled in the same step: kept for the next person, or locked until they come back (E-830). Today an admin presses "It is lost" for it | open | |
| What an operation does, in plain English too (E-1144): where a person reads what an agent wants to do, the sentence comes from the contract and still names fields and operations; its German no longer does | open | |
| English says "cell" and "machine" where other products, and our German, say platform and server (E-1145) | open | |
| Publish an own app and share something with the company's knowledge from the start page (E-981). Today both open in the console | open; not asked for yet | |
| One person looking after many companies (tax adviser, IT partner), and companies with subsidiaries (E-1420): today each is a platform with accounts of its own and one switches between them | open; the user decides whether and when | |

### Native clients (E-172)

Not needed yet. Each row is large product work of its own, measured in weeks to months, not a slice of a day; none starts before it is asked for. Stacks, scope and the reasons are in E-172. Until then the console in the browser is the only client.

| Feature | Status | Depends on |
|---|---|---|
| API groundwork: a login client per native app (public, PKCE, app redirect), refresh tokens in Keychain or Keystore, pairing a device with a cell by a QR code from the console, several cells per app, a version handshake between app and cell | not needed yet; large | |
| Devices per person: list them in the console, remove one, cut all off when the person is locked or removed | not needed yet; medium | API groundwork |
| Approvals from an app client with a biometric check per decision (assistant tokens stay refused) | not needed yet; medium | API groundwork |
| Push relay in our own cell: stateless, passes payloads encrypted for the device to APNs and FCM; our Apple and Google keys never go into a cell | not needed yet; large | Apple and Google developer accounts |
| Console as an installable PWA that tells admins of warnings (the key and the sending are there, E-1140) | not needed yet; small | |
| Generated API clients (Swift, Kotlin) from `api/openapi.yaml` and the look for Swift and Kotlin from the knob table and `derive()` in `@cell/ui` (E-552, E-980) | not needed yet; medium | |
| Apple app in SwiftUI for iPhone, iPad and Apple Watch: an agent companion (approvals, state at a glance, ask, follow a task live), the six answer blocks drawn natively, widgets, notifications with actions, watch complications; store release | not needed yet; very large | API groundwork, devices, approvals from an app, push relay, generated clients, Apple developer account, demo cell for the app review |
| Android and Wear OS app in Kotlin with Compose, the same scope as the Apple app; store release | not needed yet; very large | API groundwork, devices, approvals from an app, push relay, generated clients, Google Play developer account |
| Desktop shell in Electron for macOS, Windows and Linux: loads the cell's own console, tray, notifications, signed builds and auto-update | not needed yet; large | PWA |
| Later surfaces: CarPlay, Android Auto, visionOS, Apple TV, a Mac menu bar app; Garmin, Huawei and other watches only through the phone's mirrored notifications | not needed yet | Apple app, Android app |

## Belongs to the office UI

Only what the platform provides for it is listed here.

| Feature | What the platform provides |
|---|---|
| Launch the apps one may use | List of apps per person (API running) |
| Request a new app, for certain people | Requests (E-494 to E-496, running): `docs/requests.md` is the interface |
| Give agents jobs in your own words | Tasks through the API |
| Guided flows: someone joins, someone leaves, a team needs a tool, create a team, give a department an app, something is broken, get something back | Requests (`docs/requests.md`) for an app or access to one; execution and approval in the platform |
| Connect your own assistant | Tool gateway, tokens, your own assistant over MCP (E-140) |
| Appearance per customer | - |
| Mail, mailboxes, central launcher for all tools | Mailboxes on the cell's own mail server (E-120); apps open a person's mailbox with that person's token (E-446); list of apps per person |

## Deliberately out

- Migration of existing IT landscapes beyond a company's Microsoft 365 or Google Workspace, which moves over by itself (E-960): file servers, Active Directory, line-of-business software
- Billing, central service across several cells. Accounts, plans and payment for hosted cells are on our website, outside the platform (E-450)
- Making software: an editor, a coding agent, project or repository management, pipelines for developers (E-486). The catalog's Forgejo is an app like any other
