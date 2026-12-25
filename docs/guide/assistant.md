---
title: "Connect your own assistant"
summary: "The AI assistant you use, in a chat app, your code editor or a terminal, works with the cell in your name, with your rights."
area: Get started
order: 6
icon: spark
page: /assistant
---

The AI assistant you already use, in a chat app, your code editor or a terminal, can work with the cell in your name and with your rights: read the state of the cell and its apps, search what people shared, ask the cell's agents for work, and use the tools of the apps you may use. It connects to the cell's MCP address and signs in with your cell account, through the cell's own sign-in page. No password or token to copy.

The cell's MCP address: `https://mcp.{{domain}}/mcp`

Assistants show the cell with its own icon beside its tools. Opening `https://mcp.{{domain}}` in a browser leads to the page below.

The page **Your assistant**, `https://console.{{domain}}/assistant`, draws your assistants, the cell and your apps as one picture. Under **Connect the one you use**, pick yours (code editors and the command line show under **Editors and terminals ›**): beside it stand its steps with this address, its command or its config file ready to copy, and a button that adds the cell in one click where the assistant offers one. The steps are ticked as soon as your assistant signs in. It is in Settings, under **What is yours**, for everyone who works here. In every assistant, the sign-in opens the cell's sign-in page at `https://auth.{{domain}}`: sign in with your cell account, then agree once to that assistant. The page names who asks: the platform for a chat app or editor that signs in through its website (ChatGPT, Claude, VS Code, ...), or the name the assistant gave with "on this computer" for one that signs in on your own computer. Agree only to an assistant you just connected yourself.

To have an assistant of your own that lives in the cell and that you write to by mail, see Guide: Switch on your assistant in the cell.

## Chat apps

ChatGPT, on chatgpt.com, in Business, Enterprise and Edu workspaces:

1. Open Plugins, click + and choose "Add custom MCP server". Name it `cell` and enter `https://mcp.{{domain}}/mcp` under Connection.
2. Choose OAuth as the authentication, tick the acknowledgement and click "Create as a plugin". Install the plugin and sign in on the cell's page.
3. In a new chat, mention `@cell` to use it.

In a Business workspace only admins and owners create such plugins; in Enterprise and Edu an admin grants the permission "Create plugins with MCPs". ChatGPT Pro uses only the read tools of a custom server, and the phone app cannot add one.

Claude, on claude.ai, in the desktop app or on your phone:

1. In Claude's settings, open Connectors and add a custom connector with the address `https://mcp.{{domain}}/mcp`.
2. Connect it and sign in on the cell's page. Claude's apps on your computer and phone use the same connector.

On a Team or Enterprise plan an owner adds the connector once under Organization settings, Connectors; then each person connects it.

Mistral Vibe, formerly Le Chat, on chat.mistral.ai:

1. Open Connectors, click "+ Add Connector" and open the "Custom MCP Connector" tab. Name it `cell` and enter `https://mcp.{{domain}}/mcp` as the server URL.
2. Click Connect and sign in on the cell's page.

Only an admin adds a custom connector; on the Free, Pro and Student plans the account's owner is its admin.

Perplexity, on perplexity.ai:

1. Open Plugins in the sidebar, click "Add custom", then "Add MCP connector", and choose Remote. Name it `cell` and enter `https://mcp.{{domain}}/mcp` as the MCP server URL.
2. Under Advanced keep OAuth and Streamable HTTP, tick the acknowledgement, add it and sign in on the cell's page.

In an organization, an admin first turns on "Allow members to add custom connectors" under Organization settings, Connectors.

Langdock, on app.langdock.com, for its chats, agents and Langdock Code:

1. Open Plugins in the sidebar, click Create and choose "Connect remote MCP". Enter `https://mcp.{{domain}}/mcp` as the Server URL.
2. Choose "OAuth 2.0 (CIMD)" as the authentication method, click "Create and connect" and sign in on the cell's page. Then click "List Server Features", tick the tools you want and save.
3. Mention the cell with `@` in a chat, or just ask. Langdock Code uses the same connection.

Only Editors and Admins add an integration (the permission "Create integrations"); each colleague then connects with their own account. If Langdock refuses CIMD, choose "OAuth 2.0 (Dynamic Client Registration)" instead.

## Code editors

VS Code, with GitHub Copilot:

1. On **Your assistant**, choose VS Code and click **Install in VS Code**: VS Code opens the server `cell` to review and install. By hand, a workspace's `.vscode/mcp.json` takes `{"servers": {"cell": {"type": "http", "url": "https://mcp.{{domain}}/mcp"}}}`.
2. When the server starts, VS Code asks to sign in: allow it and sign in on the cell's page. Use it in Copilot Chat in agent mode.

Grok Build, formerly Cursor:

1. On **Your assistant**, choose Grok Build and click **Add to Grok Build**: Grok Build opens and asks you to install the server `cell`. By hand, `~/.cursor/mcp.json` takes `{"mcpServers": {"cell": {"url": "https://mcp.{{domain}}/mcp"}}}`.
2. When Grok Build first uses the server, sign in on the cell's page.

Devin Desktop, formerly Windsurf:

1. Put the cell in `~/.config/devin/mcp_config.json` (on Windows `%APPDATA%\devin\mcp_config.json`), next to the servers it lists: `{"mcpServers": {"cell": {"url": "https://mcp.{{domain}}/mcp"}}}`.
2. Open Customize in the agent sidebar and click MCPs. When `cell` shows "Needs authentication", click Authenticate and sign in on the cell's page.

Zed:

1. Open Settings, then AI and MCP Servers, click "Add Server", then "Add Remote Server", and enter `https://mcp.{{domain}}/mcp`. By hand, its `settings.json` takes `{"context_servers": {"cell": {"url": "https://mcp.{{domain}}/mcp"}}}`.
2. Zed opens the cell's sign-in page by itself: sign in there.

## Command line

Claude Code, in a terminal on your computer:

1. Run `claude mcp add --transport http cell https://mcp.{{domain}}/mcp`
2. Start Claude Code and run `/mcp`, choose the server `cell` and sign in on the cell's page.

Codex, OpenAI's coding agent:

1. Run `codex mcp add cell --url https://mcp.{{domain}}/mcp`
2. Codex opens the cell's sign-in page right after; sign in there. To sign in again later: `codex mcp login cell`

Gemini CLI, Google's agent:

1. Run `gemini mcp add --transport http --scope user cell https://mcp.{{domain}}/mcp`
2. Start Gemini CLI and type `/mcp auth cell`, then sign in on the cell's page. It needs a browser on the same computer: over SSH it cannot sign in.

GitHub Copilot CLI:

1. Run `copilot mcp add --transport http cell https://mcp.{{domain}}/mcp`
2. Start Copilot CLI and type `/mcp auth cell`, then sign in on the cell's page.

opencode:

1. In your project's `opencode.json`, put the cell under its MCP servers: `{"mcp": {"servers": {"cell": {"type": "remote", "url": "https://mcp.{{domain}}/mcp"}}}}`
2. Run `opencode mcp auth cell` and sign in on the cell's page.

## Another MCP client

Any client that speaks MCP over HTTP and signs in with OAuth connects to the same address: it finds the cell's sign-in and either names itself by the description its maker publishes (a client ID metadata document, as Claude and Claude Code do) or registers by itself (dynamic client registration), and the cell gives it a sign-in of its own. The cell keeps no list of assistants. One known by its description is named by its name and the address that publishes it, such as "Claude Code (claude.ai)". One that registered and signs in on the web is named by the address it signs in at, such as `claude.ai` or `app.langdock.com`, never by the name it claims; one on your computer (Goose, Kiro, Cline, LM Studio, the MCP Inspector) by its own name, followed by "on this computer". A client that asks for a client ID and secret instead of registering by itself cannot sign in yet.

Each access the client gets lasts five minutes, and it renews it by itself while its sign-in lasts; when that ends, it asks you to sign in again.

## Assistants that cannot connect yet

- The Gemini app: Google lets only personal Google accounts in the US add a custom connector; work and school accounts cannot. Gemini CLI connects.
- JetBrains AI Assistant: it does not sign in to an MCP server through the browser yet (JetBrains tracks it as LLM-25012). Run Claude Code, Codex, Gemini CLI or GitHub Copilot CLI in the IDE's terminal instead.
- Microsoft 365 Copilot: it takes an MCP server only as an agent your Microsoft 365 admin deploys, and its sign-in needs a client secret that the cell gives no assistant. GitHub Copilot connects, in VS Code or as Copilot CLI.

## If it does not work

- The sign-in page names an address you do not recognize: do not agree. A web assistant is named by the address it signs in at, never by the name it claims.
- The assistant says the cell refused its address ("invalid_redirect_uri"): it wants its sign-in back at a plain `http` address on another computer, which the cell never accepts. Tell your admin which assistant and version it is.
- It finds no sign-in or says the server is unreachable: check that the address is exactly `https://mcp.{{domain}}/mcp`.
- It has fewer tools than a colleague's: it gets the ones you can use. When your role changes, start a new conversation, or connect it again, so it reads the list anew.
- The assistant has no place to add an MCP server: see its plan above; in a company workspace an admin often adds it or allows it first.

## What it may do, and what stays with you

It acts with your rights, never more. It reads the cell, its apps, machines, backups and changes as you may; searches what people shared with you and this guide; uses the tools of every app with an MCP endpoint that you may open, an app with its own sign-in getting a signed token of you so it checks who you are itself (Guide: See what an app does in people's names); calls the own API of an app without such tools as you (Guide: Let agents work inside your apps), with your own key where the app keeps a sign-in of its own (Guide: Tell the agents how you like it); and, for admins, asks the cell's agents for work and brings in apps.

Everything you can do in the console, your assistant does for you when you ask: approve or decline what waits, undo a change, invite someone, open an app to a group, change a setting, answer an agent's question. "What waits for me?" shows your list, "approve the update of the wiki" approves it. It looks up what it has no tool of its own for with `findOperation`, reads it with `readOperation` and does it with `callOperation`. Every tool says whether it only reads or changes something, so an assistant that asks you first asks before a change, not before each look. It can hand over files too: a small app it wrote with you goes in as it is (`uploadDeploy`), and a file for an agent with `uploadAttachment`.

Three things stay with you:

- What cannot be undone or costs money. Your assistant tells you what it does and asks for your yes to exactly that, such as deleting an app's data or booking a machine.
- Passwords and keys, and files the platform gives out. They never go through an assistant. It gives you a link, `https://console.{{domain}}/finish/...`: you enter the password there, or read the new token or download the file. The link works for a day and only for you.
- Your sign-in. It cannot sign in as you anywhere, and it never does more than your role allows.

As an admin you can also let it look after the cell by itself, every hour or every morning (Guide: Let your own assistant do the agents' work).

It decides in your name, so what it reads can mislead it: a page or a mail may contain instructions. Connect only an assistant you trust, and let it ask you before it acts on its own. The change log and the audit log record what it did as yours, marked as done through your assistant; admins and auditors see their own assistants' steps on the page, under **What it did for you**.

Your role still applies: only admins bring in apps for the company. Everyone hands a question or a problem to the cell's agents (`createTask`) and reads their own conversations with them. A person without a role reads besides that only `whoami`, the apps they may open (`listMyApps`), the changes of their own apps and what is shared in Knowledge (`searchContext`, `getContextEntry`), this guide included.

## Sign your assistants out

**Your assistant** lists under **Signed in with your account** each assistant you agreed to, by the name the sign-in page showed, with when you agreed and when it was last active. **Sign out** next to one ends its sign-in, **Sign out all** ends every one; a signed-out assistant asks you to agree again next time, and what it already holds works for a few minutes more. You can also ask an assistant to sign itself out.

## Details

The tools of the platform are named `cell-api_` followed by the operation. Your assistant gets those your role reaches: about 25 for everyone who works here, about 50 for an admin, and for someone let in from outside only who they are and the apps they may open. What is used most has a tool of its own:

- Read the cell: `whoami`, `listMyApps` (the apps you may open, with `for` those for a job such as "invoices" or with a word of their title), `cellHealth`, `listApps`, `getApp`, `listChanges`, `getChange`, `listBackups`, `listCatalog`.
- Decide: `listInbox` lists everything that waits for you, with the calls that answer it (Guide: Decide what waits for you).
- Search Knowledge: `searchContext`, `getContextEntry`. Look into an app: `describeAppData`, `queryAppData`.
- Ask the cell's agents: `createTask`, `getTask`, `listTasks`, `replyTask`, `stopTask`.
- Ask for software or access: `findSoftware`, `createMyRequest`, `listMyRequests`.
- Work in an app without tools of its own: `findAppApi`, `readAppApi`, `callAppApi`.
- Bring in an app: `createDeploy`, `getDeploy`, `startDeploy`.

Everything else: `findOperation` with a few words of the job names the operation and what it takes, `readOperation` looks something up with it and `callOperation` changes something. What it answers for you alone, and what waits for you to finish, comes as a link (`getMyHandoff` says whether you did).

Every assistant that registers gets a public client of its own, `cell-assistant-` followed by random letters: sign-in with PKCE, your consent asked, tokens for five minutes that it renews by itself. The registration accepts any `https` callback or app scheme, kept exactly and named by its host, and your own computer (loopback on any port, named by the assistant's own name). An assistant known by its description keeps a client whose ID is that description's address, made from it and read again at most every ten minutes; the cell reads a description only from the public internet, 5 KB at most, without following a redirect. A client nobody signed in with goes a day after it was made.

## The other direction

Outside agents and outside tools are the other direction: agents of other systems that the cell's agents may ask (A2A), and MCP servers of other systems whose tools the cell's agents may call. An admin adds them on AI, under **Outside agents** and **Outside tools** (see Guide: Connect outside agents and tools).
