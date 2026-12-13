---
title: "See who gets in and what leaves"
summary: "Who can open each app and who did, what your apps and agents send to AI providers, and where apps reach on the internet, in one picture."
area: People and sign-in
order: 9
icon: shield
page: /in-and-out
---

Three questions come up in every company, from a customer, an auditor or your own conscience: who can see our data, what do we send to the AI provider, and what talks to the internet. The cell answers all three on one page, from what it records itself.

Before you start: you need the admin or auditor role. Auditors read everything here and change nothing.

## See the picture

Open In and out, `https://console.{{domain}}/in-and-out`. It is in the account menu, as **In and out**.

- In the middle, **Your cell** with its apps. The small mark on each app is its way in: a lock for behind the cell's sign-in, a key for its own sign-in with cell accounts, a globe for anyone with the link.
- On the left, **Who gets in**: everyone with an account, each group, the owners of their own apps, anyone with the link, devices and programs that use ports, people's assistants and support staff you let in.
- On the right, **What leaves**: each AI provider with the country it is based in, the internet with how many places apps looked up, backups, mail, warning channels, outside agents and tools, web search and services that sign in with your accounts.

Without a choice, each item's line stops at the cell's edge: what crosses it. Press, hover or tab to an item to draw its own lines, and its drawer opens with the details. An item marked in amber wants a look: an app open to anyone, or a new place on the internet.

## Who can see an app

1. Press the app in the picture.
2. Read **Who can open it**: the groups, or everyone with an account, and every person by name. A full dot is a person who signed in within 30 days.
3. Read **How it is reached**: its sign-in, and whether it is reached from the internet or only from your company's network. Ports and extra names that skip the sign-in stand there in amber.
4. To narrow it, press **Change who can open it**, tick the groups and press **Propose**. It waits for an approval under Changes, like any change of an app.
5. Below the people stand the other apps that read and write in it as the person signed in to them, and for whom. They are taken away on that app's page (Guide: Let one app use another app's data).
6. To change from where it opens, press **Change from where it opens** under **How it is reached**: anyone, only people signed in to the cell, or only from your company's network (Guide: Choose who can open an app).

Result: once approved, people outside the groups get the cell's page instead of the app at their next sign-in (Guide: Choose who can open an app).

## What goes to the AI provider

1. Press a provider on the right.
2. Read what it got this month: tokens in and out, and the cost at your cell's prices. Below, each app, agent, person and key that used it, with a bar for its share and what kind of data that is: for an app, what people put into it; for an agent, what it reads for its tasks.
3. To move an app to another model, pick one under **Move to** beside the app: one of the cell's own models, so nothing leaves, or another provider. It waits for an approval.

Result: the app asks the new model once the change ran (Guide: Choose the AI models an app uses).

The cell never reads or keeps what was sent for this page: the kind of data comes from who sent it. The numbers are the platform's own counts.

## Where apps reach on the internet

1. Press **The internet** on the right. It lists, per app, every outside place it looked up in the last 7 days, with a bar for each day.
2. Use **New** to see places an app looked up for the first time this week, and **Refused** for places an own app tried to reach although it reaches nothing outside.
3. Press an app's name, then on a place:
   - **Expected**: it belongs to the app. It is no longer shown as new.
   - **Ask why**: Ops looks at the app and tells you why it goes there.
   - **Cut its internet**, under the list: the app then reaches nothing on the internet, also not the places it needs. The page names them before you propose it.

## What else leaves

Press an item on the right: **Backups** says where they go and that they are encrypted before they leave; **Mail** whether your cell's own mail server delivers or a relay takes the mail; the others name each channel, outside agent or tool, its address and which agents use it.

## If it does not work

- "Some of it is missing, because a part of the cell did not answer": the named part, such as the sign-in service, did not answer. The rest of the page is right; reload in a minute.
- An app shows no places although it uses the internet: it connects by address, without asking for a name, or it was quiet in the last 7 days.
- "Where apps go is recorded from now on": the cell has just started recording.
- A provider says "Country not known": the cell does not know this provider. Ask it where it processes data, and read its data processing terms.

## Details

- Places come from the cell's own name service, which answers every name an app asks for before it connects. A lookup is not a connection, and the page shows nothing of what was sent. Kept 35 days, counted per day, app and name.
- New: looked up for the first time more than a day after the app's first recorded lookup, within the last 7 days.
- Refused: an own app that reaches nothing outside asked for the place, and the cell told it there is none.
- A place a company app looks up on a port its fence holds closed shows as looked up: the cell does not yet record the connections the fence drops.
- Who signed in: the sign-ins of the last 30 days that the cell's sign-in service keeps. An app open to anyone has none.
- AI usage counts from the first of the month in the cell's time zone. A model without a price shows "no price".
- For assistants and scripts: `getBoundary` reads the whole page; `setExpectedHosts` marks places expected; narrowing, from where an app opens and moving models are `setAccess`, `setReach` and `updateApp`.
