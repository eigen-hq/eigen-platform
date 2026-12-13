---
title: "Add a machine"
summary: "Give the cell more room with another server of yours, and say where it stands."
area: Machines and health
order: 3
icon: server
page: /machines
---

The cell runs on one machine or several: servers of yours, rented at a hoster, in your office or virtual. Add one when the cell asks for more room, or so an app can keep a second copy of its data and survive the loss of a machine.

## Check whether you need one

1. Open Machines, `https://console.{{domain}}/machines`.
2. Read **Room**. It says the room is `enough`, or asks for another machine, names the least it should bring and lists why.
3. Look at **What runs where**: a card per machine with its apps and how full its processor, memory and disk are.

Nothing moves by itself because of it: you add a machine, or ask an agent to move an app to one with room.

## Add a machine

Before you start: you need an admin role and a machine with Ubuntu 24.04 LTS or 26.04 LTS, x86_64 or arm64, at least 2 GB of memory, 15 GB of free disk and root access.

1. Make sure the new machine reaches the cell's first machine, the server. In one private network (a hoster's private network, a LAN or a VPN) nothing more is needed. Without one, open TCP 6443 and 5001 and UDP 51820 on every machine, only for the addresses of the other machines, never to the whole internet.
2. Under Machines, press **Add a machine**. The console shows a command and a join key, each with a **Copy** button.
3. On the new machine, open a terminal as root, or as a user who may use `sudo`. It must be a terminal you are looking at, not an automated step.
4. Run `curl -fsSL https://api.{{domain}}/v0/nodes/join.sh | bash`.
5. When it asks for the join key, paste it. Nothing shows as you type.

Result: the machine shows up on Machines within a few minutes, with its first charts some minutes later. New apps go to it before the server.

## Say where it stands

1. On the machine's card, press **Edit**.
2. Fill in **Site**: a short name for where it stands, such as a country, a city, an office or the hoster. Machines with the same name are one site.
3. Tick **Trusted** when you own the machine or trust its hoster with sensitive data.
4. Save the change.

Result: nothing moves. Apps use the two facts when you choose where they run (Guide: Choose where an app runs).

## Good to know

- A join key is secret and works for one machine, for one hour. To add several machines, add them one after another, each with a new key.
- Agents tell you which machine to add, but adding one stays with you, because it costs money and widens the cell.
- With a second machine the cell keeps a standby of its own records on it. If the server's database stops, or the machine it runs on, the standby takes over within a minute and changes go on; nobody restarts anything.

## If it does not work

- The machine does not appear: the key expired, the machine cannot reach the server on TCP 6443, or the check refused it (memory, disk). The join prints the reason. Fix it and run the command again with a new key.
- **not ready** on a card: the machine does not answer, and apps on it may be down or waiting. Look at it at your hoster: is it running, can it reach the server. If it will not come back, see Guide: Remove a machine.
- **needs a look** on a card: its disk is 85 percent full or more, or the cell found a failure on it that lasted (Guide: Read the health of the cell).
- A card says the machine reports no load: it usually lacks room or cannot reach the server.
- Setting a site or trust is refused: an app running there could no longer stay under its own rules. Change where that app runs first.

## Details

- The server runs the cell itself (its own services, the console, the sign-in) and can run apps; machines you add run apps only. The server can never be removed. A cell installed on a single machine for testing takes no more machines.
- Ubuntu 22.04 and Debian 12 or 13 get a warning and should work. The join command checks memory, disk and system before it changes anything. A machine with another processor type than the others runs only the apps whose images exist for it.
- Open the ports in the machine's own firewall and in your provider's firewall if it has one. Without them the join works, but the machines cannot share images or traffic.
- The key ends the moment a machine has joined with it; the drawer says until when it works.
- **Room** asks for a machine when apps need more than 80 percent of the cell's memory or processor at their peak (what the apps reserve, or the most the machines used at once over the last 7 days), when a disk is more than 65 percent full or will reach 75 percent within 30 days (at 75 percent the storage stops placing data there), or when a machine's apps would not fit on the others if it failed. A dashed line on a bar marks the limit.
- A card also shows the machine's site, trust and processor type, and its address and system; **Details** shows its Kubernetes version. **Span** switches its charts between hour, day and week; a mark on a chart is a change (an update, a restart, a restore). Other tags: **leaving** while it is removed, **gone** once declared gone. **planned work**, **updating** and **restarting** mean planned work on it (Guide: Plan work on a machine).
- **Site** takes up to 63 characters; empty means no site, and sites used before are offered as you type. A machine cannot claim a site or trust for itself. Everyone who can read the cell sees Machines; adding, describing and removing are for admins.
- The standby of the platform database takes about 150 MB of memory on the machine it runs on, at most 512 MB for the database itself, and its own copy of the records. A commit waits for it while it runs, so a takeover loses no change; while it is down, the server goes on alone and the cell's health says so.
- Scripts and agents use `createJoin`, `listNodes`, `nodeUsage` (a machine's use over an hour, day or week), `capacity` and `describeMachine`.
