# Backlog

All features in one list, without phases (E-37). The order within an area follows the dependencies.

"Learned from" names the project a row takes its design from: we compared our features with leading projects (2026-12-02) and kept only what they do better and what fits.

## Direction (E-78)

An agentic operations platform for any software. It runs the apps of a company, and it gives agents one shared brain over them: context collected in the platform where it can be, MCP tools of the apps where it cannot, each agent getting what its permissions allow. Model access is a core part and provider-agnostic. The work happens in the office UI, an app of the cell like any other: everything it gets from the platform, every app can get.

Every feature is thought through to how it is used in the end: by IT in the console, by staff in the office UI and in the apps' own clients, by agents through the API.

## The boundary

- **Platform and console: technical operation.** Run, monitor, back up, check and approve apps. Here IT sees what happens in the cell and decides everything that applies to more than one person.
- **Office UI: the work.** All employees use the apps there, request new ones, ask for features and try them out for themselves first. The office UI lives in separate repos.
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
| Console in the browser, login through the identity service | running | |
| Overview: state of the cell, open approvals, latest events | running | |
| Live events | running (overview) | |
| Light and dark tone | running | |
| First setup of a new cell | open | |
| Platform database: one Postgres (`cell-db`) for records that are not desired state (task conversations, model usage, later memory and the context index); only the API reaches it (own apps write to the context index through it, E-239); backed up like an app's database, restored by `make dr-test`; after a restore, conversations whose header is gone come back read-only and no run resumes, and the test proves that no finished change runs again; today's tasks move in once | built: `cell-db` with the transcripts of tasks (E-98); backup, `make dr-test`, model usage and the move of today's tasks open | |
| Platform database survives an outage: on a cell with two or more machines, `cell-db` runs a standby on another machine with automatic failover, so a lost Postgres pod or machine does not stop changes through the API (each change writes its audit row first); one machine keeps one instance; the API reconnects without a restart; a test kills the primary and a change succeeds afterwards; later, only if outages show up: audit rows held in Kubernetes while the database is down | open | Platform database |
| Several API pods: the locks for departments, teams and the login policy move into the platform database; today each holds for one process, which is why the API updates with Recreate | open | Platform database |

### Approvals

| Feature | Status | Depends on |
|---|---|---|
| Approve and reject changes | running | |
| Approve requests from the office UI (new app, feature for everyone) | open | Requests API |
| See before approval which data and permissions an app gets | from the manifest built (E-222); open: data it reads from other apps | Data access per app |
| Improve changes, preview, undo with one call | open | |
| Four-eyes principle | open | O-12 |
| Approval policy: what the platform can undo applies itself, a person decides the rest (E-95) | built (E-205, E-221, E-237) | |
| Roles in the console: managers approve for their department, auditors read only | built | E-119 |

### Apps in operation

| Feature | Status | Depends on |
|---|---|---|
| Installed apps with state, version, address | running | |
| Install by IT: catalog, own manifest | running | |
| Default set: apps a new cell starts with (among them parts of the office UI), installed and updated like any catalog app | open | First setup |
| Model access for apps: an app declares it in the manifest and gets the cell's model gateway with its own key and budget, no provider key in the app | running (E-81, verified on the test cell 2026-11-27) | Model gateway |
| Packaging of an open-source project by an agent (Compose) | running | Helm charts: O-15 |
| Update and remove | running (by hand; from the catalog in the update window, E-380) | |
| Enforce data access per app: which people, which data | open | |
| Reachability per app (public, behind login, company network only) | open | O-05 |
| Support tiers (built-in, integrated, generic, custom-built, adapted) | open | |
| Services of the cell (login, ingress, databases, storage, tool gateway, system mail) | open | |
| Apps of several containers: the other services of a Compose file (worker, scheduler, web server in front) in the app's pod, packaged by the agent | built, unit-tested (E-112); waits for the daily run | |
| A cache of the app's own (Valkey, memory only) | built, unit-tested (E-111); waits for the daily run | |
| The packer reads Helm charts too, not only Compose files | open | O-15 |
| Technical actions in an app by an agent (e.g. set up a mailbox in an app) | open | O-14, O-18 |
| Capability map: what each app of the company can do, so overlaps show and people find the app they already have. Use cases: the admin of a company whose apps grew over the years, some built with an AI assistant, asks "which of our apps do the same thing, and what can go?" and sees the jobs to be done with the apps that do each, the overlaps first, each with a recommendation (keep, merge, remove) and the numbers behind it (who uses it, what it needs); someone in the office wants to write an invoice and hears "you have an app for that" before they request or build another one; an agent asked to install or package an app says first what already covers it. How: a fixed list of capabilities, ours and versioned with the release, so two readings of an app give the same answer. Catalog apps carry theirs in the manifest, set by us (guardrail 1). For a deploy the packer reads the source and picks only from the list, each pick with the file it rests on; what fits nothing is reported as a gap in the list, never invented as a new entry. An app known only by its image has no source to read: its docs and labels count, and the map says so. An admin can correct a pick, and a new version is read again. First list, to refine with the first real cells: *communication* (mail, chat, video calls, calendar, contacts); *files and documents* (file storage and sync, office editing, wiki, notes, forms and surveys, e-signature); *work* (projects and tasks, boards, time tracking, whiteboard and diagrams); *customers* (CRM, helpdesk, newsletter, website, booking); *finance* (invoices, accounting, expenses, inventory and ERP); *people* (staff directory, absences, recruiting); *development* (code hosting, CI, issues, package registry); *data* (dashboards, low-code databases, automation); *IT and security* (passwords, monitoring, backup); *media* (photos and video, design) | open | Usage numbers for the recommendation; the hint before a request: Requests API |

### Building blocks (E-230)

Infrastructure the cell runs for apps, agents and outside clients, so nobody operates it themselves: one contract per block (credentials per client, health, update with rollback, backup when it holds data, change log); a new block is installed when its first client needs it. The platform limits nothing: a block serves one app or many and runs once or several times; it shows what a block needs and how full the machines are. Postgres, MariaDB or MySQL per app, the cache and a bucket per app are built; models are under Models. New blocks come in the order apps need them.

| Feature | Status | Depends on |
|---|---|---|
| Outside clients for a block: another server, a laptop or a BI tool reaches a database or a queue on a port of the cell's address (E-214) with credentials of its own, over TLS, in the mesh by default, public only when a person approves | models: built (E-231); PostgreSQL of an app or of the cell (E-370, E-372): on the test cell; MariaDB and MySQL (E-418): built, not yet on the test cell; open: a queue, once a queue block exists | |
| An app's MariaDB or MySQL: a test on the cell of the move off a machine declared gone (E-301) | open | |
| Message queue for apps (AMQP, or the protocol the first app that needs one speaks) | open | |
| Event streaming for apps (the Kafka protocol) | open | |
| Malware scanner as a building block (part B of E-451): one scanner in the cell checks files and mail for every app, the company's own included, and for the cell's mail server. Use cases: an employee uploads an infected file to the file cloud, or a mail with an infected attachment arrives, and neither reaches a colleague; the admin reads which file, from whom, in which app, and that it is in quarantine, and can release it; a company's own app with an upload field declares one line in its manifest and has its uploads checked; an app whose Compose file brings a scanner of its own uses the cell's, as with its Postgres or cache, and the deploy page no longer says that files and mail are not checked. Shared by design: the scanner keeps no data, only signatures, so one serves all and needs no backup. Candidate: ClamAV (GPL-2.0), offered over ICAP (RFC 3507), the open standard for it, which Nextcloud speaks, and over clamd's protocol for apps that know only that; Stalwart asks it as a milter. What apps reach must offer scanning only: clamd's own port has no login and takes commands from whoever reaches it. It asks for 3 GiB of memory or more, so it runs only once an app or the mail server uses it (guardrail 10), and the page says before switching it on whether the cell has the room (E-357) | open | |
| Stores for data a plain relational database handles badly, chosen by the problem and not by the product: (1) records without a fixed form, different from entry to entry; (2) relations over many steps (who worked with whom, which part is in which product, what a failure affects); (3) search by meaning, for assistants and recommendations; (4) quick search over a lot of text, typos included; (5) measurements over time, many per second; (6) reports over millions of rows. Use cases: someone builds an app with an AI assistant, says what it should do and never picks a database, and the app gets a store that fits, with backup, restore and updates like every other; an admin installs a finished app that needs such a store and it just runs, instead of the packer turning it away. How: first what the cell's Postgres can do, by itself or with an extension, as that adds nothing to run; an engine of its own only where Postgres falls short at the sizes our customers reach, or where a finished app speaks only that engine's protocol. The packer reads from the source which of these problems an app has. Every new store follows the contract of the building blocks (E-230) and has a license that lets us run it for customers | open: which problem comes first follows from the first apps that have it | |

### Adapted apps, technical side

What is wanted and tried out happens in the office UI; the platform builds, operates and approves.

| Feature | Status | Depends on |
|---|---|---|
| Personal apps, gate 2: every member, behind a sandbox runtime, second domain, quotas (egress limits run for every personal app already); opens after an adversarial run on the test cell (E-191, A-23) | open | |
| Reapply adaptations on every update | open | |

### Monitoring and observability

| Feature | Status | Depends on |
|---|---|---|
| Diagnosis of an app: pods, logs, events | running | |
| Diagnosis by the ops agent | running | |
| Metrics: CPU, RAM, disk per app and cell, history | CPU and memory per container and machine, now and over 1 h, 24 h or 7 d, running (E-87); disk history and growth per machine (E-266) | Metrics component |
| Action record: every action in the cell (changes, restores, restarts, rollbacks, machines joining or leaving, cell settings), by people, agents or the operator, with actor, start and end, targets, what it affected, outcome and task; in the platform database | built (E-118): every changing API call, refusals of known callers, the operator's runs and machines joining or leaving; not yet verified on a cell | Platform database |
| Map: wiring, traffic, outbound connections, agents | open | Metrics |
| Findings with an agent action (e.g. unused or duplicate apps) | open | Usage numbers; duplicate apps: Capability map |
| Warnings and notifications to IT | built: a mail to the admins when an app needs attention (E-82), the default warnings (E-260), security warnings (E-261) and backup health (E-262), also to chat, push and incident services (E-267); other events open | System mail |

### Backups and data

| Feature | Status | Depends on |
|---|---|---|
| Backups per app, trigger a backup now | running | |
| Restore over the current state | running | |
| Sign-in to a copy of an app that signs in by OIDC: the copy reaches the identity alone (E-318), but a sign-in on it is not proven | open | |
| Set and change the backup target (console, API) | running | |
| Export of all data and move to own infrastructure | open | |

### Audit and security

| Feature | Status | Depends on |
|---|---|---|
| Change history with originator and result | running | |
| Audit log with export | built (E-118): console audit log per period with CSV export; not yet verified on a cell | Action record |
| What goes to the model provider | open | E-48 |
| Who can open what, what leaves the cell | open | Data access per app |
| Malware check of apps before they run, and every night after (part A of E-451). Use cases: someone deploys an app they built with an AI assistant, and one of its packages is known to steal credentials: the deploy stops before anything of it is built or runs, says which package, what it does and which file brings it in, and offers to let the agent replace it; a package an app has used for months is found to be malicious: the next morning the admin reads which app had it, that the app is cut off from the network with a snapshot taken, and what to change (its passwords and keys), with the agent ready to do the rest. How: the packages of the source and the image against the OSV database, which includes OpenSSF's list of malicious packages; from a copy in the cell, so no list of the company's software leaves it. A job per check, nothing that keeps running. Holes without malware never stop a deploy: they become update work for the agents. The same check is an operation of the API, so the company's own build jobs and assistants can ask it too. Limit, said on the screen: it knows reported packages, not new malicious code; an agent reading the source may add a hint, never a clean bill | open; not at the same time as the Capability map, both change the deploy scan | |
| Sensor for apps that run (part C of E-451): a hijacked app that mines, opens a shell to the outside or reads what it should not is noticed on the machine, cut off from the network, and explained by an agent. Candidates: Falco, Tetragon; what they take on every machine is to be measured first. After A and B, once an agent sorts the false alarms, so an admin who is not technical never sees a raw one | open: after A and B | Malware check of apps |
| Post-quantum tunnels between machines: flannel `wireguard-native` is classical WireGuard (Curve25519), open to traffic recorded now and decrypted later where it crosses the internet. Switch once WireGuard or flannel offers a post-quantum handshake or a rotating pre-shared key in the style of Rosenpass (E-249) | open, waits on upstream | WireGuard, flannel |
| Post-quantum mesh for people: Headscale and the Tailscale clients use classical WireGuard and Noise. Update once Tailscale ships a post-quantum handshake (E-249) | open, waits on upstream | Tailscale, Headscale |
| Post-quantum signatures: ML-DSA for the cell's certificates (cert-manager, Let's Encrypt), the cell CA, Keycloak's token signatures and the release signature (`ssh-ed25519` in `get.sh`) once the Web PKI, OpenSSH and the libraries offer it (E-249) | open, waits on upstream | Web PKI, cert-manager, Keycloak, OpenSSH |

### Before the first customer cell (E-52)

| Feature | Status | Depends on |
|---|---|---|
| Hosting profile (E-450): what a cell we host for a customer has on top of the platform, as settings the installer reads, never a default and never a second edition: the support account in `cell-support`, where the customer manages their plan (a web address and its name), and whatever else we decide. A cell without a profile shows nothing of it | open, the split is decided (E-450) | E-393 |
| A hosted cell comes up without a person, the platform's part (E-450): the first step of our hosting, before anyone can book more. Use case: a company orders a cell, and a little later the person who ordered it gets one mail with the address and the link to sign in; nobody of ours typed anything. The platform owes it an installation that asks nothing (the profile and the settings the installer already reads), says in a form a program reads that the cell is ready or why not, and sends that first invite. The automation around it (machines, DNS, orders, accounts) lives outside this repo; it ends with the installation, after which the operator alone runs and updates the cell (guardrail 2) | open, first of the hosting rows | Hosting profile |
| Book more capacity in a hosted cell (E-450). Use case: the cell is getting full, the Machines page says so and by how much (E-357), and the admin presses *Book more capacity*. The button says that it leaves the console for our website; there they sign in if they are not, and book. The machine is then provided and joins by itself, the console shows it arriving and the Room bars drop; nobody of ours does a step. The ops agent gives the same link when it finds the cell too small. Plans and payment stay on the website; whether the console shows a price is open (O-93). In a cell without a profile the button stays *Add a machine* | open | A hosted cell comes up without a person; O-92, O-93 |
| Pin third-party images by digest | running (`deploy/images.lock`, E-76) | |
| Short-lived tokens for the tool gateway | running, not yet verified (E-74) | |
| Do not count the wait for the login proxy against the deadline of the app | running, not yet verified (E-75) | |
| Restart of an app as an API action | running | E-73 |
| Console: hide actions for viewers | running | E-72 |
| Encrypt database backups and their WAL in the cell before they leave it (today only volume backups are encrypted with the backup key) | running, not yet verified (E-67) | |
| Backup targets over HTTPS only, plain HTTP only for a private network on purpose | running, not yet verified (E-68) | |
| A target set again by the installer goes through the operator's checked switch under the gateway lock | running, not yet verified (E-69) | |
| Join keys: the joining machine reads the key without the command line, the key expires on join, the policy bounds its lifetime | running, not yet verified on a real cell (E-64) | |
| Namespaced permissions for operator and API instead of cluster-wide ones | running, not yet verified (E-70) | |
| Backward compatible formats: the manifest, the API, settings and data formats carry a version; a new field has a default or a conversion, so apps and cells made by an earlier release keep working after an update and move themselves (the end of E-226). Required from a beta release or the first user on, whichever comes first; until then nothing is built for it | open | |

### Identity

| Feature | Status | Depends on |
|---|---|---|
| Accounts and groups, members, app password | running | |
| Access per app through groups | running | |
| Invite a person: a mail with a link, the person sets password and second factor; no credentials sent by hand | built; on the test cell the invite is mailed (e2e `TestPeople`, 2026-12-06); not yet: a person following the link | System mail |
| Person changes with approval | open | |

### Agents

How people work with agents is in `agents.md`, the design in `architecture.md` (Agent harness), the reasons in E-88 to E-90. The tables are in dependency order. Each feature counts as running only with its check: the scripted-model tests (a fake of the model API) for everything around the model, `make e2e` for the flow through the API, Playwright for the console.

#### Harness and conversation

| Feature | Status | Depends on |
|---|---|---|
| Agent tasks with all steps | running | |
| Free-form tasks for the ops agent from the console (ask box on Home and per app, E-85), acting through the API, with approval | running (asks about the cell verified on the test cell); cell settings with credentials built (E-202), not yet on a cell | |
| Neutral model API: the agent's own lean loop and a thin client for one open, stateless model API through the model gateway; no provider SDK in agent code (anthropic-sdk-go goes). Same behaviour as today: scenarios A and B and the agent tests pass against a scripted fake of the new API. Wire API Chat Completions (E-94). First check on the test cell: the gateway's Chat Completions route with tool calls and reasoning against an Anthropic and an OpenAI-compatible provider | built, fake-tested; check on the test cell open | Model gateway |
| Task thread in the console: reply box, *Waiting for you* with the agent's question, stop | built: reply box on every task an agent finished, *Waiting for your reply* with the question on Home and in Agents, replies in the conversation (E-99); *Stop* on a task that runs or waits (E-101); the task page reads as a conversation, with the agent's work folded per turn and its questions answered with one click (E-217) | Conversations, live progress |
| Memory across tasks: what agents learned per app and about the cell, shown to admins, who can correct or delete it | built: notes per app and for the cell in the platform database, read at the claim, kept, corrected and forgotten by agents through three tools, admins add, correct, forget, restore and delete them under Agents (E-105) | Conversations |

#### Answers

| Feature | Status | Depends on |
|---|---|---|
| Task page with stages (Understood, Causes, Options, Approval, Apply, Verify, Watch, Done) and depth (Summary, Reasoning, Evidence, Raw) | built (E-107): stages of an answered task from its answer and the change it recommends, depth Summary to Raw kept per browser; Verify and Watch from the checks of its change (E-108) | Structured answers |
| The agent follows its change: a verify or watch result wakes the task; the agent writes the receipt or proposes the next step | built (E-109): the change's end, a failed or inconclusive check and the watch's end wake the task that proposed it, once each; its answer carries a receipt (worked, didNotWork, unclear) the API checks against the change; three failed changes end proposals in a task; IT warned per failure; a task that cannot take it hands on to diagnose tasks | Structured answers, checks on a change |

#### Tools and agents

| Feature | Status | Depends on |
|---|---|---|
| Tool gateway for all apps | API running | O-18, O-19, O-20 |
| Tools from the API contract: every operation in `api/openapi.yaml` marked for agents is a tool with its description and schema; one catalog for the loop and for MCP; replaces the 12 hand-written tools | running for the loop (E-96); MCP with Interop | Neutral model API |
| Agents as accounts with permissions per app: an `Agent` resource with its own account, instructions, tools, apps, model and budget; Ops and Packer become two of them; an agent can hand part of a task to another (a child task, with at most the rights and the remaining budget of its parent, nested to a fixed depth); every call in a task has only the rights that both the agent and the requester have | API running for accounts, kinds, apps, tools and instructions (E-97); console lists, pauses and edits them, a model of the cell's provider per agent (E-160, E-201); child tasks with the rights of every agent above, three deep (E-165); money budget per agent, a child's calls count against its own agent (E-169); a parent stops its children and answers one that asks back (E-170); admins take kinds and tools from any agent, also the built-in ones, and it outlasts each release (E-224); every call in a task has only the rights of both the agent and the requester (E-234) | Tools from the API contract |
| Context index, the rest: agents read what people other than admins and the requester wrote, once an agent calls with only its requester's rights (E-227 reads the requester's view, written by admins or the requester) | open | Context index (E-147) |
| Linked knowledge: what belongs together in the context index points at each other, across apps, and stays current. Use cases: a person asks their assistant "what do we know about this customer?" and gets the contract, the open ticket and the last meeting's notes together, though the question names none of them; on an entry they see what it belongs to and go on from there; an agent that diagnoses an app finds the policy that explains a setting. Today the index is Postgres with full text search (E-147): an app's entries can name other entries of the same app (`refs`, E-239), the API returns them, but no search and no screen follows them, and words that mean the same do not find each other. Proposal, on the platform database and without a new service: links as rows of their own (from, to, kind, who says so: the app, a person, or a rule that found the same person, address or id), followed by recursive queries; search by meaning with vectors beside the full text (pgvector, which the pinned Postgres image carries), computed through the model gateway. A link never shows an entry its reader may not read. Links and vectors follow a changed or deleted entry by themselves. Look at ready solutions (a graph extension such as Apache AGE, open-source knowledge graphs for agents) before building | open | Context index (E-147) |
| Agents act on every finding: work starts without anyone asking. Use cases: the admin reads on Home in the morning what was found and fixed overnight, instead of a list of warnings; a certificate that will not renew or a disk that fills in two weeks is already handled, or is a to-do with the next step. Today an unhealthy app, the memory and restart warnings of its containers, a backup that failed twice and findings about the cell open a task; other warnings are only mailed, and a full cell (E-357) is only shown. Each finding a rule cannot solve opens a task, once per cause. In the same piece of work, go through what agents' changes still wait for (E-205, E-237) and let apply itself what the platform can undo: an agent that may do something and can undo it never asks whether to | open | |
| An agent asks for a right it lacks instead of giving up. Use case: the agent finds the cause in an app it may not change, and the admin sees on Home "Ops wants to change the wiki's memory limit and may not: allow it for this task, always, or no", with the reason and what it would do; one click, and the task goes on by itself, also after a no. An agent can ask only for what it was just refused, never for more than the person who gave the task may do (E-97), and a right never replaces the decisions that stay a person's (E-95). Every grant is in the action record, ends with the task unless it was given for good, and can be taken back. Learned from: Teleport (access requests, E-392) | open | |
| Open to-dos: what an agent cannot finish stays visible until it is done. Use case: the agent needs something only a person can do (renew the domain at the registrar, open a port on the office router, a key from another service); instead of a sentence at the end of an answer there is a to-do on Home with what, why, who can do it and the way there; the person does it, the agent checks by itself whether it worked, closes it and goes on with the task. Approvals and questions keep their own places (*Waiting for you*); to-dos are for the rest. Over the API too, so the office UI and a person's own assistant show them | open | |
| Reference connector for a third-party app in the context index: one catalog app whose manifest ships a connector container that reads the app's API, writes through E-239 and answers `contextCheck` (E-241), proven end to end on a cell | E-239 and E-241 built; no app yet (Memos ignores the proxy header, O-18; Forgejo needs an admin token) | Context index, data access per app |
| Evals with real models: scenarios with a score per model and prompt; when reopened, fixed broken-app scenarios scored per model. Learned from: HolmesGPT | deliberately not now (E-89) | |

#### Other assistants and agents

| Feature | Status | Depends on |
|---|---|---|

### Models

A core part of the platform, not an add-on (E-78): agents and apps reach models only through the cell's gateway, in one open API, so a provider can be swapped without changing an agent or an app.

| Feature | Status | Depends on |
|---|---|---|
| Model gateway: one open model API in the cell, any provider or own model behind it; no agent code bound to one provider's SDK | built (E-80); the agent speaks Chat Completions to it (E-94) | |
| Providers and keys in the console and the API (the customer's own keys), not only at install (`CELL_LLM_API_KEY`) | built (E-80) | Model gateway |
| Model per task: several providers in the gateway at once, which model an agent uses, fallback to another provider: an ordered list, a pause for a provider after repeated failures, another model when the context is too long. Learned from: LiteLLM (router) | built (E-201, E-280); open: failover inside one call for apps and keys from outside (they see the failing calls before the pause), weights between providers | Neutral model API, providers and keys |
| Soft budget, the line in the task: a task says in its answer that its budget is nearly used (the mail to the admins is built, E-176). Learned from: LiteLLM | open | Usage and costs |
| System 1 decision models: a small, fast model answers a typed question (pick 1 of K, yes or no, a score) with probabilities in one pass and hands over to the full agent below a calibrated threshold. Only where fuzzy input must become a typed answer; a decision a rule can make stays a rule (guardrail 1). First candidate: a gate before the operator's diagnose task (transient, known cause, or needs the full agent); then sorting asks to agent, kind and app; screening logs and manifests for prompt injection only as an extra layer. Why not now: no volume, so nothing to save, and measured savings are small (arXiv 2610.02267: a claimed 23.9 % saving was 4.3 % once the gate's own tokens counted, a strict threshold cost 4.7 % more); confidence needs calibration per decision from real runs (26 % of an open model's answers at 0.9 or more were wrong, a 5 % miss target became up to 17 % on new data, about 50 runs per workflow, arXiv 2611.23751); not a safety gate (the open model missed about half of the injections hidden in documents); the wire API is unknown, an endpoint of its own would be a second adapter (guardrail 9, E-88, E-94); the strongest model is hosted only, against own models and EU hosting (E-48); its confidence is never a platform number (`agents.md`) and never decides an irreversible step (E-95). Meanwhile Model per task gives a simple task a smaller chat model through the same API, and the transcripts (E-98) already keep the typed steps a calibration needs. Revisit when paying cells make model cost or latency measurable: an open model behind the gateway as one more provider, judged by its miss rate on held-out runs and its full cost | deliberately not now | Model per task, Evals with real models |
| Live voice: speech to speech on its own realtime connection; the transcript lands in the task | open | |
| The cell's own model as a Model: the provider `cell` (E-211) becomes a `Model` like any other, so its copies, memory and file follow the same contract and `cell-llm` goes | open: later, once a test machine has room for it | |
| GPU machines: driver and container runtime set up by install and join, GPUs visible to the cluster, the operator places GPU apps and models on those machines, the console shows the GPUs per machine | open: no GPU to test on yet | |

### Cell

| Feature | Status | Depends on |
|---|---|---|
| Cell and domain | open | |
| DNS records written through the customer's DNS provider (an API token), so the cell sets its own records instead of showing them. Learned from: Cloudron | open | Cell and domain |
| System mail of the cell (send only: invitations, password links, warnings) | built (invitations, warnings), through a mail server of the admin's or the cell's own (E-84) | |
| Mailboxes for people on the cell domain: `<username>@<domain>` on the cell's own mail server, app passwords for mail clients, revoked when a person is locked or removed (E-120) | running (test cell, 2026-12-01: mail from outside, IMAP and SMTP over the internet) | System mail |
| Check from outside whether 25, 465 and 993 reach the cell, so the console can say which port the customer's firewall still blocks | open | Mailboxes |
| Close the risk of a device's name (E-424): whoever controls the name's zone can later point it at another office device on the approved port, a public name included. Tie the approval to the device, not to what the name says today, without losing the device whose address changes (a NAS after a power cut, laptops and phones on every network). A device's MAC address would be ideal, but the cell does not see it behind the office router; pinning the approved address breaks the use case. To weigh: only names from the office's own DNS server, an admin asked when a name moves outside the range it was approved in, the device's own key (TLS, SSH) as its identity where it has one, DHCP reservations in the guide | open | |
| Inside the cell every name under the cell domain except the apex, `www` and `mail` resolves to the ingress (CoreDNS view, E-151), also names the cell does not serve, such as `get.` (GitHub Pages). Harmless today; limit the rewrite to the hosts the cell serves once a pod needs such a name | open | |

### Distributed cell

One cluster across all machines, WireGuard in between (E-42); network for people through a mesh of its own (E-43); machines are added through the console (E-44). Running (`status.md`): machines with state, join command from the console, hardware load per machine with its apps, WireGuard between the machines. The rest is open.

- Add a machine: join command from the console (E-44)
- Add a machine over SSH from the console, building on the join command
- Hardware load per machine and app
- Failure of a machine or site: what keeps running, what moves
- Latency per site
- Connection between the machines (WireGuard, E-42)
- Access for people through the mesh (running, E-56); console shows how a device joins; apps reachable only in the mesh; connection to the company network

### Seam to the office UI

| Feature | Status | Depends on |
|---|---|---|
| Requests API: new app, feature request, personal trial version, with group of people and data access; status for the requesters | open | O-27 |
| Events for apps, the office UI one of them (request approved, app ready) | open | O-27 |
| Shared login (own client per UI) | open | E-52 |
| Office UI as a catalog app of the cell, on its own domain; no special path in the platform (E-78) | open | shared login |

### Self-hosting

| Feature | Status | Depends on |
|---|---|---|
| Cell across two servers without a private network (node traffic over public addresses, firewall per server) | running, not yet verified (E-61) | Add machine |
| Update of the platform to a release tag | running (E-59) | |
| Short install address `get.eigen-platform.com` | running (E-59) | |
| Order a machine at the company's own provider from the console (Hetzner, IONOS, the large clouds), for a company that runs its own cell: the Machines page offers the size the cell needs (E-357), the company's own account at the provider pays, the machine joins by itself. No standard exists for ordering machines, so it is an adapter per provider (guardrail 9); to weigh: OpenTofu's providers or Kubernetes' Cluster API underneath. Not decided whether we want it: look again once our own hosting provides machines by itself | open: undecided | A hosted cell comes up without a person |

### The platform's own development on a cell

The platform's own development and releases run on a cell, as the first real user of it.

| Feature | Status | Depends on |
|---|---|---|
| Docker-based CI jobs (`container:`, `services:`) and a sandbox for critical jobs, in the catalog's Forgejo (E-306) | open | Sandbox runtime (A-23) |
| Image registry in the cell (Forgejo's container registry; Zot or Harbor if it falls short) | open | |
| Releases, install address and platform images served from the cell | open | Git hosting, image registry |
| Test runs keep their caches bounded on the cell's disk: the end-to-end runs on the test cell leave npm, Playwright and Go build caches under `/root` (3.5 GB on 2026-11-29, 2 GB of it from recent runs) | open | |

### Native clients (E-172)

Not needed yet. Each row is large product work of its own, measured in weeks to months, not a slice of a day; none starts before it is asked for. Stacks, scope and the reasons are in E-172. Until then the console in the browser is the only client.

| Feature | Status | Depends on |
|---|---|---|
| API groundwork: a login client per native app (public, PKCE, app redirect), refresh tokens in Keychain or Keystore, pairing a device with a cell by a QR code from the console, several cells per app, a version handshake between app and cell | not needed yet; large | |
| Devices per person: list them in the console, remove one, cut all off when the person is locked or removed | not needed yet; medium | API groundwork |
| Approvals from an app client with a biometric check per decision (assistant tokens stay refused) | not needed yet; medium | API groundwork |
| Push relay in our own cell: stateless, passes payloads encrypted for the device to APNs and FCM; our Apple and Google keys never go into a cell | not needed yet; large | Apple and Google developer accounts |
| Console as an installable PWA with Web Push (a key per cell, no relay) | not needed yet; medium | |
| Generated API clients (Swift, Kotlin) from `api/openapi.yaml` and design tokens for Swift and Kotlin from `console/tokens/` | not needed yet; medium | |
| Apple app in SwiftUI for iPhone, iPad and Apple Watch: an agent companion (approvals, state at a glance, ask, follow a task live), the six answer blocks drawn natively, widgets, notifications with actions, watch complications; store release | not needed yet; very large | API groundwork, devices, approvals from an app, push relay, generated clients, Apple developer account, demo cell for the app review |
| Android and Wear OS app in Kotlin with Compose, the same scope as the Apple app; store release | not needed yet; very large | API groundwork, devices, approvals from an app, push relay, generated clients, Google Play developer account |
| Desktop shell in Electron for macOS, Windows and Linux: loads the cell's own console, tray, notifications, signed builds and auto-update | not needed yet; large | PWA |
| Later surfaces: CarPlay, Android Auto, visionOS, Apple TV, a Mac menu bar app; Garmin, Huawei and other watches only through the phone's mirrored notifications | not needed yet | Apple app, Android app |

## Belongs to the office UI

Only what the platform provides for it is listed here.

| Feature | What the platform provides |
|---|---|
| Launch the apps one may use | List of apps per person (API running) |
| Request a new app, for certain people, with certain data access | Requests API, approval in the console |
| Ask for a feature for an app | Requests API, build pipeline |
| Try out a requested feature for yourself first | Personal trial version |
| Give agents jobs in your own words | Tasks through the API |
| Guided flows: someone joins, someone leaves, a team needs a tool, create a team, give a department an app, something is broken, get something back | Requests API; execution and approval in the platform |
| Connect your own assistant | Tool gateway, tokens, your own assistant over MCP (E-140) |
| Appearance per customer | - |
| Mail, mailboxes, central launcher for all tools | - |

## Deliberately out

- Migration of existing IT landscapes
- Billing, central service across several cells. Accounts, plans and payment for hosted cells are on our website, outside the platform (E-450)
- Device management
