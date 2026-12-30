---
title: "Back up now, or keep a backup"
summary: "Take a backup before something risky, and keep one past the usual time."
area: Data and backups
order: 3
icon: download
page: /backups
---

Take a backup by hand before something risky: a big update, a move to another machine, a holiday. Keep one when you may want it back after the usual 30 days.

## Back up now

1. Open Backups, `https://console.{{domain}}/backups`, press **Every backup and setting** under **Copies**, and press **Back up every app**.
2. Only some? Press **Back up some apps** instead and pick them. When apps have no working backup, the first button backs up just those.

Result: the apps are copied one after the other and keep running. For a day the window says how it went; what failed is under **What did not work**, with why.

Tip: on an app's own page, **Back up now** backs up only that app.

## Keep a backup

1. Under **Day by day** in **Every backup and setting** on Backups, find the backup, for example the one from just before a risky update.
2. Press **Keep**.

Result: it shows under **Kept beyond the retention** with the tag **Kept**, and the cell does not delete it. When you no longer need it, press **Release**, and it is deleted with the app's next backups once it is older than the retention.

## If it does not work

- An app is skipped: it keeps no backups, such as a personal app or an app without data. The line says why.
- A backup says that it has not started yet: the reason is beside it. It starts by itself once that is over; after 15 minutes it ends as failed.
- **Keep** is missing on a backup: a backup on a former target, one that did not complete and one of a removed app cannot be kept.

## Details

- The cell marks a kept backup at once, and the target holds the same mark within minutes, so a cell that later replaces this one on the same target reads it. Until then, the page says the mark is not there yet.
- An agent working on one app may back it up (`createBackup`, or `createBackups` for several), since a backup changes nothing. An agent may keep a backup (`keepBackup`), for example before it repairs an app; only an admin releases one (`releaseBackup`), because a release lets the cell delete data.
