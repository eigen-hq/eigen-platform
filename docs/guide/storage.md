---
title: "See how full the storage is"
summary: "See what takes room, what can go, how long the room lasts, and the two ways to more room when it gets tight."
area: Machines and health
order: 8
icon: disk
page: /storage
---

The apps keep their data on the machines' disks. When the disks are full, nothing more can be saved and backups fail, so the cell tells you early.

Everyone who can read the cell sees Storage; removing a copy or deleting what a removed app left is for admins.

## Read the page

1. Open Storage, `https://console.{{domain}}/storage`. The headline says how long the room lasts at the current growth, or that it runs short.
2. **Where the room goes** draws the whole storage as one vessel: the higher the liquid, the fuller it is. Each app floats in it as a bubble, what removed apps left lies on the ground, and the liquid itself is the system and programs. Above it stands what is free and how long it lasts. Press a bubble to see its files and its database and to open its app. Backups lie outside the cell and take no room here.
3. **Show for technicians** lists each machine's disk and how fast it fills; the **Machines** tab shows their health, and the **Databases** tab the databases.
4. **How it grows** shows how full the disks are today, how much more it is each day and when they are full at that pace. **The last week** shows how they filled.

## Clean up

When something can go, an offer at the top says so; **Clean it up** leads to the list. **Clean up** shows what nobody uses any more, each with how much it frees:

- Copies opened from backups: **Remove** and then **Remove the copy** delete a copy and its data at once; the original app stays as it is.
- Data a removed app left: an app removed while keeping its data leaves its files and database in the cell for a reinstall. Each tile says whether it is in a backup. **Delete** and then **Delete the data** delete it for good; its backups stay, so it can come back from the newest.

The machines clear program images and finished jobs by themselves.

## When it gets tight

When the room lasts less than two weeks, or the disks are 85 percent full, **Two ways to more room** shows at the top. Before that, **More room** under **How it grows** opens them. They stand side by side, each with what it costs and, while the disks fill, **How long the room lasts after it**:

- **Another machine**: its disk adds to the cell's. On a hosted plan it shows the price a month and the disk your host names, and **Open your plan** leads to your plan's page; without a price from the host the cell says it knows none. Elsewhere **Add a machine** leads to Machines (Guide: Add a machine).
- **Clean up**: costs nothing and frees what **Clean up** lists. **Show them** leads there. With nothing to clean up, **Look for me** asks an agent what nobody needs any more, and it asks you before anything goes.

## Details

- How full the disks are and how fast they fill come from the cell's own measurements of the last 7 days. The page names a date only when the disks fill steadily.
- What each app takes is what its volumes hold on the disks, measured by the cell's storage. A cell without that storage measures no app; the page then shows the room each app set aside instead.
- Agents and scripts use `capacity`, `nodeUsage`, `getStorage` and `removeLeftover`.
