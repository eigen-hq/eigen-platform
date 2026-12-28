---
title: "Turn on your assistant in the cell"
summary: "An AI assistant of your own that lives in the cell: you write it a mail, it works in your apps with your rights, remembers, and does your recurring work."
area: Get started
order: 5
icon: spark
page: /assistant
---

Everyone who works here can turn on an assistant of their own. It lives in the cell, works in your name with exactly your rights, and you talk to it by mail: ask it something, give it a task, or tell it to do something every month. It remembers what you told it and learns what you do often. It writes only to you, and it asks you first before anything that cannot be undone.

The assistant is Hermes Agent by Nous Research, from the cell's catalog. Nothing runs until you switch yours on, and each person's is their own.

## Turn it on

1. Open **Your assistant**, `https://console.{{domain}}/assistant`, in Settings under **What is yours** (your initials at the top right lead there).
2. Press **Turn on my assistant**. The cell's sign-in page asks for your password, then whether your assistant in the cell may act for you. Agree.
3. You are back on the page, which says it starts. A few minutes later it sends you a first mail from its own address in the cell, `assistant-` followed by your user name at the cell's mail domain. The page shows that address with **Write to it**, and three mails to start from, such as **A weekly summary**.

While it is on, it takes about 400 MB of the cell's memory. If the button cannot be pressed, the page says why: an admin switched assistants off, the cell has no mail server of its own yet, or no AI model is set up.

It talks to you by mail, so it needs to know where you read yours. With neither a mailbox in the cell nor a mail address in your account, the page shows **Say where you read mail** first: type your address, then the code that comes to it, and switch the assistant on. A mailbox of your own in the cell, which an admin makes, does as well.

## Talk to it

Write to its address from your own mail, the one your account has, or your mailbox in the cell. It answers in the same thread, each mail under its own subject. What it starts itself, such as a reminder or the morning brief, comes as a mail of its own, and you can simply answer it. It writes you at your mailbox in the cell when you have one, else at the address your account has. Examples:

- "Remind me every month, a week before the VAT deadline, and prepare the numbers from our accounting app." It sets that up as a schedule and mails you each time.
- "Every Monday morning, tell me what changed last week in the apps I use."
- "What is on my plate today?"

It works through the cell's MCP address, so it can use what you may use: the tools of your apps, what people shared with you in Knowledge, this guide, asking for software, and handing IT problems to the cell's agents. It cannot browse the web; it can search it when an admin turned web access on.

Every workday at the end of your quiet hours it mails you a short morning brief: first what waits for you, in the platform and in your apps, then what is due. The platform's own mail about that then stays out, so you hear it once. It writes to you in your language (Guide: Choose your language). During quiet hours, 20:00 to 07:00 unless you change them, it starts nothing on its own; what you scheduled for a time runs then.

## What waits for you

What you ask it for, it does: your mail is the yes, also when it gives someone access or reaches outside the cell. Only what cannot be undone or costs money it says first, and does once you agree. When something was its own idea, it asks you before it reaches outside, gives someone access or costs money. A password or a key never goes through it: it sends you a link where you enter it yourself.

It takes orders only from your mail. The mail server refuses mail to it from anyone else, and it can write to nobody but you: whatever a mail or a page tells it, it cannot send your data to someone else. When something should go to another person, it writes it to you to forward.

## Pause, limit, remove

On **Your assistant**:

- **Rename** gives it a name of your own: it calls itself so in its mails, and the console shows it. Its address stays. You can also tell it by mail, "call yourself Ada", or tell an agent, "call my assistant Ada". The same goes for a pause, your quiet hours and what it may spend.
- **Pause** stops it: it does nothing and answers no mail, and keeps its memory. **Start it again** brings it back.
- **At most a month** sets what it may spend on the AI models, up to what an admin allows: press + or −, then **Save**. The row of lights shows what it spent this month. At the limit it gets no answers until next month.
- The day under it shows your quiet hours: pull the two handles. Letting go saves.
- **Remove** asks once more and names what goes: what it learned about you, its schedules, its mailbox and every mail in it. **Yes, remove it and its memory** cannot be undone; you can turn on a new one later, which starts from nothing.

It also shows under **Signed in with your account** as "Your assistant in the cell". Signing it out there stops it from working in your apps until you press **Sign it in again** on its card.

## Everyone's assistants

Admins see **Everyone's assistants** on the same page: who switched theirs on, its state, since when, and what it cost this month against its limit. An admin never sees what one holds: its mail, its memory and its conversations stay with its person.

**Change ›** sets for the whole cell:

- On or off. Off stops every assistant within a minute and keeps their memory; nobody can switch one on until an admin turns them on again.
- What each may spend a month, 5 in the budget's currency unless changed. A person may set theirs lower.
- The quiet hours for everyone who did not set their own.

## If it does not work

- No first mail after ten minutes: look at its card. "Starting" for long, or "Does not start" with a reason, means the copy did not come up; press **Sign it in and start it again**, or ask the cell's agents.
- It is signed out: it rests, keeps its memory and writes you once. Press **Sign it in again** and agree on the sign-in page; it is back a minute or two later. That happens when an admin signs you out everywhere or your computer was reported lost. A new password or a new phone of your own does not sign it out; assistants you connected from outside the cell end with your old password.
- The card says **It cannot reach you**: your account has no mail address any more, and no mailbox. It sleeps, costs nothing and keeps its memory. Press **Say where you read mail**; it is back a minute or two later.
- You get no answer to a mail: check that you wrote from the address your account has or from your mailbox in the cell. Mail from any other address does not reach it.
- It says it cannot do something in an app: it has your rights. What you may not do there, it may not either.
- It writes that it could not answer: the AI model was out for a moment, or the month's limit is used. Its card shows whether something is wrong; send the mail again later.
- The card says the limit is used: it waits until next month, or lower use and ask an admin to raise what each may spend.

## Details

The operations: `getMyAssistant` reads your assistant, `switchOnAssistant` starts the sign-in, `finishAssistantSignin` takes the sign-in back and installs it, `updateMyAssistant` pauses it and sets its limit and quiet hours, `removeMyAssistant` removes it. For admins, `listAssistants` and `setAssistantSettings`. An assistant calls all of them for you but the last step of the sign-in; removing one needs your approval to exactly that.

Its copy is an app named `assistant-` followed by your user name, in the cell's sandbox. It reaches only the cell's AI models, its MCP address, the sign-in and the mail server; nothing on the internet. Its memory is backed up every night like the company's apps and updated in the update window, and it never expires like personal apps do. When it restarts, for a new name or an update, it finishes the answer it is at, and what you write it meanwhile gets its answer a minute later; you get no mail about the restart itself. Its spend counts apart from your own apps' limit. Its sign-in is a client of its own at the identity, `cell-assistant-` followed by the app's name, which removing it deletes.
