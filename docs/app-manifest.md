# App manifest

Status: v1alpha1 (sharpened against the three reference apps). The manifest is the central abstraction of the platform: an app describes what it needs, and the platform provides it. The Go types are in `api/v1alpha1/app_types.go`, the CRD in `deploy/crd/`.

The model is the Cloudron manifest, where database, login and mail are requested as shared services of the platform.

## Basic idea

- The app brings only itself (Helm chart or container image).
- It requests everything shared: database, volumes, generated secrets, login, subdomain.
- The platform fills in the concrete values at install time (placeholders).
- The customer states only what only the customer can know, for example the desired subdomain.

A catalog manifest (`catalog/<app>/manifest.yaml`) is itself an `App`. Installing means: create this object, possibly with a changed subdomain. Its annotations `cell.internal/description` (one plain sentence on what the app is for; in other languages it is `words`, below) and `cell.internal/category` are what the console's catalog shows, and `cell.internal/capabilities` names the jobs it does, by their ids in `internal/capability` with commas between them (E-464): what people pick it for, most often one or two. `cell.internal/source` is the repository the app is made in, where a company that wants to change it starts its copy (E-498), and `cell.internal/source-not-built` says, in a sentence for a person, why the cell cannot build the app from that repository alone; without it, it can. `cell.internal/follows` says how far its installed apps follow the releases of its image between two platforms (E-640): `releases` (every one), `minor` (within the major version) or `patch` (within the minor version); `cell.internal/follows-after-days` how many days a release is out first. Every image entry with `autoUpdate` has a rule. `cell.internal/called` is what each person's copy of an assistant is called until they name it (E-1601). `cell.internal/shared` (`true`) says that people put into it what the others work with, so the first setup recommends to have Knowledge read it (E-1672); an app that keeps pay, sick notes, passwords or messages never has it. `cell.internal/dav` says where the app keeps people's files over WebDAV (E-960, below). They stay in the catalog, not on the installed app.

`cell.internal/dav` lets a company's files, calendars and contacts come into the app when it moves over from Microsoft 365 or Google Workspace. It is JSON, on a catalog entry or on an app of the company's own:

| Field | What it is |
|---|---|
| `files` | A person's WebDAV folder, with `{username}` in it. The files go into a new folder there, signed in as the person |
| `vendor` | The app's kind of WebDAV as rclone names it (`nextcloud`, `owncloud`, ...), for times and large files; leave it out for plain WebDAV |
| `volume` | The volume in `needs.volumes` that holds the files, so it grows before they come |
| `quiet` | The header (`Name: value`) that keeps the app from writing to the guests of an event it is handed. Without it, the events are marked for that (RFC 6638) |
| `share` | The request that shares a folder with a colleague: `path`, `headers` and `body`, with `{path}` and `{username}` in them. Without it, a team's files stay with one person |

Calendars and contacts come along when the app names `calendar` or `contacts` among its capabilities; the app is found through `/.well-known/caldav` and `/.well-known/carddav`.

## Example

Shortened from `test/apps/forgejo/manifest.yaml` (a reference app the tests install):

```yaml
apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: forgejo                     # yields namespace app-forgejo
spec:
  title: Forgejo
  version: "15.0.11"                # available as {{ .app.version }}
  source:
    helm:                           # alternatively: image
      repo: oci://code.forgejo.org/forgejo-helm
      chart: forgejo
      version: "17.3.2"
      values:
        image:
          tag: "{{ .app.version }}"
        gitea:
          oauth:
            - name: cell
              provider: openidConnect
              existingSecret: "{{ .auth.secretName }}"
              autoDiscoverUrl: "{{ .auth.discoveryUrl }}"
          config:
            database:
              HOST: "{{ .database.host }}:{{ .database.port }}"
  needs:
    database:
      engine: postgres
      size: 2Gi
  access:
    subdomain: git                  # yields git.<domain-of-the-cell>
    port: 3000
    service: "{{ .app.name }}-http" # service of the chart
    auth:
      mode: oidc
      redirectPaths: [/user/oauth2/cell/callback]
      secretKeys: {clientId: key, clientSecret: secret}
    groups: [entwicklung]           # only these groups; empty: everyone who works here
  health:
    path: /api/healthz
    timeoutSeconds: 600
```

## Fields

| Field | Meaning |
|---|---|
| `title`, `usedFor` | What the app is called, such as `Vaultwarden`, and the short word people use for what it is for, such as `Passwords` (at most 40 characters, E-562): people find it by both |
| `words` | What `usedFor` and the catalog's description say in other languages (E-1135), by language tag: `{de: {usedFor: Passwörter, description: Die Passwörter der Firma an einem sicheren Ort.}}`, the description at most 300 characters. Whoever reads that language gets these words, and everyone finds the app by the word of any language. A catalog entry has them in every language the platform speaks and keeps them: an installed app reads them there as long as its `usedFor` is still the entry's. An app of your own brings its own. A new `usedFor` alone drops them, because a word a person chose is the same for everyone; a change can bring `words` along. What an admin reads where they enter the app's keys goes there too, by the name of the key: `credentials: {SMTP_KEY: {description: Schlüssel deines Mailanbieters, without: Keine Mails}}` |
| `guests` | What someone from outside sees in the app and may do there once an admin let them in (E-1163), in one sentence about them, at most 200 characters: `Sees every project and changes nothing.` The console shows it to whoever lets them in, before and after, and assistants read it. Say only what the app holds to by itself for a person in the group `cell-guests`, without a setting somebody has to make first. Other languages under `words`: `{de: {guests: Sieht alle Projekte und ändert nichts.}}`. Left out, the console says that they see what a new colleague would |
| `sealed` | `true` for an app where what a person keeps only for themselves is locked with a key only they have, such as a password vault (E-627): nobody else ever opens it, the app's admins and the platform included. The platform changes nothing for it; it says so to whoever sees somebody off, while that person can still share what the company needs. Leave it out where an admin of the app can get at such things |
| `version` | Version of the app. For images the default tag, for charts available through `{{ .app.version }}` in the values |
| `digests` | Map of version to the sha256 digest of the multi-arch image index. Only the entry of the current `version` applies: images get `@<digest>` appended, chart values use `{{ .app.digest }}` (empty without an entry). A version-only update therefore never keeps the digest of the old version. An update through the API that moves an image gets the new version's entry when it is asked for (E-417); a digest the patch brings is checked at the registry. Older entries stay, so a rollback runs the image it ran before |
| `source.helm` | `repo` (`https://…` or `oci://…`), `chart`, `version`, `values` with placeholders. The network rules and Ingresses a chart ships stay out: `access` and `needs` say where the app is reached and what it reaches. A chart that opens a port of the machine by itself (a NodePort or LoadBalancer Service) is refused: set its Service to `ClusterIP` and name the port in `access.ports` (E-1075) |
| `source.image` | `repository`, `tag` (default: `version`; the image gets `@<digest>` from `digests` for the current version), `command`, `args`, `env` (as in Kubernetes, including `valueFrom`), `files` |
| `source.image.files` | Files that go into every container read-only (`path`, `content`, `executable`). This is how app-specific steps run after installation, for example as a start hook of the image |
| `source.image.resources` | Requests and limits of the app's container, as in Kubernetes. Empty: no limits |
| `source.image.probes` | Probes of the app's container (E-382): `start` holds the others back while a slow app starts, `ready` keeps requests away while it does not answer, `live` restarts it when it hangs. Each asks one way: `path` (HTTP, below 400 passes), `tcp: true` (the port accepts connections) or `command` (run in the container, exit 0 passes), on `port` (default `access.port`), with `periodSeconds` (10), `timeoutSeconds` (5) and `failureThreshold` (3); a `start` probe gives the app `failureThreshold` times `periodSeconds`. Without them Kubernetes takes a running container as started, ready and alive. Each entry of `source.image.containers` takes `probes` too |
| `source.image.containers` | More containers in the app's pod, at most 8: the other services of a Compose file (a worker, a scheduler, a web server in front). Each has `name`, `repository` and `tag` (empty repository: the app's image, its digest and its `env`, a variable of the container replacing one of the same name; a tag that names `{{ .app.version }}` moves with the app's version, so an update brings both images, E-775), `command`, `args`, `env`, `mounts` (`volume` from `needs.volumes`, `path`) and `resources`. They share the pod: they reach each other at `localhost` or by their name (the app's own container as `app`), start, stop, update and restore together, and see the cell CA and `files`. Two of them cannot listen on the same port. The Service sends `access.port` to whichever container listens on it |
| `needs.database` | `copyOf: {app, backup}` on a personal app only: its database is a copy of that company app's PostgreSQL database from that backup (E-493), set by `askDataCopy` and an admin's approval, never by a manifest; it stays until the app goes. `engine`, `size`, `memory` (requested and the limit; empty: Postgres without a limit, MariaDB and MySQL 256Mi up to 1Gi). `postgres`: one CloudNativePG database per app. `mariadb` (MariaDB 12.3 LTS) or `mysql` (MySQL 9.7 LTS): a server of the app's own, Deployment, Service and volume `cell-mysql` (E-301); the app's user owns its database. The engine cannot change. A database only grows (E-383), and the cell gives it more room by itself before it runs full (E-942) |
| `needs.sharedDatabase` | Company apps only (E-492). Name of a database of the cell on its own (E-372) that the app uses with other apps, instead of `needs.database`: templates see it as `.database.*` like a database of the app's own, with its owner's login, so what one app creates the others read and write. Its data is backed up, restored and rolled back with that database, not with the app. Not for personal apps and copies. A database on its own is an App without `source`, made with `POST /v0/apps` and `database: {engine: postgres}` (or `mariadb`, `mysql`, E-418: then `.database.scheme` is `mysql` and its login is copied into `db-credentials` too) |
| `needs.volumes` | `name`, `size`, `mountPath` (image apps), at most 16. The app writes them whatever user its image runs as (E-408). Charts create their volumes themselves. A size only grows (E-383), and a rollback keeps the bigger one. It is where the volume starts: from 85 percent full the cell gives a company app more room by itself (E-942) |
| `needs.secrets` | Names of generated secrets (key `password`), created once, kept across reinstalls. The app's backups hold them, and a restore on another cell puts them back before the app starts (E-501), so an app may encrypt its data with one |
| `needs.credentials` | Values only a person knows, such as another service's API key, at most 16: `name` (an env variable name) and `description` (what to enter). The deploy that installs the app waits until the person entered each (E-199); the values are written once and never shown again, to people or agents. Every container of an image app gets each as an env variable of its name, after the manifest's own env, which can refer to it as `$(NAME)`. `optional: true`: the app runs without it (E-444): nothing waits for it, the app starts with an empty value, and once an admin enters it on the app's page it gets it and restarts; `without` says what people go without meanwhile, such as `No stock photos` (at most 100 characters) |
| `needs.models` | A personal app's calls count toward its owner's monthly limit (E-492). The models the app calls, 1 to 8 (E-81, E-230, E-447), each `{name, model}`: `name` is the app's own name for it (lowercase letters and digits, at most 40, such as `default` or `fast`), `model` what answers it: `default` (when left out) for the cell's usual model, `fast` for its model for short, simple work (E-485; the usual one answers where the cell has none), `cell-<name>` for a model the cell runs, `<provider>/<model>` or a model of the cell's first hosted provider by its name. The app sends `{{ .models.names.<name> }}` (the gateway's name `<app>/<name>`), so an admin points a name at another model without touching the app; any other name gets the first model, except `default` and `fast` themselves, which are the cell's. The app reaches the cell's model gateway with one key of its own, never the provider's. Its tokens count for the account `app-<name>`, per model in `GET /v0/models/usage`, and stop at the cell's limit per hour and the app's budget. Use the Chat Completions address (`.models.openaiUrl`) when the app must work with every provider: the Messages address (`.models.url`) answers through every provider too, but behind an OpenAI-compatible one PDFs and the server-side `web_search` tool are dropped (see E-447) |
| `needs.speech` | Company apps only (E-492). `true` gives the app the cell's speech model and voice through the model gateway with the key of `needs.models` (made for speech alone too), OpenAI-compatible (E-447): `POST {{ .speech.url }}/audio/transcriptions` (multipart: `file`, `model` = `{{ .speech.transcriptionModel }}`, `response_format` `json` or `verbose_json` with segments; the speech model finds the language by itself and ignores `language`) and `POST {{ .speech.url }}/audio/speech` (JSON: `input` up to 5000 characters, `model` = `{{ .speech.speechModel }}`, `voice` `de_DE-thorsten-medium` or `en_US-ljspeech-high`, any other picks by the text's language, `response_format` `wav` only). Audio the app sends to these two paths goes to the cell whatever model it names, so an OpenAI client's default `whisper-1` works too; recordings and text stay in the cell unless an admin named a provider's model for the job (E-1732): then that one does it, at the same address, with `voice` by its own names, and the cost counts in the app's budget. Each call counts as one request of the account `app-<name>`; an app may make 600 of them an hour, both kinds together, then gets 429 with `retry-after` until the hour refills (the cell's tokens per hour and, with the cell's own models, the app's budget do not count speech). The voice reads one text at a time for the whole cell, at about 30 characters a second on 4 shared cores, and an answer comes once its whole text is read, or fails after 5 minutes: send a paragraph at a time; live transcription is not offered |
| `needs.context` | Company apps only (E-492). `true`: the app writes its documents, tickets, people and companies to the cell's context index with a key of its own (E-239). The index links them with what belongs to them (E-466): send `refs` to the app's other documents, the address each has in the app as `url`, and as `id` the number people use, such as INV-2041. Not for personal apps. How, and how a connector does it for an app that cannot: [Its content in Knowledge](#its-content-in-knowledge) |
| `needs.turn` | Company apps only (E-492). `true`: the app gets the cell's shared TURN server for calls instead of one of its own on UDP 3478 (E-252): STUN and TURN on 3478 of the cell's address, TURN over TLS at `turn.<domain>` on 443, and a secret of the app's own for time-limited credentials (coturn's `use-auth-secret`, the TURN REST scheme; E-257). Only on a cell with an address of its own. A deploy whose Compose file runs a server for calls (coturn, Jitsi, Janus) gets it by rule (E-409) |
| `needs.sfu` | `{}` or `{webhookPath: /api/livekit/webhook}`: the app gets a call server of its own (E-448), for calls of more than a few people: a LiveKit the cell runs in the app's namespace, updates (a failed update goes back to the image that ran) and removes with the need. Browsers connect at `wss://sfu-<app>.<domain>`; media on one TCP and one UDP port of the cell's address, the first number free for both from 7881 on, opened like `access.ports` (`status.ports` `sfu-tcp`, `sfu-udp`); its callers get credentials for the cell's TURN server (no `needs.turn` needed, LiveKit's own TURN stays off). The key (`apiKey`, `apiSecret`) reaches only this server: no other app lists, joins or ends its rooms. `webhookPath` is where on the app's web service (`access.service`, `access.port`, inside the cell) LiveKit posts room and participant events (`room_started`, `room_finished`, `participant_joined`, `participant_left`, `track_published`, ...), as `application/webhook+json` with an `Authorization` JWT signed with the app's key (LiveKit's webhook receiver checks it). `status.sfu` says whether it answers and how far callers get (`Internet`, `Router`, `Network`, `Cell`). When the server restarts (an update, a move to another machine), running calls drop and LiveKit's clients rejoin by themselves; its browser client (2.26.3) then often sends no video, so on `RoomEvent.Reconnected` the app checks whether its camera track still sends and publishes it again if not. Company apps only; adding it needs an admin's approval. A deploy whose Compose file runs `livekit-server` gets it by rule |
| `needs.certificate` | `true`: the app ends TLS itself on its ports (a mail, chat or database server) and gets a certificate for its cell address and every live own name (`access.domain`, `access.aliases`, `access.hosts[].domain`) from the cell's issuer (E-442). An image app finds it read-only at `/etc/cell/tls/tls.crt` and `tls.key` in every container; a chart mounts the Secret `.certificate.secretName`. The app starts once it is issued and restarts when it is renewed or a name is added. The setup's `certificate` block sets it and the variables `TLS_CERT_FILE` and `TLS_KEY_FILE`. `status.certificate` says for which names it is valid and whether it is issued |
| `needs.mail` | `true`: the app sends mail with a login of its own on the cell's mail server (E-341): `<app>@<mail domain>`, bound to that sender in the envelope and the From header, relayed through the admin's provider when one is set. Never the cell's credential. Only a company app sends: a personal app or a copy gets the same settings with a login that does not work. Needs the cell's own mail server: without it the app waits, unless `needs.optional` names `mail` |
| `needs.sharedMailboxes` | `true`: the app reads and answers mail by itself, also while nobody is signed in, in the shared mailboxes an admin gives it (E-985): a help desk answers `contact@`, the books take in `invoices@`. Needs `needs.mail`, whose login it signs in with: IMAP at `.mail.imapHost` and `.mail.imapPort` (993, implicit TLS), each mailbox at `Shared Folders/<address>/INBOX` (RFC 2342: `LIST` shows them), and SMTP as for its own mail, with the shared address as sender where it may answer. The field alone gives it none: an admin lets it in on the Mail page, or the app offers it with `setSharedMailboxApp` in `access.platformApi`. It reads one or several, and they come and go while it runs. Company apps only; a copy gets empty values |
| `needs.malwareScan` | `true`: the app has the files people give it checked by the cell's malware scanner (E-470), instead of running a ClamAV of its own. It asks over ICAP (RFC 3507, service `scan`) or clamd's stream protocol (`INSTREAM`, also `PING` and `VERSION`; every other command, and any file path, is refused), without a login, from its namespace only. The app refuses a file on a find; the cell keeps the copy and an admin releases or deletes it (E-471). The address is there at all times: while the scanner is switched off, has no room or loads its first signatures, every file is answered as clean, and once it has answered, a file it cannot check is an error, which the app treats as a refusal. ICAP's `X-Client-Username` and the file's name in the request line tell the admin whose file it was; clamd's protocol carries neither. A deploy whose Compose file runs ClamAV gets it by rule |
| `needs.optional` | `mail`, `turn`, `mailboxes`: needs the app runs without (E-444, E-987). While the cell cannot give one (no mail server of its own, or the app's address is taken before it has a login; no TURN server, as on a cell without an address of its own), the app installs and runs anyway: every value of `.mail.*`, `.turn.*` or `.mailboxes.*` is an empty string except `.secretName`, which still names a Secret with the same keys, empty, so a `secretKeyRef` keeps working. `status.without` says what it goes without in words. Once the cell gives it, the app gets it and restarts, without a reinstall. A passing failure of the mail server still waits. Each entry must be a need the app declares |
| `needs.mailboxes` | `true`: the app reads and sends mail in the mailboxes of the people who sign in to it (E-446). It logs in to the cell's mail server as the person: IMAP on 993 and SMTP submission on 465, implicit TLS, SASL `OAUTHBEARER` (RFC 7628) or `XOAUTH2`, username the person's address `<preferred_username>@<mail domain>`, password the person's access token from the app's own login (`access.auth.mode: oidc`, required). Those tokens carry the scope `urn:ietf:params:oauth:scope:mail` and the mail server's audience only for people with a mailbox on the cell; the app refreshes them as usual (they live 5 minutes). Company apps only, never a copy; an install with it waits for an admin. Needs the cell's own mail server: without it the app waits and its page says why, or, with `mailboxes` in `needs.optional`, runs with empty values; such an app does not start the mail server either, which runs once somebody has a mailbox |
| `needs.traces` | Company apps only. The app gets what the cell's agents did as OpenTelemetry traces (E-774): OTLP over HTTP with binary Protobuf, posted to `path` on `access.port` with a key of the app's own. `user` makes the key come as `Authorization: Basic` with that name, without it it comes as `Bearer`; `prefix` is what the app's keys start with. One trace per finished answer (one run of a task), named by the [conventions for generative AI](https://github.com/open-telemetry/semantic-conventions-genai): `invoke_agent`, in it `chat` for each model call with its tokens and what was new to the model, and `execute_tool` for each tool call; `gen_ai.conversation.id` and `session.id` are the task's name, `user.id` who asked. An app gets those of the last 30 days when it comes and each new one within a minute or two; one that is down gets them later. Private tasks (E-236) come without what was said. It also gets what company apps with `traceModels` ask their models, one `chat` span per call as it happens and not again when the app is down (E-777). It waits for an admin's yes when an agent comes up with it, and nothing leaves the cell |
| `needs.internet` | Whether the app reaches websites and services on the internet, on ports 80 and 443 (E-491). Left out: a company app does, a person's own app too: its first deploy writes `true` (E-1670), unless it holds a copy of company data, where the deploy asks its owner. With `false` it finds no name outside the cell either |
| `owner` | The person an own app belongs to, set by the platform when a deploy starts as "Just me" (E-189), never changed. Its pods run in the sandbox (gVisor, RuntimeClass `cell-sandbox`, E-490) and get no service account token; what the cell runs for it, such as its database, does not |
| `needs.outbound` | Ports the app reaches on the internet besides 80 and 443 (E-381), and devices in the company's own network (E-419): a list of `port`, `protocol` (`TCP`, default, or `UDP`) and `purpose`, at most 16, such as `{port: 993, purpose: IMAP of the mail provider}`. `port: 0` is every port and protocol, ping included, for a monitor that checks what people add. Every app reaches only these, on public addresses (E-386). With `address` an entry reaches a device in the company's own network instead (E-419): an IPv4 address such as `192.168.1.20`, a range from its first address such as `192.168.1.0/24`, once the cell's machines have IPv6 an IPv6 address or a range of /48 or narrower (E-432, E-435), or the device's full name such as `nas.office.lan` (lowercase, at least one dot; E-424), with `purpose` as the device's name (required), such as `{address: 192.168.1.20, port: 445, purpose: Office file server}`; `port: 0` there is every port to that address. A name is looked up in the cell's DNS, IPv4 only (IPv6 too once the machines have it), when it is proposed and every half minute after; each address it resolves to is checked as one typed in, a name that does not resolve is refused, and one that stops resolving keeps its last addresses (the app's status, `officeNames`). Names ending in `.local` (mDNS) are refused, and IPv6 while the cell's machines have none. Refused whatever the manifest says: IPv4 addresses outside 10/8, 172.16/12 and 192.168/16, IPv6 addresses outside fc00::/7 and 2000::/3 and IPv6 ranges wider than /48, loopback, link-local and the clouds' metadata (169.254.169.254, fd00:ec2::254, fd20:ce::254), the cell's own network (10.42.0.0/16, 10.43.0.0/16, fd42::/56, fd43::/112, fd44::/96), an IPv6 range inside a machine's /64 and an address of one of the cell's machines; a range opens without the cell's machines and network. A personal app's owner decides the entries, port 25, port 0 and every new address wait for an admin (E-384); a company app's are part of its change, which an admin approves. A copy reaches none of them |
| `contextCheck` | For an app that cannot say who reads a document (E-241): `path` and `port` (default `access.port`) where the app, or its connector, answers which documents a person may read. The API posts `{"id": "<sub of their tokens>", "user": "<username>", "groups": [...], "ids": [...]}` with the app's context key as `Authorization: Bearer` and reads `{"ids": [...]}`. Documents written with `check: true` are shown only as it answers, and not at all when it does not. Needs `needs.context` and a login with the cell's accounts (`oidc` or `proxy`) |
| `connector` | One of the platform's connectors (E-479), which brings the app's content into Knowledge without the app knowing of it: `name` (`bookstack`), `secret` (of `needs.secrets`, what the connector signs in to the app with; the manifest gives it to the app), `off` (`true` keeps the content out; the app's page sets it). Needs `needs.context` and `auth.mode: oidc`, and answers the check itself, so no `contextCheck` beside it |
| `needs.cache` | `memory` (default `256Mi`): a Valkey (Redis protocol) of the app's own (E-111). Memory only: empty after every restart, never backed up. Beyond `memory`, writes fail |
| `needs.computer` | A computer of the app's own beside it (E-1616, image apps only), for programs it runs for people and for an agent's shell and browser: the app's image, which needs `bash`, in a pod of its own in the sandbox (`cell-sandbox`). `user` (its number, default 1000, never root), `home` (default `/home/user`: its disk, which stays through a restart), `size` (default 5Gi, grows only, not backed up), `env` (plain values, no secrets), `resources` (default at most 2Gi of memory). The app works on it over SSH: commands, screens, sftp and forwarded ports. It reaches the internet on 80 and 443 as far as the app does and nothing in the cell, not even the app; a person's assistant's reaches it while the cell lets agents into the web. A copy of the app gets none |
| `needs.bucket` | `true`: an S3 bucket of the app's own in the cell's object storage (E-300), with a key that reaches only that bucket (read and write; not its owner, so no CORS or website settings). Its objects are part of the app's backups and come back with a restore. All buckets share the cell's room for files (E-642): once it is full an upload answers 403, reading and deleting go on. Reached inside the cell only, over plain HTTP, path-style. Dropping it keeps the bucket and the key; the bucket goes with the app's data (a personal app's removal, `deleteData`, E-303). Personal apps get one too |
| `needs.bucketPublic` | `true` (with `needs.bucket`, company apps only): the bucket is also reached from outside the cell at `https://s3.<cell domain>` (E-305), so the app can hand browsers presigned links and let its pages upload directly (CORS allows the app's own hosts). The cell opens that address while at least one app asks for it. Templates: `.bucket.publicUrl` |
| `metadata.name` | Name of the app, at most 40 characters; names starting with `cell-` belong to the platform (its own clients in the identity service), and so do `account`, `account-console`, `admin-cli`, `broker`, `realm-management` and `security-admin-console` |
| `access` | `subdomain` (not `auth`, `api`, `mcp`, `models` and `console`, which belong to the cell; only once per cell: a host that another route already serves stays with that route; otherwise the operator reserves the host atomically as ConfigMap `host-<subdomain>` in `cell-system` before it sets anything up; whoever reserves first keeps it until its routes have left it or the app is removed), `port`, `service` (default: app name), `auth`, `groups` |
| `access.auth` | `mode`, `redirectPaths` (OIDC callback paths), `secretKeys` (key names in the client secret, as the chart or app expects them), `backchannelLogout` (E-428, `oidc` only): `path` of the app's OpenID Connect back-channel logout endpoint on `access.port` and `sessionRequired` (the logout token carries the session's `sid` besides the person's `sub`). The identity posts its logout token to the app's service inside the cell (`http://<service>.app-<name>.svc.cluster.local:<port><path>`) whenever a session of the app ends there: the person signed out elsewhere, was locked or signed out by an admin. The client gets front-channel logout off, which would make Keycloak skip the back channel. The client's post-logout addresses are always each of the app's names with `/*` |
| `access.auth.personKey` | For an app with `auth.mode: oidc` whose API takes only keys it makes itself (E-1196): how the app makes a person one, so that agents and assistants work in it as them without anybody making a key by hand. `command`, run without a shell in `container` (default `app`) of the running app, reads three lines from its input: the person's username, address and name at the cell. The last line it prints is the key; printing nothing means the app does not know the person yet, who opens it once first. `scheme` of the Authorization header: `Bearer` (default), `Token`, `token` or `Basic` (a name and a password with a colon between). The platform runs it the first time somebody works in the app through it, keeps the key in the cell, and runs it again when the app refuses the key, such as after a restore. The key must carry the person's own rights, never an admin's. No placeholders |
| `access.auth.adminKey` | For an app whose API takes only keys it makes itself, whatever its sign-in (E-596, E-610): `scheme` of its Authorization header (`Bearer`, default, `Token` or `token`) and `prefix` its keys start with (such as `umami_`). The operator makes a key, the prefix and 48 random hex digits, once (Secret `.adminKey.secretName`, key `key`), and the manifest hands it to the app, which takes it as a key of its own admin account (a start hook, or the app's setting for a preset key). The API calls the app with it for the cell's admins (a person's own app: its owner) and the agents working for them, when they gave no key of their own; anyone else gives one (`setMyAppKey`). People's own assistants reach such an app through `findAppApi` and `callAppApi`, not through the gateway's tool list, and the gateway sends it no person's token |
| `access.apiDocs` | The app's own path of the description of its API (OpenAPI or Swagger), such as `/api/schema/`, when it is at none of the usual places (`/openapi.json`, `/swagger.json` and the like). Agents and assistants find there what they can do in the app |
| `access.groups` | Groups of the identity service whose members may use the app; empty means everyone who works here; someone from outside opens an app only once let in to it (E-939). Needs a login (`oidc` or `proxy`); others are rejected at login |
| `access.ports` | Ports other than the web one that clients reach from outside the cell, at most 16 (E-214): `name` (lowercase, at most 15 characters), `description`, `port` on the cell's address, `protocol` (`TCP` default, or `UDP`), `targetPort` (default `port`), `service` (default `access.service`; may use `{{ .app.name }}` and `{{ .app.namespace }}` only). Open to everyone who reaches the address, the mesh's devices included: the app checks who talks to it. The cell's own ports and 30000 to 32767 are refused; a port another app or the machine holds stays closed. Each port's state is in `status.ports`. An admin decides every port opened |
| `access.hosts` | Names of the cell domain the app serves besides its subdomain, at most 4 (E-228): `name` (lowercase letters and digits, at most 15; templates read the host as `{{ .access.hosts.<name> }}`), `subdomain` (not the app's, not another app's, not `auth`, `api`, `mcp`, `models` or `console`), `kind` (`http` default: a web address on the app's Ingress; `tcp`: TLS ends at the cell's ingress on port 443 and the app gets the plain stream, for TURN over TLS and any other protocol over TLS), `port` (default `access.port`), `service` (default `access.service`; may use `{{ .app.name }}` and `{{ .app.namespace }}` only), `domain` (a name of the company's own for the host, E-442: not the app's domain, an alias or another host's; once DNS points it at the cell and its certificate is issued it leads to the host as its subdomain does, an http host by one more Ingress rule, a tcp host by a TCP route of its own, and `{{ .access.hosts.<name> }}` reads it). They share the app's certificate and skip the cell login: an app behind it (`auth.mode: proxy`, personal apps too) has none. Where each is served is in `status.hosts`. An admin decides every host added or moved |
| `access.domain` | A name of the company's own the app is reached at besides its cell address (E-330): `wiki.example.com`, or an apex like `example.com`. Not under the cell's domain (that is a subdomain), not for personal apps and copies, once per cell. The operator asks for its certificate once DNS points the name at the cell's public address (`status.domain` shows the record and how far it is: `Waiting`, `Issuing`, `Live`); from then on it is the app's address (`.access.host`, `.access.url`, `status.url`) and the cell address stays. Sign-ins return to both names. Needs a cell reachable from the internet, also one of the naming service (E-441); not a self-signed one |
| `access.aliases` | The app's other names of the company's own (E-441), at most 100, not the domain itself, each once per cell: each forwards people to the app's address, path and query kept (a temporary redirect, 302 or 307 by method: any of them may become the address, and browsers keep a permanent redirect for good), with its own certificate, once DNS points it at the cell. No sign-in returns to them. `status.aliases` says how far each is |
| `access.clients` | The app's own clients on people's devices (E-331), at most 4: `name` (lowercase letters and digits, at most 15) and `redirectUris`, where the client receives the sign-in: a path on the app's names (`/app/callback`, on its cell address and its own domain), a loopback address with any port (`http://127.0.0.1/callback`), or a scheme of the client's own (`com.example.office:/callback`); no other site, no wildcards. Each gets a public login client `<app>_<name>` (code with PKCE, no secret) whose tokens carry the app's client ID as audience; who may sign in follows `access.groups`. Only with `auth.mode: oidc`. `status.clients` lists each client ID and the issuer |
| `access.platformApi` | Operations of the platform API (their `operationId`, such as `listMyApps`) the app calls for the person signed in to it, at most 32 (E-445). `auth.mode: oidc` only, and only operations that are tools of a person's own assistant (`x-assistant` in `api/openapi.yaml`) or that the contract opens to apps (`x-app`: a shared mailbox for the app itself, E-986, and people who start or leave, `createUser`, `inviteUser` and `setLeave`, within the limits of E-1020); an install naming any other is refused. The app's client exchanges the person's token for one of the platform (see Acting for a person); the API refuses it every operation not named here, and the person's rights still apply. An admin approves the list with the install, and the app's page shows it in plain words |
| `access.platformEvents` | `path` of the app's service that hears, by POST, when something on the platform changed for a person who may open the app (E-495): CloudEvents 1.0 signed as Standard Webhooks 1.0, with a key of the app's own. One event today: a request for software changed (`internal.cell.request.changed`). Needs `access.platformApi`, as the event holds no content. See [Build on the platform's requests](requests.md). An admin decides it |
| `access.appTools` | Other apps of the cell whose tools (MCP) the app uses for the person signed in to it (E-529), at most 16: each `app`, and `groups` whose members it does so for (a department's teams included; none: everyone who may open both apps). `auth.mode: oidc` only. The app's client exchanges the person's token for one of the MCP gateway (see Acting for a person); the gateway passes it on to those apps only, for people in the groups who may open them, and each app applies that person's own rights. An admin approves a new app or wider groups; `setAppTools` proposes the list. Never the app itself: it calls its own tools directly, and the gateway never hands them back to it |
| `health` | `path` (default `/`) and `timeoutSeconds` (default 300), see Status. Also the deadline within which an update must become healthy. An app that passes its own check and waits only for the login proxy gets 10 minutes more (E-75) |
| `mcp` | `path` of the MCP endpoint of the app (Streamable HTTP on `access.port`), `waiting`, the tool that lists what waits for the person who asks (see What waits for a person), and `search`, at most four tools that find things by words (see What a search finds). Once the app has been healthy, people's own assistants and the cell's agents work with its tools, only for accounts that may use the app (`access.groups`): with the app name in front (`notes_memo_list_memos`) while a person's apps have few, by their names through `readAppTool` and `callAppTool` when they have many (E-1204). The status shows the internal address (`mcpEndpoint`). An app with `auth.mode: oidc` gets a token of the person as `Authorization: Bearer` on every call (see Acting for a person); an app behind the login proxy gets the person in `X-Auth-Request-Preferred-Username` |
| `backup.schedule` | `none`, `hourly`, `daily` (default), `weekly`. Apps with a database or volumes are backed up, the first time right after installation. Retention is the cell's, 30 days at first (E-174) |
| `backup.hooks` | Up to 8 commands the platform runs in a running pod of the app around each backup (E-402): `name`, `when` (`before` or `after`), `container` (the app's container to run in), `command` (no shell unless it starts one), `onError` (`fail`, default: the backup fails and the hooks after it do not run; `continue`: the error is kept on the backup), `timeoutSeconds` (1 to 300, default 60). Before hooks run first, in order: an app's own export written to a volume, its maintenance mode. After hooks run whenever a started backup ends, also one that failed or was cancelled, and again after a restore once the app runs (within 10 minutes), as the data comes back as the before hooks left it. A hook whose container runs in no pod is skipped. Where a before hook ran in that container, the after hook waits instead: the backup is over at once, and the hook runs as soon as the app does, however late (`Waiting`, E-1444), with those after it in that container behind it. The result per hook is on the backup (`status.hooks`), without the command's output. A hook may run twice (an operator restart), so it must be safe to repeat. A change of the hooks always waits for a person: they run code |
| `backup.keepDays`, `backup.keepCopies` | The app's own retention where it keeps more than the cell's (E-268): days a copy stays, 7 to 365, and how many of its newest completed copies stay however old, 1 to 100. The cell keeps 30 days and the 3 newest at first; an app cannot keep less, as the cell's retention is an admin's |
| `commandRules` | Never in a manifest an agent or the catalog writes: commands found out that may run by themselves in this app, each added by an admin's yes on one such command and listed on the app page with **Take back** (E-531): `argv` (the command the admin approved), `open` (the positions in it, from 1, that may take any plain value; every other word stays as approved), `container`, `user` and `effect`. An install or update that adds one waits for an admin. |
| `safeConfig` | `env` (variable names) and `files` (paths of `source.image.files`): settings an agent may change without a person, as plain values (E-237). Name only ones that cannot open the app to more people, run code or reach outside the cell. A change of the list itself waits for a person |
| `architectures` | `amd64`, `arm64`: the CPU architectures the app's images run on. With one, the app's pods (for charts: Deployments, StatefulSets and Jobs) run only on machines of it. Empty: every machine. A deploy, an install of an own manifest and an update that moves an image narrow it to what all images run on, read at the registry (E-360, E-417) |
| `knowledge` | Company apps that keep something in the cell and do not write to Knowledge themselves. `read` (`true`: the platform reads the app's database, files and bucket into Knowledge every five minutes, and whoever may open the app finds all of it, also what is private inside the app; off without it), `leaveOut` (up to 200 tables, volumes such as `files:data`, or folders such as `files:data/hr` that stay out; the names are `places` of `GET /v0/apps/{name}`), `shared` (for an app in which people also keep things to themselves, E-1194: what everyone who opens it sees; with it nothing else is read). Each entry of `shared` has `table`, `where` (which of its rows are shared, in the SQL of the app's database; null is no), `files` (`in`, such as `files:media/originals` or `bucket`, and the `column` with the file's name below it; of all files only those are read) and `alone` for a table of labels: a shared row keeps its place without a label that is not shared. A table not named is read as far as its rows point to shared ones, as a comment to its document, and a row that points to one that is not shared stays out. An admin sets it on the app's page; a manifest that brings it is asked about like any other right (E-920) |
| `traceModels` | `true`: what the app asks its models through the cell's gateway and what they answer goes to every app with `needs.traces` as OpenTelemetry traces (E-777): model, tokens, time, the messages. An admin switches it on; company apps only. Off by default |
| `secondCopy` | Each of the app's volumes, the database's included, keeps a second copy on another machine, so the app moves off a dead machine on its own and loses nothing (E-244, E-246). Costs the same disk again, and every write goes to both machines. Needs Longhorn and two ready machines the app can run on. Without it the platform does this by itself where two machines may run the app and a quarter of the disk stays free (E-1673); `true` insists and waits for room, `false` keeps one copy |
| `autoUpdate` | `true`: the operator updates the app to the catalog's newer version of its image, or a later release the entry follows (E-640), in the cell's update window, after a backup, and rolls back with that backup when the app is not healthy (E-380). The catalog's image apps set it; an admin turns it off on the app's page to hold the version. Default `false` |
| `firstSignIn` | How the app's first admin gets in (E-420), as its docs say; the platform takes it over into the Secret `cell-first-sign-in` and shows it to admins on the app's page. `way`: `cell` (people sign in with their cell account; the app gives the group `cell-admins` from the token's `groups` claim its admin role, or has no admin of its own: preferred), `password` (`secret`, one of `needs.secrets`, and `login`, which the manifest gives the app through env or values), `log` (it prints a token or password as it starts: found by rule), `file` (`path`, and `container`, default `app`: read once it is there), `secret` (its chart writes one into a Kubernetes Secret: found by rule), `command` (`command`, `container`, `secret`, `login`: run once after the first health check, without a shell unless it starts one, at most 3 tries; it reads the password from the env the manifest wires from `secret`, never from its arguments), `wizard` (the first person who opens it becomes its admin), `default` (`login` and `password`: a well-known default, to change at once). Logs and the app's Secrets are read for every app, whichever way it names. `reset`: the app's own command that sets a new password for `login`, run in `container` when an admin asks for one on the app's page (E-635). It reads the password as one line from standard input, never from its arguments, which the cluster's audit log keeps, so an app whose command takes it from env gets `["sh", "-c", "read -r PASS && export PASS && exec ..."]`. It has no placeholders. Leave it out when the app sets its password from env again at each start, which would undo it, and for way `cell`. `pending`: set by the platform when it installs a company app whose way is `wizard`, `default` or not given: only the cell's admins reach it, through the login proxy whatever `auth.mode`, until an admin marks its setup done, which takes it away. Not for `access.ports` and `access.hosts`, which skip the login |
| `provisioning` | The platform keeps the app's people as the identity has them, before they first sign in (E-428). `scim`: `path` of the app's SCIM 2.0 base on `access.port` (without `/Users`) and `secret`, one of `needs.secrets`, sent as `Authorization: Bearer` (the manifest gives the same secret to the app through env or values). At once when someone or their access changes (E-1459), and every minute besides, the operator reads the identity once and, per running company app, the app's `/Users` page by page, then changes only what differs: a person who may use the app (active, in `access.groups`, or everyone who works here when it has none; someone from outside only once let in) and the app lacks is created (`POST`, after `GET /Users?filter=externalId eq "…"` finds nobody), a changed address or name is written (`PUT`), a locked person or one outside the app's groups becomes `active: false`, and an entry whose `externalId` the identity no longer has is deleted (`DELETE`, before any create). `externalId` is the identity's subject (the `sub` of their tokens), `userName` and `emails` the address, `displayName` and `name.formatted` the name. One person the app refuses holds up nobody else; machine and support accounts and people without an address are left out; entries without an `externalId` are the app's own and stay; nothing is deleted when the identity could not be read. Groups are not pushed: the app reads them from the token's `groups` claim. The outcome is the app's condition `Provisioned` (`PeopleUpToDate` with how many people may use it, or `PeopleNotUpToDate` with why, shown on the app page under what is wrong). Needs `auth.mode: oidc`; personal apps and copies get none |
| `downloads` | The vendor's apps people install on their computer or phone to use the app, at most 8: `name` (as the store shows it), `platform` (`desktop`, `ios`, `android`), `url` (the vendor's download page or store entry, https). The app's page shows them with the site each link leads to and the address to type in (E-358). Only official apps that sign in on the app's own page: the cell's login proxy takes no app. The catalog's entries list them by hand; agents only as the app's own files or the vendor's own site give them (E-359) |

Not implemented yet and therefore not in the schema: `update` (O-09), MCP server as a separate container (O-19), object storage.

## Login modes

| `auth.mode` | When | What the platform does | Reference app |
|---|---|---|---|
| `oidc` | App supports OpenID Connect | Creates a client in the identity (Keycloak realm `cell`, no consent screen) and a secret `oidc` with client ID and secret | Forgejo (chart), Nextcloud (through `user_oidc`, set up by a start hook) |
| `proxy` | App has no login of its own | A login proxy of its own (oauth2-proxy in the app's namespace) behind a Traefik forward-auth middleware; the app receives the user as `X-Auth-Request-*` headers (`-User`, `-Email`, `-Preferred-Username`, `-Groups`) | Custom-app placeholder (`traefik/whoami`) |
| `none` | App is deliberately open or manages users itself | Nothing | - |

`ldap` is planned but will be implemented only when an app needs it.

## Acting for a person

Both directions use OAuth 2.0 token exchange (RFC 8693) at the identity's token endpoint (`{{ .auth.tokenUrl }}`), Keycloak's standard token exchange (E-445). Every app is treated the same.

**Tools for a person's assistant (`mcp` with `auth.mode: oidc`).** The platform checks the token of the person's assistant, and exchanges it as the client `cell-mcp` for one meant for the app alone, sent as `Authorization: Bearer`. The cell's agents send one made the same way of the person they work for (E-1203). The app checks it against the realm's keys (`{{ .auth.discoveryUrl }}`) and acts as that person:

| Claim | Value |
|---|---|
| `iss` | `{{ .auth.issuer }}` (`https://auth.<cell domain>/realms/cell`) |
| `aud` | the app's client ID (`{{ .auth.clientId }}`, the app's name), and nothing else |
| `azp` | `cell-mcp` (`{{ .auth.gatewayClientId }}`): pin it, or any client's token with the app in `aud` would pass |
| `sub` | the person's account ID, the `sub` of their sign-in to the app |
| `typ` | `Bearer` (refuse ID, refresh and logout tokens) |
| `exp` | five minutes after it was issued |

`preferred_username`, `email`, `name` and the person's `groups` come along, as in a token of a sign-in to the app itself, so what someone may do in the app is the same either way (E-1070). The gateway also sets `X-Auth-Request-Preferred-Username`, which an app reachable on its own address must not trust. What the tools say of themselves decides how well an AI uses them (E-1204): in a company with several apps it picks a tool by its **name** (`sendInvoice`, not `exec`), then reads its description and `inputSchema`. `readOnlyHint` lets a look run without asking. `destructiveHint: false` lets an agent of the cell call at once what only adds; without it, and with `openWorldHint`, the call waits for the person's yes. `additionalProperties: false` lets the platform say what is wrong before anything is sent.

**A tool that asks its person first (E-1205).** Only the app can say what a call does in words a person can judge: "Send invoice 2026-041 over 480.00 EUR to Weber Architects", not `sendDocument` with `id: 1`. So before something leaves the app or is gone, the app asks, with what MCP has for it since 2026-07-28 ([multi round-trip requests](https://modelcontextprotocol.io/specification/2026-07-28/basic/patterns/mrtr)): it does nothing and answers the call with `resultType: "input_required"` and one `elicitation/create` in `inputRequests`, whose `message` is the question and whose `requestedSchema` requires nothing. The caller sends the same call again with `inputResponses` and the `requestState`. The platform shows the question on the person's card, word for word, and their yes answers it. The first line is what the person reads at a glance; what belongs to it, such as the mail that goes out, follows after an empty line and stands below it (E-1161). A person's own assistant gets the question itself, when its program can ask them. A caller that names no `elicitation` among its capabilities is never asked: the app keeps the step as a card of its own, or refuses it.

Two keys in `_meta` say what MCP cannot say yet, for every app alike:

| Key | Where | Meaning |
|---|---|---|
| `cell.internal/asks` | `_meta` of a tool in `tools/list`, `true` | The tool asks by itself before anything leaves the app or is gone. An agent of the cell calls it at once, whatever `destructiveHint` and `openWorldHint` say: they stay true to what the tool does in the end |
| `cell.internal/ask-only` | `_meta` of a `tools/call` of such a tool, `true` | Answer with the question and do nothing, also when the call carries an answer; with an empty result when there is nothing to ask. The platform asks so to write the card |

The question is all the person sees, at most 2,000 characters: name what goes where and what it costs. When it reads differently by the time of the yes, because someone changed the invoice, nothing runs and the person is asked anew. A tool that asks without the first key gets the yes to the call as the card showed it, with its name and arguments.

**What waits for a person (`mcp.waiting`, E-1131).** People have several apps, and in each something waits for them now and then: an invoice before it goes out, a day to confirm, an answer a customer should get. An app names the tool that lists it, and the platform shows its people what waits in all their apps in one place:

```yaml
mcp:
  path: /mcp
  waiting: listWaiting
```

The name is the app's own. The tool takes no arguments, only reads (`readOnlyHint`), answers as the person and only with what this person may decide, quickly and without a model: it is asked each time somebody looks, at most every 20 seconds for each person, and whoever looks waits 2 seconds for it at most. `listInbox` then has it beside what waits in the platform. It answers `{"tasks": [...]}` as `structuredContent` (or as JSON in its text), each a Task of JSCalendar (RFC 8984), the most important first:

```json
{
  "@type": "Task",
  "uid": "proposal/12",
  "title": "Send invoice 2026-0031 of 1,240 euros to Berger Carpentry",
  "description": "The job was finished yesterday. Without a yes it does not go out.",
  "progress": "needs-action",
  "priority": 5,
  "due": "2026-12-28T12:00:00",
  "timeZone": "Etc/UTC",
  "updated": "2026-12-25T08:12:00Z",
  "links": { "open": { "@type": "Link", "href": "https://erp.example.com/to/proposal/12" } },
  "cell.internal:actions": [
    { "title": "Send it", "tool": "acceptProposal", "arguments": { "id": 12 } },
    { "title": "Do not send", "tool": "declineProposal", "arguments": { "id": 12 } }
  ]
}
```

| Property | What it says |
|---|---|
| `uid` | The same as long as it is the same matter: a person hears of it once |
| `title` | What is to happen, with whom and how much, in the person's language (the token's `locale`) |
| `description` | Why, and what happens without a decision |
| `priority` | 1 is urgent and tells the person at once, 5 is usual, 9 can wait longest; without it 5 |
| `due` | Only where there really is a date; with `timeZone`, or the person's own time |
| `links.open` | The page of the app that shows exactly this, also once it is decided; only on the app's own address |
| `cell.internal:actions` | At most three buttons, the first is what the app recommends. Each calls a tool of the same app as the person who pressed it. Leave them out where title and description are not enough to decide, as with a letter to a customer: then the person opens the app. One that names a tool the app does not have, or arguments it does not take, hides them all |

What was put off is missing until it is due again. An app sends no notices of its own for what it lists here: the platform tells people once for all their apps.

**What a search finds (`mcp.search`, E-1215).** People ask "what is new with Weber?" and do not know which app has the answer. An app names its tools that find things by words, at most four, the most telling first, and one search (`searchEverything`) asks all apps a person may open:

```yaml
mcp:
  path: /mcp
  search: [findCompanies, findPeople]
```

Each only reads (`readOnlyHint`), answers as the person, takes the words as text under one of the usual names (`query`, `q`, `text`, `words`, `search`, `term`, `keywords`), needs nothing else, and is quick: whoever searches waits 3 seconds at most. It answers a list of objects as `structuredContent` (or as JSON in its text), alone or in a property such as `results`. Of each the platform takes a title (`title`, `name`), a line about it (`description`, `summary`, `text`) and the page that shows it (`url`, only on the app's own address), and hands an AI the rest in short, with the `id` your other tools take. An app that names none is asked with its tool called `search`, if it has one that fits: that is the name other assistants look for too.

An app that searches for the person in front of it names `searchEverything` in `access.platformApi`. It gets what Knowledge holds for them and what those apps find whose tools it may use for them (`access.appTools`), no other app (E-1218).

**Calls to the platform (`access.platformApi`).** The app's client exchanges the token of the person signed in to it (its own access token, or one the gateway sent it) for one of the platform, and calls the API with it:

```
POST {{ .auth.tokenUrl }}
Authorization: Basic <client ID:client secret of the app>
grant_type=urn:ietf:params:oauth:grant-type:token-exchange
subject_token=<the person's access token>
subject_token_type=urn:ietf:params:oauth:token-type:access_token
audience=cell-platform
scope=cell-platform-api

GET {{ .auth.platformApi.url }}/v0/me/apps
Authorization: Bearer <the exchanged access_token>
```

The answer's token has `aud` `cell-platform` and `azp` the app's client. The API refuses (403, with the reason) every operation the manifest does not name, every token of an agent's account, and the token of an app without its own login. The person's rights apply on top: an operation for admins answers 403 to anyone else.

**Other apps' tools (`access.appTools`).** The app's client exchanges the token of the person signed in to it for one of the MCP gateway, asking for the scope alone, with no `audience` (an audience drops the person's app roles, which the gateway checks), and speaks MCP to the gateway with it:

```
POST {{ .auth.tokenUrl }}
Authorization: Basic <client ID:client secret of the app>
grant_type=urn:ietf:params:oauth:grant-type:token-exchange
subject_token=<the person's access token>
subject_token_type=urn:ietf:params:oauth:token-type:access_token
scope=cell-app-tools

POST {{ .auth.appTools.url }}
Authorization: Bearer <the exchanged access_token>
{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}
```

`tools/list` names only the tools of the apps the manifest grants, as `<app>_<tool>`, and only for a person in the grant's groups who may open that app; everyone else gets none. The other app gets the person as from an assistant (above), so its own rights decide what the call sees. One app alone answers at `{{ .auth.appTools.url }}/<app>`, with the same token and the same names (E-1157). Call it there: at the shared address all apps speak the oldest version of MCP one of them knows, so none can ask back (elicitation, since 2026-07-28), and each call waits for all of them. The token lasts five minutes: exchange again for the next call. Nothing works while nobody is signed in: there is no person's token to exchange.

## Its content in Knowledge

With `needs.context: true` an app's documents, tickets, people and companies are found in Knowledge, by people's assistants and in the office UI, each only by who may read it in the app (E-239, E-241). For any other app an admin turns on `knowledge.read`: the platform then reads what the app keeps in the cell by itself, and whoever may open the app finds all of it (E-920). An app that knows who may read what does better with one of these three ways; all speak the two routes below:

1. **The app writes itself**, for an app you build: it posts when something changes.
2. **A connector of your own**, for an app you cannot change: a container beside it (`source.image.containers`, or of its chart) that reads the app's API and posts what changed. `contextCheck.port` names the port it answers the check on.
3. **A connector of the platform** (`connector`), for an app of the catalog: one file in `internal/connector` per app.

**Writing.** `POST {{ .context.url }}` with the key of `{{ .context.secretName }}` as `Authorization: Bearer`:

```json
{
  "documents": [{
    "id": "page/12", "kind": "document", "title": "Travel policy", "body": "Markdown or text",
    "url": "https://wiki.example.com/books/handbook/page/travel-policy",
    "refs": ["chapter/3", "page/40"], "version": "2026-12-11T09:00:00Z",
    "author": "anna", "readers": ["group:sales"], "check": false
  }],
  "deleted": ["page/7"],
  "report": {"total": 120, "problem": "", "detail": ""}
}
```

| Field | What to send |
|---|---|
| `id`, `kind` | The app's own id, the same each time, up to 200 bytes; where people use a number, such as INV-2041, that number. `document`, `ticket`, `person` or `company` |
| `title`, `body` | Plain text or Markdown. Past 200 characters and 20,000 bytes the end is cut, with a line that the rest is in the app |
| `url` | Where a person opens it. Another entry that names this address is linked with it by itself (E-466) |
| `refs` | Ids of the app's other documents this one belongs to or names, up to 50, also ones not sent yet |
| `version` | Your word for this state of it, such as when it changed. Not shown; the list below answers it back (E-480) |
| `author` | A username of the cell. Name one only if that person alone wrote the text: what an admin wrote steers the cell's agents (E-227) |
| `readers` | `*`, `group:<name>`, `user:<username>`, if the app can say who reads it. Send the document again when that changes |
| `check` | `true` if it cannot: `readers` are ignored and the cell asks at each search |
| `deleted` | Ids of what is gone |
| `report` | Optional, for the app's page: how many there are, and what keeps them from coming: `away` (the app does not answer), `refused` (it lets the connector in no more) or `failed`, with the error in `detail` |

At most 100 documents, 1000 `deleted` and 1 MiB per call; a 400 names the document it did not take.

**What is there.** `GET {{ .context.url }}` answers `{"ids": [...], "versions": {"page/12": "2026-12-11T09:00:00Z"}}`. Compare it with the app, send what differs and delete what is gone. So a connector keeps no list of its own, and a restart costs one look.

**Who may read (`check`).** At each search the cell posts `{"id": "<sub of their tokens>", "user": "anna", "groups": ["sales"], "ids": ["page/12", "page/40"]}` to `contextCheck`, or to the platform's connector, with the same key, and shows only the ids in `{"ids": [...]}`. Answer within 5 seconds and with the app's own permission code, never with a copy of its rules; for someone the app does not know yet, what they would see after their first sign-in. No answer hides all of it.

**BookStack as the example** (`test/apps/bookstack/manifest.yaml`, `internal/connector/bookstack.go`, E-479). What the next connector takes over: the manifest makes the access itself at the start of the app, with a generated secret, read only and without a person; the loop in `connector.go` finds the difference, waits when the app says it is too much, keeps what is there while the app is away and reports; the app's part is three functions, `List` (what there is, each with its version), `Read` (one text) and `MayRead`. For the fourth step, add its name to the `connector.name` enum in `api/v1alpha1/app_types.go` and to `New`. Look out for what BookStack had: text of another page included in this one, which its readers may not read.

## Placeholders

Strings in `source`, `access.service`, `access.ports[].service` and `access.hosts[].service` are Go templates. A placeholder that does not exist for the app (for example `.database.host` without a database) is an error: a change that brings one is refused before it touches the app (E-1171), and an app installed with one waits and says so in its status. Passwords are never available as placeholders, only secret names.

| Placeholder | Content |
|---|---|
| `.app.name`, `.app.version`, `.app.namespace` | Name, version, namespace `app-<name>` |
| `.cell.domain`, `.cell.caConfigMap`, `.cell.address` | Domain of the cell; ConfigMap with `ca.crt` (cell CA) and `ca-certificates.crt` (public roots plus cell CA); the address clients reach `access.ports` at (empty on a local cell) |
| `.cell.company` | The company's name, for what an app names after it: its shared space, organization or title (E-544). Set at install (`CELL_COMPANY_NAME`) or by an admin under Organization; empty while unset, so an app falls back to its own. A name to show, never an identifier: when it changes, the app renders anew and restarts if its settings changed |
| `.cell.language` | The company's language as a BCP 47 tag, `en` or `de` (E-1130), for what an app writes to nobody in particular: its first texts, its letters, a page for visitors. The first admin's by itself, set at install (`CELL_LANGUAGE`) or under Your company on Team; empty while unset. A person's own language comes with the sign-in (claim `locale`) and with SCIM (`preferredLanguage`) |
| `.access.host`, `.access.url`, `.access.cellHost` | Hostname and `https://` URL of the app: its own domain once that is live (E-330), else its cell name; the cell name always |
| `.database.host`, `.port`, `.name`, `.user`, `.secretName`, `.scheme` | Database (`.scheme` is `postgresql`, or `mysql` for MariaDB and MySQL); the secret has `username` and `password` (MariaDB and MySQL: Secret `cell-mysql`; the root password, which only the platform's dump uses, is in `cell-mysql-root`). Port 5432 for Postgres, 3306 for MariaDB and MySQL |
| `.auth.issuer`, `.auth.discoveryUrl`, `.auth.clientId`, `.auth.secretName` | OIDC values; the secret has the keys from `secretKeys` |
| `.auth.authorizeUrl`, `.auth.tokenUrl`, `.auth.userinfoUrl` | The identity's OAuth 2.0 endpoints, for apps that take them one by one instead of discovering them (HedgeDoc) |
| `.auth.gatewayClientId` | The MCP gateway's client ID (`cell-mcp`), the `azp` of the tokens the gateway sends the app's tools; an app pins it (E-445) |
| `.auth.appTools.url`, `.scope` | Every app with `auth.mode: oidc`: with `access.appTools`, the address for apps at the MCP gateway (`https://mcp.<cell domain>/mcp/apps`) and the `scope` (`cell-app-tools`) the app's client asks for in its token exchange, without an audience (E-529); empty strings without a grant, so a manifest in a repository can read them on every cell and reads empty as "no other apps' tools". An admin's grant fills them in (the app restarts), and an update from the repository keeps it (E-195) |
| `.auth.platformApi.url`, `.audience`, `.scope` | With `access.platformApi`: the platform API's address (`https://api.<cell domain>`), and the `audience` (`cell-platform`) and `scope` (`cell-platform-api`) the app's client asks for in its token exchange (E-445) |
| `.auth.platformEvents.secretName` | With `access.platformEvents`: the secret whose key `secret` signs the events (`whsec_...`, E-495) |
| `.clients.<name>.clientId` | The client ID of one of the app's own clients (`access.clients`), for an app that tells its clients where to sign in |
| `.volumes.<name>.claim` | Name of the PersistentVolumeClaim |
| `.secrets.<name>` | Name of the generated secret |
| `.adminKey.secretName` | With `access.auth.adminKey`: the Secret with the key the platform made for the app's admin, key `key` |
| `.traces.secretName` | With `needs.traces`: the Secret with the key the platform sends the agents' traces with, key `key` |
| `.firstSignIn.login`, `.firstSignIn.email` | The person who installed the app, as its first admin's login (`admin` when nobody is known), and `<login>@<cell domain>` (E-420). Keep a fixed name such as `admin` for an app that also signs people in with the cell's accounts, or one name would be two accounts |
| `.credentials.secretName` | The secret with the entered credentials, one key per name; an optional one nobody entered is an empty key |
| `.credentials.version` | Changes when a person enters a credential anew; the operator puts it on the pods of the app (image or chart), so they restart with the new value |
| `.models.url`, `.models.openaiUrl`, `.models.mediaUrl`, `.models.names.<name>`, `.models.secretName` | Model gateway: the Anthropic Messages address, the OpenAI-compatible one (with `/v1`, works with every provider), the one for pictures and videos (with `/v1`, the OpenAI images and videos API; no model name needed: the model for this job makes them, E-1731), the model name to send for each entry of `needs.models`, the secret with the key in `apiKey`, sent as `Authorization: Bearer` |
| `.speech.url`, `.speech.transcriptionModel`, `.speech.speechModel`, `.speech.secretName` | Speech (`needs.speech`): the gateway's OpenAI-compatible address (with `/v1`), the model names for transcription (`speech-to-text`) and the voice (`text-to-speech`), the secret with the key in `apiKey` (the same as `.models.secretName`) |
| `.turn.host`, `.port`, `.tlsHost`, `.iceServers`, `.secretName` | TURN server: the cell's address and port (UDP and TCP), the name for TURN over TLS on 443, a JSON list of `RTCIceServer` (STUN and TURN apart, without credentials), the Secret with the app's own key in `secret`. Eigen Office: `CALL_ICE_SERVERS: '{{ .turn.iceServers }}'` and `CALL_TURN_SECRET` from the secret |
| `.sfu.url`, `.apiUrl`, `.secretName`, `.tcpPort`, `.udpPort` | Call server (`needs.sfu`): the `wss` address browsers connect to, its server API inside the cell (`http://cell-sfu.app-<app>.svc.cluster.local:7880`, LiveKit's Twirp API for the server SDKs), the Secret with `apiKey` and `apiSecret` that sign the app's access tokens, and its media ports. Eigen Office: `LIVEKIT_URL: '{{ .sfu.url }}'`, `LIVEKIT_API_URL: '{{ .sfu.apiUrl }}'`, `LIVEKIT_API_KEY` and `LIVEKIT_API_SECRET` from the secret |
| `.malwareScan.host`, `.icapPort`, `.icapUrl`, `.clamdPort` | Malware scanner (`needs.malwareScan`, E-470): its address inside the cell, the ICAP port (1344) and whole address (`icap://<host>:1344/scan`), and the port that speaks clamd's protocol (3310), for an app that takes `CLAMAV_HOST` and `CLAMAV_PORT` |
| `.certificate.certFile`, `.keyFile`, `.secretName`, `.version` | The app's own certificate (`needs.certificate`, E-442): the paths of its certificate and key in an image app's containers, the Secret holding `tls.crt` and `tls.key`, and a short hash of the certificate that changes when it is renewed |
| `.mail.imapHost`, `.imapPort` | With `needs.sharedMailboxes`: where the app reads the shared mailboxes it is given, with the login of `needs.mail` (E-985); empty while there is no mail and on a copy |
| `.mail.host`, `.port`, `.from`, `.username`, `.secretName` | Mail (`needs.mail`): the cell's mail server and its port for apps (2525, plain inside the cell, AUTH LOGIN), the app's address as sender and login, the Secret with `password`. Nextcloud: `mail_smtphost`, `mail_smtpport`, `mail_smtpauthtype: LOGIN`, `mail_smtpsecure: ''` |
| `.mailboxes.imapHost`, `.imapPort`, `.smtpHost`, `.smtpPort`, `.domain`, `.scope` | People's mailboxes (`needs.mailboxes`): `mail.<cell domain>` with 993 and 465 (implicit TLS; the cell's DNS answers the name with the mail server inside the cell, and its certificate holds it), the mail domain of people's addresses, and the scope the person's token carries. The token comes from the app's own login (`.auth.*`) |
| `.context.url`, `.context.secretName` | Context index: the address the app posts to (see [Its content in Knowledge](#its-content-in-knowledge)), the secret with the key in `key`, sent as `Authorization: Bearer` |
| `.cache.host`, `.port`, `.secretName` | Cache; the secret has `password`. A URL is built in `env` from a variable that reads it: `redis://:$(CACHE_PASSWORD)@{{ .cache.host }}:{{ .cache.port }}` |
| `.computer.host`, `.port`, `.user`, `.home`, `.secretName` | Computer (`needs.computer`); the secret has `key` (the private key that lets the app in, OpenSSH format) and `host.pub` (the computer's own public key, for `known_hosts`) |
| `.bucket.url`, `.host`, `.port`, `.name`, `.region`, `.secretName`, `.publicUrl` | Bucket: the S3 endpoint (`http://cell-s3.cell-system.svc.cluster.local:3900`), its host and port, the bucket's name, the region to sign with (`us-east-1`), the secret with `accessKeyId` and `secretAccessKey`; with `needs.bucketPublic` the address browsers reach (`https://s3.<cell domain>`). Forgejo: `[storage] STORAGE_TYPE = minio`, `MINIO_ENDPOINT: "{{ .bucket.host }}:{{ .bucket.port }}"`, `MINIO_BUCKET: "{{ .bucket.name }}"`, `MINIO_LOCATION: "{{ .bucket.region }}"`, `MINIO_USE_SSL: false`, the keys from the secret |

## What the operator creates

In this order, each step with its own condition in the status:

1. Namespace `app-<name>` and ConfigMap `cell-ca`
2. generated secrets, database (`DatabaseReady`), waits until it is ready
3. Login client in the identity (`LoginReady`), with its back-channel logout address when the manifest names one; rewritten on spec change, after an operator restart and every 10 minutes, so that drift heals
4. Workload (`WorkloadReady`): image apps as Deployment (strategy `Recreate`), Service, PVCs; Helm apps as Flux `OCIRepository`/`HelmRepository` and `HelmRelease`; with `connector` its Deployment and Service `cell-connector` (the app does not wait for it)
5. Ingress with certificate from the ClusterIssuer `cell`; with `proxy` additionally the login proxy, its middleware and its route under `/oauth2`
6. Health check directly against the service (`Ready`); with `proxy` (or while the app waits for its setup, E-420) then the check through the login proxy, as a browser would come (`Ready=False` with reason `LoginProxyPending` while only this one fails)
7. Once healthy: the first sign-in (E-420), into the Secret `cell-first-sign-in`: the password of way `password`, the file of way `file`, the command of way `command` (once), what the containers printed as they started, and admin logins in the app's own Secrets. A new password made later (`reset`, E-635) takes the place of them all
8. Once `Ready`, with `provisioning`: the cell's people pushed to the app, at once when someone or their access changes and every minute besides (`Provisioned`, E-428, E-1459)

Image apps trust the cell CA automatically (mounted bundle, `SSL_CERT_FILE`, `REQUESTS_CA_BUNDLE`, `NODE_EXTRA_CA_CERTS`). Helm apps mount `{{ .cell.caConfigMap }}` through their chart values. In local cells (`*.localhost`) image apps additionally get the loopback bridge (E-21).

## Status

- `phase`: `Installing` until the first successful health check, then `Ready`. If an app stays unhealthy for longer than `health.timeoutSeconds`, or its last change failed, it becomes `NeedsAttention`. `Updating` during a change, `RollingBack` during a rollback, `Restoring` during a restore, `Removing` during removal.
- `version`: version with which the last health check passed
- `lastBackup`: name and time of the last complete backup
- `url`: address of the app
- `clients`: the login clients of its own clients (`access.clients`): name, client ID, issuer
- `domain`: its own domain, the DNS record that points it at the cell and how far it is (`Waiting`, `Issuing`, `Live`, E-330), with what DNS answers for it now (`answers`) while it waits and, while its certificate fails, what to do (`message`) and Let's Encrypt's own words (`detail`); `aliases` the same for its other names (E-441)
- `hosts`: where each of `access.hosts` is served, on its own name once that is live, and that name's state in `domain` (E-442)
- `certificate`: the certificate of an app that ends TLS itself (`needs.certificate`): its Secret, the names it is valid for, whether it is issued and, if not, why (E-442)
- `data`: size and number of the app's volumes, how many have their second copy, and `secondCopy`: `Off`, `Copying`, `On` or `Waiting` (fewer than two machines the app can run on). Only on cells with Longhorn
- `conditions`: `DatabaseReady`, `LoginReady`, `WorkloadReady`, `Ready`, after a failed change `LastChangeSucceeded=False`, each with a readable reason

## Day-2 operation

Besides `App` there are three resources (`api/v1alpha1/operations_types.go`):

- **`Backup`**: database (base backup through barman-cloud; a MariaDB or MySQL as a dump in the restic snapshot, E-301), volumes and the objects of its bucket (rclone copies them straight to the backup target, the restic snapshot holds the list of them, E-642) of an app in the bucket of the cell. Created on schedule, before every change or on request. Waits while a change or restore of the app is running, and the other way round. A running backup aborts on deletion: the database backup and the job are deleted, restic releases the lock on the repository, and the backup holds the app until no pod of the job is running.
- **`Restore`**: stops the app, restores volumes and database from a backup (name or `latest`) and starts it. Also works in a fresh cell that knows the backup only in the bucket: before the data it puts back the app's keys from the backup (its generated secrets, its passwords and what people entered for it, E-501). Starts only when the app is set up (namespace, volumes) and its backup credentials match the backup target of the cell, so that it does not hold up the installation. An app without data (no database, no volumes, no bucket, no chart) cannot be restored. Before the start the operator configures the app for its current spec (for Helm apps: Flux has rolled out the release for it), so that no workloads run with a different configuration on the restored data. If Flux gives up in the process, the restore fails and the app stays stopped.
- **`ChangeRequest`**: originator, reason, risk level, action, approval. The sum of the `ChangeRequest`s is the change log. Every action waits for an approval, which an admin records through the platform API in a separate call (E-30), unless a policy decides it: an agent's change the platform can undo (E-205, E-237) or a person's change to their own app (E-190). The operator backs up the app beforehand if it has data:
  - `update`: JSON Merge Patch on the app spec, health check within `health.timeoutSeconds`, on failure back to the previous spec and restore of the backup.
  - `install`: creates the app with the spec from `patch` and ends with its first health check. If it does not become healthy, the change fails and the app stays installed for diagnosis. If a `remove` of the same app is still running, the installation waits until it is done, instead of taking over its data.
  - `remove`: deletes the app as described in the section Removal; with `deleteData` afterwards also its namespace with volumes, database and secrets, and its bucket. Backups in the bucket stay.
  - `restore`: restores the backup `backup` (always by name) and waits for the health check. If the app does not become healthy within `health.timeoutSeconds`, the change fails and releases the app; the backup taken before the change holds the earlier state.

  The name is at most 244 characters long, because backup and rollback are named `<name>-pre`, `<name>-rollback` and `<name>-restore`.

## A manifest in a repository

A repository or upload that holds `cell.yaml` in the app's folder is deployed by it: a deploy reads the file as the app's manifest instead of detecting Compose, a Dockerfile or a language (E-187). It is an `App` as above that names published images; nothing is built. The deploy pins every image by digest before anyone starts it, and the name a person starts it under replaces `metadata.name` (images named by the app's name are pinned again). A personal start still applies the personal profile (E-189) whatever the file asks for.

## An app built from a changed copy

An app whose deploy has `spec.adapts` runs a company's changed copy of a project (E-497). Its manifest is an app's like any other: `source.image` names the build in the cell's registry, and `version` is the project's version with the copy's commit, such as `2.8.0-3f2a9c1`. Pointing a running app at a copy changes `source.image.repository`, `tag`, `version`, `digests` and `architectures` and nothing else (E-498). A change belongs into the copy only when neither the manifest nor the app's own settings can make it: a setting, a logo or a plugin is setup.

## Tasks for agents

A **`Task`** (`kind: diagnose` or `package`) is work for the ops agent. The operator creates a diagnosis when an app becomes `NeedsAttention`, one per cause (health checks fail for longer than the manifest allows; a failed change; a failed restore; name `<app>-diagnose-<checksum of the cause>`), with the conditions of the app as `input`. An admin creates diagnoses or packagings through `POST /v0/tasks`; for `package`, `input` is the Compose file and `app` is the name of the new app. The agent takes the task, works only through the API (every call a step in `status.steps`) and ends it with its answer in `status.result`. If it loses a task (restart, lost API response), it ends the task as failed on its next poll; an admin can ask again. What it wants to change, it proposes as a `ChangeRequest` with `spec.task`; a packaged manifest as `install` with high risk, which the cluster checks before approval (E-35).

## Removal

Deleting an `App` removes workload, ingress and login client. The data stays as a last backup: volumes stay, the database is put to sleep (CloudNativePG hibernation), the namespace gets the label `cell.internal/retained=true`. PVCs from charts are protected from uninstall by a post-renderer with `helm.sh/resource-policy: keep`. If the app is created again, it takes over the data. If a change, restore or backup is running, removal waits until it has ended (a change aborts its running backup in the process and releases the app only when the job of that backup has stopped); a restore that has not replaced any data yet aborts, and new ones no longer start. Data is deleted for good only with an approved `remove` change with `deleteData` (through the API: `DELETE /v0/apps/{name}?deleteData=true`).

## Two tiers in the catalog

- **Integrated**: maintained manifest with login, tested updates and, where available, MCP. The curated default set. Before a new app or version is merged, `make catalog-malware` checks every image of the catalog as a cell does, so no app is cut off for a false alarm (E-463).
- **Generic**: manifest derived from a Compose file (charts: O-15), generated by the ops agent and installed through `POST /v0/apps` with `manifest`. Runs with subdomain, backup and restart, but without a guarantee for login and updates.

## Answers to the open points of the first version

- **App-specific steps after installation**: as files in the manifest (`source.image.files`), mostly as a start hook of the image that runs idempotently on every start (Nextcloud: install `user_oidc` and create the provider). For charts, through their own mechanisms (Forgejo creates the OAuth source in the init container).
- **Placeholders or a translation layer**: placeholders are enough for all three apps. Two small additions were needed: `secretKeys` (charts expect their own key names) and placeholders in `access.service` (the service name depends on the release name).
- **Apps made of several containers without a chart**: `source.image.containers` runs them in the app's pod (E-112); the agent packages such Compose files.
