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

1. In Settings, choose the length: short, normal or long.
2. Choose the words: plain (the agents explain technical terms) or technical (versions, limits and logs, without explanations).

Result: from your next task on, the agents answer and ask you that way. A task that already runs keeps going as it started.

## When the platform leaves you alone

1. In Settings, set your quiet hours: from which hour until which hour, in the cell's time zone. The default is from 18:00 until 08:00.

Result: in your quiet hours the platform mails you no warning that can wait: an app that needs attention, a request from staff. You find it in the console in the morning. An emergency still reaches you at once: the cell itself needs attention, a machine fails, malware is found or an app acts against its rules.

## What the agents promised you

When an agent says it will come back ("I'll check at 16:00 whether it runs"), it keeps that as a promise with a time. Settings lists what is open and what was kept in the last week.

- To let the agent off, release the promise; you can take that back while its time has not passed.
- At the time, the agent is woken in the same task, checks, and answers you there.
- If the task can no longer go on (it was stopped or is gone), the promise shows as missed, with the reason.

## When the agents are stuck

An agent that does not understand you asks one question, with answers to tap, and "I don't know" is always one of them. After two answers that do not help, it offers to bring in a person instead of asking again. Ask for a person yourself at any time, for example "I want to talk to a human".

- Your admins: the cell's other admins get a mail with your question, what the agent understood and what it checked, and a link to the conversation. The agent does this for you when you ask.
- Support: if a company hosts your cell for you, an admin can send its support the same mail from the console; the agent offers it but never sends anything outside the cell itself. Support opens the conversation once an admin lets them in (Guide: Let outside support in).

## What the agents keep about you

Agents keep notes about you when you tell them something about how you work, for example "I decide on costs, Jonas on technology". Say "remember ..." to have one kept. Only your own tasks read notes about you.

1. Open Settings to read them, beside the company's own words ("the cloud" means Files) and rules.
2. Forget a note about you, and bring it back within 30 days if you change your mind.

## If it does not work

- The answers are still long: the setting applies from your next task. Start a new one.
- A warning came at night: it was an emergency, or you are not in your quiet hours in the cell's time zone. Settings names the zone.
- "No other admin can be reached by mail": you are the only admin with an address. Hand it to support, or give a second person admin rights.
- "This cell has no support from a host": nobody hosts your cell. Let the person who supports you in for a while instead (Guide: Let outside support in).

## Details

- The operations: `getMyPreferences` and `setMyPreferences`; `listMyPromises`, `releasePromise` and `restorePromise` (admins see everyone's with `listPromises`); `handOver`; `listMyNotes`, `forgetMyNote` and `restoreMyNote`.
- Agents keep promises with `createPromise`: due within 30 days, at most 10 open in a task. A task that works or waits for your answer is woken once it is free.
- Notes about you are kept by your account, not your name: someone who later gets the same username does not see them.
- What the agents learn from your decisions: after 5 yeses in a row to the same kind of change, an agent offers to do it alone where the platform can undo it; after an admin undid 2 of its own changes, it offers to ask first. Admins see the offers with `listLearning` and decide with `decideLearning`; the agent never changes what it may do by itself.
