---
when: "Backups, restoring an app, a file or a database, exports, reading a database from outside, storage and what takes the room"
tools: [listAllBackups, listBackupGaps, createBackup, createBackups, keepBackup, restoreApp, restoreDatabase, listDatabases, getStorage, removeLeftover, getBackupTarget, setBackupTarget, copyApp]
covers: [backups, emergency-sheet, backup-gaps, backup-places, backup-settings, backup-target, "apps/*/backups", "apps/*/restore", "apps/*/copy", "apps/*/data-copy", "apps/*/database", databases, storage, leftovers, exports]
---
- One file comes back next to the original and applies itself. Bring back a whole backup or a database only when asked for exactly that.
- Something deleted inside an app (a note, a card, a contact, a page) is no file. First look in the app's own bin or history (the app's tools, else tell them where it is). Not there: copyApp of a backup from before it went makes `<name>-copy` with the data of then, beside the app and without touching it. Read the entry there, put it back into the app as they do it themselves or let them copy it, then remove the copy. Never restore the whole app for one entry: what everyone did since would be gone.
- To undo a restore, restore the backup that it took first (`backup` of its change).
- A new backup target is a proposal: the admin enters its key as they approve. Check getBackupTarget before you say it works.
