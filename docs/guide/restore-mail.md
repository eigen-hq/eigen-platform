---
title: "Restore the mailboxes"
summary: "Put every mailbox back to an earlier night, and what gets lost by it."
area: Mail
order: 4
icon: restore
page: /backups
---

Only on a cell with its own mail server. All mailboxes go back to one nightly copy together, never one alone.

Before you start: you need an admin role. Only one mail is missing? Look in the trash of the mail app first.

## Put all back to a night

1. Open Backups, `https://console.{{domain}}/backups`, press **Every backup and setting** under **Copies**, and under **Mailboxes** press **Restore a copy**.
2. Pick a copy by its date, read the note, and press **Restore this copy**. This approves it at once.

Result: the mail server is away for a few minutes and then runs with the mail of that night.

Warning: mail that arrived after the copy is lost, and mail passwords made after it stop working. Do it at a quiet time.

## Details

- During a mail restore the mail server stops for a few minutes; other mail servers hold the mail and deliver it afterwards. Passwords revoked since, or of people locked or removed since, are revoked again. If the server does not start on the copy within 15 minutes, the cell goes back to the mailboxes as they were. `restoreMail` lets an agent propose it; only an admin approves it.
