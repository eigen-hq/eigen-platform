---
title: "Roles: who may do what"
summary: "What an admin, a manager, an auditor, a viewer and a person without a role see and may do, and how to give someone a role."
area: People and sign-in
icon: shield
page: /organization
---

A role says what a person may do in the cell's console and API. It is separate from which apps they may open (that comes from groups, see Guide: Groups, departments and teams). Most of your staff need no role: they open apps and share knowledge. Give roles to the few who run, oversee or read the cell, and give the least that does the job.

## The roles

A role comes from a group. Put a person into one of these groups to give them the role:

- `cell-admins`: admin
- `cell-managers`: manager
- `cell-auditors`: auditor
- `cell-viewers`: viewer

A person in several role groups gets the role that may do most: admin, then manager, auditor, viewer. A person in none has no role. The console shows your role under your name in the account menu.

### Admin

Runs the cell. Everything in this guide: people, groups, roles, sign-in rules, apps and the catalog, machines, backups, mail, models and budgets, agents, approving or rejecting any change, outside agents and tools. Admins see the Agents tab, and Organization and the Audit log in the account menu. Admins cannot lock, remove or sign out themselves: another admin does it. Keep the list short; the Security part of Organization names the accounts that can change everything.

### Manager

Decides for their departments. A manager sees the state of the cell like a viewer and, in Changes, approves or rejects updates, restarts and restores of apps that are open only to departments they belong to themselves, and those departments' teams. Everything else waits for an admin: a new app, more access, a port or address an app opens beyond the departments, a replacement of an app's setup, and anything about people, groups, settings, backups or machines. A manager sees the changes they may decide in full. They have no Organization, Audit log or Agents.

To make someone a manager of a department: put them in the department group (not only a team of it) and in `cell-managers`.

### Auditor

Reads the cell and the record, and changes nothing. An auditor sees what a viewer sees and also, under Organization, people, groups, the security overview, the sign-in rules, outside services and support accounts, and the Audit log with its export. Settings such as mail, models and backups' keys stay hidden. Agents and what runs inside the apps are for admins.

### Viewer

Reads the state of the cell: the Overview, Apps and their pages, the catalog's names, backups, Changes, machines and their load, trends, where backups go and when updates run, and which groups may open each app. A viewer sees an app's access settings but not its other settings, and a change without its technical patch. They do not see logs, pods, events from inside apps, agents' tasks, people, groups or the audit log, and decide nothing.

### No role

Sees only Knowledge: where people share how-tos, policies and links, and the guide. They can share and search entries, use Your assistant from the account menu and open the apps their groups give them. They see no Overview, no Apps tab and no Organization.

## What the console shows each role

- Everyone with a role: Overview, Apps, Machines, Backups, Changes, Knowledge. Buttons that change things are missing below admin; a line under the tabs says what you cannot do.
- Admins also: Agents, Catalog, Outside agents and Outside tools in the account menu, Organization, Audit log.
- Auditors also: Organization and Audit log, read only.

Machine accounts for scripts get the role of their groups (Guide: Add and manage people). Agent accounts (`cell-agents`) are the platform's own and have a role of their own; do not put people there. A support account from outside has no role of its own: its grant gives it one for a while (Guide: Let outside support in).

## Give someone a role

1. Open Organization, `https://console.{{domain}}/organization`, section **Groups**, and open the role group (`cell-admins` and the others are listed with the other groups).
2. Tick the person and press **Save members**. Or tick the group when you **Add a person**.
3. Tell them to sign in again. The API notices a new role within about 30 seconds; the console's tabs follow at the next load.

Take a role away the same way: untick them. A new admin, an admin removed and a changed admin role are security events: the cell mails the other admins about each (Guide: Read the audit log).

## Who may do what, in short

- Add, change, lock or remove people; groups; sign-in rules; single sign-on; support access: admin. Auditors read these.
- Approve or reject a change: admin; manager for their departments' apps.
- Read the audit log: admin and auditor.
- Read apps, changes, backups, machines: admin, manager, auditor, viewer.
- Read logs, pods and agents' tasks: admin.
- Share and read knowledge: everyone with an account.

## When something goes wrong

- "<name> is in none of the groups cell-viewers, cell-auditors, cell-managers, cell-admins: ask an admin for access": the person has no role and tried a page or call that needs one.
- "needs role admin, you are manager": the button is for admins. Ask an admin, or a manager's own decision may be missing because the app is open to more than their departments.
- A manager cannot approve a change: the app may be open to everyone or to a group outside their departments, or the change adds access or ports. An admin decides.
- A role change does not show: wait half a minute and sign in again.
