> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Remove a machine

Take a machine out of the cell without losing data, or tell the cell one is gone for good.

Take a machine out of the cell to replace an old server, to downsize, or when your hoster retires it. Its apps and their data move to the other machines first. If a machine is dead and will not come back, tell the cell it is gone instead.

Before you start: you need an admin role, and the machine must be running and ready. To replace a machine, add the new one first ([Add a machine](https://get.eigen-platform.com/docs/guide/machines.md)).

## Remove a machine

1. Open Machines, `https://console.cell.example.com/machines`, and tap the machine.
2. Under **Let it go**, press **See what happens**.
3. Read the plan: how long it takes, how much data is copied, how many apps move, and the risks, such as an app with data and no backup.
4. Press **Empty it and let it go** to start.
5. Wait. The picture marks it **leaving** and counts how much data is still to move; tapped, it shows **Being emptied**. Each app restarts once on another machine, so it is briefly down.

Result: when everything has moved off, the machine leaves the list within a minute or two. Cancel it at your hoster: it holds nothing of the cell any more, and the cell holds no access to it. A machine you booked on a hosted plan needs no canceling: your host hears of it, deletes it and its cost ends.

Tip: changed your mind? **Keep it** stops the removal until its last step has begun. What moved stays where it went.

## A machine that is gone for good

Use this when a machine burned, your hoster deleted it, or it will not come back.

Before that, look at it: is it turned on and online? If you rent it, restart it on your provider's page. That often restores it within minutes, and nothing has to move.

1. Wait until it has said **does not answer** for 30 minutes. The agent then says so on top of Machines.
2. Tap the machine, and under **Gone for good?** press **It is gone**.
3. Read what happens and press **It is gone for good** to confirm.

Result: its apps start on the other machines. An app whose data lived only on that machine is restored from its newest completed backup, by itself. An app with a second copy of its data keeps it.

Warning: data that lived only on the dead machine and has no backup is lost: it starts empty. The change says what is gone. Backups are why this matters: [Set where backups go](https://get.eigen-platform.com/docs/guide/backups.md).

## If it does not work

- **It cannot go yet** shows a reason in place of the plan: it is the server, which can never be removed; it is not ready (declare it gone instead); an app's placement allows no other machine ([Choose where an app runs](https://get.eigen-platform.com/docs/guide/placement.md)); or the apps' memory or data do not fit on the others (add a machine). Fix that and look again.
- **It is gone** is missing: it appears only after 30 minutes away, and never for the server or a ready machine.
- Moving an app failed after you declared a machine gone: tap it and press **Declare gone again** to retry.

## Details

- The plan's time is a guess: 2 minutes plus the data at about 30 MiB a second. Its risks also name an app that loses its second copy or keeps only one machine it may run on.
- During a removal the cell stops putting work on the machine, moves its apps and the copies of their data, and then stops the cell's software on it.
- A restore after a machine is gone is a change named `moved-<app>-<time>`. Data on another machine stays as it is. To restore data by hand, see [Restore data from a backup](https://get.eigen-platform.com/docs/guide/restore.md).
- A machine declared gone that comes back takes work again and leaves the gone list.
- Removing a machine is an admin's decision. Agents read the plan (`removalPlan`) but do not remove.
