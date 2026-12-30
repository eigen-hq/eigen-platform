> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Your cell's addresses

Every address of this cell to copy: the console, the sign-in, your assistant, the API and the mail server.

The addresses of this cell, ready to copy.

- The console, where you run the cell: `https://console.cell.example.com`
- The start page, where everyone who works here opens their apps: `https://start.cell.example.com`
- Everyone's own assistant in the cell, on a page of its own: `https://assistant.cell.example.com`
- The sign-in page of the cell's accounts: `https://auth.cell.example.com`
- Your own assistant (Claude, Claude Code and other MCP clients) connects to `https://mcp.cell.example.com/mcp`
- The platform API, for scripts: `https://api.cell.example.com`
- The API's description: `https://api.cell.example.com/openapi.yaml`
- The cell's model gateway, for tools outside the cell with a key: `https://models.cell.example.com`
- The cell's own mail server, for mail apps: `mail.cell.example.com`
- An uptime check from outside: `https://api.cell.example.com/v0/health/public`

## Details

The uptime check answers `ok`, `planned` (planned work on a machine) or `degraded` with HTTP 200, and `down` with HTTP 503 when the cell stopped checking itself; no answer is down as well. It says nothing more, so it can stay public. Uptime services such as UptimeRobot can watch it ([Get warnings by mail or chat](https://get.eigen-platform.com/docs/guide/warnings.md)).
