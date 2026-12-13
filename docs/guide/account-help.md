---
title: "Help someone who cannot sign in"
summary: "Send a new invite, reset a forgotten password or a lost second factor, and unlock an account."
area: People and sign-in
order: 2
icon: lock
page: /organization
---

The sign-in page has no "forgot password" link, so when someone forgot their password, lost their phone or is locked, you get them back in. Each fix starts on their row under **People** in Organization, `https://console.{{domain}}/organization`.

Before you start: you need an admin role. For your own account, another admin does it.

## Reset a forgotten password

1. Press **Edit** on their row.
2. Under **Account help**, press **Reset password**.

They get an invite to choose a new password, by mail or as a one-time password you hand over (Guide: Add a person). **Invite** on their row does the same.

## Reset a lost second factor

1. Press **Edit** on their row.
2. Under **Account help**, press **Reset second factor**, and confirm.
3. Make sure the new invite reaches them: by mail, or hand over the one-time password the console shows.

Result: they choose a new password with the invite. When the cell requires a second factor, they set up a new authenticator app at their next sign-in.

Note: this also ends their password, app passwords, sessions and mail passwords, because without a device the sign-in would skip the second factor. The invite is their only way back in.

## Unlock an account

1. Press **Edit** on the row that shows **Locked**.
2. Under **Account help**, press **Unlock**.

They sign in again with the password and second factor they had. App passwords and mail passwords the lock ended stay ended: send an invite, and for mail make a new mail password.

## Good to know

- An invite needs an email to go by mail. If the person has none, press **Edit**, add it under **Email**, then send the invite. **Edit** also changes the **Name**; the username stays.
- After ten wrong passwords in a row the sign-in blocks for a while. That is no lock: it lifts by itself.

## If it does not work

- **Reset password** is missing: the person is locked. Unlock them first.
- The invite is refused for a locked account: unlock them, then send the invite.
- The link in the invite mail does not work: it ran out after 7 days, or a newer invite replaced it. Press **Invite** again.
- A right password is refused: ten wrong tries may have blocked the sign-in for a while. Wait.
- The code from the authenticator app is refused: the phone's clock may be off. Or reset the second factor.
- The new password is refused: it is shorter than the cell's password length, or equal to the username (Guide: Set the sign-in rules).
- Signing in loops back to the sign-in page: the person has no account, or it is locked or removed. Check **People**.
- The console says "Something went wrong": press **Sign in again**.

## Details

- You cannot unlock, sign out or reset the second factor of yourself, a machine account, an agent's account or a superuser: another admin does it.
- A person with no authenticator device keeps everything when you press **Reset second factor**: nothing changes.
- **Edit** saves only what you changed, so two admins editing one person do not undo each other. An empty email takes the address away: invites then show a one-time password, and apps know the person by an address the cell gives them, `firstname.lastname@{{domain}}`.
- If the cell has no running mail server, mail passwords end once one answers, and the row says so.
- Every one of these steps is in the audit log (Guide: Read the audit log). A reset of a second factor also mails the admins.
