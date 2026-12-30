> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Control what the agents may do

Pause an agent, make it ask first, or change its model, instructions, kinds of work and tools.

The crew is the cell's set of agents. Each agent has an account of its own with only the rights you give it, and the platform checks every call it makes. Pause an agent, make it ask before it changes anything, or narrow what it may do.

Before you start: you need an admin role. Everything is on Agents, `https://console.cell.example.com/agents`: a card for each agent with its jobs, its week day by day and what it does right now or did last. Press its face to open its room.

Two agents come with the cell. **Ops** finds out why an app needs attention and answers what people ask: admins about the whole cell, everyone else about what is theirs. **Packer** packages a Compose file or a repository into an app and proposes its install; it cannot restart, restore, remove or update an app.

## Pause an agent

Do this when an agent misbehaves, when you want to stop spending, or while you fix its settings.

1. Open the agent's room, and under **How I work** press **Pause**.

Result: its card says **Paused**. It takes no new task, and its running tasks wait. Nothing is lost. Press **Resume** to let it work again.

## Give a right, or take it

On Agents, press **What they may do**: each line is something an agent can do, such as "Restart an app", with a mark for each agent: a tick means by itself, a question mark that it asks you first, a dash not at all. On the left is what an undo restores, on the right what never happens without your yes. **What I may do** in an agent's room says the same with a switch for each.

1. Tap the mark.
2. Pick **By itself**, **Asks you** or **Not at all**.

Result: it counts from the agent's next call, also in running tasks. **Undo** puts it back. **Work inside an app** set to **Asks you** makes the calls you let run by themselves in apps wait for you again, while the rules stay. What an undo cannot restore always waits for you, whatever you pick, and the platform refuses what you took away, so an agent cannot get around it ([How changes happen](https://get.eigen-platform.com/docs/guide/how-changes.md)).

## Change its model, instructions or tools

1. Open the agent's room, and under **How I work** press **Change**.
2. Change the fields you need (below).
3. Press **Save**.

Result: the room says "Saved". A tool or model counts from the agent's next call, also in running tasks.

- **Model**: **Usual**, the cell's model that thinks things through; **Fast**, for short, simple work at a lower price; or **Another model**, such as `anthropic/claude-opus-5-6`. Leave an agent that finds causes or changes things on the usual one.
- **Instructions**: what the agent is told in every task, for example "Answer in German; restarts only after 18:00". Use this for rules that must hold.
- **Tasks at once**: how many tasks it runs in parallel. More run at once and spend faster; the rest queue.
- **Takes**: the kinds of task it takes: **Diagnose problems**, **Package apps**, **Answer questions**, **Sort out what apps did** (what the sensor saw, [An app did something no app should](https://get.eigen-platform.com/docs/guide/sensor.md)), **Look after everything** (its round, [Read the agent's letter](https://get.eigen-platform.com/docs/guide/round.md)).
- **Tools**: one switch for each platform call it may use, such as "restart app". The platform refuses a tool you turn off, so an agent cannot get around it.

## Take back a right you gave

An agent that lacks a right asks for it ([Ask the agents](https://get.eigen-platform.com/docs/guide/agents.md)). What you answered with **Always** it keeps until you take it back.

1. Open the agent's room.
2. Under **Given when it asked**, press **Revoke** next to the right.

Result: the agent's next call is refused, also in a running task.

## Good to know

- In a conversation with you an agent reaches what you reach, and does what you ask for. What the platform started by itself, such as finding out why an app failed, stays with that app, unless you gave it a right to another; only its round looks at all of them ([Read the agent's letter](https://get.eigen-platform.com/docs/guide/round.md)). It never sees a password or a key.
- On an idea of its own, no agent changes people, groups or who may open an app, installs an app or spends money: it recommends that, and you decide.
- An agent reads only what people shared ([Share knowledge with people and agents](https://get.eigen-platform.com/docs/guide/knowledge.md)), and the web only when it is on ([Let agents look things up on the web](https://get.eigen-platform.com/docs/guide/web-access.md)).

## If it does not work

- **Paused**: its tasks wait. Press **Resume**.
- An agent takes no task: every kind under **Takes** is unticked. Tick one.
- An agent says a call is refused (403): the tool is turned off, or outside its task's app. It can ask you for the right; you can also switch the tool on.
- Saving is refused because the agent changed meanwhile: another admin saved first. Open the agent again and repeat your change.

## Details

- Each card shows what the agent does in its own words: what it works on now, asking you, or paused; its tasks per day this week, with the ones it could not finish; and what it learned from your decisions, when there is something to confirm. Its room adds each day's tasks, its model, what it takes, its tools, its instructions and how many tasks it runs at once.
- **Another model** takes `provider/model` of a provider on AI, or a model the cell runs (`cell-` and its name). A provider cannot be changed or removed while an agent uses one of its models.
- **Instructions** take up to 8192 characters and count from the next task. **Tasks at once** is 1 to 20, default 3.
- Access, storage, a new version of an app with data, removals and restores always wait for a person, whatever its mark says.
- An unticked kind under **Takes**: a task addressed to the agent is refused; others go to another agent that takes them, or wait. **Tools** shows "N of M on". A release keeps what you turned off; a tool a newer release dropped shows no switch but stays off.
- A right under **Given when it asked** is one tool for one app, past the switches under **Tools**: the agent keeps it for that app also when you switch the tool off. Take both away to stop it.
- Ops has every tool agents may use. Packer reads the catalog, installs, reads the deploy's files and manifest, logs, events and notes, and the web.
- What no agent may do also includes making keys and budgets from outside, the order and limits of models, and removing a provider. An agent may propose who may open an app as part of an update, and that waits for you.
- An agent can hand part of its task to another agent (`askAgent`): a child task with the same app and person and no more rights than any agent above it, checked on every call. At most 3 levels, and at most 10 children per task. It cannot ask itself, an agent above it, a paused agent or one that does not take that kind of task. A child's question goes to its parent's agent while the parent runs. Stopping a task stops every task below it.
- On Team, the org chart's column **Agents** lists each agent. Its sign-in account is `agent-` and its name, such as `agent-ops`. Agents never sign in at a page; the account is how the audit log names the agent that acted.
