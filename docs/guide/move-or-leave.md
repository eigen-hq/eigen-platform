> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Move the whole cell to a new server, or leave for good

The plan first, then each step from the final export to the proof that nothing of the cell is left on the old machines.

Use this when the company moves its cell to a new server (its own, a host's, or from a host to its own), or leaves the platform for good. The cell works out the plan from what it holds, before anything changes: what goes along, about how long people wait, what they notice, what is at risk and what does not move. Then it walks you through the steps.

Before you start: you need an admin role and a backup target (see [Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md)). The move travels as an export in that target.

## See the plan

1. Open Backups, `https://console.cell.example.com/backups`, and press **Move to a new server**, or **Leave, stop or delete** and there **Leave for good**.
2. You can switch between moving and leaving at the top.
3. Read the plan: what goes along, what **People notice**, how long they wait, **What can be lost**, and **What does not move**. Nothing has changed yet.

You can also ask in the ask box, for example "we want to move to a new server, what does that mean for us?" The agents read the same plan (`moveOutPlan`).

## Before the day of the move

The first two can take days, so start them early. Nothing here touches the running cell.

- Get the new server: Ubuntu 24.04 or 26.04, at least as much memory and disk as the cell has now, and the ports open. The installation guide has every step: `https://get.eigen-platform.com/docs/setup/server/`.
- With the cell's own mail server: at the new server's provider, set the reverse DNS of the new address to `mail.cell.example.com` and have outgoing mail on port 25 opened. Neither moves along, because both belong to the address. How: `https://get.eigen-platform.com/docs/setup/mail/`.
- Have the backup target's login at hand. The new cell has to read the folder the old one writes to, so give it the same login. A new sub-account that sees only its own folder does not find the export.
- Keep the emergency sheet at hand ([Restore a lost cell](https://get.eigen-platform.com/docs/guide/lost-cell.md)), and tell people when it starts.

## Move to a new server

1. Take the final export. Press **Export now** in the first step. Tell people to stop working: what they change after it stays behind. From this moment on, mail from outside waits at its senders: the cell's own mail server answers them "try again later", so no mail stays behind here. The step is done once an export from the last day is complete.
2. Copy the command of the step "Install the cell on the new server" to a place outside the cell, and with it where the backups go, as Backups shows it: the next step takes this console away.
3. Point the address at the new server. With a domain of your own, set the record `*.cell.example.com` to the new server's address at your DNS provider. Records of single names, such as `mail` or `console`, go before the star: change those that lead to the old server too. With a name from the naming service, press **Download names.env** in this step instead and put the file on the new server as `/etc/cell/names.env` (the step shows the command), or give its lines to the host that installs the cell for you: the installation takes the name over, and the old cell leaves it alone from then on. Whoever has this file decides where your address leads, so give it to nobody else. Once the address leads to the new server, the old console is away.
4. Install the cell on the new server with the command from the step, or let your host install a cell with your address. Open the link it ends with and make your account. Use another mail address than before, also with another part before the @: otherwise your old account counts as here already, stays behind, and your apps do not know you. After the move, sign in with the old one and remove this one. When it asks what your company does, press **Look around first**. Then set the backup target under Backups: the same place and login as before, but under **Folder** a new name, such as `cell.example.com-2`. With cloud storage, also enter the bucket of the old cell under **Change**, or the new cell makes one of its own. The old folder is locked with the old cell's backup key, so the new cell cannot add its backups there. It finds the export all the same. A host can also have the new cell bring everything in while it installs (`CELL_MOVE_IN`, see the installation guide): then the next step happens by itself, everyone gets their invite by mail, and the admins get a mail that says what came and what is missing.
5. Bring everything in: Backups, **Restore something**, **Everything**, **Bring a cell here**. Press **Look inside** at your export, **Bring it all in**, then **Send the invites** ([Take everything out, or move to another cell](https://get.eigen-platform.com/docs/guide/move-out.md)). Everyone chooses a new password and connects their phone again. Who has only a mailbox on this cell gets no mail: the list shows a one-time password for them to hand over. Mail apps need a new mail password. Each app ends with its receipt. The mail that waited arrives by itself, mostly within hours.
6. Look at your mail, only with the cell's own mail server. Open Mail in the new console: it checks each record of your domain. The one for DKIM is new, because that key never leaves a cell, and the one for SPF names the new address if yours lists addresses. Change what is not **Set** ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)).
7. End the cell here, once everything runs over there. On the old server, run `sudo cell-remove --purge`. It takes the cell off the machines that joined first, then off the server, and ends with its proof that nothing of the cell is left there. The backups stay in their old folder, and only the old emergency sheet opens them: keep it as long as you may want something from before. Then delete the export from the backup target: it is not encrypted.

Result: the cell runs on the new server under the same address, with every app and its data, the people with their accounts and groups, the mailboxes, the knowledge and the settings. People wait about as long as the plan says, from the final export until the new cell runs.

## When somebody hosts the cell for you

The plan is the same, with three differences:

- Where your backups lie in the host's storage, the plan starts with a backup target of your own: that storage ends with your plan, and the final export with it. Press **Choose a place of your own**, and the step goes away once the backups go there.
- You need no access to the server. The cell's name, if it has one from the naming service, is a file you download in the plan.
- Instead of removing the cell yourself, you end the plan at your host in the last step. The host then deletes the cell with its servers. If a machine of your own joined the cell, run `sudo cell-remove` on it before.

If you take over the server with the cell on it and only the host leaves, the host runs the installation once more with `CELL_HOSTING=none`. Its plan and its support account are then gone from the cell, and the run lists what may still belong to the host: SSH keys on the machine, the backup target and the mail server's login. Replace those that are not yours.

## Stay after all

Until you end the old cell, you can stay.

1. Point the address back, if you changed it already; the old console opens again then. With a domain of your own, set the record to the old server again. With a name from the naming service that the new server already took over, run `sudo k3s kubectl -n cell-system delete configmap cell-names-address` on the old cell's first machine: it takes the name back within ten minutes, and the new server leaves it alone.
2. Press **Take mail again**, on Mail, in your inbox or in the first step of the plan. The mail that waited comes here.

## Leave for good

1. Take the final export, as above.
2. Keep the export where you want it. It stays in your backup target under `exports/`; **Download** gives it as one zip. Its `README.md` says what is where, in formats any computer opens, and each app's `kubernetes.yaml` how it ran: any Kubernetes, or Podman on one machine, runs it without the platform.
3. Point your mail elsewhere (only with the cell's own mail server): set the MX record of your mail domain to your new mail provider within a day or two, because senders keep trying only for a few days. The mail that waits goes there by itself. Bring the mailboxes there from the export's `mail/` folder (Apple Mail and Thunderbird import mbox files).
4. Remove the cell from your servers: run `sudo cell-remove --purge` on the server, or press **Or do it from here** ([Stop or delete the cell](https://get.eigen-platform.com/docs/guide/end-the-cell.md)). It takes the cell off the machines that joined too.

Result: nothing of the cell is left on your machines; the export in your backup target holds everything the company had.

## What cell-remove does

`sudo cell-remove` first asks what should go: only the cell, the data on the servers too, or the backups as well ([Stop or delete the cell](https://get.eigen-platform.com/docs/guide/end-the-cell.md)). `--purge` is the second. Then it says what it removes and asks you to type a word. It takes a few minutes: Kubernetes and every container, the apps' data on that machine, the cell's services, firewall rules, kernel settings, the packages the installation added, and every file of the cell, the program itself last. Then it checks the machine on its own (files, services, firewall, network links, mounts, processes, storage sessions, packages) and ends with:

```
  ✓ Nothing of the cell is left on this machine
```

`sudo cell-remove --check` only says what of the cell is still on a machine, at any time.

A machine that joined and does not answer, for example because it is off, is named at the end: run `sudo cell-remove` on it once it is back.

Warning: with `--purge` the whole cell ends for good, and the data on its machines goes with it. Keep a complete export first. To remove one machine while the cell goes on, use Machines instead, which moves its apps off first ([Remove a machine](https://get.eigen-platform.com/docs/guide/remove-machine.md)).

## If it does not work

- The final export failed or holds no complete copy of an app: the plan names it under **What can be lost**. Fix that app, then export again.
- The new cell says "Update this cell first, then bring the export in": the old cell runs a newer version of the platform. Update the new cell, then look inside again. The other way round needs nothing: an export of an older version comes in as it is. Only exports from the platform's first weeks are too old, because they do not hold the apps' keys: make a new one on the old cell.
- The new cell does not get its certificates: the record of your domain does not point at the new server yet. Check it, then run the installation again.
- The export says the mail server does not put mail off: nothing started, and mail arrives as before. Look at Mail, `https://console.cell.example.com/mail`, then press **Export now** again.
- The new server restarted while everything came in: the move goes on by itself within two minutes, and nothing comes in twice. After three restarts it stops and says so: press **Start it again**, and it takes only what is not there yet.
- The admins get a mail "Another server holds the cell's name": the new server took the name over, as planned. End the old cell with `sudo cell-remove`, or see Stay after all.
- cell-remove says something is still here: it names each thing. Run `sudo cell-remove --purge --yes` again; if it stays, restart the machine and run `sudo cell-remove --check`.

## Details

- Passwords and second factors never leave a cell: on the new cell each person sets new ones from an invite, and apps know everyone as before.
- Mail from outside waits at the sender's mail server from the final export on, which tries again for a few days, some for only one, and arrives once the address leads to the new cell. Your people's mail apps still send and read on the old cell; what they send after the export goes out, but its copy stays there. After a day of waiting, the health check mails the admins, so nobody forgets it.
- In its first week a new cell also answers "try again later" for addresses it does not have, instead of sending such mail back: its people may still be on their way. After that week, mail to an unknown address goes back to its sender as usual.
- The host's support account never moves with the cell.
- The kernel limits the cell raised (network buffers, file watches) go back to the system's at the machine's next restart.
