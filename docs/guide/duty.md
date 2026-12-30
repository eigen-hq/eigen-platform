> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Let your own assistant do the agents' work

The AI subscription you already have is enough: your assistant comes by on a plan and does what waits for the cell's agents.

The agents need an AI to think with. If you pay for an assistant such as Claude by the month, that one can do their work: it comes by every hour or every morning, takes what waits, finds the cause, repairs what can be undone and tells you what needs you. You need no key and pay nothing extra.

Before you start: you need an admin role, and an assistant that can repeat a task by itself and use its connectors while it does.

## Set it up

1. Open AI, `https://console.cell.example.com/ai`, and press **Use my own assistant**. The first setup of a cell offers the same as **Your own assistant**.
2. Connect your assistant to the cell, if it is not yet ([Connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md)).
3. Copy the text under **Give it this as a task that repeats** and make a scheduled task of it in your assistant. Every hour is best, every morning is enough.
4. Allow it to use the cell's tools without asking you each time. Otherwise it waits for you at every step.

In Claude, on the web or in the desktop app (all paid plans):

1. Choose "Scheduled" in the sidebar, or open `https://claude.ai/scheduled-task`, then "New task" and "Set up manually".
2. Give it a name, paste the text, choose "Auto" as the approval mode and how often it runs. Leave the folder empty, so it runs while your computer is off.
3. If a tool of the cell is set to "Always ask" in your connectors, allow it there.

On an Enterprise plan an owner switches scheduled tasks on first.

Result: the page says how often your assistant comes by, when it was last here and how much it did. To see it work at once, tell it in a chat: "Look after our IT."

## What to expect

- It works by the rules of your agents: the same tools, the same rights, everything recorded. What needs a person's approval waits for you, as always.
- It gets what the platform noticed, what you asked yourself and requests for software. What colleagues ask an agent never goes to it.
- For answers in the console, for you and for everyone, the cell needs an AI of its own ([Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)). Once it has one, the agents work with that, and your assistant only takes what they leave.
- What it reads while it works goes to its provider, as in your other chats with it.
- A visit uses up some of your plan. One with nothing to do is short.

## If it does not work

- It stays away: after three days, or after twice its usual pause when that is longer, you get a mail, and AI says so. Look whether its task still runs and whether it is still connected. Until then updates, backups and checks go on, and warnings reach you without an agent having looked first.
- It asks you at every step: the approval mode of its task, or of the cell's tools, is set to ask.
- It says that nothing waits: then all is done. The platform sees to most things without any AI.
- You want to stop: end the task in your assistant, then press **Do not wait for it any more** on AI.

## Details

- `takeWork` hands over the next piece of work with the agent's instructions; `doWork` makes one step with that agent's tools until it is done. `getDuty` says who comes by and what waits, `endDuty` forgets it.
- One assistant is on duty at a time: the one that came last. The log names the agent and whose assistant worked for it.
- Work it left halfway for 45 minutes goes to the next visit, which reads what was done so far.
- While somebody is on duty, a warning waits for the next visit, a day at most, before it is mailed. Where data is at risk it waits an hour, as always.
