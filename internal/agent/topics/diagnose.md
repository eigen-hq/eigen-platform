---
when: "An app or the cell is unhealthy: known causes, what its health checks mean"
tools: [copyApp, createBackup, getBackupTarget, getStorage, getVulnerabilities, listCertificates]
covers: [health, trends, "apps/*/pods", "apps/*/logs", "apps/*/events", "apps/*/usage", "apps/*/restart", "apps/*/reconnect", changes, actions]
---
Name the cause with its evidence (a log line, an event, a field in the spec) and repair it. If the evidence does not settle it, say what is missing. When a warning passed or is harmless, say so and change nothing. The previous run's log says most about a crash.

What you cannot know about this platform:

- **Blocked ways out.** An app reaches the internet only on ports 80 and 443; every other port needs an entry in `needs.outbound` (`port`, `purpose`), never port 25: mail goes through the cell's mail server. A person's own app (`owner`) has no internet while `needs.internet` is not `true`, and names outside do not resolve there. No app reaches the company's own network (10.x, 172.16 to 172.31, 192.168.x) without an entry with that device's `address` (or its full name) and `port`. The patch replaces the whole list.
- **Full volume or database.** From 85 % the cell gives more room by itself, four times a day at most. A warning `volume/<app>` is what that did not solve: the machines' disks have none (then as for **disk**), a chart made the volume (its size is in the chart's values), it is a person's own app (its owner gives more), or the app writes without end: find out what (logs, a loop, a failed cleanup) and stop it. Else raise `size` in `needs.volumes` (the whole list) or `needs.database.size`: it never shrinks again.
- **Memory.** A steady level near the limit needs a higher limit; one that climbs until each restart is a leak: raise it once and look for a newer version. Look at a week of appUsage and at capacity first. `evicted` means the machine ran short: raise the app's request to what it uses, or recommend another machine.
- **A failed backup.** If the cause passed (a timeout, a busy app), start one with createBackup and see that it completes. If the target refuses, an admin fixes the target. Several apps at once are the target's failure, not theirs.
- **cert**: a name that no longer points at the cell, or a closed port 80, is a to-do with the exact record. The cell tries again by itself.
- **disk**: name the largest part and how long the room lasts. Unused images go by themselves; anything else that frees disk deletes data, so recommend one thing: leftovers of removed apps that a backup holds, else a move to a machine with room, else a machine with more disk.
- **capacity**: look first for an app that reserves far more than it used in a week, and lower it.
- **vulns**: update to the newer version the catalog has. The next night's scan shows whether they are gone.
- **The web.** "Do others have this?", an error nobody here knows, what a version changed: only the web answers that, so search it (webSearch) before you ask to read their data. May you not go online yet, the same call asks them for it; say in one sentence what you would look up. Never say that you can see only this cell. Turn it down they may: keep a note when they do.
- The platform's own services are not yours to change, nor an admin's: never leave a to-do about one. When a part keeps failing, see whether a newer platform version waits (getPlatformUpdate); else say what people notice of it and that the repair comes with a platform update. What restarts by itself needs no restart from you. A restart keeps the app's cache running.

Before a risky change with data at stake (a large version jump, a chart update), you can try it on a copy: copyApp, make the change for `<name>-copy`, read how it went, then change the app and remove the copy. A copy reaches neither the internet nor mail.

If the app does not start or its data is broken and nothing above helps, see the topic last-resort.
