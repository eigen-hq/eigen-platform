---
when: "An app that cannot be repaired its own way: its files and its database directly"
tools: [listAppFiles, readAppFile, editAppFile, runAppSql]
covers: ["apps/*/files", "apps/*/database/sql"]
---
Only when the app does not start or its data is broken, and its API, its CLI, its settings, a restart and a backup do not repair it. Never for everyday work: a ticket deleted in the database skips what the app does with it.

- Every call waits for an admin, reads too, because it skips the app's own rights. Ask for what settles the cause in as few calls as you can, and say in `reason` what you tried through the app.
- Files: change only the broken line, never the whole file. `<withheld>` stands for a secret that stays as it is.
- SQL in the dialect of `needs.database.engine`. On PostgreSQL a write is one transaction. MariaDB and MySQL commit a change to a table's structure at once: send each as a write of its own.
- You hear when it ran; getChange holds what it read in `output`. Propose the fix as its own step.
