> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Restore a database to a minute

Put only an app's database back to the minute before a mistake. Its files stay.

When a mistake hit an app's PostgreSQL database at a known time, such as orders deleted at 14:05, restore only its database to the minute before. The app's files stay as they are.

Before you start: you need an admin role. It works with PostgreSQL only. MariaDB and MySQL come back only as a whole backup ([Restore data from a backup](https://get.eigen-platform.com/docs/guide/restore.md)).

## Go back to the minute

1. Open Databases, `https://console.cell.example.com/databases`, and pick the app's database under **Restore**, or press it in the picture.
2. Under **Back to**, drag the line to the minute before the mistake, or press a moment such as **An hour ago**; **A day**, **A week** and **All** say how far back the line reaches, and **The exact minute** takes it typed. A minute the database does not reach is refused, and the page says what it reaches.
3. Press **Restore**, read what it means, and press **Restore** again. That is your approval, so it starts at once.
4. Wait. The cell takes a safety backup, stops the app, rebuilds its database from the base backup, replays every change up to that minute and starts the app.

Result: the database is as it was when that minute began. What was written to it after that is gone from the app; the safety backup holds it, and undoing the change restores it.

Tip: or ask Ops in the ask box, for example "someone deleted the orders in the shop at 14:05, restore its database to 14:04". Ops checks that the database reaches that minute and restores it, since you asked for it. The change names the minute and the base backup it starts from.

## How far back it goes

A database reaches back to the oldest base backup in its archive, which the cell keeps as long as its backups. Each restore starts a new archive, whose first base backup comes with the app's next backup: until then the minutes after the restore cannot be reached, while those before it still can. The same holds after a time when the backup target did not answer and the database stopped collecting changes for it ([How backups keep your data safe](https://get.eigen-platform.com/docs/guide/how-backups.md)).

## If it does not work

- A minute is refused for a database: it lies outside what the database reaches, and the answer names what it does reach. Pick a minute inside, or restore a whole backup. Right after a restore, back the app up once to reach the minutes from then on.
- A minute after which the database wrote nothing more works too: the database comes back as it was then. If a restore to a minute does fail at the database step, the cell gives up after 3 tries, within minutes, and puts the safety backup back, as for any failed restore: choose an earlier minute, or restore a whole backup.

## Details

- A restore to a minute runs the same steps, with the database alone: it starts from the newest base backup that ended before the minute and replays the database's archive up to the minute. Agents and scripts use `restoreDatabase` with the minute; `listDatabases` gives, per database, the stretches it reaches.
