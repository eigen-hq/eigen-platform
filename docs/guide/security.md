---
title: "See whether you are protected"
summary: "One page answers whether the cell is protected: its layers of protection, what waits for a decision, the sign-ins of the month and who can change everything."
area: People and sign-in
order: 10
icon: shield
page: /security
---

Security answers one question: are we protected? Open it at `https://console.{{domain}}/security`. Admins and auditors see it; auditors read everything and change nothing.

## Read the answer

The headline counts the layers of protection that are complete, such as "Four of five layers of protection are complete", and names what is open. Each layer comes from what the cell measures, never from a setting alone:

- **Second factor**: how many people with an account sign in with a second factor, and who signs in with a password alone.
- **Attacks**: whether every protection at the edge is on, and what it caught in the last day, with a bar for each of the last 14 days (the detection keeps 30 days, so a young cell shows fewer) (Guide: How the cell protects itself).
- **Apps while they run**: whether the sensor watches every machine, and whether an alert waits for you (Guide: An app did something no app should).
- **Malware in files and mail**: whether the scanner checks uploads and mail, and what it holds.
- **Known malicious packages**: whether a package known as malicious was found in an app.
- **Updates**: whether an app runs an older version than the catalog has (Guide: Keep apps up to date).

Press a layer to open it: the people, addresses, alerts or apps behind it, each leading to its page. A layer the cell could not read just now says so, and the headline then never claims you are protected.

## Decide what waits for you

**Waits for you** at the top holds what only a person decides:

- An app the sensor cut off: press **Decide how it comes back**, or **What it did** to read the alert first.
- An alert Ops could not judge: press **Cut it off**, then **Yes, cut it off**, or **It's harmless**.
- An app that runs a package known as malicious: **Decide ›** opens the app.

Auditors see the same items without the buttons.

## Act on a layer

- Under **Second factor**, when the second factor is not required yet, **Ask everyone for it at their next sign-in** requires it (Guide: Set the sign-in rules).
- Under **Attacks**, **Let in** lifts the ban of an address that should get in. The detection only counts what it does from then on.
- A protection that is switched off shows what that leaves open; **Ask** hands it to an agent, which proposes turning it on again.

## Sign-ins and accounts

**Sign-ins** draws the last 30 days: the sign-ins to the console and the apps, and beside them the tries that failed. It says "Nothing unusual" unless far more tries failed today than on a usual day. Below it, how many people signed in to each app today. It counts sign-ins, not use: a person who stays signed in makes no new one.

**Accounts** lists who can change everything, the admins, and the accounts nobody used for a while. Each opens the person on Team, where you lock an account nobody needs.

## Good to know

- The page reads the cell again every 30 seconds.
- **Latest here** at the bottom names the last action that touched security; the link beside it opens the audit log (Guide: Read the audit log).
- Not shown yet: whether data and connections are encrypted, and known security holes in the apps' own code. The package check only knows packages someone reported as malicious.
