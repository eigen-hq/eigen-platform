---
title: "Add a person"
summary: "Add someone to the cell and send their invite, so they choose a password and open the apps of their groups."
area: People and sign-in
order: 1
icon: users
page: /organization
---

Everyone who signs in to the cell has an account. When someone joins your company, add them: they get an invite, choose their own password and open the apps of their groups.

Before you start: you need an admin role. For an invite by mail, the cell must send mail (Guide: Set up the cell's mail) and you need the person's email.

## Add a person

1. Open Organization, `https://console.{{domain}}/organization`. It is in the account menu, under your initials at the top right.
2. Under **People**, press **Add a person**.
3. Fill in **Username** and **Name**. The username cannot change later.
4. Fill in **Email**, so the invite reaches them by mail. Without one, apps know them by an address the cell gives them, `firstname.lastname@{{domain}}` (on your own mail domain once the cell has one, with a number when the name is taken; their mailbox's address when they have one), shown on their row with "in apps". Change it any time by entering an email.
5. Leave **First password** empty. The cell then sends an invite.
6. Under **Groups**, tick the groups of their team or department. They get the apps open to those groups (Guide: Sort people into groups).
7. Press **Add**.

Result: the person is in the list, and their row shows the invite.

Tip: to give someone a role in the cell, tick its group too, such as `cell-admins`. Most people need no role: they only use apps. See Guide: Who may do what.

## Send the invite

The invite lets the person choose their own password, and set up a second factor when the cell asks for one. It comes one of two ways:

- By mail: when the cell sends mail and the person has an email, they get a link that works for 7 days. The mail names their username and where they sign in. Their row says "Invite mailed to <address>" and when it runs out.
- As a one-time password: without mail or an email, the console shows it once on their row. Press **Copy**, hand it to the person with the address `https://console.{{domain}}`, then press **Done**. At their first sign-in they choose a password of their own.

To send an invite again, press **Invite** on their row. A new invite replaces the open one.

## Set up a new employee, in order

1. Add them with their email and the groups of their team or department.
2. They get the invite mail, choose a password and, at their first sign-in, set up an authenticator app.
3. Give them a mailbox if you run the cell's mail (Guide: Give people a mailbox).

## Good to know

- Apps that take their people from the cell have a new person within a minute, before their first sign-in, so coworkers can already share with them.
- Agents and your own assistant cannot add, change, lock or remove people. Asked, they point you to these steps.
- Someone stuck at sign-in: Guide: Help someone who cannot sign in. Someone leaving: Guide: Remove a person, or bring them back.

## If it does not work

- The username is taken: by a person, an agent, or a removed person not yet deleted. Restore them, or **Delete now** on their row frees the name.
- A personal app holds the username: it still owns one, or one is being installed. Remove or cancel it first. Removing a person takes their own apps along; while such a removal runs, the message names that change, and the name is free once it ends.
- The email is refused: it is the address an app sends mail from. Or the cell runs its own mail server and the address is on `{{domain}}` but is not `<username>@{{domain}}`: such an address belongs to that person's mailbox only.
- The invite is refused for a locked person: unlock them first (Guide: Help someone who cannot sign in).
- The buttons are missing: only admins add and change people. Auditors only read the list.

## Details

- A username has 2 to 63 characters: lowercase letters, digits, dot, underscore and hyphen, starting with a letter or digit.
- A **First password** lets the person sign in at once, without an invite ("can sign in now"). It needs at least the cell's password length, 12 characters unless you changed it (Guide: Set the sign-in rules).
- Until a mailed link is used, the old password keeps working. A one-time password replaces the current password at once and signs in as that person, so give it only to them. Removed people, machine accounts and superusers (managed in the identity itself) get no invite.
- Tags in the list: **Locked** (cannot sign in), "Removed, deleted on <date>", **No second factor**, **Unused** (no sign-in for 90 days) and **Machine** (a script's account). Agent accounts (`agent-...`) belong to the platform's agents and are listed apart under **Agent accounts**.
- Accounts for scripts (machine accounts) call the platform's API. They have no password, email or second factor of their own. Press **Add a person**, tick **A script's machine account**, fill in username and name, and tick the least groups the script needs: its role is the highest of its groups (a `cell-viewers` script only reads). **Add** shows its app password once, with **Copy**: keep it in the script's own secret store.
- The script exchanges the app password for an access token: a POST to `https://auth.{{domain}}/realms/cell/protocol/openid-connect/token` with `grant_type=password`, `client_id=cell-api`, `scope=openid`, the username and the app password. The token works as a bearer token on `https://api.{{domain}}`; the API's description is at `https://api.{{domain}}/openapi.yaml`.
- **App password** on a machine account's row makes a new one and ends the old one at once. People and agents get none.
- The API refuses lock, remove, invite, reset and edit on a machine account ("only people's accounts"). To cut a script off, take it out of its groups and make a new app password nobody keeps. Its calls are in the audit log under its username.
