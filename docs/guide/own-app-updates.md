> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Update your own apps

Bring a new version of an app your team makes into the cell, by hand or by itself, or let a catalog app follow its own repository.

An app you brought from a repository does not come with the catalog's updates. You take new versions when you want, or the cell follows the repository. Everything else is as with every app: a backup first, and the version before returns if the new one does not run ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)).

## New builds of your own apps

An app you deployed from a repository keeps its version until you take what is new:

- **Update from source**, under **Versions** on its page, reads the repository again and prepares the update.
- **Updates from its repository** follows the repository: **Each new release** or **Every new commit** instead of **Hold this version**. A release often appears before its image is built: the cell then waits up to an hour, tries again for a day, and the app stays on its version meanwhile.
- **New builds of your own apps** on Updates, behind **Change** on **Update window**, decides for every such app whether its new build then waits: **Apply by themselves** (the default) or **Wait for an admin**. An app's own choice on its page wins.

An app you changed in a copy of its source takes the project's new versions with your changes on them ([Run your own version of an app](https://get.eigen-platform.com/docs/guide/changed-apps.md)).

## Take an app from its own repository

For a program your team makes, or to get its versions straight from the source. It works for an app from the catalog, from an image or from another repository.

1. On the app's page, under **Version**, press **Versions**, then **Switch** next to **Follow its repository instead**.
2. Enter the link of the repository. When it is private, the page asks for a token or shows a key to add there.
3. Choose **Each new release** or **Every new commit**, and whether later versions **Wait for an admin** or **Apply by themselves**.
4. Press **Prepare the switch**. The cell reads and builds it; nothing changes yet.
5. Read what changes and press **Switch**. Only admins can.

Result: the app runs from its repository, with its data, settings, address and the people who may use it as before. A backup is made first, and the app goes back by itself if the new one does not start. From then on the catalog no longer updates it, and there is no switch back to the catalog yet. To take back the switch itself, press **Hold this one** on the app's page, then undo the update.

## If it does not work

- The switch to a repository is refused because its release is older than what runs: take a newer release, or follow its commits. When the repository wants another kind of database, the data cannot move: ask whoever makes the app.

## Details

- `PUT /v0/apps/{name}/source` moves an app to a repository. With an app manifest (`cell.yaml`) in it, new settings come along and what people changed stays; without one only the image changes. A volume or database never gets smaller: when the repository asks for less, the larger size stays. An admin's own assistant can ask for the switch too; it waits for the yes.
- Repository: a release is a version tag such as `v1.4.0`, never a pre-release or an older one. **Every new commit** needs an app that follows a branch and takes each commit within 5 minutes. Only people switch this, not agents. Apps from an archive, a Compose file or a manifest update by a new deploy ([Bring your own app](https://get.eigen-platform.com/docs/guide/own-apps.md)).
- **New builds of your own apps** under **Updates** sets this for every company app; an app's own **New builds** wins. A build that applies itself runs at any time of day and changes only the version, digest and tag; more access, outbound ports, more storage or a new company app wait for an admin. Personal apps take new builds without one.
