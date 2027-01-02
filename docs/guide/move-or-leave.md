> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Move the whole cell to a new server, or leave for good

Everything comes along: apps, data, people with their passwords, mail. One page has each step.

Use this when the company moves its cell to a new server, or leaves the platform for good. The cell works out the plan from what it holds, before anything changes: what goes along, how long people wait, what they notice and what stays.

You only need more room? You need not move. Most providers make a server bigger in place: back up, shut it down, pick the next size, start it; address and data stay. Or add a second one ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)).

Before you start: you need an admin role and a backup target (see [Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md)). The new server starts from what lies there.

## See the plan

1. Open Backups, `https://console.cell.example.com/backups`, and press **Move to a new server**, or **Leave, stop or delete** and there **Leave for good**.
2. Read the plan: **Details** has what everyone notices and what stays behind. One step is open at a time; press another to read it. Nothing has changed yet.

You can also ask in the ask box, for example "we want to move to a new server, what does that mean for us?" The agents read the same plan (`moveOutPlan`).

## What comes along

The address, all apps with their data and keys, also the ones built in the cell, people with their passwords and phones, mailboxes, knowledge, settings and backups. Mail from outside waits meanwhile and arrives on the new server.

People's own assistants come along with their conversations, memory, what they learned and their settings. Each person signs theirs in again on the new server and connects its tools again. What it signed in to in its browser and programs it installed stay behind.

Two more things stay: apps a person tries alone, and an app's place. If an app was kept on machines in one site or on trusted ones and the new cell has none, it runs on the machines there are. The mail at the end names it.

The apps are away from the moment the cell shuts them until the new server is up, about an hour. Choose an evening.

## Step 1: Get the new server

This can take days, so start early. The plan says how much memory and disk it needs and which ports. Every step: `https://get.eigen-platform.com/docs/setup/server/`.

The day before, set the TTL of your domain's entries to 300 seconds or "5 minutes": then everyone finds the new server within minutes. Want to see first whether everything arrives? Rehearse it under a test address: `https://get.eigen-platform.com/docs/setup/try-first/`.

With the cell's own mail server, set the reverse DNS of the new address at its provider to `mail.cell.example.com` and have outgoing mail on port 25 opened: enter the address in the plan, then **Set reverse DNS** and **Open port 25** show what to enter where. Neither moves along, because both belong to the address. How: `https://get.eigen-platform.com/docs/setup/mail/`.

## Step 2: Save the page for the new server

Press **Download the page** and save it on your own computer. It has every further step, the command and the code, and the console is away while you need them. Your emergency sheet does not replace it: it lacks the DNS entries. If those or the place of your backups change afterwards, the plan asks you to save it again.

Warning: whoever has the page can read all your backups. Send it to nobody.

Then tell your people: pick the day and time in the plan and press **Send the mail**. Everyone reads when the apps are away and for how long. **Another time** and **Tell them it is off** reach the same people.

## Step 3: Start the move

1. Press **Start the move**. If the cell keeps DNS entries itself, enter the new server's address: it changes those and names the ones left to you (Step 4).
2. Press **Start the move now**. The cell backs up every app while everyone works, then shuts the apps, saves what changed since and stops. You see how far it is.

Something came up? Press **Stay here after all**: the apps open again and mail comes in. If a backup fails, the cell stops the move by itself and says why.

## Step 4: Change your DNS entries

The plan and the page list each entry with what it says now. At your DNS provider, put the new server's address in its place. Is there an AAAA record too? Set it to the new server's IPv6 address, or delete it: an old one stops the certificates. A name from the naming service moves by itself.

## Step 5: Start the new server

1. On the new server, run the command from the page and paste the code when it asks.
2. Open the console as always and sign in as before. Backups shows how the apps arrive, and the admins get a mail once all are there.
3. There, press **Download the new sheet** and keep it in place of the old one.

## Step 6: Delete the old server

Take a week, and look first: you and one colleague can sign in, each app shows what you last worked on, a mail arrives and one gets out, and Backups says that everything is backed up. The old server stands still meanwhile and keeps everything.

1. Sign in to the old server and type `hostname -I`. If the new server's address stands there, stop: you are on the wrong one.
2. Run `sudo cell-remove --purge`. It ends with its proof that nothing of the cell is left there. Did other machines join the old cell? Run it on each of them too; the page names them.
3. Cancel the old server at its provider. Until then you keep paying.

Warning: never choose to delete the backups too. The new server goes on with them.

## Stay after all

Until you delete the old server, you can go back.

1. Stop the new server at its provider.
2. Put the old address back in your DNS entries.
3. On the old server, run the installation command from the page. It comes back with everything as it was when it stopped.

What people did on the new server, and mail that arrived there, stays there.

## Move with an export

Take this way when the cell gets a new address, or when a host installs the new cell and brings the backup storage. In the plan, press **Move with an export**. People then set new passwords, apps built in the cell stay behind, and people's own assistants come along only with the backup key of the old cell, from its emergency sheet.

### Take the final export

1. Tell people to stop working. What they change from now on stays behind.
2. Press **Export now** in the first step of the plan. Mail from outside waits meanwhile.
3. Follow the plan: point the address at the new server and install there.
4. Open the link the installation ends with and make an account for the move. Use another mail address than before, also with another part before the @. With the same one, your old account counts as here already and stays behind.

### Connect the backup storage

1. In the new cell, open Backups and press **Choose a place**, then **Set a target**.
2. Press **I have room elsewhere**, and enter the same storage and the same login as in the old cell. A new sub-account that sees only its own folder does not find the export.
3. Only with cloud storage: press **Change** and enter the old cell's bucket too.
4. Press **Check and use**.

### Bring everything in

1. Under Backups, press **Restore something**, then **Everything**, then **Move or bring a cell here**, and find **Bring a cell here**.
2. Press **Look inside** at your export. You see what comes along. For the assistants, enter the **Backup key** of the old cell and press **Unlock**.
3. Press **Bring it all in** and wait until each app is there. You can close the page.
4. Press **Send the invites**. Everyone chooses a new password and connects their phone again. For who has only a mailbox on this cell, the list shows a one-time password: hand it over yourself.
5. Sign in with your old account and remove the one for the move.
6. Deploy the apps that were built in the old cell again ([Bring your own app](https://get.eigen-platform.com/docs/guide/own-apps.md)). Keep the old cell until their data is where you need it.
7. With the cell's own mail server, open Mail and change each record that is not **Set** at your DNS provider. If the old server still sends, for example for your website, name both addresses in SPF. Make new mail passwords for people's mail apps ([Give people a mailbox](https://get.eigen-platform.com/docs/guide/mailboxes.md)).
8. End the old cell with `sudo cell-remove --purge` and delete the export from the storage. Except for the assistants, it is not encrypted.

You want to stay on the old cell? Point the address back and press **Take mail again**, on Mail or in the first step of the plan.

## When somebody hosts the cell for you

You move with an export, with these differences:

- Where your backups lie in the host's storage, the plan starts with a backup target of your own: that storage ends with your plan, and the final export with it. Press **Choose a place of your own**, and the step goes away once the backups go there.
- You need no access to the server. The cell's name, if it has one from the naming service, is a file you download in the plan with **Download names.env**. Put it on the new server as `/etc/cell/names.env` before you install there. Whoever has it decides where your address leads.
- The host can have the new cell bring everything in while it installs (`CELL_MOVE_IN`, with the old backup key in `CELL_MOVE_IN_KEY`). Then everyone gets their invite by mail, and the admins get a mail that says what came and what is missing.
- Instead of removing the cell yourself, you end the plan at your host in the last step. The host then deletes the cell with its servers. If a machine of your own joined the cell, run `sudo cell-remove` on it before.

If you take over the server with the cell on it and only the host leaves, the host runs the installation once more with `CELL_HOSTING=none`. Its plan and its support account are then gone from the cell, and the run lists what may still belong to the host: SSH keys on the machine, the backup target and the mail server's login. Replace those that are not yours.

## Leave for good

1. Press **Export now** in the first step of the plan and wait until it is done.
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

- The move stopped by itself: the plan says why. The cell runs on as before; fix that and start again.
- The installation says the old server still answers: the move has not stopped it yet, or somebody started it again. Wait a few minutes, then run the command again.
- An app did not come back: Backups names it and says what to do. Its backup is still there.
- The final export failed or holds no complete copy of an app: the plan names it under **Details**. Fix that app, then export again.
- The new cell says "Update this cell first, then bring the export in": the old cell runs a newer version of the platform. Update the new cell, then look inside again. The other way round needs nothing: an export of an older version comes in as it is. Only exports from the platform's first weeks are too old, because they do not hold the apps' keys: make a new one on the old cell.
- The new cell does not get its certificates: the record of your domain does not point at the new server yet. Check it, then run the installation again.
- The export says the mail server does not put mail off: nothing started, and mail arrives as before. Look at Mail, `https://console.cell.example.com/mail`, then press **Export now** again.
- The new server restarted while everything came in: the move goes on by itself within two minutes, and nothing comes in twice. After three restarts it stops and says so: press **Start it again**, and it takes only what is not there yet.
- The admins get a mail "Another server holds the cell's name": the new server took the name over, as planned. End the old cell with `sudo cell-remove`, or see Stay after all.
- cell-remove says something is still here: it names each thing. Run `sudo cell-remove --purge --yes` again; if it stays, restart the machine and run `sudo cell-remove --check`.

## Details

- With an export, passwords and second factors never leave a cell: on the new cell each person sets new ones from an invite, and apps know everyone as before.
- Mail from outside waits at the sender's mail server from the last step of the move or the final export on, which tries again for a few days, some for only one, and arrives once the address leads to the new cell. With an export, your people's mail apps still send and read on the old cell; what they send then goes out, but its copy stays there. After a day of waiting, the health check mails the admins, so nobody forgets it.
- For an assistant: steps 5 and 6 run over SSH, the others in the console or over the cell's MCP tools (`moveOutPlan`, `announceMove`, `startMoveOut`), which need a new sign-in on the new server. Only the person downloads the page and enters its code. Being asked to move and shut down the old server is not yet the yes to delete it: say what goes for good, wait the week, and ask again.
- Let's Encrypt gives the same names at most 5 certificates in a week. A move needs one of them, so try it out under another address.
- In its first week a new cell also answers "try again later" for addresses it does not have, instead of sending such mail back: its people may still be on their way. After that week, mail to an unknown address goes back to its sender as usual.
- The host's support account never moves with the cell.
- The kernel limits the cell raised (network buffers, file watches) go back to the system's at the machine's next restart.
