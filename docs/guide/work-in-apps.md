---
title: "Let agents work inside your apps"
summary: "Ask Ops or your own assistant to create, change or delete things inside an app, as you and with your rights there."
area: Agents and changes
order: 9
icon: agents
page: /agents
---

The agents do work inside the cell's apps for you: "create a task in Vikunja for the Mueller offer, due Friday", "close every ticket older than a year in project X", "share the folder Offers with Sales". They work as you, with your rights in that app: they see only what you may see there and do only what you may do. Your own assistant works the same way.

Before you start: only admins ask Ops today (Guide: Ask the agents); everyone else asks their own assistant (Guide: Connect your own assistant). Apps need nothing set up for this.

## Ask

1. Ask Ops on Agents, `https://console.{{domain}}/agents`, in your own words. Name the app.
2. Ops reads first, as you: what is there, and how the app does the job, from its tools, its own API or its command line.
3. Everything that changes or deletes comes as one card, **Carry out a plan**: each step says which call or tool runs in which app, with what.
4. Press **Yes, apply it**.

Result: the steps run as you. Ops answers with what the app made or changed (numbers, titles), taken from the app's own answer.

Reads run at once, and so do app tools that only add something. Nothing that changes or deletes runs before you approve it, unless you let calls like it run by themselves (below). Once Ops has read an app as you, the task is yours alone: only you reply to it, and it sends nothing out of the cell.

## Let a call you approve every week run by itself

When Ops fixes the same thing in an app again and again, such as enabling an account the directory sync locked, you can stop approving it each time. Only admins can.

1. On the plan's card, under the step, tick **From now on, let calls like this run in** the app **without asking**.
2. The call shows part by part. Every part stays exactly as it is unless you press it: a pressed part reads **any** and may differ next time. For "enable jonas" press jonas, and Ops may enable other people by itself, never do anything else.
3. Read the sentence below the parts: which parts may differ. By approving, you vouch that such calls only change what can be changed back in the app.
4. Press **Yes, apply it**.

Result: the plan runs, and from then on a call like it runs at once as the person the task is for. Each one is in the change log under Changes, `https://console.{{domain}}/changes`, with what the app answered, and Ops names it in its answer. The app's page lists the rule under **What agents do here without asking** (open **Show for technicians**); **Take back** makes such calls wait for you again.

Some steps never offer this and say why under the step, as **Asks you each time**: a call that deletes, sends or shares, may move money, may give someone more rights, reaches outside the cell, or names a web address or a mail address, and an app tool the app itself marks as destructive or as reaching outside. These always wait for you. The platform reads this from the call itself and cannot see everything an app does behind it, so tick only calls you know can be changed back.

## When an app wants a key of yours

Some apps take only keys they make themselves, not the cell's sign-in: Forgejo, Vikunja and BookStack among them. Ops then says so and asks for one, once per app:

1. In the app, make a key in your own settings: an API token, access token or app password, with the rights the jobs need.
2. Ops's card has a field for it: paste the key there and press **Yes, apply it**. The key goes to the app only; Ops never sees it.

Result: from then on, agents and your own assistant work in that app as you, with that key. Deleting the key in the app ends it.

## If it does not work

- "No sign-in of ... to act with": the cell keeps your sign-in for the agents from your last message in the task, as long as you stay signed in. Reply to the task, and Ops goes on. A task you opened through your own assistant needs one reply in the console first.
- "... does not take the cell's sign-in": the app wants a key of yours (above).
- "... refused ...'s key": the key was deleted in the app or lacks a right. Make a new one.
- The app refuses a step: you have no right for it in that app. Ask the app's owner, or an admin of the app.
- Ops finds no way in: the app has no tools, no description of its API and no command line Ops can read. Ops says what it tried.

## Details

- Ops finds an operation in the description the app serves of its API (`findAppApi`) or in its docs, and calls it (`callAppApi`). Only GET and HEAD read; any other call, and an app tool that may destroy, is a step of a plan (`runPlan`, step `call` or `tool`) that runs as the person who approves it, unless a rule of the app covers it.
- A rule keeps the call you approved: the same app, the same method and path, the same headers, the same fields in its body, the same tool with the same arguments. A part you opened takes any plain value of the same kind (a word, a name, a whole number), never a path, a link or several words with symbols. A rule runs only in a task for an active admin that was not opened through an assistant, and not while another change of the same task failed, was declined or still runs. Your own assistant gets nothing from these rules: it works as you anyway.
- The change of a call that ran by a rule holds the call itself, never what the app answered beyond its status: that stays in the task. A call that ran by a rule has no backup before it; it is undone in the app, by the opposite call, which Ops proposes when you ask.
- An app behind the cell's sign-in knows you by it, or by your key once you gave one. Nextcloud takes the cell's sign-in as yours, and makes your account there if you never opened it: that first call takes about half a minute. Other apps with their own sign-in get a token of you meant for that app alone, or your key once you gave one.
- Your own assistant calls the same operations through the cell's MCP address, and its calls run at once: it is yours. It cannot give a key; `listMyAppKeys` lists the apps you gave one for and `removeMyAppKey` drops one.
- Work an app does for another app while nobody is signed in is not covered: there is nobody to act as.
