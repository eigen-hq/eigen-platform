---
title: "Control what the agents may do"
summary: "See the cell's agents, pause one, make it ask first, change its model, instructions, tasks at once, kinds of work and tools."
area: Agents and changes
icon: shield
page: /agents
---

The crew is the cell's set of agents. Each agent is an account of its own in the cell with only the rights you give it: it reaches the platform only through the platform's API, never the machines, and the API checks every single call against what that agent may do, so a change here counts from the agent's next call. This is the page where you tighten that. Everything is on `https://console.{{domain}}/agents`, under **The crew**. Only admins see the controls.

## The two agents

- **Ops** takes two kinds of work: diagnosing an app that needs attention, and answering what admins ask. It has every tool of the platform that agents may use, for example listing apps and pods, reading logs and events, proposing updates and restarts, backing up and restoring (as proposals when they need a person), setting up mail and models (always as proposals), and searching what people shared.
- **Packer** takes the work of packaging a Compose file or a repository into an app and proposing its install. It has a short list of tools: reading the catalog, installing, the deploy's files and manifest, logs and events, notes, and the web. It cannot restart, restore, remove or update an app.

Each row shows the agent, what it does, how many tasks it runs now and has done, and, in smaller text, its limits: "up to 3 at once", "on `anthropic/claude-sonnet-5-5`" if it has a model of its own, and "asks before updates and restarts" if set. A paused agent shows **Paused**.

## Pause and resume

**Pause** stops an agent: it takes no new task and its running ones wait ("Its tasks wait until it works again"). Nothing is lost. **Resume** lets it work. Use it when an agent misbehaves, when you want to stop spending, or while you fix its settings.

## Edit

**Edit** on an agent opens its settings. **Save** is enabled once something changed.

- **Model**: empty for the cell's model. Or `provider/model` of a provider set under **Models**, such as `anthropic/claude-sonnet-5-5`, or a model the cell runs (`cell-` and its name). It counts from the agent's next model call, also in running tasks. While a budget bounds agents, the model needs a price (see Guide: Set budgets for AI). A provider cannot be changed or removed while an agent uses one of its models.
- **Instructions**: text added to what the agent is told for every task, up to 8192 characters, for example "Answer in German; restarts only after 18:00". It counts from the next task.
- **Tasks at once**: 1 to 20, default 3. More run in parallel and spend faster; the rest queue.
- **Ask first**: tick **Updates** and/or **Restarts** and the agent's changes of that kind wait for a person even where they would apply themselves (see Guide: Decide what waits for you). Configuration, installs, removals and restores always wait, ticked or not.
- **Takes**: the kinds of task it takes: **Diagnose problems**, **Package apps**, **Answer questions**. Unticked, it takes no new task of that kind: one addressed to it is refused, others go to another agent that takes them, or wait.
- **Tools**: one switch for each platform call the agent may use (spelled out as words, such as "list apps" or "restart app"), with a count "N of M on". An unticked tool is not offered to the agent and the API refuses it ("403"). A tool or kind switched off is refused from the next call, also in a running task. A release keeps what you switched off. A tool that a newer release dropped shows no switch but stays off.

The drawer says "Saved" with when each part counts. If it says the agent "changed meanwhile; open it again", another admin saved first: open it again and repeat.

## What an agent can and cannot do

- It acts only on the app its task is about (a task about the whole cell sees the cell). A task about one app lists only that app, and can install only that app.
- It never sees a secret, a password or a key. Settings that need them are proposals you complete (see Guide: Work with the cell's agents).
- What it cannot do at all: people, groups and who may open an app are admin-only, never an agent's tool; making keys and budgets from outside, the order and limits of models, removing a provider, approving or declining a change, stopping or deleting a task. An agent proposes who may open an app as part of an update, and it waits for you.
- It cannot read what a person did not share (see Guide: Share knowledge with people and agents) and cannot open a web page unless Web access is on (see Guide: Let agents look things up on the web).
- Its tools are only calls of the platform API. Whatever you switch off here the API itself refuses, so an agent cannot get around it.

## Agents handing work to agents

An agent can hand part of its task to another agent of the cell (the tool `askAgent`): it makes a task addressed to that agent, with the same app and the same person, and waits for the answer. A child task has no more rights than any agent above it, checked on every call, so narrowing an agent here also stops its children at the next call. At most 3 levels, and one task asks at most 10 children. It may not ask itself or an agent above it, nor a paused agent or one that does not take that kind of task. The child shows as "Part of" its parent. Stopping a task stops every task below it that waits or runs. A child that asks back asks its parent's agent, not you, while the parent runs.

## Agents and the identity

Under Organization the section **Agent accounts** lists each agent's sign-in account (for example `agent-ops`). Agents never sign in at a page; the account lets the cell's own login recognise them, and it is in the audit log as the agent that acted.

## When something goes wrong

- A paused agent's tasks wait: press **Resume**.
- All of an agent's kinds unticked: it takes nothing; tick one.
- An agent says a call is refused (403): the tool is switched off or outside its task's app. Switch it on, or ask for something it may do.
- You switched off a tool Ops needs for most work: its answers then say the call is refused. Switch the tool on again.
