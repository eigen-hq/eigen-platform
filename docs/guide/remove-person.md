---
title: "Remove a person, or bring them back"
summary: "Lock someone out the day they leave, delete their account later, or bring it back."
area: People and sign-in
order: 3
icon: user
page: /team
---

When someone leaves, remove them. They are locked out at once, and their account is deleted 20 days later. Until then you can bring them back. Their own apps and their assistant go with them at once.

Before you start: you need an admin role. You cannot remove or lock yourself: another admin does it.

## Remove a person

1. Open Team, `https://console.{{domain}}/team`, and click the person in the org chart or among the cards.
2. On their sheet, press **Show** next to "More for" them, then **Remove**.
3. If they have a mailbox, tick or untick "Their mailbox and its mail go too". Ticked, the mailbox and its mail are deleted with the account. Unticked, it stays under Mail until you remove it.
4. Look at the list in the question: the apps they made for themselves and their assistant go with them, each with its data. To keep one of those apps for the company, press **Keep it for the company** next to it before you go on (see below).
5. Press **Remove** in the question to confirm, or **Keep** to stop.

Result: they cannot sign in any more, and their sheet says "removed, deleted on <date>". On that date the platform deletes the account by itself. Their own apps are being removed already: Changes shows one removal for each, decided by you.

## Keep one of their own apps

An app someone made for themselves can only be opened by them. Once they are removed, nobody can, so it goes with them.

1. In the list in the question, press **Keep it for the company** next to the app.
2. The console opens a new deploy of the app as it runs now. Start it as a company app, and approve the install when it asks.
3. Come back to Team and remove the person.

The company app starts empty: the data of their own app is not carried over. Their assistant cannot be kept: it works with their rights.

## Bring them back

1. Before the date, press **Restore** at the top of their sheet.
2. Send them a link with **Send a link** (Guide: Add a person).

They are back in their groups. Their old app passwords and mail passwords stay ended. Their own apps and their assistant do not come back: they went with the removal.

## Delete them now

1. Before the date, press **Delete now** on the removed person's sheet.
2. Press **Delete now** in the question to confirm.

Warning: this cannot be undone. With "Their mailbox and its mail go too" ticked, the mailbox and its mail go too.

## Lock someone out without removing them

For someone who should not get in for now, or cannot be trusted:

1. On their sheet, press **Show** next to "More for" them, then **Lock** next to "Leaves, or is not to be trusted". Someone away for long shows under **Stands out** on Team with **Lock** right there.
2. Press **Lock** in the question to confirm.

They cannot sign in any more. Their sessions, tokens, assistants' sign-ins, open invite, app passwords and mail passwords end. Their mail stays. **Unlock** lets them in again (Guide: Help someone who cannot sign in).

## Good to know

- **Sign out everywhere**, also on their sheet, ends their sessions without locking them.
- A removed or locked person also loses access to outside services that use the cell's sign-in.
- Apps that take their people from the cell follow within a minute: a locked person is signed out of them everywhere, desktop and phone apps included; a deleted one is let go of there, and what they made stays with the company.
- Until the deletion, their username stays taken. Removing someone twice keeps the first date.
- Their own apps that are being built or started are cancelled with the removal.

## If it does not work

- The username stays taken after **Delete now**: one of their own apps is still being removed. The message names the app and its removal under Changes; add the person again once it ends.
- The person is still signed in to an app: most apps keep their own session, which can run longer than the cell's, until it runs out. An app that hears sign-outs from the cell signs them out at once.
- The API refuses with "only people's accounts": a machine account cannot be locked or removed. Take the script out of its groups instead (Guide: Add a person).

## Details

- Their own apps go as remove changes in the change log, one per app, requested and approved by the admin who removed them. Each deletes the app's data with it.
- A removal locks the person as **Lock** does. The platform checks every hour for accounts whose 20 days are up, deletes them and writes a record in the audit log (Guide: Read the audit log).
- **Sign out everywhere** ends every session and the tokens the console and apps got for the person. Assistants' sign-ins and app passwords stay; **Lock** ends those too.
- Unlocking later does not bring app passwords and mail passwords back: send an invite and, for mail, make a new mail password.
- You cannot lock, sign out or remove yourself, a machine account, an agent's account or a superuser.
- A token the API already checked keeps working for up to 30 seconds after a lock. If the cell has no running mail server, mail passwords end once one answers, and the sheet says so.
