---
title: "Start here: your cell's addresses"
summary: "Where the console, the sign-in, your assistant and the cell's other services live, and what each page of the console is for."
area: Get started
icon: cell
page: /
---

This guide is for the people who run the cell, and for the assistants and agents who help them. It describes this release of the platform and only what runs. Each task has its own section; this one lists the cell's addresses. All of them are on the console's Guide page, `https://console.{{domain}}/guide`, by area and with a search, and in Knowledge. The cell's agents and your own assistant answer from them: ask "how do I invite someone?" in the ask box. Many pages of the console have a **How it works** button that opens the matching section right there.

The cell's addresses:

- The console, where you run the cell: `https://console.{{domain}}`
- The sign-in page of the cell's accounts: `https://auth.{{domain}}`
- The platform API, for scripts: `https://api.{{domain}}`, its description at `https://api.{{domain}}/openapi.yaml`
- Your own assistant (Claude, Claude Code and other MCP clients) connects to `https://mcp.{{domain}}/mcp`
- The cell's model gateway, for clients outside the cell with a key: `https://models.{{domain}}`
- The cell's own mail server, for mail apps: `mail.{{domain}}`
- An uptime check from outside: `https://api.{{domain}}/v0/health/public` answers `ok`, `planned` (planned work on a machine) or `degraded` with HTTP 200, and `down` with HTTP 503 when the cell stopped checking itself; no answer is down as well. It says nothing more, so it can stay public.

The console's pages:

- Overview, `https://console.{{domain}}/`: the cell at a glance and the ask box for the cell's agents.
- Apps, `https://console.{{domain}}/apps`: what runs, what arrives, installing an app; each app has its own page.
- Catalog, `https://console.{{domain}}/catalog`: apps picked and tested, installed with one click (admins).
- Machines, `https://console.{{domain}}/machines`: the machines of the cell and their load, adding and removing one.
- Backups, `https://console.{{domain}}/backups`: where the copies go, how long they stay, bringing one back.
- Changes, `https://console.{{domain}}/changes`: every change, the ones waiting for a decision first.
- Knowledge, `https://console.{{domain}}/knowledge`: what people share with each other and the agents, this guide included.
- Guide, `https://console.{{domain}}/guide`: this guide, by task (everyone).
- Your assistant, `https://console.{{domain}}/assistant`: connect Claude, Claude Code or another assistant, see whether it is signed in, sign it out (everyone).
- Agents, `https://console.{{domain}}/agents`: the agents' tasks, their memory and web access (admins).
- Organization, `https://console.{{domain}}/organization`: people, groups, sign-in rules, mail, mailboxes, models and budgets (admins; auditors read it).
- Audit log, `https://console.{{domain}}/audit`: who did what (admins and auditors).

**Guide** sits at the top right, next to your initials. The account menu (your initials) also holds **Your assistant**, **Outside agents** and **Outside tools**.

Where to start in a new cell:

1. Guide: Backups: where they go, how long they stay. Set a backup target before people put data into apps.
2. Guide: Add and manage people. Invite your people and put them into groups.
3. Guide: Install and remove apps. Install what your company needs from the catalog.
4. Guide: Choose the AI models. Give the agents a model so they can work.
5. Guide: Connect your own assistant. Run the cell from Claude or Claude Code.

Who may do what: an admin runs the cell. A manager sees the state of the cell and decides on updates, restarts and restores of the apps open only to their departments. An auditor reads the cell and its audit log and changes nothing. A viewer reads apps, changes, backups and machines. A person without a role sees Knowledge, the guide and their own assistant. The details are in Guide: Roles: who may do what.
