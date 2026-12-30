> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Fix an app that has a problem

See what is wrong with an app, restart it, let the ops agent find out why, or try a fix on a copy.

When an app is slow, stops answering or fails an update, its page says what is wrong. The cell repairs much by itself: it starts crashed containers again, rolls back a failed update, and gives the ops agent a task when an app needs attention.

## See what is wrong

1. Open Apps, `https://console.cell.example.com/apps`, and press the app.
2. Read the headline. It calls the app what your people do, with its product beside it, such as "Passwords (Vaultwarden) is running". It says "is running", "needs a look", "does not answer", "is down", "did not start" for an app that never ran, or "does not start, I am repairing it" while an agent is on it. The line below says why, in plain words, and what goes on by itself: the cell keeps trying, and the app opens as soon as what held it up is over. "Runs, but a part of it is missing" means that people can use it and something it needs, such as its mail, has been away for a quarter of an hour.
3. If something is wrong, the way on stands at the top under **Waits for you**. What the platform saw, word for word, is under **Show for technicians** there.
4. To read what the app itself wrote, press **Log** at the top. **Use over time** has its charts and **Events** failed pulls, failed mounts or killed containers. **Show for technicians** at the end lists each container with its memory and its own log.

## An app is down

The rows under **Waits for you** stand in the order that helps most often. The first two lose nothing.

1. **It ran until the last change**: the app stopped after an update or another change. Press **Undo it** and it goes back to how it ran.
2. **Start it again**: press **Restart**. It takes a minute or two.
3. **Go back to a backup**, on a cell without an AI: press **Pick a moment** and choose one when it still worked. What was saved in the app after that moment is then missing in it. It stays in a safety backup, and **Undo** brings it back.
4. With an AI, **Repair it** lets the ops agent find out why.

The app opens but shows an error since its last update, and its page says it is running? Press **Undo** next to that update under **Version** ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)). If that does not help, copy the error into the ask box.

## What your people see meanwhile

Whoever opens the app while nothing in it answers gets a page of the cell in their language: that it is starting, being updated, coming back from a backup, down or turned off, since when, and how long it took last time. It calls the app as its tile does, such as "The app Passwords is starting again". The page opens the app by itself as soon as it is back, so nobody has to try again or ask around. A public page without a sign-in only says that it is back in a moment, without the app's name. What the app itself answers, such as the maintenance page of its own update, stays as it is.

## Restart it

1. When the app is down, press **Restart** under **Waits for you**. Otherwise press **Restart** at the top of the page and "Yes, restart". Or write "restart it" in the ask box.

Result: new containers start; settings and data stay. The page says "Running now".

## Let the ops agent find out why

1. Press **Repair it** under **Waits for you**. Without an AI model it says **Connect an AI** instead ([Choose the AI models](https://get.eigen-platform.com/docs/guide/models.md)). Or say what you noticed in the ask box under **Something wrong with** the app.
2. Follow the task from "Ops is looking into it."

Result: the agent answers with what it understood, the causes it checked, its plan, and proof of the result. A fix the platform can undo, such as a restart, may apply itself; anything else waits for you.

Tip: ask in the ask box on the app's page, such as "Why does <app> fail?" or "Is <app> close to its limits?".

## Try a fix on a copy

When you are not sure a fix is safe, try it on a copy of the app first.

1. On Backups, press **Restore something**, choose **A file or folder**, press **Open a copy** on the app's row, then **Open the copy** (admins).
2. The copy `<name>-copy` starts at once and runs at an address of its own.
3. Let Ops try the fix there. When you are done, remove the copy with **Remove and delete**.

## If it does not work

- The console does not open at all: open another website. If that fails too, it is your internet. If not, the machine the cell runs on may be off or stuck: restart it on its provider's page. The console keeps trying and opens once the cell answers. If the cell is gone for good, open your emergency sheet ([Restore a lost cell](https://get.eigen-platform.com/docs/guide/lost-cell.md)).
- The app does not answer, and its page shows nothing wrong: wait a minute after an install or update, then restart it.
- The app "is not ready" after an update: it rolls back by itself within its health window. Read the change on its page.
- A restart fails: the new containers did not become healthy in time. Read its **Log** and **Events**, or let Ops diagnose it.
- The app says "Waits for certificate": it runs, and its address opens once its certificate is there, usually within a minute. When the page says "Only time helps here", nothing is wrong with the app or the cell: either Let's Encrypt's weekly limit of new certificates for your domain is used up, or Let's Encrypt has a problem of its own at the moment, which is usually over within minutes. Leave the app installed: the cell asks again at the time the page names, and the app opens by itself once the certificate is there. When it says "What holds it up", follow what it names, often a closed port 80. Then wait: the cell asks again by itself.
- `No space left on device` in a log: the cell measures how full every app is and gives a company app more room by itself from 85 percent on, at most four times a day. When it still runs full, Start says so, and Ops looks into why: the disks have no room left, or the app writes without end. To give more yourself, under **How it is built** press **Files**, on a phone **Storage**, and under **Give it more room** set bigger sizes in GB. Sizes only grow: no rollback makes them smaller. A personal app gets more room from its owner.
- Containers killed for lack of memory: the memory chart sits at its limit. Ask Ops what the app needs.
- Start says the app **was stopped: its machine ran short**: its machine ran short of memory or disk, and the cell stopped the app that used the most beyond what it asks for, so the sign-in, the console and the other apps kept running. It starts again on a machine with room. Ops has looked into it already: open the row and approve its recommendation, usually that the app asks for what it really uses, or another machine.
- Its log shows a connection to the internet that times out: the app needs an outbound port. Ask Ops; it proposes the missing one.
- It cannot reach a device in your office, or an address such as 192.168.1.20 times out: see [Let an app reach a device in your office](https://get.eigen-platform.com/docs/guide/office-devices.md).
- A person gets the cell's page instead of the app: see [Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md).
- The app stays stopped after a restore failed while replacing data: the line under its headline says so. Let Ops diagnose it.
- The app says **Cut off**: the cell found a malicious package in it and took it off the network. See [Deal with a malicious package](https://get.eigen-platform.com/docs/guide/malware.md).
- The app waits for a mail login: the cell's mail server has not given it one yet. The app starts once it has.

## Details

- **Show for technicians** on the app's page shows its readiness check as the cell last read it. States on Apps: Running, Installing, Updating, Rolling back, Restoring, Disconnected, Needs attention, Removing, and Down or Not answering when the cell started the app but its address does not answer.
- On a cell with more than one machine, **How it is built** shows the machine the app runs on; press its name to move the app. The second copy below it shows whether a company app's volumes also live on another machine, so it moves off a dead machine without losing data; **Keep a second copy** adds one, at the cost of the disk again and slightly slower writes.
- **Use over time** charts processor and memory, how well the app was reached, and requests with errors, over 1 hour, 24 hours or 7 days, with marks for the cell's actions. Each container opens its **Log**. Only admins see containers, logs and events; viewers, managers and auditors read the state, changes and backups.
- A restart takes no backup and keeps the app's cache running. A manager can approve one for an app open only to their departments.
- The cell checks every minute for restart loops, memory trouble, certificates and full disks: each is one task for the ops agent, and the admins get one mail only when it needs a person ([Get warnings by mail or chat](https://get.eigen-platform.com/docs/guide/warnings.md)). It opens one diagnosis task per cause (a failed restore, a failed change, health checks failing longer than the app allows), never for a copy. A failed install stays installed so an agent can find out why. A degraded cell gets a task of its own, and a machine that hangs is restarted by its watchdog ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)).
- More room works on cells whose storage can grow. For a personal app it applies at once.
- A copy has the original's data and sign-in, writes no backups, reaches nothing outside its own space and has none of the original's extra names, ports or tools. One copy per app. An agent's changes to a copy apply themselves. **Restore** restores over the app itself ([Restore data from a backup](https://get.eigen-platform.com/docs/guide/restore.md)).
- Agents read the same through `listPods`, `appLogs`, `appEvents` and `appUsage`. A log call returns at most 512 KiB of a container's log end; ask for a time window and a text to find.
