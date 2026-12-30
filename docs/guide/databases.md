> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Reach an app's database from outside

See how big each database is and how fast it grows, give a reporting tool, a laptop or another server a login of its own to an app's database, and run one database that several apps share.

A reporting tool such as Metabase, Power BI or Excel, a database program on a laptop, or another server of your company may need to read an app's data. Give each one a login of its own. The cell runs the database (PostgreSQL, MariaDB or MySQL) and keeps it closed until an admin opens it for a client.

## See how big each database is

Admins open Databases, `https://console.cell.example.com/databases`: each database is a drum on the machine it lies on, as large as its room and filled as far as it is full, all to one scale. Its lid shows the app it belongs to. The list under it names the other apps and the tools that have a login. A dashed drum is one whose size the cell does not measure. **Growth** shows the ones growing most. Press one for its engine, size and growth. Or ask Ops in the ask box, for example "which database grows fastest?": it answers with the same numbers, from the cell's own measurements.

Note: the cell reads a PostgreSQL database's size once an hour; growth shows once two days hold a reading. MariaDB and MySQL show their room but no size yet. Agents and scripts use `listDatabases`.

## Give a client a login

1. Open Databases, `https://console.cell.example.com/databases`, and tap the app's database.
2. Under **Tools outside the cell**, press **Give a tool access**. The card of that name on the page has the same button and asks which database.
3. Name it after what connects, such as `power-bi`.
4. By default it only reads. Tick **May change data** to let it write.
5. If it connects from outside the cell's network, tick **From the internet**.
6. Press **Give it a login**. Pick your tool's tab and copy what it shows. Copy the password now: it is never shown again.
7. Press **Done**.

Result: the tool shows under **Tools outside the cell** with its app, what it may do and how it is reached.

Note: a client that connects from the internet makes the database reachable by anyone who has the password. Let it only read where you can, and remove it when it is no longer needed.

## Remove a client

1. On Databases, under **Tools outside the cell**, press **Remove** beside the tool, then **Close it**. Its login is gone at once, and the database closes again with its last client.

## Share one database between apps

Several apps can share one database, such as a shop and its reporting tool.

1. Open Network, `https://console.cell.example.com/in-and-out`, press **Databases and logins**, and under **The cell's own databases** press **New database**.
2. Tap the engine. PostgreSQL is the default; take MariaDB or MySQL only for an app made for them.
3. Tap the size, enter the name and press **Add it**.
4. Name it in the app's manifest: `needs.sharedDatabase: <name>`.

Result: it shows under Apps and in the list, and says "Runs" once it is ready.

## If it does not work

- Databases lists nothing: no company app has a database.
- A personal app is not in the list: its owner opens its database on the app's page, to their own devices only ([Run an app just for yourself](https://get.eigen-platform.com/docs/guide/personal-apps.md)).
- "Access denied" (MariaDB), "Authentication requires secure connection" (MySQL) or "SSL required" (PostgreSQL): the tool connected without encryption. Turn on its SSL or encryption, without checking the certificate.
- `Authentication plugin 'caching_sha2_password' cannot be loaded`: the tool's MySQL driver is older than 8.0. Update it.
- The client cannot connect otherwise: check the address and port it was given, that an internet client has "It connects from the internet", and that your provider's firewall passes the port ([Open a port for an app](https://get.eigen-platform.com/docs/guide/ports.md)); on a hosted cell the host lets it through by itself within a few minutes.
- "Access denied" or "login rejected" for the app's own login or the administrator: the client port takes only client logins. Give a tool access and use its login.
- The client name is refused for MySQL: it takes at most 24 characters there.
- The password is lost: remove the client and add it again.
- **New database** refuses the name: MariaDB and MySQL keep `mysql`, `sys`, `information_schema` and `performance_schema` for themselves. Pick another, such as `mysql-data`.

## Details

- **Doors for devices and tools** on Network draws all that a laptop, another server or a BI tool may use (sign-in, models, mail, databases), each shut or open with how many clients. **Databases and logins** there lists the tools that have a login to a database; a login is given under Databases.
- A database gets more room by itself before it runs full. One that stopped full all the same, such as during a large import, gets its room and starts again by itself, as long as the machines' disks have some left; if they have none, the app's page says so.
- A client name has lowercase letters, digits and dashes, starts with a letter, and has at most 30 characters (24 for MySQL). Its login is `outside_<name>`. It reads everything in the app's database and, with write, adds, changes and deletes rows; it never changes tables, and there are no rights per table.
- The tabs: Power BI and Excel (server as address and port, such as `cell.mesh.internal:3306`; for MariaDB pick the MySQL source); DBeaver and Metabase, a JDBC URL (`jdbc:postgresql://...?sslmode=require`, `jdbc:mariadb://...?sslMode=trust`, `jdbc:mysql://...?sslMode=REQUIRED`); a link for code (`postgresql://<user>:<password>@<address>:<port>/<database>?sslmode=require`, `mysql://...?ssl-mode=REQUIRED`); the command line (`psql`, `mariadb ... --ssl`, `mysql ... --ssl-mode=REQUIRED`).
- Connections are encrypted (TLS) only. Tools must not check the certificate: each database has its own, not signed by the cell's certificate authority.
- The client port takes the clients' logins only. The app's own login and the database's administrator are refused there, so a password from an app's config files does not open the database from outside. Apps inside the cell connect as before.
- The database gets its own port, the first free one from 5432 for PostgreSQL and from 3306 for MariaDB and MySQL, within a minute of its first client. A client in the cell's network connects to `cell.mesh.internal:<port>`, one from the internet to `<cell address>:<port>`. Devices join the cell's network with the Tailscale program pointed at `mesh.cell.example.com` and a cell account in the group `cell-mesh` or `cell-admins`; the console does not manage them.
- Removing a client ends its open connections on MariaDB and MySQL. With the last client the port and the address close. Removing an app removes its clients; one installed again under the name stays closed until an admin opens it. Agents have no tool for clients.
- A shared database: an app that uses it gets the same settings as for a database of its own (for MariaDB and MySQL the scheme `mysql`, port 3306). One owner login for all apps that use it, so they read and write each other's tables. It is backed up, restored and rolled back on its own, not with an app, and updates by itself with the cell's image of its engine. Sizes are 1, 5, 20 or 100 GB; MariaDB and MySQL keep the size you pick. Its name has at most 40 characters. An app that shares it runs where it keeps its data, or waits and says why. An app cannot switch between a database of its own and a shared one, and personal apps and copies cannot share one. It cannot be removed while an app shares it, and removing an app leaves its data alone. Clients from outside reach it like an app's database. Ops in the ask box can also propose one.
