> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Repair an app's files or database directly

When an app does not start or its data is broken, let Ops read and repair its files and its database directly, step by step, each one approved by you.

Ops normally works inside an app through the app itself: its own tools, its command line and its settings. That way the app does what it always does with a change: it checks it, it tells the people concerned, it keeps its own rights. Sometimes that way is closed. The app does not start after an update because a config file is broken, or an update stopped halfway and left a table without a column. Then Ops may reach the app's files and its database directly, as the last resort.

Direct access skips the app's own sign-in and rights. So every step waits for you, also one that only reads, and the change log keeps it as direct access.

## Let Ops repair an app that does not start

1. Ask Ops in the ask box on the app's page, for example "Nextcloud does not start since the update. Find out why and repair it."
2. Ops first looks at what the app shows: its state, its log, its events and its changes. When the app's own ways cannot help, it asks to read what it needs, such as the config file the log names.
3. Approve the read in Changes, `https://console.cell.example.com/changes`. It shows the file or the query, and why Ops cannot do it through the app. A read changes nothing and runs at once.
4. Ops answers with the cause and the broken line, and proposes the repair: the old text and the new text for a file, or the SQL for the database.
5. Approve the repair. The platform backs the app up first, makes the change, starts a crashed container again, and checks that the app is healthy.

Result: the app runs again, and Ops answers with what it changed. If the app is still not healthy after the repair, the platform puts the backup from before it back, and Ops tells you what it saw.

## Find out why an app shows no data

Ask Ops, for example "Why is the wiki empty?". If the app's own tools cannot tell, Ops asks to read its database with one query, such as how many pages the wiki holds. Approve the read; Ops answers from what it returned.

## Good to know

- Only an admin approves direct access: it reaches all the app's data, whoever it belongs to. A manager or the owner of a personal app cannot approve it.
- A read only reads: the platform mounts the app's volume read-only, or has the database run the one statement read-only, whatever the query says. In MariaDB and MySQL a read is a query: it starts with SELECT, SHOW, DESCRIBE, EXPLAIN or WITH.
- What Ops reads reaches the model provider, as everything Ops reads does. Passwords and keys in it are withheld (`<withheld>`), and an edit never puts that text back: Ops replaces only the lines around a secret.
- It works when the app does not run: the platform reads and writes from a pod of its own next to the app, and reaches a MariaDB or MySQL database itself.
- Not for normal work. To delete a ticket or add a person, Ops uses the app itself.

## If it does not work

- "is on none of the app's volumes": the path is part of the app's image, not its data. A restart restores the image as it was.
- "the text of edit ... occurs ... times in the file, not once": the file changed since Ops read it, or the text is not unique. Ask Ops to read it again.
- The pod for reading did not start: the app's volume is held on a machine that is down. See [Add a machine](https://get.eigen-platform.com/docs/guide/machines.md).
- The backup before a repair failed: nothing changed. Read why under Backups on the app's page.
- "It would change the database, and a read only reads": Ops sent a change as a read. Nothing changed; Ops sends it again as a repair, which you approve.
- An app that shares its database with other apps cannot be reached with SQL here: a repair there would take every app on it back. Ask Ops to run it on the database's own app.

## Details

- Agents and scripts use `listAppFiles`, `readAppFile`, `editAppFile` and `runAppSql`. Each records a change of action `direct` that waits for an admin; `getChange` holds what it read in `output`, at most 32 KiB.
- A path is as the app's containers see it, on one of its volumes. An edit replaces texts that occur exactly once, in a file of at most 100 KiB.
- SQL runs as the app's own database login, never as the database's superuser, in the database's own dialect: PostgreSQL, MariaDB or MySQL.
- On PostgreSQL a repair runs in one transaction: one that fails takes all its statements back. MariaDB and MySQL take back the rows a failing repair changed, but keep a change to a table's structure at once, so Ops sends each such change as a repair of its own. The backup from before holds the rest.
