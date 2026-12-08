---
title: "Add and manage people"
summary: "Add the people of your company, send their invites, help them when they are locked out, remove them and bring them back."
area: People and sign-in
icon: users
page: /organization
---

Everyone who signs in to the cell has an account. You add and look after the accounts in the console under Organization, `https://console.{{domain}}/organization`, section **People**. Only admins change people. Auditors read the list and nothing more. An agent or your own assistant cannot add, change, lock or remove people: if you ask one, it points you to the steps below. What a person may do comes from their groups (see Guide: Roles: who may do what, and Guide: Groups, departments and teams).

The Organization page is in the account menu (your initials at the top right), not in the tab bar.

## What the list shows

Each row is one person: name, username, email and the groups they are in. Tags say more:

- **Locked**: they cannot sign in.
- Removed, deleted on a date: they were removed and are deleted that day (see below).
- **No second factor**: they have not set up an authenticator app yet.
- **Unused**: nobody signed in as them for 90 days.
- **Machine**: an account for a script (see below).

Agent accounts (`agent-...`, made by the platform for the cell's agents) are listed apart under **Agent accounts**. You cannot change them here.

## Add a person

1. Press **Add a person**.
2. Fill in **Username** and **Name**. Username: 2 to 63 characters, lowercase letters, digits, dot, underscore and hyphen, starting with a letter or digit. It cannot change later. **Email** is optional but needed for a mailed invite.
3. Leave **First password** empty to send an invite (the usual way). A first password must be at least as long as the cell's password length (12 characters unless you changed it, see Guide: How people sign in); the person can then sign in at once.
4. Tick the **Groups** the person belongs to. This is also how you give a role: the groups `cell-admins`, `cell-managers`, `cell-auditors` and `cell-viewers` are the roles. Tick none for a person who only uses apps.
5. Press **Add**.

The answer shows in the list: "can sign in now" with a first password, otherwise the invite (next section).

The cell refuses a new person when:

- the username is taken (an existing person, an agent, or a removed person who is not yet deleted: restore them or **Delete now** to reuse the name);
- the username still owns a personal app, or a personal app of that name is still being installed: remove or cancel it first;
- the email is the address an app sends its mail from;
- the cell has its own mail server and the email is on the cell's own domain but is not `<username>@<domain>`: an address there belongs to that person's own mailbox only.

## Invites

An invite lets a person choose their own password, and set up a second factor if the cell requires one. Press **Invite** on the person's row (it is also done automatically when you add a person without a first password). There are two kinds:

- A mailed link. When the cell sends mail (Guide: System mail and mail health) and the person has an email on file, the cell mails them a link that works for 7 days. Until they use it, their old password keeps working. The row says "Invite mailed to <address>" and the date it runs out.
- A one-time password. Without mail, or without an address, the console shows a one-time password once, in the person's row, with **Copy** and **Done**. Hand it to them yourself, with the address of the console, `https://console.{{domain}}`. It replaces their current password at once and signs in as that person, so give it only to them. Their first sign-in makes them choose a password of their own.

A new invite replaces the open one. A locked or removed person gets no invite: unlock or restore them first. Machine accounts and superusers (managed in the identity itself) get none.

If the person has no email and you want mail to work, **Edit** them and add one first.

## Edit a person

**Edit** opens a drawer with **Name** and **Email**. The username stays. Only what you changed is saved, so two admins editing one person do not undo each other. An empty email takes the address away (invites then show a one-time password). Editing a machine account is refused.

## Account help

In the same drawer, **Account help** holds what you need when a person is stuck:

- **Reset password** (forgot the password): sends an invite as above. Not available while the person is locked.
- **Reset second factor** (lost the phone): you confirm first. It removes all their authenticator devices and also ends their password, app passwords, sessions and mail passwords, because without a device the sign-in would skip the second factor. The new invite the console then makes is their only way back in; with a second factor required, their next sign-in sets up a new one. A person with no device keeps everything and nothing changes. If the person is locked, unlock them, then send an invite.
- **Sign out everywhere**: ends every session and the tokens the console and apps got for them (assistants' sign-ins are not touched; Lock ends those too). App passwords stay. Apps that keep their own session (most do) stay signed in until it runs out; an app that hears sign-outs from the cell signs them out at once.
- **Lock** (left, or not to be trusted): you confirm first. They cannot sign in. Their sessions, tokens, assistants' sign-ins, open invite, app passwords and mail passwords end. Their mail stays. Unlocking later does not bring the app passwords and mail passwords back: send an invite and, for mail, make a new mail password.
- **Unlock**: lets them sign in again with the password and second factor they had.

Apps that take their people from the cell follow within a minute: a new person is there before their first sign-in, so coworkers can already share with them; a locked one is signed out of it everywhere, its desktop app included; a deleted one is let go of there, and what they made stays with the company.

Rules: you cannot lock, unlock, sign out, remove or reset the second factor of yourself, and not of a machine account, an agent's account or a superuser: another admin does it for you. A token the API already checked keeps working for up to 30 seconds after a lock. If the cell has no running mail server, the mail passwords end once one answers and the row says so.

Every one of these steps is in the audit log (Guide: Read the audit log). A reset second factor also mails the admins, see there.

## Remove a person, and bring them back

**Remove** on a row asks once more ("Remove <name>? Locked now, deleted in 20 days."). If the person has a mailbox, tick or untick **with the mailbox**: ticked, the mailbox and its mail are deleted with the account, so a later person of the same name starts empty; unticked, it stays under Mailboxes until you remove it.

What happens: the person is locked at once, as above, and marked "Removed, deleted on <date>". Twenty days later the platform deletes the account itself (it checks every hour and writes a record in the audit log). Until then:

- **Restore** brings them back in their groups. Their old app passwords and mail passwords stay revoked, so send an invite after.
- **Delete now** deletes the account at once after one more question. This cannot be undone. The mailbox goes too when ticked.
- Their username stays taken.

A second removal keeps the first date.

## Accounts for scripts (machine accounts)

A machine account is for a script or a tool that calls the platform's API. It has no password of its own, no email and no second factor.

1. Press **Add a person**, tick **A script's machine account** and fill in username and name.
2. Tick the groups the script needs: its role is the highest of its groups. An account in no role group can do nothing. Take the least that works (a `cell-viewers` script only reads).
3. Press **Add**. The console shows the account's app password once, with **Copy**. Keep it in the script's own secret store.

The script exchanges the app password for an access token: a POST to `https://auth.{{domain}}/realms/cell/protocol/openid-connect/token` with `grant_type=password`, `client_id=cell-api`, `scope=openid`, the username and the app password. The token works as a bearer token on `https://api.{{domain}}`. The API's description is at `https://api.{{domain}}/openapi.yaml`.

**App password** on the account's row makes a new one; the old one stops working at once. A person cannot get an app password (they sign in with their own password and second factor), and neither can an agent's account (the platform keeps it).

Today the API refuses lock, remove, invite and reset on a machine account ("only people's accounts"). To cut a script off, take it out of its groups under Groups: its role then drops to none, and make a new app password nobody keeps. What the script did is in the audit log under its username, as a person.

## Order of work for a new employee

1. **Add a person** with their email and the groups of their team or department, so they get the apps of those groups.
2. They get the invite mail, choose a password and, on the first sign-in, set up the authenticator app.
3. Give them a mailbox if you run the cell's mail (Guide: System mail and mail health).

## When something goes wrong

- "invite: the account is locked": unlock them first.
- The person says the link does not work: it ran out after 7 days, or a newer invite replaced it. Send a new invite.
- The person is locked out after many wrong passwords: the sign-in blocks for a while after 10 wrong passwords in a row. Wait a while.
- A person cannot see apps they should: check their groups, and that they signed in again after the change (Guide: Groups, departments and teams).
- "needs role admin": only admins use these buttons; an auditor sees the list without them.
