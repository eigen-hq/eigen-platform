---
title: "Move the whole cell to a new server, or leave for good"
summary: "The plan first, then each step from the final export to the proof that nothing of the cell is left on the old machines."
area: Data and backups
order: 6
icon: out
page: /backups
---

Use this when the company moves its cell to a new server (its own, a host's, or from a host to its own), or leaves the platform for good. The cell works out the plan from what it holds, before anything changes: what goes along, about how long people wait, what they notice, what is at risk and what does not move. Then it walks you through the steps.

Before you start: you need an admin role and a backup target (see Guide: Set where backups go). The move travels as an export in that target.

## See the plan

1. Open Backups, `https://console.{{domain}}/backups`, and find **Take it along**.
2. Press **Move to a new server** or **Leave for good**. You can switch between the two at the top.
3. Read the plan: what goes along, how long people wait, **People notice** and **At risk**, and **What does not move**. Nothing has changed yet.

You can also ask in the ask box, for example "we want to move to a new server, what does that mean for us?" The agents read the same plan (`moveOutPlan`).

## Move to a new server

1. Take the final export. Press **Export now** in the first step. Tell people to stop working: what they change after it stays behind. The step is done once an export from the last day is complete.
2. Get the new server ready, as for the first installation (see the installation guide): Ubuntu 24.04, at least as much memory and disk as the cell has now, and the ports open.
3. Point the address at the new server. With a domain of your own, set the record `*.<your domain>` to the new server's address at your DNS provider. With a name from the naming service, copy `/etc/cell/names.env` from the old server to the new one instead (root only): the name moves with it. From here on, the old console is away.
4. Install the cell on the new server with the command the step shows (**Copy**), or let your host install a cell with your address. Give it the same backup target in its console under Backups.
5. Bring everything in, in the new console: Backups, **Bring a cell here**, your export, **Bring it all in**, then **Send the invites** (Guide: Take everything out, or move to another cell). Each app ends with its receipt.
6. End the cell here. On each old machine, in the order the step shows (the joined ones first, the server last), run `sudo cell-remove`. Each ends with its proof that nothing of the cell is left there.

Result: the cell runs on the new server under the same address, with every app and its data, the people with their accounts and groups, the mailboxes, the knowledge and the settings. People wait about as long as the plan says, from the final export until the new cell runs.

## Leave for good

1. Take the final export, as above.
2. Keep the export where you want it. It stays in your backup target under `exports/`; **Download** gives it as one zip. Its `README.md` says what is where, in formats any computer opens, and each app's `kubernetes.yaml` how it ran: any Kubernetes, or Podman on one machine, runs it without the platform.
3. Point your mail elsewhere (only with the cell's own mail server): set the MX record of your mail domain to your new mail provider first, and bring the mailboxes there from the export's `mail/` folder (Apple Mail and Thunderbird import mbox files).
4. Remove the cell from your servers: `sudo cell-remove` on each machine, the joined ones first and the server last.

Result: nothing of the cell is left on your machines; the export in your backup target holds everything the company had.

## What cell-remove does

`sudo cell-remove` first says what it removes and asks you to type `remove`. It takes about a minute: Kubernetes and every container, the apps' data on that machine, the cell's services, firewall rules, kernel settings, the packages the installation added, and every file of the cell, the program itself last. Then it checks the machine on its own (files, services, firewall, network links, mounts, processes, storage sessions, packages) and ends with:

```
  ✓ Nothing of the cell is left on this machine
```

`sudo cell-remove --check` only says what of the cell is still on a machine, at any time.

Warning: on the cell's server it ends the whole cell for good, and data on that machine goes with it. Keep a complete export first. To remove one machine while the cell goes on, use Machines instead, which moves its apps off first (Guide: Remove a machine).

## If it does not work

- The final export failed or holds no complete copy of an app: the plan names it under **At risk**. Fix that app, then export again.
- The new cell does not get its certificates: the record of your domain does not point at the new server yet. Check it, then run the installation again.
- The name from the naming service went back to the old server: the old cell points it back once a day while it runs. Run `sudo cell-remove` there.
- cell-remove says something is still here: it names each thing. Run `sudo cell-remove --yes` again; if it stays, restart the machine and run `sudo cell-remove --check`.

## Details

- Passwords and second factors never leave a cell: on the new cell each person sets new ones from an invite, and apps know everyone as before.
- Mail sent to the cell while it is away waits at the sender's mail server, which tries again for days, and arrives once the new cell answers. Mail that reaches the old cell after the final export stays there.
- Where the cell is hosted for you, the plan ends with ending your plan at your host; the host's support account never moves with the cell.
- The kernel limits the cell raised (network buffers, file watches) go back to the system's at the machine's next restart.
