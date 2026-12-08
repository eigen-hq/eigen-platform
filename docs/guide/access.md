---
title: "Choose who can open an app"
summary: "Limit an app to some groups or departments, or open it to everyone with an account again."
area: Apps
order: 5
icon: lock
page: /apps
---

Every app has a list of who may open it. At first that is everyone with an account of the cell. Narrow it to groups when an app is for some people only.

Before you start: you need an admin role, and the groups you want (Guide: Sort people into groups).

## Limit an app to groups

1. Open the app's page from Apps, `https://console.{{domain}}/apps`, and find **Who can open it**.
2. Press **Change who can open it**.
3. Tick the groups. A group can be a plain group, a department or a team.
4. Press **Propose**.
5. Approve it under Changes, `https://console.{{domain}}/changes`, or in the slip **Waiting for a decision** on the app's page.

Result: people get the new access at their next sign-in. A person the rule turns away sees a page of the cell and never reaches the app.

To open the app to everyone again, untick every group and propose that.

## Read the rule

The tags under **Who can open it** show the rule:

- `everyone with an account`: no group is set. This includes people without any role in the cell, which is most of your staff.
- One or more group names: only members of those groups.
- `<name> only`: a personal app of that person (Guide: Run an app just for yourself).
- `anyone, no sign-in`: an open app. It cannot be limited to groups, and **Change who can open it** is not there.

## Good to know

- Members of a department's teams get the department's apps too. A team gets its own apps.
- People already signed in to an app keep its session until it runs out. To cut someone off at once, lock their account and end their sessions (Guide: Remove a person, or bring them back).
- Each app has one of three ways in, shown on its page and catalog tile: "Behind your cell's sign-in", "Sign-in with your cell account" or "Open to anyone with the link". Anything that must stay private needs the cell's sign-in or the app's own login.

## If it does not work

- A person gets the cell's page instead of the app: they are not in a ticked group. Add them to the group on Organization, or tick another group.
- The new rule does not apply, and everyone still opens the app: the change waits for an approval under Changes.
- A person signed in to the cell cannot reach an app that signs in with cell accounts: ask them to sign out of the app and in again.

## Details

- Who decides: admins on everything. A manager decides on updates, restarts and restores of an app open only to their departments and their teams, and on a change of its groups while the groups before and after stay within their departments. An app open to everyone is no department's. Installs, removals, ports, extra names and new deploys wait for an admin. A manager sees such a slip as "Waiting for an admin" and can only read it. Auditors and viewers see the rule and decide nothing.
- An admin's assistant or script proposes the rule with `setAccess`. An agent can propose it as a change of the app (`updateApp`), but never applies it by itself: widening who may use an app always waits for a person.
- The cell's sign-in in front: a sign-in page at `auth.{{domain}}` before the app, with the cell account's name, password and second factor if the sign-in rules ask for it. The session lasts 24 hours. It suits apps without accounts of their own and is the only way for a personal app.
- Sign-in with cell accounts: the app has its own sign-in screen with a button for the cell's account, and keeps its own roles. Apps with phone and desktop clients use this way (Guide: Use apps on phones and computers).
- Open: anyone with the link, as for a public page or a form. Who may do what inside an app with its own user list is that app's setting.
- Open ports and extra names skip the cell's sign-in, because they are for devices and programs that cannot sign in through a browser, so an admin approves each one (Guide: Open a port for an app). An app behind the cell's sign-in cannot have an extra name.
- Sign-in rules, the second factor and app passwords: Guide: How people sign in.
