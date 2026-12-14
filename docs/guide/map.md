---
title: "See how your apps fit together"
summary: "One picture of the cell: what reaches it from outside, the sign-in, your apps, the services they share, which app uses which, and how much went over each line."
area: Apps
order: 17
icon: layers
page: /map
---

The Map, `https://console.{{domain}}/map`, shows the whole cell on one page. On top is the world: the internet, your company's network, the AI providers, the mail world and the backup target, as far as the cell uses them. Below it the sign-in everyone comes through, then your apps, and at the bottom the services they share: databases, storage, mail, AI, Knowledge and the tools agents and assistants use.

Before you start: you need an admin role.

## See what belongs together

1. Open the Map. Each line is a fact the platform knows: what an app's manifest asks for, what the cell measured, how people get in.
2. Press an app, a service or something of the world, in the picture or in the row above it. What it is wired to lights up, the rest steps back, and a note says it in words: which services it uses, which apps it calls, what it reaches outside.
3. From the note, **Open** the app's page, or press **Ask about it** to ask an agent what depends on it.
4. Press **Everything** to see all of it again.

An arc over the apps means one app uses another: it calls it, shares its database, or uses its tools for the person signed in. An app without a line to the sign-in is open without it; the sign-in bar says how many.

## See how much goes where

Press **Data flow**. Each line is as thick as what the cell measured on it in the last 24 hours, and the note lists the busiest. Calls, tool calls, tokens and busy minutes of a database are compared only with their own kind. **Connections** shows the lines again without numbers.

## Good to know

- The numbers come from the wiring, `getWiring`, and who gets in and what leaves, `getBoundary`. Not measured: an app's own database, shared MariaDB and MySQL, and what an app sends to another without going through the cell's front door.
- A source that does not answer leaves its part out, and a line under the picture says which. **Try again** reads everything anew.
- On a phone, the picture scrolls sideways.
- For one app in detail, open it under Apps (Guide: See what uses an app). For what each app is for, see Guide: See what your apps do.
