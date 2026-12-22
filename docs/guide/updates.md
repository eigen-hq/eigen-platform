---
title: "Keep apps up to date"
summary: "Choose when apps update at night, hold an app at its version, update by hand, move an app to its repository, take new builds of your own apps, and undo an update."
area: Apps
order: 8
icon: restart
page: /updates
---

Apps from the catalog update by themselves at night, in a window you choose. Every update takes a backup first and rolls back by itself if the app is not healthy afterwards (Guide: How changes happen).

## See what updates this week

Open Updates, `https://console.{{domain}}/updates`. Admins and auditors see it.

- The headline says what matters now: an update that runs, one that waits for your OK, one that did not work, or that everything is up to date.
- **This week** draws the apps along a line of time: the ones updated in the last days, what runs now, what comes in the next window, and at the end **Waits for you**: what needs your OK or holds its version.
- Press an app to see its update below the line: the app stands where it is on its way from one version to the next, through the backup, the update and the check, with the way back when the check fails. Beside its name stands when it starts: "tonight at 01:00", or "Sat night at 01:00" for one an admin moved. The platform works this out from the window and the app's state.
- For an app that takes updates by itself, **Not now** moves it past the next windows and **Hold this version** keeps it where it is. For one that holds its version, **Update to** starts the update to the catalog's version. For a finished one, **Take it back** undoes it.
- An update that waits for an approval stands at the top under **Waits for you**: press **Yes** or **No**.

## Move an update, and see what it brings

Press **What changes?** under an update. The cell reads the project's own release notes only then, from the project's releases feed (the address in the catalog plus `/releases.atom`, which GitHub, Forgejo and Gitea serve), and shows them as written. It never makes up what changes: if the project has no notes for that version, or the catalog does not say where the project publishes, the page says so. Press **Say it in plain words** and the agent explains what it means for you.

To keep an update away from a bad week, such as the month-end close:

1. Press the app on the line, then **Not now**. Admins only.
2. Choose **Skip tonight**, **Three windows** or **A week**, and write why if you like.
3. Press **Move it**.

Result: the update stands in its new night, with who moved it and why. To undo that, press **Run it in the next window**. After the windows you chose, the update runs as usual. **Hold this version** keeps an app on its version until you update it yourself.

## Set the update window

1. Open Updates, `https://console.{{domain}}/updates`, and press **Change** on **Update window**.
2. Press − and + for the hour it starts and for how many hours it stays open. Choose hours when nobody needs the apps: an app is away for a minute or two while it updates.
3. Press **Save**.
4. If the hours are counted in the wrong place, press **Change** on **Where your company is**, type a city, such as "New York", and pick the row.

Result: **Update window** draws the hours on a clock, with the place they count in, such as "Berlin time", and your own time beside it when yours differs.

## Which apps update by themselves

An app installed from the catalog takes new versions by itself, one update a night. The cell asks once an hour whether the project has published one, and takes it once it has been out for a few days, so that a bad release is found before it reaches you. A bigger step, such as a new major version, comes with an update of the platform, once its way over is checked. **Versions** on the app's page says under **Where new versions come from** which rule the app has, what is out and when it comes.

Apps you brought yourself, personal apps and copies do not do this. A version that rolled back is not tried again: you decide. Under **Who decides** an admin taps an app to move it between **By itself** and **Ask me first**, or sets all at once with **All by themselves** or **Ask me for all**. Once a day the admins get a mail of what applied itself.

## Hold an app at its version

For an app that must not change at a bad time, such as accounting before the year's close.

1. On the app's page, under **Version**, press **Hold this one** under **New versions**.

Result: the page says when the switch still waits for an approval. After that the lock stays on **Hold this one**, and the app keeps its version. To let it update again, press **By themselves**.

The line above shows the versions the app had and the one that is out. An app from your own repository has a third choice, **Ask me first**: each new version then waits for your yes.

## Update by hand

1. On the app's page, under **Version**, press **Update now** under the version that is out; when it needs a yes, it waits under Changes. For another one, press **Versions**.
2. Type **The version it should run**, or press the one from the catalog, offered when the app came from there and it is newer. One marked "without the wait" is out, but not long enough for the cell to take it by itself.
3. Press **Ask for the update**. It runs once someone approves it in Changes.

## Take an app from its own repository

For a program your team makes, or to get its versions straight from the source. It works for an app from the catalog, from an image or from another repository.

1. On the app's page, under **Version**, press **Versions**, then **Switch** next to **Follow its repository instead**.
2. Enter the link of the repository. When it is private, the page asks for a token or shows a key to add there.
3. Choose **Each new release** or **Every new commit**, and whether later versions **Wait for an admin** or **Apply by themselves**.
4. Press **Prepare the switch**. The cell reads and builds it; nothing changes yet.
5. Read what changes and press **Switch**. Only admins can.

Result: the app runs from its repository, with its data, settings, address and the people who may use it as before. A backup is made first, and the app goes back by itself if the new one does not start. From then on the catalog no longer updates it, and there is no switch back to the catalog yet. To take back the switch itself, press **Hold this one** on the app's page, then undo the update.

## New builds of your own apps

An app you deployed from a repository keeps its version until you take what is new:

- **Update from source**, under **Versions** on its page, reads the repository again and prepares the update.
- **Updates from its repository** follows the repository: **Each new release** or **Every new commit** instead of **Hold this version**. A release often appears before its image is built: the cell then waits up to an hour, tries again for a day, and the app stays on its version meanwhile.
- **New builds of your own apps** on Updates, behind **Change** on **Update window**, decides for every such app whether its new build then waits: **Wait for an admin** (the default) or **Apply by themselves**. An app's own choice on its page wins.

An app you changed in a copy of its source takes the project's new versions with your changes on them (Guide: Run your own version of an app).

## Undo an update

1. Open Changes, `https://console.{{domain}}/changes`, and open the finished update.
2. Press **Undo this change**. Only admins can.

Or on the app's page, under **Version**, press **Undo** next to its last update. Or on Updates, press the app on the line and press **Take it back**.

Result: a new update puts back the settings the update replaced, with a backup first. It does not put back data: if the new version changed data, see Guide: Restore data from a backup.

## If it does not work

- A city finds nothing under **Where your company is**: type the nearest large city in the same time zone.
- "The registry has no image for version ...": nothing changed. Look up the exact tag on the app's release page (`v2.21.1` or `2.21.1`) and try again.
- "The registry did not answer for version ...": nothing changed. Try again in a minute.
- The drawer names the machines an image needs: none of the cell's machines can run that version.
- An app never updates by itself: it holds its version, did not come from the catalog, or has letters in its version, which the cell cannot compare. Update it by hand.
- An update rolled back: the app was not healthy with the new version. The change says why, and the ops agent looks into it (Guide: Fix an app that has a problem).
- Undo is refused: undo the later changes of the app first, newest first.

- The switch to a repository is refused because its release is older than what runs: take a newer release, or follow its commits. When the repository wants another kind of database, the data cannot move: ask whoever makes the app.

## Details

- Releases of a catalog app are the version tags at its image's registry; pre-releases, variants and builds named by a date do not count, and the image must be there for every kind of machine the catalog names. `GET /v0/apps/{name}` lists the rule, the newest version and the one that waits under `catalog.follows`. Only the version changes; a release that needs a new setting comes with the catalog. An app that comes as a chart, such as Forgejo, gets new versions with the catalog alone.
- `PUT /v0/apps/{name}/source` moves an app to a repository. With an app manifest (`cell.yaml`) in it, new settings come along and what people changed stays; without one only the image changes. A volume or database never gets smaller: when the repository asks for less, the larger size stays. An admin's own assistant can ask for the switch too; it waits for the yes.
- The list under `GET /v0/updates` has every waiting update with its state (window, postponed, holds or went back) and the moment it may start; `GET /v0/updates/{name}/notes` reads the release notes; `PUT` and `DELETE /v0/updates/{name}/postponement` move an update and take that back. A postponement lasts to the end of the last window skipped. It sits in the cell's update settings and does not stop an update someone asks for by hand.
- Window: 01:00 for 4 hours on a new cell; 1 to 24 hours from a whole hour, following daylight saving. The cell checks every 5 minutes whether an app is due. Its time zone comes from the first admin's browser; one that reports UTC leaves it unset until an admin picks one.
- Times are kept in UTC and shown in each reader's own time. Console pages use your browser's time, with UTC beside a time in a warning or a log entry. Mails and warning channels use the cell's time zone with UTC beside it, such as "2026-12-19 03:12 EST (08:12 UTC)"; the warning before a personal app is removed names the day there.
- Catalog updates need an app that runs with no change under way, is no chart app, and has a newer version of the same image. If the backup first fails, nothing changes.
- An update by hand is fixed to the image of that version when you ask (Guide: Decide what waits for you). Further containers (a worker, a scheduler) keep theirs. A chart app's version is its chart version. A manager may approve an update of an app open only to their departments.
- Repository: a release is a version tag such as `v1.4.0`, never a pre-release or an older one. **Every new commit** needs an app that follows a branch and takes each commit within 5 minutes. Only people switch this, not agents. Apps from an archive, a Compose file or a manifest update by a new deploy (Guide: Bring your own app).
- **New builds of your own apps** under **Updates** sets this for every company app; an app's own **New builds** wins. A build that applies itself runs at any time of day and changes only the version, digest and tag; more access, outbound ports, more storage or a new company app wait for an admin. Personal apps take new builds without one.
- An agent's update applies itself only when it changes the version, digests, title or resources (an app with data: only title or resources; a chart app: nothing), and not when the app's settings read the version or its image is not pinned. After one fails, the next for that app waits for a person. Admins can make an agent ask first (Guide: Control what the agents may do).
- A rollback after an update by the update rule or from a repository puts the backup back. After an agent's update it puts the earlier settings back and keeps the data; the change names the backup, and a person decides on restoring it.
- Restarts, restores and installs have no undo; removing an app undoes its install (Guide: Remove an app).
