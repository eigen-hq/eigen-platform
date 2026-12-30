> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Run an app just for yourself

Run an app only you use, with no approval, and make it a company app once others need it.

A personal app is an app only you use: your own feed reader, a notes app, or a tool you want to try. Nobody else can open it, nobody approves it, and it goes away by itself when you stop using it.

Before you start: everyone who works here may start personal apps once the cell has a second domain for them; until then only admins. An admin changes that on the Apps page behind **People's own apps** (**Everyone may start own apps**). The app must work behind the cell's sign-in: an app with its own sign-in needs to be a company app.

## Start a personal app

1. Start a deploy as in [Bring your own app](https://get.eigen-platform.com/docs/guide/own-apps.md).
2. When it asks who it is for, choose **Just me**.
3. Press **Install it for me**.

Result: it installs at once. Its page says "Personal app of" with your name and the date it goes away, and only you can open it.

Warning: a personal app has no backups. Removing it, or letting it expire, deletes its data.

## Start one through your assistant

You need no admin and no console to start one: ask your assistant to put your tool on the cell. It starts it as an app just for you.

It has the internet and the company's AI models from the start. When it wants to reach more, such as a device in the office, tell your assistant what to answer, or answer yourself under **Your own apps** in the console (also in Settings, at https://console.cell.example.com/own):

1. Read what it wants to reach, such as the printer in the office.
2. Press **Yes** when you know why it needs it, or **No** to install it without. To allow only part, turn off the rest first.

Result: it installs within a few minutes and shows under Running for you, with what it reaches and **Open**.

**Your own apps** also shows each start on its way under Running for you, with **Cancel start**. One that needs a value only you know, such as another service's API key, asks for it there: enter it and press **Save it**; nobody reads it back. Each app stands in a room of glass, with a line of light to what it may reach. One that does not run has **Restart**. A start that failed in the last week stands under **Did not start** with what failed, why and what to do, and **Start it again** when it can run again from its source.

## It runs in a sandbox

Your own apps run in a sandbox, a wall around each app. Nobody has to read the code of a tool an AI wrote for you first: whatever is wrong with it cannot reach the cell's machines or anyone else's app. You notice nothing of it. The image of every app, also a company app's, is built inside the same wall.

A few programs need something of the machine that the sandbox does not give, such as their own network device or a disk they mount. Such an app says so on its page and on its deploy, and the way out is to run it as a company app (below), which an admin decides.

## Let it reach the internet

Your own app reaches websites and services on the internet from the start, but no other app and nothing in your company's network.

- To start it without, switch **Internet** off in the deploy's setup.
- Once it gets a copy of company data, its internet closes. A new version that wants it then asks you first.
- While it is closed and the app looks for a server, its page says which one. Press **Allow the internet**, or **Not now**.
- At any time, on the app's page, under **Protection**, press **Internet** and switch **The internet** to Open or Closed.

Note: while it is open, the app can send what you put into it to any server. Close it for a tool you do not trust with its data.

Its own database, cache, bucket and folders need no question: they belong to the app alone. Turn them on in its setup, below.

## Give it what the cell has

Press **Settings** at the top of the app's page. It turns on what your app needs from the cell:

- Its own, as much as you like: a database, a cache, a bucket and folders. They are made for this app, only it reads them, and they go when it goes.
- Shared, within your limit: the company's **AI models**. Each person's own apps may spend 5 a month in the budget's currency, unless an admin sets another amount, and the app's page shows what is used. At 0 the models are closed to them, and the switch says so.
- Not for an own app: a login to a company database or another app's data, dictation and reading aloud, writing to the company's knowledge, calls, people's mailboxes and sending mail. An app that needs one of these becomes a company app.

## Keep it, or let it go

A personal app you have not opened for 14 days is removed with its data. On day 10 you get a mail saying when. To keep the app, just open it; there is no Keep button. To remove it earlier, press **Remove and delete** under **When you no longer need it** on its page, or on **Your own apps** press **Remove** under it and confirm. It goes at once, with its data.

## Work on a copy of company data

To try your app on real data, give it a copy of a company database. Your app works on the copy; the company's data stays as it is.

1. On the app's page, under **How it is built**, press **Files**, on a phone **Storage**, then **Data from another app**.
2. Find the database, such as the shop's or the CRM's. Each shows its size and the time of the backup the copy comes from.
3. Press **Ask an admin** on its row.

Result: an admin reads whose app gets which data and says yes or no under Changes. After a yes, the copy replaces what your app's database holds, which takes a few minutes for a large one. The page then says which data it holds. Only you open the app, and the copy goes when the app goes.

Good to know: the copy is of the last backup, not of this minute. It comes as PostgreSQL, so your app needs a PostgreSQL database or none.

## Open its database on your laptop

When your app has a database, you can look into its data with a program on your own laptop, such as DBeaver, TablePlus or Excel.

1. On the app's page, under **How it is built**, press the database, then **Open to a program**.
2. Name the program, such as `dbeaver`, and pick **May change data** only if it should write.
3. Press **Open**. Pick your program's tab and copy what it shows. Copy the password now: it is never shown again.

Result: the program connects at `cell.mesh.internal` from your devices in the cell's network. No one else's device reaches it, and it never answers on the internet. Press **Close** on its row to take its login away.

Before you start: your laptop joins the cell's network with the Tailscale app, signed in at `mesh.cell.example.com` with your cell account.

## Make it a company app

When a personal app turns out to be useful for everyone, an admin opens its page and presses **Make it a company app**, looks at what it would get, and installs it. It then runs under its own address, with backups, groups and the rest. The company app starts empty: data is not carried over, so export what matters first. The personal app keeps running until its owner removes it or it expires.

## Good to know

- You change your own personal app without approval: restart it, change its setup, **Give it more room**, or **Update from source**. Each applies at once.
- An own app takes at most 10 GB for each volume and for its database, 30 GB together, and 8 GB of memory. A larger size in its manifest is cut to that, and its change says so.
- With the internet turned on, it reaches websites and services on ports 80 and 443. Other ports it names, such as 993 to read a mailbox, are asked for in the same way.
- Only you open its database to a program, and only to your own devices: not an admin, and not the internet.

## See and end people's own apps (admins)

Admins see every person's own apps on the Apps page, under **People's own apps**: whose each one is, what it reaches past its own walls, and what each person's own apps spent on AI this month.

1. Open **Apps**, then press **People's own apps**.
2. Press **End** beside an app, then confirm.

Result: the app stops and its data goes with it. Own apps keep no backups.

The switch at the top says who may start own apps. It turns on for everyone only once the cell has a second domain for them (`CELL_APPS_DOMAIN`, see installation), so an own app never shares the console's cookies.

## If it does not work

- "Only admins start own apps in this cell": ask an admin to let everyone, or to start it for you.
- Your assistant says the app waits for you: it wants to reach something outside its walls, or a value only you know. Open **Your own apps** and answer there.
- A start on its way says an admin decides: a check found a malicious package in it, or the packer asks something only an admin answers. Wait for them, or press **Cancel start**.
- The app vanished: it expired. A new deploy of the same source makes it again, with fresh data.
- A change waits: it asked for outbound port 25, every port, or a device in the company's own network. An admin decides it under Changes, `https://console.cell.example.com/changes`.
- "The app needs something of the machine that own apps do not get": it cannot run in the sandbox. On the failed deploy, an admin presses **Make it a company app**; a company app runs outside the sandbox.
- "The app needs more memory than it may take": ask Ops from the app's page to give it more, or choose a smaller setting in the app.
- The app cannot load something from the internet, or its log says "not found" or "no such host": the internet is closed for it. Turn it on under **Protection**, **Internet**, on its page.
- "No machine has room for it": the copy is as large as the company database. Ask an admin to free disk or add one.
- Its AI answers stop: your own apps used up this month's limit, or no admin has set one. The app's page says which; an admin changes it on AI, `https://console.cell.example.com/ai`, under **Each one's limit ›**.
- The name is taken: pick another name when you start it.
- "the most one person runs": you have five own apps. Remove one on **Your own apps** first.
- The app stops and starts again, or its log says it was killed: it took more memory or disk than an own app may. Ask Ops from the app's page, or make it a company app.
- **Make it a company app** fails: the personal app runs an image by a tag that may have moved. Update it from its image first.

## Details

- Only its owner opens it, through the cell's sign-in. The access list on its page reads "its owner only".
- The owner's own change counts as the decision: no admin approves its install, update, restart or settings change. An admin can still reject a change that is waiting. If it follows its repository's new releases or commits, those updates apply by themselves too. Only the owner can run its deploy again.
- It has no ports, no extra names, no access groups, no tools offered to the cell's agents, no second copy of its data, no chart (Helm) source, and sends no mail as the company ("Sends no mail").
- The cell takes no snapshot before a change. A rollback puts the earlier settings back, not the data.
- The internet is one switch, not a list of websites: the cell can hold back addresses, but not names. While it is off, the app cannot even look up a name outside the cell. You can also approve what an agent proposes for your own app.
- Outbound TCP 25 and "every port" wait for an admin, since spam from one app puts the whole cell's address on block lists. A device in the company's network (a NAS, a printer, the office directory) waits for an admin too.
- A credential the owner enters is theirs. The cell never gives a personal app a credential it holds itself.
- The 14 days count from the later of its creation and the owner's last sign-in to it. The sign-in lasts 24 hours, so every day of use counts. The cell checks at least every 6 hours, and a failed lookup of sign-ins never removes anything. The mail on day 10 needs a mail server and an address for the owner. The page shows "it goes away after" a date "unless opened".
- An admin can remove someone else's personal app. It goes at once, with its data, and no backup restores it.
- **Make it a company app** takes the tested image and manifest without the owner and prepares a deploy for the company. An admin approves its install, since it is a new image. The personal app must run every image by its digest.
