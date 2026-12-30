> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# See what your apps do

Find out which apps do the same job, what can go, and whether you already have an app for something.

Companies collect apps: two wikis, three places for notes. Each one costs memory, backups and the question "where did we write that down?". The cell keeps one list of the jobs a company may have, such as Wiki and handbook, Projects and tasks or Invoices, and shows which app does which.

Before you start: you need an admin role.

## Find apps you do not need twice

1. Open Apps, `https://console.cell.example.com/apps`, and press **What they do** under **More**.
2. Look at **More than one app for the same job** first. Each card names the app to keep and why. The bars show how many people signed in to each app in the last 30 days.
3. Under each other app, press **Ask Ops how to move it**. The agent looks at what is in the app and who uses it, and tells you the steps. It changes nothing yet.
4. Once its data is moved and its people know, remove the app ([Remove an app](https://get.eigen-platform.com/docs/guide/remove-app.md)).

Result: one app per job. The page updates by itself.

## See what does a job, or what could

Under **Every job**, press a job. You see each app that does it, how many people use it and who said so. A job without an app is an empty place: press it to see what the catalog has for it, or press **Find us a good app**. A place with an amber edge has more than one app.

## Correct what an app is for

1. On the app's page, press **My notes**, then **What it is for**: it shows the app's jobs and where that comes from. On What they do, press **Not right?** under the app instead.
2. Press **Change**. If the guess is right, press **That is right**. If not, press **Something else**, pick what people open the app for, and press **Save**.

Result: your word counts from now on, also after the app is updated. **Let the agent decide** takes it back.

## You already have an app for that

Before you add an app, the cell says when one is already here for the same job: on its card in the catalog, while you type under **Your own app**, and on a new app's page before you install it. It is a hint. You can install the new app all the same.

Anyone can ask their own assistant "do we have something for invoices?". It names only apps that person may open ([Connect your own assistant](https://get.eigen-platform.com/docs/guide/assistant.md)).

## If it does not work

- An app stands under **Not on the board**: nobody has said what it is for. Press **Say what it is for**.
- "The list has no job for this": the app does something the list does not know. It stays there, so you still see it.
- "How many use it is not known": the app has no sign-in with the cell's accounts, so the cell cannot count. Ask around before you remove it.
- The advice does not fit: the cell knows who uses an app, not what is in it or why you have it. You decide.

## Details

- Where a job comes from: for a catalog app from us; for an app you brought in from its source, with the file that shows it, read by the packer agent as it prepares the app; for an app that came as a finished image from its docs and labels, as an image shows no source. An admin's word comes before all of these and ends when the app is removed.
- A person counts as a user when they signed in to the app within 30 days. An app installed less than 30 days ago is never called unused.
- Which app to keep: the one most people used, then the one most people may open, then the one from the catalog, then the one that does more jobs.
- Apps just for one person, second copies and databases are not shown.
- The list of jobs is the same in every cell and changes only with a release, so apps can be compared.
- For assistants and scripts: `getCapabilityMap` gives an admin's assistant the whole picture, `listMyApps` with `for` finds a person's apps for a job in their words. `setAppCapabilities` and `resetAppCapabilities` are for an admin in the console.
