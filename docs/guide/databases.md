---
title: "Databases from outside the cell"
summary: "Let a reporting tool, a laptop or another server read an app's database with a login of its own, and keep a database that several apps share."
area: Apps
icon: database
page: /organization
---

Some apps keep their data in a PostgreSQL, MariaDB or MySQL database that the cell runs for them. A reporting tool such as Metabase, Power BI or Excel, a developer with a database program on a laptop, or another server of the company may need to read that data, or write it. This section covers giving them a login, and the databases the cell runs on their own for several apps.

All of it is in one place: `https://console.{{domain}}/organization`, section **Services from outside**. Only admins use it.

## What Services from outside shows

One ledger lists what a laptop, another server or a BI tool may use of the cell. Each row says what it is for, its address, and whether it is Closed or Open with how many clients:

- Sign-in: outside services that sign people in with their cell account, at `auth.{{domain}}`.
- Models: keys for the cell's models, at `models.{{domain}}`.
- Mail: mail programs on laptops and phones, at the cell's mail server.
- Databases: an app's data, at `cell.mesh.internal`.

Everything stays closed until an admin opens it for a client of its own. A row jumps to its section, where clients are added and removed one by one.

## Give a client a database login

Databases of company apps work, whatever their engine: PostgreSQL, MariaDB or MySQL. Personal apps and copies of apps have none to open.

1. In Organization find **Databases from outside** and press **Add a client**. The button shows only when an app has a database.
2. Choose **Database of** (the app; the list names each one's engine), and name the **Client** after what connects, such as `power-bi`, `dbeaver` or `reports`: lowercase letters, digits and dashes, starting with a letter, 30 characters at most, 24 for MySQL (its logins take 32 characters, and the login is `outside_` and the name).
3. Decide what it may do. By default it only reads. Tick "It may change data" to let it write.
4. Decide where it connects from. By default only devices in the cell's own network reach the database. Tick "It connects from the internet" if it comes from outside; the database then also answers on the cell's address while that client exists.
5. Press **Add**. The console shows the password once, with the ways to connect for the engine. Tabs pick the tool; the console picks the likely one from the client's name:
   - Power BI and Excel: the fields their dialogs ask for. Server is the address with the port after a colon, such as `cell.mesh.internal:3306`; then the database, the user name and the password. For MariaDB pick the MySQL database source.
   - DBeaver and Metabase: a JDBC URL with the login in it, to paste as the connection URL: `jdbc:postgresql://...?sslmode=require`, `jdbc:mariadb://...?sslMode=trust` or `jdbc:mysql://...?sslMode=REQUIRED`.
   - Link for code: `postgresql://<user>:<password>@<address>:<port>/<database>?sslmode=require`, and for MariaDB and MySQL `mysql://...?ssl-mode=REQUIRED`. Libraries spell encryption differently; look up how yours requires TLS without checking the certificate.
   - Command line: `psql`, `mariadb ... --ssl` or `mysql ... --ssl-mode=REQUIRED`; it asks for the password.

   If the database opens for its first client, the card says so and fills in the address within a minute. Copy the password at once, then press **Done**. It is never shown again; to get a new one, remove the client and add it again.

The client's login is `outside_<name>`. It reads everything in the app's database, and with write also adds, changes and deletes rows; it never changes tables. Rights per table are not available. Connections are only accepted encrypted (TLS). Tools encrypt without checking the certificate: each database has a certificate of its own that the cell's certificate authority does not sign, and MariaDB makes a new one at each start.

The database gets a port of its own on the cell's address: the first free one from 5432 for PostgreSQL, from 3306 for MariaDB and MySQL. The list in Databases from outside shows each client with its engine's logo, its app, what it may do and where it connects: `cell.mesh.internal:<port>` for a client in the cell's network, or `<cell address>:<port>` for one that connects from the internet.

Devices in the cell's network are the ones that joined it with the usual Tailscale program, pointed at `mesh.{{domain}}`, and signed in with a cell account of the group `cell-mesh` or `cell-admins`. Such a device reaches the cell's services even when the cell's address is private. The console does not manage these devices.

A client that connects from the internet makes the database reachable by anyone who has the password. Keep the password safe, use read only where you can, and remove the client when it is no longer needed. Open ports are also subject to your provider's firewall (see Guide: Ports, calls and the firewall).

## Remove a client

In the list press **Remove** on the client's row and confirm. The login is gone at once; on MariaDB and MySQL its open connections end too. The database closes with its last client: the port, the rule and the address close too. Removing an app removes its clients; an app installed again under the name opens only when an admin says so. An admin who must close everything a former contractor used removes their clients one by one.

Keys and clients are for admins only. An agent has no tool for them.

## A database of the cell on its own

Several apps can share one database: a shop and its reporting tool, a form tool and a dashboard. Instead of one database per app, the cell runs a database on its own.

1. Under **Databases of the cell** press **New database**.
2. Pick the **Engine**. PostgreSQL is the default: most apps and BI tools speak it, and it can grow later. MariaDB is for an app made for MySQL that also runs on MariaDB, such as BookStack. MySQL is for an app that needs MySQL itself.
3. Enter the **Name** (lowercase letters, digits and dashes, at most 40 characters) and the **Size**: 1 GB, 5 GB, 20 GB or 100 GB. MariaDB and MySQL keep the size you pick, so leave room. Press **Add database**.
4. It shows as an app and as a row in the list, with its engine, once it is ready ("Runs"). Its page is under Apps like any app.
5. An app uses it by naming it in its manifest: `needs.sharedDatabase: <name>`. The app then waits until the database is ready and gets the same database settings as for a database of its own (for MariaDB and MySQL the scheme `mysql`, port 3306).

Facts that matter:

- The database has one owner login that all the apps share, so tables one app makes can be read and written by the others.
- Its data is backed up, restored and rolled back with the database, not with an app that shares it. An app's rollback does not undo what it wrote.
- It updates by itself with the cell's image of its engine. A MariaDB or MySQL is backed up as a dump in its backups, as an app's own.
- An app that shares it runs where the database keeps its data (same site, trusted machines for sensitive data), else it waits and says why.
- An app does not switch between a database of its own and a shared one. A database on its own does not turn into an app. Remove and reinstall to change either.
- A personal app or a copy of an app cannot share a database.
- Removing a database is refused while an app still shares it. Removing an app that shares it leaves the database's data alone.
- Clients from outside reach it like they reach an app's database, as above.

You can also ask Ops in the ask box for a database. It goes through the usual change and approval.

## What can go wrong

- No Add a client button: no company app has a database.
- New database refuses the name: MariaDB and MySQL keep schemas named `mysql`, `sys`, `information_schema` and `performance_schema` for themselves. Pick another name, such as `mysql-data`.
- The client name is refused for MySQL: it takes at most 24 characters there.
- The tool says "Access denied" (MariaDB), "Authentication requires secure connection" (MySQL) or "pg_hba.conf rejects connection ... no encryption" (PostgreSQL): it connected without encryption. Turn on its SSL or encryption, without checking the certificate.
- The tool says "Authentication plugin 'caching_sha2_password' cannot be loaded": its MySQL driver is older than 8.0 and does not know MySQL 9's login. Update the tool's MySQL driver.
- The client cannot connect otherwise: check the address and port in the list, that an internet client was ticked "It connects from the internet", and that your provider's firewall passes the port.
- The password is lost: remove the client and add it again.
- The database is "Starting": it shows Runs once the cell has made it ready.
