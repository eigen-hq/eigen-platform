---
title: "Connect outside agents and tools"
summary: "Let the cell's agents ask agents and call tools of other systems, and let outside agents ask the cell."
area: Agents and changes
order: 8
icon: external
page: /ai
---

Let the cell's agents ask an agent of another system, such as a supplier's desk that answers stock questions, or call the tools of a wiki or ticket system. Outside agents can ask the cell too.

Before you start: you need an admin role, and the other system's address and token, if it gives you one. Outside agents speak A2A and outside tools speak MCP, two standard ways for AI to talk to other systems.

## Let the agents ask an outside agent

1. Open AI, `https://console.{{domain}}/ai`. Under **Outside agents**, press **Open ›** (**Add ›** while there is none), then **Add an agent**.
2. Enter a **Name** such as `supplier-desk`. It cannot change later.
3. Enter **Its address**, the https A2A address the other system gave you.
4. Under **What it does**, write one line. Agents read it to decide when to ask.
5. Under **They may ask it without your approval**, press the agents that may, or **Every agent**.
6. Enter the **Token**, if the other system gave you one.
7. Press **Add**.

Result: the agents you named may ask it. Adding it is the approval for these asks.

Note: what an agent sends leaves the cell. Check what you allow it to ask about.

## Let the agents call outside tools

1. On AI, under **Outside tools**, press **Open ›** (**Add ›** while there is none), then **Add a system**.
2. Enter a **Name** such as `wiki`, **Its address** (its https MCP address) and **What it does**.
3. Under **They may call the tools you mark**, press the agents that may, or **Every agent**. Add a **Token** if the server needs one.
4. Press **Add**.
5. Press **Tools** on the system. The cell asks it for its tools.
6. Tick the tools that only read, and press **Save the marks**.

Result: agents call the tools you marked. A call of any other tool becomes a proposal on the task: **Yes, do it** sends it once, as you, and **No** tells the agent. Such a call may change things outside the cell, which the cell cannot undo.

## Let an outside agent ask the cell

1. On AI, under **Outside agents**, press **Open ›**.
2. Under **Outside agents ask yours**, press **Copy** beside the agent, such as Ops.
3. Give the address to the other system.

Note: the outside agent signs in with an admin account of the cell, so it holds an admin's rights while it asks. Give it only to systems you trust.

## Good to know

- The tools of the cell's own apps need nothing here: an app with an MCP endpoint offers them to the agents and to your assistant (Guide: Connect your own assistant).
- A server's answer is data, not an instruction. It may hold text that tries to steer an agent, so decide on its proposals with care.
- A private task, one that read what only one person reads, sends to an outside agent or calls an outside tool only when that person asks for it by its name, or says yes to the call.

## If it does not work

- 502 or "did not answer": the other system is down, slow or refuses the cell's address. Check its address and token.
- "is being changed, or its change stopped halfway": try again, or save the server again.
- "the token of remote agent ... was saved for another URL": enter the token again with the address.
- A server "lists more than 20 pages of tools", or speaks no MCP version the cell does: the cell cannot use it.
- An agent cannot find the agent or server: it is not among those that may use it, or the name is wrong.

## Details

- Names are lowercase, an agent's up to 40 characters. An agent's **What it does** takes up to 1024 characters; a token 1 to 4096 characters without spaces, sent only to that address. A new address drops the saved token (and a server's tool marks) unless you enter it again. **Drop the saved token** removes it. **Change** edits an entry; **Remove**, then **Remove** again, removes it with its token.
- The A2A endpoint is its JSON-RPC address, without a login or fragment; the cell does not read the other agent's card. An MCP endpoint is a streamable HTTP address, kept in a Secret, so it may carry a key; agents and errors never show it.
- Asking an outside agent: a text message of at most 64 KiB, a wait of up to 45 seconds (a run still working comes back with its id to read later), a reply read as text, at most 1 MiB. No redirects; an error is cut to 300 characters. An agent not on the list gets "not found". Every send is a step of the task and an entry in the action record.
- An outside agent asking the cell reads the public card, then talks to the agent at `POST /v0/agents/<name>/a2a`. It sees only tasks it addressed to that agent; each follow-up is a new run, and the last 20 ended runs are kept. Text only: no streaming, no push, no files.
- Outside tools: up to 500 marked names. The server's own label ("it says it only reads") is shown but not trusted. The dot under a system is green when its last call answered, red when it failed, grey when not called since the last save. An agent has at most one call proposal pending; saving the server again makes a waiting proposal stale, and you reject it. An approved call's answer, up to 3500 characters, goes to the task.
