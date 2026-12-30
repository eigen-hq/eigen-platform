> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Restore data from a backup

Get a deleted file or folder back, put an app's data back to an earlier backup, or look into a backup first.

When an app's data is lost or damaged, by a mistake or a bad update, put the app back to a backup from before. How backups work is in [How backups keep your data safe](https://get.eigen-platform.com/docs/guide/how-backups.md).

Before you start: you need an admin role.

## What happened?

- A file or folder is gone or was overwritten: restore just that. The app runs on.
- One entry is gone, such as a note, a contact or an order: open a copy of the backup and take it from there.
- The whole app shows wrong data: restore the app to a moment before.
- Something went wrong in the database, and you know the minute: [Restore a database to a minute](https://get.eigen-platform.com/docs/guide/restore-database.md).
- Mail is gone: [Restore the mailboxes](https://get.eigen-platform.com/docs/guide/restore-mail.md).
- The server is gone: [Restore a lost cell](https://get.eigen-platform.com/docs/guide/lost-cell.md).

Not sure? Open a copy first. It changes nothing.

A restore of an app or a database can be undone: the cell saves today's state first.

## Restore an app's data

1. Open Backups, `https://console.cell.example.com/backups`, press **Restore something**, choose **An app** and pick it.
2. Drag the line of time to the last backup before it went wrong. Each dot is a backup; the arrow keys move from one to the next.
3. Read what it means, press the button that restores the app and confirm with **Yes, restore it**. That is your approval, so the restore starts at once. If it still needs someone else's approval, **Open the change** leads to it.
4. Wait, or press **Follow it**. The cell takes a safety backup of the app as it is now, stops the app, puts the backup's data back and starts it again. Meanwhile the app's page says "<App> is restoring."

Result: the page says the app is back, with **Undo** beside it, and the app runs with the restored data. What the app wrote after that backup is gone from the app; the safety backup holds it.

Tip: or ask the agents, for example "restore the wiki to yesterday". Your request is the yes: it starts at once, with a safety backup first, and an undo restores today's state. A restore the agent suggests itself waits under Changes, `https://console.cell.example.com/changes`.

## Restore one file or folder

When someone deleted or overwrote a file, or deleted a whole folder, restore how it was on a night. Nothing that is there gets overwritten, and the app keeps running.

1. Open Backups, `https://console.cell.example.com/backups`, press **Restore something** and choose **A file or folder**, then the app that held it.
2. Drag the line of time to the last backup before the mistake.
3. The cell compares that backup with the app's newest one, which takes from seconds to a few minutes. Then the files deleted or changed since show as a tree: open the folders to find the file.
4. Press **Restore** on the file, or on the folder for everything that is missing in it. That is your approval, so it starts at once.

Result: a file that was deleted comes back where it was. A file that is still there stays untouched, and the old version comes back next to it, with the day of the backup in its name, such as `Logo (2026-12-12).png`. The page says under which name. A folder comes back where it was with every file that was deleted from it; files that are still there stay as they are, also those somebody changed.

Tip: a note, a card, an order or a contact is usually no file: the app keeps it in its database. When the page says that no file changed, press **Open a copy** there and take the entry from the copy, or see [Restore a database to a minute](https://get.eigen-platform.com/docs/guide/restore-database.md).

Note: the list shows what changed up to the app's newest backup. If the file went after that, it is not there yet, and the page says up to when it looked: press **Back up now** below the list, and a minute later the page compares again by itself. Files added since then are not listed: they did not exist then.

Note: some apps keep their own list of files, such as a file sync app or a document archive. They show the file only after they next look through their files, by their own schedule or when an admin of the app asks them to.

Tip: only admins see this list, since the names of files are what the apps hold. An agent does the same with `restoreApp` and a `path` from `getBackupChanges`, by itself; with a `/` at its end the path is a folder. The file comes back next to the original.

## Look into a backup as a copy

Open a backup as a second app to see what it holds, for one entry that was deleted, a file the list does not show or an app that keeps its files in a database. The original is untouched.

1. On Backups, press **Restore something**, choose **A file or folder** or **An app**, pick the app and the moment, and press **Open a copy** at the end.
2. Press **Open the copy**. That is your approval, so it starts at once, like an install. It is ready once the data is in it: a few minutes, longer for an app with much data. Is there no room for it, the page says so instead, with the way to one more machine. **Open it once there is room** lets it wait and start by itself.
3. Open the copy, `<app>-copy`, at the app's address with `-copy` added.
4. Export what you need and import it into the original, or restore the whole backup with **Restore**.
5. Remove the copy from its page, or under **Clean up** on Storage. This deletes only the copy.

## Check that all is there

- The app opens, for a second person too.
- What was missing is there. Look for examples somebody on the team knows.
- What came after the backup is now missing in the app. Somebody needs it? Open the backup from just before as a copy and take it out.
- Backups soon shows a new one for the app. In a hurry, press **Back up now**.

How long it takes depends on how much data there is. In our tests three small apps were back within 2 minutes.

## After a machine is gone

When an admin declares a machine gone for good ([Remove a machine](https://get.eigen-platform.com/docs/guide/remove-machine.md)), the cell restores each app whose data lived only there from its newest completed backup, by itself and without a new approval, as a change named `moved-<app>-<time>`. Data without a backup starts empty.

## If it does not work

- **Restore something** is missing: only admins see it, and an app shows there once it has a completed backup. Personal apps and copies keep no backups. A person's assistant comes back whole; nobody looks into its files, so there is no single file to pick.
- The restore failed at its first step: the backup is no longer in the target (pruned, lost, or the target was moved). The app is untouched. Pick another backup.
- The restore failed while it replaced the data: the cell put the safety backup back, so the app is as it was just before. The change's message names the step and the cause, often the target or the disk. Fix it and try again.
- The data is back, but the app did not start: the cell could not prepare the app for its settings within 15 minutes (or the app's own health window plus 10 minutes) and says why, such as a sign-in it could not set up. Fix that cause; the app starts by itself once the cell can prepare it.
- The app stays stopped after a failed restore: putting the safety backup back failed too, often because the target went away in the middle. The cell looks at the target every hour, and once it answers, it puts the safety backup back again by itself, up to 3 times. You need not wait for it: read both causes under Changes and restore another backup, and the cell leaves that one alone.
- The restore waits: a backup, a change or another restore of the same app is running. They run one at a time.
- The app is broken and cannot be backed up any more: you can restore it all the same. The cell tries the safety backup for a few minutes and goes on without it if it does not work. The change then shows that none was made, so this one restore cannot be undone. Every other backup stays.
- "This backup's database cannot be opened here": the backup comes from a cell with a newer database version. The app is untouched. Update the cell, then restore the backup.

## Details

- An old backup may come from an earlier database version. The cell opens it with that version and then moves the data to today's by itself, which takes the app away for a minute or two. If the data cannot be moved, the app runs on the earlier version and nothing is lost.
- An admin starts a restore, asks an agent for it or approves one it suggests; a manager approves one for an app open only to their departments. It is always a high-risk change.
- In order, a restore looks up the backup in the target, takes the safety backup, stops the app, puts back the app's keys where they differ, and then the files, the files of the app's own bucket if the backup held them, and the database from that time (the cell gives up after 6 hours). It starts the app, runs its after-backup hooks, and writes its sign-in client again, since the data may come from another time. The change shows the steps Back up the current state, Restore the backup, Health check and Done.
- The keys in a backup are the secrets and passwords the cell made for the app and the values people entered for it. On the cell that made the backup, a value someone entered since then stays; on a new cell and in a copy, the ones in the backup count. A backup made without them says "without its keys" on Backups: it cannot be opened as a copy and restores only on the cell that made it, and elsewhere the restore says so and leaves the app untouched.
- Agents and scripts use `restoreApp`, which names the backup, or takes the newest completed one. It is refused for personal apps, except a person's assistant, and for copies. An agent that finds an app stopped after a failed restore tells you the cause and does not try again on its own; the cell itself does, once the target answers.
- A copy is titled "(copy)", keeps the original's sign-in, so the same people open it, and gets its secrets, passwords and entered values from the backup, because the data may need them. It cannot change the original, has no internet and no mail, so no copied mail or webhook reaches anyone, and leaves out the original's extra addresses, ports, MCP tools, second copy and public bucket. One copy per app at a time. An agent working on the original may update, restart or remove the copy, to try a change there first. The weekly restore test uses hidden copies and never touches yours.
- The restore after a machine is gone is the same restore, with the same failure handling. Its change says which data had no backup.
