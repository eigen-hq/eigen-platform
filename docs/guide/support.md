---
title: "Let outside support in"
summary: "Let the person who supports your company from outside look at the cell, or fix an app, for a few hours, without giving them a password to keep."
area: People and sign-in
icon: key
page: /organization
---

Sometimes you are stuck and the person who helps you is not on your staff: an IT contractor, the cell's maker, a friend who knows servers. Instead of handing out an admin account, give them a support account. It stays locked all the time. You let it in for a reason, at a level, for a time you choose. When the time is up, it locks again by itself.

This is in the console under Organization, `https://console.{{domain}}/organization`, section **Support from outside**. Admins let people in and end access; auditors read the list.

## Set up a support person once

1. **Add a person** for them (Guide: Add and manage people) with their email. Add no role group.
2. Tick the group `cell-support` when you add them, or put them in it later under **Groups**.
3. Within half a minute the account is locked and appears in **Support from outside** with "Locked: signs in nowhere". If they do appear open (someone unlocked them), the cell locks them again at its next pass.

A person who is in `cell-support` and also in a role group keeps that role: they are no support account and are not listed here.

## Let them in

1. Press **Let in** on their row.
2. **What should they look at?**: the reason, required. It is kept in the record and shown in the list.
3. **What they may do**:
   - **Look only**: sees what a viewer sees (apps, changes, backups, machines) and each app's pods, logs, events and usage.
   - **Look and fix**: also restarts apps, backs them up and restores them.
4. **For how long**: 1 hour, 4 hours (the preset), 8 hours, 1 day or 3 days. (The API takes 1 minute up to 72 hours.)
5. Press **Let in**.

The page says "<name> is in until <time>, then locked again by itself." If the cell sends mail and the person has an email, the cell also mails them an invite whose link works until the access ends, so they can set a password and sign in. Without mail or an address the page says no invite went out: then use **Invite** in **People** to get a one-time password to hand over (the account is open now, so the invite works).

The row now shows "Looks until <time>" or "Looks and fixes until <time>", the reason and who let them in. **Change** replaces the grant (new reason, level or time). **End now** locks the account and signs it out at once.

Nobody can let themselves in. A removed person cannot be let in. A support account cannot be unlocked with **Unlock** in People: only a grant opens it.

## What they can and cannot do

They sign in to the console and the API only. They open no app and no outside service. They never change people, groups, roles, sign-in rules, settings, agents, tokens, mail or models, never read the audit log, and never read Knowledge or what people share (Guide: Roles: who may do what). With **Look and fix** the only changes are restart, back up and restore of an app. Without a running grant their account is refused every call except asking who they are.

## What is recorded

Every call they make, reads too, is in the audit log (Guide: Read the audit log) with the note "support (look until <time>, let in by <name>)". The grant and its end are recorded as well: who let them in, the level, the reason and the end time. Auditors read it afterwards.

## What your agents can do

An agent that cannot solve a problem can propose letting support in, with what they should look at as the reason. The proposal waits in the agent's task for you to approve; agents never open the access themselves. Approving does what **Let in** does. Without a named account, the proposal fits only when you have exactly one support account.

## When something goes wrong

- "the identity does not yet keep support to the console: try again in a minute" (503): the cell is still setting up the sign-in gate after a start. Wait and retry.
- "<name> is no support account: add them to the group cell-support first": add them to the group; check they have no role group.
- "<name> is removed": delete them now under People, add them again.
- "may not let themselves in": another admin must do it.
- "reason: say what support should look at": the reason is empty.
- The page says no invite went out: see above; the grant itself worked.
