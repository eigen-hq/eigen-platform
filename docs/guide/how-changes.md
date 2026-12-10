---
title: "How changes happen"
summary: "Every change runs the same safe way, and only what can be undone applies by itself: what waits for you, and why."
area: How it works
order: 3
icon: changes
page: /changes
picture: change
---

A change is anything that alters an app of the cell: an install, an update, a restart, a restore from a backup, a removal, a settings change. A person, an agent or the platform's own rules may ask for it. Whoever asks, every change has a record and runs the same way.

## The path of one change

- It is proposed, with a plan: the steps, the risk and what protects it.
- It applies by itself if the platform can undo it; otherwise it waits for a yes (below).
- For an app with data, a backup comes first. If an update's backup fails, nothing changes.
- The change runs. An app that updates is away for a minute or two.
- A health check tests that the app is healthy. Checks you or an agent added keep watching for longer.
- If the app is not healthy, the platform rolls the change back by itself. Otherwise the change is done.
- Either way, the change log records who asked, what ran and how it ended.

A rollback either puts the previous settings back and leaves the data as it is, or brings back the backup taken just before the change. The plan says which. When the data stays, the change names the backup, and a person decides whether to restore it.

## What applies by itself

A change the platform can undo applies by itself, marked "approved automatically (undoable)". The platform decides this from the change itself, never the AI model. Today that is:

- a restart, which changes neither settings nor data (of an app that runs as a chart only while it does not answer);
- an update of only an app's title or resources, or, for an app that keeps no data, its version. A new version of an app with data waits, since it may change the data so the old one no longer runs on it;
- a setting the app's own manifest marks as safe, such as a log level, when nothing else changes with it;
- installing an app from the catalog as it is. Its undo is a removal;
- a copy of an app that an agent tries a change on first, when the machines have room for it, and the removal of that copy (one you made yourself waits for you);
- the night's update to the catalog's version, and a new build of a company app, when the app or the cell lets them apply themselves (Guide: Keep apps up to date).

This holds only when an admin or the platform asked for the task. A task opened or answered by a person's own assistant never applies a change by itself.

## What waits for a person

A person decides what an undo cannot bring back, what reaches outside the cell, what costs money and what widens rights:

- deleting data or backups, a restore over the current state, removing an app;
- an install from outside the catalog;
- a change of who may open an app, or of its ports, needs or source;
- anything outside the cell, such as the mail host, domains, the backup target or the model provider.

Settings such as mail, the backup target and models are proposals on the agent's task. You check the values and type any password or key yourself; it goes straight to the setting's secret, never to the agent. A call of an outside tool waits the same way: it goes out once and may change things the cell cannot undo. How to decide: Guide: Decide what waits for you.

## You still see everything

What applied by itself is in the change log, and the admins get one mail a day, "What changed on its own". A quiet day sends nothing. The health check and checks run on these changes too, and a failed one is rolled back. To see more first, make an agent ask before updates or restarts (Guide: Control what the agents may do).

## Details

- An update also waits when the app's settings read the version, or when the app runs an image that is not pinned. A chart app applies nothing by itself. Personal apps restart on their own but nothing else.
- The install that applies by itself is the catalog's app as it is, except its own subdomain, on a fresh name (no earlier installation's data in the way).
- A failed install is not rolled back: the app stays so an agent can diagnose it. A restart whose check fails opens a diagnosis task.
- A rollback by the update rule or of a new build puts the backup back. A rollback of an update an agent applied itself brings back the earlier settings and keeps the data, since the backup may be older than what the old version wrote while the update waited.
- A yes runs exactly the image the version was fixed to when it was asked for; a rollback brings back exactly the image that ran before.
- If a change that applied itself fails, the next one for that app waits for a person. A failed update opens a task for the ops agent and mails the admins.
- The daily mail lists each change with when, what, which agent and task, how it ended and why. Without a mail server or an admin with an address, the change log is the only record.
