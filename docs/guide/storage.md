---
title: "See how full the storage is"
summary: "See what takes room, how long the room lasts, and the two ways to more room when it gets tight."
area: Machines and health
order: 8
icon: disk
page: /storage
---

The apps keep their data on the machines' disks. When the disks are full, nothing more can be saved and backups fail, so the cell tells you early.

Everyone who can read the cell sees Storage; removing a copy is for admins.

## Read the page

1. Open Storage, `https://console.{{domain}}/storage`. The headline says how long the room lasts at the current growth, or that it runs short.
2. **Where the room goes** shows how full the disks are, how they filled over the last days, and the room each app set aside for its data, twice for an app that keeps a second copy.
3. **On each machine** shows each machine's disk and how fast it fills. **Machines** leads to their health.
4. Admins also see **Databases**, the biggest ones first.

## When it gets tight

When the room lasts less than two weeks, or the disks are 85 percent full, **Two ways to more room** shows at the top. **More room** further down always shows them:

- **Another machine**: its disk adds to the cell's. **Add a machine** leads to Machines (Guide: Add a machine); on a hosted plan, **Open your plan** leads to your plan's page.
- **Clean up**: copies opened from backups take room until they are removed. **Show them** leads to **Clean up**, where **Remove** and then **Remove the copy** delete a copy and its data at once; the original app stays as it is. Without copies, **Look for me** asks an agent what nobody needs any more, and it asks you before anything goes.

## Details

- How full the disks are and how fast they fill come from the cell's own measurements of the last 7 days. The page names a date only when the disks fill steadily.
- The room per app is what it set aside for its data, not what it uses so far.
- Agents and scripts use `capacity` and `nodeUsage`.
