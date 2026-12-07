# Guide: Add or remove a machine

The cell runs on one machine or several; more machines give the apps more room. Machines, `https://console.{{domain}}/machines`, shows each machine with its state and load, and how much room the cell has left (**Room**: memory and processor, hot above 80 percent).

Add a machine (a server):

1. Get a machine: Ubuntu 24.04 LTS or 26.04 LTS, x86_64 or arm64, at least 2 GB of memory and 15 GB of free disk, with root access over SSH. In the same private network as the cell's first machine it needs no open ports. Without a private network, the machines talk over their public addresses: open TCP 6443 and 5001 and UDP 51820 on every machine, only for the addresses of the other machines, in the machine's own firewall and in your provider's firewall, if it has one. The join works without them, but the machines then cannot share images.
2. Under Machines, press **Add a machine**. The console shows a command and a join key.
3. On the new machine, as root in a terminal, run the command. It is `curl -fsSL https://api.{{domain}}/v0/nodes/join.sh | bash`. Paste the join key when it asks for it.

The machine joins, links up with the others and shows up on Machines within a few minutes. A join key works for one machine and for one hour: add machines one after another, each with a new key. A cell installed on a single machine for testing takes no more machines.

Describe a machine: **Edit** on a machine sets its **Site**, a name for where it stands, and whether you trust it with sensitive data (we own it, or we trust its hoster). An app's page then lets you keep the app at one site or on trusted machines only (**Where it runs**, **Ask to move it**); the move waits for an approval, and the app is down for about a minute while it restarts.

Remove a machine: **Remove** on a machine first shows the plan: how long it takes, how much data moves to the other machines, which apps move where. Press the confirmation to start. While it leaves, **Keep this machine** stops it. When everything moved off, the machine leaves the cell within a minute or two, and you can cancel it at your hoster. The cell's first machine (the server) cannot be removed.

A machine that is gone for good (it burned, the hoster deleted it): after it was not ready for 30 minutes, **Machine is gone** and **Yes, it is gone** tell the cell. Apps whose data lived only on that machine come back from their newest backup; data without a backup starts empty.

Ask the agents: "which machines are nearly full?" or "do we need another machine?" in the ask box on Overview. They read the machines and their load (`listNodes`, `nodeUsage`, `capacity`) and the plan of a removal (`removalPlan`); adding and removing a machine stays with an admin.
