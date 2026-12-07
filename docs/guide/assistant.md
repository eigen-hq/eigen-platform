---
title: "Connect your own assistant"
summary: "Claude, Claude Code or another MCP client works with the cell in your name, with your rights."
area: Get started
icon: spark
page: /assistant
---

Your own assistant, for example Claude, Claude Code or another MCP client, can work with the cell in your name and with your rights: read the state of the cell and its apps, search what people shared, ask the cell's agents for work, and use the tools of the apps you may use. It connects to the cell's MCP address and signs in with your cell account, through the cell's own sign-in page. No password or token to copy.

The cell's MCP address: `https://mcp.{{domain}}/mcp`

The page **Your assistant**, `https://console.{{domain}}/assistant`, has the steps for each assistant with this address and command ready to copy, and turns green as soon as your assistant signs in. It is in the account menu at the top right, for everyone with an account.

## Connect Claude Code

In a terminal on your computer:

1. Run `claude mcp add --transport http cell https://mcp.{{domain}}/mcp`
2. Start Claude Code and run `/mcp`, choose the server `cell` and sign in. Your browser opens the cell's sign-in page at `https://auth.{{domain}}`; sign in with your cell account and agree once.
3. Ask Claude Code something about the cell, for example "which apps run on the cell?".

## Connect Claude

On claude.ai, in the desktop app or on your phone:

1. In Claude's settings, open Connectors and add a custom connector with the address `https://mcp.{{domain}}/mcp`.
2. Connect it. Claude opens the cell's sign-in page; sign in with your cell account and agree once. Claude's apps on your computer and phone use the same connector.

## Other MCP clients

Any client that speaks MCP over HTTP and signs in with OAuth (it finds the cell's sign-in by itself) connects to the same address, as long as it signs in in the browser and comes back to `http://localhost` or `http://127.0.0.1` on any port, as Claude Code and the MCP Inspector do. Claude's web callbacks (claude.ai and claude.com) are allowed too. A web client that comes back to another address cannot sign in yet.

Each access the client gets lasts five minutes, and it renews it by itself while its sign-in lasts; when that ends, it asks you to sign in again.

## What it may do, and what stays with you

It acts with your rights, never more. It reads the cell, its apps, machines, backups and changes as you may; searches what people shared with you and this guide; uses the tools of every app with an MCP endpoint that you may open; and, for admins, asks the cell's agents for work and brings in apps.

Your assistant never approves or declines a change, never enters a password or a key, and never changes a setting: every other operation answers that you do it in the console. A change it starts waits for a person: a task it opened never lets an agent's change apply itself, so the agent's proposal waits under **Changes** at `https://console.{{domain}}/changes` or on the task under Agents; an app it brings in for the company waits for an admin's approval on the deploy's page, and the secrets the app needs are entered there by a person. A personal app it starts for you runs at once, as one you start in the console. The change log and the audit log record what it did as yours, marked as done through your assistant.

Your role still applies: only admins open tasks and bring in apps today. A person without a role reads only `whoami` and what is shared in Knowledge (`searchContext`, `getContextEntry`), this guide included.

## Sign your assistants out

**Your assistant** shows how many assistants are signed in. **Sign out all assistants** ends every one of their sign-ins; each asks you to sign in again, and what one already holds works for a few minutes more. All assistants share one sign-in client, so the console cannot tell them apart or sign out only one. An assistant cannot sign itself out.

## Its tools, one by one

The operations of the platform API it may call (its tools are named `cell-api_` followed by the operation):

- Read the cell: `whoami`, `cellHealth`, `listNodes`, `listApps`, `getApp`, `getAccess`, `listChanges`, `getChange`.
- Read backups and settings: `listBackups`, `getBackupTarget`, `getBackupSettings`, `getUpdateSettings`.
- Read the catalog: `listCatalog`, `getCatalogEntry`.
- Search and read what people shared, and this guide: `searchContext`, `getContextEntry`.
- Ask the cell's agents: `createTask` opens a task (an ask about the cell or an app), `listTasks`, `getTask`, `listTaskItems` read it, `replyTask` answers an agent's question.
- Bring in an app: `createDeploy`, `getDeploy`, `startDeploy`.

## The other direction

Outside agents and outside tools are the other direction: agents of other systems that the cell's agents may ask (A2A), and MCP servers of other systems whose tools the cell's agents may call. An admin adds them under **Outside agents** and **Outside tools** in the account menu (see Guide: Outside agents and tools).
