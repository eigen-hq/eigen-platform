> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Remove an app

Take an app out of the cell, and choose whether its data stays.

Remove an app when nobody needs it any more. You choose whether its data stays in the cell or goes with it.

Before you start: you need an admin role. The owner of a personal app removes it the same way.

## Remove the app

1. Open the app's page from Apps, `https://console.cell.example.com/apps`, and go to **When you no longer need it** near its end.
2. Press **Remove** beside **Remove it, keep the data**, or **Remove and delete** beside **Remove it and delete the data**. A personal app or a copy of an app has only the second: its data always goes with it.
3. Confirm. The console asks once more ("Yes, remove ..."). That is the approval, so the removal starts at once.

Result: the app is gone. The cell backed a company app up first, and its backups stay in the backup target either way ([Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md)). A personal app has no backups.

Warning: **Remove and delete** deletes the app's data in the cell, and that cannot be undone.

## Good to know

- With **Remove it, keep the data**, the data stays in the cell. An app you install later under the same name takes it over.
- Ask an agent to remove an app and it does, at once; the data stays, so installing it again restores it. A removal it suggests itself waits for you, and so does deleting the data for good.

## If it does not work

- The removal is refused: it would hurt another app. A database of the cell ([Reach an app's database from outside](https://get.eigen-platform.com/docs/guide/databases.md)) cannot go while apps still use it. Remove those apps first.
- **Remove and delete** stops because the backup before it failed: nothing was deleted. Choose **Remove it, keep the data**, which works for a broken app too. If you are sure that nobody needs the data, delete it afterwards under Storage.
- The app is still there: the removal still runs or failed. After an hour the change ends and says so, and the cell keeps trying. Open it under Changes, `https://console.cell.example.com/changes`.

## Details

- Agents remove an app with `removeApp`. With the data deleted too, it waits for a person, because that cannot be undone. The question says first, from the platform itself and not from the agent, what is deleted, whether a backup is made before, and which backups stay.
