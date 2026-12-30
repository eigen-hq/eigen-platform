> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Restore a lost cell

The server is dead or gone: bring everyone, every app and all data back on a new one, with the emergency sheet or without it.

When the whole cell is lost, your emergency sheet restores it on a new machine ([How backups keep your data safe](https://get.eigen-platform.com/docs/guide/how-backups.md)). It takes about an hour and no IT knowledge; with little data our tests took 9 to 24 minutes.

## With the emergency sheet

1. Open the sheet you saved and check first, as it says, whether the cell is really gone. Often a restart at the provider restores it.
2. Get a new, empty server and point your address to it. The sheet names the size and the one entry to change.
3. Run the one line from the sheet on the new server, `curl -fsSL https://get.eigen-platform.com | bash`, and paste the code when it asks. The new cell opens the backups, starts with everyone's accounts and what you had set, and then brings in every app by itself, with its data and keys.
4. Sign in as before. Backups shows how far the apps are, and the admins get a mail when all are back, or which one needs a look.
5. Download a new sheet.

Result: everyone has their apps, data, passwords and second factors as of the last backup.

No sheet, or a cell whose host keeps the backups? A host restores it for you: write to them. Otherwise go on below.

## Without the emergency sheet

You need the target, which has to be cloud storage (S3), its login and the backup key ([How backups keep your data safe](https://get.eigen-platform.com/docs/guide/how-backups.md)). Without the key nobody can read the backups, and it lay only in the sheet, in the cell and where you wrote it down.

While the old cell still runs, move instead ([Move the whole cell to a new server, or leave for good](https://get.eigen-platform.com/docs/guide/move-or-leave.md)): then nothing of the last minutes is missing.

1. Install the new cell with the backup key of the lost one (`CELL_BACKUP_PASSWORD`) and its target. The command to copy: `https://get.eigen-platform.com/docs/setup/trouble/#the-server-is-lost`. The installation takes only cloud storage (S3) like this; with a storage box, a share or WebDAV people and settings come back only with the emergency sheet. Under the same domain it finds the lost cell's folder by the key. If the domain is another, or the folder has a name of its own or only the domain's, name it with `CELL_BACKUP_PREFIX`.
2. Open Backups, `https://console.cell.example.com/backups`, press **Restore something**, choose **Everything**, press **Move or bring a cell here**, and find **Bring a cell here**. Within a few minutes of its start the cell lists **Backups of** the apps **that do not run here**, with the newest backup and the size. **Every backup, by app** opens each app's backups by date and size. **Look again** looks at once.
3. Press **Look inside**. You see which apps come back, each from its newest backup that holds its keys, which cannot and why, and what backups do not hold, with what to do for each. Nothing changes yet.
4. Press **Bring it all in**. Each app is installed as it ran on the lost cell, then its keys, files and database come back and it starts. Each shows its steps as one line; once it runs, its row says how much data came and **Open** opens it.

Result: each app runs with its data, its files and the keys it had, so it opens also what it had locked with a key of the lost cell. It knows everyone as before.

The people come back by themselves at the install, before any step above: everyone signs in with the password and the second factor they had, in the same groups and with the same role, up to the last few minutes before the loss. You sign in as before too; the installer says so instead of showing a link for a first account.

What you had set comes back with them: the model providers with their keys, the mail server, the warning channels, the agents with what each may do and what they ask first, connected tools, budgets, places and the rules of the cell. What you name at the new install, such as another mail server, counts instead of the old one.

So do the cell's own records: the conversations with the agents, their notes, the audit log, the knowledge and what the models cost. The old conversations read as they were, but they no longer run: start a new task to go on. Nothing the lost cell finished runs again, and what was still running when it was lost shows as ended.

Warning: name the target at the install (step 1). A target set later under Backups restores the apps, not the people, the settings and these records: install the cell once more with the target, as long as nobody works on it yet.

If the lost cell had its own mail server, the mailboxes come back by themselves, and the mail server signs as before. A new server may often not send yet: the start page says so and what to ask its provider for, and the cell begins by itself once it may. Programs outside the cell that read an app's database get a new login, as the address is another.

Note: a person's own app does not come; they install it again themselves. A backup made before backups held keys cannot come either: only the lost cell could open it.

## If it does not work

- The new cell lists no backups of the lost cell: the folder in the target is another one, or no app of the lost cell is missing here. An app whose backups are locked with another backup key says so in **Every backup, by app**: install the cell again with the lost cell's backup key.
- The installer says the old cell still answers: it is not lost, so nothing was changed. Two cells must never write to the same backups. Switch the old server off for good, then run the line again.
- The installer waits for your address: the entry still leads to the old server. Change it as the sheet says; the installer looks again by itself for an hour.
- The code is refused: copy it again in full from the sheet, with its button. An old sheet stops working when the place of the backups or its key changed.
- An app failed while it came back: it marks the step it stopped at and says why, with its change under **Details**. Remove the app on its page, press **Look again**, and bring it in again.

## Details

- A new cell whose target holds the accounts and the platform database of a lost cell starts its own from the newest copies, to their last change in the target; that takes a few minutes of the install. A target it cannot read holds the install there, as an empty start would hide what the lost cell left. It takes the settings back in the same minutes, before anyone signs in, each where the install set nothing for it. **Look inside** names people or settings that did not come back. Cells before this kept no copy of the accounts and settings: then people are added and settings made again. Tasks that came back are marked read-only in `listTasks` and `getTask`, and a reply or claim to one is refused as read-only.
- A cell installed with an emergency sheet brings its apps in by itself, and tries for a day to find them all. The code of the sheet goes into `CELL_RECOVERY_CODE` where no person answers the installer.
- On a new cell the operator looks into the backup target every 6 hours, and at once on **Look again** (`lookForBackups`), for folders of apps that do not run here, and reads their backups with a key that reads only. `listFoundBackups` gives the list; `checkMoveIn` and `startMoveIn` with `backups` bring them in, as a move does. A backup holds the app as it was installed; one made before it did names no app, so you install that app again under its name and restore its backup on its page.
