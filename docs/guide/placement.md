---
title: "Choose where an app runs"
summary: "Keep an app in one place, keep sensitive data on machines you trust, and move an app to another machine."
area: Machines and health
icon: server
page: /machines
---

When a cell has more than one machine, the cell picks a machine with room for each app. Most apps need nothing more. You decide only when it matters where an app runs and where its data lies: data that must stay in one country or office, an app with sensitive data that must never sit next to apps people only try out, or an app that should keep working if a machine dies. You say it in your words, with two facts about machines and two choices on an app. The mechanics under it (labels, affinity, volume placement) stay the cell's business.

## The two facts about a machine

Set under Machines, `https://console.{{domain}}/machines`, with **Edit** on a machine (Guide: Machines: add, describe, remove):

- **Site**: a short name for where the machine stands (a country, a city, an office, a hoster). All machines with the same name are one site. A machine without a site belongs to "No site".
- **Trusted**: you own the machine or trust its hoster with sensitive data.

## The two choices on an app

Each app's page has a section **Where it runs**: the cell's sites as lanes with each machine as a tile. A filled tile is a machine the app runs on now; a dashed, faded tile is one its rules rule out; a shield marks a trusted machine and a database mark a machine that holds a copy of the app's data. A sentence says why in words, for example "stays in frankfurt: it runs and keeps its data only on machines there".

The two choices, offered to admins under **Change where it runs**:

- **Runs in**: **Any site** (the default) or one of your sites. The app then runs only on machines of that site, and keeps its data there.
- Sensitive data: only on trusted machines, never beside personal apps. Ticked, the app runs and keeps its data only on trusted machines. A personal app (one person's own app) does not offer it, because personal apps never run on a trusted machine.

Both can be set. For example, "the HR app stays in Germany and on trusted machines": site `germany` and sensitive.

The rules that always hold:

- A personal app never runs on a trusted machine, so a sensitive app never shares a machine with the apps people try out. This holds even for the cell's own server when you mark it trusted.
- An app whose images exist for one processor type (x86_64 or arm64 only) runs only on machines of that type. The sentence says "its images run on arm64 machines only".
- The cell prefers machines you joined over the server for apps; the server keeps the cell's own services.
- A copy of an app (made from a backup) keeps its original's rules and cannot change them.

## Move an app

1. Open the app's page and find **Where it runs**. Press **Change where it runs**.
2. Pick the **Runs in** site and tick the sensitive box if it applies. A line says what would happen: "stays where it is; from now on only machine-1 may take it", or "moves from machine-2 to machine-1, and its data (up to 4 GB) is copied there. It is down for about a minute while it restarts."
3. Press **Ask to move it**. If no ready machine fits, the button is disabled and the page says "No ready machine fits this. Set a machine's site or trust on the Machines page first."
4. The move is a change of the app, so it waits under Changes, `https://console.{{domain}}/changes`, until an admin (or, for an app open only to their departments, a manager) approves it. It does not apply itself, not even when an agent proposes it. Until then, the page says a change of where it runs is on its way.
5. Once approved, the cell backs the app up, starts it on the right machine and copies its data there, over the network between the machines, once. The app is down about a minute while it restarts; a large volume takes longer. A move that would leave nowhere to go, or no machine for two copies when the app keeps a second copy, is refused with the reason.

Data follows the app on a best-effort basis. If a copy of its data is still on a machine the rules rule out, the page says "A copy of its data is still on machine-3, where it may no longer be: the cell moves it". The cell deletes that copy once a healthy one exists on an allowed machine.

Before you set a site on an app, make sure a machine there is ready. Before you remove a machine, look at the plan (Guide: Machines: add, describe, remove): it names the apps that must move and refuses if a placement leaves them nowhere to go.

## A second copy of the data

By default every app's data has one copy, on the machine it runs on, and backups cover the loss of that machine. An app's page has **Second copy** (only on cells whose storage can do it, and only for apps with data that are not personal): **Keep a second copy** puts a copy of each volume on another machine, so if one machine dies the app starts on the other without losing data. It costs the disk twice and writes go to both machines, so they get a little slower. **Keep a second copy** and **Drop the second copy** are admin buttons, each confirmed (**Yes, keep a second copy**, **Yes, drop the copy**), and they are a change of the app that waits for approval like a move. The state shows as Off, Copying (how many volumes are done), On, or Waiting for a machine (fewer than two machines the app may run on: join one, and the copy starts by itself). With sites, the second copy prefers a machine in another site, so an app survives the loss of a whole site. Placement rules apply to both copies.

## What an agent can do

An agent reads the sites, trust and rooms (`listNodes`, `capacity`) and proposes a change: "move the wiki to the Frankfurt machine" becomes "runs in frankfurt" (`updateApp` with its placement), and "which machines are nearly full" is answered from `capacity`. It cannot set a machine's site or trust or remove a machine, and it moves nothing before you approve the change. The agent can tell you in advance where the app would go and how much data is copied.

## When it does not work as expected

- **Ask to move it** is disabled: no ready machine fits (site, trust, processor type). Set a site or trust on a machine, join a machine, or change the choice.
- Setting a machine's site or trust is refused: an app running there could not stay under its own rules. Change where that app runs first.
- The move waits for approval for a long time: an admin or manager has not decided; Overview shows it as waiting.
- An app is stuck "waiting" after a move: no ready machine it may run on has room. Look at Room on Machines.
