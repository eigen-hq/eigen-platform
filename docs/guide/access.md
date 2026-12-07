---
title: "Who can open an app and how people sign in"
summary: "Limit an app to groups or departments, see who decides, and understand how people sign in to each kind of app."
area: Apps
icon: lock
page: /apps
---

Every app of the cell has a list of who may open it. By default it is everyone with an account of the cell. You can narrow it to groups. This section also explains the three ways people sign in to an app, and which apps skip the cell's sign-in.

## Who can open it

Open the app's page at `https://console.{{domain}}/apps` and find the section **Who can open it**. The tags show the current rule:

- `everyone with an account`: no group is set. Anyone with an account of the cell may open the app. People without any role in the cell (most of your staff) are in this group too.
- One or more group names: only members of those groups.
- `<name> only`: a personal app of that person (see Guide: Personal apps).
- `anyone, no sign-in`: the app does not use the cell's sign-in (see below).

To change it:

1. Press **Change who can open it** (admins only).
2. Tick the groups. A group can be a plain group, a department or a team (see Guide: Groups, departments and teams). Members of a department's teams get the app of the department too; a team gets its own apps.
3. Press **Propose**. With no group ticked, everyone with an account may open the app again.

The new rule is a change, not an instant switch: it applies once someone approves it under Changes at `https://console.{{domain}}/changes` or in the waiting slip on the app's page, **Waiting for a decision**. An admin's own assistant or script can make the same proposal with `setAccess`, and an agent can propose it as a change of the app (`updateApp`), but an agent never applies it by itself: widening who may use an app always waits for a person.

People get their new access at their next sign-in. A person the rule turns away sees a page of the cell and never reaches the app. People already signed in to an app keep its own session until it runs out; to cut someone off at once, lock their account (see Guide: Add and manage people) and end their sessions.

## Who decides

- Admins decide on everything.
- A manager decides on updates, restarts and restores of apps that are open only to their departments and those departments' teams: an app with at least one group, every group of them inside their departments. A change of the groups themselves is theirs to decide only while the groups before and after stay within their departments. An app open to everyone is no department's, so its changes wait for an admin. Installs, removals, ports, extra names and new deploys also wait for an admin.
- An auditor and a viewer see the rule and decide nothing.

A manager sees a slip that waits for an admin as "Waiting for an admin" with the plan, and can only read it.

## How people sign in to an app

Each app has one of three ways in. It is chosen when the app is installed (catalog apps come with their own) and shown on the app's page and on the catalog tile as "Behind your cell's sign-in", "Sign-in with your cell account" or "Open to anyone with the link".

- The cell's sign-in in front. The cell puts a sign-in page of its own, at `auth.{{domain}}`, before the app. After it, the app knows who is there. People type their cell account's name and password, and a second factor if your sign-in rules ask for it. The session lasts 24 hours, then they sign in again quickly. The app needs no account system of its own; this is the way for apps that have none, and the only way for a personal app.
- The app signs in with cell accounts. The app has its own sign-in screen with a button for the cell's account. The same accounts and second factor, and the app keeps its own roles. Apps with phone and desktop clients use this way; the clients sign in the same way (see Guide: Apps on phones and computers).
- Open. The app does not use the cell's sign-in at all. Anyone with the link can open it, as for a public page or a form.

The sign-in rules, second factor and app passwords are in Guide: How people sign in.

## Apps without the cell's sign-in

An open app cannot be limited to groups. Its page says "This app has no sign-in of the cell, so it cannot be limited to groups", and the **Change who can open it** button is not there. Anything that must stay private needs the cell's sign-in, or the app's own login. If an app has its own user list inside, who may do what there is that app's own setting, not the cell's.

Open ports and extra names of an app also skip the cell's sign-in, because they are for devices and programs that cannot sign in through a browser. That is why an admin approves each one (see Guide: Ports, calls and the firewall). An app behind the cell's sign-in cannot have an extra name, since the sign-in could not guard a data stream.

## What can go wrong

- A person gets the cell's page instead of the app: they are not in a ticked group. Add them to the group (Organization) or tick another group; the new access applies at their next sign-in.
- The change to the groups does not apply: it waits for an approval. Look under Changes; for an app open only to departments a manager can decide, otherwise an admin.
- "Everyone" still opens the app after a change: the change has not been approved yet.
- A person is signed in to the cell but cannot reach an app that signs in with cell accounts: ask them to sign out of the app and in again.
