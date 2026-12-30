> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Install an app

Install an app from the catalog with one click, or ask an agent to find and install one.

An app is a program your people use, such as a file share, a task board or a place for passwords. Install it from the catalog, and the cell runs it for you.

Every app gets its own address, `<name>.cell.example.com`, the cell's sign-in so nobody makes a second account, nightly backups when it keeps data, and what else it needs, such as a database. The cell checks that it answers and restarts it when it hangs.

Before you start: you need an admin role.

## Install from the catalog

1. Open the catalog, `https://console.cell.example.com/catalog`, or press **New app** on Apps. It holds the apps we picked and tested. Say at the top what you need, such as "plan our projects", and it finds the apps for it. Or look through the shelf: each app says what it is for and how much room it takes.
2. Press an app to see what comes with it: who may open it, its address, its database and files with their sizes, and the copy every night. When an app you have does the same job, it names it ([See what your apps do](https://get.eigen-platform.com/docs/guide/app-map.md)). Not in there? Ask the agent.
3. Press **Install**. Your click is the approval: the install starts at once.

Result: the card shows "Being set up", then **Open**. Within a few minutes the app is among Your apps with its address.

## When an app has no room

Before you press anything, the app says whether your machines have room for it. Any app can run in your cell, also a big one; it may need one more machine. When it has no room, its sheet says how much memory or disk it needs and how much is free. Then you choose:

- **Add a machine** is what I recommend. Where your host sells machines, you see the size and the price first, and it costs nothing before you confirm there. Otherwise any server of your own joins ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)).
- **Install it once there is room** notes the app. It starts by itself as soon as a machine has room for it, also when you added the machine later or removed another app. Until then the catalog says "Waits for room". **Go without it** takes it back.
- Where pausing an app you have would free enough, the sheet names that too. A paused app keeps its data.
- An app that sends mail brings the cell's own mail server with it, which runs on the first machine only. If that one is full, another machine does not help: the sheet then recommends what frees memory there. An app that also works without mail installs anyway and sends once there is room.

What runs already stays as it is: no app is stopped for a new one without you.

## Ask an agent to install

Press the agent in the bottom right corner of the console and write what you need, for example "install something for our passwords" or "we need a tool for tasks". The agent looks in the catalog first, and a catalog app installs by itself. The change log shows it, and removing the app is its undo. For anything else the agent proposes the app's official image or repository: approve it in the task, and it goes on as in [Bring your own app](https://get.eigen-platform.com/docs/guide/own-apps.md).

## Sign in to the new app as its admin

The cell takes over the way the app hands its first admin in. The app's page tells admins, and the owner of a personal app, how to sign in.

1. Open the app's page from Apps. While its setup is not done, how to sign in shows at the top. Later, press **Sign in as its admin** under **How one gets in**.
2. Press **Show** to read the value it names, or **Copy** to copy it.
3. Open the app and sign in. If the page names the app's well-known default password, change it in the app at once.

## Get back in when the admin password is lost

1. Open the app's page from Apps and press **Sign in as its admin** under **How one gets in**.
2. Press **Make a new one** and confirm. The new password shows there in a moment; the old one stops working. Everyone who used the old one needs the new one.
3. Press **Copy**, open the app and sign in with the login it names.

If it says **Ask the agent** instead, nobody told the cell yet how this app sets a new password. Press it: the agent looks it up in the app's own documentation and proposes it, you approve it, and **Make a new one** is there from then on.

## Read an app's page

Press an app on Apps, `https://console.cell.example.com/apps`. Its page says first how it is, then what waits for you about it. Below:

- A bar with what people come for: **Open**, **Give access**, **Restore something**, **Log**, **Settings** and **Restart**. While it is paused, **Start** stands there.
- **Version**: what it runs, the way back to the one before, and what happens with new ones. An app you build has **Get the newest from its source** there.
- **Something wrong with** the app? Say it the way you noticed it, and the agent looks.
- **People** (who uses it, who may) and **Backup and data**.
- Everything one looks up or sets now and then, each with how it stands: **How one gets in** draws the way from the person to the app, **Protection** its layers, and **How it is set up** the rest. Right under the buttons, **How it is built** draws the app as it is: the machine, its files and its database to one scale and as full as they are, its part of the disk, the second copy and the backups, who uses it and what it talks to. Press a part to see it or change it.
- **When you no longer need it**: pause or remove it.
- **Show for technicians** at the end: each container with its memory and its log, and what the cell knows of it.

Managers, auditors and viewers see the same page with what their role may read, and no buttons they cannot use.

## Name what an app is for

Apps and catalog cards show what an app is for above the product's name, such as "Passwords" above Vaultwarden. The catalog gives each app a short word. For your own app, or to use your company's word:

1. Open the app's page and press **What people call it** under **How it is set up**. Admins only.
2. Type one or two words and press **Save**. Leave it empty and press **Take the name back** to return to what its jobs say.

Result: the apps page shows your word above the product's name. It is a label: the app is not touched.

The names from the catalog come in German and English: whoever reads German sees "Passwörter", whoever reads English "Passwords". A name you choose is the same for everyone. If it should differ by language, tell an agent: "Call it Vault, and Tresor in German".

If your company gave the app a title of its own, such as "Safe" instead of Vaultwarden, that title stands first everywhere: on the tiles your people press, on Start and on the apps page, with the word for its use below.

## Pause an app nobody needs right now

An app nobody uses for a while, such as a survey tool between two surveys, still takes memory. Pause it, and start it again when you need it: it keeps all its data and settings. Admins only.

1. Open the app's page from Apps, or find it on Apps under **Use** among the apps hardly anyone uses.
2. Under **When you no longer need it**, press **Pause**. The page says what pausing does and how much memory it frees.
3. Press **Yes, pause**. Your click approves it as a change: the cell backs the app up first, then stops it.

Result: Apps shows it in grey as "Paused", at the end of the list, with who paused it and when. Nobody can open it meanwhile, its tools leave people's assistants, and the cell does not back it up again: the backup it took before the pause holds all of its data.

To start it again, press **Start** on its page, or next to it under **Use**. It is back within a minute or two, checked as after an update. If it does not come up, it stays paused and the change says why.

- While an app is paused, the cell answers "start it first" to an update, a restart or restoring a backup. You can still remove it.
- An agent pauses an app at once when you ask it to. When it suggests one itself, for example because memory runs low, the pause waits for your approval under Changes.
- A person's own app, a copy and a database on its own cannot be paused.

## Finish the app's setup

An app that makes its first visitor its admin, or ships a default password, waits for its setup. Until then only the cell's admins can open it and use its tools in their assistants, and its extra addresses and ports stay closed, so nobody else can claim it. Reinstalled over the data it kept, the same app stays set up; another app under the name waits for its own setup.

1. On the app's page, under "Finish setting up", open the app.
2. Become its admin in the app.
3. Press **Setup done**.

Result: everyone the app's access names can open it ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)). Your click approves it as a change in the change log.

## Enter an app's keys

Some apps use keys of other services, such as a stock photo service's API key. You keep them in the console, not in each app.

1. Open the app's page from Apps, and under **How it is set up** press **Keys**. It lists each key the app reads, what it is for, and whether it is set.
2. Press **Enter key**, or **Replace** for one that is set, paste the key and press **Save**.

Result: the app restarts with it within a minute. The key goes straight into the cell: no page and no agent reads it back. To stop using an optional key, press **Replace**, then **Take it away**.

## Good to know

- Some of what an app uses is optional: mail, a relay for calls, a key. On a cell that cannot give it yet, such as one without a mail server of its own, the app runs without it. Its page says what it runs without, in words, and not as a fault. Once the cell has it, the app gets it by itself, with no reinstall. Mail is in [Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md).
- How people sign in to an app is set when you install it. **Settings**, at the top of its page, shows it but does not change it: to change it, remove the app and install it again.
- To give a running app another password, key or access, press **Settings** at the top of its page, then **Change** beside **Settings and secrets**, then **Add a secret**, and enter its name and value. **Make it a secret** beside a setting hides one that is there; it keeps its value until you enter a new one. A setting can be read by everyone who sees the setup, a secret by nobody.
- An app named like an earlier app that left data behind takes that data over. The change says so and counts as high risk, so look at it before you accept it.

## If it does not work

- The card says what failed: read it and press **Try again**.
- The address is taken: another app or deploy already uses the catalog app's name or address. Remove or rename that one first.
- None of your machines can run the app: read the message and ask the agent in the ask box what it needs. Machines are in [Add a machine](https://get.eigen-platform.com/docs/guide/machines.md).
- The app's page says why it could not get a sign-in value, such as a file that is not there or a setup command that failed: press **Ask the agent**.
- A new admin password could not be set: the one under **Sign-in** stays. Read what the app said and press **Make a new one** again, or ask the agent.
- The password under **Sign-in** does not work after you restored the database to an earlier minute, or in a copy of an app whose admin password you made new: press **Make a new one** there. After you restore a whole backup, **Sign-in** shows the password of that time, and it works.

## Details

- What the cell gives an app: a certificate for its address that the cell keeps renewing; the cell's sign-in in front of it, or the app's own sign-in that takes the cell's accounts; a backup before every update; a database, a cache, a bucket for uploads, mail sent with a login of its own, the cell's models and a shared server for calls, as it needs them. The cell makes these and fills in the app's settings.
- A fence: an app reaches its own space in the cell, the internet on ports 80 and 443 and the few other ports it names, and the other services of the cell only if it asked for them. A broken or taken-over app cannot reach the rest of the cell. An update that breaks the app is rolled back.
- Only admins install, change and remove apps. Viewers and managers see an app's state; the inside of an app (containers, logs, events) is for admins. Every change of an app is kept in the change log ([Decide what waits for you](https://get.eigen-platform.com/docs/guide/changes.md)).
- An agent installs a catalog app by itself only when an admin asked for it, choosing at most its address. The daily summary mail to the admins lists it. It does not install by itself when an earlier app of that name left data behind: then it waits for an admin.
- Your own assistant ([Connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md)) can start a deploy the same way. A company app still waits for an admin in the console. A password or key the app needs is only ever entered by a person in the console.
- How an app hands over its first admin: your cell account, where the cell's admins are the app's admins (Paperless-ngx, Forgejo) or the app has no admin of its own; a login with a password the cell made at install (Nextcloud); a token or password the app printed as it started, wrote to a file, or its installer stored, which the cell reads and keeps, also after a restart; the app's own setup, where the first person who opens it becomes its admin; or the app's well-known default password. A password you made new later takes the place of all these. Each value is hidden until you press **Show**, and the app's own words about it are one press deeper. The cell's agents and assistants never get these values; they give you a link where only you read them.
- An app you bring yourself shows as a card on Apps while it is set up. One that failed in the last day stays there so you can read why.
