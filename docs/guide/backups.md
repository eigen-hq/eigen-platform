---
title: "Backups: where they go, how long they stay"
summary: "Set where the copies of your apps go, see that they work, take one now, and keep one for good."
area: Data and backups
icon: backups
page: /backups
---

The cell makes a copy of each company app's files and database on a schedule, encrypts it and puts it in a backup target outside the cell. A backup target is the place you choose for the copies: a storage bucket, a server or a share. Without one, nothing leaves the cell and no app is backed up, so set it up before people put data into apps. Everything about backups is under Backups, `https://console.{{domain}}/backups`. Bringing data back is its own section, Guide: Bring data back from a backup.

Who may do what: admins set the target, the retention, take backups and keep them. Everyone who can read the cell sees the page. Without a target, Overview shows **Set a backup target** (admins) or **No backup target** (everyone else).

## What is backed up, and what is not

- Every company app that has data (files, a database or a bucket of its own) is backed up. Its files, its database and the files in its own bucket go into one backup.
- The first backup runs right after the install. After that the app's schedule decides: `daily` (the default), `hourly`, `weekly` or `none` (only backups started by hand). The schedule is the app's `backup.schedule` in its manifest; changing it is a change of the app. The cell also takes a backup before it changes an app that has data (an update, a restore).
- Not backed up: personal apps (a person's own apps keep nothing for the company), copies of apps (they only read their original's backups), apps without data and apps that are being removed. They are skipped, and Backups never lists them as missing.
- Mailboxes of the cell's own mail server and the platform's own records are not in the app backups: the mailboxes have their own nightly copy, shown in a section of their own on the same page (Guide: Bring data back from a backup says how to restore them); the platform's own records keep their own schedule, outside the app backups and not listed on the page.
- A backup is a copy at one moment. Where an app keeps data a live copy could tear (a notes app on a file database), the app's manifest may declare hooks, commands the cell runs before the copy (an export) and after it (leaving maintenance mode). The history shows a hook that failed or was skipped; a hook that fails stops the backup, so a copy is never half made.

## Set where the backups go

1. Make a place for them outside the cell, with its own login. Choose one:
   - S3: a bucket at Hetzner Object Storage, AWS, MinIO or another S3 service, with an access key and secret key that may read, write and delete in it.
   - SFTP or a Hetzner Storage Box: a server you reach over SSH, with a password or an SSH key.
   - WebDAV: a folder on Nextcloud, ownCloud or another WebDAV server, with a user and password.
   - SMB: a share on a NAS or file server, only at an address in your private network (SMB is not safe over the internet, so the cell refuses a public address).
2. Under Backups, press **Set a target** (or **Move the backups** if one is set) and choose the **Kind**. What the form asks for:
   - S3: the **Provider** (**Hetzner Object Storage** with its **Location**, or **Another S3 service** with its **Endpoint** and an optional region), **Bucket**, **Access key**, **Secret key**.
   - SFTP: **Hetzner Storage Box** (its user such as `u123456`, port 22 as delivered or 23 with SSH support on) or **Another SFTP server** (host, port, user). Sign in with a **Password** or an **SSH key** (a private key without a passphrase, whose public key must already be on the server; for a Storage Box it goes into the box's authorized keys).
   - WebDAV: the folder's **URL**, the server type (**Nextcloud**, **ownCloud** or **Another**), user and password.
   - SMB: **Address**, **Port** (445), **Share**, user, password and an optional **Domain** (such as `WORKGROUP`).
   - All kinds: an optional folder in the bucket, share or server. Empty means a folder named after the cell's domain, so several cells can share one bucket.
   - Plain `http` (no TLS) is refused unless you tick that it is on a private network on purpose, and then only to a private address.
3. Press **Check and use**. The cell first writes a small test file in the target, reads it back, lists it and deletes it. This takes seconds, at most two minutes. Only if all that works does the target change; otherwise nothing changes and the page says why (**Failed, nothing changed**). The usual causes: a wrong key or secret, a wrong bucket or folder name, a key that may only read, a wrong port, or a firewall.

SFTP trusts a server only once: at the check the cell reads the server's host key and from then on trusts only that one (the page shows it as `Trusts host key`). Compare its fingerprint with the one your provider shows, so nobody can stand in for the server.

Moving the target: use **Move the backups** the same way. The switch waits until running backups, restores and changes have ended, and new ones wait until the cell runs on the new target. Backups made before stay in the old target; the cell restores only from the new one, and it never prunes the old one. Those old backups appear as made on the former target, and one of them cannot be kept beyond the retention any more. If you need an old one back, move the target back.

The page keeps the target checked: **Where the copies go** shows **in use**, or **check failed** with the reason, and the cell tests the target in use every hour (a write, a read, a delete); after a failed test it tries again within 10 minutes. The page says "The hourly check passed" or "The hourly check failed", and a failure that lasts 15 minutes is mailed to the admins and sent to the warning channels (Guide: Watch the health of the cell).

You can also ask the agents ("back up to my Hetzner bucket"). The agent proposes the target in its task; you approve it there and type the keys yourself, because agents never see or send a key. Scripts use `setBackupTarget` and `getBackupTarget`; the target never shows a secret.

## How long copies stay

Every copy stays for 30 days (7 to 365), and the newest 3 copies (1 to 100) of each app stay however old, so an app that is only backed up weekly, or whose backups keep failing, still has something to go back to. **Change** on Backups sets both. The setting is one for the whole cell. `getBackupSettings` reads it and `setBackupSettings` (admins) changes it.

Older copies are deleted for good: an app's files with its next backups (at most 23 at a time, so a cut from 30 to 7 days with hourly backups takes about a day to catch up), its database within 30 minutes. Database backups from before a restore stay. A backup you keep (below) is exempt.

## See that they work

The page reads like a ledger, worst news first:

- **Without a working backup** lists the apps that need a look, each with why: **No copy** (nothing an hour after the install), **Failed** (the backup that ended last failed, and why) and **Late** (the newest copy is older than the schedule plus an hour). Apps without a schedule appear only for a missing first copy. If none, the page says every app with data has a copy within its schedule. `listBackupGaps` gives the same list to agents.
- **By app** shows each app with a strip of the last 14 days, one bar per day, today on the right: backed up, failed, running or no backup. Next to it are the newest result and when it ended. An app that was restore-tested shows "restore tested" and when: once a week the cell restores each app's newest backup as a temporary copy, checks that it starts healthy and removes it again. A test that fails raises a warning, because a backup nobody restored is only a hope.
- **History** lists backups by day, the last 60. A day with a failure or a running backup opens by itself. A failed backup shows the reason from the tool that made it (a full bucket, a refused login, a timeout).
- Each app's own page has a **Backups** section with its newest six backups.

A failed backup is tried once more automatically 10 minutes after it ended, while the app is healthy and a target is set. Most failures (a timeout, a target that did not answer for a while) pass. When the retry fails too, the app's warning goes to the ops agent, which reads the reason, starts one backup when the cause has passed and tells you in its task; the admins get one mail. The agent does not change a target that refuses its login: that needs you.

## Back up now

**Back up now** on Backups (admins) lists the apps with a tick for each, all of them by default, and the apps keep running. The newest batch stays on the page for a day with one line per app: running, done or failed with why. Apps that keep no backups are skipped with the reason. On an app's page, **Back up now** backs up just that app. An agent working on one app can do it too, because a backup changes nothing (`createBackup` for one app, `createBackups` for several). A good moment: before a risky update, a server move or a holiday.

## Keep a backup beyond the retention

Press **Keep** on a completed backup in the history to keep it past the retention, for example the one before a risky update. It then shows under **Kept beyond the retention** with the tag **Kept** until an admin presses **Release**; the retention takes it again with the app's next backup once it is older than the limit. The cell keeps it at once, and the target holds the same mark within minutes (a cell that later replaces this one on the same target reads it). While that mark is not yet there, the page says so. A backup on a former target, a backup that did not complete and one of a removed app cannot be kept. An agent may keep a backup (`keepBackup`), for example before it repairs an app, but only an admin releases one (`releaseBackup`), because a release lets the cell delete data.

## The backup key

The cell encrypts every backup with a key it made at installation. The target never holds it, and without it a backup cannot be read. Keep it outside the cell, with the target's own keys. On the cell's first machine, `sudo k3s kubectl -n cell-system get secret backup-target -o jsonpath='{.data.password}' | base64 -d` prints it. If the cell is lost, you need the target, its login and this key to bring the data back on a new cell.

## When something goes wrong

- Nothing is backed up and Overview says there is no target: set one, as above.
- **Failed, nothing changed** on a new target: read the message under it. Wrong key or secret, a bucket that does not exist, a read-only key, SFTP port 22 against 23, a WebDAV URL that is not the folder's DAV address, an SMB address that is not a private IP.
- **check failed** on the target in use: the cell cannot reach it any more (expired or rotated keys, a deleted bucket, a full disk at the target, the target down). Fix it there; the cell checks again within 10 minutes. Backups meanwhile fail or wait.
- **Late** next to a working target: the app was not healthy, or a change was running; a backup waits for both. Check the app first.
- A backup that stays **Running** for a long time: it waits for another backup, a change or a restore of the same app, which go one at a time. Wait, or look in Changes at `https://console.{{domain}}/changes`.
- The target is full: the cell prunes by the retention, but a full bucket can block even that. Make room at the target, or shorten the retention with **Change**.
