---
title: "Read the audit log"
summary: "See who changed what in the cell and when, find what failed or touched security, and export it."
area: People and sign-in
order: 8
icon: logs
page: /audit
---

The audit log answers "who did this, and when?". It records every change in the cell, by people, scripts, agents and the platform itself. Nobody can edit it from the console.

Before you start: you need the admin or auditor role. Nobody else sees the log.

## Find what happened

1. Open the Audit log, `https://console.{{domain}}/audit`. It is in the account menu, as **Audit log**.
2. Pick the **Period**: 7, 30 or 90 days.
3. Pick a filter: **All**, **People**, **Agents**, **Operator**, **Machines**, **Not done** (failed and rolled back) or **Security**.
4. To read further back in the period, press **Show older**.

Result: the rows, newest first. Each says when, who, what, on what (such as `app/wiki` or `user/ada`) and how it ended: Done, Accepted (an agent's proposal waiting for a decision), Failed, Rolled back, or No end recorded.

**Operator** is the platform itself, doing what an approved change, a backup or a clean-up needs. On an agent's action, a small spark opens the agent's task with its reasons.

## Export it

Press **Export**. It downloads the period, with the filter you picked, as a CSV file named `audit-<from>-to-<today>.csv`. Give it to your own auditor or keep it for your files.

## Act on a security event

A row tagged **Security** matters for who can get in, such as a new admin or a reset second factor. The cell also mails it to the admins. When you see one you did not expect:

1. Read who did it and the detail.
2. Lock the account, or sign it out everywhere (Guide: Remove a person, or bring them back).
3. If they are an admin, take them out of `cell-admins` (Guide: Who may do what).
4. Check the rest of that person's rows.

## If it does not work

- The log is not available (503, "the cell has no platform database"): this cell has no platform database.
- An action record error (503): the database does not answer. Changes are refused until it does, since nothing changes without a record.
- A row ends "No end recorded": the call never got its end, for example because the cell stopped during it. Check the thing it acted on.
- A row you expect is missing: reads are not recorded. Or check the period and the filter.

## Details

- Recorded: every call that changes something, by a person in the console, a script's machine account, an agent or an assistant; a change that cannot be recorded does not run. Calls the cell refuses a known caller (too low a role, an agent outside its task), as Failed with the reason; a repeated refused call once a minute. What the operator ran: approved changes and their rollbacks, scheduled and manual backups. Computers joining or leaving the cell (the **Machines** filter). The deletion of a removed person after 20 days, and the end of a support grant. The mails that warned the admins ("Warn admins"). Changes in the identity's own admin console that concern who may do what.
- Not recorded: reading (except by support accounts), calls without a valid token, an agent's own bookkeeping inside its task, and what people type: passwords and keys never appear.
- A call through a person's own assistant says "via assistant" in its detail. A support person's calls say "support (...)" with their level and who let them in. Hover the time for the full time.
- **Show older** reads 200 rows at a time. The CSV has the columns id, started, ended, actor kind, actor, action, targets, task, outcome, detail.
- Tagged **Security**, only when they went through: a second factor reset; an admin added, or the admin group's members changed; in the identity's own admin console, rights to administer the identity granted or revoked, an identity credential removed, a password set, or an impersonation; the identity's own recording of admin changes found off and turned on again.
- Each security event is mailed to the active admins who have an email and sent to the warning channels (Guide: Get warnings by mail or chat), once, within an hour. The mail says who did it, when, what and on what; an admin added by an agent says so in the subject. The mail is itself a row ("Warn admins") saying whom it told. Without a mail server or a channel, the cell tries again until the event is an hour old.
- The API behind it is `listActions`; `since`, `until`, `before` and `limit` (1 to 1000) page through it. Agents and assistants cannot read it.
