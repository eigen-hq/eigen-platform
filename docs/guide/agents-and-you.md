---
title: "Tell the agents how you like it"
summary: "Set how long and how technical the agents' answers are, when the platform leaves you alone, what they promised you and what they keep about you."
area: Agents and changes
order: 10
icon: agents
page: /me
---

The agents should work with you the way a good colleague does: answer the way you like to read, leave you alone in the evening, keep their word, and bring in a person when they are stuck. You set this once in Settings, `https://console.{{domain}}/me`, and you can change it any time.

Before you start: everyone signed in has these settings. Warnings reach admins only.

## How the agents answer you

1. In Settings, under **How I talk to you**, choose the **Length**: Short, Normal or In detail.
2. Choose the **Words**: Plain (the agents explain technical terms) or Technical (versions, limits and logs, without explanations).

Result: from your next conversation on, the agents answer and ask you that way. Beside the switches, an example shows how a short outage would read. A conversation that already runs keeps going as it started. Technical also opens the technical detail on every page of the console and drops the dotted explanations under technical words.

## When the platform leaves you alone

1. In Settings, under **When I get in touch**, set **Quiet from** and **Until**, in the cell's time zone. There are no quiet hours until you set them: **Quiet evenings, 18:00 until 08:00** sets the usual ones in one click, and the same hour twice means none.

Result: in your quiet hours the platform mails you no warning that can wait: an app that needs attention, a request from staff. You find it in the console in the morning. Nothing that can wait rings a chat channel then either. An emergency still reaches you at once: data is at risk (a backup fails, a disk fills), nobody can work (the cell needs attention, a machine fails), malware is found or an app acts against its rules. **An emergency reaches me** picks how: **By mail** (and the cell's channels), or **By the cell's channels**, which leaves your mail quiet while the cell has a channel. For a call or a text, connect an incident service under channels; the cell itself speaks no phone standard. Settings shows the address your warnings go to; admins send them to a chat as well with **Chat and other channels** (Guide: Get warnings by mail or chat).

## What the agents promised you

When an agent says it will come back ("I'll check at 16:00 whether it runs"), it keeps that as a promise with a time. Under **Promised**, Settings lists what is open and what was kept in the last week, by day.

- To let the agent off, press **Not needed**; **Undo** holds it to the promise again.
- At the time, the agent is woken in the same conversation, checks, and answers you there.
- If the conversation can no longer go on (it was stopped or is gone), the promise shows as missed, with the reason.

## When the agents are stuck

An agent that does not understand you asks one question, with answers to tap, and "I don't know" is always one of them. After two answers that do not help, it offers to bring in a person instead of asking again. **When I get stuck** in Settings shows who that is: first your admins, then, if a company hosts your cell, its support.

Admins bring in a person themselves at any time:

1. In the ask box, open the options (the sliders) and press **I'd like to talk to a person**.
2. Press **Bring in** beside your admins or beside your host's support.

Result: they get a mail with your question, what the agent understood and checked, and a link to the conversation, so nobody tells it twice. Support opens the conversation once an admin lets them in: in Settings, **Let someone in** (Guide: Let outside support in). The agent never sends anything outside the cell itself.

## What the agents keep about you

Agents keep notes about you when you tell them something about how you work, for example "I decide on costs, Jonas on technology". Only your own conversations read notes about you.

1. Open **What I remember** in Settings: what is about you, your words ("the cloud" means Files) and your rules, each with where it came from.
2. To forget a note, press the x on it (**Forget**); **Bring back** returns it within 30 days.

Admins also see the company's words and rules there, and keep a note at once under **Shall I remember something?**: choose About me, A word of ours or A rule, write it as you would tell a new colleague, and send it. **Every note of the cell** opens all notes, the ones about each app too (Guide: Read what the agents remember).

## What the agents learn from you

Admins see under **Learned from you** what an agent noticed in their decisions: after 5 yeses in a row to the same kind of change, it offers to do it alone where the platform can undo it; after an admin undid 2 of its own changes, it offers to ask first. The dots are the decisions it rests on.

- Answer the question; it applies at once. **Take back** puts it the way it was.
- Keeping it as it is lets the offer rest until new decisions come in.
- When an offer waits, the ask box says **I noticed something** and asks once when you open it.

The agent never changes what it may do by itself. What each agent may do alone is under Access (Guide: Control what the agents may do).

## Your account

Under **Your account**: your name and role in plain words, **Appearance** (**Adjust** opens colors and how lively the console is; Guide: Change how the console looks), **Light or dark**, **Your assistant**, **Your own apps**, for admins of a hosted cell **Plan and bills**, and **Sign out**.

## If it does not work

- The answers are still long: the setting applies from your next conversation. Start a new one.
- A warning came at night: it was an emergency, or you are not in your quiet hours in the cell's time zone. Settings names the zone.
- "No other admin can be reached by mail": you are the only admin with an address. Hand it to support, or give a second person admin rights.
- "This cell has no support from a host": nobody hosts your cell. Let the person who supports you in for a while instead (Guide: Let outside support in).
- **Shall I remember something?** is missing: only admins keep notes directly. Anyone else tells an admin, who keeps it for them.

## Details

- The operations: `getMyPreferences` and `setMyPreferences`; `listMyPromises`, `releasePromise` and `restorePromise` (admins see everyone's with `listPromises`); `handOver`; `listMyNotes`, `forgetMyNote` and `restoreMyNote`; for admins `createNote`, `listLearning` and `decideLearning`.
- Agents keep promises with `createPromise`: due within 30 days, at most 10 open in a conversation. One that works or waits for your answer is woken once it is free.
- Notes about you are kept by your account, not your name: someone who later gets the same username does not see them.
