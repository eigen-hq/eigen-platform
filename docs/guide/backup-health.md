> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Check that backups work

See at a glance which apps have a working backup, and what to do about one that does not.

A backup you never check is only a hope. Backups shows the worst news first, so one look tells you whether every app can be restored.

## Read the page

1. Open Backups, `https://console.cell.example.com/backups`. The headline says the worst news first, such as an app that is not backed up, or "Everything is backed up."
2. Read what the agent proposes under it. It shows only when it needs you: no target, a target that does not answer, or a place that is behind. **Ask** asks the agent about it. What it can do itself it does without asking, such as trying a failed backup again.
3. Look at the picture under **Copies**: your apps on the left, each place that holds a copy on the right. A red mark on an app says it has no working backup; tap the app for its newest copy and why, to back it up now or to restore it.
4. Look at the last 14 nights, today on the right: a check mark is a night with its backup, an exclamation mark one where an app is missing, a cross one without a backup. The night you press comes to the front of the stack above, with every app in its copy; a dashed frame is an app that is missing, and the line beside the date says when the cell tries again. **Restore from this night** starts from it.
5. Press **Restore test**, where each app's logo stands on the day its copy was tried: once a week the cell restores each app's newest backup as a hidden copy and checks that it starts. An app that did not come back is listed with why; an app listed as **Not tested** says nothing about the backup: the cell had no room for the trial, for example.
6. For every list, press **Every backup and setting** under **Copies**: **Without a working backup** (**No copy**, **Failed**, **Late**, **Incomplete**), **By app** with one mark per day, and **History**, where a day with a failure or a running backup opens by itself.

Result: you know which apps are safe, and the reason for each one that is not.

Note: you do not have to watch this page. A failure is tried again after 10 minutes; when that fails too, the ops agent looks into it, starts a new backup once the cause has passed and tells you in its task, and the admins get one mail. Meanwhile the cell tries again every 4 hours until a backup works.

## If it does not work

- **Failed**: read the reason in **History**. A full target, a refused login or a timeout. A target that refuses its login needs you: fix the key at the target, or set a new one ([Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md)). Under the reason, **Try again** starts a new backup of that app, and **Fix with agent** hands the failure to Ops.
- A reason that says the backup **stopped** after a time: it reached a limit, so it did not wait for good. The reason says which step, after how long and what it waited for: a copy that made no progress for 10 minutes (the target or the way to it stopped answering), a job that did not start within 15 minutes (no machine had room), or 12 hours in all. Nothing in the app changed, and an update or pause that waited behind the backup goes on. **Details** shows the job's last lines. When the target answers again, press **Try again**.
- **Late** with a working target: the app was not healthy, or a change was running, and a backup waits for both. Check the app first ([Fix an app that has a problem](https://get.eigen-platform.com/docs/guide/app-problems.md)).
- **Incomplete**: the copy was made before backups took the app's keys along. The next backup on schedule has them; press **Back up now** to have it at once.
- **restore test failed**: the backup is there, but the app did not come back from it. Read the line below it, start a new backup with **Back up now**, and ask the agents about the cause. The cell tests the newest backup again within a day, and the warning ends once a test passes.
- **Not tested** under **Restore test**: nothing is wrong with the backup, and the cell tries again within a day. When it names missing disk space or memory each time, the machines are too full for a second app beside yours ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)). After four weeks without a test, the cell warns you: a backup nobody tried out is not one to rely on.
- **Copies of the mailboxes are damaged at the backup target**: the target gave the cell back something else than it was given. Your mailboxes are fine, but a copy may not come back whole. Set another place for the backups ([Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md)), so the cell writes a whole new copy there, and have the storage of the old one checked. The cell reads the damaged part again every night, and the warning ends once it is whole or the copies go to the new place.
- "Copies past their time were not all cleaned up", at a backup that worked: the copy is safe, only older ones are still there. The next backup goes on with it; nothing to do.
- A backup stays **Running** for long: it waits for another backup, a change or a restore of the same app, which run one at a time. Wait, or look in Changes, `https://console.cell.example.com/changes`. After a machine or the cell stopped in the middle of a backup, the next one can wait up to half an hour until the target lets it write again; it needs nothing from you. A running backup never holds the app for good: it stops once it made no progress for 10 minutes, and after 12 hours at the latest.
- A reason that says the database stopped collecting changes for the target: the target took nothing for a long time, and the database put its own work first. Mend the target. Within about 15 minutes after it answers, the cell takes a new backup of that app by itself.
- The target is full: the cell deletes old copies by the retention, but a full target can block even that. Make room at the target, or shorten the retention behind **How long they stay**.

## Details

- Each app's own page has a **Backups** section with its newest six backups.
- **History** lists the last 60 backups by day. A failed backup shows the reason from the tool that made it.
- Apps without a schedule appear in **Without a working backup** only for a missing first copy.
- A restore test runs once a week per app, one app at a time. Its copy has no address, nobody can open it, it sends nothing, and it is removed after the test. It takes room from nobody: an app that needs the memory goes first, and the test runs another day.
- Agents read the same list with `listBackupGaps`.
