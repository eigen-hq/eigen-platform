---
title: "Install and remove apps"
summary: "What an app gets in your cell, how to install one from the catalog or by asking an agent, and how to remove one."
area: Apps
icon: apps
page: /apps
---

An app is a program your people use, such as a wiki, a file share or a task board. The cell runs it for you. This section covers what every app gets, installing from the catalog, asking an agent to do it, and removing an app. Other tasks have their own sections: Guide: Bring your own app, Guide: Personal apps, Guide: Who can open an app and how people sign in, Guide: Updates, Guide: When an app has a problem.

## What every app gets

- An address of its own, `<name>.{{domain}}`, with a certificate the cell keeps renewing. The name you give the app is its address.
- The cell's sign-in in front of it, or the app's own sign-in that takes the cell's accounts. People do not make a second account.
- Backups every night when the app keeps data, and a backup before every update. Where the copies go is in Guide: Backups: where they go, how long they stay.
- Room for what it needs, if it needs it: a database, a cache, a bucket for uploads, mail sent with a login of its own, the cell's models and a shared server for calls. The cell makes these and fills in the app's settings; nobody writes them by hand.
- A fence. The app reaches its own space in the cell, the internet on the web ports 80 and 443 and the few other ports it names, and the other services of the cell only if it asked for them. A broken or taken-over app cannot reach the rest of the cell.
- Health checks. The cell checks that it answers, restarts what hangs, and rolls an update back that breaks it.

Only admins install, change and remove apps. Viewers and managers see an app's state; the inside of an app (containers, logs, events) is for admins. Everything an app does in the cell goes through a change, and the change log at `https://console.{{domain}}/changes` keeps each one (see Guide: Decide what waits for you).

## Open the list of apps

`https://console.{{domain}}/apps` lists what is installed with its state, the machine it runs on, its last backup and its address. The states:

- Running: it answers.
- Installing, Updating, Rolling back, Restoring, Removing: the cell is working on it.
- Needs attention: a change failed or its health checks fail. See Guide: When an app has a problem.
- Down or Not answering: the cell started it but its address does not answer.

Installs under way show above the list until they end, and one that failed in the last day stays there so you can read why.

## Install from the catalog

The catalog at `https://console.{{domain}}/catalog` holds the apps we picked and tested. Each tile says in plain words what the app is for and what the cell gives it: how people sign in, a database, how much room for files, apps for phones and computers, nightly backups. Use the search box on the page (for example "files" or "wiki") or the category buttons, then press Install on the tile.

Your click is the approval: an admin's install from the catalog starts at once and the tile shows Installing, then Installed. Within a few minutes the app is in the list with its address. If the tile shows a red message instead, read it and press Try again; the usual causes are:

- The address is taken. Another app or deploy already uses the catalog app's name or address. Remove or rename that one first.
- The app cannot be placed. Read the message and ask the agent in the ask box what it needs; the machines are in Guide: Machines: add, describe, remove.

If you install an app under a name an earlier app left data behind, the new app takes that data over. The change says so and counts as high risk, so look at it before you accept it.

The catalog grows with the platform; an app that is not in it is brought in as described in Guide: Bring your own app.

## Ask an agent to install

In the ask box on Overview (`https://console.{{domain}}/`) write what you need, for example "install a wiki" or "we need a tool for tasks". The agent looks in the catalog first.

- An app from the catalog that an admin asked for installs by itself, with at most its address chosen by the agent. The change log shows it, the daily summary mail to the admins lists it, and removing the app is its undo. It does not install by itself when an earlier installation of that name left data behind: then it waits for an admin.
- Anything else, the agent proposes in its answer: the app's official image or repository. You approve the proposal in the task. After that it is your deploy, and it goes on like Guide: Bring your own app: the cell reads it, shows what the app would get, and waits for your install.
- Your own assistant (Claude, Claude Code and other MCP clients, see Guide: Connect your own assistant) can start a deploy for you the same way. A company app still waits for an admin to approve it in the console. A password or key the app needs is only ever entered by a person in the console, never through an assistant or an agent.

## Sign in to a new app as its admin

Every app hands its first admin a way in, and the cell takes it over for you: the app's page shows admins (and the owner of a personal app) how to sign in to it. Depending on the app it says:

- Sign in with your cell account. The cell's admins are the app's admins (BookStack, Forgejo), or the app has no admin of its own.
- Sign in as a login with a password the cell made when it installed the app (Nextcloud, Memos).
- Enter the token or password the app printed as it started, wrote to a file, or that its installer stored. The cell reads it for you and keeps it, also after a restart.
- Open it and follow its setup: the first person who opens it becomes its admin.
- Sign in with the app's well-known default password, and change it in the app at once.

Each value is hidden until you press **Show**; **Copy** copies it, and the app's own words about it are one press deeper. If the cell could not get the value (a file that is not there, a setup command that failed), the page says why and offers **Ask the agent**. The cell's agents and assistants never get these values.

An app that makes its first visitor its admin, or ships a default password, waits for its setup: until then only the cell's admins can open it, so nobody else can claim it. Its page walks you through it under "Finish setting up": open the app, become its admin, then press **Setup done**. From then on everyone the app's access names can open it (see Guide: Who can open an app and how people sign in). Setup done is a change, recorded in the change log; your click approves it.

## Remove an app

Open the app's page and press **More actions**. Then choose:

- **Remove, keep the data**: the app goes, its data stays in the cell. Installing an app of the same name later takes the data over.
- **Remove and delete the data**: the app and its data go.
- **Remove it and its data**: the only choice for a personal app or a copy of an app. Their data always goes with them.

Each choice asks once more ("Yes, ..."). The cell backs the app up first, and its backups stay in the backup target either way (see Guide: Backups: where they go, how long they stay). The removal is a change: it waits under Changes at `https://console.{{domain}}/changes` until an admin approves it, also when an admin asked for it. Only a person's own personal app goes at once.

A removal is refused while it would hurt another app: a database of the cell (see Guide: Databases from outside the cell) cannot go while apps still use it. Remove those apps first.

An agent can propose a removal too (`removeApp`). It always waits for a person, since deleting cannot be undone.

## What an agent can do for you here

Ask on the app's page (the ask box there asks about that app) or on Overview: which app fits a job, why an app is slow, whether it is close to its limits, how people open it on a phone, or what it would take to move it to another machine. Agents read the app, its logs and its charts, install from the catalog, restart, and propose changes. What they may do by themselves and what waits for a person is in Guide: Updates and Guide: When an app has a problem.
