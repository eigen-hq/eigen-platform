> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Add a machine

Give the cell more room with another server of yours, and say where it stands.

The cell runs on one machine or several: servers of yours, rented at a hoster, in your office or virtual. Add one when the cell asks for more room, or so your apps survive the loss of a machine: with two, each keeps a second copy of its data.

## Check whether you need one

1. Open Machines, `https://console.cell.example.com/machines`.
2. Look at the picture: each machine is a box you look into from above, at the site it stands in: a block for each core of its processor, its memory and its disk. Its apps stand under it, and where its memory is nearly full, **Free up memory**: an agent then moves an app to a machine with room. A machine with twice as much is drawn twice as large, and each is as full as it is right now. Tap a box for its last 24 hours and its details.
3. **What if one fails?** marks each machine the others could stand in for with a check, and one they could not with a warning. Press one: you see which of its apps start again on the others, which come back from a backup, and which would find no place.
4. **How busy** shows the load of all processors over the last 24 hours, **Room for more** how much is promised to apps, how much is free, and how busy it got at most. When the room is short, the agent says so on top and offers **Add a machine**.

Nothing moves by itself because of it: you add a machine, or ask an agent to move an app to one with room. On a hosted plan with a budget the cell books the machine by itself (see below).

## Add a machine

Before you start: you need an admin role and a machine with Ubuntu 24.04 LTS or 26.04 LTS, x86_64 or arm64, at least 2 GB of memory, 15 GB of free disk and root access. Ubuntu LTS is the machine's operating system: when you order one, you pick it from a list there.

1. Make sure the new machine reaches the cell's first machine, the server. In one private network (a hoster's private network, a LAN or a VPN) nothing more is needed. Without one, open TCP 6443 and UDP 51820 on every machine, only for the addresses of the other machines, never to the whole internet.
2. Under Machines, press **Add a machine**, the free place beside your machines, then **I have one**. Under **Run one line on it** it shows a command and a join key, with **Copy** and **Copy key**. On a hosted plan you book it instead (see below).
3. On the new machine, open its window for commands, the terminal, as root (most hosts have a button for it on the machine's page, often called Console), or as a user who may use `sudo`. It must be a terminal you are looking at, not an automated step.
4. Run `curl -fsSL https://api.cell.example.com/v0/nodes/join.sh | bash`.
5. When it asks for the join key, paste it. Nothing shows as you type.

Result: the machine shows up on Machines within a few minutes, and the page says so; its first charts come some minutes later. New apps go to it before the server.

## Book one on a hosted plan

Before you start: you need an admin role, and the mail address of somebody who may order for your company.

1. Under Machines, press **Add a machine**. It shows the machine that fits what the cell needs, with its price a month.
2. Press **Go on at** with your host's address. It costs nothing until you confirm there.
3. Confirm on your host's page, and come back.

Result: the machine shows as on its way, and joins by itself some 10 minutes later. You can close everything meanwhile. If it gets stuck, your host knows and looks after it; you pay from when it is in the cell. To give it back, remove it ([Remove a machine](https://get.eigen-platform.com/docs/guide/remove-machine.md)): your host then deletes it and its cost ends.

Where your host takes no bookings from the cell, **Add a machine** leads to your plan's page.

## Let the cell book by itself

You say once how much more machines may cost a month. When the cell is short of room for an hour, or an app you want waits for room, it books the machine that fits, and a mail says so.

1. Under Machines, in **Room for more**, press **Set a budget**.
2. Go on to your host's page, choose an amount there and confirm.

Result: the line in **Room for more** says up to how much the cell books. All booked machines together never cost more than that. When the next one would be beyond it, the page says so and offers **Raise the budget**.

To end it, press **Change**, then **Stop booking by myself**. What is booked stays until you remove it.

## What runs only while there is room

Your apps get the memory first. Three services of the cell run only where memory is left for them: **Malware scan** (files and mail), **Voice input** (the microphone in the ask box) and **Read aloud** (my answers, spoken). A new cell starts without them: the malware scan comes with the first mailbox or the first app that has its files checked, the other two once you pick them in the first setup, press **Turn on**, or install an app that needs them. On a small server some of them then wait. That is no fault, and everything else works.

1. Open Machines and press **Runs while there is room**. Each of the three says whether it runs, waits or is off, and what you go without meanwhile.
2. A waiting one starts by itself once a machine has room with a fifth of its memory to spare: after you add a machine, or remove an app nobody needs.
3. To have it at once, press **Turn on anyway**, read what it means for your apps, and press **Turn it on anyway**. It shows only where a machine has the memory at all.
4. To do without it, press **Turn off** (or **Go without it** while it waits). **Turn on** brings it back.

Result: within a minute or two the row says how it is. What you chose stays, also after an update: only you change it. What you did not choose the cell decides: when the apps on a machine need the room, voice input and reading aloud stop and wait again.

## Say where it stands

1. Tap the machine.
2. Under **Where it stands**, press **Change**.
3. Fill in the site: a short name for where it stands, such as a country, a city, an office or the hoster. Machines with the same name are one site.
4. Tick **Trusted with sensitive data** when you own the machine or trust its hoster with sensitive data.
5. Press **Save**.

Result: nothing moves. Apps use the two facts when you choose where they run ([Choose where an app runs](https://get.eigen-platform.com/docs/guide/placement.md)).

## Good to know

- When memory is short, the malware scan goes before voice input, and voice input before reading aloud. On a server of 8 GB alone, none of the three may find room; from 16 GB on, all three run beside a handful of apps.
- The cell runs only what is used. Its mail server, its file storage for apps and its call server also start with the first app or person that needs them, and stop again when nobody does.
- Backups, restores and updates never wait for memory: the cell's own work fits also on a machine that is full.
- Agents and people's assistants read this with `listExtras`. An admin sets it (`setExtra`; the malware scan with `setMalwareScanner`).

- A join key is secret and works for one machine, for one hour. To add several machines, add them one after another, each with a new key.
- Agents tell you which machine to add, but adding one stays with you, because it costs money. With a budget the cell does it by itself, one machine at a time.
- If the apps would not fit on the others should a machine fail, the cell only recommends one more, also with a budget.
- With a second machine the cell keeps a standby of its own records on it. If the server's database stops, or the machine it runs on, the standby takes over within a minute and changes go on; nobody restarts anything.
- With a second machine the cell's API, which the console and the agents talk to, runs twice, once on each machine where there is room. If one stops or its machine goes away, the other answers at once; a task you follow keeps showing what its agent says. The server still holds the sign-in and the cell's control, so the cell needs the server itself.

## If it does not work

- The machine does not appear: the key expired, the machine cannot reach the server on TCP 6443, or the check refused it (memory, disk). The join prints the reason. Fix it and run the command again with a new key.
- **does not answer** on a machine: the machine does not answer, and apps on it may be down or waiting. Look at it at your hoster: is it running, can it reach the server. If it will not come back, see [Remove a machine](https://get.eigen-platform.com/docs/guide/remove-machine.md).
- **disk filling up** on a machine: its disk is 85 percent full, or full within two weeks at this pace. Old versions of apps do not count for how fast it fills: the machine removes them by itself. **See what helps** opens Storage, which recommends one thing. The warning under the cell's health says the same at the same time. Already at 75 percent a machine takes no new app and gives none more room; what runs there goes on. A failure the cell found on it that lasted shows in its details and in the headline ([Read the health of the cell](https://get.eigen-platform.com/docs/guide/health.md)).
- "The system's disk of machine ... fills up": the machine keeps the apps' data on a disk of its own, and it is the other one that fills, with programs, logs and files outside the cell. Free some of it on the machine, or make it bigger at your hoster.
- "A disk of machine ... is failing": the disk says so itself, files on it were damaged, or one of two disks that hold the same data is gone. Have it replaced soon, by your hosting provider or whoever looks after the machine, and look on Backups that the last backups worked. With a second machine, take this one out first ([Remove a machine](https://get.eigen-platform.com/docs/guide/remove-machine.md)). The warning goes by itself: at once when a mirrored disk was replaced and filled again, after the next restart when the system could repair the files.
- A mail says "The disk of the machine is full", with its name: the machine stopped working properly, and it did not restart itself as it otherwise would, because that frees no room and the apps might not come back after it. Remove what nobody needs on Storage ([See how full the storage is](https://get.eigen-platform.com/docs/guide/storage.md)), or make the disk bigger at your hoster. Once there is room again it goes on by itself.
- A machine shows a dash instead of its figures: it reports no load. It usually lacks room or cannot reach the server.
- Setting a site or trust is refused: an app running there could no longer stay under its own rules. Change where that app runs first.

## Details

- The server runs the cell itself (its own services, the console, the sign-in) and can run apps; machines you add run apps and the second copy of the cell's API. The server can never be removed. A cell installed on a single machine for testing takes no more machines.
- Ubuntu 22.04 and Debian 12 or 13 get a warning and should work. The join command checks memory, disk and system before it changes anything. A machine with another processor type than the others runs only the apps whose images exist for it.
- Open the ports in the machine's own firewall and in your provider's firewall if it has one. Without them the join works, but the machines cannot share images or traffic.
- The key ends the moment a machine has joined with it; the page says until when it works.
- A rented virtual machine shows no disks of its own, so the cell learns there only of damaged files; its hoster looks after the disks. On a machine of your own it asks each disk once an hour (`smartctl -H`, which the setup installs), and looks at mirrored disks of Linux (`/proc/mdstat`), not at those of a RAID card.
- The cell asks for a machine, at the top of Machines and on Storage, when apps need more than 80 percent of the cell's memory or processor at their peak (what the apps reserve, or the most the machines used at once over the last 7 days), when a disk is more than 75 percent full or will be within 30 days (from then on it takes no new app and gives none more room; old versions of apps, which the machines remove by themselves, do not count), or when a machine's apps would not fit on the others if it failed.
- A lock on a machine means it is trusted with sensitive data, and a site names the apps that are kept there. Tapped, a machine shows its own load of the last 24 hours, its apps, and below them its address, system, Kubernetes version and processor type. A mark on a chart is a change (an update, a restart, a restore). Other tags: **leaving** while it is removed; **planned work**, **updating** and **restarting** mean planned work on it ([Plan work on a machine](https://get.eigen-platform.com/docs/guide/planned-work.md)).
- A site takes up to 63 characters; empty means no site, and sites used before are offered as you type. A machine cannot claim a site or trust for itself. Everyone who can read the cell sees Machines; adding, describing and removing are for admins.
- Each machine keeps part of its memory for itself and for Kubernetes, more on the server, which also runs the cell's control: on an 8 GB server about 4.5 GB is left for the platform and the apps, on an 8 GB machine you add about 5.5 GB. The platform takes most of the server's share, so a server needs at least 8 GB and 16 GB is recommended. When a machine runs short anyway, the cell stops apps before the machine stalls: first builds and copies, then the apps that use more than they ask for, the platform's own services last, and never the sign-in, the console or its databases. Start names the machine that is **short of memory**, with what uses the most there, and which app was stopped; the ops agent recommends what to do.
- An install the machines have no room for stops before it starts: it says how much memory or disk the app needs against what the machines have, and installs nothing. Add a machine, or remove an app nobody needs, then deploy it again.
- The second copy of the API takes about 160 MB of memory on its machine, at most 256 MB. A machine without that room leaves it beside the first on the server rather than stop an app; the next update of the cell spreads them again. On a single machine the API runs once: a second copy there would protect against nothing a restart does not fix within seconds.
- The standby of the platform database takes about 150 MB of memory on the machine it runs on, at most 512 MB for the database itself, and its own copy of the records. A commit waits for it while it runs, so a takeover loses no change; while it is down, the server goes on alone and the cell's health says so.
- Scripts and agents use `listBookings` (what is booked, and the budget), `bookMachine`, `askMachineBudget`, `endMachineBudget`, `createJoin`, `listNodes`, `nodeUsage` (a machine's use over an hour, day or week), `capacity` and `describeMachine`.
