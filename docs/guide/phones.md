---
title: "Apps on phones and computers"
summary: "Find the vendor's apps for phones and computers, the address to type in, and how people sign in with their cell account."
area: Apps
icon: mobile
page: /apps
---

Most apps open in the browser. Some also have apps for phones and computers, such as a file share's sync program or a task board's phone app. The cell runs the server. The apps on people's devices come from the vendor of the app, and the cell tells you which ones and what to type into them.

## Where to find them

Open the app's page at `https://console.{{domain}}/apps` and find the section **On people's devices**. It appears when the app has apps for devices or its own sign-in clients. It lists:

- Each vendor app by name, with the devices it is for (Windows, macOS and Linux; iPhone and iPad; Android), the site its link leads to, and a **Get it** button. The site name is shown so nobody follows a link blind.
- Below that, a line that tells people what to type: "Asked for the server's address, they type" followed by the app's address, with a copy button. This is the address of the app in the cell (`<name>.{{domain}}`, or the app's own domain if you gave it one, see Guide: Put an app on your own domain).
- When the app has its own sign-in clients (its mobile or desktop apps that sign in with the cell), the sign-in address of the cell and each client's ID, also with copy buttons.

The catalog tile of an app says which devices have apps ("Apps for computers, iPhone and Android"). Viewers and managers see this section too; it is for everyone who helps people set up their devices.

Where the links come from: the catalog's apps have their links taken from the vendor's own page and checked by hand. For other apps the cell's agents fill them in only from what they read in the app's own files or on the vendor's site, never from a model's memory, so a wrong link cannot send a person to a stranger's download. If an app shows no download, its vendor has no official app (it opens in the browser), or the cell has not found one. Ask in the ask box on the app's page: "how do I get this on my phone?".

## What people do

1. Install the vendor's app from the **Get it** link (the store page or the vendor's download page).
2. Open it and, when it asks for the server's address, type the address the console shows. Type only the app's address, for example `files.{{domain}}` or `wiki.example.com`.
3. Sign in with their cell account. The app sends them to the cell's sign-in page in the system browser, and they type the same name, password and second factor they use on the web.

Who may sign in follows the app's groups, as on the web: the console says "members of <groups>" or "everyone with a cell account". Someone not in a group is turned away. See Guide: Who can open an app and how people sign in.

Some vendor apps keep a separate app password of their own after the first sign-in (Nextcloud does); the person creates it in the app's own settings.

## How the sign-in works

A vendor app that has its own sign-in clients uses a login client per app: a public client that takes the sign-in through the system browser (no secret on the device), and a link back into the app. The tokens it gets belong to that app only and carry none of the person's cell roles, so a stolen phone's token does not carry an admin's rights. Removing the app removes its clients. For a person's own tools on a laptop (a command line program), the client opens the browser and takes the sign-in on a loopback address.

You do not set clients up. The vendor declares them in the app's manifest, and the console shows them. If the app only supports a "client ID", give the person the one shown.

An app behind the cell's sign-in in front (see Guide: Who can open an app and how people sign in) has no clients: the cell's sign-in page in front of it is meant for browsers. Phone apps for such an app are not offered.

## What can go wrong

- The phone app says it cannot reach the server: the address has a typo, or `https://` is missing, or the phone is not online.
- The sign-in is turned away: the person is not in a group that may open the app. Add them to a group (Organization); the new access applies at their next sign-in.
- The app moved to a domain of its own: give people the new address (see Guide: Put an app on your own domain).
- No download in the console: see above; ask the agent.
