> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# See how full the storage is

See what takes room, what can go, how long the room lasts, and the one thing the cell recommends when it gets tight.

The apps keep their data on the machines' disks. When the disks are full, nothing more can be saved and backups fail, so the cell tells you early.

Everyone who can read the cell sees Storage; removing a copy or deleting what a removed app left is for admins.

## Read the page

1. Open Storage, `https://console.cell.example.com/storage`. The headline says how long the room lasts at the current growth, or that it runs short.
2. **Where the room goes** draws the disk of every machine to one scale, as full as it is: a disk twice as large is drawn twice as large. From the left lie the system and programs, then the apps with their logos, each as large as the room it takes; the rest is free. What people's own assistants keep is a part of its own. A disk with an orange edge is running short, and **Make room** under it shows the ways. Under each disk the same stands as a list. Press an app to see its files and its database and to open it, **System and programs**, or the name of the machine. A dashed outline belongs to a machine that does not answer. Backups lie outside the cell and take no room here.
3. **Show for technicians** lists each machine's disk and how fast it fills; the **Machines** tab shows their health, and the **Databases** tab the databases.
4. **How it grows** shows how full the disks are today, how much more it is each day and when they are full at that pace. **The last week** shows how they filled.

## Room for files

Some apps keep documents, uploads and recordings in one shared storage. **Room for files** shows how much of it is used and how much is free. It sizes itself: half of the disk, or what your hosted plan includes. It takes that room only as files come in, and a part of the disk always stays free for the databases and the system.

An admin can set another size:

1. Press **Room for files**, then **Change**. It also lists which apps keep how much.
2. Press **Change** again, choose **My own** and set the size. The line under it says what stays free. **Automatic** goes back to the size the cell picks.
3. Press **Save**. It applies within a minute; nothing restarts.

A smaller size deletes nothing. If the apps already keep more, they can read and delete files, but save nothing new until it fits again.

From 90 percent on, the cell warns the admins. Give the files more room here, or delete files in the apps.

## Clean up

**Clean up** shows what nobody uses any more, each with how much it frees:

- Copies opened from backups: **Remove** and then **Remove the copy** delete a copy and its data at once; the original app stays as it is.
- Data a removed app left: an app removed while keeping its data leaves its files and database in the cell for a reinstall. Each tile says whether it is in a backup. **Delete** and then **Delete the data** delete it for good; its backups stay, so it can come back from the newest.

The machines clear program images and finished jobs by themselves.

## When it gets tight

When the room lasts less than two weeks, or the disks are 85 percent full, the cell recommends one thing at the top, and Start says so too:

- If what removed apps left is enough to end the shortage and a backup still holds it, the cell recommends deleting that. It says which apps, how much it frees and how long the room lasts after it. Press **Delete** with the size, and the data goes; its backups stay. **Other ways** shows the rest.
- If only one machine runs short and others have room, it recommends moving the app that takes the most there. **Move it for me** hands that to an agent.
- Otherwise it recommends another machine.

Earlier, when every machine is 75 percent full, no new app fits any more, while what runs keeps its room. **Room for a new app** then says what makes room again: cleaning up where that is enough, otherwise another machine.

Before it gets tight, **More room** under **How it grows** opens the ways. They stand side by side, each with what it costs and, while the disks fill, **The room then lasts**:

- **Another machine**: its disk adds to the cell's. On a hosted plan it shows the price a month and the disk your host names, and **Open your plan** leads to your plan's page; without a price from the host the cell says it knows none. Elsewhere **Add a machine** leads to Machines ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)).
- **Clean up**: costs nothing and frees what **Clean up** lists. **Show them** leads there. With nothing to clean up, **Look for me** asks an agent what nobody needs any more, and it asks you before anything goes.

## Details

- How full the disks are and how fast they fill come from the cell's own measurements of the last 7 days. The page names a date only when the disks fill steadily.
- What each app takes is what its volumes hold on the disks, measured by the cell's storage. A cell without that storage measures no app; the page then shows the room each app set aside instead.
- What people delete in an app frees the machine's disk in the night after, not at once.
- The room for files lies on one machine's disk; a second machine does not add to it. A cell without the cell's own disk storage shows no room for files.
- Agents and scripts use `capacity`, `nodeUsage`, `getStorage`, `setFileRoom` and `removeLeftover`.
