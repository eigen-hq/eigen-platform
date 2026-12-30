> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Stop or delete the cell

Stop the whole cell and keep its data for later, empty the server and keep the backups, or delete everything for good. And how it comes back.

Use this when the company does not need the cell for a while, sets its server up anew, or wants everything gone. One question decides it: what should stay? To go to another server, move instead ([Move the whole cell to a new server, or leave for good](https://get.eigen-platform.com/docs/guide/move-or-leave.md)).

| What stays | What goes | How it comes back |
|---|---|---|
| **All data** (recommended) | Only the running cell: apps, sign-in, mail and console stop | One command on the same server, months later too |
| **Only the backups** | The cell and all data on its servers | On any server, with the emergency sheet ([Restore a lost cell](https://get.eigen-platform.com/docs/guide/lost-cell.md)) |
| **Nothing** | The backups, the exports and the copies in other places too | Not at all |

Before you start: you need an admin role. Tell people first, since it ends for everyone.

## Stop or delete it

1. Open Backups, `https://console.cell.example.com/backups`, press **Leave, stop or delete** and there **Stop or delete it**.
2. Choose under **What should stay?** and press **Continue**. Nothing has happened yet.
3. Read what you are about to do: what is **Gone for good** or only stops, what **Stays**, and what restores the cell. With **All data**, copy the command that restores it and keep it: this page goes away with the cell. **Back** changes your choice.
4. Take along what stands under **Save first**. With **Only the backups** it is the emergency sheet, which holds the only key to them: without a current one the cell does not end, unless you tick that nobody has to open the backups again. With **Nothing** it is a copy of everything as one download; press **Make a new one** if the last is old.
5. Type the cell's address, then press **Stop the cell**, **Delete it, keep the backups** or **Delete everything for good**.

Result: within a few minutes sign-in, every app and the console are away. If something keeps the platform from it, the cell goes on and the page says why.

You can also ask in the ask box or your own assistant, for example "shut the platform down, but keep the data". It says what is lost for good, what stays and how it comes back, and waits for your approval (`endPlan`, `endCell`).

## Restore a stopped cell

1. Sign in to the cell's server as root.
2. Run the command from the page, the same that installed the cell:

   ```bash
   curl -fsSL https://get.eigen-platform.com | bash
   ```

Result: the cell starts with everyone's accounts and passwords, every app, all data and what you had set. It takes the newest release. When newer releases came out meanwhile, the data is brought up to them step by step, as with every update. If the database has a new major version by then, the data moves to it by itself, minutes after the start. Machines that joined the cell come along by themselves once they are on. If the address leads elsewhere by now, point it back to the server first.

## What it costs while it is stopped

The data lies on your server, so you pay the server, and the storage of the backups. No new backups are made meanwhile. If the server ends, its data ends with it: then the backups restore the cell, up to the day you stopped it.

## On the server itself

If the console does not open any more, do the same on the server:

```bash
sudo cell-remove
```

It asks what should go. Without questions: `sudo cell-remove --keep-data --yes`, `--purge --yes` or `--purge-backups --yes`. `sudo cell-remove --check` only looks and changes nothing. After a stop, `sudo cell-remove --purge` deletes the data that was kept. Before it deletes a running cell, it says whether anybody made the emergency sheet; type `key` there to see the place and the key of the backups on your screen.

## If it does not work

- The page says the storage did not delete all of the backups: the cell is still here. Often the storage protects them for some time (object lock), or its login may not delete. Change that there, or choose **Only the backups**.
- The page says the address leads to another server: you moved, and the new cell uses these backups. Choose **Only the backups**.
- The page says the platform was updating itself: wait until the update is through and try again.
- The installation says the data has the format of a newer version: you named an older release. Leave the version out, and it takes the newest. Nothing was changed.
- You want a new, empty cell on this server: delete the kept data first with `sudo cell-remove --purge`, then install.

## Details

- A host's cell ends with your plan at the host. The page leads there.
- Not deleted, because they are not the cell's: the rented servers, the storage's bucket itself, your domain and its DNS records. End them where you got them.
- Your address from a naming service stays the cell's. Its records go after 30 days without the cell and come back with it.
- **Nothing** deletes the backups first and the server last. So a storage that refuses never leaves you with a deleted server and forgotten backups.
- To remove one app instead, with or without its data, see [Remove an app](https://get.eigen-platform.com/docs/guide/remove-app.md).
