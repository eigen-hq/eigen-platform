---
title: "Read the audit log"
summary: "See who changed what in the cell and when, find what failed or touched security, and export it."
area: People and sign-in
icon: logs
page: /audit
---

The audit log answers "who did this, and when?". It is at `https://console.{{domain}}/audit` (account menu, **Audit log**). Admins and auditors read it; nobody else sees it. Nobody can edit it from the console.

## What a row shows

Newest first, each row has:

- the time (hover for the full time);
- who: a person's username, an agent, or **Operator** (the platform itself, doing what an approved change, a backup or a clean-up needs);
- what: the action in words, such as "Create user", and a short detail;
- a **Security** tag when the action matters for who can get in (below);
- what it acted on (`app/wiki`, `user/ada`, `group/cell-admins`, `cell`);
- how it ended: Done, Accepted (an agent's proposal waiting for a decision), Failed, Rolled back, or No end recorded;
- for an agent's action, a small spark that opens the agent's task, with its reasons.

A call made through a person's own assistant says "via assistant" in its detail. A support person's calls say "support (...)" with their level and who let them in.

## What is recorded

- Every call that changes something, by a person in the console, a script's machine account, an agent or an assistant. A change that cannot be recorded does not run.
- Calls the cell refuses a known caller (too low a role, an agent outside its task), as Failed with the reason. A caller repeating the same refused call is recorded once a minute.
- What the operator ran: approved changes and their rollbacks, scheduled and manual backups.
- Computers joining or leaving the cell (the **Machines** filter; not scripts' accounts, which count as people).
- The deletion of a removed person after 20 days, and the end of a support grant.
- The mails that warned the admins (action "Warn admins").
- Changes made in the identity's own admin console that concern who may do what (see Security).

Not recorded: reading (except by support accounts), calls without a valid token, an agent's own bookkeeping inside its task, and what people type: passwords and keys never appear in it.

## Find things

- **Period**: 7, 30 or 90 days. Press **Show older** to read more of the period, 200 rows at a time.
- Filters: **All**, **People**, **Agents**, **Operator**, **Machines**, **Not done** (failed and rolled back) and **Security**.
- **Export** downloads the period with the filter picked as a CSV file named `audit-<from>-to-<today>.csv`. Columns: id, started, ended, actor kind, actor, action, targets, task, outcome, detail. Give it to your own auditor or keep it for your files.

The API behind it is `listActions`; `since`, `until`, `before` and `limit` (1 to 1000) page through it. Agents and assistants cannot read it.

## Security events

These are tagged **Security**, only when they went through:

- a second factor reset;
- an admin added, or the admin group's members changed;
- rights to administer the identity itself granted or revoked, an identity credential removed, a password set, or an impersonation, when done in the identity's own admin console instead of the platform;
- the identity's own recording of admin changes found off and turned on again.

Each is also mailed to the active admins who have an email, and sent to the warning channels set under Organization (Guide: System mail and mail health), once, within an hour of it happening. The mail says who did it (a person or an agent), when, what and on what. An admin added by an agent says so in the subject. The mail is itself a row ("Warn admins") saying whom it told, so you can see that it went out. Without a mail server or a channel, the cell tries again until the event is an hour old.

If you see a Security row you did not expect, first look at who did it and the detail, then: **Lock** the account or **Sign out everywhere** (Guide: Add and manage people), take the person out of `cell-admins` (Guide: Roles: who may do what), and check the rest of that person's rows.

## When something goes wrong

- "the cell has no platform database" (503): the log is not available on this cell.
- "action record: ..." (503): the database does not answer; changes are refused until it does, since nothing changes without a record.
- A row ends "No end recorded": the record of the call never got its end, for example because the cell stopped during it; check the thing it acted on.
- A row you expect is missing: reads are not recorded; or check the period and the filter.
