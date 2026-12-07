---
title: "How people sign in"
summary: "The cell's sign-in page, the second factor and password rules, how long a sign-in lasts, and signing in to outside services with a cell account."
area: People and sign-in
icon: lock
page: /organization
---

Everyone signs in to the cell with one account: the console, the apps that use the cell's sign-in, your assistant and, if you set it up, outside services. The sign-in page is `https://auth.{{domain}}`. Opening the console at `https://console.{{domain}}` sends people there when they are not signed in, and back to the page they came from after.

## How a person signs in

1. Open the console or an app. If they are not signed in, the cell's sign-in page appears.
2. They type their **username** (not their email) and password.
3. With a second factor required, they then type the 6-digit code from their authenticator app. A person who has none yet is asked to set one up first (scan the code with an authenticator app, type the code it shows).
4. They land where they were going.

Things people ask about:

- There is no "forgot password" link and nobody can register themselves. An admin sends an invite: in Organization, **People**, **Edit**, **Account help**, **Reset password** (Guide: Add and manage people).
- A lost phone: an admin presses **Reset second factor**; the person gets an invite, sets a password and sets up a new authenticator.
- Ten wrong passwords in a row block the account for a while (brute-force protection). It lifts by itself after a while.
- Signing out: account menu (initials at the top right), **Sign out**. An app may keep its own session after that; **Sign out everywhere** by an admin ends the cell's sessions.
- If the console says "Something went wrong", press **Sign in again**.

## Sign-in rules

Under Organization, section **Security**, an admin presses **Sign-in rules**. Two settings:

- **Everyone needs a second factor**. On from the start. With it on, whoever has no second factor sets one up at their next sign-in, before they get in; the security list names them until they do. Until then whoever has their password could set the second factor instead of them, so ask them to sign in soon. With it off, a second factor is up to each person (whoever has one still uses it), and the Security list marks those who sign in with a password alone.
- **Password length**: from 8 to 128 characters, 12 from the start. It counts for every new password: invites, first passwords and changes. Passwords already set stay. A password may not equal the username.

The rules are for people. A script's machine account signs in with an app password and no second factor; agents and apps sign in with tokens of their own.

Press **Save**. The page confirms what changed. The API call behind it is `setLoginPolicy` (it needs both settings), read with `getLoginPolicy`.

## The Security list

At the top of Organization, **Security** says, from the cell's own data:

- how many accounts can change everything (admins; keep the list short);
- who signs in with a password alone, or has not yet set the second factor that is required;
- accounts unused for 90 days (nobody signed in as them, counted from when they were added). Lock or remove the ones nobody needs.

Locked accounts and machine accounts are left out. Each name is a button that opens the person. Auditors read this list too.

## How long a sign-in lasts

As the cell ships: a session ends after 12 hours without use and at most after 7 days; access tokens last 5 minutes and are renewed behind the scenes. After a lock, a role change or a group change the API takes up to 30 seconds to notice. Apps keep their own sessions, which can run longer than the cell's.

## Who sees what

Signing in only proves who someone is. What they may do is their role (Guide: Roles: who may do what) and which apps they may open comes from their groups (Guide: Groups, departments and teams).

## Apps that use the cell's sign-in

An app installed with the cell's sign-in opens for the people its groups allow (Guide: Who can open an app and how people sign in). The people sign in on the same page, once, and are in. On an app's page, section **On people's devices**, you find, for apps with phone or computer apps of their own, where to get them, the server address to type in, and the cell's sign-in address to enter.

## Outside services with a cell account (single sign-on)

Under Organization, section **Single sign-on**, an admin registers a service outside the cell (a CRM, a chat) so people sign in there with their cell account. A person who is locked or removed loses access there too.

1. Press **Add a service**.
2. **Name**: lowercase letters, digits and hyphens, up to 40 characters, starting with a letter. The client ID becomes `cell-sso-<name>`. A taken name is refused.
3. **Title**: how it shows in the list.
4. **Redirect addresses**: the callback address or addresses the service names in its own single sign-on settings (OIDC): 1 to 20, `https`, one per line, no wildcards.
5. Under **Who may sign in**, tick **Everyone with a cell account** or tick the groups. Neither is refused, so no one is let in by mistake.
6. Press **Add**. The console shows **Issuer**, **Client ID** and **Client secret** once, with **Copy** buttons. Enter them in the service's single sign-on settings. The secret is not shown again: to get another, remove the service and add it again.

**Edit** changes title, addresses and who may sign in; client ID and secret stay. An edit ends the tokens the service got before, so anyone it shuts out stays out and anyone it keeps signs in again quietly. Taking a person out of a group, or moving a team out of its department, does the same for services that let in that group. **Remove** asks once more; nobody signs in there with the cell after. A tag "Nobody: its groups are gone" means the groups it named no longer exist. Support accounts from outside never open these services. Auditors read the list; agents and assistants cannot change it. The operations are `listSSOClients`, `createSSOClient`, `updateSSOClient` and `removeSSOClient`.

## When something goes wrong

- Signing in loops back to the page: the person has no account (or it is locked, or removed). Check **People**.
- A right password is refused: ten wrong tries may have blocked the account for a while; wait.
- The second factor code is refused: the phone's clock may be off; or reset the second factor.
- The new password is refused: shorter than the cell's length, or equal to the username.
- A person is in the right group but the outside service refuses them: they must sign in to the service again; check its groups under **Single sign-on**.
