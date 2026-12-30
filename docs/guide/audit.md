> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Read the audit log

See who changed what in the cell and when, find what failed or touched security, and export it.

The audit log answers "who did this, and when?". It records every change in the cell, by people, scripts, agents and the platform itself. Nobody can edit it from the console.

Before you start: you need the admin or auditor role. Nobody else sees the log.

## Find what happened

1. Open the Audit log, `https://console.cell.example.com/audit`. It is a tab of **Security and updates** in the sidebar, as **Audit log**.
2. The sentence at the top says whether everything of the period went through, how many actions touched security, and what broke meanwhile. Under **Who did what** each person and agent has a row and each day a column, today on the right: the number in a field is how many things they did. An orange line under it is the part that did not go through.
3. Type your question at the top, such as "What did Jonas change last week?", and press **Find it**. It understands names, apps, times (today, yesterday, last week, this month, a weekday, the last 10 days), what was done (restarted, updated, removed), what broke ("Was Nextcloud down last night?"), and **Did not go through** or **Security**. The question stays in your browser.
4. Or tap: a face shows one person or agent, their field of a day, a day everyone on it, and under **On** an app's logo what happened to it. **All**, **People**, **Agents**, **The platform**, **Machines**, **Did not go through** (failed and rolled back), **Incidents** (what broke or was at risk) and **Security** pick a kind. What you picked stands above the list; press one to take it away, or **Show everything**.
5. Pick the period beside **Who did what**: 7, 30 or 90 days. To read further back in it, press **Show older**.

Result: the days, newest first, each told in sentences: who did what, with the time on the right. The same thing done several times is one; press it to see each. What did not go through is orange and says "tried to"; what still waits for approval, is under way or touched security says so. Once somebody decided, the entry says how it ended; without a yes it reads "tried to".

Press what someone did to open it: who did it and when, the detail, what it acted on (each opens its page; a change has its plan and its way back), the agent's task with its reasons, and how it ended. For an action on an app or a machine, an admin presses **What it did to** the app to see its key figures before and after, and what else happened to it around then. **Find out why** hands one that did not go through to the agent.

## Take back what was done

For what someone did with people, groups and who opens an app: a new account or group, who came in or left, or a whole job an agent did in one go.

1. Open the entry. **What was done** lists each thing. When an agent took several steps for one answer, they stand together, as **All that was done in one go**, whichever of them you open.
2. Press **Undo**. You need to be an admin.

Result: all of it is as it was before, and the list is crossed out. What an undo cannot reach, such as a command that ran inside an app, is named before and after. The undo is an entry of its own, with your name.

When somebody works with it by now, the platform changes nothing and says what is in the way: an account someone has signed in to or that has a mailbox, a group others came into or that opens something else, or a setting someone changed again. Then do what it recommends, such as removing the person under Team.

An update, a restore or another change of an app is undone on its own page ([Decide what waits for you](https://get.eigen-platform.com/docs/guide/changes.md)).

## Good to know

**The platform** stands for what the cell did by itself: what an approved change, a backup or a clean-up needs.

It also writes down what broke, each once: "noticed an outage of", "noticed a sign of an attack in" and "noticed a problem with". While it lasts, **not over yet** stands beside it. Press it to read what it was, how long it took and **What the agent found and did**. Nobody has to report anything for that.

## Export it

Press **Export as a table**. It downloads the period, with the filters you picked, as a CSV file named `audit-<from>-to-<today>.csv`. Keep it for your files. For an auditor, the whole proof (changes, access, backups, incidents and updates in one file) is on Evidence ([Hand proof to an auditor](https://get.eigen-platform.com/docs/guide/evidence.md)).

## Act on a security event

An action marked **Security** matters for who can get in, such as a new admin, a reset second factor or sign-in rules changed outside the platform. The cell also mails it to the other admins and to the person it was done to. When you see one you did not expect:

1. Read who did it and the detail.
2. Lock the account, or sign it out everywhere ([Remove a person, or restore them](https://get.eigen-platform.com/docs/guide/remove-person.md)).
3. If they are an admin, take the role away from them ([Who may do what](https://get.eigen-platform.com/docs/guide/roles.md)).
4. Check the rest of that person's actions.

## If it does not work

- The log is not available (503, "the cell has no platform database"): this cell has no platform database.
- An action record error (503): the database does not answer. Changes are refused until it does, since nothing changes without a record.
- An action failed with "cut off: the platform restarted while this ran": the cell stopped or updated itself in the middle of it, and nobody knows how far it came. Look at the thing it acted on before you do it again.
- A row you expect is missing: reads are not recorded. Or check the period and the filter.

## Details

- Recorded: every call that changes something, by a person in the console, a script's machine account, an agent or an assistant; a change that cannot be recorded does not run. Calls the cell refuses a known caller (too low a role, an agent outside its task), as Failed with the reason; a repeated refused call once a minute. What the operator ran: approved changes and their rollbacks, scheduled and manual backups, and each weekly restore test. Computers joining or leaving the cell (the **Machines** filter). The deletion of a removed person after 20 days, and the end of a support grant. The mails that warned the admins ("warned the admins"). What broke, once the cell is sure of it or acts on it: an app that does not run any more, a part of the cell that fails its checks, a warning it gave to an agent or told people of, what the sensor and the malware scanner found. Not a person's own app that does not run, a copy, a paused app or a planned restart. Changes in the identity's own admin console that concern who may do what.
- Not recorded: reading (except by support accounts), calls without a valid token, an agent's own bookkeeping inside its task, and what people type: passwords and keys never appear.
- How long it stays: this year and the three before it, and so do the changes with their plan and checks. A conversation with the agents goes a year after its last word ([Know what is kept about people, and for how long](https://get.eigen-platform.com/docs/guide/data-protection.md)).
- A call through a person's own assistant says "via assistant" in its detail. A support person's calls say "support (...)" with their level and who let them in. Open a row for the full time.
- **Show older** reads 200 rows at a time. The CSV has the columns id, started, ended, actor kind, actor, action, targets, task, outcome, detail.
- Tagged **Security**, only when they went through: a second factor reset; an admin added, or the admin group's members changed; in the identity's own admin console, rights to administer the identity granted or revoked, an identity credential removed, a password set, or an impersonation; an admin made with the platform's own key; the sign-in rules changed outside the platform ([Set the sign-in rules](https://get.eigen-platform.com/docs/guide/sign-in-rules.md)); the identity's own recording of admin changes found off and turned on again.
- Each security event is mailed to the active admins who have an email and sent to the warning channels ([Get warnings by mail or chat](https://get.eigen-platform.com/docs/guide/warnings.md)), once, within an hour. The mail says by name who did it, when, what and to whom; an admin added by an agent says so in the subject. Whoever did it gets none, and neither does a new admin. Someone whose second factor was reset, whose password was set or who is no admin any more reads it as "Your ...", with whom to ask, also when they are no admin. The mail is itself a row ("warned the admins") saying whom it told. While the mail server or a channel is down it gets the message later, and the row says so. Without either, the cell tries again until the event is an hour old.
- The API behind it is `listActions`; `since`, `until`, `before` and `limit` (1 to 1000) page through it, and `task` shows what one task of an agent did. `undoAction` takes an entry back whose `undo` is `open`, and with it every other of the same `task` and `run`; one that is undone says so and by which entry. A new account nobody used goes for good at once, so its username is free again. An admin's or auditor's assistant reads it for them, and so does an agent they ask.
