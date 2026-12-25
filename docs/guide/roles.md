---
title: "Who may do what"
summary: "What an admin, a manager, an auditor, a viewer and a person without a role see and may do, and how to give someone a role."
area: How it works
order: 2
icon: shield
page: /access
picture: roles
---

A role says what a person may do in the console and the API. Which apps they open comes from their groups instead (Guide: Sort people into groups). Most of your staff need no role: the console shows them their apps. Give one to the few who run, oversee or read the cell, and give the least that does the job.

Each role is a group: `cell-admins` (admin), `cell-managers` (manager), `cell-auditors` (auditor) and `cell-viewers` (viewer). A person in none has no role; in several, the one that may do most. Your own role stands under your name at the end of Settings.

## Admin

Runs the cell: people, groups, roles, sign-in rules, apps and the catalog, machines, backups, mail, models and budgets, agents, outside agents and tools, and every decision on a change. Only admins see Agents, the Catalog, Outside agents and tools, and Evidence, the proof they hand an auditor; with auditors, they see Team, Access, the Audit log and In and out. Keep the admins few.

## Manager

Sees the cell like a viewer and, in Changes, approves or rejects updates, restarts and restores of apps open only to their own departments and those departments' teams. Everything else waits for an admin. To make someone the manager of a department, put them in the department group, not only a team of it, and in `cell-managers`.

## Auditor

Reads the cell and the record, and changes nothing: what a viewer sees, plus Team and Access: people, groups, who stands out, the sign-in rules, outside services and support accounts, the Audit log with its export, and In and out: who gets in, and what leaves for AI providers, the internet, backups and mail (Guide: See who gets in and what leaves). Through the API they also read the sign-ins per day (`getSignIns`). Settings such as mail, models and backups' keys stay hidden, and so do agents and what runs inside apps.

## Viewer

Reads the state of the cell: Overview, Apps and their pages, Machines and their load, Backups and where they go, Changes, when updates run, and which groups may open each app. Decides nothing, and sees no logs, no conversations but their own, no people, groups or audit log.

## No role

Sees the apps their groups give them, Knowledge, where people share how-tos, policies and links, and the guide. Asks the agent for help (Guide: Get help from the agent) and uses Your assistant, from Settings. No Overview, Apps, Team or Access.

## Give someone a role

1. Open Team, `https://console.{{domain}}/team`, and click the person.
2. At the bottom of their sheet, such as "Anna in this console", each role says what it may do. Tap one: Viewer, Auditor, Manager or Admin, or **No role** to take it away.
3. Ask them to sign in again.

Access shows the same under **Console roles** as stairs: the higher the step, the more someone may do, with the people who have the role on it. Press a step to tap people in or out.

Result: the role works within about 30 seconds; the console's tabs follow at its next load. Each change to the admins is mailed to the other admins, and to whoever is no admin any more (Guide: Read the audit log).

## Details

- In short: people, groups, sign-in rules, single sign-on and support access are changed by admins and read by auditors. A change is decided by an admin, or by a manager for their departments' apps. The audit log and In and out are read by admins and auditors. Apps, changes, backups and machines are read by every role. Logs and containers are read by admins. Everyone reads their own conversations with the agents, admins read those of everyone, except where the agent opened something only its person may read: of those they see that they are there and whether they are done. Knowledge is for everyone with an account.
- A person in several role groups gets the one that may do most: admin, then manager, auditor, viewer.
- Below admin, buttons that change things are missing, and a line under the tabs says what you cannot do.
- What waits for an admin, even on a manager's department: a new app, more access, a port or address an app opens beyond the departments, a replacement of an app's setup, and anything about people, groups, settings, backups or machines. A manager sees the changes they may decide in full.
- A viewer sees the catalog's names and trends, an app's access settings but not its other settings, and a change without its technical patch. Events from inside apps and containers are for admins.
- Admins cannot lock, remove or sign out themselves: another admin does it. **Console roles** on Access names every account that can change everything.
- The console does not let you change your own role: another admin does it. A new admin, an admin removed and a changed admin role are security events.
- Machine accounts for scripts get the role of their groups (Guide: Add a person). Agent accounts (`cell-agents`) are the platform's own, with a role of their own: do not put people there. A support account has no role of its own; its grant gives it one for a while (Guide: Let outside support in).
- The message "... is in none of the groups cell-viewers, cell-auditors, cell-managers, cell-admins" means the person has no role and tried a page or call that needs one. "needs role admin, you are manager" means the button is for admins, or the app is open to more than the manager's departments.
- A role change that does not show: wait half a minute, and sign in again.
