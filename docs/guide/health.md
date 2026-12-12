---
title: "Read the health of the cell"
summary: "Read Overview from top to bottom, and know what the cell checks and what has shifted."
area: Machines and health
order: 1
icon: pulse
page: /
---

The cell watches itself, so you do not have to. Overview, the console's front page, tells you at a glance whether everything is fine, and what to do when it is not.

## Read Overview

1. Open Overview, `https://console.{{domain}}/`.
2. Read the headline. It says "Everything is running", or the first thing that is not ("The wiki is down"), with what to do next ("A fix is waiting for your OK"). The line under it counts the apps that answer, the last backup and what waits.
3. Look at **Agents**: the tasks agents work on, and the changes and questions that wait for you. People who are not admins see **Waiting for a decision**, with who decides each.
4. Look at **Your cell**: the findings of the cell's own checks, a card per machine, and tiles for Apps, Backups, Machines and Changes. Each opens its page.
5. Look at **What shifted** and **Done lately** for what has changed.

Result: you know whether the cell is fine, and if not, what is wrong and who acts on it.

Tip: to find out why, ask in the ask box, for example "why did the wiki restart?". The ops agent reads the findings, logs and changes, and says what it checked, ruled out and proposes.

## What the cell checks

Every minute the cell checks what runs under the apps: the machines, its own services and databases, the storage, the certificates, and that its checking still runs. A failure counts only once it outlasts a grace period, so a restart or a short reboot never raises one. **Your cell** shows each finding with the reason and since when. Once an agent has a warning, its row under **Agents** shows it instead: at work, waiting for you, **Solved** or **Still there**, with what it found. Findings come in three kinds:

- A problem: a failure confirmed under the apps, such as a machine that is not ready.
- A warning: something that does not stop the cell yet but would soon, such as an app that ran out of memory, a disk filling up or an app without a working backup.
- Planned work on a machine, with a clock: failures it explains are no problem and mail nobody until it ends (Guide: Plan work on a machine).

Every problem and every warning goes to the ops agent as one task per cause, without anyone asking. It finds the cause, fixes what the platform can undo, such as a memory limit that is too low, and leaves what only you can do as a to-do with the way there (Guide: Ask the agents). Nobody is mailed about what it solved; you get one mail when it needs you (Guide: Get warnings by mail or chat).

## What shifted

**What shifted** compares each app and machine over the last day or week with the span before: reach, response time, server errors, memory and processor. Switch with **Day** and **Week**. Only real moves are listed, worse first, each with the actions that ran in the span, such as an update. A shift next to an action is no proof that the action caused it: ask an agent to look.

## If it does not work

- An app is down or does not answer: open it from Apps, `https://console.{{domain}}/apps`, or ask the ops agent (Guide: Fix an app that has a problem). A failed change leaves the app running as before.
- A machine shows **not ready**: look at it at your hoster. After 30 minutes you can declare it gone (Guide: Remove a machine).
- A disk warning: free space or add a machine. The warning names what takes the space: data, images or the rest; the agent's answer says how long the room lasts.
- The cell is too full: 80 percent of its memory or processor is spoken for. The agent looks for apps that ask for more than they use before it recommends another machine.
- "The naming service does not take the cell's address": the cell still answers, but after a move its name could lead to the old place, and after 30 days the service takes the name away until the cell gets through again. The warning says what the service answered. If the cell reaches the internet, tell whoever runs the naming service; the cell tries again every 10 minutes.
- A warning comes back right after it cleared: fix the cause, not the number.
- "Reconnecting to the cell" stays next to **Live**: the page lost its connection to the cell. Reload.
- **Cell health** says "The platform's findings could not be read": reload, and if it stays, the cell's own services have a problem.

## Details

- Overview also shows **Set a backup target** while the cell has none, and **Add a machine** for admins. A moving ring on an app's logo shows an agent working on that app. **Done lately** lists finished changes and backups, newest first, a night's backups as one line.
- A planned-work line says what the work is and what waits for it. Until the work ends, the headline names it instead of trouble.
- Problems are named, for example, Machine, Containers on a machine, Disk fills up, Services of a part of the platform (the platform, databases, storage, certificates), Waiting for room on a machine, Certificate issuer, Login database, Platform database, Login certificate, Storage, Volumes, Metrics store, and Health checks (the cell stopped checking for 3 minutes).
- Warnings, raised with no setup: an app killed for memory in the last 10 minutes; a crash loop with 3 or more restarts; an app at 90 percent of its memory limit for 5 minutes; a certificate with a sixth of its life left; a disk 65 percent full, 10 points before the storage stops placing data; an app without a working backup, a backup target whose hourly check failed, a failed restore test, a mailbox backup not uploaded for 26 hours; on a cell with its address from the naming service, the address not taken there for 26 hours; mail on a blocklist, a missing DNS record, an MTA-STS policy naming other servers; a cell 80 percent full for half an hour. Each warning clears at a lower level than the one that raises it.
- An incident opens no new task if one opened within the hour, and a warning of the cell none within a day of the last for the same cause. Viewers and an agent working on one app see a finding without its detail, which could name other apps.
- Each machine repairs itself: a small program restarts the cell's software when it or the container runtime hangs, and then reboots the machine, at most once an hour and three times a day. Every reboot mails the admins. A machine still broken after that is left to you, with one mail per incident. It does nothing while there is planned work on the machine.
- **What shifted** lists reach that moved by 1 point, or other figures by a quarter and at least 50 ms, one error an hour, 64 MiB of memory or 50 millicores of processor. It keeps 30 days, leaves out personal apps and sends no warning. Agents use `cellHealth` and `trends`.
