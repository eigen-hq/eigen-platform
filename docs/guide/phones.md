---
title: "Use apps on phones and computers"
summary: "Find the vendor's apps for phones and computers, the address people type in, and how they sign in with their cell account."
area: Apps
order: 7
icon: mobile
page: /apps
---

Most apps open in the browser. Some also have apps for phones and computers, such as a file share's sync program or a task board's phone app. They come from the app's vendor, and the console tells you which ones and what people type into them.

## Find what people need

1. Open the app's page from Apps, `https://console.{{domain}}/apps`, and under **Who uses it** press **Open** next to **On people's devices**. It appears when the app has apps for devices.
2. Look at the list: each vendor app by name, the devices it is for, the site its link leads to, and a **Get it** button.
3. Copy the address under "Asked for the server's address, they type". It is the app's address in the cell, `<name>.{{domain}}`, or its own domain if you gave it one.

Result: you know which app each person installs and what they type into it.

## Set up a phone or computer

These are the steps for each person:

1. Install the vendor's app from the **Get it** link.
2. Open it and, when it asks for the server's address, type only the app's address, for example `files.{{domain}}` or `wiki.example.com`.
3. Sign in with the cell account. The app opens the cell's sign-in page in the system browser, where they type the same name, password and second factor as on the web.

Result: the app on their device works with the app in the cell.

## Good to know

- Who may sign in follows the app's groups, as on the web (Guide: Choose who can open an app).
- Some vendor apps keep an app password of their own after the first sign-in (Nextcloud does). The person creates it in the app's own settings.
- An app behind the cell's sign-in in front has no phone apps on offer: that sign-in page is meant for browsers.

## If it does not work

- The phone app cannot reach the server: the address has a typo, `https://` is missing, or the phone is not online.
- The sign-in is turned away: the person is not in a group that may open the app. Add them to one on Access; it applies at their next sign-in.
- The app moved to a domain of its own: give people the new address (Guide: Put an app on your own domains).
- No download shows: the vendor has no official app, or the cell has not found one. Ask in the ask box on the app's page, for example "how do I get this on my phone?".

## Details

- Devices are Windows, macOS and Linux; iPhone and iPad; Android. The catalog tile says which devices have apps. Viewers and managers see **On people's devices** too, for everyone who helps people set up their devices.
- Catalog apps have their links taken from the vendor's own page and checked by hand. For other apps the agents fill them in only from the app's own files or the vendor's site, never from a model's memory, so a wrong link cannot send a person to a stranger's download.
- An app with its own sign-in clients also shows the cell's sign-in address and each client's ID, with copy buttons. If the vendor app asks only for a client ID, give the person the one shown.
- Each such app gets a public login client: the sign-in runs through the system browser with no secret on the device, and a link leads back into the app. Its tokens belong to that app only and carry none of the person's cell roles, so a stolen phone's token does not carry an admin's rights. A command line tool on a laptop takes the sign-in on a loopback address.
- The vendor declares the clients in the app's manifest; you set nothing up. Removing the app removes its clients.
