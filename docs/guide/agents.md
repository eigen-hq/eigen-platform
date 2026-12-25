---
title: "Ask the agents"
summary: "Ask the agents in your own words, watch them work, answer their questions, find an earlier conversation and stop a task."
area: Agents and changes
order: 1
icon: agents
page: /agents
---

The cell's agents do the IT work no rule covers: they find out why an app fails, answer questions about the cell, set up mail, models and backups with you, and install apps. Ask them in your own words, as you would ask a colleague. You do not have to judge the technical side: they look into problems by themselves, do what can be undone, and where they need your yes they tell you what they recommend and why. Once a week they look after everything unasked and write you a letter (Guide: Read the agent's letter).

Before you start: this page is for admins, whose agents work on the whole cell. Everyone else asks in the same corner about what is theirs (Guide: Get help from the agent). The agents need a model (Guide: Choose the AI models).

## Ask

1. Press the agent in the bottom right corner of any page, or open Agents, `https://console.{{domain}}/agents`, and write in **Something for the agents?** at its foot: the answer shows right there. To ask about one app, use the ask box on that app's page; to ask about a machine, a person, a database, a backup or a finding, open it first.
2. Write what you want, for example "why is the wiki slow?" or "set up backups to my Hetzner bucket". Or press the microphone and speak.
3. Optional: add files: drop them on the box, paste a picture, or press the sliders in the box and **Add a file**.
4. Press Enter or the arrow to send it.

Result: you watch what the agent does, one line per step in plain words, such as "Looking at the backups of Nextcloud". Then it answers in a few sentences, right there. Your words stay on the right, the answer on the left, as in a chat. **Stop** ends its work at any time, and you can write to it while it works: it reads that before its next step. You can also close the box and do something else: the agent says when it has the answer, and a press on that opens the conversation.

Under the answer stand two or three things you may want next. One press sends it.

Tip: the sliders in the box set how hard it works: **Quick**, **Normal** (the default) or **Thorough**. More effort takes longer and costs more (Guide: Set budgets for AI).

## Answer the agent

1. Before you let it change something, read **I took it as:**. If that is wrong, press **Not quite?** and say what you meant. Under any other answer it is in **How I got there**.
2. To go ahead, press **Go with this** on an option. An option that changes something asks right there: **Yes, do it** or **No**, and **Details** opens the change (Guide: Decide what waits for you). You can also just write "yes" or "do it": it is carried out, also what deletes something for good. For that, say "yes" or "delete it"; an "ok" is not enough, so the agent asks you once more right there, and then a plain "yes" does it. A yes with a condition ("yes, but only tomorrow") goes to the agent, and nothing happens yet.
3. To ask more, write in the box below the answer. The same agent goes on with everything it found.
4. Say whether it helped with the thumbs under the answer. After thumbs down, write what was off: **Try again with this** hands it to the agent right away, **Only note it** keeps it with the answer.

When the agent needs a fact only you have, it asks in the conversation, and as a card on Start too. Answer in the box, or press one of its quick choices; the first is its guess. Where it weighs several options, it marks one **My pick**.

## Act on what the answer shows

Under its answer the agent shows the things it is about as cards, the same parts as on the console's pages: a person, who opens an app, an app's backups, a database, an update, the changes since a time. Each card reads them as they are now, with your rights, so an old answer never shows an old state, and a card you may not see stays away.

1. Do the step right on the card, as on its page: **Give access** to a person or a group, **Bring back** an app or a database to a backup or an hour, **Undo** a change, **Lock** or **Unlock** an account, **Send link** for a new password, **Update now** or **Postpone** an update, **Set up** an app from the catalog, or a new budget with **Apply**.
2. To see more, press the card's head: it opens the page the card comes from.

Result: the card says what changed, or that the step waits for a yes under Changes. A lock or a new password for an admin, a manager or an auditor asks once more first. Only admins see the buttons; everyone else reads.

## Find an earlier conversation

Every conversation has a number, such as `ask-62xcn`. It stands above the conversation, next to what it is about and how it stands. A press copies it, so a colleague can find the same conversation.

1. Open the agent in the corner. Under **Go on with** are the last ones that still matter: what asks you, what it works on, what it answered last.
2. For all of them, press **Earlier conversations** at the top, and search by a word or the number. The search at the top of the console finds them too.
3. Press one and write on. The agent remembers everything that was said.
4. One from longer ago: press **Look further back** under the list, as often as you need.

A conversation that ended more than a month ago is there to read, with every step and what it changed, but it no longer goes on: press **Start a new conversation** under it and say what it is about. A year after its last word it is deleted.

To start with something new, press **New conversation**. To see it with every step, press **Open as a page**.

## Hand over a whole job

Ops does the work of running the company's people and apps, not only answers about it. Ask the agent in the corner for the whole job, for example:

- "Set up the departments Sales, Support and Finance. Sales gets the CRM and the invoice app, Finance the accounting app."
- "Anna moves from Sales to Finance."
- "Make Anna a member of the editors group in Nextcloud."

1. Ask, as above. Ops reads who is in which group, who may open which app, and what each app lets the platform do inside it.
2. When you named every app, group and person in it, Ops does the whole job at once and says how each step went. When Ops had to add something, or a step deletes, it answers with one card, **Carry out a plan**: every step in order, each in plain words, such as "Create Finance as a department" or "Open crm to Finance (now: Sales)".
3. On the card, read the steps. To go ahead, press **Yes, apply it**. To change it, reply in your own words ("Finance should not get the CRM"), and Ops proposes a new plan. **No** drops it.

Result: the steps run in order, as you. Groups and people change at once. Who may open an app, and a step inside an app, become changes on Changes that run a moment later, with a backup first where the app keeps data. The agent hears how each step went and answers with what is done.

If a step fails, the plan stops there: the steps before it stay done, the rest did not run. The agent says which step failed and why, and proposes a plan for what is left.

A password never goes through a plan: the agent gives you a link where only you enter or read it. Removing a person waits for your yes, in a card of its own. A plan does remove a group when you ask: "Remove the group Sales, we dissolved it." The step says in plain words who loses which app, and the plan waits for your yes (Guide: Sort people into groups). An invite goes only by mail; without mail, invite the person yourself, which shows their one-time password once.

## Do what only you can do

Some things no agent reaches: a record at your domain provider, a port on the office router, a key from another service. The agent leaves those as a to-do as a card on Start and on its task, with why it matters and who can do it.

1. Follow the steps on the card. Each value has a copy button.
2. Press **I did this**.

Result: the agent checks it, closes the to-do and goes on with the task. If something is still missing, the to-do stays and says what. If you do not press anything, the agent looks by itself after a day, then less and less often. To leave it out, press **We will not do this**: the agent goes on without it.

## Give an agent a right it lacks

In your own conversation an agent reaches what you reach. When it lacks a right in work the platform gave it, such as reading another app's logs while it works on one app, or a tool an admin did not give it, it asks. The request is as a card on Start and on its task: what it wants to do, why, and the right it lacks.

1. Press **Yes, for this** to allow it until the task ends, **Always** to allow it in every task, or **No**.

Result: the task goes on by itself after any answer. With the right, the agent does what it asked for; a change that needs your approval still waits for it. After a no, it goes on without and says what that means.

To take back a right given for a task, press **Take back** on the task. One given with **Always** is taken back on Agents (Guide: Control what the agents may do).

## Stop a task

1. On the task, press **Stop**.

Result: the task ends at once. A change it proposed stays under Changes, and an approved change runs to its end. You can still reply, and the agent goes on.

## Good to know

- Agents act only through the platform, with an account of their own and its rights. They never see a password or a key: do not type one into the box. When a setting needs one, you enter it in the agent's proposal.
- A change the platform can undo applies by itself, and what you ask for happens without a second yes; the rest waits for you (Guide: How changes happen).
- Every ask is a task on Agents. What they work on now stands on their cards; under **Their work** the rest lies on shelves by what it was for (an app, questions, new apps), and each task a dot there (amber when it was not finished), and **Find a task** searches all of it; **Look further back** brings what ended more than a month ago. One that ended badly says **Could not finish** or **Stopped**; one that waits for you says **Asks you** or **Needs you** and also shows at the top of the page.
- **How it went** shows the last 30 days: how many tasks helped, what the agents were used for (questions, finding causes, new apps, what staff ask for, alarms), what each of these cost, and under **What did not help** each task that failed or whose answer someone rated down, with the reason. Press one to open it and reply. Tasks under way or stopped do not count, nor does one whose person has no active account any more. A price that is missing is named there (Guide: Set budgets for AI). Your own assistant and the agents read the same with `getAIReport`. An app that takes the agents' traces is named there too, for whoever wants every answer step by step.
- A task opens as its story: what the agent understood, where it looked, its plan, what it did and the proof that it helped, then the whole conversation, where you answer.
- The microphone and **Read aloud** on a finished task need the models in the cell (Guide: Run open models in the cell).

## If it does not work

- **Waiting for an agent**: no model provider works (Guide: Choose the AI models), the agent is paused, its budget is reached, or every agent that takes this kind of task is full (**Tasks at once**). See Guide: Control what the agents may do.
- "Waits for the AI provider", with a time: the provider did not answer in the middle of the work. You need to do nothing: the agent tries again at that time and goes on where it was, for up to a day. **Try now** has it try at once. When it waits for a new key, for credit or for another model, only a person can help: **See what to do** leads there.
- **Could not finish**: the page says why, such as an ended budget, no steps left, a stop, or a provider that did not answer for a day. Reply to go on, or ask again. What the platform asked for by itself, such as why an app is down, the agent looks into again an hour later, at most twice, as long as the problem is there.
- The reply box says the agent cannot go on: it is gone, paused or no longer takes this kind of task. Ask again in a new task.
- An answer you do not believe: press **How I got there** for what it checked (each cause Confirmed, Suspected or Ruled out), or **Show for technicians** for every step it took.
- Nothing happens after you approve: open the change on Changes for its steps and checks.
- You hear nothing, or the microphone does not write: check that the browser may use the microphone or sound.

## Details

- An ask is about what you have open: the box in the corner says so above your words, for example "About anna", and the agent reads that item before it starts, instead of guessing it from the question. Press the cross on it to start without one. Either way you can ask for anything in the same conversation: the agent reaches what you reach, every app, person, machine and setting, your own apps and your assistant too. Someone else's own app it changes only when you name it. The task links back to the item.
- The ask box at the end of an app's page asks about that app: Ops then reads its state, containers, logs and changes, and answers right there. Questions take up to 4000 characters; Enter sends, Shift+Enter makes a new line.
- Effort: **Quick** makes only the steps the answer needs and says what it left out, **Normal** lets the agent judge how much to check, **Thorough** looks for a second piece of evidence for a cause. None of them is a limit: a task takes as long as it needs. An agent that repeats the same step without learning anything new is told so, and stops after the eighth time. A reply keeps the task's effort.
- **Model for this task**, in the options, shows once the cell has more than one model. **Usual model** is the agent's own model, else the cell's. **Fast model, for short work** answers sooner and costs less; take it for a lookup, not to find a cause.
- Files: at most 4 per message, 5 MB each: PNG, JPEG, GIF, WebP, PDF, and UTF-8 text up to 32 KB. An app as a .zip or .tar.gz may have 20 MB: attach it and say "install this" and who it is for. That is your yes: the agent goes on by itself and tells you when it runs, and asks only when the app would get more than you asked for. A task takes at most 20 files and 10 MB, archives 40 MB. A file no task names is dropped after a day, any file after 30 days; the cell's files hold 256 MB in all. The open model in the cell cannot read images or PDFs.
- The microphone records up to five minutes; the recording stays in the cell and is not kept. **Read aloud** reads up to 5000 characters.
- Under an answer, **How I got there** shows each cause Confirmed, Suspected or Ruled out with the line it rests on, what works and what it did not check; **Show for technicians** shows every platform call in order and everything the model was given. People who chose technical detail under Settings see both open. Numbers such as a change's risk come from the platform, never from the model.
- A message sent while the agent works waits in a queue, at most 8, and goes in before its next step. A task can go on for days and through many replies: when the conversation gets longer than the model can hold, the agent sums it up for itself and goes on from there. What you wrote stays word for word, and the whole conversation stays readable.
- When the platform found a problem by itself and it is gone again, it takes back within minutes what the agent proposed for it: a change that waits, a setting, a question, a to-do or a right. Nothing of it is carried out. The task and the change log keep it with the reason. It knows this for warnings of the health checks, for an app that has been healthy for an hour, for a failed version once a newer one went in, and for a build that failed once a later one of the same app runs. What you asked for or wrote in yourself stays until you decide. Only a proposal for an app that is no longer in the cell ends in any case, since nobody could carry it out.
- A to-do never asks for a password or a key and holds no link to another site. At most 3 wait in a task, and stopping the task closes them. Apps and assistants read them with `listTodos`.
- A plan holds up to 50 steps. Each says what should be true, so a step that is true already changes nothing. Inside an app, Ops finds out by itself how a job is done: from its notes of the app, the app's own tools, its docs and the help of its command line program, which it reads at once (`readAppHelp`). Apps need nothing written for the platform first. A command you asked for runs at once; one Ops came up with waits for you, alone or in a plan: you see exactly what runs and what Ops expects it to do, and the platform backs the app up first and puts the backup back if the app is not healthy a minute after it. Ops keeps what it learned as a note of the app, which you can correct under the app's notes. When you approve such a command, you may tick **From now on, let this command run in** the app **without asking**. It then shows the command word by word: every word stays exactly as it is unless you press it, which lets that word differ next time (it reads **any**). For "add anna to editors" press anna, and Ops may add other people to editors by itself, never to another group. Below the words you read what you agree to before you approve: which words may differ, and that such commands only read or add and run without a backup, or that each run backs the app up first. The app's page lists these under **What agents do here without asking** (open **Show for technicians**); **Take back** makes them wait for you again. Only an admin can give such a rule. A person has a Nextcloud account once they signed in to it.
- An agent asks only for a call the platform refused it, at most 2 requests at a time and 10 in a task, and not again after a no. The platform works out which right is missing; the agent writes only what it wants to do and why. A right about another app also lets it read that app. Only admins answer, in the console or through their assistant; no app does. Nobody can give an agent more than the person who gave it the task may do. Who gave which right is in the audit log.
- On a task shown as "Part of" another, the parent's agent answers its questions, and a question for you shows on the parent. A private conversation with somebody else, where the agent read their mail or files, shows only that it is there and whether it is done; what it says and the answering are theirs, until they pass it on.
- After **Stop**, later calls of the agent are refused, a call already being served finishes, and the answer the model was writing still costs its tokens.
- The operator opens a task by itself when an app needs attention, for each incident of the cell's health and for each warning. Overview lists what came of them for a day, or as long as the warning lasts. Agents answer how-to questions from this guide.
