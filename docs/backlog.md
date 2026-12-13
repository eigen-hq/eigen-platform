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
| First setup of a new cell | open | |
| Several API pods: the locks for departments, teams and the login policy move into the platform database; today each holds for one process, which is why the API updates with Recreate | open | |
| Platform database backed up and restored, so a lost first machine costs no agent conversation, note, audit entry or knowledge: `cell-db` (E-98; notes E-105, the action record E-118, the knowledge E-147, model usage E-169) backed up like an app's database and restored by `make dr-test`; after a restore, conversations whose header is gone come back read-only and no run resumes, and the test proves that no finished change runs again; the tasks themselves (today resources) move in once | open | |
| Platform database survives an outage: on a cell with two or more machines, `cell-db` runs a standby on another machine with automatic failover, so a lost Postgres pod or machine does not stop changes through the API (each change writes its audit row first); one machine keeps one instance; the API reconnects without a restart; a test kills the primary and a change succeeds afterwards; later, only if outages show up: audit rows held in Kubernetes while the database is down | open | |

### Approvals

| Feature | Status | Depends on |
|---|---|---|
| Four-eyes principle | deliberately not now (E-49): an admin may approve their own change, the change log shows who approved | |

### Apps in operation

| Feature | Status | Depends on |
|---|---|---|
| Default set: apps a new cell starts with (among them parts of the office UI), installed and updated like any catalog app | deliberately not now (2026-12-13) | First setup |
| Data access per app, the rest: an agent working for someone acts inside an app with that person's rights. Apps behind the cell's sign-in that take its username header do so today (E-143); apps with their own sign-in refuse agents, as agents hold no token of the person (E-445), so there an agent reaches nothing. Also open: the used app's own API besides its tools, and work an app does for another while nobody is signed in. Built: one app uses another app's tools as the person signed in, for the groups an admin names, enforced by the MCP gateway and shown on the slip, the app's page and In and out (E-529) | open | |
| Support tiers (built-in, integrated, generic, custom-built, adapted) | deliberately not now (2026-12-13) | |
| The packer reads Helm charts too, not only Compose files: for an app that exists only as a chart, an agent reads its values and README (E-52) | deliberately not now (2026-12-13) | |
| Technical actions in an app by an agent, the rest of E-531: an app's MCP tools that change or delete, and its own API (OpenAPI) called as the person with its own login, as plan steps a person approves (needs E-529's grant check before the call). Runs: plans, commands found out from docs and CLI help, the help read, commands like an approved one applying themselves by an admin's rule; plans that only narrow keep waiting (E-531 says why) | open | |
| Agents reach an app's files and database directly, as the last resort: for a recovery or an emergency, when the app's API, CLI or tools cannot do it (the app does not start, its data is broken). The agent says why the usual way does not work; an admin approves every such step; the platform backs up first and restores when the app ends unhealthy; the step is logged as direct access. Not for normal work: deleting a ticket in the database skips what the app's API does with it (side effects, its own checks, its sign-in) | open | |

### The new console

The user designed the console anew (2026-12-13, the artifact "Eigen Console: Design-Tokens"); the current console's look is replaced completely, nothing of it is kept. A comparison of that design with the API found these gaps; the rows built since are E-532 (one inbox), E-533 (daily figures) and E-534 (databases).

| Feature | Status | Depends on |
|---|---|---|
| The console built anew from the design: overview with one answer and the inbox (E-532), the tiles and their sheets, the map (E-530), the knowledge graph, the conversation; every figure from the API | open: waits for the design | |
| Answer blocks with actions: the design draws about 18 blocks (person, access, option, restore, budget, address, database and more) with buttons that answer in place; the API has 8 evidence components without actions (`TaskAnswer.blocks`, E-126). Numbers in them come from the platform, never from the model's text | open | The console built anew |
| Security facts: per app which update waits and when it runs, sign-ins refused and failed tries per day; later a scan of the apps' images for known vulnerabilities (a new building block) | open | |
| Storage by kind: how much of the cells' disks files, backups, databases and the system take | open | |
| Pause and start an app: an app nobody needs for a while gives its memory back and keeps its data | open | |
| Search over apps, people and changes, not only knowledge (`searchContext`) | open | |
| Small fields the design shows: when an address's certificate ends, the size of a backup, an invited person who has not signed in yet, a reminder to set up a second factor, a task asked about one area or item instead of an app or the whole cell, who wrote an entry of the context graph, an app's own database in `getWiring`, the memory of all apps in one call | open | |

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
| Own apps for everyone, in a sandbox (gate 2 of E-191). Use case: someone in marketing has built a small tool with an AI assistant and says "put it on our cell"; minutes later it runs at an address only they can open, without an admin, and whatever is wrong with it harms nobody else. It is the personal app that exists (E-189, E-362) inside a boundary; built: E-488, E-490 to E-494, E-500. Left before an admin switches own apps to `everyone`: run `TestOwnAppAttack` on the test cell with a second domain set. Learned from: Sandstorm (each app reaches only what it was granted), and tools that put the review where an app is shared, not where it is built | open | |
| User namespaces (`hostUsers: false`) for every app: root in a container is nobody on the machine. Works on our machines with volumes of one machine, fails on volumes several machines share (NFS cannot map ids, checked 2026-12-11), so a rule has to know which apps have one; no boundary for strangers' code, that is the sandbox (E-490) | open | NFS with idmapped mounts |

### Monitoring and observability

| Feature | Status | Depends on |
|---|---|---|
| Disk per app: how much space each app's data takes, with a history like its CPU and memory (CPU and memory per app and machine, E-87, and disk per machine, E-266, run) | deliberately not now (2026-12-13) | |
| Map of the cell in the console: the picture of who uses which app, with the numbers of `getWiring` (E-530), drawn in the console's new design | open | |
| Mail per day on the cell's own mail server: in, out, bounced and spam, as the console's new design draws them (E-533 left it open). Switch on Stalwart's Prometheus endpoint through its settings (one ensure rule in `internal/stalwart`), add the mail server as a target of the `cell` scrape job with a keep-regex for its delivery and spam counters, and read the increase per UTC day from VictoriaMetrics. First check at `STALWART_COMMIT` which counters the build without the enterprise code has and what they are called; the oldest day sits at the 30-day retention edge | deliberately not now (2026-12-13) | |
| Findings with an agent action beyond duplicate apps (those are on What they do, E-464): for example an app nobody signed in to for 30 days, with Ops proposing what to do about it | deliberately not now (2026-12-13) | |

### Backups and data

| Feature | Status | Depends on |
|---|---|---|
| Sign-in to a copy of an app that signs in by OIDC: the copy reaches the identity alone (E-318), but a sign-in on it is not proven | open | |
| Restore to a minute after which the database wrote nothing: PostgreSQL's recovery then fails, and the restore notices it only when the database operator gives up or after 6 hours, so the app can stay stopped that long (E-534) | open | |

### Audit and security

| Feature | Status | Depends on |
|---|---|---|
| Post-quantum tunnels between machines: flannel `wireguard-native` is classical WireGuard (Curve25519), open to traffic recorded now and decrypted later where it crosses the internet. Switch once WireGuard or flannel offers a post-quantum handshake or a rotating pre-shared key in the style of Rosenpass (E-249) | open, waits on upstream | WireGuard, flannel |
| Post-quantum mesh for people: Headscale and the Tailscale clients use classical WireGuard and Noise. Update once Tailscale ships a post-quantum handshake (E-249) | open, waits on upstream | Tailscale, Headscale |
| Post-quantum signatures: ML-DSA for the cell's certificates (cert-manager, Let's Encrypt), the cell CA, Keycloak's token signatures and the release signature (`ssh-ed25519` in `get.sh`) once the Web PKI, OpenSSH and the libraries offer it (E-249) | open, waits on upstream | Web PKI, cert-manager, Keycloak, OpenSSH |
| A sensor alert keeps the verdict "harmless" after an admin allows the capability for good, where "allowed" is expected (`test/e2e/sensor_test.go`, live test 2026-12-13); whether the product or the test is wrong is not known yet | open | |

### Before the first customer cell (E-52)

| Feature | Status | Depends on |
|---|---|---|
| A domain for the addresses of the cells we host (`<company>.<domain>`), so the naming service can start (E-55, E-443). Use case: a company without a domain, or one that only wants to try us, has a working address with certificates minutes after ordering. Rules: "eigen" in the name, cheap, apart from the brand domains, at a registrar that takes own nameservers with glue records. Free on 2026-12-11: eigenhome.com, eigencell.net, eigenapps.net, eigencell.de. With it: the delegation, an outside provider that holds a copy of the zone as the fallback (E-452), the higher limit at Let's Encrypt for it (E-475, some weeks ahead), and a first cell that gets its address and certificate this way | open: the name and the purchase are a person's decision | |
| One certificate for a cell with a name from the naming service (E-475). Use case: we take in twenty companies in a week, and none waits because the certificates for our domain ran out. Today such a cell asks for 8 or 9 at its installation, one for each of the platform's services and the wildcard for the apps (E-422), and all cells of the zone share 50 a week. The platform's services take the wildcard as well: their Ingresses, the copy Keycloak serves (E-318), the mail server and the calls' relay use the Secret `cell-wildcard`, the installation waits for that one, and the health checks (`login-cert`, the mail server's certificate) look at it. It also saves the time of eight DNS checks | open, before more than five hosted cells a week | |
| Book more capacity in a hosted cell (E-450). Use case: the cell is getting full, the Machines page says so and by how much (E-357), and the admin presses *Book more capacity*. The button says that it leaves the console for our website; there they sign in if they are not, and book. The machine is then provided and joins by itself, the console shows it arriving and the Room bars drop; nobody of ours does a step. The ops agent gives the same link when it finds the cell too small. Plans and payment stay on the website; whether the console shows a price is open (O-93). In a cell without a profile the button stays *Add a machine* | open, the profile and the address of the website are there (E-473) | O-92, O-93 |
| Backward compatible formats: the manifest, the API, settings and data formats carry a version; a new field has a default or a conversion, so apps and cells made by an earlier release keep working after an update and move themselves (the end of E-226). Required from a beta release or the first user on, whichever comes first; until then nothing is built for it | open | |

### Identity

| Feature | Status | Depends on |
|---|---|---|
| Person changes with approval | open | |
| Delete a department or team: groups can be made through the API but not removed (the live test of 2026-12-13 left Sales and Finance on the test cell) | open | |

### Agents

How people work with agents is in `agents.md`, the design in `architecture.md` (Agent harness), the reasons in E-88 to E-90. Each feature counts as running only with its check: the scripted-model tests (a fake of the model API) for everything around the model, `make e2e` for the flow through the API, Playwright for the console.

| Feature | Status | Depends on |
|---|---|---|
| Tool gateway for all apps: the console lists an app's tools (the API has them, `listAppTools`), and apps without an MCP endpoint of their own get tools from their OpenAPI description, an MCP container only for an app without one (E-52); apps with an MCP endpoint run (E-36, E-143, E-445) | API running for apps with an MCP endpoint | |
| Evals with real models: scenarios with a score per model and prompt; when reopened, fixed broken-app scenarios scored per model. Learned from: HolmesGPT | deliberately not now (E-89) | |
| Ops writes down what it learned in an app as a note of that app, also when it was asked about the whole cell: after eight command tasks in Nextcloud it wrote none (live test 2026-12-13), and `createNote` refuses an app note from a task about the cell (`internal/api/notes.go`) | open | |

### Models

A core part of the platform, not an add-on (E-78): agents and apps reach models only through the cell's gateway, in one open API, so a provider can be swapped without changing an agent or an app.

| Feature | Status | Depends on |
|---|---|---|
| Model failover inside one call for apps and keys from outside, which today see the failing calls before a provider pauses; weights between providers. The ordered list, the pause and a model for long conversations run (E-201, E-280). Learned from: LiteLLM (router) | deliberately not now (2026-12-13) | |
| Soft budget, the line in the task: a task says in its answer that its budget is nearly used (the mail to the admins is built, E-176). Learned from: LiteLLM | deliberately not now (2026-12-13) | |
| System 1 decision models: a small, fast model answers a typed question (pick 1 of K, yes or no, a score) with probabilities in one pass and hands over to the full agent below a calibrated threshold. Only where fuzzy input must become a typed answer; a decision a rule can make stays a rule (guardrail 1). First candidate: a gate before the operator's diagnose task (transient, known cause, or needs the full agent); then sorting asks to agent, kind and app; screening logs and manifests for prompt injection only as an extra layer. Why not now: no volume, so nothing to save, and measured savings are small (arXiv 2610.02267: a claimed 23.9 % saving was 4.3 % once the gate's own tokens counted, a strict threshold cost 4.7 % more); confidence needs calibration per decision from real runs (26 % of an open model's answers at 0.9 or more were wrong, a 5 % miss target became up to 17 % on new data, about 50 runs per workflow, arXiv 2611.23751); not a safety gate (the open model missed about half of the injections hidden in documents); the wire API is unknown, an endpoint of its own would be a second adapter (guardrail 9, E-88, E-94); the strongest model is hosted only, against own models and EU hosting (E-48); its confidence is never a platform number (`agents.md`) and never decides an irreversible step (E-95). Meanwhile Model per task gives a simple task a smaller chat model through the same API, and the transcripts (E-98) already keep the typed steps a calibration needs. Revisit when paying cells make model cost or latency measurable: an open model behind the gateway as one more provider, judged by its miss rate on held-out runs and its full cost | deliberately not now | Evals with real models |
| Live voice: speech to speech on its own realtime connection; the transcript lands in the task | deliberately not now (2026-12-13) | |
| The cell's own model as a Model: the provider `cell` (E-211) becomes a `Model` like any other, so its copies, memory and file follow the same contract and `cell-llm` goes | deliberately not now (2026-12-13); open: later, once a test machine has room for it | |
| GPU machines: driver and container runtime set up by install and join, GPUs visible to the cluster, the operator places GPU apps and models on those machines, the console shows the GPUs per machine | deliberately not now (2026-12-13); open: no GPU to test on yet | |
| A model call sent while the gateway rolls out after a change of the model settings hangs until the client gives up; rare, agents retry (live test 2026-12-13) | deliberately not now (2026-12-13) | |

### Cell

| Feature | Status | Depends on |
|---|---|---|
| DNS records the cell sets itself at the company's DNS instead of showing them, through an open standard, never a DNS provider's own API token (E-434). Learned from: Cloudron | open | |
| Check from outside whether 25, 465 and 993 reach the cell, so the console can say which port the customer's firewall still blocks | open | |
| Close the risk of a device's name (E-424): whoever controls the name's zone can later point it at another office device on the approved port, a public name included. Tie the approval to the device, not to what the name says today, without losing the device whose address changes (a NAS after a power cut, laptops and phones on every network). A device's MAC address would be ideal, but the cell does not see it behind the office router; pinning the approved address breaks the use case. To weigh: only names from the office's own DNS server, an admin asked when a name moves outside the range it was approved in, the device's own key (TLS, SSH) as its identity where it has one, DHCP reservations in the guide | open | |
| Inside the cell every name under the cell domain except the apex, `www` and `mail` resolves to the ingress (CoreDNS view, E-151), also names the cell does not serve, such as `get.` (GitHub Pages). Harmless today; limit the rewrite to the hosts the cell serves once a pod needs such a name | open | |

### Distributed cell

One cluster across all machines, WireGuard in between (E-42); network for people through a mesh of its own (E-43); machines are added through the console (E-44). Running (`status.md`): machines with state, join command from the console, hardware load per machine with its apps, WireGuard between the machines, the mesh for people (E-56), apps moved off a lost machine (E-229) and a second copy of an app's data in another site (E-244, E-350). The rest is open.

- Add a machine over SSH from the console, building on the join command
- Latency per site
- Access for people through the mesh: the console shows how a device joins; the mesh joined to the company network (apps already reach office devices, E-419)

### Self-hosting

| Feature | Status | Depends on |
|---|---|---|
| Cell across two servers without a private network (node traffic over public addresses, firewall per server) | running, not yet verified (E-61) | |
| Order a machine at the company's own provider from the console (Hetzner, IONOS, the large clouds), for a company that runs its own cell: the Machines page offers the size the cell needs (E-357), the company's own account at the provider pays, the machine joins by itself. No standard exists for ordering machines, so it is an adapter per provider (guardrail 9); to weigh: OpenTofu's providers or Kubernetes' Cluster API underneath. Not decided whether we want it: look again once our own hosting provides machines by itself | open: undecided | |

### The platform's own development on a cell

The platform's own development and releases run on a cell, as the first real user of it.

| Feature | Status | Depends on |
|---|---|---|
| Docker-based CI jobs (`container:`, `services:`) and a sandbox for critical jobs, in the catalog's Forgejo (E-306) | open; the sandbox runtime runs (E-490) | |
| Image registry in the cell (Forgejo's container registry; Zot or Harbor if it falls short) | open | |
| Releases, install address and platform images served from the cell | open | Image registry in the cell |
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
| Request a new app, for certain people | Requests (E-494 to E-496, running): `docs/requests.md` is the interface |
| Give agents jobs in your own words | Tasks through the API |
| Guided flows: someone joins, someone leaves, a team needs a tool, create a team, give a department an app, something is broken, get something back | Requests (`docs/requests.md`) for an app or access to one; execution and approval in the platform |
| Connect your own assistant | Tool gateway, tokens, your own assistant over MCP (E-140) |
| Appearance per customer | - |
| Mail, mailboxes, central launcher for all tools | Mailboxes on the cell's own mail server (E-120); apps open a person's mailbox with that person's token (E-446); list of apps per person |

## Deliberately out

- Migration of existing IT landscapes
- Billing, central service across several cells. Accounts, plans and payment for hosted cells are on our website, outside the platform (E-450)
- Device management
- Making software: an editor, a coding agent, project or repository management, pipelines for developers (E-486). The catalog's Forgejo is an app like any other
