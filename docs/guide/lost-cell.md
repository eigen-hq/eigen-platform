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

You need the login of the storage that holds the backups, and the backup key ([How backups keep your data safe](https://get.eigen-platform.com/docs/guide/how-backups.md)). Without the key nobody can read the backups, and it lay only in the sheet, in the cell and where you wrote it down.

While the old cell still runs, move instead ([Move the whole cell to a new server, or leave for good](https://get.eigen-platform.com/docs/guide/move-or-leave.md)): then nothing of the last minutes is missing.

1. Get a new, empty server, point your address to it, and run `curl -fsSL https://get.eigen-platform.com | bash` there.
2. Where it asks for the domain, type `backup`. Choose where the backups are (a storage box or another SFTP server, S3, WebDAV or a network drive), and enter its login and the backup key.
3. The installer finds the backups there and goes on as with the sheet: everyone's accounts, what you had set and every app come back by themselves.
4. Sign in as before and download the new sheet under Backups.

Result: everyone has their apps, data, passwords and second factors as of the last backup.

## What comes back

Each app is installed as it ran on the lost cell, then its keys, files and database come back and it starts. So it opens also what it had locked with a key of the lost cell, and knows everyone as before. Backups shows each app's steps as one line; once it runs, its row says how much data came and **Open** opens it.

The people come back at the install, before the apps: everyone signs in with the password and the second factor they had, in the same groups and with the same role, up to the last few minutes before the loss. You sign in as before too; the installer says so instead of showing a link for a first account.

What you had set comes back with them: the model providers with their keys, the mail server, the warning channels, the agents with what each may do and what they ask first, connected tools, budgets, places and the rules of the cell. What you name at the new install, such as another mail server, counts instead of the old one.

So do the cell's own records: the conversations with the agents, their notes, the audit log, the knowledge and what the models cost. The old conversations read as they were, but they no longer run: start a new task to go on. Nothing the lost cell finished runs again, and what was still running when it was lost shows as ended.

If the lost cell had its own mail server, the mailboxes come back by themselves, and the mail server signs as before. A new server may often not send yet: the start page says so and what to ask its provider for, and the cell begins by itself once it may. Programs outside the cell that read an app's database get a new login, as the address is another.

Note: a person's own app does not come; they install it again themselves. Their assistant does come, with its conversations and memory, and rests until they sign it in again. A backup made before backups held keys cannot come either: only the lost cell could open it.

## Bring in the apps alone

A target you set only later, under Backups, brings back the apps, but not the people, the settings and the records. For those, install the cell once more as above, as long as nobody works on it yet.

1. Open Backups, `https://console.cell.example.com/backups`, press **Restore something**, choose **Everything**, press **Move or bring a cell here**, and find **Bring a cell here**. Within a few minutes the cell lists **Backups of** the apps **that do not run here**, with the newest backup and the size. **Every backup, by app** opens each app's backups by date and size. **Look again** looks at once.
2. Press **Look inside**. You see which apps come back, each from its newest backup that holds its keys, which cannot and why, and what backups do not hold, with what to do for each. Nothing changes yet.
3. Press **Bring it all in**.

## If it does not work

- The installer finds no backups in the storage: the address or the user is another one, or they lie more than three folders down. Name the folder in the settings file then (`CELL_BACKUP_PREFIX`).
- The installer says the key does not open the backups: it is another cell's, or a character is missing. Nothing was changed.
- The new cell lists no backups of the lost cell: the folder in the target is another one, or no app of the lost cell is missing here. An app whose backups are locked with another backup key says so in **Every backup, by app**: install the cell again with the lost cell's backup key.
- The installer says the old cell still answers: it is not lost, so nothing was changed. Two cells must never write to the same backups. Switch the old server off for good, then run the line again.
- The installer waits for your address: the entry still leads to the old server. Change it as the sheet says; the installer looks again by itself for an hour.
- The code is refused: copy it again in full from the sheet, with its button. An old sheet stops working when the place of the backups or its key changed.
- An app failed while it came back: it marks the step it stopped at and says why, with its change under **Details**. Remove the app on its page, press **Look again**, and bring it in again.

## Details

- A new cell whose target holds the accounts and the platform database of a lost cell starts its own from the newest copies, to their last change in the target; that takes a few minutes of the install. A target it cannot read holds the install there, as an empty start would hide what the lost cell left. It takes the settings back in the same minutes, before anyone signs in, each where the install set nothing for it. **Look inside** names people or settings that did not come back. Cells before this kept no copy of the accounts and settings: then people are added and settings made again. Tasks that came back are marked read-only in `listTasks` and `getTask`, and a reply or claim to one is refused as read-only.
- A cell installed from backups brings its apps in by itself, and tries for a day to find them all. Where no person answers the installer, the code goes into `CELL_RECOVERY_CODE`, or the storage and the key into the settings file: `https://get.eigen-platform.com/docs/setup/trouble/#the-server-is-lost` has it to copy.
- On a new cell the operator looks into the backup target every 6 hours, and at once on **Look again** (`lookForBackups`), for folders of apps that do not run here, and reads their backups with a key that reads only. `listFoundBackups` gives the list; `checkMoveIn` and `startMoveIn` with `backups` bring them in, as a move does. A backup holds the app as it was installed; one made before it did names no app, so you install that app again under its name and restore its backup on its page.
