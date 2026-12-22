---
title: "Remove an app"
summary: "Take an app out of the cell, and choose whether its data stays."
area: Apps
order: 2
icon: trash
page: /apps
---

Remove an app when nobody needs it any more. You choose whether its data stays in the cell or goes with it.

Before you start: you need an admin role. The owner of a personal app removes it the same way.

## Remove the app

1. Open the app's page from Apps, `https://console.{{domain}}/apps`, and go to **When you no longer need it** near its end.
2. Press **Remove, keep the data** or **Remove and delete the data**. A personal app or a copy of an app has only **Remove it and its data**: its data always goes with it.
3. Confirm. The console asks once more ("Yes, remove ...").
4. Approve the removal under Changes, `https://console.{{domain}}/changes`. It waits there until an admin approves it, also when an admin asked for it. Only a person's own personal app goes at once.

Result: the app is gone. The cell backed a company app up first, and its backups stay in the backup target either way (Guide: Set where backups go). A personal app has no backups.

Warning: **Remove and delete the data** deletes the app's data in the cell, and that cannot be undone.

## Good to know

- With **Remove, keep the data**, the data stays in the cell. An app you install later under the same name takes it over.
- Ask an agent to remove an app and it does, at once; the data stays, so installing it again brings it back. A removal it suggests itself waits for you, and so does deleting the data for good.

## If it does not work

- The removal is refused: it would hurt another app. A database of the cell (Guide: Reach an app's database from outside) cannot go while apps still use it. Remove those apps first.
- The app is still there: the removal waits for an approval under Changes.

## Details

- Agents remove an app with `removeApp`. With the data deleted too, it waits for a person, because that cannot be undone.
- An admin's removal of someone else's personal app is a change that waits for approval like any other.
