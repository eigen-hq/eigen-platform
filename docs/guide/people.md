> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Add a person

Add someone to the cell and send their invite, so they choose a password and open the apps of their groups.

Everyone who signs in to the cell has an account. When someone joins your company, invite them: they get a link, choose their own password and open the apps of their groups. Someone who does not work here and needs one or two apps, such as a tax adviser or a freelancer: [Let someone in from outside](https://get.eigen-platform.com/docs/guide/guests.md).

Before you start: you need an admin role. For an invite by mail, the cell must send mail ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)) and you need the person's email.

## Invite a person

1. Open **Team and access**, `https://console.cell.example.com/team`, in the bar on the left.
2. Press **Invite someone**, in the org chart.
3. Type their name, their mail address or both in the one field, such as "Jana Mueller jana@example.com". Their badge fills in: the rest is read from what you typed. To change a part, press the line under the groups: **Name**, **Mail address** and **Sign-in name**. The sign-in name cannot change later.
4. Tap the groups of their team or department. The apps they get show on the badge ([Sort people into groups](https://get.eigen-platform.com/docs/guide/groups.md)).
5. Press **Invite**.

Several people at once: paste their mail addresses into the same field, such as "Ben Krause ben@example.com, mira@example.com". Each shows as a line; the groups you tap count for all of them, and one press invites everyone.

Result: the sheet says how the invite went, which apps the person opens and who here opens the same ones. **Open** with their name leads to their sheet. The person shows in the org chart with "invited" until their first sign-in.

Without a mail address, apps know them by an address the cell gives them, `firstname.lastname@cell.example.com` (on your own mail domain once the cell has one, with a number when the name is taken; their mailbox's address when they have one). Their sheet shows it under "Known to apps as". Add an email later with **Add** beside **Mail goes to** on their sheet. Someone with a mailbox on the cell and no other address gets the platform's mail there.

Or tell the ask band on Team who starts, such as "Lea starts in sales on Monday": an agent creates her account, the invite and her groups. When you named everything, it does so at once; when it had to add something, it shows you one plan to approve. The wrong name or the wrong group? **Undo** under its answer takes all of it back, and the sign-in name is free again ([Hand over a whole job](https://get.eigen-platform.com/docs/guide/whole-job.md)).

An app that looks after your staff, such as one for HR, can do this too when its page lists it under **Acts in people's names**: an admin presses the button there, and the person gets the same invite. It gives them no groups and no role; do that here.

Tip: to give someone a role in the cell, open them after the invite and tap the role at the bottom of their sheet. Most people need no role: they only use apps. See [Who may do what](https://get.eigen-platform.com/docs/guide/roles.md).

## Send the invite

The invite lets the person choose their own password, and connect their phone when the cell asks for a code from it. It is in your company's language, German or English ([Choose your language](https://get.eigen-platform.com/docs/guide/language.md)). It comes one of two ways:

- By mail: when the cell sends mail and the person has an email, they get a link that works for 7 days, until they chose a password. The mail names their username and where they sign in. The sheet says where the mail went and until when the link works.
- As a one-time password: without mail or an email, or when their mail goes to a mailbox on the cell, which opens only once they are signed in, the sheet shows it once. Press **Copy** and hand it to the person with the address it names. At their first sign-in they choose a password of their own.

The account and its mail are one step: when the mail does not go out, there is no account either, and the sheet says what the mail server did not like. You can close the page right after **Invite**.

To send an invite again, open the person and press **Send the link again**, or **Send a link** under **Password**. On Team, **Remind** under their face does the same. A new invite ends the open one at once: only the link in the newest mail works.

Someone who has an account and was never invited shows in Team's org chart as "not invited yet", for example when a script made the account or nobody read the one-time password. Press **Invite** under their face, or **Send the invitation** on their sheet.

## Set up a new employee, in order

1. Invite them with their email and the groups of their team or department.
2. They get the invite mail, which names you and your company, press **Choose a password** on the page behind its link, connect their phone with an authenticator app when the cell asks for one, and choose a password.
3. Give them a mailbox if you run the cell's mail ([Give people a mailbox](https://get.eigen-platform.com/docs/guide/mailboxes.md)).

## Good to know

- After signing in, someone without a role in the cell is on the start page, with the apps they may open and one line for everything else ([Show your people where they start](https://get.eigen-platform.com/docs/guide/start-page.md)). An app that is still being set up comes up there by itself.
- Apps that take their people from the cell have a new person at once, before their first sign-in, so coworkers can already share with them.
- Which apps someone opens stands on their sheet under **Opens**. Ask the agents or your own assistant for more: "Which apps does Lea have, and why?", or "Mia gets the same as Lea" (`getUser`).
- Agents add people, put them in groups, give a role and lock someone out as soon as an admin asks for it and names everyone and every group it is about ([Ask the agents](https://get.eigen-platform.com/docs/guide/agents.md)). When something is not clear or they add something themselves, it waits for your approval. Removing a person always does. Passwords never pass through them: you get a link that only you can open.
- The cell can run under the same domain as your company's mail, while the mailboxes stay at your mail provider. Invites to those addresses then go by mail like any other: the cell looks up who takes the domain's mail.
- Someone stuck at sign-in: [Help someone who cannot sign in](https://get.eigen-platform.com/docs/guide/account-help.md). Someone leaving: [Remove a person, or restore them](https://get.eigen-platform.com/docs/guide/remove-person.md).

## If it does not work

- The username is taken: by a person, an agent, or a removed person not yet deleted. Restore them, or **Delete now** on their sheet frees the name.
- A personal app holds the username: it still owns one, or one is being installed. Remove or cancel it first. Removing a person takes their own apps along; while such a removal runs, the message names that change, and the name is free once it ends.
- The email is refused: it is the address an app sends mail from, or a shared mailbox several people read.
- The invite is refused for a locked person: unlock them first ([Help someone who cannot sign in](https://get.eigen-platform.com/docs/guide/account-help.md)).
- "The invitation to ... did not go out": your mail server refused it, and the message says why, such as a password it no longer takes ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)). Put that right and invite them again; no half-made account is left behind.
- The buttons are missing: only admins add and change people. Auditors only read Team.

## Details

- A username has 3 to 63 characters: lowercase letters, digits, dot, underscore and hyphen, starting with a letter or digit. Left out in `createUser`, it is made from the name: `anna`, or `anna.weber` where there is an anna already.
- Scripts may give a first password with `createUser`, so the person signs in at once without an invite. It needs at least the cell's password length, 12 characters unless you changed it ([Set the sign-in rules](https://get.eigen-platform.com/docs/guide/sign-in-rules.md)).
- `createUser` with `invite` makes the account and mails the invite in one step (E-1136). Where no mail reaches the person, the answer has no `invite`; `inviteUser` then gives the one-time password to hand over.
- Until a mailed link is used, the old password keeps working. The link opens a page of the platform (`getInvitation`, `openInvitation`); it also ends when their mail address changes. A one-time password replaces the current password at once and signs in as that person, so give it only to them. Removed people, machine accounts and superusers (managed in the identity itself) get no invite.
- What a tile says of a person: "locked", "removed", "invited" or "not invited yet" (no sign-in so far), "password alone", "leaves" with the day and time someone set ([Remove a person, or restore them](https://get.eigen-platform.com/docs/guide/remove-person.md)) or "leave not complete", and how many days they have been away (no sign-in for 90 days). Agent accounts (`agent-...`) belong to the platform's agents and have a column of their own in the org chart, **Agents**.
- Accounts for programs and scripts (machine accounts) call the platform's API. They have no password, email or second factor of their own. Ask the agent ("set up an account for our export program"), or make one with `createUser` and `machine` set, then `createUserToken` for its app password; with technical detail turned on in your settings, **New account for a script** under **Other services** on Access does the same, and **Create the account** shows the app password once, with **Copy**. Give it the least groups the script needs: its role is the highest of its groups (a `cell-viewers` script only reads). Keep the app password in the script's own secret store.
- The script exchanges the app password for an access token: a POST to `https://auth.cell.example.com/realms/cell/protocol/openid-connect/token` with `grant_type=password`, `client_id=cell-api`, `scope=openid`, the username and the app password. The token works as a bearer token on `https://api.cell.example.com`; the API's description is at `https://api.cell.example.com/openapi.yaml`.
- **New app password** on a machine account's sheet makes a new one and ends the old one at once. People and agents get none.
- To cut a script off, open its account and press **Remove this account**, or ask the agent: it goes at once and for good, and so does its app password (`removeUser`). Lock, invite, reset and edit are for people's accounts only. Its calls are in the audit log under its username.
