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
2. Look at the picture: each machine is a box at the site it stands in, with its apps inside and three round vessels for how full its processor, memory and disk are. Tap a box for its last 24 hours and its details.
3. **What if one fails?** marks each machine the others could stand in for with a check, and one they could not with a warning. Press one: you see which of its apps start again on the others, which come back from a backup, and which would find no place.
4. **How busy** shows the load of all processors over the last 24 hours, **Room for more** how much is promised to apps, how much is free, and how busy it got at most. When the room is short, the agent says so on top and offers **Add a machine**.

Nothing moves by itself because of it: you add a machine, or ask an agent to move an app to one with room.

## Add a machine

Before you start: you need an admin role and a machine with Ubuntu 24.04 LTS or 26.04 LTS, x86_64 or arm64, at least 2 GB of memory, 15 GB of free disk and root access.

1. Make sure the new machine reaches the cell's first machine, the server. In one private network (a hoster's private network, a LAN or a VPN) nothing more is needed. Without one, open TCP 6443 and 5001 and UDP 51820 on every machine, only for the addresses of the other machines, never to the whole internet.
2. Under Machines, press **Add a machine**, the free place beside your machines, then **I have one**. Under **Run one line on it** it shows a command and a join key, with **Copy** and **Copy key**. On a hosted plan, **Add a machine** leads to your plan's page instead, and says what one more machine costs a month when your host names a price.
3. On the new machine, open a terminal as root, or as a user who may use `sudo`. It must be a terminal you are looking at, not an automated step.
4. Run `curl -fsSL https://api.{{domain}}/v0/nodes/join.sh | bash`.
5. When it asks for the join key, paste it. Nothing shows as you type.

Result: the machine shows up on Machines within a few minutes, and the page says so; its first charts come some minutes later. New apps go to it before the server.

## Say where it stands

1. Tap the machine.
2. Under **Where it stands**, press **Change**.
3. Fill in the site: a short name for where it stands, such as a country, a city, an office or the hoster. Machines with the same name are one site.
4. Tick **Trusted with sensitive data** when you own the machine or trust its hoster with sensitive data.
5. Press **Save**.

Result: nothing moves. Apps use the two facts when you choose where they run (Guide: Choose where an app runs).

## Good to know

- A join key is secret and works for one machine, for one hour. To add several machines, add them one after another, each with a new key.
- Agents tell you which machine to add, but adding one stays with you, because it costs money and widens the cell.
- With a second machine the cell keeps a standby of its own records on it. If the server's database stops, or the machine it runs on, the standby takes over within a minute and changes go on; nobody restarts anything.
- With a second machine the cell's API, which the console and the agents talk to, runs twice, once on each machine where there is room. If one stops or its machine goes away, the other answers at once; a task you follow keeps showing what its agent says. The server still holds the sign-in and the cell's control, so the cell needs the server itself.

## If it does not work

- The machine does not appear: the key expired, the machine cannot reach the server on TCP 6443, or the check refused it (memory, disk). The join prints the reason. Fix it and run the command again with a new key.
- **does not answer** on a machine: the machine does not answer, and apps on it may be down or waiting. Look at it at your hoster: is it running, can it reach the server. If it will not come back, see Guide: Remove a machine.
- **disk filling up** on a machine: its disk is 65 percent full, or fills so fast that it reaches 75 percent within two days. At 75 percent the storage places no new data there. The headline says when it gets there; **See what can go** opens what you can remove on Storage, and Ops recommends the one thing that helps most. A failure the cell found on it that lasted shows in its details and in the headline (Guide: Read the health of the cell).
- A machine shows a dash instead of its figures: it reports no load. It usually lacks room or cannot reach the server.
- Setting a site or trust is refused: an app running there could no longer stay under its own rules. Change where that app runs first.

## Details

- The server runs the cell itself (its own services, the console, the sign-in) and can run apps; machines you add run apps and the second copy of the cell's API. The server can never be removed. A cell installed on a single machine for testing takes no more machines.
- Ubuntu 22.04 and Debian 12 or 13 get a warning and should work. The join command checks memory, disk and system before it changes anything. A machine with another processor type than the others runs only the apps whose images exist for it.
- Open the ports in the machine's own firewall and in your provider's firewall if it has one. Without them the join works, but the machines cannot share images or traffic.
- The key ends the moment a machine has joined with it; the page says until when it works.
- The cell asks for a machine, at the top of Machines and on Storage, when apps need more than 80 percent of the cell's memory or processor at their peak (what the apps reserve, or the most the machines used at once over the last 7 days), when a disk is more than 65 percent full or will reach 75 percent within 30 days (at 75 percent the storage stops placing data there), or when a machine's apps would not fit on the others if it failed.
- A lock on a machine means it is trusted with sensitive data, and a site names the apps that are kept there. Tapped, a machine shows its own load of the last 24 hours, its apps, and below them its address, system, Kubernetes version and processor type. A mark on a chart is a change (an update, a restart, a restore). Other tags: **leaving** while it is removed; **planned work**, **updating** and **restarting** mean planned work on it (Guide: Plan work on a machine).
- A site takes up to 63 characters; empty means no site, and sites used before are offered as you type. A machine cannot claim a site or trust for itself. Everyone who can read the cell sees Machines; adding, describing and removing are for admins.
- Each machine keeps part of its memory for itself and for Kubernetes, more on the server, which also runs the cell's control: on an 8 GB server about 4.5 GB is left for the platform and the apps, on an 8 GB machine you add about 5.5 GB. The platform takes most of the server's share, so a server needs at least 8 GB and 16 GB is recommended. When a machine runs short anyway, the cell stops apps before the machine stalls: first builds and copies, then the apps that use more than they ask for, the platform's own services last, and never the sign-in, the console or its databases. Start names the machine that is **short of memory**, with what uses the most there, and which app was stopped; the ops agent recommends what to do.
- An install the machines have no room for stops before it starts: it says how much memory or disk the app needs against what the machines have, and installs nothing. Add a machine, or remove an app nobody needs, then deploy it again.
- The second copy of the API takes about 160 MB of memory on its machine, at most 256 MB. A machine without that room leaves it beside the first on the server rather than stop an app; the next update of the cell spreads them again. On a single machine the API runs once: a second copy there would protect against nothing a restart does not fix within seconds.
- The standby of the platform database takes about 150 MB of memory on the machine it runs on, at most 512 MB for the database itself, and its own copy of the records. A commit waits for it while it runs, so a takeover loses no change; while it is down, the server goes on alone and the cell's health says so.
- Scripts and agents use `createJoin`, `listNodes`, `nodeUsage` (a machine's use over an hour, day or week), `capacity` and `describeMachine`.
