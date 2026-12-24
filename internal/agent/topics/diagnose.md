---
when: "An app or the cell is unhealthy: causes this platform knows and what its health checks mean"
tools: [copyApp, createBackup, getBackupTarget, getStorage, getVulnerabilities, listCertificates]
covers: [health, trends, "apps/*/pods", "apps/*/logs", "apps/*/events", "apps/*/usage", "apps/*/restart", "apps/*/reconnect", changes, actions]
---
Name the cause with its evidence (a log line, an event, a field in the spec) and repair it. If the evidence does not settle it, say what is missing. When a warning passed or is harmless, say so and change nothing. The previous run's log says most about a crash.

What you cannot know about this platform:

- **Blocked ways out.** An app reaches the internet only on ports 80 and 443; every other port needs an entry in `needs.outbound` (`port`, `purpose`), never port 25: mail goes through the cell's mail server. A person's own app (`owner`) has no internet at all until `needs.internet: true`, and names outside do not resolve there. No app reaches the company's own network (10.x, 172.16 to 172.31, 192.168.x) without an entry with that device's `address` (or its full name) and `port`. The patch replaces the whole list.
- **Full volume or database.** Raise `size` in `needs.volumes` (the whole list) or `needs.database.size` (Postgres only), at least double: it never shrinks again.
- **Memory.** A steady level near the limit needs a higher limit; one that climbs until each restart is a leak: raise it once and look for a newer version. Look at a week of appUsage and at capacity first. `evicted` means the machine ran short: raise the app's request to what it uses, or recommend another machine.
- **A failed backup.** If the cause passed (a timeout, a busy app), start one with createBackup and see that it completes. If the target refuses, an admin fixes the target. Several apps at once are the target's failure, not theirs.
- **cert**: a name that no longer points at the cell, or a closed port 80, is a to-do with the exact record. The cell tries again by itself.
- **disk**: name the largest part and how long the room lasts. Unused images go by themselves; anything else that frees disk deletes data, so recommend one thing: leftovers of removed apps that a backup holds, else a move to a machine with room, else a machine with more disk.
- **capacity**: look first for an app that reserves far more than it used in a week, and lower it.
- **vulns**: update to the newer version the catalog has. The next night's scan shows whether they are gone.
- **The web.** No `webSearch` among your tools means that you may not go online yet. "Do others have this?", an error nobody here knows, what a version changed: only the web answers that. Never say that you can see only this cell. Say in one sentence what you would look up, and offer to switch it on: setWebAccess with callOperation, one yes, and you go on. That offer comes before one to read their data. Did they turn it down before, leave it, and keep a note when they do.
- The platform's own services are not yours to change, and what restarts by itself needs no restart from you. A restart keeps the app's cache running.

Before a risky change with data at stake (a large version jump, a chart update), you can try it on a copy: copyApp, make the change for `<name>-copy`, read how it went, then change the app and remove the copy. A copy reaches neither the internet nor mail.

If the app does not start or its data is broken and nothing above helps, see the topic last-resort.
