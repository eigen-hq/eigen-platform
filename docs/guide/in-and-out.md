> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# See who gets in and what leaves

Who can open each app and who did, what your apps and agents send to AI providers, and where apps reach on the internet, in one picture.

Three questions come up in every company, from a customer, an auditor or your own conscience: who can see our data, what do we send to the AI provider, and what talks to the internet. The cell answers all three on one page, from what it records itself.

Before you start: you need the admin or auditor role. Auditors read everything here and change nothing.

## See the picture

Open Network, `https://console.cell.example.com/in-and-out`. It is a tab of **Security and updates** in the sidebar, as **Network**.

The sentence at the top says what wants a look first: an app open to anyone with the link, support staff let in, or a new place on the internet. When nothing does, it says how people get in. The line under it counts who reaches how many apps.

Under **Traffic of your cell** stands the picture:

- On the left the doors, from the most open to the most guarded: **Anyone with the link**, **Devices and programs** that come in through ports, **People from outside** you let in, with support staff, and **Your team** with its assistants. Only a door nobody has to sign in at stands open. A gray door is not used.
- Behind each door the apps it leads to. An app several doors lead to stands behind the most open one. Apps no door leads to, such as a database, stand at the bottom.
- On the right the ways out, the most used first: **The internet**, **AI models**, **Backups and mail** and **Connected services**. A beam is as thick as what went through in 7 days. A place an app never reached before stands first, with an amber ring.

Point at anything, or press an app, and what it is connected to stays lit: who gets to it and where it goes. Press a door, a way out or a logo to open its details.

## Answer a new place on the internet

When an app looked up a place it never reached before, it waits for an admin under **Waits for you** at the top: the app, a line and the place.

1. Read the app and the place.
2. Press **It's expected** when it belongs to the app. It is no longer shown as new.
3. Or press **Look** to see how often and since when, or **Ask**: the agent looks at the app and tells you why it goes there.

## Who can see an app

1. Press **Who opens your apps**, then the app. Around it stands a light for each person who may open it, lit when they did in the last 30 days. Apps open to anyone and apps with ports come first; the rest open under the link to all apps.
2. The line at the top of its sheet shows who comes in, through a sign-in or not, and how far the app goes out. Read **Who can open it**: the groups, or everyone who works here, who was let in from outside, and every person by name. A greyed name has not signed in within 30 days.
3. Read **How it is reached**: its sign-in, and whether it is reached from the internet or only from your company's network. Ports and extra names that skip the sign-in stand below it; press **Show** to list them.
4. To narrow it, press **Change** beside **Who can open it**, tap the groups, or choose someone under **+ Person**, and press **Change it**. It takes effect in a moment; **Undo** takes it back.
5. Below the people stand the other apps that read and write in it as the person signed in to them, and for whom. They are taken away on that app's page ([Let one app use another app's data](https://get.eigen-platform.com/docs/guide/app-uses-app.md)).
6. To change from where it opens, press **Change** beside **How it is reached**: anyone, only people signed in to the cell, or only from your company's network, then **Change it** ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)).

Result: once the change ran, people outside the groups get the cell's page instead of the app at their next sign-in ([Choose who can open an app](https://get.eigen-platform.com/docs/guide/access.md)).

## What goes to the AI provider

1. Press **AI providers**, then a provider.
2. Read what it got this month: tokens in and out, and the cost at your cell's prices. Below, each app, agent, person, key and person's own assistant that used it, and what kind of data that is: for an app, what people put into it; for an agent, what it reads for its tasks.
3. To move an app to another model, press the app and, under **AI models**, tap one of the cell's own models, so nothing leaves, or another provider, then **Move them**.

Result: the app asks the new model once the change ran ([Choose the models an app uses](https://get.eigen-platform.com/docs/guide/app-models.md)).

The cell never reads or keeps what was sent for this page: the kind of data comes from who sent it. The numbers are the platform's own counts.

## Where apps reach on the internet

1. Press **The internet**: each place looked up in the last 7 days is a circle: the bigger, the more often, with a soft orange glow when it is new. Press **Every place, by app** to see them all, per app and per part of the platform, with a light for each day.
2. Press a place to see each day's lookups, since when, and which apps go there. For each app:
   - **It's expected**: it belongs to the app. It is no longer shown as new.
   - **Ask why**: the agent looks at the app and tells you why it goes there.
   - **Close it**: the cell opens or closes the whole internet for an app, not a single place, so it names what else the app loses before you press. **Undo** opens it again, and **Ask for another way** lets the agent look for a way to close only this place.
3. On an app's own sheet the same is **Cut it**, beside **Reaches the internet**, then **Disconnect it**.

## What else leaves, and who else gets in

- In the picture, press backups, mail, warning channels, outside agents and tools, web search or the services that sign in with your accounts to read where it goes, whether it is encrypted and who uses it. Web search for agents is turned on and off under AI ([Let agents look things up on the web](https://get.eigen-platform.com/docs/guide/web-access.md)).
- On its left side, press people's assistants or support staff to read whose they are and until when they get in.
- **Doors for devices and tools** draws each door as open or shut: apps whose ports or extra names let devices in without a sign-in, in amber, and, for admins, the sign-in for outside services, models for tools on laptops, mail programs and database logins. Press a door to open its page. **Databases and logins** lists the cell's own databases, where an admin also adds one, and every tool with a login to a database.

## If it does not work

- "Part of this is missing, because a part of the cell did not answer": the named part, such as the sign-in service, did not answer. The rest of the page is right; press **Try again** in a minute.
- An app shows no places although it uses the internet: it connects by address, without asking for a name, or it was quiet in the last 7 days.
- "Where apps go is recorded from now on": the cell has just started recording.
- A provider says "Country not known": the cell does not know this provider. Ask it where it processes data, and read its data processing terms.

## Details

- Places come from the cell's own name service, which answers every name an app asks for before it connects. A lookup is not a connection, and the page shows nothing of what was sent. Kept 35 days, counted per day, app and name.
- New: looked up for the first time more than a day after the app's first recorded lookup, within the last 7 days.
- Refused: an own app that reaches nothing outside asked for the place, and the cell told it there is none.
- A place a company app looks up on a port its fence holds closed shows as looked up: the cell does not yet record the connections the fence drops.
- Who signed in: the sign-ins of the last 30 days that the cell's sign-in service keeps. An app open to anyone has none.
- AI usage counts from the first of the month in the cell's time zone. A model whose price nobody knows counts at a guess, and its provider says so ([Set budgets for AI](https://get.eigen-platform.com/docs/guide/budget.md)).
- For assistants and scripts: `getBoundary` reads the whole page; `setExpectedHosts` marks places expected; narrowing, from where an app opens and moving models are `setAccess`, `setReach` and `updateApp`.
