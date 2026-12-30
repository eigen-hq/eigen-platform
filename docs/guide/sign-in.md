> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# How people sign in

One account for the console, the apps and outside services: the sign-in page, the code from your phone, how long a sign-in lasts, and how to stay signed in on a device of your own.

Everyone signs in to the cell with one account: the console, the apps that use the cell's sign-in, their own assistant and, if you set it up, outside services. They sign in on one page, `https://auth.cell.example.com`. The rules for it, such as the password length, are in [Set the sign-in rules](https://get.eigen-platform.com/docs/guide/sign-in-rules.md).

## The sign-in page

When someone opens the console or an app and is not signed in, the cell's sign-in page appears. They type their username or their mail address and their password, and land where they were going. It speaks the language of their browser, German or English; the other one stands at the foot ([Choose your language](https://get.eigen-platform.com/docs/guide/language.md)).

Nobody can register on their own: an admin adds people and sends them an invite ([Add a person](https://get.eigen-platform.com/docs/guide/people.md)).

## Forgot your password

1. On the sign-in page, press "Forgot your password?".
2. Type your username or mail address and press "Send me the link".
3. Open the mail, press the link and choose a new password.

Result: you sign in with the new password, and with the code from your phone as always. The link works once, for an hour.

Note: the page says "Look at your mail" for every name, also for one nobody has, so it tells a stranger nothing. No mail came? Look in the spam folder, then ask an admin: the cell may know no mail address of yours, or your mail goes to a mailbox on the cell, which only opens once you are signed in. The link is missing while the cell sends no mail ([Help someone who cannot sign in](https://get.eigen-platform.com/docs/guide/account-help.md)).

## Change your password or connect a new phone

1. Open Settings, `https://console.cell.example.com/me`, and press **Password and phone**.
2. Press **Change it** beside **Password**, or **New phone** beside your phone. The sign-in page asks who you are once more.
3. Choose the new password, or scan the code with the new phone and type the six digits.

Result: you are back in Settings, and it says what changed. After a new phone, press **Take it out** beside the old one: its codes open nothing any more. The last phone stays while the cell asks everyone for one.

Or ask an agent or your own assistant: "I want to change my password." It gives you the link. The password itself never goes through it.

## See where you are signed in

1. Open Settings, `https://console.cell.example.com/me`, and press **Where you are signed in**. It lists the device you hold and every other one, with its browser and when you last used it.
2. Press **Sign out** beside one, or **Sign out everywhere else** to keep only the one you hold.

Result: that device has to sign in again. An app that is open there may stay open for a while, until its own sign-in ends.

One you do not know? Sign out there, then change your password as above: whoever sat there may know it. "A device I do not know" is one that signed in to an app and never opened the console or the start page; the time tells you whether it was you.

Or ask an agent or your own assistant: "Where am I signed in?" or "Sign me out everywhere." From there the second one ends all of them, the one you sit at too. On the start page the same list stands under your initials.

## Too many tries

After ten wrong passwords in a row, the sign-in blocks the account for a while, so nobody can guess a password by trying. It lifts by itself.

To sign out, people open Settings (their initials at the top right) and press **Sign out** at its end.

## The code from the phone

After the password people type a 6-digit code from an authenticator app on their phone (often called a second factor), so a stolen password alone opens nothing. As the cell ships, everyone needs one. An admin can change that in the sign-in rules. A person who has none yet connects their phone before they get in: they scan a code with the authenticator app and type the six digits it shows. On the phone itself there is nothing to scan: one press hands the key to the app.

## Switch between companies

Every company has its own platform, with its own account and its own sign-in. If you work at several, keep them in one list and go over with one press.

1. Open Settings, `https://console.cell.example.com/me`, and press **Your companies**. Without a role in the cell you find the same behind your initials on the start page, `https://start.cell.example.com`.
2. Press **Add a company** and paste an address you use there: what stands at the top of the browser, or the one in your invitation.
3. Press **Add it**. The cell looks whether a platform like this one answers there and takes the company's name from it.

Result: the company is in your list, on all your devices. Press it to go there; you sign in once with your account there.

You need an account there first: that company invites you. Neither company learns that you work at the other, and your admins do not see your list. Check the address beside the name before you enter a password. A company whose platform opens only in its own network cannot be added from here.

You can also ask an agent or your own assistant: "Take me to my other company." It gives you the link. The operations: `listMyCompanies`, `addMyCompany`, `removeMyCompany`.

## How long a sign-in lasts

A sign-in ends after 12 hours without use, and after 7 days at the most. Then people sign in again. Apps keep their own sessions, which can last longer than the cell's.

On a device that only you use, tick "Stay signed in on this device" on the sign-in page. Then the console, your start page and the apps open there without a password for 30 days after you last came by, 90 days at the most, also when the browser was closed in between. Leave it out on a computer that others use too.

- Whoever has a role in the cell, such as an admin or an auditor, signs in once a week all the same. So nobody who finds a laptop holds the cell's rights for months.
- **Sign out** ends it on this device. On every other one it ends at once when you choose a new password or connect a new phone, unless you take the tick off "Sign me out on my other devices", and when an admin locks you or presses **Sign out everywhere** on your sheet.
- Lost the device? A computer of the company you lock yourself ([Look after everyone's computers](https://get.eigen-platform.com/docs/guide/devices.md)); for any other one ask an admin for **Sign out everywhere** ([Remove a person, or restore them](https://get.eigen-platform.com/docs/guide/remove-person.md)).
- What the agents do for you in apps goes on for a week after you last wrote to them, however long you stay signed in.

## Why it asks for your password again

Before something that cannot be undone, the console and your start page ask whether it is still you, in case somebody else sits at your device. A small window opens at the cell's sign-in. You type your password there, the window closes, and what you started goes on by itself. If you press **Not now** instead, nothing changes.

- Once in twelve hours: giving somebody rights or opening something, a new password or key, and everything about you in one file.
- Once in an hour: what is gone for good, what costs money, and making somebody an admin.
- Type your password only on the cell's sign-in page. No app and no agent ever asks you for it. An app that needs to know that it is you sends you to your start page, which asks at the sign-in; then you go back and do it once more.
- Told the agent instead, on a sign-in from yesterday? It gets everything ready, and the last step waits for your button.
- An assistant of your own is not asked: it works as you until you disconnect it. So connecting one always takes your password, even where you are signed in already ([Connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md)). When it makes somebody an admin or resets somebody's second factor, you get a mail about it.

While the sign-in itself restarts, nobody is signed out. Most updates of the cell do without it: the new sign-in starts beside the old one. A bigger one, or a full machine, does not. The console says so and goes on by itself, usually within two minutes. What you wrote to the agent, or were about to share under Knowledge, waits in that browser tab until you send it, close it or sign out, also when the page loads again. Only someone who wants to sign in just then has to wait.

## Who sees what

Signing in only proves who someone is. What they may do in the console comes from their role ([Who may do what](https://get.eigen-platform.com/docs/guide/roles.md)). Which apps they may open comes from their groups ([Sort people into groups](https://get.eigen-platform.com/docs/guide/groups.md)).

## Apps and outside services

An app installed with the cell's sign-in opens for the people its groups allow ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)). They sign in on the same page, once, and are in. For apps with phone or computer apps of their own, the app's page shows under **On phone and computer** where to get them and the server address to type in, and under **Address** the cell's sign-in address ([Use apps on phones and computers](https://get.eigen-platform.com/docs/guide/phones.md)).

Services outside the cell, such as a CRM or a chat, can use the same account ([Let people sign in to outside services](https://get.eigen-platform.com/docs/guide/sso.md)). A person who is locked or removed in the cell loses access there too.

## How many sign in

Security draws it behind **Sign-ins** ([See whether you are protected](https://get.eigen-platform.com/docs/guide/security.md)). For assistants, scripts and the agents, `getSignIns` gives for each day of the last 30 the sign-ins to the console and the apps, how many different people signed in, and how many tries failed for any reason (a wrong password or second factor, an unknown or locked account, a person the app does not let in, a sign-in page left open too long). It also says, per app, how many different people signed in to it today. Admins and auditors read it.

It counts sign-ins, not use: a person who stays signed in, or an app that keeps its own session, makes no new sign-in. The agents' own sign-ins are left out. Days are UTC days.

## Details

- Opening `https://console.cell.example.com` sends people to the sign-in page when they are not signed in, and back to the page they came from after.
- Session times are as the cell ships: 12 hours without use and 7 days, or 30 and 90 days for who ticked to stay. Access tokens last 5 minutes and are renewed behind the scenes. A lock, a role change or a group change made in the platform counts at once; one made in the identity's own console, up to 30 seconds later, or up to 5 minutes later when the sign-in goes away right after it.
- An app may keep its own session after a sign-out. **Sign out everywhere**, by an admin, ends the cell's sessions ([Remove a person, or restore them](https://get.eigen-platform.com/docs/guide/remove-person.md)).
- The sign-in rules are for people. A script's machine account signs in with an app password and no code; agents and apps sign in with tokens of their own.
