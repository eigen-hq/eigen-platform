---
title: "See how your apps fit together"
summary: "One picture of the cell: what reaches it from outside, the sign-in, your apps, the services they share, which app uses which, and how much went over each line."
area: Apps
order: 17
icon: layers
page: /map
---

The Map, `https://console.{{domain}}/map`, shows the whole cell on one page. On top is the world: the internet, your company's network, the AI providers, the mail world and the place your backups go to, as far as the cell uses them. Below it the sign-in everyone comes through, then your apps, and at the bottom the services they share: databases, storage, mail, AI, Knowledge and the tools agents and assistants use.

Before you start: you need an admin role.

## See what belongs together

1. Open the Map. Each line is a fact the platform knows: what an app's manifest asks for, what the cell measured, how people get in.
2. Point at an app, a service or something of the world, or press it (in the picture, or a service in the row above it). What it is wired to lights up, the rest steps back, and under the picture a pressed one shows what it is wired to, each with its logo and what ran there: the services it uses, the apps it calls, what it reaches outside.
3. From there, open its page (the app, or the page of the service: Databases, Storage, AI), or press **Ask about it** to ask an agent what depends on it. A double click in the picture opens the page at once.
4. Press **Everything** to see all of it again.

Bits run along every connection that works, so you see at once that your cell is alive. They say that two things are connected, not how much goes between them: for that, see **Data flow** below. The lines give way to your pointer, and the one under it says what it joins and how much the cell measured on it. An app that is down stands faded, with broken red lines to what it uses.

To keep the picture calm, the lines from the world outside straight to an app, and arcs between apps nothing was measured on, show only while you point at or press one of their ends. An arc over the apps means one app uses another: it calls it, shares its database, or uses its tools for the person signed in. An app without a line to the sign-in is open without it; the sign-in bar says how many. Under each app stands what it is for, or its name where two apps are for the same.

## See how much goes where

Press **Data flow**. Each line is as thick as what the cell measured on it in the last 24 hours, only those lines run, and under the picture stand the busiest. Calls, tool calls, tokens and busy minutes of a database are compared only with their own kind. **Connections** shows the lines again without numbers.

## Good to know

- The numbers come from the wiring, `getWiring`, and who gets in and what leaves, `getBoundary`. Not measured: an app's own database, shared MariaDB and MySQL, and what an app sends to another without going through the cell's front door.
- A source that does not answer leaves its part out, and a line under the picture says which. **Try again** reads everything anew.
- On a phone, the picture scrolls sideways.
- For one app in detail, open it under Apps (Guide: See what uses an app). For what each app is for, see Guide: See what your apps do.
