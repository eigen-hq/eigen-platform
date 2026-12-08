---
title: "When an app has a problem"
summary: "Read an app's state, restart it, let the ops agent find out why, and know what the cell repairs by itself."
area: Apps
icon: pulse
page: /apps
---

An app can be slow, stop answering or fail an update. This section shows where to look, what to press, what the cell does without you, and how to try a fix on a copy.

## Read the app's page

Open `https://console.{{domain}}/apps` and press the app. The headline says in one sentence how it stands: "<App> is running", "needs a look", "does not answer" or "is down". Below it:

- **What is wrong**: when a check of the app is false, its reason and message in plain words, with a button **Let Ops diagnose it**.
- **Readiness**: Ready, Waiting, Almost, Not ready or Stopped, with the reason. "Waiting" is normal while an install, a change, a restore or an update runs. "Stopped" means a restore failed while replacing data and the app stays stopped until someone looks. "Almost" means the app passes its own check but the sign-in in front of it fails its check.
- **Version**: what runs and what was asked for; see Guide: Updates.
- **Last backup**: when it ran and how many are kept; see Guide: Backups: where they go, how long they stay.
- **Waiting for a decision**: changes of this app that wait for a person.
- **Domain**, **Addresses**, **Mail**, **Ports**: how it is reached and the login it sends mail with. Mail says "No mail login yet" with the reason when the cell's mail server has not given the app one; the app starts once it has.
- **Where it runs** (when the cell has more than one machine): which machine holds the app and its data, and a way to move it to another site or only to trusted machines. **Second copy** (company apps with volumes, on a cell with the storage for it): whether a second copy of the volumes lives on another machine, so the app moves off a dead machine without losing data. It costs the disk again and slows writes a little, so most apps do not need it; **Keep a second copy** and **Drop the second copy** are changes of the app.
- **What runs**, **Events**, **Changes**, **Backups**, **Who can open it**.

The states on the list are Running, Installing, Updating, Rolling back, Restoring, Needs attention, Removing, and Down or Not answering when the cell started it but its address does not answer.

Only admins see containers, logs and events: they can hold anything the app prints. Viewers, managers and auditors read the state, the changes and the backups.

## What runs: charts, containers, logs

In **What runs** you see the containers of the app and what they used over a span: the buttons show 1 hour, 24 hours or 7 days. The charts are:

- Processor and memory, all containers together, with what the app may use and what the cell reserves for it. "Above the limit a container is restarted."
- How well the app was reached, from outside and inside, and its response time.
- Requests per minute with the errors, and the answer time at the cell's entrance.

Marks on the charts show the cell's actions (an update, a restart, a backup), so you see whether a change and a spike belong together. Each container is a card with its state, restarts and its last exit. Open a container for its live log (**Log**) and the **Events of the pod**.  Under the charts the cell's actions are listed; press one to open it. A pod message shows above the cards when a pod cannot start (an image that cannot be pulled, a volume that cannot attach).

**Events** lists the newest events of the app's space in the cell, newest first. Look there for failed pulls, failed mounts or killed containers.

An agent reads the same things through `listPods`, `appLogs`, `appEvents` and `appUsage`. A log call returns the end of a container's log, at most 512 KiB; ask for a time window and a text to find, not the last 200 lines.

## Restart

Press **Restart** at the top of the page, then "Yes, restart". A restart starts new containers; settings and data stay, and it takes no backup. It is a change: the page says "Running now" or "Sent for approval", and shows "A restart is on its way" while one runs. A manager can approve a restart of an app that is open only to their departments. A restart that an agent proposes applies itself if the platform can undo it (see Guide: Updates); a restart leaves the app's cache running, which keeps queued jobs and sessions in memory.

A restart fails when the new containers do not become healthy in time. Then read what runs and the events, or let Ops diagnose it.

## Let the ops agent diagnose it

Press **More actions**, then **Let Ops diagnose it** ("It only reads"). Or press **Let Ops diagnose it** under What is wrong. This starts a task of the ops agent; the page shows "Ops is looking into it." with a link to follow. The agent reads the app's state, containers, logs, events and charts, checks causes (what it confirmed and what it ruled out, with evidence) and answers with what it understood, the plan, and a receipt that proves the result. What it wants changed it proposes as a change; an undoable one (a restart, a narrow update) may apply itself, anything else waits for you.

Or ask in the ask box on the app's page, which asks about this app: "Why does <app> fail?", "Read the logs of <app>", "Is <app> close to its limits?". The same box on Overview works too.

## What the cell does by itself

- A container that crashes is started again by the cell; the container's card counts the restarts.
- It checks every minute and warns about restart loops, a container killed for lack of memory, memory near its limit, certificates that were not renewed and a machine's disk past 65 percent. A warning mails the admins once per incident and opens a task for the ops agent.
- When an app Needs attention, it opens one diagnosis task for the ops agent for each cause: a failed restore that holds the app, a failed change (unless the agent that proposed it follows it), and failed health checks for longer than the app allows. It mails the admins once. A copy that fails gets no task: it only shows what its original's data does.
- A failed update rolls itself back and the change says why. A failed install stays installed so that an agent can find out why.
- A failed backup is tried once more after 10 minutes. Only a retry that fails too warns, and the agent may start a backup of the app itself.
- A cell that is degraded opens a task for the whole cell, once per incident.
- A machine that hangs is restarted by its own watchdog; see Guide: Machines: add, describe, remove.

## Frequent problems

- The app does not answer, and nothing is wrong on its page: wait a minute after an install or update; then restart it.
- The app "is not ready" after an update: it rolls back by itself within its health window; read the change on its page.
- "No space left on device" in a log: give the app more room. Press **More actions**, then **Give it more room**, and enter bigger sizes in GB for each volume or the database. Sizes only grow, no rollback makes them smaller again, and the cell needs the disk. For a company app the change waits for an admin; for a personal app it applies at once. It works on cells with the storage that can grow.
- Its log shows a connection that times out to the internet: it needs an outbound port; see Guide: Ports, calls and the firewall.
- It cannot reach a device in your office (a NAS, a printer, the office directory), or its log shows an address such as 192.168.1.20 timing out: let it reach the device under **Outside the cell** on its page, or ask Ops; see Guide: Ports, calls and the firewall.
- Containers killed for lack of memory: the memory chart sits at its limit. Ask Ops what the app needs.
- A person gets the cell's page instead of the app: see Guide: Who can open an app and how people sign in.

## Try a fix on a copy

On the app's page, in Backups, press **Copy** on a completed backup. The cell proposes an app `<name>-copy` restored from that backup, at an address of its own. An admin approves it. One copy per app.

A copy has the original's data and sign-in, reads the original's backups and writes none, reaches nothing outside its own space (no internet, no mail), and leaves out the original's extra names, ports and tools. An agent's task about the app may update, restart or remove the copy and those changes apply themselves, so Ops can try a fix there before proposing it for the app. Remove the copy when you are done (**Remove it and its data**). **Bring back** puts a backup over the app itself; use a copy first when you are not sure.
