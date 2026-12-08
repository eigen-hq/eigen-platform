---
title: "Install an app"
summary: "Install an app from the catalog with one click, or ask an agent to find and install one."
area: Apps
order: 1
icon: apps
page: /apps
---

An app is a program your people use, such as a wiki, a file share or a task board. Install it from the catalog, and the cell runs it for you.

Every app gets its own address, `<name>.{{domain}}`, the cell's sign-in so nobody makes a second account, nightly backups when it keeps data, and what else it needs, such as a database. The cell checks that it answers and restarts it when it hangs.

Before you start: you need an admin role.

## Install from the catalog

1. Open Apps, `https://console.{{domain}}/apps`, and press **Catalog**. The catalog holds the apps we picked and tested.
2. Type what you need in the search box at the top, for example "files" or "wiki", or press a category.
3. Read the tile: what the app is for, and what the cell gives it, such as how people sign in, a database, room for files and apps for phones.
4. Press **Install**. Your click is the approval: the install starts at once.

Result: the tile shows Installing, then **Installed**. Within a few minutes the app is in the list on Apps with its address.

## Ask an agent to install

In the ask box on Overview, `https://console.{{domain}}/`, write what you need, for example "install a wiki" or "we need a tool for tasks". The agent looks in the catalog first, and a catalog app installs by itself. The change log shows it, and removing the app is its undo. For anything else the agent proposes the app's official image or repository: approve it in the task, and it goes on as in Guide: Bring your own app.

## Sign in to the new app as its admin

Many apps print a setup token or a first password when they start, and give admin rights to whoever enters it first.

1. Open the app's page from Apps.
2. Press **Show** to read the value the app printed, or **Copy** to copy it.
3. Open the app and enter it where it asks.

Note: only admins see this value. The cell's agents and assistants never get it.

## Good to know

- An app named like an earlier app that left data behind takes that data over. The change says so and counts as high risk, so look at it before you accept it.
- An app that is not in the catalog comes in as described in Guide: Bring your own app.

## If it does not work

- The tile shows a red message: read it and press **Try again**.
- The address is taken: another app or deploy already uses the catalog app's name or address. Remove or rename that one first.
- The app cannot be placed: read the message and ask the agent in the ask box what it needs. Machines are in Guide: Add a machine.

## Details

- What the cell gives an app: a certificate for its address that the cell keeps renewing; the cell's sign-in in front of it, or the app's own sign-in that takes the cell's accounts; a backup before every update; a database, a cache, a bucket for uploads, mail sent with a login of its own, the cell's models and a shared server for calls, as it needs them. The cell makes these and fills in the app's settings.
- A fence: an app reaches its own space in the cell, the internet on ports 80 and 443 and the few other ports it names, and the other services of the cell only if it asked for them. A broken or taken-over app cannot reach the rest of the cell. An update that breaks the app is rolled back.
- Only admins install, change and remove apps. Viewers and managers see an app's state; the inside of an app (containers, logs, events) is for admins. Every change of an app is kept in the change log (Guide: Decide what waits for you).
- An agent installs a catalog app by itself only when an admin asked for it, choosing at most its address. The daily summary mail to the admins lists it. It does not install by itself when an earlier app of that name left data behind: then it waits for an admin.
- Your own assistant (Guide: Connect your own assistant) can start a deploy the same way. A company app still waits for an admin in the console. A password or key the app needs is only ever entered by a person in the console.
- The app's page shows what the app printed, hidden, with the app's own words about it one press deeper. You do not need to read any log.
- Installs under way show above the list on Apps until they end. One that failed in the last day stays there so you can read why.
