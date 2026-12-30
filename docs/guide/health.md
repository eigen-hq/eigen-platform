> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Read the health of the cell

Read Start from top to bottom, and know what the cell checks and what the agents looked into.

The cell watches itself, so you do not have to. Start, the console's front page, tells you at a glance whether everything is fine, and what to do when it is not.

## Read Start

1. Open Start, `https://console.cell.example.com/`.
2. Read the headline. It says "Everything is running", how many things need you, or the first thing that is down ("The wiki is down"). The line under it adds the one thing worth knowing: what was down in the last day and runs again, that your data has no copy yet, or what would protect you better, with a link there.
3. Answer the cards under it: a change that waits for your OK (**Yes, do it**, **No**, **Later**), a to-do an agent left for you, a question from an agent, a right it asks for, or a colleague's request. Changes and to-dos are answered in the card; the others open where you answer them. More than two: the link under them lists all.
4. You came for something? The row under it leads right there: **Invite someone**, **Add an app**, **Restore something**, **Proof for an auditor** (admins).
5. Under **What happened** you see what was down and what changed since you were last here, a day at least and a week at most. Its lines run over that time, each with its name and its number: what was down, the backups, what the agents changed and what people changed. Below stand the outages in words; press one for its page.
6. Look at the tiles: Apps, Backups, Security, Storage and AI, each with one statement and a picture. A red one needs you. Press a tile for its detail, and **Open page ›** for the area's page. Everything else has its place in the bar on the left.

Result: you know whether the cell is fine, and if not, what is wrong and who acts on it.

Tip: to find out why, ask in the ask box, for example "why did the wiki restart?". The ops agent reads the findings, logs and changes, and says what it checked, ruled out and proposes.

## What the cell checks

Every minute the cell checks what runs under the apps: the machines, its own services and databases, the storage, the certificates, and that its checking still runs. A failure counts only once it outlasts a grace period, so a restart or a short reboot never raises one. The detail of **Storage** lists each finding with the reason and since when. Once an agent has a warning, its task is under **Agents**: at work, solved or still there, with what it found. Findings come in three kinds:

- A problem: a failure confirmed under the apps, such as a machine that is not ready.
- A warning: something that does not stop the cell yet but would soon, such as an app that ran out of memory, a disk filling up or an app without a working backup.
- Planned work on a machine, with a clock: failures it explains are no problem and mail nobody until it ends ([Plan work on a machine](https://get.eigen-platform.com/docs/guide/planned-work.md)).

Every problem and every warning goes to the ops agent as one task per cause, without anyone asking. It finds the cause, fixes what the platform can undo, such as a memory limit that is too low, and leaves what only you can do as a to-do with the way there ([Ask the agents](https://get.eigen-platform.com/docs/guide/agents.md)). Nobody is mailed about what it solved; you get one mail when it needs you ([Get warnings by mail or chat](https://get.eigen-platform.com/docs/guide/warnings.md)).

## What shifted

Ask the agent what shifted, for example "what changed in the wiki's response time this week?". It compares each app and machine over the last day or week with the span before: reach, response time, server errors, memory and processor, and says which actions ran in the span, such as an update. A shift next to an action is no proof that the action caused it.

## If it does not work

- An app is down or does not answer: open it from Apps, `https://console.cell.example.com/apps`, or ask the ops agent ([Fix an app that has a problem](https://get.eigen-platform.com/docs/guide/app-problems.md)). A failed change leaves the app running as before.
- A machine shows **does not answer** on Machines: look at it at your hoster. After 30 minutes you can declare it gone ([Remove a machine](https://get.eigen-platform.com/docs/guide/remove-machine.md)).
- A disk warning: free space or add a machine. The warning names what takes the space: data, images or the rest; the agent's answer says how long the room lasts.
- The cell is too full: 80 percent of its memory or processor is spoken for. The agent looks for apps that ask for more than they use before it recommends another machine.
- "The naming service does not take the cell's address": the cell still answers, but after a move its name could lead to the old place, and after 30 days the service takes the name away until the cell gets through again. The warning says what the service answered. If the cell reaches the internet, tell whoever runs the naming service; the cell tries again every 10 minutes.
- "Another server holds the cell's name": the cell moved, and this is the old one. End it, or take the name back ([Move the whole cell to a new server, or leave for good](https://get.eigen-platform.com/docs/guide/move-or-leave.md)).
- "Mail from outside waits at its senders": the final export of a move paused it a day ago or longer. Finish the move, or press **Take mail again** on Mail, `https://console.cell.example.com/mail`.
- A warning comes back right after it cleared: fix the cause, not the number.
- Start says it could not read everything just now: the tiles for it come back on their own; if they do not, the cell's own services have a problem.

## Details

- A badge on an app's logo says what goes on: updating, being set up, the agent at work on it, or needs you. No badge means all is well.
- A planned-work line says what the work is and what waits for it. Until the work ends, the headline names it instead of trouble.
- Problems are named, for example, Machine, Containers on a machine, Disk fills up, Services of a part of the platform (the platform, databases, storage, certificates), Waiting for room on a machine, Certificate issuer, Login database, Platform database, Login certificate (on a cell with one certificate for all its addresses: Certificate of every address), Storage, Volumes, Metrics store, and Health checks (the cell stopped checking for 3 minutes).
- A database stays on its earlier version: an update brought a new major version of it and could not move the data. It runs as before and nothing is lost. The cell tries again with its next update, or after a week.
- Warnings, raised with no setup: an app killed for memory in the last 10 minutes; a crash loop with 3 or more restarts; an app at 90 percent of its memory limit for 5 minutes (a part of the platform warns only when it ran out of memory within a day of its start: one that came back by itself needs nobody); a certificate with a sixth of its life left; a machine that does not install its system's security updates by itself, or has waited more than 14 days for the restart one needs ([Plan work on a machine](https://get.eigen-platform.com/docs/guide/planned-work.md)); a disk 85 percent full, or full within two weeks at its pace; the room for files 90 percent full ([See how full the storage is](https://get.eigen-platform.com/docs/guide/storage.md)); an app, the mailboxes or the platform's own data 90 percent full for half an hour, although the cell gives them more room by itself ([Fix an app that has a problem](https://get.eigen-platform.com/docs/guide/app-problems.md)); an app without a working backup, a backup target whose hourly check failed, changes in an app that have not reached the target for an hour although it answers, accounts or records of the cell without a working copy, a failed restore test, an app whose backups could not be tried out for four weeks, a mailbox backup not uploaded for 26 hours, copies of the mailboxes that are damaged at the backup target; on a cell with its address from the naming service, the address not taken there for 26 hours; an admin whose address the mail server refuses; the metrics store, which keeps what the cell measures, not answering for half an hour; mail on a blocklist, a missing DNS record, an MTA-STS policy naming other servers; a cell 80 percent full for half an hour. Each warning clears at a lower level than the one that raises it.
- An incident opens no new task if one opened within the hour, and a warning of the cell none within a day of the last for the same cause. Viewers and an agent working on one app see a finding without its detail, which could name other apps.
- Each machine repairs itself: a small program restarts the cell's software when it or the container runtime hangs, and then reboots the machine, at most once an hour and three times a day. Every reboot mails the admins. With a full disk it does not reboot, since that frees no room, and mails you to make some. A machine still broken after that is left to you, with one mail per incident. It does nothing while there is planned work on the machine.
- What shifted counts reach that moved by 1 point, or other figures by a quarter and at least 50 ms, one error an hour, 64 MiB of memory or 50 millicores of processor. It keeps 30 days, leaves out personal apps and sends no warning. Agents use `cellHealth` and `trends`.
