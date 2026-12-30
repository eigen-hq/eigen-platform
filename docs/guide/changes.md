> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Decide what waits for you

Approve or decline what agents and people propose, approve an update with another version, read what changed this week, and undo an update or a restore.

Some changes need a person: an agent or a colleague proposes them, and they wait until someone with the right says yes. Changes, `https://console.cell.example.com/changes`, shows them on top and what changed this week below. Why some changes wait and others apply by themselves: [How changes happen](https://get.eigen-platform.com/docs/guide/how-changes.md). What staff ask for waits there too: [Decide what staff ask for](https://get.eigen-platform.com/docs/guide/requests.md).

Before you start: admins decide everything. A manager decides updates, restarts and restores of an app of their department; installs and removals wait for an admin.

## Decide on a change

1. Open Changes. **Waits for you** on top shows each change only a person can decide, newest first, with who proposed it and why. A long list shows the first few and opens to the others.
2. Press **Approve** to run it as proposed, or **Decline**. Nothing else changes until you answer. **Later** puts it off until tomorrow at eight, for you alone: it then stands under **Put off** at the end of the page, and **Show it now** gets it back right away.
   When several updates wait for the same approval, an offer names them and one press approves them all; each still backs up first and goes back by itself if its app does not come up.
3. To see first what it does, press the change itself. Its page shows **Waits for you** on top: who proposed it and why, **Why it asks first**, and what the app gets with it. Below it, **What approval does** draws the app before and after the change and the steps in between, and **If it goes wrong** says what a rollback would do.
4. Optional: press **Change the checks** (or **Add checks**) to set what proves the change worked.
5. Optional, for an update: press **Edit the change** to approve another version or setting than the one proposed, for example `"version": "2.3"` instead of `"2.4"`.
6. Press **Approve** (or **Approve as edited**), or press **Decline** and write why, then **Yes, decline**. The agent that proposed it hears your reason and proposes something else.

Result: an approved change runs, and the week below shows how it ended: done, or rolled back if the app was not healthy afterwards.

Tip: an agent's proposal also shows in its conversation, so you can decide without leaving the answer.

## Read what changed

The picture has a row for each app and a column for each day. Every change is a block, so a higher stack means more changes. The agents' blocks are blue, people's are white or black, and an orange one did not work.

1. Press **All**, **Agents** or **People** to see who made what; press an area such as **Apps**, **Access** or **Backups** to see only its changes. The picture keeps the rest of the week, faded.
2. Press an app, a day or a stack to read only that. **Show everything** goes back.
   The last column, **Planned**, shows what is coming in the next days, as outlines: updates waiting for the update window, the next backups, restore tests, and planned work on a machine. Press it to read only those. Nothing in it is guessed: each comes from the update window, an app's backup schedule, the weekly restore test rule or the planned work an admin set.
3. Below the picture, the changes stand by day, each with the app it touched and who did it on its corner, and how it ended when it did not go well. **Show the whole week** lists more, and **Show older changes** goes back a page at a time, through this year and the three before it.
4. Press a change to open it: the app before and after it, the steps it ran, why it ran, **The proof** (its checks, each figure against its limit), and **How the agent got there** for an agent's change.

Admins and auditors also see when someone locked a person out or let them back in, and who did it. A person pausing or starting their own assistant is a change like any other, and so is an admin pausing or starting an app of the company ([Install an app](https://get.eigen-platform.com/docs/guide/apps.md)).

When an agent's change did not work, it says so itself: the row starts with "My mistake", says what went wrong in plain words and what the agent did about it, such as the change it proposed instead. This holds for a change that failed or rolled back, and for one whose task's receipt says it did not help.

## Approve a setting an agent proposes

What needs a password or key, such as the backup target, mail and models, is a proposal on the agent's task, not on Changes. So is a call of an outside tool you did not ask for.

1. On the task, check the values and fill in the fields only you can fill, such as a password or a key.
2. Press **Yes, do it**, or **No**.

Result: the keys go straight to the setting's secret, never to the task or the agent.

## Undo an update or a restore

1. In the week on Changes, press **Undo** beside the finished update or restore.
2. Or open it and press **Undo this change**.

Result: a new change puts back what the first one replaced, with a backup first and a health check. An update gets its previous settings back. A restore gets back the data from just before it, from the backup it took first; what people wrote since the restore goes, and stays in the undo's own backup. Only admins can undo.

## Good to know

- A check proves a change worked after the health check: memory, processor or response time below a limit, no restarts, or no log line with a given text, for a time you set.
- A change's page shows **What changed**, **Why**, and what happens **If it goes wrong**. **Show for technicians** lists its backup, image and reference; **Show the exact change** shows what it writes.
- On an app's or a machine's page, each chart marks the changes in its time span. Admins open one to compare processor, memory, response time and errors before and after it. It never says the change caused a difference.
- Restarts and installs have no undo. To undo an install, remove the app ([Remove an app](https://get.eigen-platform.com/docs/guide/remove-app.md)). A restore of the mailboxes has none either: restore an earlier copy on the Mail page, under Mail backup.
- When an agent proposes another change for the same app in a later turn of its task, after your reply or after the news of a change, its earlier change that still waits is set aside: the log shows it "replaced by the agent's revised change", and you decide only the new one.

## If it does not work

- Every failure in the console reads the same way: what happened, why, and what to do, with a button for the step that helps. **Try again** repeats what you did, where that helps. Admins press **Fix with agent**: Ops looks into it right there, with all of it as context, and you can answer it. **Show for technicians** shows the failure's code, the record that proves it and the technical text.
- **Waiting** for long: nobody with the right has decided. A change that waits does not expire. Approve it, or ask an admin.
- **Rolled back**: the health check or a check failed, and the platform put the previous settings back. The data stays as it is; the change names the backup taken before, and a person decides whether to restore it ([Restore data from a backup](https://get.eigen-platform.com/docs/guide/restore.md)).
- Failed: the change did not run to its end; its page says why. A failed install leaves the app so an agent can diagnose it.
- "Nextcloud changed since you looked at this change": the app moved on since you opened the change. Read the new plan, then decide.
- "undo the later changes first, newest first": the app changed after that update. Undo the later ones first. The same holds for a restore: another update or restore of the app after it is undone first. More room the app got since is in nobody's way: it stays, and the rest goes back.
- "The backup from before restore ... is gone": the backup a restore took first is no longer kept, so the state before cannot come back. Restore another backup ([Restore data from a backup](https://get.eigen-platform.com/docs/guide/restore.md)).
- "Only an admin decides on this change as you edited it": as a manager, your edit opens the app to more people, a port, the platform or people's mail. Approve it as proposed, or ask an admin.
- **Edit the change** is missing: only an update's own change can be edited. A restart, restore, removal or install has no settings to edit, and a deploy's update or an undo writes a whole manifest. Decline it and say what you want instead.
- An update that changed nothing shows its checks as "Did not run".

## Details

- The change's page also shows: for a restore, which backup it restores, and the file when one file comes back; for an install or an update that touches access, what the app gets (who signs in, who may open it, ports past the sign-in, data, keys, models, the internet, the kind of machine it runs on), with what reaches past the sign-in marked as a warning; the image the version is fixed to, under **Image**; how a copy of the app ran when an agent tried the change there first; and **Show the exact change**.
- A rollback either "puts the previous settings back on the data as it is", or "restores the backup taken right before the change", losing what the app wrote since. A grown volume or database never shrinks again, so a change that only gave more room has no undo: its page says **The room stays**.
- A yes holds for exactly what you saw. Choosing one option of an agent's answer sets the others aside. **Change the checks** turns the button into **Approve with these checks**.
- **Edit the change** approves your edit in the same step, never before: the platform checks it as it checks a proposal, fixes the image of the version you set, and rates its risk again. The change keeps what was proposed beside what runs (`proposed` and `patch` in `getChange`), and your name as the one who approved, so the log shows who changed what. The agent hears what ran. A manager decides an edit only when they decide both the change as proposed and as edited.
- What the cell still needs stands ready at once: the last month, and the newest 20 changes of each app. Everything older moves into the platform's database and comes when you ask for it, with the same page and the same words (`before` of `listChanges`). In a cell with more than 500 changes in a month the oldest go there sooner, never within a week. There they stay this year and the three after it.
- A decline's reason takes up to 1000 characters; a manager's stays on the change. Everyone else sees the plan only, marked "Waits for an admin". Your assistant approves or declines for you when you tell it to; to delete data for good it needs your approval to exactly that.
- Checks: up to eight per install, update or restart, each for 1 minute to 7 days, starting two minutes after the app is healthy. States: Passed, Failed, Inconclusive (never counts as passed), Watching, Checking. A check that fails within 15 minutes rolls an update back, fails an install (the app stays for a diagnosis) or fails a restart and opens a diagnosis task; later it only opens a diagnosis task. While a change is in its checking window, no other change of the same app starts, except after an install: once the app is healthy, the next change starts and the checks of the install stop.
- Overview lists the newest five changes that wait.
- Everything that waits for you is also one list with one count, `listInbox`: changes to decide, what staff asked for, an agent's question, setting, right or to-do, an alert of the malware sensor to judge, and what waits inside your apps, such as an invoice before it goes out. Start shows the same list. An app's own buttons work right there, and its name on top says where it waits; when an app does not answer just now, the list says so. Not every app can tell: an app of your own does once its manifest names the tool for it (`mcp.waiting`). Each entry says what it is about, who asked and when, and the calls that answer it. An admin sees all of it, a manager the changes of their departments' apps, and everyone what waits for them in the apps they open. Your own assistant and the agents working for you read the same list (never staff's own words), tell you what waits, and carry out what you decide: "approve the first two". What was asked about an app ends by itself when the app is removed: the proposal, question or right leaves the list and stays in its conversation, which says why. `snoozeInbox` puts one entry off for you alone, up to 30 days: it leaves the count and comes back by itself.
- The picture covers the last seven days, counted as on Start. **Export as a record** downloads the shown rows as CSV.
- An undo works only while the app is as that update or restore left it. A restore's undo works as long as the cell keeps the backup the restore took first, as long as any backup ([How backups keep your data safe](https://get.eigen-platform.com/docs/guide/how-backups.md)). Scripts with an admin's account call `undoChange`. Your assistant and the agents undo one when you ask for it; an agent never does so on its own.
- A setting's proposal can be approved only once the agent has answered or asked. **No** tells the agent, which hears your reason when you reply.
- A change's impact compares 1 hour, 1 day and 1 week before it started and after it ended, with the other actions in those windows.
