---
title: "Remove a person, or bring them back"
summary: "Lock someone out the day they leave, delete their account later, or bring it back."
area: People and sign-in
order: 3
icon: user
page: /organization
---

When someone leaves, remove them. They are locked out at once, and their account is deleted 20 days later. Until then you can bring them back.

Before you start: you need an admin role. You cannot remove or lock yourself: another admin does it.

## Remove a person

1. Open Organization, `https://console.{{domain}}/organization`, and find the person under **People**.
2. Press **Remove** on their row.
3. If they have a mailbox, tick or untick **with the mailbox**. Ticked, the mailbox and its mail are deleted with the account. Unticked, it stays under Mailboxes until you remove it.
4. Confirm. The console asks once more: "Remove <name>? Locked now, deleted in 20 days."

Result: they cannot sign in any more, and their row says "Removed, deleted on <date>". On that date the platform deletes the account by itself.

## Bring them back

1. Before the date, press **Restore** on their row.
2. Send them an invite with **Invite** (Guide: Add a person).

They are back in their groups. Their old app passwords and mail passwords stay ended.

## Delete them now

1. Before the date, press **Delete now** on the removed person's row.
2. Confirm.

Warning: this cannot be undone. With **with the mailbox** ticked, the mailbox and its mail go too.

## Lock someone out without removing them

For someone who should not get in for now, or cannot be trusted:

1. Press **Edit** on their row.
2. Under **Account help**, press **Lock**, and confirm.

They cannot sign in any more. Their sessions, tokens, assistants' sign-ins, open invite, app passwords and mail passwords end. Their mail stays. **Unlock** lets them in again (Guide: Help someone who cannot sign in).

## Good to know

- **Sign out everywhere**, also under **Account help**, ends their sessions without locking them.
- A removed or locked person also loses access to outside services that use the cell's sign-in.
- Apps that take their people from the cell follow within a minute: a locked person is signed out of them everywhere, desktop and phone apps included; a deleted one is let go of there, and what they made stays with the company.
- Until the deletion, their username stays taken. Removing someone twice keeps the first date.

## If it does not work

- The person is still signed in to an app: most apps keep their own session, which can run longer than the cell's, until it runs out. An app that hears sign-outs from the cell signs them out at once.
- The API refuses with "only people's accounts": a machine account cannot be locked or removed. Take the script out of its groups instead (Guide: Add a person).

## Details

- A removal locks the person as **Lock** does. The platform checks every hour for accounts whose 20 days are up, deletes them and writes a record in the audit log (Guide: Read the audit log).
- **Sign out everywhere** ends every session and the tokens the console and apps got for the person. Assistants' sign-ins and app passwords stay; **Lock** ends those too.
- Unlocking later does not bring app passwords and mail passwords back: send an invite and, for mail, make a new mail password.
- You cannot lock, sign out or remove yourself, a machine account, an agent's account or a superuser.
- A token the API already checked keeps working for up to 30 seconds after a lock. If the cell has no running mail server, mail passwords end once one answers, and the row says so.
