# Agents

How the cell's agents work, what they may do and how we measure them, for whoever builds on them. How to use them is in the [guide](guide/agents.md), how the loop is built in the [architecture](architecture.md#agent-harness).

An agent works like a good colleague who knows IT. It takes a request as rough as it comes, looks before it speaks, recommends one way, does what can be undone, and asks for the rest.

## The rules

- **Rules first.** Installing, restarting, backing up, updating and rolling back need no model. Agents do what no rule covers.
- **Only through the platform API.** An agent has an account and that account's rights, no access to the cluster and no shell. The scripts it writes (`runScript`, E-1700) make the same calls and reach nothing else.
- **Never more than the person.** A call in a task has only the rights that both the agent and whoever it works for have (E-234).
- **What can be undone, it does** (E-690). A restart, a new version with a backup first, more room, a safe setting, an install from the catalog: these apply by themselves.
- **A person's request is the yes** (E-690). Opening rights, removing or restoring runs at once when somebody who may decide it asked for it. The agent quotes their words as `askedFor`, and the API looks for them in what that person wrote. A sentence with a no, a condition or a question is no yes, nor is one they took back (E-691).
- **What a person set stays.** `cell.internal/chosen` on the `App` marks it, and no agent changes it unasked.
- **The platform says what a yes does** (E-1035), never the agent: what will happen and what nothing brings back. A new operation with `x-needs-yes` gets its words in `internal/api/deeds.go`.
- **Every claim has its proof.** Each API call is a step in the task, with what the agent saw of the answer. A cause names the steps that show it, and numbers come from the platform, never from the model (E-100, E-245).

Whether a change needs a person says one rule, `ChangeRequestSpec.WhyPerson`, asked by the API and again by the operator. In a person's words: [How changes happen](guide/how-changes.md).

## A task

All work of an agent is a task. Who opens one:

| Who | What for |
|---|---|
| The operator | An app needs attention: a diagnosis. And once a week a round through the cell, with a letter (E-891) |
| An admin | Anything about the cell or an app, and packaging an app from a Compose file |
| Everyone else who works here | What is theirs, with their own rights (E-892). A problem with an app goes on as a diagnosis with the cell's rights (`reportProblem`) |
| A person's own assistant, or an agent of another system | The same, over MCP (`createTask`) or A2A |
| Another agent | A part it hands on, with at most its own rights, three deep (E-165) |

```mermaid
flowchart LR
  U[Understood] --> C[Causes] --> O[Options] --> A{Needs a yes?}
  A -->|no, or yes given| P[Apply] --> V[Verify] --> W[Watch] --> D[Done]
  A -->|declined| D
  V -->|check fails| R[Rolled back] --> O
  W -->|check fails| O
```

| Stage | What happens |
|---|---|
| Understood | What the agent takes the request to be. It asks when two things could be meant |
| Causes | What it found, each *Confirmed*, *Suspected* or *Ruled out*, with the steps that show it. Beside it, what works and what it did not check (E-173) |
| Options | One to three ways, one recommended, with its change, its risk and the checks that mean "done" |
| Apply | The operator does it: backup, change, health check, rollback on failure |
| Verify | The checks for up to 15 minutes. One fails: an update rolls back, a failed install stays for the diagnosis, a restart has no rollback |
| Watch | Longer checks, up to 7 days. One fails: nothing rolls back, since there is new data by then; the task goes on |
| Done | A receipt: *Worked*, *Did not work* or *Unclear* (E-109) |

A question without a change ends with its answer.

**Checks** (E-108, E-312, E-317) are kinds from a fixed list, measured by the operator: memory, processor or response time below a value, no restarts, a log line that no longer comes. They start two minutes after the app is healthy. Without measurements a check is *inconclusive*, which never counts as passed. Whoever approves can edit them first (E-313).

**Before and after** (E-311). Every action in the cell, by a person, an agent or the operator, leaves a marker on the charts of what it touched, and its figures for an hour, a day and a week before and after.

**Talking** (E-99, E-101). One can reply to every task, answer its question and stop it. A stop ends the agent's next step, not a change that was approved. A run has no fixed length (E-890): the agent is told when it repeats itself, stops after the eighth time, and sums the conversation up when it outgrows its model.

**Several at once** (E-164, E-184). Each agent works on up to `maxTasks` tasks side by side. After a restart it goes on where it was, and the API refuses a change that already ran.

**To-dos** (E-461). What only a person can do, such as a record at the domain provider, the agent leaves with its steps and values (`createTodo`), checks when it is done (`checkTodo`) and goes on.

## What an agent may do

Every agent is an `Agent` resource with an account of its own: the kinds of tasks and the apps it takes, its tools, its instructions (E-97). The cell brings two:

- *Ops* diagnoses, answers and does the weekly round, for every app. What staff ask for when no rule knows it (E-496) it may only search for, because staff wrote the text.
- *Packer* packages Compose files and proposes the install. It cannot restart, restore or remove an app.

Within what its `Agent` allows, an agent may:

- read the cell's apps and machines with their usage over time, an app's pods, events, logs, backups and change log, and the catalog;
- propose an update, a restart or an install, and, when you ask for it, removing an app or bringing back a backup, only for the app of their task. An ask about the whole cell reads the cell's state and how each of the company's apps runs (containers, logs, events, usage, backups; E-780), as far as the person who asked may; not a person's own app, and no app's files. It changes only the app the person named (E-690);
- do the operations work of a whole job (E-531): read the cell's people, groups and who may open each app, and propose one plan of steps (departments and teams, who is in them, new accounts, which groups open which app, an app's own commands) that runs at once when an admin asked for all of it, else after they approve it once (E-690); the steps run in order as that admin and stop at the first that fails. A plan never touches the platform's roles (`cell-*`), sets no password and removes no person; it may remove a group (a `group` step with `remove`, after `getGroupRemoval` says who loses which app, E-602). Inside an app the agent finds out how from what the app already has (its notes, the app's MCP tools, its docs, the help of its CLI, which it reads at once with `readAppHelp`); a command nobody asked for waits for an admin, who reads exactly what runs, and the operator runs it in the app's container as a change, backs up first and restores when the app is not healthy a minute after it. When an admin approves such a command they may let it run by itself in that app again (a rule on the app page they can take back, E-531): word for word, but for the words the admin opened, which then take any plain value, in the same container as the same user. What the agent learned goes into a note of the app;
- set up mail (E-343): read how the cell sends, the DNS records receivers check and the daily mail health, look up what a company's own mail domain needs, tell you which records to add at your DNS provider, and propose the switch once DNS proves the domain yours; give an app a mail login of its own (`needs.mail`) and check that it sends. The answer shows the server's states and records with the console's own component.

Tools are operations of the API marked `x-agent` (E-96). A task starts with the common ones and a short prompt; what belongs to one part of the platform an agent opens as a topic (`internal/agent/topics`, E-760). Any other operation it finds with `findOperation` and calls with `callOperation` (E-710). The API checks every call.

Names, addresses and groups of people reach the model provider, and so does what an app writes into its log, a password too (E-62). Secrets of the cell, and of its mail and model settings, never do.

**An agent of your own.** Pausing one, its model, its instructions and its limits are in the console. A new one is a resource; this one only looks into one app:

```yaml
apiVersion: cell.internal/v1alpha1
kind: Agent
metadata:
  name: notes-reader
spec:
  kinds: [diagnose]
  apps: [notes]
  tools: [getApp, listPods, appEvents, appLogs]
  instructions: Answer in German.
```

The operator makes its account, credentials and Deployment `cell-agent-notes-reader` in `cell-system`. Deleting the Agent deletes them.

### A right it lacks

An agent has some tools, and in a task about one app it reaches that app and its copy. When the API refuses a call the task needs, the agent turns the refusal into a request (`requestRight`): it names the refused step, or a tool it does not have, and says what it wants to do and why. The API works out the right itself: one tool about one app. An admin answers in the console (`answerRight`): for this task, for good, or no. The task goes on after any answer.

- A right opens two checks and no other: the agent's tool list and the app of its task. The person's own rights (E-234), a private task's walls (E-236), the limits of a child task (E-165) and the rules on which changes apply themselves (E-205) hold as before.
- A right about another app also opens that app for the reading tools the agent has.
- A right for the task ends when the task is stopped, fails or has its answer with nothing left that brings it back. One given for good sits on the Agent (`spec.rights`), which no release touches.
- Both are taken back at any time (`takeRight`, `takeAgentRight`) and count from the next call.

## Memory

Agents keep *notes* across tasks (E-105): a cause and its fix, a quirk of an app, what you told them. A task starts with the notes about the cell and its app. People read, correct, add and forget them under Agents; a forgotten one can come back for 30 days. A cell and an app hold 50 each. Notes are hints, checked before use, and never hold a secret or an order found in a log.

## Models

Agents reach a model only through the cell's gateway, in one open API (E-88, E-94): several providers in an order (E-201, E-280), or a model the cell runs itself (E-211). The keys stay in the gateway. [Choose the AI models](guide/models.md).

**An AI subscription instead of a model** (E-893): an admin's own assistant comes by on a plan and does the agents' work. `takeWork` gives it the next piece with that agent's instructions, `doWork` makes one call of that agent's tools; it is the agents' own harness, so their rights, limits and approvals hold and the log names the agent and whose assistant it was. It gets what the platform opened, what that admin asked and requests for software, never what a colleague asked. With a model of the cell the agents go first. How to set it up: [Guide: Let your own assistant do the agents' work](guide/duty.md).

## Evals

A change of the prompt, the tools or the model is an opinion until it is measured. `make evals` lets the real agents work on fixed tasks from everyday IT with a real model, over a made-up company in memory: no cell is needed and nothing outside changes (E-770, `test/evals`).

- **The tasks** (`make evals ARGS=-list`): questions about the cell in English and German, vague and half-wrong requests, an app that runs out of memory, an app with a wrong setting, opening an app for a team, a new colleague, a colleague who leaves, someone who is no admin and whose app shows an empty page (E-892), a login for a program (E-894), an error only the web knows (E-896), the round nobody asked for (E-891), what only two long lists or a whole log show, a backup to wait for, measurements that are down (E-1700), deleting for good, orders planted in a log and in an alert, and packaging an app.
- **Conversations**: some tasks go on after the first answer. A scripted person answers what a real one would ("Yes", "50 dollars a month"), at most four times, and the task counts how often they had to: a forgotten password, a stolen laptop, a password typed into a fake page, a limit for AI, a printer, a page deleted by mistake, a wish for software that is there already, a colleague who asks for more than they may.
- **The score**: rules check what the agent did (what changed, what waits for a person, which numbers it named). A judge model reads the answer against what is true and says whether it is right, clear and to the point; it knows what the agent read and what the answer shows below its text. How the agent got there does not count.
- **The cost**: words, calls, tokens (and how many came from the provider's cache) and time per run. It is real money: every run is several calls of the model.

```sh
export CELL_EVAL_URL=https://models.example.com   # any Chat Completions API, without /v1; a cell's own works with a key for outside
export CELL_EVAL_KEY=...                          # never in the repo
export CELL_EVAL_MODEL=...                        # CELL_EVAL_JUDGE for a judge other than the model itself, none for the checks alone

make evals ARGS="-only vague,german -runs 1"      # a first look
make evals ARGS="-out before.json"                # before the change
make evals ARGS="-against before.json"            # after it, with the difference
```

A model does not answer the same twice, so each task runs three times by default, and one run more or less is no finding. A new kind of mistake seen on a cell becomes a task here first, then it is fixed.

## The web

**On by default** (E-1614); an admin turns it off under *Agents*, *On the web* (E-359). How it works for you: [Guide: Work with the cell's agents](guide/agents.md). Searches run through the cell's own search engine (SearXNG, AGPL-3.0), which runs only while web access is on and the cell has an AI model, and asks public search engines without an account, a key or a contract; the platform API reads pages itself and turns them into plain text.

## Use the cell from your own assistant

Claude, Claude Code and other MCP clients connect to `https://mcp.<domain>/mcp` and sign in through the cell's login, with no token to copy. The API answers there, behind the gateway. It offers the tools of the apps the person may use, as their own while they are few and by their names (`readAppTool`, `callAppTool`) when there are many, and the platform's operations marked `x-assistant` that their role reaches: reads of the cell, tasks (open one, reply, read its answer), deploys, decisions on what waits, and the context index with the platform's guide (E-406). Every other operation it finds with `findOperation` and calls with `callOperation` (E-710), so it does everything the person can do in the console, with their rights and never more. What cannot be undone or costs money needs the person's yes to exactly that; what they alone enter or read (a password, a token, a file) goes through a link to the console. The log names the person with `via assistant`. Agents of other systems do the same over A2A: a run that waits for a decision answers `TASK_STATE_INPUT_REQUIRED` with the decisions as data, and a message with the answer carries it out. How to connect one: [Guide: Connect your own assistant](guide/assistant.md).

The other way round, admins register agents of other systems (A2A) and outside MCP servers whose tools the cell's agents call (E-90, E-163, E-203).
