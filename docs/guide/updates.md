> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Keep apps up to date

Choose when apps and the platform update at night, hold an app at its version, update by hand, move an app to its repository, take new builds of your own apps, and undo an update.

Apps from the catalog update by themselves at night, in a window you choose. Every update takes a backup first and rolls back by itself if the app is not healthy afterwards, or crashes within the ten minutes after ([How changes happen](https://get.eigen-platform.com/docs/guide/how-changes.md)). The new version is downloaded while the old one still runs: if it cannot be had, nothing changes, the app stays up, and the update tries again the next night.

## See what updates this week

Open Updates, `https://console.cell.example.com/updates`. Admins and auditors see it.

- The headline says what matters now: an update that runs, one that waits for your OK, one that did not work, or that everything is up to date.
- **This week** draws the apps along a line of time: the ones updated in the last days, what runs now, what comes in the next window, and at the end **Waits for you**: what needs your OK or holds its version.
- Press an app to see its update below the line: the app stands where it is on its way from one version to the next, through the backup, the update and the check, with the way back when the check fails. Beside its name stands when it starts: "tonight at 01:00", or "Sat night at 01:00" for one an admin moved. The platform works this out from the window and the app's state.
- For an app that takes updates by itself, **Not now** moves it past the next windows and **Hold this version** keeps it where it is. For one that holds its version, **Update to** starts the update to the catalog's version. For a finished one, **Undo** undoes it.
- No place for backups yet: an app with data waits at the end of the line, as every update copies it first. Press **Choose where copies go** ([Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md)); the update then comes in the next window. A new version you ask for yourself waits for the same reason.
- An update that waits for an approval stands at the top under **Waits for you**: press **Approve** or **Decline**.

## Move an update, and see what it brings

Press **What changes?** under an update. The cell reads the project's own release notes only then, from the project's releases feed (the address in the catalog plus `/releases.atom`, which GitHub, Forgejo and Gitea serve), and shows them as written. It never makes up what changes: if the project has no notes for that version, or the catalog does not say where the project publishes, the page says so. Press **Say it in plain words** and the agent explains what it means for you.

To keep an update away from a bad week, such as the month-end close:

1. Press the app on the line, then **Not now**. Admins only.
2. Choose **Skip tonight**, **Three windows** or **A week**, and write why if you like.
3. Press **Move it**.

Result: the update stands in its new night, with who moved it and why. To undo that, press **Run it in the next window**. After the windows you chose, the update runs as usual. **Hold this version** keeps an app on its version until you update it yourself.

## Set the update window

1. Open Updates, `https://console.cell.example.com/updates`, press **Update window**, then **Change**.
2. Press − and + for the hour it starts and for how many hours it stays open. Choose hours when nobody needs the apps: an app is away for a minute or two while it updates.
3. Press **Save**.
4. If the hours are counted in the wrong place, press **Change** on **Where your company is**, type a city, such as "New York", and pick the row.

Result: **Update window** draws the hours on a clock, with the place they count in, such as "Berlin time", and your own time beside it when yours differs.

Your machines restart in this window too, one after the other, when an update of their system needs it and everything is well. The apps on one are away for a few minutes. To do it yourself, choose **By hand** under **Restarts of your machines**.

## The platform's own updates

The platform updates itself too, in the same window. **The platform itself** on Updates says which version runs, when the next one comes and how the last ones went. There is nothing to do: a new version has run elsewhere for a while before your cell takes it, your apps keep running, and the console stays open. What somebody changes in the middle of it may wait a few seconds and then goes through by itself; the console says so. Now and then a version takes the console away for less than a minute. When the console, the sign-in or one of your apps does not come back, the version before returns by itself and nothing is lost.

To keep it away from a bad week, or to have it sooner (admins only):

- **Not now** moves it past tonight, three windows or a week, with your reason beside it.
- **Hold this version** keeps the version until you press **Let it update by itself**. Hold it only for a short time: security fixes come this way too. After many months it may need two or three nights to catch up, one version after the other.
- **Update now** starts it within a few minutes, at any time of day.
- **What changes?** shows what the version brings.

Your assistant can do all of this for you: "keep the platform as it is until January".

## Which apps update by themselves

An app installed from the catalog takes new versions by itself, in the update window. One that did not work is tried again the next night, a newer one at once. The cell asks once an hour whether the project has published one, and takes it once it has been out for a few days, so that a bad release is found before it reaches you. A bigger step, such as a new major version, comes with an update of the platform, once its way over is checked. **Versions** on the app's page says under **Where new versions come from** which rule the app has, what is out and when it comes.

An update brings what the new version needs with it, such as a new setting or more space. What you set yourself stays. When the new version could do more than the app may do now, such as using another app in people's names or reaching something outside the cell, the app works on without that and an admin is asked: "Let Eigen HR do more since its update" stands under **Waits for you** on Start, with what is new. Press **Yes** or **No**. A no stands, and the question does not come back.

An app you set up otherwise than the catalog does, such as one that keeps its own sign-in instead of the cell's, gets the new version alone and runs on the way you set it up. When a change asks for something the app does not have, the cell says so before it touches the app.

Apps you brought yourself, personal apps and copies do not do this, and neither does an app that has left the catalog: it keeps running with its data and people, but takes no new versions by itself. **Update now** still works with a version you name, or move it to its repository (below). A version that rolled back is not tried again: you decide. Under **Who decides** an admin taps an app to move it between **By itself** and **Ask me first**, or sets all at once with **All by themselves** or **Ask me for all**. Once a day the admins get a mail of what applied itself.

## Hold an app at its version

For an app that must not change at a bad time, such as accounting before the year's close.

1. On the app's page, under **Version**, press **Hold this one** under **New versions**.

Result: the lock stays on **Hold this one**, and the app keeps its version. To let it update again, press **By themselves**.

The line above shows the versions the app had and the one that is out. An app from your own repository has a third choice, **Ask me first**: each new version then waits for your approval.

## Update by hand

1. On the app's page, under **Version**, press **Update now** under the version that is out. For another one, press **Versions**.
2. Type **The version it should run**, or press the one from the catalog, offered when the app came from there and it is newer. One marked "without the wait" is out, but not long enough for the cell to take it by itself.
3. Press **Update it**. It starts at once, with a backup first.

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
- **New builds of your own apps** on Updates, behind **Change** on **Update window**, decides for every such app whether its new build then waits: **Apply by themselves** (the default) or **Wait for an admin**. An app's own choice on its page wins.

An app you changed in a copy of its source takes the project's new versions with your changes on them ([Run your own version of an app](https://get.eigen-platform.com/docs/guide/changed-apps.md)).

## Undo an update

1. Open Changes, `https://console.cell.example.com/changes`, and open the finished update.
2. Press **Undo this change**. Only admins can.

Or on the app's page, under **Version**, press **Undo** next to its last update. Or on Updates, press the app on the line and press **Undo**.

Result: a new update puts back the settings the update replaced, with a backup first. A version you went back from does not come again by itself; a newer one does. It does not put back data: if the new version changed data, see [Restore data from a backup](https://get.eigen-platform.com/docs/guide/restore.md).

## If it does not work

- A city finds nothing under **Where your company is**: type the nearest large city in the same time zone.
- "The registry has no image for version ...": nothing changed. Look up the exact tag on the app's release page (`v2.21.1` or `2.21.1`) and try again.
- "The registry did not answer for version ...": nothing changed. Try again in a minute.
- The drawer names the machines an image needs: none of the cell's machines can run that version.
- An app never updates by itself: it holds its version, did not come from the catalog, or has letters in its version, which the cell cannot compare. Update it by hand.
- An update rolled back: the app was not healthy with the new version. The change says why, and the ops agent looks into it ([Fix an app that has a problem](https://get.eigen-platform.com/docs/guide/app-problems.md)).
- Undo is refused: undo the later changes of the app first, newest first.

- The switch to a repository is refused because its release is older than what runs: take a newer release, or follow its commits. When the repository wants another kind of database, the data cannot move: ask whoever makes the app.

- **The platform itself** says that it stayed on its version: the new one did not start here and went back. Nothing is lost, and the next version comes as usual. **Try it again now** takes the same one once more.
- **The platform itself** says that the last update got stuck: going back failed too. The first machine tries again every hour; on it, `sudo journalctl -u cell-update` says why. A newer version may solve it: the cell takes one as soon as it is out, and **Update now** starts it at once.
- A warning says that the platform cannot update itself: its update did not even begin three nights in a row. The warning names the reason and what to do: free room on the first machine or give it a larger disk, let it reach github.com and ghcr.io, or switch its updates on again (`sudo systemctl enable --now cell-update.timer`). Everything runs on the version before meanwhile. When it says that the update did not finish, it hangs: the machine stops it after six hours and goes on from there by itself, and `sudo tail /var/log/cell-install.log` shows what it waits for.
- The power went out in the middle of a platform update: nothing to do. It goes on by itself when the machine is back, and if it does not work, the version before returns.

## Details

- An app that asks for the company's time zone gets it as a value of its settings, by the placeholder `.cell.timeZone` in its manifest, for example Paperless-ngx for the day of a document. After a change under **Where your company is**, it takes the new one on in the update window.
- The platform: `GET /v0/platform-update` has the version, the state, when the next one comes and the last updates; `PUT /v0/platform-update` takes `do` (`now`, `later` with `windows`, `hold`, `auto`) and a `reason`; `GET /v0/platform-update/notes` reads the release notes. Each cell takes a new version on one of the three nights after it is out, at most a week later, and never while a backup, a restore or a change runs. A version that closes a security hole comes the next night.
- Releases of a catalog app are the version tags at its image's registry; pre-releases, variants and builds named by a date do not count, and the image must be there for every kind of machine the catalog names. `GET /v0/apps/{name}` lists the rule, the newest version and the one that waits under `catalog.follows`. Only the version changes; a release that needs a new setting comes with the catalog. An app that comes as a chart, such as Forgejo, gets new versions with the catalog alone.
- `PUT /v0/apps/{name}/source` moves an app to a repository. With an app manifest (`cell.yaml`) in it, new settings come along and what people changed stays; without one only the image changes. A volume or database never gets smaller: when the repository asks for less, the larger size stays. An admin's own assistant can ask for the switch too; it waits for the yes.
- The list under `GET /v0/updates` has every waiting update with its state (window, postponed, holds or went back) and the moment it may start; `GET /v0/updates/{name}/notes` reads the release notes; `PUT` and `DELETE /v0/updates/{name}/postponement` move an update and take that back. A postponement lasts to the end of the last window skipped. It sits in the cell's update settings and does not stop an update someone asks for by hand.
- Window: 01:00 for 4 hours on a new cell; 1 to 24 hours from a whole hour, following daylight saving. The cell checks every 5 minutes whether an app is due. Its time zone comes from the first admin's browser; one that reports UTC leaves it unset until an admin picks one.
- Times are kept in UTC and shown in each reader's own time. Console pages use your browser's time, with UTC beside a time in a warning or a log entry. Mails and warning channels use the cell's time zone with UTC beside it, such as "2026-12-19 03:12 EST (08:12 UTC)"; the warning before a personal app is removed names the day there.
- Catalog updates need an app that runs with no change under way, is no chart app, and has a newer version of the same image. If the backup first fails, nothing changes.
- An update by hand is fixed to the image of that version when you ask ([Decide what waits for you](https://get.eigen-platform.com/docs/guide/changes.md)). Further containers (a worker, a scheduler) keep theirs. A chart app's version is its chart version. A manager may approve an update of an app open only to their departments.
- Repository: a release is a version tag such as `v1.4.0`, never a pre-release or an older one. **Every new commit** needs an app that follows a branch and takes each commit within 5 minutes. Only people switch this, not agents. Apps from an archive, a Compose file or a manifest update by a new deploy ([Bring your own app](https://get.eigen-platform.com/docs/guide/own-apps.md)).
- **New builds of your own apps** under **Updates** sets this for every company app; an app's own **New builds** wins. A build that applies itself runs at any time of day and changes only the version, digest and tag; more access, outbound ports, more storage or a new company app wait for an admin. Personal apps take new builds without one.
- An agent's update to a new version applies itself, with a backup first; one of an app you hold at its version waits for you, unless you ask for it. Admins can make an agent ask first ([Control what the agents may do](https://get.eigen-platform.com/docs/guide/crew.md)).
- A rollback after an update by the update rule or from a repository puts the backup back. So does one after an agent's new version. After an agent changed only settings, it puts the earlier ones back and keeps the data.
- Restarts, restores and installs have no undo; removing an app undoes its install ([Remove an app](https://get.eigen-platform.com/docs/guide/remove-app.md)).
