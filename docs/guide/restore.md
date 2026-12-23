---
title: "Restore data from a backup"
summary: "Put an app's data back to an earlier backup, bring back one file, bring a database back to a minute, look into a backup first, or restore the mailboxes."
area: Data and backups
order: 4
icon: restore
page: /backups
---

When an app's data is lost or damaged, by a mistake or a bad update, put the app back to a backup from before. How backups work is in Guide: How backups keep your data safe.

Before you start: you need an admin role.

## Bring an app's data back

1. Open Backups, `https://console.{{domain}}/backups`, and under **Bring something back** choose **An app** and pick it.
2. Drag the line of time to the last backup before it went wrong. Each dot is a backup; the arrow keys move from one to the next.
3. Read what it means, press the button that brings the app back and confirm with **Yes, bring it back**. That is your approval, so the restore starts at once. If it still needs someone else's approval, **Open the change** leads to it.
4. Wait, or press **Follow it**. The cell takes a safety backup of the app as it is now, stops the app, puts the backup's data back and starts it again. Meanwhile the app's page says "<App> is restoring."

Result: the page says the app is back, with **Undo** beside it, and the app runs with the restored data. What the app wrote after that backup is gone from the app; the safety backup holds it.

Tip: or ask the agents, for example "restore the wiki to yesterday". Your request is the yes: it starts at once, with a safety backup first, and an undo brings back today's state. A restore the agent suggests itself waits under Changes, `https://console.{{domain}}/changes`.

## Bring a database back to a minute

When a mistake hit an app's PostgreSQL database at a known time, such as orders deleted at 14:05, bring only its database back to the minute before. The app's files stay as they are.

1. Open Databases, `https://console.{{domain}}/databases`, and pick the app's database under **Bring back**, or press it in the picture.
2. Under **Back to**, drag the line to the minute before the mistake, or press a moment such as **An hour ago**; **A day**, **A week** and **All** say how far back the line reaches, and **The exact minute** takes it typed. A minute the database does not reach is refused, and the page says what it reaches.
3. Press **Bring it back**, read what it means, and press **Bring it back** again. That is your approval, so it starts at once.
4. Wait. The cell takes a safety backup, stops the app, rebuilds its database from the base backup, replays every change up to that minute and starts the app.

Result: the database is as it was when that minute began. What was written to it after that is gone from the app; the safety backup holds it, and undoing the change brings it back.

Tip: or ask Ops in the ask box, for example "someone deleted the orders in the shop at 14:05, bring its database back to 14:04". Ops checks that the database reaches that minute and brings it back, since you asked for it. The change names the minute and the base backup it starts from.

Note: a database reaches back to the oldest base backup in its archive, which the cell keeps as long as its backups. Each restore starts a new archive, whose first base backup comes with the app's next backup: until then the minutes after the restore cannot be reached, while those before it still can. MariaDB and MySQL come back only as a whole backup.

## Bring back one file

When someone deleted or overwrote a file, bring back how it was on a night. It comes back next to the original; nothing is overwritten and the app keeps running.

1. Open Backups, `https://console.{{domain}}/backups`, and under **Bring something back** choose **A file**, then the app that held it.
2. Drag the line of time to the last backup before the mistake.
3. The cell compares that backup with the app's newest one, which takes from seconds to a few minutes. Then the files deleted or changed since show as a tree: open the folders to find the file.
4. Press **Bring back** on the file. That is your approval, so it starts at once.

Result: a file that was deleted comes back where it was. A file that is still there stays untouched, and the old version comes back next to it, with the day of the backup in its name, such as `Offer (2026-12-12).docx`. The page says under which name.

Note: the list shows what changed up to the app's newest backup. If you changed the file today, after the last backup, the newest backup shows nothing yet: press **Back up now**, wait a minute, and it shows what changed since. Files added since then are not listed: they did not exist then.

Note: some apps keep their own list of files, such as a file sync app or a document archive. They show the file only after they next look through their files, by their own schedule or when an admin of the app asks them to.

Tip: only admins see this list, since the names of files are what the apps hold. An agent does the same with `restoreApp` and a `path` from `getBackupChanges`, by itself: the file comes back next to the original.

## Look into a backup as a copy

Open a backup as a second app to see what it holds, for a file the list does not show or an app that keeps its files in a database. The original is untouched.

1. On Backups, choose **A file** or **An app** under **Bring something back**, pick the app and the moment, and press **Open a copy** at the end.
2. Press **Open the copy**. That is your approval, so it starts at once, like an install.
3. Open the copy, `<app>-copy`, at the app's address with `-copy` added.
4. Export what you need and import it into the original, or bring the whole backup back with **Bring back**.
5. Remove the copy from its page, or under **Clean up** on Storage. This deletes only the copy.

## Restore the mailboxes

Only on a cell with its own mail server. All mailboxes go back to one nightly copy together, never one alone.

1. Open Backups, `https://console.{{domain}}/backups`, press **Every backup and setting** under **Copies**, and under **Mailboxes** press **Restore a copy**.
2. Pick a copy by its date, read the note, and press **Restore this copy**. This approves it at once.

Warning: mail that arrived after the copy is lost, and mail passwords made after it stop working. Do it at a quiet time.

## Bring the apps back on a new cell

When the whole cell is lost, install a new one and give it the old backups. You need the target, its login and the backup key (Guide: How backups keep your data safe).

While the old cell still runs, or when it made an export before it was lost, move instead (Guide: Take everything out, or move to another cell): it brings people, settings and every app with its keys at once.

1. Install the new cell with the backup key of the lost one (`CELL_BACKUP_PASSWORD`) and its target. The folder in the target is the lost cell's domain, unless it had another.
2. Open Backups, `https://console.{{domain}}/backups`, choose **Everything** under **Bring something back**, press **Move or bring a cell here**, and find **Bring a cell here**. Within a few minutes of its start the cell lists **Backups of** the apps **that do not run here**, with the newest backup and the size. **Every backup, by app** opens each app's backups by date and size. **Look again** looks at once.
3. Press **Look inside**. You see which apps come back, each from its newest backup that holds its keys, which cannot and why, and what backups do not hold, with what to do for each. Nothing changes yet.
4. Press **Bring it all in**. Each app is installed as it ran on the lost cell, then its keys, files and database come back and it starts. Each shows its steps as one line; once it runs, its row says how much data came and **Open** opens it.

Result: each app runs with its data, its files and the keys it had, so it opens also what it had locked with a key of the lost cell. It knows everyone as before.

The people come back by themselves at the install, before any step above: everyone signs in with the password and the second factor they had, in the same groups and with the same role, up to the last few minutes before the loss. You sign in as before too; the installer says so instead of showing a link for a first account.

What you had set comes back with them: the model providers with their keys, the mail server, the warning channels, the agents with what each may do and what they ask first, connected tools, budgets, places and the rules of the cell. What you name at the new install, such as another mail server, counts instead of the old one.

So do the cell's own records: the conversations with the agents, their notes, the audit log, the knowledge and what the models cost. The old conversations read as they were, but they no longer run: start a new task to go on. Nothing the lost cell finished runs again, and what was still running when it was lost shows as ended.

Warning: name the target at the install (step 1). A target set later under Backups brings back the apps, not the people, the settings and these records: install the cell once more with the target, as long as nobody works on it yet.

Note: choose the cell's own mail server again under Mail if the lost cell used it, since the new machine may not be allowed to send yet; then restore the mailboxes. Programs outside the cell that read an app's database get a new login, as the address is another.

Note: a person's own app does not come; they install it again themselves. A backup made before backups held keys cannot come either: only the lost cell could open it.

## After a machine is gone

When an admin declares a machine gone for good (Guide: Remove a machine), the cell restores each app whose data lived only there from its newest completed backup, by itself and without a new approval, as a change named `moved-<app>-<time>`. Data without a backup starts empty.

## Choose the right one

- Not sure what you need: **Open a copy** first. It costs a little disk and memory while it lives and risks nothing.
- Only the database was hit, and you know the minute: bring the database back to the minute before. Undo it like any restore.
- You know the last good time: **Bring back** that backup. If it was the wrong one, open the restore under Changes and press **Undo this change**: it brings back the safety backup, the state just before the restore (Guide: Decide what waits for you).
- The cell or the target is lost: you need the target, its login and the backup key (Guide: How backups keep your data safe).

## If it does not work

- The steps under **Bring something back** are missing: only admins see them, and an app shows there once it has a completed backup. Personal apps and copies keep no backups.
- The restore failed at its first step: the backup is no longer in the target (pruned, lost, or the target was moved). The app is untouched. Pick another backup.
- The restore failed while it replaced the data: the cell put the safety backup back, so the app is as it was just before. The change's message names the step and the cause, often the target or the disk. Fix it and try again.
- The data is back, but the app did not start: the cell could not prepare the app for its settings within 15 minutes (or the app's own health window plus 10 minutes) and says why, such as a sign-in it could not set up. Fix that cause; the app starts by itself once the cell can prepare it.
- The app stays stopped after a failed restore: putting the safety backup back failed too, and nothing tries a third time. Read both causes under Changes. An admin can delete the two failed restores the message names and bring back another backup.
- A minute is refused for a database: it lies outside what the database reaches, and the answer names what it does reach. Pick a minute inside, or bring back a whole backup. Right after a restore, back the app up once to reach the minutes from then on.
- A minute after which the database wrote nothing more works too: the database comes back as it was then. If a restore to a minute does fail at the database step, the cell gives up after 3 tries, within minutes, and puts the safety backup back, as for any failed restore: choose an earlier minute, or bring back a whole backup.
- The restore waits: a backup, a change or another restore of the same app is running. They run one at a time.
- The new cell lists no backups of the lost cell: the folder in the target is another one, or no app of the lost cell is missing here. An app whose backups are locked with another backup key says so in **Every backup, by app**: install the cell again with the lost cell's backup key.
- An app failed while it came back: it marks the step it stopped at and says why, with its change under **Details**. Remove the app on its page, press **Look again**, and bring it in again.

## Details

- An admin starts a restore, asks an agent for it or approves one it suggests; a manager approves one for an app open only to their departments. It is always a high-risk change.
- In order, a restore looks up the backup in the target, takes the safety backup, stops the app, puts back the app's keys where they differ, and then the files, the files of the app's own bucket if the backup held them, and the database from that time (the cell gives up after 6 hours). It starts the app, runs its after-backup hooks, and writes its sign-in client again, since the data may come from another time. The change shows the steps Back up the current state, Bring the backup back, Health check and Done.
- The keys in a backup are the secrets and passwords the cell made for the app and the values people entered for it. On the cell that made the backup, a value someone entered since then stays; on a new cell and in a copy, the ones in the backup count. A backup made without them says "without its keys" on Backups: it cannot be opened as a copy and restores only on the cell that made it, and elsewhere the restore says so and leaves the app untouched.
- A restore to a minute runs the same steps, with the database alone: it starts from the newest base backup that ended before the minute and replays the database's archive up to the minute. Agents and scripts use `restoreDatabase` with the minute; `listDatabases` gives, per database, the stretches it reaches.
- Agents and scripts use `restoreApp`, which names the backup, or takes the newest completed one. It is refused for personal apps and copies. An agent that finds an app stopped after a failed restore tells you the cause and does not try again on its own.
- A new cell whose target holds the accounts and the platform database of a lost cell starts its own from the newest copies, to their last change in the target; that takes a few minutes of the install. A target it cannot read holds the install there, as an empty start would hide what the lost cell left. It takes the settings back in the same minutes, before anyone signs in, each where the install set nothing for it. **Look inside** names people or settings that did not come back. Cells before this kept no copy of the accounts and settings: then people are added and settings made again. Tasks that came back are marked read-only in `listTasks` and `getTask`, and a reply or claim to one is refused as read-only.
- On a new cell the operator looks into the backup target every 6 hours, and at once on **Look again** (`lookForBackups`), for folders of apps that do not run here, and reads their backups with a key that reads only. `listFoundBackups` gives the list; `checkMoveIn` and `startMoveIn` with `backups` bring them in, as a move does. A backup holds the app as it was installed; one made before it did names no app, so you install that app again under its name and bring back its backup on its page.
- A copy is titled "(copy)", keeps the original's sign-in, so the same people open it, and gets its secrets, passwords and entered values from the backup, because the data may need them. It cannot change the original, has no internet and no mail, so no copied mail or webhook reaches anyone, and leaves out the original's extra addresses, ports, MCP tools, second copy and public bucket. One copy per app at a time. An agent working on the original may update, restart or remove the copy, to try a change there first. The weekly restore test uses hidden copies and never touches yours.
- During a mail restore the mail server stops for a few minutes; other mail servers hold the mail and deliver it afterwards. Passwords revoked since, or of people locked or removed since, are revoked again. If the server does not start on the copy within 15 minutes, the cell goes back to the mailboxes as they were. `restoreMail` lets an agent propose it; only an admin approves it.
- The restore after a machine is gone is the same restore, with the same failure handling. Its change says which data had no backup.
