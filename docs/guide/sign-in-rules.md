---
title: "Set the sign-in rules"
summary: "Decide whether everyone needs a second factor and how long passwords must be, and see who does not meet the rules yet."
area: People and sign-in
order: 5
icon: shield
page: /organization
---

Two rules count for everyone's sign-in: whether a second factor is required, and how long a password must be. The **Security** list shows who does not meet them yet. What a second factor is: Guide: How people sign in.

Before you start: you need an admin role. Auditors can read the rules and the list.

## Change the rules

1. Open Organization, `https://console.{{domain}}/organization`.
2. Under **Security**, press **Sign-in rules**.
3. Turn **Everyone needs a second factor** on or off. It is on from the start.
4. Set the **Password length**, from 8 to 128 characters. It is 12 from the start.
5. Press **Save**.

Result: the page confirms what changed.

## What the rules do

- **Everyone needs a second factor**, on: whoever has no second factor sets one up at their next sign-in, before they get in. Until then, whoever has their password could set it up instead of them, so ask them to sign in soon.
- Off: a second factor is up to each person. Whoever has one still uses it, and the **Security** list marks those who sign in with a password alone.
- **Password length** counts for every new password: invites, first passwords and changes. Passwords already set stay. A password may not equal the username.

## Read the Security list

At the top of Organization, **Security** shows, from the cell's own data:

- how many accounts can change everything: the admins. Keep this short.
- who signs in with a password alone, or has not yet set up the second factor that is required.
- accounts nobody signed in as for 90 days. Lock or remove the ones nobody needs (Guide: Remove a person, or bring them back).

Each name is a button that opens the person.

## Good to know

- The rules are for people. A script's machine account signs in with an app password and no second factor; agents and apps sign in with tokens of their own.
- How long a sign-in lasts is not one of these rules: see Guide: How people sign in.

## If it does not work

- A new password is refused: it is shorter than the cell's password length, or equal to the username.
- The buttons are missing: only admins change the rules.

## Details

- Unused accounts are counted from when they were added. Locked accounts and machine accounts are left out of the list.
- Scripts read the rules with `getLoginPolicy` and set them with `setLoginPolicy`, which needs both settings.
