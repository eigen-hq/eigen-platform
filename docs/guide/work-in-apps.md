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
4. Press **Approve and apply**.

Result: the steps run as you. Ops answers with what the app made or changed (numbers, titles), taken from the app's own answer.

Reads run at once, and so do app tools that only add something. Nothing that changes or deletes runs before you approve it. Once Ops has read an app as you, the task is yours alone: only you reply to it, and it sends nothing out of the cell.

## When an app wants a key of yours

Some apps take only keys they make themselves, not the cell's sign-in: Forgejo, Vikunja and BookStack among them. Ops then says so and asks for one, once per app:

1. In the app, make a key in your own settings: an API token, access token or app password, with the rights the jobs need.
2. Ops's card has a field for it: paste the key there and press **Approve and apply**. The key goes to the app only; Ops never sees it.

Result: from then on, agents and your own assistant work in that app as you, with that key. Deleting the key in the app ends it.

## If it does not work

- "No sign-in of ... to act with": the cell keeps your sign-in for the agents from your last message in the task, as long as you stay signed in. Reply to the task, and Ops goes on. A task you opened through your own assistant needs one reply in the console first.
- "... does not take the cell's sign-in": the app wants a key of yours (above).
- "... refused ...'s key": the key was deleted in the app or lacks a right. Make a new one.
- The app refuses a step: you have no right for it in that app. Ask the app's owner, or an admin of the app.
- Ops finds no way in: the app has no tools, no description of its API and no command line Ops can read. Ops says what it tried.

## Details

- Ops finds an operation in the description the app serves of its API (`findAppApi`) or in its docs, and calls it (`callAppApi`). Only GET and HEAD read; any other call, and an app tool that may destroy, is a step of a plan (`runPlan`, step `call` or `tool`) that runs as the person who approves it.
- An app behind the cell's sign-in knows you by it, or by your key once you gave one. Nextcloud takes the cell's sign-in as yours, and makes your account there if you never opened it: that first call takes about half a minute. Other apps with their own sign-in get a token of you meant for that app alone, or your key once you gave one.
- Your own assistant calls the same operations through the cell's MCP address, and its calls run at once: it is yours. It cannot give a key; `listMyAppKeys` lists the apps you gave one for and `removeMyAppKey` drops one.
- Work an app does for another app while nobody is signed in is not covered: there is nobody to act as.
