# Platform

The platform behind the product: it hosts any self-hostable software (open source and the customer's own builds), runs it as deterministically as possible, and leaves only what cannot be captured in rules to AI agents.

The repo is kept name-neutral. The product name appears in exactly one place (`docs/decisions.md`, E-05); technical identifiers use the neutral prefix `cell`.

## Who it is for

It is built first for small and young companies without an IT department of their own. Today they end up on Microsoft 365 or Google Workspace by default, because running open-source software themselves takes people they do not have. The platform is that IT department: it installs the apps the company picks, gives everyone one sign-in, backs everything up, keeps it up to date and repairs it, with AI agents doing the work no rule covers. It works like a doctor, not like a waiter: it looks before you ask, does what can be undone by itself, and recommends the one thing that helps where it needs your yes. The person who runs it does not need to be technical. It runs hosted for the company or on the company's own servers.

## What it is not

It runs software, it does not help to write it. Build with the tools you like and keep the code wherever you want; the platform takes the app from there and runs it, for your company or for your customers. It has no editor, no coding agent and no project management of its own.

## Status

A cell is created by a single command, locally (`make cell-up`) or on an Ubuntu machine (`deploy/install.sh`); more machines are added through the console, connected over WireGuard. Apps are installed from their manifest alone, with database, single sign-on and certificate. They are backed up outside the cell and can be restored (also into a new cell), and changes run with backup, health check and automatic rollback. All of this goes through the platform API at `https://api.<domain>`. The ops agent diagnoses apps that need attention and packages apps from Compose files; it works only through the API. An agent's change that the platform can undo applies itself within narrow rules (restarts, some updates, settings an app's manifest marks safe, installs from the catalog); every other change waits for an admin's approval. The MCP gateway at `https://mcp.<domain>/mcp` bundles the tools of all apps that have an MCP endpoint and shows each account only the tools of the apps it may use. Details and measurements are in `docs/status.md`, the API contract in `api/openapi.yaml`.

```
make cell-up     # local cell (k3d), login at https://auth.cell.localhost
                 # with CELL_LLM_API_KEY=<Anthropic key> the ops agent works
make status      # state of the base services
make test        # unit, API and controller tests (envtest)
make perf        # performance tests: the API and the console on a cell's amount of data, no cell needed
make e2e         # end-to-end tests against the local cell, through the API
make a11y        # accessibility of the console, without a cell (see below)
make demo        # target demo step by step against the local cell, then try it yourself
make vm-test     # acceptance on two fresh Ubuntu VMs (Lima, local), the second joins through the API
make cell-down   # delete the local cell
```

`make perf` runs only on purpose, never as part of `make check` or `make test`, and takes about two minutes; run nothing else heavy beside it. It ends with a table of what was measured and what is allowed, and fails (a non-zero exit code) with the route, by how much and where to look. The limits and their reasons are in `test/perf/limits.json`: who makes something slower on purpose raises the limit in the same commit. A CI calls `make perf` on a machine with Go and Node (Playwright's browser also needs its system packages: `npx playwright install-deps chromium`), reads the exit code and keeps `.perf/report.json`. The same routes on a running cell, with GET alone; address and token are written nowhere:

```
read -rs CELL_PERF_TOKEN && export CELL_PERF_TOKEN   # an admin's access token
CELL_PERF_URL=https://api.<domain> make perf-live
```

`make a11y` also runs only on purpose (E-591), takes about four minutes and needs no cell; `make a11y RUN=Team` looks at one page. It ends with a table of the problems and fails (a non-zero exit code) for those that `console/a11y/known.json` does not name, and when a page could not be checked. After a fix, `make a11y KNOWN=write` takes it off that list. A CI calls the same target on a machine with Node and reads `.a11y/report.json`: `ok`, what is new (`new`), what could not be checked (`broken`) and what is fixed (`gone`). The list was written on macOS: text close to the limit of contrast may be judged differently where fonts are drawn differently, so the first run elsewhere may need one `KNOWN=write`.

On your own server, for installation and update (step by step: https://get.eigen-platform.com/docs/):

```
curl -fsSL https://get.eigen-platform.com | bash
```

This fetches the latest release to `/opt/cell`, pulls its platform image and installs; `CELL_VERSION=v1.2.3` before `bash` selects a specific one. From a clone: `sudo deploy/install.sh`.

More machines: console, "Machines", "Add machine", then run the command on the new machine.

You call the API with a token from the identity service. A script gets an account of its own: an admin (group `cell-admins`, initially `admin`) creates it in the console under *Organization* as a machine account, or through the API (`POST /v0/users` with `"machine": true`, then `POST /v0/users/<name>/tokens`), and receives its app password once. Then:

```
curl -d grant_type=password -d client_id=cell-api -d username=backup-bot \
     -d password=<app password> -d 'scope=openid profile' https://auth.cell.localhost/realms/cell/protocol/openid-connect/token
curl -H 'Authorization: Bearer <access_token>' https://api.cell.localhost/v0/apps
jq -n --rawfile m test/apps/forgejo/manifest.yaml '{manifestYaml: $m}' |
  curl -H 'Authorization: Bearer <access_token>' -d @- https://api.cell.localhost/v0/apps
curl -H 'Authorization: Bearer <access_token>' -X POST https://api.cell.localhost/v0/changes/<name>/approve
```

The MCP gateway is for people's own assistants: each registers a client of its own and signs the person in through the browser (E-430, Guide: Connect your own assistant).

## Reading order

1. `docs/architecture.md` - how the platform is built
2. `docs/status.md` - what runs today, with evidence
3. `docs/setup/` - installing it on your own server, as customers read it at https://get.eigen-platform.com/docs/; `docs/installation.md` - every setting, port and special case
4. `docs/backlog.md` - all features with status
5. `docs/app-manifest.md` - draft of the central abstraction
6. `docs/decisions.md` - what is decided, what is an assumption, what is open

For coding agents, additionally: `CLAUDE.md` (also as `AGENTS.md`).

## Structure

```
cmd/         Entry points: operator, api, agent, cellctl, bridge
api/         CRD types (Go) and the API contract (openapi.yaml)
internal/    Controllers, API server, ops agent, clients for platform services
console/     Console of the cell (Svelte), served by the API
catalog/     App manifests, one folder per app, each curated with its license checked (E-206, E-302)
deploy/      Cell bootstrap: k3s and base services
test/e2e/    End-to-end tests against a local cell
test/apps/   Reference apps the tests install
docs/        These documents
```

## Scope

The office suite and the central UI live in other repos. This repo delivers the platform, its console (E-38) and two interfaces to the outside: the platform API and the MCP gateway.

## License

AGPL-3.0-only ([LICENSE](LICENSE)). What this means for companies and the path for contributions: [LICENSING.md](LICENSING.md), [CLA.md](CLA.md), [CONTRIBUTING.md](CONTRIBUTING.md).
