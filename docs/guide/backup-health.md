---
title: "Check that backups work"
summary: "See at a glance which apps have a working backup, and what to do about one that does not."
area: Data and backups
order: 2
icon: check
page: /backups
---

A backup you never check is only a hope. Backups shows the worst news first, so one look tells you whether every app can be brought back.

## Read the page

1. Open Backups, `https://console.{{domain}}/backups`.
2. Look at **Without a working backup**. It lists each app that needs a look, with why: **No copy** (nothing an hour after the install), **Failed** (its last backup failed, and why) or **Late** (its newest copy is older than its schedule plus an hour). When it lists nothing, the page says that every app with data has a copy within its schedule.
3. Look at **By app** for the last 14 days: one bar per day, today on the right, for backed up, failed, running or none. "restore tested" next to an app means the cell restored its newest copy this week as a trial and it started healthy.
4. Open a day in **History** to read what failed. A day with a failure or a running backup opens by itself.

Result: you know which apps are safe, and the reason for each one that is not.

Note: you do not have to watch this page. A failure is tried again after 10 minutes; when that fails too, the ops agent looks into it, starts a new backup once the cause has passed and tells you in its task, and the admins get one mail.

## If it does not work

- **Failed**: read the reason in **History**. A full target, a refused login or a timeout. A target that refuses its login needs you: fix the key at the target, or set a new one (Guide: Set where backups go).
- **Late** with a working target: the app was not healthy, or a change was running, and a backup waits for both. Check the app first (Guide: Fix an app that has a problem).
- A backup stays **Running** for long: it waits for another backup, a change or a restore of the same app, which run one at a time. Wait, or look in Changes, `https://console.{{domain}}/changes`.
- The target is full: the cell deletes old copies by the retention, but a full target can block even that. Make room at the target, or shorten the retention with **Change**.

## Details

- Each app's own page has a **Backups** section with its newest six backups.
- **History** lists the last 60 backups by day. A failed backup shows the reason from the tool that made it.
- Apps without a schedule appear in **Without a working backup** only for a missing first copy.
- Agents read the same list with `listBackupGaps`.
