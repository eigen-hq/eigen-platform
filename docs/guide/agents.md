---
title: "Work with the cell's agents"
summary: "Ask the agents in your own words, follow their work, answer their questions and decide what waits for you."
area: Agents and changes
icon: agents
page: /agents
---

The cell's agents do the IT work that no rule covers: they find out why an app fails, answer your questions about the cell, set up mail, models and backups with you, and install apps. They act only through the platform, with an account of their own and only its rights. They have no access to the machines, and they never see a password or a key. Two come with the cell: Ops diagnoses apps and answers asks, the packer packages apps from their Compose files (see Guide: Control what the agents may do).

Rules a rule can solve are not given to an agent: the operator installs, restarts, backs up, updates and rolls back without a model. Agents handle the rest.

## Ask

The ask box is on Overview, `https://console.{{domain}}/`, and on `https://console.{{domain}}/agents`. It asks about the whole cell. The ask box on an app's page asks about that app: Ops then reads its state, pods, logs and changes. A suggestion chip under the box fills it with a sample question; when it is about one app, a chip "About" and the app's name shows in the box, and pressing it asks about the whole cell instead.

1. Write in your own words, or press the microphone (see Guide: Run open models in the cell). At most 4000 characters. Enter sends, Shift+Enter makes a new line.
2. Optionally choose how hard it works and which model (below), and attach files.
3. Press **Hand off**. The box says "Ops is on it" with a **Follow Ops** link to the task.

Only admins ask today, also through their own assistant (see Guide: Connect your own assistant); everyone else asks an admin. The operator also opens a task by itself when an app needs attention, and one about the cell for each incident of its health.

Good questions: "why is the wiki slow?", "which machines are nearly full?", "set up backups to my Hetzner bucket", "how do I invite someone?", "what does the latest Nextcloud change?". For how to use the platform, the agents answer from this guide with the cell's own addresses and name the section; for what the guide does not cover they say so. Do not type keys or passwords into the box: a note under it says so. Agents ask you to enter them in the proposal instead.

## How hard it works

The three bars beside the box set the effort of a new task. A reply keeps the task's effort.

- **Quick**: answers fast, up to 15 steps, checks only what the answer needs and says what it left out.
- **Balanced**: up to 25 steps, checks what the answer rests on.
- **Thorough** (the default): up to 40 steps, thinks longest, looks for a second piece of evidence for a cause and checks each change.

More effort costs more tokens (see Guide: Set budgets for AI) and takes longer.

## Which model

The menu **Model for this task** appears once the cell has more than one model to offer. **Usual model** means the agent's own model, else the cell's. Another choice runs this one task on `provider/model` or on a model the cell runs. While a budget bounds agents, the chosen model needs a price or the ask is refused (see Guide: Set budgets for AI). An agent that has a model of its own (set by an admin under Agents, **Edit**) uses it for tasks that do not ask for another.

## Files

Press the paper clip, paste an image, or drop files on the box. At most 4 files go with one message and each is at most 5 MB. Images (PNG, JPEG, GIF, WebP), PDFs and UTF-8 text files work; a text file may be up to 32 KB because the model reads it whole. A task takes at most 20 files and 10 MB in all: start a new task for more. Each uploads at once; a file that fails shows why, and you remove it before sending. A file no task names is dropped after a day, any file after 30 days. The cell's files may hold 256 MB in all. The open model in the cell cannot read images or PDFs.

## Speak and listen

The microphone writes what you say into the box while you speak; edit it before sending. It records up to five minutes. The recording stays in the cell and is not kept. On a finished task, **Read aloud** speaks the answer, **Stop reading** stops it and **Play** resumes (admins only, up to 5000 characters). Both need the models in the cell (see Guide: Run open models in the cell). If you hear nothing, check that the browser may use the microphone or sound.

## Where tasks live

Each ask becomes a task. `https://console.{{domain}}/agents` lists them: **Work board** has the ones running first and then the finished ones, each with its agent, the app, who asked and when, and a tag: **Done**, **Could not finish**, **Stopped** or **Asks you**. The crew above it lists the agents with how many tasks each runs and has done. Memory is at the foot (see Guide: What the agents remember). Open a task to see its page.

## The task page

Top to bottom:

- Who asked, when, and about which app.
- The stages of an answered task: Understood, Causes (or What it found), Options, Approval, Apply, Done. Verify and Watch join when the change has checks.
- While the agent works, its progress: the steps so far, and whether it is thinking or writing.
- The answer: a summary first, then more.
- **Understood as**: the task in one sentence, as the agent read it. **Correct me** starts a reply with it, to fix a misunderstanding.
- Answer blocks: an app's state, a chart or a log excerpt, loaded from the platform with your rights.
- **Options**: the ways forward, the recommended one marked, each with Risk, Effort and **Done when**. **Go with this** chooses an option that has no change yet; an option with a change shows the approval slip (see Guide: Decide what waits for you). Choosing one closes the others.
- A proposed setting or call, if any (below).
- **Depth**, the reply box and a facts column: agent, state, app, who it is part of, times, account and the task name.

An answer with quick choices shows one-click buttons marked **Recommended**; "or write your own below" means you can type another answer.

## Depth

The bar **Depth** sets how much the page shows. It opens at Summary; your pick is kept in this browser.

- **Summary**: the answer, what it understood, options and the reply box.
- **Reasoning**: adds the causes, each Confirmed, Suspected or Ruled out, with the steps that show it ("No evidence named" is shown when none), and the scope: Affected, Healthy and Not checked.
- **Evidence**: adds Every step: each platform call the agent made, with its time, in order. A step number in a claim jumps to it, and **Ask** on a step starts a question about it.
- **Raw**: adds What it was given, and The conversation: every message and tool call with what came back, as the agent received it, with the model's own words.

Numbers such as a change's risk come from the platform, never from the model. **Ask about this** on a claim starts a reply about it.

## Talk back

Reply on any task below its answer, also one the agent could not finish. The same agent goes on from the conversation with everything it found. An agent that is gone, paused or no longer takes the kind of task cannot go on: the box says why, and you ask again in a new task.

- While the agent works, your message waits in a queue and goes in before its next step ("the agent reads it next"). At most 8 messages wait.
- When it needs a decision or a fact only you have, the task shows **Waiting for your reply** with its question, on Overview and here. The box then says "Answer Ops". It never asks whether to make a change: it proposes it, and you approve or decline.
- A task takes at most 200 steps in a run and 2000 items over all; a very long conversation runs out. Start a new task from its summary then. Each reply is a new run and may take more steps.
- A task whose parent task is another agent's shows "Part of" the parent: the parent's agent answers it, and a question for you shows on the parent. Reply there only to decide in its place.
- Only the person a private task works for can reply to it: it read what only they read.

## Settings and calls the agent proposes

For the backup target, mail, models, model files, or a call of an outside tool, the agent never applies: it proposes. The proposal shows the values and the fields only you can fill: **Approve and apply** enters passwords and keys there, and they go straight to the setting's secret, never to the task or the agent. **Reject** tells the agent; it hears your reason when you reply. You may approve only once the agent has answered or asked ("Decide once the agent has answered"). A call of an outside tool goes out once and may change things outside the cell, which the cell cannot undo.

## Stop

**Stop** on a task that works or waits ends it at once ("Stopped by ..."). Later calls of the agent in that task are refused. A call already being served finishes, and the answer the model was writing still costs its tokens. A change it proposed stays under Changes, and an approved change runs to its end. You can still reply to a stopped task: the agent goes on from the conversation and checks whether a step the stop cut off ran.

## What applies by itself and what waits

Changes the platform can undo apply by themselves when an admin or the platform asked for the task; every other change waits for you. See Guide: Decide what waits for you for the rules, the log and undo.

## The web and other helpers

- The web: off until an admin turns on Web access (see Guide: Let agents look things up on the web).
- Knowledge people shared reaches the agents in scope (see Guide: Share knowledge with people and agents).
- Outside agents and tools (see Guide: Outside agents and tools).
- Tighten or pause an agent: see Guide: Control what the agents may do.

## When something goes wrong

- The task stays at **Waiting for an agent**: no model provider works (see Guide: Choose the AI models), the agent is paused, its budget is reached, or every agent that takes this kind of task has no room (**Tasks at once**).
- **Could not finish**: the page says why. Common reasons: the model provider failed, a budget ended it, it ran out of steps, or you stopped it. Reply to go on, or ask again.
- An answer you do not believe: set **Depth** to Evidence and read the steps, or Raw for everything it was given.
- Nothing happens after you approve: see the change on Changes for its steps and checks.
