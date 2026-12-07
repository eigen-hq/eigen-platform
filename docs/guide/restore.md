---
title: "Bring data back from a backup"
summary: "Put an app back to an earlier backup, look into a backup without touching the app, or restore the mailboxes."
area: Data and backups
icon: restore
page: /backups
---

Three ways to use a backup, from safest to most drastic:

- Look into it as a copy: the cell installs the app a second time with the backup's data, and the original stays as it is.
- Bring it back: the app's current data is replaced with the backup's.
- Restore the mailboxes: every mailbox goes back to one copy.

Backups themselves, the target and the retention are in Guide: Backups: where they go, how long they stay. Which backups an app has is on its own page, in its **Backups** section (the newest six), and in the history on Backups, `https://console.{{domain}}/backups`.

## Bring an app's data back

Use this when data was lost or damaged: an app was emptied by mistake, an update broke its data, a person deleted what they need.

1. Open the app's page from Apps, `https://console.{{domain}}/apps`, and find **Backups**. Backups are listed newest first, with their time and the reason they were made (a schedule, "manual", "before the update").
2. Press **Bring back** on the backup you want. Only a completed backup offers it, and only admins see the button. Confirm.
3. The page says "Sent for approval. It runs once someone approves it." The restore waits under Changes, `https://console.{{domain}}/changes`, until someone decides: an admin, or a manager for an app that is open only to their departments. A restore is always a high-risk change and never applies itself, also not when an agent proposes it, because it throws away what the app holds now.
4. Once approved, the cell does this, in order:
   1. It looks up the backup in the target. If the backup is gone from the target (pruned or lost), the restore fails here and the app is untouched.
   2. It takes a safety backup of the app as it is now, so nothing is lost for good by a restore that turns out to be the wrong one.
   3. It stops the app.
   4. It puts the backup's files back, and the files of the app's own bucket if the backup held them. A database comes back from the database backup of that time; it can take a while, at most 6 hours before the cell gives up.
   5. It starts the app again and runs the app's after-backup hooks, if it declared any, then writes the app's sign-in client again, since the restored data may come from another time.

   The app is down meanwhile. Its page says "It is coming back from a backup." Everything the app wrote after the backup is gone from the app, except what the safety backup holds.
5. The change shows the steps Back up the current state, Bring the backup back, Health check and Done, and ends as Applied. The app's page shows it running with the restored data.

The newest backup is the default when you ask an agent: "restore the wiki to yesterday" in the ask box on Overview or on the app's page. The agent finds the backup by its time, proposes it (`restoreApp`, which names the backup, or the newest completed one if none is named) with the reason and the evidence, and tells you in its task what will be lost. You approve it under Changes. Scripts call `restoreApp` too, and it is refused for personal apps and for copies (they keep no backups).

### When a restore fails

- The backup is missing from the target: the restore ends as Failed at the first step, the app is untouched and keeps running. Pick another backup. If the target was moved, the old backups are not read any more.
- It fails while replacing the data (a disk, the target going away, a database that does not come back): the cell restores the safety backup it just took, so the app returns to the state from just before. The change still ends as Failed, its message names the step and the cause and says the safety backup came back, and the app asks for a look. Read the reason, fix it (often the target or the disk), and try again.
- If putting the safety backup back fails too, the change ends as Failed with both causes and the app stays stopped and needing attention. Nothing tries a third time. Use Changes to read both reasons; an admin can then delete the two failed restores the message names and bring back another backup.
- A restore waits while a backup, a change or another restore of the same app runs, and the other way round.

An agent that finds an app stopped after a failed restore reads the change and the target's hourly check, tells you the cause and does not try again on its own.

## Look into a backup as a copy

Use this to see what a backup holds before you decide, to fetch one file or one record, or to try an update on real data. Press **Copy** on a backup on the app's page and confirm. It is a new app next to the original, so it waits for an approval like an install. Once approved:

- The cell installs the app a second time as `<app>-copy`, at its own address (the app's address with `-copy` added), titled "(copy)", with the backup's data. The original is untouched and keeps running.
- The copy keeps the original's sign-in, so the same people open it, and the original's generated secrets, because the data may be encrypted with them.
- The copy cannot change anything in the original. It has no internet and no mail, so no copied mail or webhook reaches anyone. It makes no backups of its own and reads only the original's backups. It leaves out the original's extra addresses, ports, MCP tools, second copy and public bucket.
- There is one copy per app at a time. Removing the copy deletes its data; the original and its backups stay. Remove it from its page when you have what you need.
- An agent working on the original may update, restart or remove the copy on its own, to try a change there before it proposes it for the real app.
- Once a week the cell does this by itself as a test: it restores each backed-up app's newest backup as a hidden copy, waits until it starts healthy, and removes it. The result shows on Backups per app, and a test that fails is a warning. It never touches your copy.

To use the copy's data in the original, open the copy, export what you need, and import it into the original, or restore the whole backup with **Bring back**.

## Restore the mailboxes

Only on a cell with its own mail server. Backups has a section **Mailboxes**: the mail server writes a copy of its whole store every night, and an hour later the cell uploads it to the backup target. The section shows when mail was last backed up, how many copies the target holds and from when, or the error of the last upload. The cell warns the admins when no upload worked for more than 26 hours.

1. Under **Mailboxes**, press **Restore a copy**.
2. Pick a copy (they are by date) and, if you like, write why.
3. Read the note: every mailbox goes back to that copy and mail that arrived after it is lost; the mail server stops for a few minutes, and other mail servers hold the mail meanwhile and deliver it afterwards; mail passwords made after the copy stop working, and passwords revoked since, or of people locked or removed since, are revoked again; until the server runs on the copy the cell keeps the mailboxes as they are now and goes back to them if the server does not start within 15 minutes.
4. Press **Restore this copy**. This records the change and approves it in the same confirmation: the form is the admin's decision. Follow it under Changes (the page links to it).

An agent cannot approve it. `restoreMail` proposes the change for an admin. Restoring one mailbox out of a copy is not possible: it is all mailboxes or none. To fetch one old message, restore, copy what you need, and know that everything after the copy is gone. Do it at a quiet time.

## After a machine is gone

When a machine dies for good and an admin declares it gone (Guide: Machines: add, describe, remove), the cell restores each app whose data lived only on that machine from the app's newest completed backup, by itself and without a new approval. You see it as a change named `moved-<app>-<time>`. Data that has no backup starts empty, and the change says so. This is the same restore as above, with the same failure handling.

## Choosing the right one

- Not sure what you need: **Copy** first. It costs a little disk and memory while it lives and risks nothing.
- You know the last good time: **Bring back** that backup. If you are unsure whether it is the right one, the safety backup lets you go back to now.
- The cell or the target is lost: you need the target, its login and the backup key (Guide: Backups: where they go, how long they stay).
