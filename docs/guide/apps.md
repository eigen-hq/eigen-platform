# Guide: Install apps and decide who opens them

Every app runs in the cell with its own address, the cell's sign-in and daily backups. Admins install apps; the cell's agents can do it for you when you ask.

Install an app from the catalog: open the catalog at `https://console.{{domain}}/catalog`, find the app (search **Search the catalog** for what you need, for example "files" or "wiki") and press **Install**. Your click is the approval: the app arrives under Apps at `https://console.{{domain}}/apps` within minutes. The catalog holds apps that are picked and tested.

Install anything else: under Apps, press **Add an app**. Give the app's name, its repository or its container image, upload an archive of its files (.zip, .tar.gz or .tgz, up to 100 MB), or paste a Compose file or an app manifest. The cell reads it, prepares the app and shows what the app gets in plain words on its deploy page; you install it from there with one press. An app can be for the company or just for you:

- For the company: it waits for an admin's approval and gets backups.
- Just for you (a personal app): only you open it, nobody approves it, and it goes away when you stop opening it. It has no backups, uses no models and opens no ports; removing it deletes its data.

On the deploy page, the steps from fetching the app to running it stand in a row; press one to see what it does, what went in and what came out. While the cell's packer agent prepares the app, you follow its work in the Prepare step and can tell it something or answer its question there. **What is inside** shows what the app brings, each part one press deeper: its services, its settings and secrets, what it is built with and its files. When a step fails, the page says which one, why in plain words, and what you can do: try again one of the ways the agent proposes, tell it what to change, try again as it is, or ask Ops. The evidence is one press deeper.

Or ask the agents: in the ask box on Overview, write for example "install a wiki". The agent looks in the catalog first; an app from the catalog that you, an admin, asked for installs by itself. Otherwise it proposes the app's official image, and you approve it.

Who may open an app: on the app's page (`https://console.{{domain}}/apps` and then the app), section **Who can open it**, press **Change who can open it**, tick the groups and press **Propose**. With no group ticked, everyone with an account of the cell opens it. The change applies once someone approves it under Changes: an admin, or a manager for the apps of their own departments. An app without the cell's sign-in cannot be limited to groups. Groups and departments are made in Organization (see Guide: Invite people, roles and groups).

Updates: under Apps, section **Updates**, the cell tries one update a night for each app, in a window you set with **Change** (**When apps update**: when it starts, your time, and for how many hours). An app takes a newer version from the catalog in that window only if it updates by itself: its page switches between **Update by itself** and **Hold this version**. Every update backs the app up first and does nothing if that backup fails, and brings the backup back if the app is not healthy afterwards. **New builds of company apps** decides whether new builds of your own apps wait for an admin or apply by themselves, with a backup first. A new app, more access, more ports and more storage always wait for an admin.

Remove an app: on its page, choose **Remove, keep the data** (a later install of the same name takes the data over) or **Remove and delete the data**. A personal app or a copy offers only **Remove it and its data**. The cell backs the app up first; its backups stay in the backup target. The removal waits under Changes at `https://console.{{domain}}/changes` until someone approves it, also when an admin asked for it; only a person's own personal app goes at once.

The ask box on an app's page asks the agents about that app: why it is slow, what it needs, how people use it on their phone (they find the vendor's apps on the app's page).
