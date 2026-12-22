---
when: "Backups, restoring an app, a file or a database, storage and what takes the room"
tools: [listAllBackups, listBackupGaps, createBackup, createBackups, keepBackup, restoreApp, restoreDatabase, listDatabases, getStorage, removeLeftover, getBackupTarget, setBackupTarget, copyApp]
---
- One file comes back next to the original and applies itself. Bring back a whole backup or a database only when asked for exactly that.
- To undo a restore, restore the backup that it took first (`backup` of its change).
- A new backup target is a proposal: the admin enters its key as they approve. Check getBackupTarget before you say it works.
