---
title: "Your cell's addresses"
summary: "Every address of this cell to copy: the console, the sign-in, your assistant, the API and the mail server."
area: Reference
order: 1
icon: globe
page: /
---

The addresses of this cell, ready to copy.

- The console, where you run the cell: `https://console.{{domain}}`
- The start page, where everyone who works here opens their apps: `https://start.{{domain}}`
- Everyone's own assistant in the cell, on a page of its own: `https://assistant.{{domain}}`
- The sign-in page of the cell's accounts: `https://auth.{{domain}}`
- Your own assistant (Claude, Claude Code and other MCP clients) connects to `https://mcp.{{domain}}/mcp`
- The platform API, for scripts: `https://api.{{domain}}`
- The API's description: `https://api.{{domain}}/openapi.yaml`
- The cell's model gateway, for tools outside the cell with a key: `https://models.{{domain}}`
- The cell's own mail server, for mail apps: `mail.{{domain}}`
- An uptime check from outside: `https://api.{{domain}}/v0/health/public`

## Details

The uptime check answers `ok`, `planned` (planned work on a machine) or `degraded` with HTTP 200, and `down` with HTTP 503 when the cell stopped checking itself; no answer is down as well. It says nothing more, so it can stay public. Uptime services such as UptimeRobot can watch it (Guide: Get warnings by mail or chat).
