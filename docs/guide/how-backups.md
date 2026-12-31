> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# How backups keep your data safe

What the cell copies, how often, where the copies go, how long they stay, and the key that locks them.

A backup is a copy of an app's data at one moment, kept outside the cell. If an app breaks, data is deleted by mistake or a machine is lost, you restore the data from a copy ([Restore data from a backup](https://get.eigen-platform.com/docs/guide/restore.md)).

## What the cell copies

- Every company app that keeps data: its files, its database and the files in its own bucket, together in one backup.
- People's own assistants, each night: conversations, memory, what they learned and their settings ([Turn on your assistant in the cell](https://get.eigen-platform.com/docs/guide/own-assistant.md)). No page shows what is in them.
- The app's keys, in the same backup: the passwords and secrets the cell made for the app and the values people entered for it. An app can lock its data with such a key, so without it a copy would be of no use on a new cell.
- The mailboxes of the cell's own mail server get a nightly copy of their own, shown on the same page.
- The accounts: everyone who signs in, with their password, second factor, groups and role. They are copied all the time, every change within minutes, beside one full copy a day.
- The cell's own records: the conversations with the agents, their notes, the audit log, the knowledge people share and what the models cost. They are copied the same way.
- What you set: the model providers and mail server with their logins, the warning channels, what each agent may do, connected tools and agents, people's own keys for apps, budgets, places, the update window and the rules of the cell. A new copy is made within minutes of a change.

## What is not in a backup

- Personal apps and their data ([Run an app just for yourself](https://get.eigen-platform.com/docs/guide/personal-apps.md)). Of people's assistants: what they signed in to in the browser, connected tools and installed programs.
- Copies of apps made for a look into a backup, apps without data, and apps being removed.
- What lies only on the computers and phones of your people.
- What a new installation makes again: machines, addresses, certificates. The cell's own mail server is set up anew too, but takes back its mail domain, its signing key and the mail.
- What came after the last backup.

Backups lists none of these as missing.

## When

- The first backup runs right after an app is installed.
- After that, the app's schedule decides: daily for most apps, or hourly, weekly or only by hand, as the app's maker set it.
- The cell also takes a backup before it changes an app with data, such as an update or a restore. So a change can always be undone.
- A failed backup is tried again 10 minutes later. If that fails too, the ops agent looks into it and the admins get one mail, and the cell tries again every 4 hours until a backup works.
- A backup that was interrupted, because a machine restarted for example, leaves the copies before it whole, and the next backup goes on without anybody's help.

## Where the copies go

To a backup target you choose, outside the cell: a storage bucket, a server or a share ([Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md)). The cell checks every hour that it can still write there.

Some providers let a bucket delete its files by a rule of its own, a number of days after they were written. Backups build on each other, so such a rule breaks the newest one too. The cell does not take a bucket with such a rule, and warns if one gets it later: turn the rule off at the provider, the cell itself deletes what is past its time.

If the target stops answering, for example because a bill was not paid, the apps run on and nothing in them is lost. No new copy is made until it works again, and the admins get one mail. Meanwhile each database keeps its changes for the target. When that fills its room, it stops collecting them after an hour, so the app never stands still for it: until the target is back, you can bring that database back to its newest copy, but not to a minute after it. Once the target answers, the cell makes a new copy and goes on by itself.

## How long they stay

Every copy stays 30 days, and the newest 3 of each app stay however old they are, so an app that keeps failing still has something to go back to. You can change both on Backups with **Change**. A copy you keep on purpose stays until you release it ([Back up now, or keep a backup](https://get.eigen-platform.com/docs/guide/backup-now.md)). What somebody deleted in an app goes from the backups with the last copy from before.

## The emergency sheet

If the whole cell is ever gone, this one page restores it: it says what to do in plain steps and holds the code that opens your backups.

1. Open Backups, `https://console.cell.example.com/backups`, press **Restore something** and choose **Everything**.
2. Press **Download it** under **Your emergency sheet**.
3. Save the file in two places that work without the cell, such as your password manager and a USB stick in the safe.

Result: the page says who downloaded the sheet and when. The sheet is written in your company's language. Once the place of your backups or its login changes, the old sheet no longer works and the cell asks for a new download.

Warning: whoever has the sheet can read all your backups. Keep it like the key to your office, and do not paste its code into a chat, not even with an AI.

Note: when your host keeps the backups, there is no sheet: they restore the cell.

## The backup key

The cell locks every copy with a key it made when it was installed. The target never holds the key, and without it nobody can read a copy, including you.

The emergency sheet holds it, with the login of the target. If you keep the key by hand instead, keep it outside the cell, next to that login: without both, nothing comes back on a new cell ([Restore a lost cell](https://get.eigen-platform.com/docs/guide/lost-cell.md)).

To print the key, run this on the cell's first machine: `sudo k3s kubectl -n cell-system get secret backup-target -o jsonpath='{.data.password}' | base64 -d`

## Details

- An app's schedule is `backup.schedule` in its manifest: `daily` (the default), `hourly`, `weekly` or `none`. Changing it is a change of the app.
- An app whose data could tear in a live copy may declare hooks: commands the cell runs before the copy (an export) and after it. A hook that fails stops the backup, so a copy is never half made; the history shows it.
- Retention: 7 to 365 days, and 1 to 100 newest copies, for the whole cell (`getBackupSettings`, `setBackupSettings`). Older copies are deleted for good: an app's files with its next backups, at most 23 at a time, its database within 30 minutes. Database backups from before a restore stay.
- Once a week the cell restores each app's newest backup as a temporary copy, checks that it starts healthy and removes it again. The copy starts like the app on a new cell, with nothing but what the backup holds, its keys included. A test that fails raises a warning, and so does an app that could not be tested for four weeks.
- When a test finds that the target lost or changed files of a backup, the cell repairs it by itself: it makes a new backup at once, writes again what is damaged and what the app still has, and tests it a day later. Files that only older copies held stay lost, and the backup's line in the history says what was repaired.
- The copies of the mailboxes are read back a part at a time: once a week a twentieth of what the target holds, compared with what the cell wrote. Damage raises a warning, and the copy of the next night repairs it.
- Nobody sees the keys in a backup: no page, log or agent shows them, only which parts a backup has (`holds` in `listBackups`: `files`, `database`, `bucket`, `keys`). Keys that belong to the cell, such as its certificates and the key to the backups, are not in an app's backup.
- The accounts and the platform's own records are two databases of the platform. Their changes reach the target within 5 minutes, and a full copy of each is taken at once when the target is set and then daily, at 03:20 and 03:00 UTC; they stay as long as the app backups. They are not on the Backups page: the cell's health says when a copy fails ([Read the health of the cell](https://get.eigen-platform.com/docs/guide/health.md)). A new cell installed with the same target and backup key starts with them ([Restore a lost cell](https://get.eigen-platform.com/docs/guide/lost-cell.md)).
- `createEmergencySheet` makes the sheet, for an admin only: an agent never reads it, and says where to press instead. `getBackupTarget` tells in `sheet` when one was downloaded and whether it still fits. Each download is in the audit log.
- What the target gets of the accounts and the settings is locked with the backup key before it leaves the cell, names included. Only the platform reads it: no app, no agent and no page has access.
- The copy of the settings leaves out what belongs to one installation: its machines, its addresses, the passwords of programs outside the cell that read an app's database, and of the cell's own mail server all but its mail domain and its signing key (DKIM).
