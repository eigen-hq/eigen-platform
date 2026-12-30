# Building blocks: licenses, duties, calls out

Every building block a cell installs or pulls, checked against guardrail 12 in [guardrails.md](guardrails.md): free and open source, safe to run for paying customers inside an AGPL platform, and nothing sent outside the cell that its admin did not switch on. First audit 2026-12-14 (E-548 to E-551).

**Adding or bumping a block:** add or update its row in the same commit. Read the license at the exact version you pin, from the project's own LICENSE file (`gh api 'repos/<owner>/<repo>/license?ref=<tag>'`, then the file itself when GitHub says NOASSERTION), never from memory. Check its defaults for update checks, usage data, central registration, feeds, blocklists and downloads at start, and switch off what the admin did not ask for. Write down the duties and meet them.

How to read the columns:
- **License**: the file it comes from; "not read" means it is taken from the project's description, not its license file.
- **Calls out by default**: what the block sends or fetches outside the cell by itself. "Function" means the call is what the admin uses the block for (ACME, an app's build, a search). "None" with a source in brackets was read in config or code; "none known" means nothing was found or nothing was checked, which proves nothing; "search" means a code search only.

## The cell

| Block | Pinned | License (source) | For customers | Duties | Calls out by default |
|---|---|---|---|---|---|
| k3s | v1.37.2+k3s1 | Apache-2.0 (LICENSE) | yes | notices on redistribution; we download, not redistribute | none known; pulls its bundled images |
| k3s's bundled CoreDNS, local-path, metrics-server, klipper | with k3s | Apache-2.0 (not read) | yes | as k3s | none known |
| Traefik (k3s chart 41.6.1) | 3.7.23 (its own image, not k3s's 3.7.15) | MIT (LICENSE.md) | yes | none | version check was on: **off** (E-548); usage stats off (set explicitly) |
| CrowdSec bouncer plugin for Traefik | v1.8.4 | Apache-2.0 (LICENSE) | yes | none | only the cell's CrowdSec (config) |
| gVisor | 20261207.3 | Apache-2.0 (LICENSE) | yes | none | none known |
| smartmontools (E-1066) | Ubuntu's own package, 7.4 in 24.04 | GPL-2.0-or-later (debian/copyright) | yes | none: a program of its own, installed from Ubuntu, only on machines with disks of their own | none: its service is off, and only `update-smart-drivedb`, which the cell never runs, fetches anything (read) |
| cert-manager | v1.21.3 | Apache-2.0 (LICENSE) | yes | none | function: ACME at the chosen CA |
| CloudNativePG, barman-cloud plugin | 1.30.2, v0.16.0 | Apache-2.0 (LICENSE) | yes | none | function: backups to the admin's target |
| PostgreSQL operand image | 18.7-minimal-trixie, for apps' databases 18.7-standard-trixie | PostgreSQL License (COPYRIGHT) | yes | none | none known |
| pgvector, as CloudNativePG's extension image | 1.0.0-18-trixie | PostgreSQL License (LICENSE); the image's build files Apache-2.0 (LICENSE) | yes | none | none: a library PostgreSQL loads |
| PgBouncer | 1.26.1 | ISC (COPYRIGHT) | yes | keep notice | none known |
| Keycloak | 26.8.3 | Apache-2.0 (LICENSE.txt) | yes | none | none known |
| oauth2-proxy | v7.15.6 | MIT (LICENSE) | yes | none | none known |
| Longhorn | 1.13.0 | Apache-2.0 (LICENSE) | yes | none | upgrade checker and usage data were on: **off** (E-548, chart values read) |
| external-snapshotter (snapshot-controller) | v8.7.0 manifests, v8.6.0 image | Apache-2.0 (LICENSE) | yes | none | none known |
| Flux source-controller, helm-controller | v1.10.1, v1.7.1 (flux 2.10.0) | Apache-2.0 (LICENSE) | yes | none | function: charts an app names |
| restic, rclone | 0.19.1, 1.76.0 | BSD-2-Clause, MIT (LICENSE, COPYING) | yes | none | function: the backup target; the files at Microsoft or Google during a move (E-960). The installer fetches rclone from its GitHub release, for the look into a storage it was given (E-1786), and deletes it |
| Valkey | 9.2.2-alpine | BSD-3-Clause (COPYING) | yes | none | none known |
| Knot DNS | v3.6.3 | GPL-2.0-or-later (COPYING) | yes | source offer only if we redistribute; we pull upstream's image | function: DNS answers |
| Garage | v2.6.0 | AGPL-3.0 (LICENSE) | yes | source offer if modified; we run it unmodified | none known |
| MariaDB, MySQL | 12.3.4, 9.7.4 | GPL-2.0 (COPYING); GPL-2.0 with the Universal FOSS Exception (LICENSE) | yes | as Knot | none known |
| agentgateway | v1.8.1 | Apache-2.0 (LICENSE) | yes | none | none configured (search) |
| opentelemetry-proto-go (`go.opentelemetry.io/proto/otlp`, in the API) | v1.12.0 | Apache-2.0 (LICENSE) | yes | none | none |
| Parakeet server (speech) | 0.12.0-int8 | Apache-2.0 (LICENSE; its README says MIT) | yes | none | none known |
| NVIDIA Parakeet TDT 0.6B v3 (in the speech image) | with the image | CC-BY-4.0 (model card) | yes | **attribution**, below | none |
| NVIDIA Nemotron-3-Diarization (in the speech image, unused: diarization off) | with the image | OpenMDW-1.1 (model card, license text read) | yes | keep license and notices if redistributed | none |
| Silero VAD (in the speech image) | v6.2.1 | MIT (per the image's README) | yes | none | none |
| wyoming-piper (voice) | 2.5.4 | MIT (LICENSE.md); its Piper engine is GPL-3.0 (piper1-gpl, version in the image not read) | yes | as Knot | function: fetches a voice from Hugging Face on first use, unpinned |
| Piper voices thorsten (de), ljspeech (en) | Hugging Face main | MIT repo; datasets CC0 and public domain (model cards) | yes | none | as above |
| llama.cpp server | b12921 | MIT (LICENSE) | yes | none | function: the model files below, pinned by commit |
| Gemma 4 26B A4B QAT GGUF (Google) | commit d1c082b | Apache-2.0 (model card) | yes | keep license if redistributed | the download from Hugging Face, once an admin picks it |
| Gemma 4 E4B QAT GGUF (Google) | commit 4b4a2c1 | Apache-2.0 (model card) | yes | keep license if redistributed | the download from Hugging Face, once an admin picks it |
| Gemma 4 E2B QAT GGUF (Google) | commit 675cff4 | Apache-2.0 (model card) | yes | keep license if redistributed | the download from Hugging Face, once an admin picks it |
| Qwen3.5-4B GGUF (unsloth) | commit e87f176 | Apache-2.0 (model card) | yes | keep license if redistributed | the download from Hugging Face, once an admin picks it |
| Qwen3.5-2B GGUF (unsloth) | commit f6d5376 | Apache-2.0 (model card) | yes | keep license if redistributed | the download from Hugging Face, once an admin picks it |
| bekko-embedding-v1-a25m GGUF | commit e66a79c | MIT (model card) | yes | none | none |
| Headscale | 0.29.7 | BSD-3-Clause (LICENSE) | yes | none | none: update check off, own relay only, client logs off (config) |
| Tailscale (the cell's mesh router) | v1.104.7 | BSD-3-Clause (LICENSE) | yes | none | log uploads to Tailscale were on until Headscale answers: **off** (E-548). People's own devices run Tailscale's apps, whose macOS, iOS and Windows apps are not open source: their choice, not the cell's |
| VictoriaMetrics, vmagent | v1.157.0 | Apache-2.0 (LICENSE); the open-source images, not `-enterprise` | yes | none | none found (search) |
| VictoriaLogs, vlagent | v1.55.0 | Apache-2.0 (LICENSE) | yes | none | none found (search) |
| blackbox-exporter | v0.29.1 | Apache-2.0 (LICENSE) | yes | none | function: probes of the cell's apps |
| zot (minimal build) | v2.1.23 | Apache-2.0 (LICENSE) | yes | none | none known; the minimal build has no CVE database download |
| BuildKit (rootless) | v0.35.1 | Apache-2.0 (LICENSE) | yes | none | function: an app's build |
| Railpack frontend | v0.44.0 | MIT (LICENSE) | yes | none | function: toolchains and packages an app's build needs |
| OSV-Scanner | v2.7.1 | Apache-2.0 (LICENSE) | yes | none | none: runs `--offline` (internal/malware/scan.go) |
| OSV data for the malware check: MAL- records, GHSA records | an index of them in the image (`internal/malware/index.gz`), what changed since downloaded nightly (E-1228) | Apache-2.0 (ossf/malicious-packages); CC-BY-4.0 (github/advisory-database) | yes | **attribution** for GHSA, below | function: the nightly download from OSV's bucket |
| Trivy | v0.77.0 | Apache-2.0 (LICENSE) | yes | none | none: telemetry and the version check are on by default and turned off by `--disable-telemetry --skip-version-check`; every run is `--offline-scan --skip-db-update` (internal/vulns/scan.go) |
| Trivy's vulnerability database (trivy-db) | `ghcr.io/aquasecurity/trivy-db:2`, copied nightly while an app runs (E-1229) | Apache-2.0 (its build code, aquasecurity/trivy-db); data from the distributions' security trackers, NVD (public domain), GitHub's advisories (CC-BY-4.0) and the language registries' advisories, each allowed for commercial use per Trivy's docs | yes | **attribution** for GHSA, below | function: the nightly copy from ghcr.io, no account or key |
| busybox | 1.38.0 | GPL-2.0 (not read) | yes | as Knot | none known |
| coturn | 4.19.2 | BSD-3-Clause (LICENSE) | yes | none | none known |
| LiveKit server | v1.14.0 | Apache-2.0 (LICENSE) | yes | none | none: external IP discovery off (internal/controller/sfu.go) |
| SearXNG | 2026.12.4-e734a72f5 | AGPL-3.0 (LICENSE, main branch) | yes | as Garage | function: the search engines it asks; which engines and their terms not checked |
| ClamAV | 1.5.5_base | GPL-2.0 (COPYING.txt) | yes | as Knot | function: signatures from Cisco's mirror; freshclam sends ClamAV's version, OS, CPU and a random install ID in its User-Agent (source read) |
| ClamAV signatures | daily | GPL-2.0 (COPYING inside the database) | yes | none for use | as above |
| Falco | 0.45.2 | Apache-2.0 (LICENSE) | yes | none | none: modern eBPF, our own rules, no rule downloads (config) |
| CrowdSec | v1.8.3-slim | MIT (LICENSE) | yes | none | central API, usage data and console off unless the admin takes the community blocklist (config, start script read); hub index and the collections the cell names from CrowdSec's CDN at start; no hub upgrade (E-548) |
| CrowdSec hub content (parsers, scenarios, AppSec rules) | CDN, unpinned | MIT (crowdsecurity/hub LICENSE) | yes | none | as above |
| MaxMind GeoLite2 (in the CrowdSec image, through its linux collection) | with the image | MaxMind's EULA: **fails** guardrail 12 | **no** | | its parser is **off** and the files stay out of the data folder, so nothing loads them (E-548, checked: CrowdSec warns that GeoIP is off and still bans); they remain inside upstream's image |
| Anubis | v1.29.0 | MIT (LICENSE) | yes | none | none known; Techaro's Thoth needs a key, none set (search) |
| Stalwart (our build `cell-mail`) | v1.2.2, commit 9944df8 | AGPL-3.0-only; the enterprise code (LicenseRef-SEL) is left out at build (E-208) | yes | **source offer** in the image (E-551, from the next `make mail-image`); the notices of the Rust crates it links are not in the image yet (**open**) | web UI download from GitHub: **off** (E-549) after the first setup pass, so a new server fetches it once; function: follows the redirects of links in incoming mail on its list of URL shorteners |
| Vandelay (E-960) | v2.0.3, upstream's image | AGPL-3.0-only or LicenseRef-SEL, at our choice: AGPL-3.0-only (read at the tag) | yes | none for us: a cell pulls the maker's unchanged image from GitHub's registry, whose source is public | runs only during a move; function: Microsoft Graph or Google's APIs, with the access an admin gave |
| Stalwart web UI | GitHub release v2 | AGPL-3.0-only and LicenseRef-SEL (LICENSES) | not used | | **off** (E-549) |
| Stalwart spam filter rules | v3.0.5, pinned (E-549) | Apache-2.0 (stalwartlabs/spam-filter) | yes | none | downloaded once per pinned version; a new server fetches upstream's latest once before the first setup pass |
| Spam filter DNS blocklists: Spamhaus ZEN and DBL, SURBL, URIBL, MSBL EBL, Barracuda, DNSWL, Mailspike, SenderScore, Spam Eating Monkey, virusfree.cz, SpamCop, blocklist.de | upstream's rules | own terms: non-commercial, small users, registration, or no terms found | **no** | | **off** (E-549); the cell's own copies of the lists an admin switches on are asked instead (E-553) |
| Spam filter HTTP lists: OpenPhish, PhishTank, a gist of free mail domains | upstream's rules | OpenPhish non-commercial; PhishTank needs a key; the gist has no license | **no** | | **off** (E-549) |
| Spam filter HTTP list: disposable-email-domains | upstream's rules | MIT (disposable/disposable) | yes | keep notice | function: daily download from GitHub Pages |
| Reputation lists an admin switches on (E-553): the mail server's spam filter and the daily check of the cell's own address (`internal/mailcheck`) | the admin's choice, by zone | each list's own terms, shown with the setting (Spamhaus: non-commercial use, or a Data Query Service account; SURBL: not for providers; URIBL: low volume, non-commercial; SpamCop: no terms found) | the admin's call | | **off** until an admin switches a list on; then a DNS query per mail and a few a day |
| An app's relay to servers by name: nginx (TLS pass-through), CoreDNS | 1.30.9-alpine, 1.15.0 | BSD-2-Clause, Apache-2.0 (LICENSE) | yes | none | function: the servers an app's rules name (E-547) |
| Country data for reach rules and Umami: IPtoASN's, as sapics/ip-location-db publishes it (`iptoasn-country.mmdb`) | GitHub release `latest`, checksum checked daily | PDDL-1.0 (the project's README) | yes | none | function: fetched only once a rule names a country (internal/api/geo.go), and by Umami's start when the published checksum changed (E-596) |
| Platform image `cell-operator` (distroless static base) | per commit | AGPL-3.0-only; base Apache-2.0 and Debian | yes | **notices** in the image (E-551) | as its components above |
| `cell-mail` base image | debian:trixie-slim | Debian (mixed free licenses) | yes | none extra | none known |
| `github.com/google/rpmpack`, in `cell-api`: the .rpm of the program for computers (E-830) | v0.7.1 | Apache-2.0 (LICENSE) | yes | license text goes along with the source | none (a library that writes a file) |
| cavaliergopher/cpio, klauspost/pgzip, ulikunitz/xz, which it brings | v1.0.1, v1.2.6, v0.5.18 | BSD-3-Clause, MIT, BSD-3-Clause (LICENSE) | yes | as above | none |
| Flathub, on the computers people join, never in the cell (E-830) | the store as it is | each app its own, shown by the store; the admin picks them | yes, as a store the admin uses | none: we redistribute no app | function: computers fetch the apps an admin chose from `dl.flathub.org`; the cell sends an admin's search words to `flathub.org`, nothing else and only then |

Dev and test only, never in a cell: golangci-lint 2.14.0 (GPL-3.0), k3d v5.9.0 (MIT), Lima 2.3.0 (Apache-2.0), kubectl (Apache-2.0).

## Catalog and test apps

| App | Pinned | License (source) | Calls out by default |
|---|---|---|---|
| Documenso | 2.23.1 | AGPL-3.0; the image also carries `packages/ee` under upstream's commercial license, which stays off without a key the cell never sets (docs.documenso.com, Enterprise Edition, read 2026-12-24) | telemetry: **off** (`DOCUMENSO_DISABLE_TELEMETRY`); its license check asks only with a key |
| ERPNext with the Frappe framework | 16.63.0 | GPL-3.0 (license.txt in the image); Frappe MIT | update check: **off** (E-1004); usage reports need a key the image has not; a print preview's font from Google: stopped by a header; its assistant searches the web when somebody asks it to (function) |
| Forgejo (chart 17.3.3, runner 13.3.0) | 15.0.12 | GPL-3.0-or-later; chart MIT; runner GPL-3.0 | weekly version check: **off** (E-548); offline mode already on |
| Hermes (its image with a desktop) | v1.1.2 | MIT; the desktop beside it is Debian 13's: Chromium 156 (BSD-3-Clause and others), Xfce 4.20 (GPL-2.0+, LGPL-2.1+), TigerVNC 1.15 (GPL-2.0+), copyrights in `/usr/share/doc` | update check already off; the usage reports of its browser control (browser-harness 0.1.16, MIT) are off by its own setting `ANONYMIZED_TELEMETRY=false`; may fetch models.dev for a model's context size (**open**, E-550) |
| Kaneo | 2.53.0 | MIT (image label) | none found; GitHub only once somebody connects a repository (function) |
| listmonk | 6.2.0 | AGPL-3.0 (image label); the container that writes its settings is `postgres:18.4-alpine`, PostgreSQL License | update check: **off** (E-1001) |
| Nextcloud | 34.0.6 | AGPL-3.0; user_oidc and files_antivirus from its app store, AGPL | version check and news feed: **off** (E-548); its app store: at first start for the two apps the cell installs, and from its admin pages; its connectivity check when an admin opens the overview (function) |
| Paperless-ngx | 3.6.3 | GPL-3.0 (image label) | update check: **off** (E-1001); its AI asks the cell's models only |
| Penpot (web server, backend, exporter, MCP) | 2.20.0 | MPL-2.0 (image label) | usage reports: **off**, and their address leads nowhere, since upstream sends the mail addresses of people who tick its newsletter even so (E-1002); its server fetches a Google font when a design uses one (function) |
| Eigen CRM | 0.7.4 | AGPL-3.0-only; the licenses of what it is made of are in its image under `/notices` | the website of a company it is given or writes with, once, for what stands there (keeping to its `robots.txt`) and its logo; a mail provider's settings and mailboxes elsewhere only when their person connects one; a file from an address somebody gives it, with their yes when an assistant asks; a calendar elsewhere, every 15 minutes, only when its person connects it; nothing else, and nothing to us |
| Eigen ERP | 0.13.5 | AGPL-3.0-only; the licenses of what it is made of are in its image under `/notices` | none; it reaches the cell only (no outbound) |
| Eigen HR | 0.8.3 | AGPL-3.0-only; the licenses of what it is made of are in its image under `/notices` | none; it reaches the cell only (no outbound) |
| Eigen Office | 0.1.17 | AGPL-3.0-only | none found (partial check) |
| Eigen Service | 0.12.12 | AGPL-3.0-only (LICENSE, read at v0.12.12); the licenses of what it is made of are in its image under `/notices` | none: it reads a website, with its logo and color, or looks up a mail provider's settings, only when a person asks for it; whether an address someone typed can get mail it asks the cell's own name server |
| Langfuse (web and worker) | 4.103.0 | MIT without the `ee/` folders (LICENSE, read at v4.103.0); those are in the image under its Enterprise licence and stay off without a key, which the cell never sets. Images on Red Hat UBI 9 (its terms allow passing them on) | usage reports: **off** (`TELEMETRY_ENABLED=false`); update check to langfuse.com: cannot get out, the app reaches nothing outside the cell (E-775); a star counter from img.shields.io in the browser, on a card one can close (**open**: no setting for it) |
| ClickHouse (in Langfuse's pod) | 26.3.62.3 | Apache-2.0 (LICENSE, read at v26.3.62.3-lts) | crash reports to crash.clickhouse.com, on in the image: **off** (E-775) |
| Umami | 3.5.1 | MIT (LICENSE, read at v3.5.1) | telemetry, update check and Prisma's version check at start: **off** (E-596); MaxMind GeoLite2 City and ASN come in upstream's image and are **never loaded**: countries from the cell's open country data (below), which its start fetches from the project's GitHub release when it changed (function) |
| Uptime Kuma | 2.5.13 | MIT | version check to uptime.kuma.pet: **off** from its first start through its own setting, which its About page can switch on again (E-553) |
| Vaultwarden | 1.37.5 | AGPL-3.0-only (image label); its web vault is Bitwarden's client, GPL-3.0 | fetching site icons: **off** (E-1001); the check for leaked passwords asks haveibeenpwned.com when a person starts it (function); push off by default |
| test app: BookStack (LinuxServer image) | 26.09.3 | MIT; image scripts GPL-3.0 | Gravatar and the diagrams.net embed: **off** (E-548) |
| test app: Etherpad | 3.3.22 | Apache-2.0 | none: update check and plugin catalog already off |
| test app: HedgeDoc | 1.12.3 | AGPL-3.0 | Gravatar avatars: **off** (E-548) |
| test app: Vikunja | 2.8.0 | AGPL-3.0-or-later | none: Sentry and Unsplash off by default |
| test apps: whoami, requests, Memos 26.11.1 | v1.12.0, python 3.15.3 | Apache-2.0; PSF and our code | none |

## Dependencies of the platform's own code

- Go (106 modules linked, 2026-12-14): Apache-2.0 42, MIT 29, BSD-3-Clause 23, BSD-2-Clause 7, MPL-2.0 3, ISC 1, and `github.com/eclipse/paho.golang` v0.24.0, offered under EPL-2.0 or EDL-1.0: we use it under EDL-1.0, a BSD-3-Clause license. Since E-547 also `github.com/oschwald/maxminddb-golang/v2` v2.10.0 (ISC, LICENSE). Since E-920 also `github.com/ledongthuc/pdf` 5d80f2d4399e (BSD-3-Clause, LICENSE; the text of PDFs) and `modernc.org/sqlite` v1.64.0 (BSD-3-Clause, LICENSE; SQLite itself is in the public domain, LICENSE-SQLITE) with `modernc.org/libc`, `mathutil`, `memory` and `github.com/remyoudompheng/bigfft` (BSD-3-Clause), `github.com/dustin/go-humanize` and `github.com/ncruces/go-strftime` (MIT), all read in their LICENSE files; none calls out. Since E-1616 also `github.com/gliderlabs/ssh` v0.3.8 with `github.com/anmitsu/go-shlex` (BSD-3-Clause, MIT), `github.com/pkg/sftp` v1.13.13 with `github.com/kr/fs` (BSD-2-Clause, BSD-3-Clause) and `github.com/creack/pty` v1.1.24 (MIT), the way onto an app's computer; none calls out. Since E-1700 also `github.com/dop251/goja` 91b1f9633366 (MIT, LICENSE) with `github.com/dlclark/regexp2/v2` v2.11.0 (MIT) and `github.com/go-sourcemap/sourcemap` v2.1.3 (BSD-2-Clause), the scripts of the agents; none calls out. Since E-1720 also `golang.org/x/image` v0.49.0 (BSD-3-Clause, LICENSE; reads WebP and makes pictures smaller), none calls out. Since E-1890, only in the command for the terminal: `github.com/spf13/cobra` v1.10.2 (Apache-2.0) with `pflag` v1.1.0 (BSD-3-Clause), `charm.land/huh/v2` v2.0.3 with bubbletea, bubbles, lipgloss and what they need (MIT; `github.com/atotto/clipboard` BSD-3-Clause), `github.com/itchyny/gojq` v0.12.21 with `timefmt-go` (MIT), `github.com/zalando/go-keyring` v0.2.9 (MIT) with `github.com/godbus/dbus/v5` v5.2.2 (BSD-2-Clause), `golang.org/x/term` v0.49.0 (BSD-3-Clause), all read in their LICENSE files; none calls out.
- Console, shipped: MIT 20 (three.js 0.188.0 among them, E-1770), Apache-2.0 3, BSD-3-Clause 1, OFL-1.1 12 (Geist Mono and the eleven fonts a look can pick, E-552); the Phosphor icons 2.1.1 (MIT) come as paths with the shared look `@cell/ui` 0.4.30 (Apache-2.0, our own, E-980), with their notice. Build and tests only: MIT, MPL-2.0 (axe-core and `@axe-core/playwright` 4.14.1 among them, E-591), Apache-2.0, ISC, Python-2.0, CC0-1.0, BSD-3-Clause, 0BSD; js-yaml 4.3.2 (MIT, the made-up cell's contract).
- Start page, shipped as the release file of `eigen-hq/eigen-start` 0.1.60 (AGPL-3.0, our own, E-981), with every license in `/notices/start`: the console's packages without the code highlighter (MIT, Apache-2.0), Plus Jakarta Sans (OFL-1.1), noVNC 1.7.0 (MPL-2.0, unchanged, its source at `github.com/novnc/noVNC`; E-1617), three.js 0.188.0 (MIT; E-1711), `@pixiv/three-vrm` (MIT; E-1720), `@cell/ui` 0.4.29 with the apps' logos (next line). It calls only the cell itself.
- Public docs (`docs/site`, E-1850), on GitHub Pages and not in a cell: Astro 7.5.5, Starlight 0.43.4 and Pagefind 1.6.0 (MIT), Plus Jakarta Sans through fontsource 6.0.1 (OFL-1.1). The pages load nothing from others and count nobody.
- Logos, in the console and in the cell's mails (`internal/cell/marks`, drawn from `@cell/ui`): simple-icons (CC0-1.0); the drawings of the apps in `@cell/ui` (`src/app/logos` there) and of the rest in `console/src/lib/logos`, each per its README: Forgejo's under CC BY-SA 4.0 (attribution below), the rest Apache-2.0 or MIT, Nextcloud's, Devin's and Langdock's without a stated license, shown as the products' own marks.
- Check again when adding a dependency: `go list -deps ./cmd/...` and the license fields of `console/package-lock.json`.

## Attributions

- Speech recognition: NVIDIA Parakeet TDT 0.6B v3, © NVIDIA, CC BY 4.0, https://huggingface.co/nvidia/parakeet-tdt-0.6b-v3, converted to ONNX by github.com/achetronic/parakeet.
- Malware check: advisories from the GitHub Advisory Database, © GitHub, CC BY 4.0, https://github.com/github/advisory-database; malicious package records from OpenSSF's malicious-packages, Apache-2.0. Both reduced to names and versions, and named beside the index in the image (`/notices/malware-index`).
- Vulnerability scan: advisories from the GitHub Advisory Database, Copyright GitHub, CC BY 4.0, https://github.com/github/advisory-database, as part of Trivy's database (aquasecurity/trivy-db, Apache-2.0).
- Forgejo logo: © the Forgejo authors, CC BY-SA 4.0, https://codeberg.org/forgejo/governance.
- Exchange rates for AI prices: Source: ECB statistics, euro foreign exchange reference rates of the day named in the file, free to reuse with the source named, also commercially, unchanged (https://www.ecb.europa.eu/stats/ecb_statistics/governance_and_quality_framework/html/usage_policy.en.html); in `internal/modelprices/rates.json`, written by `make model-prices`; a cell fetches none (E-935).
- Phosphor icons (MIT, Copyright (c) 2023 Phosphor Icons): drawn by the console; the notice is `LICENSE-phosphor` in `@cell/ui` and under `/notices/console/@cell/ui` in the platform image.
- The license and notice files of every Go module and console package the platform image ships are in its `/notices`; the mail server's license and source are in `/usr/share/doc/stalwart` of `cell-mail` (E-551).
