---
title: "Personal apps"
summary: "Run an app just for yourself with no approval, what it may and may not do, how it goes away, and how to make it a company app."
area: Apps
icon: user
page: /apps
---

A personal app is an app that only one person uses: their own feed reader, notes app or a tool they want to try. Nobody else can open it, nobody approves it, and it goes away by itself when the person stops using it. In this cell only admins can start personal apps; a member who asks gets the answer "personal apps are for admins in this cell: ask an admin". The choice between a company app and an app just for you is made when the app is named and started, as described in Guide: Bring your own app.

## What a personal app is

- Only its owner opens it, through the cell's sign-in in front of the app. The access list on its page reads "its owner only". An app with its own sign-in cannot run as a personal app; that needs a company app.
- It installs at once. The owner's own change counts as the decision, so no admin approves an install, an update, a restart or a settings change of it. An admin can still reject a change that is waiting.
- Its page says "Personal app of <name>" and the date it goes away.

## What it may not do

- No backups. The cell does not back it up and takes no snapshot before a change. A rollback puts the earlier settings back, not the data. Removing it deletes its data.
- No models of its own, no ports, no extra names, no access groups, no tools offered to the cell's agents, no mail sent as the company (it shows "Sends no mail"), no second copy of its data, and no chart (Helm) source.
- A fenced network. It reaches the internet on the web ports 80 and 443 and on any other port it names (for example IMAP 993 to read a mailbox). The owner decides those extra ports for their own app. Outbound TCP 25 (mail straight to other mail servers) and "every port" wait for an admin, since spam from one app puts the whole cell's address on block lists. A device in the company's own network (a NAS, a printer, the office directory) waits for an admin too: it holds what others keep there.
- A credential the owner enters is theirs. The cell never gives a personal app a credential it holds itself.
- When a deploy is run again, only the owner can do it.

## What the owner can do

- Open it, restart it, change its setup (**Change its setup** on its page; it applies at once and the app restarts), give it more room (**Give it more room**; the owner's own change applies at once and the button reads Grow it now) and remove it.
- Update it from its source with **Update from source**. It is the owner's own change, so it applies at once and no admin approves it; if the app follows its repository's new releases or commits (see Guide: Updates), those updates apply by themselves too.

## How it goes away

A personal app that its owner has not opened for 14 days is removed together with its data. The clock starts at the later of the app's creation and the owner's last sign-in to the app; the sign-in session lasts 24 hours, so every day of use is a new sign-in. The cell checks at least every 6 hours.

- On day 10 the owner gets a mail (when the cell has a mail server and the owner has an address): "Your app will be removed on <day>". To keep the app, the owner just opens it; there is no Keep button.
- The page shows "it goes away after <date> unless opened".
- A failed lookup of sign-ins never removes anything.
- The owner can remove it earlier: **More actions**, then **Remove it and its data**. It goes at once, because it is the owner's own personal app. An admin's removal of someone else's personal app is a change that waits for approval like any other.

## Make it a company app

When a personal app turns out to be useful for everyone, an admin opens its page and presses **Make it a company app**. The cell then:

1. Takes the tested image and manifest, without the owner, and prepares a deploy for the company.
2. Shows what the app would get as a company app, and waits for an admin's install (a company app is a new image, so an admin approves it).
3. Installs it as a company app under its own address, with backups, groups and the rest.

The personal app keeps running until its owner removes it or it expires. Its data is not carried over: the company app starts empty, so export what matters before. The personal app must run every image by its digest; if one runs by a tag that may have moved since the test, the share fails and asks you to update the personal app from its image first.

## What can go wrong

- "Ask an admin": the person is not an admin. They ask an admin to start it for them.
- The app vanished: it expired. A new deploy of the same source makes it again, with fresh data.
- A change to a personal app waits: it asked for TCP 25 or every port. An admin decides it in Changes at `https://console.{{domain}}/changes`.
- It will not install because the name is taken. Pick another name when you start it.
