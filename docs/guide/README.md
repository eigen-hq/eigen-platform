# Guide: Start here, your cell's addresses

This guide is for the people who run the cell, and for the assistants and agents who help them. It describes this release of the platform and only what runs. Each task has its own section; this one lists the cell's addresses. In the cell, every section is in Knowledge, and the cell's agents and your own assistant answer from it: ask them "how do I invite someone?" in the ask box.

The cell's addresses:

- The console, where you run the cell: `https://console.{{domain}}`
- The sign-in page of the cell's accounts: `https://auth.{{domain}}`
- The platform API, for scripts: `https://api.{{domain}}`, its description at `https://api.{{domain}}/openapi.yaml`
- Your own assistant (Claude, Claude Code and other MCP clients) connects to `https://mcp.{{domain}}/mcp`
- The cell's model gateway, for clients outside the cell with a key: `https://models.{{domain}}`
- The cell's own mail server, for mail apps: `mail.{{domain}}`
- An uptime check from outside: `https://api.{{domain}}/v0/health/public` answers `ok` or `degraded` with HTTP 200, and `down` with HTTP 503 when the cell stopped checking itself; no answer is down as well. It says nothing more, so it can stay public.

The console's pages:

- Overview, `https://console.{{domain}}/`: the cell at a glance and the ask box for the cell's agents.
- Apps, `https://console.{{domain}}/apps`: what runs, what arrives, installing an app; each app has its own page.
- Catalog, `https://console.{{domain}}/catalog`: apps picked and tested, installed with one click (admins).
- Machines, `https://console.{{domain}}/machines`: the machines of the cell and their load, adding and removing one.
- Backups, `https://console.{{domain}}/backups`: where the copies go, how long they stay, bringing one back.
- Changes, `https://console.{{domain}}/changes`: every change, the ones waiting for a decision first.
- Knowledge, `https://console.{{domain}}/knowledge`: what people share with each other and the agents, this guide included.
- Agents, `https://console.{{domain}}/agents`: the agents' tasks, their memory and web access (admins).
- Organization, `https://console.{{domain}}/organization`: people, groups, sign-in rules, mail, mailboxes, models and budgets (admins; auditors read it).
- Audit log, `https://console.{{domain}}/audit`: who did what (admins and auditors).

The account menu (your initials at the top right) also holds **Your assistant**, **Outside agents** and **Outside tools**.

The sections:

- Guide: Connect your own assistant
- Guide: Invite people, roles and groups
- Guide: Install apps and decide who opens them
- Guide: Backups and restore
- Guide: Add or remove a machine
- Guide: Mail and mailboxes
- Guide: Models and keys
- Guide: Work with the cell's agents

Who may do what: an admin runs the cell. A manager sees the state of the cell and decides on updates, restarts and restores of the apps open only to their departments. An auditor reads the cell and its audit log and changes nothing. A viewer reads apps, changes, backups and machines. A person without a role sees only Knowledge. The details are in Guide: Invite people, roles and groups.
