---
title: "Say who reaches an app and where it connects"
summary: "Rules in your own words: open an app only from your offices, let a partner's server reach one port, keep an app to the few services it needs, close a path to everyone but some places."
area: Apps
order: 6
icon: shield
---

Every app has a reach (Guide: Choose who can open an app) and reaches what it needs. When that is not enough, say in your words who may reach an app and where it may connect, and an agent turns it into rules the cell holds. You never write a rule yourself, and an app without rules works as before.

Before you start: you need an admin role. For places such as your offices, have their internet addresses at hand (your internet provider's contract or router shows them).

## Name your places first

A place is a name for a list of addresses: "Office Berlin", "Accountant", "Partner Acme". Rules name places, so when an office moves to another provider you change the place once and every app follows.

Ask an agent: "make a place Office Berlin with 203.0.113.0/28". It proposes the place, and you approve it in its task. `listPlaces` shows each place with the apps that use it.

## Ask in your words

Some examples, and what happens:

- "The payroll app opens only from our office and the accountant's." Everyone else gets a refusal before the app answers.
- "Our partner's server reaches the CRM's API port; nobody else does." The port takes connections from the partner's addresses only. The app then runs on the cell's first machine, the one that sees who connects.
- "The CRM may only talk to its mail provider and its payment provider." It reaches those addresses on their ports and nothing else on the internet or in the cell's other apps; the cell's own services it needs stay.
- "Close the wiki to everyone but our two offices, and keep /public open to anyone." The agent writes the rules, checks each case with the platform ("would a visitor from a cafe reach /docs? and /public?"), shows you the answers and applies them.
- "Everyone who is not in the office signs in first." Office people go straight in, the rest meet the cell's sign-in.
- "At most 20 requests a minute for visitors outside our offices." Past it they read that they should wait.

A rule that only keeps people out, or keeps an app from places, applies by itself when an agent sets it. One that lets more people in, or lets an app reach more, waits for an admin under Changes, `https://console.{{domain}}/changes`. Every change goes to the change log and can be undone like any other.

## How the rules decide

1. A rule that keeps someone out always wins, also for every path below its own.
2. Of the rules that let people in, only those of the most specific path or port count: the wiki's /public rule decides for /public, the rule for the whole wiki for the rest. One of them that fits lets the visitor in; if none fits, they stay out.
3. Without rules that let people in, the app's reach decides, and outward what it needs.
4. Limits and the visitor check add up.

The cell's own count as being in every place and pass every deny and limit: its health checks, and the devices in its mesh, which arrive through its own router. They still sign in where a rule asks for it. The app's extra hosts are not covered by the rules yet and keep the reach they had. An app the rules open only by where people are, with no sign-in, is not worked in through the platform, since the platform reaches it from inside the cell.

## What the cell refuses, and why

The cell checks every rule before anything is recorded and says what would work instead:

- A port sees addresses, not people: no sign-in, limit or visitor check in front of a port.
- The sign-in lets people in; it never keeps some out ("everyone but the interns").
- A rule that holds for nobody, one that a deny makes pointless, or rules that would lock everyone out, the admins too.
- Countries ("block everything from country X") and servers by name ("only api.stripe.com") are not possible yet: the cell needs another building block for each. Meanwhile name addresses, such as a partner's place.

## Details

- In words: `getReachRules` says an app's rules as the cell holds them, each line with the rules it comes from, and one step deeper the addresses and steps the cell sets.
- Would this pass: `checkReach` answers for a visitor (an address, a person, or the mesh) at a path or port, or for a place the app connects to, which rule decides and what stands in front (the setup guard, an attack, the bans). It takes rules to try before they are set.
- Setting them: `setReachRules`. A rule has a name in words, in or out, an effect (allow, deny, signIn, limit, check), a path or a port, and conditions: signed in, groups (a department's teams count), people, the company network, the mesh, places and addresses; outward the internet, the cell's other apps, places and addresses with their ports.
- Places: `listPlaces`, `setPlace` (an agent's call is a proposal), `removePlace` (only once no rule names it).
- Underneath, web rules become routes of the ingress that take each visitor by the address of their connection, ports and outward rules become the cell's network rules.
