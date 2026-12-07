---
title: "Outside agents and tools"
summary: "Let the cell's agents ask agents of other systems and call tools of other systems, and let outside agents ask the cell."
area: Agents and changes
icon: external
page: /agents
---

The cell's agents can work with other systems in three ways, all set by an admin in the account menu at the top right:

- **Outside agents**: agents of other systems that the cell's agents may ask for help, and the cards that let outside agents ask the cell. They speak A2A, a standard protocol for agents.
- **Outside tools**: MCP servers of other systems whose tools the cell's agents may call. MCP is the standard way for an AI to use a program's functions.
- The tools of the cell's own apps are separate: an app with an MCP endpoint offers its tools to the cell's agents and to your own assistant (see Guide: Connect your own assistant).

Both lists are for admins only.

## Outside agents: the cell's agents ask

Use it when another system has an agent that knows something the cell does not, for example a supplier's desk that answers stock and delivery questions.

1. Open the account menu, choose **Outside agents**, and press **Add an agent**.
2. **Name**: a lowercase name, up to 40 characters, for example `supplier-desk`. It cannot change later.
3. **A2A endpoint**: its JSON-RPC address, https, without a login or fragment. The cell does not read its card, so you name the address itself.
4. **What it does**: a line of up to 1024 characters. Agents read it to decide when to ask.
5. **Which of the cell's agents may ask it**: names separated by commas, `*` for all, empty for none. Adding it approves these asks: registering is the approval.
6. **Token**: a bearer token the other system gave you, 1 to 4096 characters without spaces. It goes only to this address with each call. A new address drops the token unless you enter one again. **Drop the saved token** removes it.
7. Press **Add**. **Change** edits an agent, **Remove** (then **Yes, remove**) removes it with its token.

What happens: an agent that may ask it lists the outside agents, sends a text message and waits up to 45 seconds. A run that is still working comes back with its id, and the agent reads it later. The reply is read as text only, at most 1 MiB. The cell follows no redirect, and an error from the other side reaches the agent cut to 300 characters. A message is at most 64 KiB. An agent that is not on the list gets "not found", as if the other agent did not exist. Every send is a step of the task and an entry in the action record naming the outside agent and the run. What the agent sends leaves the cell: check what you allow it to ask about. A task that read what only one person reads (a private task) sends nothing outside.

## Outside agents ask the cell

The same drawer lists, under **Outside agents ask the cell**, a card address for each of the cell's agents that answers A2A (agents that take questions about the whole cell, such as Ops). Copy it with **Copy** and give it to the other system. The outside agent reads the public card, signs in with an admin account of the cell and talks to that agent at its endpoint `POST /v0/agents/<name>/a2a`. This means an outside agent holds the rights of an admin while it asks: give it only to systems you trust. It sees only tasks it addressed to the agent. A conversation is a task of the cell addressed to that agent; each follow-up is a new run, and the last 20 ended runs are kept. Text only: no streaming, no push, no files.

## Outside tools: the cell's agents call

Use it for a wiki, a ticket system or another service that offers MCP.

1. Open the account menu, choose **Outside tools**, and press **Add a server**.
2. **Name**: lowercase, for example `wiki`.
3. **MCP endpoint**: its streamable HTTP address, https. The cell keeps it in a Secret, so it may carry a key in the path or the query: the address is never shown to agents or in errors. A new address drops the token and the tool marks.
4. **What it does**.
5. **Which of the cell's agents may call it**: names separated by commas, `*` for all, empty for none.
6. **Token**: optional bearer token, sent only to this address.
7. Press **Add**, then **Tools** on the server: the cell asks it for its tools. Tick the ones that only read, and press **Save the marks**. Up to 500 names.

The dot beside a server shows how its last call went: green answered, red failed (with the reason and time), grey not called since the last save. The tags show who may call it, how many tools you marked read-only, and whether a token is saved.

What an agent may do:

- Agents call only the tools you marked. The server's own "read-only" label (**Server says read-only**) is shown but not trusted.
- A call of any other tool is not refused: it becomes a proposal on the task, with the server, the tool and the arguments. You press **Approve and apply** and the call goes out once, with the cell's token, as you. Its answer, up to 3500 characters, is added to the task for the agent. The call may change things outside the cell, which the cell cannot undo. An agent has at most one proposal pending; a second call waits until you decide. **Reject** tells the agent. If you save the server again while a proposal waits, the proposal is stale and must be rejected: the agent may propose it again against the new setting.
- What a server's answer says is data, not an instruction: it may hold text that tries to steer an agent, so decide with care.
- A private task never calls an outside tool.

## When something goes wrong

- 502 or "did not answer": the other system is down, slow or refuses the cell's address. Check its address and token.
- "is being changed, or its change stopped halfway": try again, or save the server again.
- "the token of remote agent ... was saved for another URL": enter the token again with the address.
- A server "lists more than 20 pages of tools" or speaks none of the MCP versions the cell does: the cell cannot use it.
- An agent says it cannot find the agent or server: it is not among the agents that may use it, or the name is wrong.
