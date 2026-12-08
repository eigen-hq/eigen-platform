---
title: "Updates"
summary: "Keep apps current at night, hold an app at its version, take new builds of your own apps, and undo an update."
area: Apps
icon: restart
page: /apps
---

Every update in the cell is a change with the same steps: a backup first, the update itself, a health check, and a rollback if the app is not healthy afterwards. This section covers when updates happen, which apps update by themselves, how to hold one back, new builds of your own apps, and undoing an update.

## The update window

Under Apps at `https://console.{{domain}}/apps`, the section **Updates** shows the window in the cell's time zone, where the company is ("Apps update at night, 01:00 to 05:00 Berlin time"), and in your own time too when your browser is in another zone ("19:00 to 23:00 your time"). A new cell opens it at 01:00 for 4 hours, local time. The cell tries one update a night for each app. The window follows daylight saving: the night the clocks go forward it is an hour shorter, the night they go back an hour longer.

The cell takes its time zone from the browser of the first admin who opens the console, without asking. A browser that reports UTC (some servers and privacy browsers do) leaves it unset, and the cell goes by UTC until another admin's browser sets it or an admin picks one.

To change it, press **Change** (**When apps update**). Under **Where your company is**, type a city or the zone's name ("New York", "Sydney", "Central European") and pick the row; each row shows the time there now, and the one your browser is in says **Your browser**. Enter picks the first row found. A city that is no zone name (Munich, Seattle) finds nothing: type the nearest large city in the same time zone. Then pick **Starts at** (a whole hour, in the company's time) and **For how many hours** (1 to 24); the line below says what the window will be. Press **Save**. Pick hours when nobody needs the apps: an app is away for a minute or two while it updates. The cell looks every 5 minutes whether an app is due.

Times follow one rule: the cell keeps every time in UTC, and turns it into a person's own time only where they read it. On the console's pages, times are in your browser's time; a time inside a warning or a log entry shows UTC beside it ("2026-12-19 09:12 (08:12 UTC)"). Mails and warning channels give times in the cell's time zone with UTC beside them ("2026-12-19 03:12 EST (08:12 UTC)"); the warning before a personal app is removed names the day there. The mail server's nightly copy and the model budget's month follow the cell's time zone too (Guide: Mailboxes for your people, Guide: Set budgets for AI).

## Which apps update by themselves

An app updates by itself from the catalog when all of this holds:

- It was installed from the catalog and its page offers **Hold this version** (the switch is on). Apps from a deploy or an own manifest take no catalog updates.
- It is running, and no change of it is under way.
- It is no personal app (no backups), no copy and no chart app (the update of a chart needs more than its version).
- The catalog has a newer version of the same image. Version numbers are compared in order; a version with letters in it is not compared, so such an app never updates by itself.

What happens: the cell records an update to the new version and its digest, decided by the platform's update rule, and runs it like any update: a backup first, and nothing changes if that backup fails; then the new version; then the health check; and if the app is not healthy it puts the backup back. A version that rolled back is not tried again: a person decides. The catalog that ships with each platform release is the source of new versions, so newer ones arrive with a new release of the platform.

The daily summary: the cell mails each admin once a day what applied itself, when it ran, what it was and how it ended, if the cell has a mail server (see Guide: System mail and mail health). Without mail, the change log at `https://console.{{domain}}/changes` is the record.

## Hold an app at its version

Open the app's page. In the Version tile, an app that updates by itself says "Takes the catalog's new versions by itself, at night in the update window", and an app that holds says "Holds its version: updates from the catalog wait for you". The link below switches it: **Hold this version** or **Update by itself**. The switch is a change of the app like any other; the page says whether it runs now or waits for an approval.

Use it for an app you do not want to touch at a bad time, for example accounting before the year's close. Hold it, and update by hand when you are ready.

## Update by hand

On the Version tile press **Change version**. The drawer has the field **New version**. If the catalog offers a newer one, a button "Take <version> from the catalog" fills it in. Press **Ask for the update**. The tile says "The catalog has 2.1" when a newer version exists.

When you ask, the cell reads the image of that version at its registry and fixes the change to it: the slip in Changes reads "Update Paperless-ngx to 2.21.1" with "image sha256:1ae5d2259a11 fixed now" beside it. What runs after the yes is exactly that image, even if the publisher moves the tag later, and a rollback brings back exactly the image that ran before. Afterwards the Version tile says "Fixed to image sha256:..." under the version. An app installed before this says "Runs by its tag: a new version fixes its image"; its next version is fixed like any other. A chart app's version is its chart version. A new version moves the app's own image; further containers beside it (a worker, a scheduler) keep the image they were installed with.

If the registry has no image for the version, the drawer says so at once and nothing changes: "The registry has no image for version 2.21.9 that the cell can read. Check the version's tag at the registry; nothing changed." Look up the exact tag on the app's release page (some write `v2.21.1`, some `2.21.1`) and try again. If the registry does not answer, the drawer says "The registry did not answer for version 2.21.1: nothing changed, try again in a minute." What the registry said stands in brackets after it. If the new version runs on other machines than the old one (for example x86_64 only), the change says so; if none of the cell's machines can run it, the drawer says which machines the image needs.

The update is a change: it runs once someone approves it (an admin, or a manager for an app open only to their departments). It backs up first and rolls back by itself if the health check fails. While one waits or runs, the drawer says so and takes no second one.

## New builds of your own apps

An app made by a deploy from a repository holds its version: it keeps what you installed until you take what is new. The app's page offers:

- **Update from source**: reads the repository again and prepares the update. For an app made from an archive, a Compose file or a manifest you run the deploy again with new files or a new file (see Guide: Bring your own app).
- **Updates from its repository** on the Version tile, for an app that was read from Git: **Hold this version** (the default), **Each new release** or **Every new commit**.
  - **Each new release**: a release is a version tag such as `v1.4.0` or `2.1`. A pre-release such as `v2.0.0-rc.1` does not count. The cell takes each tag newer than what runs, and never an older one. Forge releases on GitHub, GitLab and Forgejo are tags, so they all count.
  - **Every new commit**: each new commit of its branch, within 5 minutes. Only an app that follows a branch can do this; a tag or a commit has no new commits.
  - Only people switch this, not agents or assistants, since it decides what software arrives later without anyone looking.

Whether a company app's new build applies by itself or waits for an admin is a second choice, **New builds** with **Wait for an admin** or **Apply by themselves** on the app's page, or for every company app **New builds of company apps** in the Updates section of the Apps page. The app's own choice wins over the cell's. Waiting is the default; the organization opts in.

An update that applies by itself runs at any time of day, not only in the window, and only for a new build and nothing else: a new version, a new image digest and the matching tag. Everything else from the same repository waits for an admin: more access, outbound ports, more storage and any new company app. It runs like a person's update: a backup first, a health check, the backup put back if the app is not healthy. A personal app updates itself on its own without an admin (see Guide: Personal apps).

## What an agent updates by itself

Agents apply some changes without asking, and only when the platform can undo them:

- A restart of an app.
- An update that changes only its version, its digests, its title or its resources, with a backup first. An app that has data (a database or volumes) takes only a title or resources this way, since a new version may rewrite the data so that the old one no longer runs on it. A chart app takes nothing by itself. An update waits when the app's settings read the version, or when the app runs an image that is not pinned (a `latest` tag installed before; a version an agent sets is fixed to its image when it asks, `latest` too).
- Settings the app's manifest names safe, such as a log level, and installs from the catalog.

Everything else waits for a person: a new image, more access, ports, a new database, configuration the manifest does not call safe, data. Admins can make an agent ask first for updates and restarts on the Agents page. If a change that applied itself fails, the next one for that app waits for a person.

## What an update does

1. Backs the app up (not for a personal app, which has none). If the backup fails, nothing changes.
2. Rolls out the new version. The app is away for a minute or two.
3. Checks that it is healthy. If not, it rolls back: for updates by the update rule or from a repository the backup is put back; for an update an agent applied itself the earlier settings come back and the data stays, since the backup may be older than what the old version wrote while the update waited. The change names the backup, and a person decides on restoring it.
4. Writes the result to the change log and the app's page: Running, Updating, Rolling back.

An update the cell sees break an app is a failed change. It opens a task for the ops agent to find out why, and mails the admins (see Guide: When an app has a problem).

## Undo an update

If an update went through but the new version is wrong, undo it: open `https://console.{{domain}}/changes`, open the finished update, and press **Undo this change**. The console says "Puts back what it replaced, with a backup first". It makes a new update that puts back the earlier settings, approved by you and run like any update. Only admins can undo.

Limits: undo works only while the app is still at the version that update left it at. After later changes the console says to undo the later ones first, newest first. Restarts, restores and installs have no undo; to undo an install, remove the app. An undo puts back the settings, not data the new version wrote; if the data was changed, bring the backup back (see Guide: Backups: where they go, how long they stay).
