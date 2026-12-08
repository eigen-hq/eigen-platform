---
title: "Machines: add, describe, remove"
summary: "Give the cell more room with another machine, say where it stands, take one out, or tell the cell a machine is gone."
area: Machines and health
icon: server
page: /machines
---

The cell runs on one machine or several. A machine is a server of yours: a rented one at a hoster, one in your office, a virtual machine. More machines give the apps more room and, with a second copy of an app's data, let an app survive the loss of one. Machines, `https://console.{{domain}}/machines`, shows every machine, what it carries and how full it is, and whether the cell has room left. Everyone who can read the cell sees the page; adding, describing and removing a machine is for admins.

The first machine, the server, runs the cell itself (its own services, the console, the sign-in) and can run apps. Machines you add run apps only, and the cell prefers them for new apps before the server. The server can never be removed. A cell installed on a single machine for testing takes no more machines.

## Read the page

**Room** answers "do we need another machine?" with a sentence and bars. The cell says the room is `enough`, or asks for another machine and names the least it should bring. It asks when apps need more than 80 percent of the cell's memory or processor at their peak (what the apps reserve, or the most the machines used at once over the last 7 days), when a disk is more than 65 percent full or will reach 75 percent within 30 days (at 75 percent the storage stops placing data there), or when the apps of a machine would not fit on the others if that machine failed. A dashed line on a bar marks the limit. The reasons are listed below the sentence. Nothing moves by itself because of it: you add a machine, or ask an agent to move an app to one with room.

**What runs where** shows a card per machine: its name, whether it runs the cell or apps, how many apps, its site and trust (below), its processor type (x86_64 or arm64), meters for processor, memory and disk, and the apps on it as tiles that open each app. A **Span** control switches the charts of processor, memory and disk between hour, day and week; a mark on a chart is a change that happened then (an update, a restart, a restore), which can open its details. Under the card: its address, system, Kubernetes version, when it joined and since when it has been ready (or not ready).

A card's tag says:

- ready (a green dot): fine.
- **needs a look**: the disk is 85 percent full or more, or the platform found a failure on the machine that lasted (Guide: Watch the health of the cell).
- **not ready**: the machine does not answer. Apps on it may be down or waiting. Look at it at the hoster: is it running, can it reach the server.
- **leaving**: it is being removed.
- **gone**: you declared it gone.
- **planned work**, **updating**, **restarting**: planned work on the machine (below). The cell leaves it alone meanwhile, and nothing on it counts as a problem.

A machine that reports no load (its collector sends nothing) says so; it usually means the machine lacks room or cannot reach the server. A line "filling up" says when the disk will pass the limit. Four totals at the right: machines ready, processor, memory and the fullest disk.

## Add a machine

1. Get a machine. Ubuntu 24.04 LTS or 26.04 LTS (tested), x86_64 or arm64, at least 2 GB of memory and 15 GB of free disk, and root access. Other systems (Ubuntu 22.04, Debian 12 or 13) get a warning and should work. The join command checks memory, disk and system first and says in plain words what is missing, before it changes anything. A machine with another processor type than the others runs only the apps whose images exist for it.
2. Make sure it reaches the server. In one private network (a hoster's private network, a LAN or a VPN) it needs no open ports towards the internet. Without a private network, the machines talk over their public addresses: open TCP 6443 and 5001 and UDP 51820 on every machine, only for the addresses of the other machines, in the machine's own firewall and in your provider's firewall if it has one. Never open them to the whole internet. The join works without them, but the machines then cannot share images or traffic.
3. Under Machines, press **Add a machine** (admins). The console shows a command and a join key, each with a **Copy** button.
4. On the new machine, in a terminal as the root user, or as a user who may use `sudo`, run the command: `curl -fsSL https://api.{{domain}}/v0/nodes/join.sh | bash`. When it asks for the join key, paste it; nothing shows as you type. It must run in a terminal you are looking at, not in an automated step.

The machine installs what it needs, joins, links up with the others and shows up on Machines within a few minutes, with its first charts after some minutes more. The key is secret, works for one machine and for one hour (the drawer says until when), and ends the moment a machine has joined with it: add machines one after another, each with a new key. If it does not appear: the key expired, the machine cannot reach the server on TCP 6443, or the check refused the machine (memory, disk). The join prints the reason. A script can ask for the key with `createJoin` and for the machine list with `listNodes`.

Agents answer "do we need another machine?" from `capacity`, "which machines are nearly full?" from `listNodes` and `nodeUsage` (a machine's use over an hour, day or week) and will say which machine to add. Adding a machine stays with you, because it costs money and widens the cell.

## Describe a machine

**Edit** on a machine (admins) sets two facts about it, in your words:

- **Site**: a short name for where it stands, such as a country, a city, an office or the hoster (up to 63 characters). Empty means no site. Machines with the same name are one site. A site name you used before is offered as you type.
- **Trusted**: tick it when you own the machine or trust its hoster with sensitive data.

Only you can say it: a machine cannot claim a site or trust for itself. The cell does not move anything when you set them, and it refuses a change that would leave a running app on a machine it may no longer use: change where that app runs first (Guide: Choose where an app runs). `describeMachine` is the call. What the two facts do for apps is the next section's subject.

## Remove a machine

Use this to replace an old server, downsize, or let go of a machine your hoster retires. The machine must be running and ready. **Remove** on its card first shows the plan, before anything happens:

- how long it takes (2 minutes plus the data at about 30 MiB a second, a guess), and how much data is copied to the other machines;
- which apps move and where each may go;
- the risks: each app restarts once, an app with data and no backup, an app that loses its second copy or keeps only one machine it may run on.

If it cannot leave, the card says why in place of the plan: it is the server, it is not ready (declare it gone instead), an app's placement allows no other machine, the apps' memory does not fit on the others, or its data is larger than the room on the others. Fix that (add a machine, change a placement) and look again. `removalPlan` gives the same plan to agents.

Press the confirmation, **Yes, remove** and the machine's name, to start. The cell stops putting work on it, moves its apps (they restart on other machines, so each is briefly down) and the copies of their data, and when nothing is left it stops the cell's software on the machine, which then leaves the list within a minute or two. The card shows "Leaving, since ...", how many apps and how much data are left. **Keep this machine** stops the removal until the last step has begun; what moved stays where it went. When it says everything moved off and the machine is gone from the list, cancel it at your hoster; it holds nothing of the cell any more, and the cell holds no access to it. To replace a server: join the new one first, then remove the old one. Removing a machine is an admin's decision; agents read the plan but do not remove.

## A machine that is gone for good

If a machine burned, the hoster deleted it or it will not come back, the cell cannot move its apps with it still counted. Use this once the card has said "not ready" for 30 minutes:

1. Press **Machine is gone** on its card, and **Yes, it is gone** to confirm. (The button does not appear before 30 minutes, for the cell's server, or for a ready machine.)
2. The cell marks the machine out of service, so its apps start on the other machines. Each app whose data lived only on that machine is restored from its newest completed backup, by itself (a change named `moved-<app>-<time>`). Data on another machine stays as it is, an app with a second copy keeps its data, and data with no backup starts empty: the change says what is gone.
3. If moving an app failed, **Declare gone again** retries it. A machine that comes back takes work again and leaves the gone list.

This is why backups matter: without a target and a recent copy, a dead machine loses what only it held. Guide: Bring data back from a backup covers the restore.

## Plan work on a machine

Before you upgrade a machine's system (such as Ubuntu 24.04 to 26.04), let the hoster do maintenance or swap a disk, tell the cell, so it does not take your work for a breakdown:

1. Under Machines, press **Plan work** on the machine's card (admins).
2. Pick how long: 1, 2, 4 or 8 hours. The card shows until when.
3. Press **Start planned work**.

The card then says "Planned work until 14:00, set by" and your name, and its tag reads **planned work**. Until then the cell neither restarts nor reboots the machine, and what fails on it (the machine not ready, its containers, and while it is away the cell's own services and storage that wait for it) shows as planned work: no problem on Overview, no task for the ops agent, no mail. Overview names the planned work in its headline and lists what waits for it. **One hour more** extends it, **End now** ends it. It ends by itself, at most 24 hours after you set it, so a forgotten one does not switch the cell's care off for good. If the machine is still not well when it ends, the cell counts the failure again after its usual grace (2 minutes for a machine that does not answer), heals it as usual, and the admins' mail says the planned work ran out. While planned work lasts, an app on the machine that does not answer mails nobody either, and the cell runs no restore test.

Two kinds of planned work the cell sees by itself, without you:

- **updating**: a package update runs on the machine (an automatic security update, or an upgrade you started), seen by the lock the package manager holds. The cell never restarts or reboots the machine during it, as that could break the update; after 2 hours failures count again, and the admins hear of them.
- **restarting**: the machine shuts down or reboots (one you typed, or one an update scheduled within the next 30 minutes). The cell waits up to 10 minutes for it to come back.

To try an OS upgrade safely: plan work for 2 hours, run the upgrade on the machine (`do-release-upgrade` on Ubuntu), let it reboot, then check the card: the tag goes back to ready, or press **End now** once it is. Scripts use `planMachine` and `endPlanned`; on the server, `cellctl planned <machine> 2h` and `cellctl planned <machine> end` do the same. Agents see planned work in `listNodes` and `cellHealth`, but do not set it: it silences the cell's care, so it stays with a person.

## What the cell does by itself

A small program runs on every machine and checks the cell's software and the container runtime. When something hangs it restarts the software, and then reboots the machine, at most once an hour and three times a day; every reboot mails the admins. A machine that stays broken beyond that is left to you, and the admins get one mail per incident. It does nothing while there is planned work on the machine (above).
