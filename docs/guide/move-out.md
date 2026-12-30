> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Take everything out, or move to another cell

Export all of the company's data in open formats, keep a copy for safekeeping, or bring it all up on another cell.

Everything the company has in its cell can leave it: each app with its files, database and stored objects, every mailbox, the people and groups, the knowledge and the settings. It goes into one folder in your backup target, in formats any computer opens without our software. Use it when you leave, when you move the cell to your own servers or another host, or as a full copy for safekeeping or an auditor.

Before you start: you need an admin role and a backup target (see [Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md)). The export is written there, beside the backups, and nothing of it stays on the cell.

## Export everything

1. Open Backups, `https://console.cell.example.com/backups`, and press **Export everything**.
2. Press **Export now**. The apps keep running; each pauses only as long as its backup would. An app you paused stays paused: only its database wakes until its copy is made.
3. The section counts the apps done. Under **Details** (it opens **Take everything out**), watch the parts fill in: each app, then the mail, people, groups, knowledge and settings, each with its size and a check mark once the cell read it back from the target.

Result: the folder `exports/<your domain>-<date>` in the backup target holds it all, with a `README.md` that says what is where. **Download** gives the same folder as one zip: it starts among your browser's downloads at once. Only an admin who is signed in can download it; a copied address opens for nobody. For many gigabytes, copying it straight from the target is faster.

The export is **not encrypted**: whoever can read your backup target or the zip can read it, the apps' keys included. Keep both closed to others. Only people's own assistants are encrypted in it, down to the names of their files: this cell's backup key, on its emergency sheet, opens them in a new cell.

## What is in the folder

- `apps/<app>/`: the app as a cell installs it (`app.yaml`), how it ran in plain Kubernetes (`kubernetes.yaml`: its programs at their exact versions, settings, ports and where its files were, which any Kubernetes applies and `podman kube play` runs on one machine), its files folder by folder with their owners, its database as plain SQL, its stored objects, and its keys: the passwords and keys the cell made for it and what people entered for it. A new cell puts the keys back, so an app that locked its data with one opens it there.
- `people/people.csv` and `people/groups.csv`: everyone with their address, groups and role. Any spreadsheet opens them.
- `mail/<person>/<folder>.mbox`: each person's mail, one file per folder. Apple Mail and Thunderbird import it.
- `knowledge/`: what people and agents shared, one Markdown file each.
- `settings/settings.json`: backups, update window, sign-in rules, mail domain.

**What does not move** lists what stays behind, with the next step for each: passwords and second factors (people set new ones), the keys of your model providers, DNS records, programs built in the cell, personal apps, and what people's assistants signed in to.

## Export by itself

Behind **Export everything**, next to **Export now**, pick **Monthly** or **Quarterly**. The newest 4 complete exports made this way stay; older ones are deleted. One that comes out incomplete is tried again on the next two days; if it still does not work, the platform tells you what is missing and tries again with the next month or quarter. **By hand** stops it.

## Move to another cell

1. Install the new cell with the public installer and give it the same backup target as the old one, but a **Folder** of its own in it: the old one is locked with the old cell's backup key.
2. On the new cell, open Backups, press **Restore something**, choose **Everything**, press **Open** on **Move or bring a cell here**, and find **Bring a cell here**. The old cell's export shows up with its size.
3. Press **Look inside**. You see which apps come with their data, which stay as they are because an app of that name runs here already, and which cannot come and why. Are assistants locked? Enter the **Backup key** from the old cell's emergency sheet and press **Unlock**. Without it they stay behind, and you can start the move once more with it later. Nothing changes yet.
4. Press **Bring it all in**. Groups, people, settings, knowledge, mail and then each app come in. Each app shows its steps as one line: Install, Keys, Files, Database, Start, Opens. Once it runs, its row says how much data came and **Open** opens it. You can close the page: the move goes on, also after a restart of the platform.
5. Press **Send the invites**. Passwords never leave a cell, so each person sets a new password, and a second factor where your cell asks for one. Apps know everyone as before. Where the cell sends no mail, and for an address on the cell's own mail domain (that mailbox opens only after the first sign-in), the list shows a one-time password to hand over.

A host, or whoever installs the new cell with a settings file, can leave steps 2 to 5 to the cell itself (`CELL_MOVE_IN`, and `CELL_MOVE_IN_KEY` with the old backup key for people's assistants; see the installation guide).

Then point your DNS records at the new cell, as **What does not move** says. To a new server under the same address, move without an export: passwords, phones and built apps then come along too ([Move the whole cell to a new server, or leave for good](https://get.eigen-platform.com/docs/guide/move-or-leave.md)).

Tip: you can also ask in the ask box, for example "is our last export complete?" The agents read the exports and tell you what is in them.

If something fails: the part or app that failed says why under its row, and the rest goes on. A part that hung stops by itself, when its copy to the backup target made no progress for 10 minutes or after 12 hours, and says so. **Show for technicians** shows the copy's last log lines, **Try again** starts a new export, and with **Fix with agent** Ops looks into it. Press **Export now** again once the cause is fixed.

Exports nothing can bring in: under the exports, the page also lists those no cell can use, each with why. An unfinished export stopped halfway or was deleted halfway: press **Delete**, unless another cell writes one into this target right now, which looks the same until it is done. One from the platform's first weeks does not hold the apps' keys: **Download** still gives you every file in it, and **Export now** makes one a new cell can bring in.

On a move, a failed app marks the step it stopped at and says what failed, why and what to do, with its change one click deeper under **Details**; remove the app on its page and bring the export in again, and only what is missing comes. A cell setting in the export that the settings page would refuse, such as a retention out of range, stays as the new cell has it; the Cell settings step says which.

When the old cell is lost and made no export, its apps still come back from their backups ([Restore a lost cell](https://get.eigen-platform.com/docs/guide/lost-cell.md)).
