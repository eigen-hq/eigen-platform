---
title: "Decide what waits for you"
summary: "Approve or decline what agents and people propose, see what applied by itself, read the change log and undo an update."
area: Agents and changes
icon: changes
page: /changes
---

Every change to an app of the cell is a change with a record: an install, an update, a restart, a restore from backup, a removal, a settings change. The page `https://console.{{domain}}/changes` shows what waits for a decision on top and the change log below it. The platform does the work behind a yes, the same way every time: snapshot, change, health check, rollback if it fails, entry in the log.

## What waits for a decision

**Waiting for a decision** lists each change that needs a person, newest first. The top line says who decides: "you", "an admin" or "you or an admin". Each row is a slip with who proposed it (a person, or an agent such as Ops) and when, the app and what happens to it, and the reason. The agent's reason, if it gave one, is written in its words.

Press **See the plan** on a slip to read:

- The steps that run after a yes, for example Backup, Apply the change, Health check, Done.
- The risk (low or high) and what protects it: a backup first, a rollback if the health check fails, nothing to back up.
- For a restore, which backup it brings back.
- For an install or an update that touches access, what the app gets: who signs in, who may open it, ports opened on the cell's address past the sign-in, data it keeps, keys, models, the internet, and "Runs on amd64 machines only" (or arm64) when its images run on one kind of machine. Items that reach past the cell's sign-in are marked as warnings.
- For a new version or an install, the image it is fixed to ("image sha256:1ae5d2259a11 fixed now" beside the version): a yes runs exactly that image, even if its tag moves later, and a rollback of an update brings back the one running now. The change's page lists the whole digest under **Image**.
- What a rollback does: "puts the previous settings back on the data as it is" (nothing written is lost), or "brings back the backup taken right before the change" (what the app writes from then until the rollback is lost). A grown volume or database never shrinks again, and the slip says so.
- When an agent tried the change on a copy of the app first, how that went, for example "it ran healthy, 2 of 2 checks passed".
- The checks it carries (see below), and the exact change as text, under **The exact change** (the manifest for an install).

Then press **Approve** or **Decline**:

- **Approve** starts the change. A yes holds for exactly what you saw: if the app changed since you opened the slip, the platform refuses ("changed since you looked at it: look at it again") and you read the new plan. Choosing one option of an agent's answer sets the other options aside, since they exclude each other.
- **Decline** asks to confirm ("Yes, decline" or **Keep it**). You may write a reason, up to 1000 characters ("Not during office hours; try after 18:00"). The agent that proposed the change hears it as your reply and proposes something else instead of the same thing again. A manager's reason stays on the change.
- **Edit the checks** (or **Add checks**) lets you change what proves it worked before approving; the button then reads **Approve with these checks**. See Checks below.

Who may decide: admins decide everything. A manager decides updates, restarts and restores of an app that belongs to their department (or its teams); installs and removals wait for an admin. Everyone else sees the plan only, marked "Waiting for an admin". Assistants never approve (see Guide: Connect your own assistant). A change that waits long does not expire.

Where else it shows: an agent's proposal shows on its task under **Options** or **Changes it proposed**, with the same slip, so you can decide without leaving the answer. Overview lists the newest five that wait.

## What applies by itself

Agents carry out work; they do not only suggest it. A change that the platform can undo applies itself, marked "approved automatically (undoable)". These are the rules, and the API decides them from the change itself, never the model:

- Restarts. A restart changes neither the settings nor the data.
- Updates that change only the version, image tag, digest, title or resources, for an app that keeps no data (no database, no volumes). For an app with data, only its title or resources apply by themselves, because a new version may change the data so that the old one no longer runs on it. A chart app applies nothing by itself.
- Settings the app's own manifest marks as safe (plain values such as a log level), when nothing else changes with them.
- Installing an app from the catalog as it is, except its own subdomain, on a fresh name (no earlier installation's data in the way). Its undo is a removal.
- Two not done by agents: the operator's update of an app to the catalog's version in the cell's update window, and a new build of a company app from the repository it follows, when the app or cell lets those apply themselves. They are in the log and the daily mail like the agents' changes.

All of these need an admin or the platform to have asked for the task. A task a person's own assistant opened or answered never applies a change by itself, and it stops if an earlier change of the task failed. Whatever does not match waits: deleting data or backups, a restore over the current state, removing an app, an install from outside the catalog, a change of who may open an app or of its ports, needs or source, anything that reaches outside the cell (mail host, domains, the backup target, the model provider), anything that costs money, and every widening of rights. Settings such as mail, backup target and models are proposals you approve on the task.

Personal apps restart on their own but nothing else. To see more first: under **Edit** on an agent, **Ask first** makes it ask before updates or restarts (see Guide: Control what the agents may do). An app's health and the checks still run on what applied itself, and a failed one is rolled back.

You hear about it two ways. Each change that applied itself is in the change log, marked "approved automatically (undoable)". And the platform mails the admins once a day, with the subject "What changed on its own": each such change with when, what, which agent and task, how it ended and why, and a link. A quiet day sends nothing. Without a mail server or an admin with an address the log is all (see Guide: System mail and mail health).

## The change log

**Change log** lists every change, with the time, the app, what it did ("Update Wiki to 2.4", "Bring back Wiki from a backup", "Remove Wiki, keep its data"), who asked, and a state tag: **Waiting**, Queued, Running, **Applied**, **Rolled back**, Failed or **Declined**.

- The tabs **All**, **By people**, **By agents** and **Not applied** (declined, rolled back or failed) filter it.
- Above the list, a chart shows 30 days, one bar per day, in colors for applied, failed or rolled back, declined and under way. Press a bar to show only that day; press it again, or the day chip, to clear it.
- **Export** downloads the shown rows as a CSV file.

Open a change to see **Where it stands**: its steps with their states, the checks, state, risk, what protects it, the reason, why it was declined, the backup taken before (for a restore, the one it brought back), who may open the app, when it was asked and ended, and its reference name. **How the agent got there** opens the task.

## Checks

An install, an update or a restart can carry checks, up to eight, that prove it worked after the health check passes: memory below a limit, processor below a limit, response time below a limit, no restarts, or no log line with a given text, each for a number of minutes from 1 to 7 days. They start two minutes after the app is healthy. A check shows Passed, Failed, Inconclusive (the metrics did not answer; it never counts as passed), Watching or Checking.

- A check that fails within the first 15 minutes: an update rolls back, an install fails and the app stays for a diagnosis, a restart fails and a diagnosis task opens.
- A check that runs longer than that, up to 7 days, only opens a diagnosis task when it fails. It does not roll back, because the app may hold new data by then.
- While a change is in its checking window, no other change of the same app starts.

## Undo an update

Open a finished update and press **Undo this change**. It puts back what the update replaced, as a new update with a backup first, a health check and a rollback, approved by you. It works only while the app is as that update left it, and only for updates: if the app changed after it, the platform answers "undo the later changes first, newest first". Restarts, restores and installs have no undo (remove an app to undo an install). Only admins press it.

## See what a change did

On an app's page and on a machine's page, each chart marks the actions in its time span (agents' in their color, failed ones as needing a look). Admins can open one to see its impact: key figures (processor, memory, share of probes reached, response time, errors) over 1 hour, 1 day and 1 week before it started and after it ended, with the change from before to after, and the other actions in those windows. It never says the action caused a change in the figures.

## When something goes wrong

- A change stays **Waiting**: nobody with the right has decided. Press **Approve** or ask an admin.
- **Rolled back**: the health check or a check failed after the change, and the platform put the previous settings back. The reason is on the change. The data is kept as it is; the backup taken before is named, and a person decides whether to restore it.
- **Failed**: the change did not run to its end; its page says why. For an install, the app stays so an agent can diagnose it.
- An update that "changed nothing" and ran no checks shows its checks as "Did not run".
- "changed since you looked at it": the app moved on; reload the slip and read it again.
