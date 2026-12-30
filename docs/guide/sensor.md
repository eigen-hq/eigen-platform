> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# An app did something no app should

What happens when the cell sees an app mine, hand a command line to someone outside or read the system's password file, and how you decide how it comes back.

An app can be taken over while it runs: through a hole in its code, a stolen password, or a bad update. A sensor on every machine watches what the apps do and acts on what no app does for its work. Ops, the cell's agent, looks at every case first, so you only hear about what needs you. You set nothing up.

**Malware protection** shows it behind the lens **What apps do**: on how many machines the sensor runs, what is open, what disconnects an app at once and what Ops looks at first. An alert that waits for you also stands at the top of Security, under **Waits for you**, with **Disconnect it** and **It's harmless** right there ([See whether you are protected](https://get.eigen-platform.com/docs/guide/security.md)).

## An app was disconnected

The sensor disconnects an app at once when it mines a cryptocurrency, hands a command line to a network connection, or reads the system's password file. A web server that answers its visitors on the app's own port is not one of these. Nobody opens a cut-off app any more, and it reaches nothing outside its own database and files. The cell takes a backup when the app has backups; its data is untouched. You get one mail, and the overview says "<App> is disconnected from the network" with what it did.

1. Open the app and press **See what it did and decide**. Under **Details** you see the command line or the file, the address it connected to, why that matters, and what Ops found.
2. If Ops found it malicious: **Restore a backup** from before it started. An app without backups: press **Have it repaired**, and Ops works on it. Or remove the app. Change the passwords and keys it held.
3. If it was a false alarm, the mail says so at the top: press **Let it run again**. If the app does this for its work, open **Details** and press **Allow it for good** instead.

Result: people open the app again at its address. Who decided and when stays in its changes. A case under data protection, with its 72 hours, opens only when Ops does not find the app harmless, or has not judged it after ten minutes.

## Ops could not judge it

Starting a command line or running a program it downloaded is part of the work of many apps, and of someone who took one over. The cell does not cut such an app off; Ops looks at its logs and recent changes first. What it finds harmless stays under **Sorted out** with its reason, and nobody is bothered. When it cannot tell, you get a mail and a row on the overview.

1. Open the alert and read what Ops checked. **Answer Ops, or see what it checked** opens its conversation.
2. Press **Disconnect it** if you do not trust it, **It is harmless** if you know why the app does it, or **Allow it for good** when it does this for its work.

## The app is removed since

Nothing of a removed app runs, but its data stays in the cell until you delete it. If someone got in, what they left in the data comes back when you install the app again. So an alert nobody judged keeps waiting for as long as the data is there.

1. Open the alert and press **Delete its data**, then **Delete it for good**. Its backups stay.
2. If you know why the app did it, press **It is harmless** and keep the data.

Result: the alert leaves Start. It stays to read on **Malware protection**.

## Allow something for good

**Allow it for good** lets one app do one kind of thing from now on, such as Forgejo starting a command line for every push. The sensor keeps no alert of it for that app, and other apps are watched as before. The apps you allowed something are listed under **Allowed for good** on the same page; **Undo** watches them again. An app you install again starts watched.

## Good to know

- An app the sensor disconnected comes back only when an admin puts it back. Ops cannot do that, nor can an assistant.
- The sensor knows miners by their names and by the mining pools they name. A miner under a new name, or one built into the app's own program, passes it.
- It cannot see what an app does with the rights it has for its work, such as sending its own data somewhere.
- It costs about 110 MiB of memory and a tenth of a core on every machine.

## If it does not work

- "The sensor does not run", or a machine is not watched: the sensor starts with the machine. Ask Ops why it does not run there; apps on that machine go unnoticed meanwhile.
- "Ops is looking" for long: Ops sorts within minutes. If it is not running, the alert waits; you can decide yourself.
- A false alarm keeps coming back: allow it for good for that app.

## Details

- The rules: `miner`, `reverse-shell`, `secrets` and `fan-out` (the app reached more servers in a minute than the cell allows) disconnect the app at once; `shell` (a command line started by the app's own program) and `new-program` (a program the app wrote while it ran) go to Ops first. An admin's own command line in an app is not counted.
- An alert stays 90 days after the app last did it, and repeats count up. Once you put an app back, doing it again is a new alert, and the app is disconnected again.
- Apps in the sandbox are watched through the sandbox itself, apps on the machine through the machine's kernel. What the platform runs beside an app, such as its database, is left out.
- Scripts and assistants read it through the API: `listAlerts` and `getAlert`. The decisions are `decideAlert`, `setSensorAllowed` and `reconnectApp`, for an admin; an agent asks them for a yes first, or follows their words about the alert.
