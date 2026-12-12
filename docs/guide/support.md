---
title: "Let outside support in"
summary: "Let the person who supports your company from outside look at the cell, or fix an app, for a few hours, without giving them a password to keep."
area: People and sign-in
order: 7
icon: key
page: /organization
---

When the person who helps you is not on your staff, such as an IT contractor or the cell's maker, give them a support account instead of an admin account. It stays locked until you let it in, for a reason, a level and a time you choose. Then it locks again by itself.

Before you start: you need an admin role. Everything here is under Organization, `https://console.{{domain}}/organization`.

## Set up a support person once

1. Under **People**, press **Add a person** and add them with their email (Guide: Add a person).
2. Under **Groups**, tick `cell-support` and no role group.
3. Press **Add**.

Within half a minute the account is locked and shows under **Support from outside** with "Locked: signs in nowhere".

Note: when a company hosts your cell for you, its support account may be there from the first day, locked the same way. It gets in only when you press **Let in**. If you do not want it, press **Remove** on its row under **People**: it does not come back.

## Let them in

1. Under **Support from outside**, press **Let in** on their row.
2. Under **What should they look at?**, write the reason. It is required and stays in the record.
3. Under **What they may do**, pick **Look only** or **Look and fix**.
4. Under **For how long**, pick 1 hour, 4 hours, 8 hours, 1 day or 3 days.
5. Press **Let in**.

Result: the page says "<name> is in until <time>, then locked again by itself." With mail and an email on file, the cell mails them an invite that works until the access ends, so they can set a password and sign in.

Note: when the page says no invite went out (no mail, or no address), press **Invite** on their row under **People** and hand them the one-time password.

## What they can do

- **Look only**: they see what a viewer sees (apps, changes, backups, machines), and each app's containers, logs, events and usage.
- **Look and fix**: they can also restart apps, back them up and restore them. Those are the only changes they can make.
- Either way they sign in to the console and the API only: no app, no outside service. They never change people, groups, roles, sign-in rules, settings, agents, tokens, mail or models, nor read the audit log, Knowledge or what people share.

## Change or end the access

On their row, **Change** replaces the grant with a new reason, level or time. **End now** locks the account and signs it out at once.

## Good to know

- Every call they make, reads too, is in the audit log (Guide: Read the audit log).
- An agent that cannot solve a problem may propose letting support in. The proposal waits in its task for your approval, and approving does what **Let in** does. Agents never open the access themselves.
- Nobody can let themselves in. **Unlock** in People does not open a support account: only a grant does.

## If it does not work

- The identity does not yet keep support to the console (503): the cell is still setting up the sign-in gate after a start. Wait a minute and try again.
- "<name> is no support account": add them to the group `cell-support`, and check they are in no role group.
- "<name> is removed": press **Delete now** on their row under **People**, then add them again.
- "may not let themselves in": another admin must do it.
- The reason is refused: say what support should look at.

## Details

- The API takes 1 minute up to 72 hours; the console offers 4 hours first.
- If someone unlocks a support account, the cell locks it again at its next pass. A person in `cell-support` and in a role group keeps the role: they are no support account and are not listed.
- The row shows "Looks until <time>" or "Looks and fixes until <time>", the reason and who let them in.
- Their rows in the audit log carry the note "support (look until <time>, let in by <name>)". The grant and its end are recorded too: who let them in, the level, the reason and the end time.
- Without a running grant, the account is refused every call except asking who it is.
- An agent's proposal without a named account fits only when you have exactly one support account.
- Auditors read the list of support accounts.
