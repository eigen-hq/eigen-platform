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

1. Open Backups, `https://console.{{domain}}/backups`, and press **Move to a new server**, or **Leave, stop or delete** and there **Leave for good**.
2. You can switch between moving and leaving at the top.
3. Read the plan: what goes along, what **People notice**, how long they wait, **What can be lost**, and **What does not move**. Nothing has changed yet. A cell with little data took 37 minutes in our test, from the export to the running new cell; plan an evening or a weekend.

You can also ask in the ask box, for example "we want to move to a new server, what does that mean for us?" The agents read the same plan (`moveOutPlan`).

## What stays behind

**What does not move** in the plan lists it for your cell. Look at two things before you start:

- The sign-ins of people's own assistants: their conversations, memory, what they learned and their settings come along. Each person signs theirs in again over there and connects its tools again. What it signed in to in its browser and programs it installed stay behind.
- Apps built in the cell, such as a tool of your own: neither the program nor its data comes by itself. The export holds the data, but no button puts it back yet. With such an app, keep the old cell until its data is where you need it.

## Before the day of the move

The first two can take days, so start them early. Nothing here touches the running cell.

- Get the new server: Ubuntu 24.04 or 26.04, at least as much memory and disk as the cell has now, and the ports open. The installation guide has every step: `https://get.eigen-platform.com/docs/setup/server/`.
- With the cell's own mail server: at the new server's provider, set the reverse DNS of the new address to `mail.{{domain}}` and have outgoing mail on port 25 opened. Neither moves along, because both belong to the address. How: `https://get.eigen-platform.com/docs/setup/mail/`.
- Have the backup target's login at hand. The new cell has to read the folder the old one writes to, so give it the same login. A new sub-account that sees only its own folder does not find the export.
- With the cell's own mail server: write down the SPF and DKIM records of your domain as they are now. You need them if you go back.
- Want to see first whether everything arrives? Rehearse it under a test address, while the old cell runs on: `https://get.eigen-platform.com/docs/setup/try-first/`.
- The day before, set the TTL of your domain's records to 300 seconds or "5 minutes". Everyone then finds the new server within minutes.
- Keep the emergency sheet at hand (Guide: Restore a lost cell), and tell people when it starts.

## Step 1: Take the final export

1. Tell people to stop working. What they change from now on stays behind.
2. Press **Export now** in the first step of the plan.
3. Wait until the step is done. Mail from outside waits at its senders meanwhile and arrives later in the new cell.

## Step 2: Note what you need over there

The old console is gone after step 3.

1. Copy the command of the step "Install the cell on the new server".
2. Open Backups and press the backup target in the picture. Note its address, its bucket (cloud storage only) and its **Folder**, or take a picture of the screen.
3. Have the login of that storage at hand. The keys are lost? Make new ones at the storage's provider that open the same bucket.
4. Copy the backup key from the emergency sheet. The new cell needs it for people's assistants.

## Step 3: Point the address at the new server

Your cell has a name from the naming service instead of a domain of your own? Then see "With a name from the naming service" below.

1. At your DNS provider, set the record `*.{{domain}}` to the new server's address.
2. Look for records of single names that lead to the old server, such as `mail` or `console`, and change them too. They go before the star.
3. Is there an AAAA record too? Set it to the new server's IPv6 address, or delete it. An old one stops the certificates.

## Step 4: Install the new cell

1. On the new server, run the command from step 2. With a domain of your own it is the usual one: `curl -fsSL https://get.eigen-platform.com | bash`.
2. Open the link it ends with and make an account for the move. Use another mail address than before, also with another part before the @, such as your private one. With the same one, your old account counts as here already and stays behind, and your apps do not know you.
3. When it asks what your company does, press **Look around first**.

## Step 5: Connect the backup storage

The folder is where a cell puts its backups inside the storage. The old cell's is locked with its own key, so the new cell needs another one. It finds the export all the same, because that lies beside the folders.

1. Open Backups and press **Choose a place**, then **Set a target**.
2. Press **I have room elsewhere**, and enter the same storage and the same login as in the old cell.
3. Under **Folder**, enter a new name, such as `{{domain}}-2`. Do not enter the old cell's.
4. Only with cloud storage: press **Change** and enter the old cell's bucket too. Otherwise the new cell makes one of its own and does not find the export.
5. Press **Check and use**.

## Step 6: Bring everything in

1. Under Backups, press **Restore something**, then **Everything**, then **Move or bring a cell here**, and find **Bring a cell here**.
2. Press **Look inside** at your export. You see what comes along. For the assistants, enter the **Backup key** of the old cell and press **Unlock**.
3. Press **Bring it all in** and wait until each app is there. You can close the page.
4. Press **Send the invites**. Everyone chooses a new password and connects their phone again. For who has only a mailbox on this cell, the list shows a one-time password: hand it over yourself.
5. Sign in with your old account and remove the one for the move.
6. Deploy the apps that were built in the old cell again (Guide: Bring your own app). If their source is in a Forgejo on the cell, it is there now. A private repository asks for read access again.

More about this step: Guide: Take everything out, or move to another cell.

## Step 7: Look at your mail

Only with the cell's own mail server.

1. Open Mail in the new console and look at the records of your domain.
2. Change each one that is not **Set** at your DNS provider. DKIM is always new, because its key never leaves a cell. SPF needs the new server's address. If the old one still sends, for example for your website, name both.
3. Make new mail passwords for people's mail apps (Guide: Give people a mailbox).

The mail that waited arrives by itself, mostly within hours.

## Step 8: End the cell here

Wait until everything runs over there and the data of your own apps is safe. Until then you can go back: see "Stay after all".

Check on the new one:

- You and one colleague can sign in.
- Each app opens and shows what you last worked on.
- With the cell's own mail server: a mail to you arrives, and one from you reaches an address outside.
- Backups says that everything is backed up, and you downloaded the new emergency sheet.

Then switch the old server off and leave it for a week. Something is missing? Switch it on again and it is all there. Only after that, delete:

1. Switch the old server on and sign in to it. Type `hostname -I`. If the new server's address stands there, stop: you are on the wrong one.
2. Run `sudo cell-remove --purge`. It ends with its proof that nothing of the cell is left there.
3. Keep the old emergency sheet as long as you may want something from before. Only it opens the old backups.
4. On the new cell, press **Delete** beside the export, where you brought it in. Except for the assistants, it is not encrypted.
5. Cancel the old server at its provider. Until then you keep paying.

Warning: never choose to delete the backups too. The new cell keeps its own in the same storage.

Result: the cell runs on the new server under the same address, with the apps and their data, the people with their accounts and groups, the mailboxes, the knowledge and the settings.

## With a name from the naming service

In step 3, press **Download names.env** and put the file on the new server as `/etc/cell/names.env`, before you install there. The plan shows the command. The installation takes the name over, and the old cell leaves it alone from then on.

Whoever has this file decides where your address leads, so give it to nobody but the host that installs the cell for you.

## When somebody hosts the cell for you

The plan is the same, with these differences:

- Where your backups lie in the host's storage, the plan starts with a backup target of your own: that storage ends with your plan, and the final export with it. Press **Choose a place of your own**, and the step goes away once the backups go there.
- You need no access to the server. The cell's name, if it has one from the naming service, is a file you download in the plan.
- The host can have the new cell bring everything in while it installs (`CELL_MOVE_IN`, with the old backup key in `CELL_MOVE_IN_KEY`). Then steps 5 and 6 happen by themselves, everyone gets their invite by mail, and the admins get a mail that says what came and what is missing.
- Instead of removing the cell yourself, you end the plan at your host in the last step. The host then deletes the cell with its servers. If a machine of your own joined the cell, run `sudo cell-remove` on it before.

If you take over the server with the cell on it and only the host leaves, the host runs the installation once more with `CELL_HOSTING=none`. Its plan and its support account are then gone from the cell, and the run lists what may still belong to the host: SSH keys on the machine, the backup target and the mail server's login. Replace those that are not yours.

## Stay after all

Until you end the old cell, you can stay.

1. Point the address back, if you changed it already; the old console opens again then. With a domain of your own, set the record to the old server again. With a name from the naming service that the new server already took over, run `sudo k3s kubectl -n cell-system delete configmap cell-names-address` on the old cell's first machine: it takes the name back within ten minutes, and the new server leaves it alone.
2. With the cell's own mail server: set SPF and DKIM back to the records you wrote down. Mail that arrived on the new server meanwhile stays there, so export it there before you remove that one.
3. Press **Take mail again**, on Mail, in your inbox or in the first step of the plan. The mail that waited comes here.

## Leave for good

1. Take the final export, as above.
2. Keep the export where you want it. It stays in your backup target under `exports/`; **Download** gives it as one zip. Its `README.md` says what is where, in formats any computer opens, and each app's `kubernetes.yaml` how it ran: any Kubernetes, or Podman on one machine, runs it without the platform.
3. Point your mail elsewhere (only with the cell's own mail server): set the MX record of your mail domain to your new mail provider within a day or two, because senders keep trying only for a few days. The mail that waits goes there by itself. Bring the mailboxes there from the export's `mail/` folder (Apple Mail and Thunderbird import mbox files).
4. Remove the cell from your servers: run `sudo cell-remove --purge` on the server, or press **Or do it from here** (Guide: Stop or delete the cell). It takes the cell off the machines that joined too.

Result: nothing of the cell is left on your machines; the export in your backup target holds everything the company had.

## What cell-remove does

`sudo cell-remove` first asks what should go: only the cell, the data on the servers too, or the backups as well (Guide: Stop or delete the cell). `--purge` is the second. Then it says what it removes and asks you to type a word. It takes a few minutes: Kubernetes and every container, the apps' data on that machine, the cell's services, firewall rules, kernel settings, the packages the installation added, and every file of the cell, the program itself last. Then it checks the machine on its own (files, services, firewall, network links, mounts, processes, storage sessions, packages) and ends with:

```
  ✓ Nothing of the cell is left on this machine
```

`sudo cell-remove --check` only says what of the cell is still on a machine, at any time.

A machine that joined and does not answer, for example because it is off, is named at the end: run `sudo cell-remove` on it once it is back.

Warning: with `--purge` the whole cell ends for good, and the data on its machines goes with it. Keep a complete export first. To remove one machine while the cell goes on, use Machines instead, which moves its apps off first (Guide: Remove a machine).

## If it does not work

- The final export failed or holds no complete copy of an app: the plan names it under **What can be lost**. Fix that app, then export again.
- The new cell says "Update this cell first, then bring the export in": the old cell runs a newer version of the platform. Update the new cell, then look inside again. The other way round needs nothing: an export of an older version comes in as it is. Only exports from the platform's first weeks are too old, because they do not hold the apps' keys: make a new one on the old cell.
- The new cell does not get its certificates: the record of your domain does not point at the new server yet. Check it, then run the installation again.
- The export says the mail server does not put mail off: nothing started, and mail arrives as before. Look at Mail, `https://console.{{domain}}/mail`, then press **Export now** again.
- The new server restarted while everything came in: the move goes on by itself within two minutes, and nothing comes in twice. After three restarts it stops and says so: press **Start it again**, and it takes only what is not there yet.
- The admins get a mail "Another server holds the cell's name": the new server took the name over, as planned. End the old cell with `sudo cell-remove`, or see Stay after all.
- cell-remove says something is still here: it names each thing. Run `sudo cell-remove --purge --yes` again; if it stays, restart the machine and run `sudo cell-remove --check`.

## Details

- For an assistant: steps 4 and 8 run over SSH, the others in the console or over the cell's MCP tools (`moveOutPlan`), which need a new sign-in on the new cell. Over SSH without a terminal the last step is `cell-remove --purge --yes`. Being asked to move and shut down the old one is not yet the yes to delete: say what goes for good, wait the week, and ask again.
- Passwords and second factors never leave a cell: on the new cell each person sets new ones from an invite, and apps know everyone as before.
- Mail from outside waits at the sender's mail server from the final export on, which tries again for a few days, some for only one, and arrives once the address leads to the new cell. Your people's mail apps still send and read on the old cell; what they send after the export goes out, but its copy stays there. After a day of waiting, the health check mails the admins, so nobody forgets it.
- In its first week a new cell also answers "try again later" for addresses it does not have, instead of sending such mail back: its people may still be on their way. After that week, mail to an unknown address goes back to its sender as usual.
- The host's support account never moves with the cell.
- The kernel limits the cell raised (network buffers, file watches) go back to the system's at the machine's next restart.
