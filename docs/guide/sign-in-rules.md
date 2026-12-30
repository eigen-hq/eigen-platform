> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Set the sign-in rules

Decide whether everyone needs a code from their phone and how long passwords must be, and see who does not meet the rules yet.

Two rules count for everyone's sign-in: whether a code from the phone is required (a second factor), and how long a password must be. The tiles on Team show who does not meet them yet. What a second factor is: [How people sign in](https://get.eigen-platform.com/docs/guide/sign-in.md).

Before you start: you need an admin role. Auditors can read the rules and the list.

## Change the rules

1. Open Access, `https://console.cell.example.com/access`, and press **Signing in**.
2. Under **Two-factor sign-in**, switch between **Required** and **Recommended**. It is required from the start. The choice applies at once.
3. Under **Password**, where a dot stands for each character, set the length of new ones with the minus and plus buttons, from 8 to 128 characters. It is 12 from the start. Press **Save**.

Result: the section confirms what changed.

## Turn the rules back

When the rules change outside the platform, in the identity's own admin console or by a script, the admins get a mail with since when and by whom.

1. Open Access, `https://console.cell.example.com/access`. The link in the mail leads there.
2. Press **Turn it back on**, or **Change it back** when it is about the length of passwords. **Undo** takes that back.

You meant the change: press **Signing in**, then **Keep it like this**.

## What the rules do

- **Required**: whoever has connected no phone does it at their next sign-in, before they get in. Until then, whoever has their password could connect one instead of them, so ask them to sign in soon. Who has none yet stands there as a face.
- **Recommended**: the code is up to each person. Whoever has connected a phone still uses it, and the tiles on Team mark those who sign in with a password alone.
- The password length counts for every new password: invites, first passwords and changes. Passwords already set stay. A password may not equal the username.

## Read who stands out

On Team, `https://console.cell.example.com/team`, the tiles in the org chart show, from the cell's own data:

- who signs in with a password alone, or has not yet connected the phone that is required.
- accounts nobody signed in as for 90 days. Lock or remove the ones nobody needs ([Remove a person, or restore them](https://get.eigen-platform.com/docs/guide/remove-person.md)).
- who has not signed in yet, and who is locked.

Each face opens the person, and the help for most of it is right under it. How many accounts can change everything, the admins, is the top step of **Console roles** on Access. Keep it short.

## Good to know

- The rules are for people. A script's machine account signs in with an app password and no code; agents and apps sign in with tokens of their own.
- How long a sign-in lasts is not one of these rules: see [How people sign in](https://get.eigen-platform.com/docs/guide/sign-in.md).

## If it does not work

- A new password is refused: it is shorter than the cell's password length, or equal to the username.
- The buttons are missing: only admins change the rules.

## Details

- Unused accounts are counted from when they were added. Locked accounts and machine accounts are left out of the list.
- Scripts read the rules with `getLoginPolicy` and set them with `setLoginPolicy`, which needs both settings. `changed` in the answer says since when they differ from what was set here, by whom, and what they were.
- The platform compares once a minute. It does not turn a change back by itself.
