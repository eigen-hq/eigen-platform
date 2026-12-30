> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Run your own version of an app

Change what an open-source app can do in your own copy of its source, run that copy, and keep your changes when the project brings out a new version.

Sometimes an app cannot do one thing your company needs, such as a department on every task. Open-source apps let you change that: you keep your own copy of the source with your change, and the cell runs it. When the project brings out a new version, the cell puts your changes on it and says whether they still fit.

Before you start: a setting, a logo or a plugin needs no copy. Look in the app's own settings first, or ask Ops on the app's page. A copy needs somebody who looks after it: a developer, or a person with a coding tool.

## Point an app at your copy

1. On the app's page, under **Version**, press **Versions**, then **Start** next to **Change what it can do**.
2. Open the project it names and make a copy of it, called a fork, in the Git host of your choice. Have the change made there.
3. Paste the copy's link under **Say where it is**. For a private copy, the cell asks for read access right there: a token, or a key it makes for this one repository.
4. Press **Run my changed copy**.

Result: the cell builds your copy, tries it on a hidden copy of the app with its last backup, and asks you before it replaces anything. Data, settings and the address stay.

For an app you do not run yet, use **Your own app** with the copy's link ([Bring your own app](https://get.eigen-platform.com/docs/guide/own-apps.md)).

## When the project brings out a new version

The app's page shows it under **Your changes**: the project's new version and your copy run together into one, then past three stops, **Put together**, **Built** and **Tried**. The line above says how it went:

- **They fit**: the cell put them together, built the result and tried it. It waits for your approval, or updates by itself, as you set it for new builds ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)).
- **They do not fit**, or they do not build or run with the new version: nothing changed, the app keeps running as it is. Whoever looks after the changes gets a mail.

## Solve what does not fit

1. On the app's page, under **Your changes**, press **Copy the task** and give it to your coding tool. The task says what collides, in which files and lines, what your changes are for, and when it is done. Or ask your own assistant to solve it: it reads the same task ([Connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md)).
2. Push the solution to your copy.

Result: within a few minutes the cell notices, builds it, tries it and goes on with the update. You press nothing.

## Go back to the original

Under **Your changes**, press **Back to the original**, then **Yes, go back**. The app runs what its project publishes, with your data. Your copy stays where it is.

## Good to know

- **With your changes** on Apps lists every changed app: whether it is up to date, and who looks after it. **Change** beside the name hands it to someone else.
- **Takes by itself** decides what the app takes: **New versions** of the project, **Also my commits** to your copy, or **Hold** for neither.
- The fewer places you change, the more often your changes fit. Offer a change that others could use to the project: once it is in there, you no longer look after it.
- Some licences, such as the AGPL, ask you to publish your changes: read the project's licence.

## If it does not work

- "The cell cannot build ... from a copy": the project builds its app in a way the cell cannot repeat. Ask the project for the change, or have somebody publish an image with it and install that.
- "The copy shares no history with its project": the source was copied as files. Say which version it started from, once.
- "The cell may not read this repository yet": it is private, or the link is wrong. Give it a token or a key there.
- The host shows another key than before: the cell refuses it. If the host changed its key on purpose, make a new key for the repository.
- The project names no versions: say which of its branches to follow. The cell then takes its commits once a day.

## Details

- The cell only reads both repositories. It never writes to them, and no agent of the cell changes your code. Git alone decides whether changes fit.
- It looks every 5 minutes. A version is a version tag such as `v2.8.0`, never a pre-release. Pushed commits are taken by themselves after a run that did not fit, also when the app holds its version.
- The security vulnerabilities shown are those the project names itself, in its commits and its change log.
- The try uses the newest backup. Without a backup, without room for a copy, or with a database shared between apps, there is no try, and the update says so.
- Git works over https, and over ssh on port 22. A token or key is kept in the cell, is read only by the job that fetches that repository, and nobody reads it back. Submodules and large files in Git LFS are not fetched; chart apps and Compose projects cannot be changed this way.
- `getAdaptation` gives an agent or assistant how the changes stand and the task; an admin reads it, and whoever looks after the app's changes.
