> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# How changes happen

Every change runs the same safe way. What can be undone and what you asked for happens by itself: what still waits for you, and why.

A change is anything that alters an app of the cell: an install, an update, a restart, a restore from a backup, a removal, a settings change. A person, an agent or the platform's own rules may ask for it. Whoever asks, every change has a record and runs the same way.

## The path of one change

- It is proposed, with a plan: the steps, the risk and what protects it.
- It applies by itself if the platform can undo it or you asked for it; otherwise it waits for approval (below).
- For an app with data, a backup comes first. If an update's backup fails, nothing changes. A change that never touches the data, such as who may open the app or its name, takes none and is done in seconds. While the cell has no place for backups, other settings go ahead without one and new versions wait.
- The change runs. An app that updates is away for a minute or two.
- A health check tests that the app is healthy. Checks you or an agent added keep watching for longer.
- If the app is not healthy, the platform rolls the change back by itself. Otherwise the change is done.
- Either way, the change log records who asked, what ran and how it ended.

A rollback either puts the previous settings back and leaves the data as it is, or restores the backup taken just before the change. The plan says which. When the data stays, the change names the backup, and a person decides whether to restore it.

## What applies by itself

What the platform can decide, it decides and does. A change by an agent applies by itself when an undo restores what was, marked "approved automatically (undoable)". The platform decides this from the change itself, never the AI model:

- a restart;
- a new version, also of an app with data: the backup comes first, and comes back when the new version fails;
- an app's memory and processor, its title, where it runs, a setting its own manifest marks as safe;
- more room for a volume or database, while the disks have it; the cell does this itself before an app runs full;
- letting fewer people or places in;
- installing an app from the catalog as it is, and a copy of an app to try a change on;
- one file or folder back from a backup, beside what is there;
- the night's updates and new builds of your own apps ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)).

## What you ask for happens

Your request is the yes. Tell an agent "open the wiki to marketing" or "remove the old survey app", and it does it at once, without asking a second time. The change shows your words under **Why**, and an undo takes it back.

The platform looks for your words in what you wrote yourself, and for the app, group, person or address in them. What an agent read in a log, a mail or on a page never counts as your request. It must be something you may do yourself, so only an admin's request counts.

Say it the way you talk. "The wiki" is enough when the company has one, "Paul" when one Paul works there, and "Mia's laptop" when Mia has one computer. When two could be meant, the agent asks which one.

When the agent asks you first, your answer is the request: "Shall I open the wiki to marketing?" and "Yes", or "For whom shall I open it?" and "Marketing". "Set the limit for AI to 50 dollars a month" is done right away, too.

Mail works the same way. "Send sales@partner.example a short summary" goes out at once, from any app, with or without backups. An address the agent found somewhere waits for your approval.

It has to be a clear yes. "Do not open the wiki to marketing", "open it once Robert agrees" and "should we open it?" open nothing, and neither does a request you took back or limited in a later sentence or message. The agent then asks you once, or the change waits for you. Say it again in one clear sentence, such as "open the wiki to marketing", and it happens. You can ask for a word on it in the same breath: "restart the wiki and tell me whether it runs". What you only pass on, such as a mail you paste or a sentence in quotation marks, asks for nothing in your name. The platform knows these words in German and English; in another language it may miss a "no". For a new account, what it goes without is no "no": "no invitation yet, no department" makes the account that way.

The same holds for what you do yourself. When you may decide a change, asking for it is the yes: it runs at once, and you are not asked a second time. Where something cannot be undone, such as deleting an app's data, the console asks once before it starts. When you may not decide it, it waits for someone who may.

## What you set stays

What a person set is yours: a version to hold, a size, a place, who may open an app. No agent changes it on its own idea, and nothing takes it back unnoticed. When it gets in the way, the agent recommends one change and you decide. Ask for another value, and it does that.

## What waits for a person

- what an agent came up with itself and would open something: more people, an address, a port, the internet, another image, a command in an app;
- deleting data or backups for good, and how long backups are kept;
- a new version of an app that has data but no backup, such as a personal app, and what an agent changes in that data;
- mail and links an agent would send to an address you did not name;
- what needs a password or key from you, such as a mail provider or a backup target;
- letting commands or support people in without anyone deciding each time.

The change says so itself under **Why it asks first**. Settings that need a password are proposals on the agent's task: you type it yourself, and it goes straight to the setting's secret, never to the agent. How to decide: [Decide what waits for you](https://get.eigen-platform.com/docs/guide/changes.md).

This holds when an admin or the platform asked for the task. What you ask through your own assistant counts as what you wrote yourself; what an app asks in your name does not, and waits for you.

## You still see everything

What applied by itself is in the change log, and the admins get one mail a day, such as "Your cell made 3 changes for you". A quiet day sends nothing. The health check and checks run on these changes too, and a failed one is rolled back. To see more first, make an agent ask before updates or restarts ([Control what the agents may do](https://get.eigen-platform.com/docs/guide/crew.md)).

## Details

- A chart app's settings wait, except its memory and processor. A tag that reads one of the app's settings waits too.
- The install that applies by itself is the catalog's app as it is, except its own subdomain, on a fresh name (no earlier installation's data in the way).
- A failed install is not rolled back: the app stays so an agent can diagnose it. A restart whose check fails opens a diagnosis task.
- A rollback by the update rule or of a new build puts the backup back. When an agent changed only settings by itself, a rollback restores the earlier settings and keeps the data.
- A yes runs exactly the image the version was fixed to when it was asked for; a rollback restores exactly the image that ran before.
- When a change of an agent fails, it looks for the cause and tries another way, at most three times in a task. After you declined one, or when another task's change of the app failed, the next one waits. A failed update opens a task for the ops agent and mails the admins.
- A plan of several steps runs at once when you asked for all of it and named every app, group and person in it; one that deletes something or holds more waits as a whole.
- The daily mail lists each change with when, what, which agent and task, how it ended and why. Without a mail server or an admin with an address, the change log is the only record.
