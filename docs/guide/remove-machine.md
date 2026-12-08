---
title: "Remove a machine"
summary: "Take a machine out of the cell without losing data, or tell the cell one is gone for good."
area: Machines and health
order: 5
icon: trash
page: /machines
---

Take a machine out of the cell to replace an old server, to downsize, or when your hoster retires it. Its apps and their data move to the other machines first. If a machine is dead and will not come back, tell the cell it is gone instead.

Before you start: you need an admin role, and the machine must be running and ready. To replace a machine, add the new one first (Guide: Add a machine).

## Remove a machine

1. Open Machines, `https://console.{{domain}}/machines`, and press **Remove** on the machine's card.
2. Read the plan: how long it takes, how much data is copied, which apps move and where, and the risks, such as an app with data and no backup.
3. Press **Yes, remove** with the machine's name to start.
4. Wait. The card shows "Leaving, since ..." with how many apps and how much data are left. Each app restarts once on another machine, so it is briefly down.

Result: when everything has moved off, the machine leaves the list within a minute or two. Cancel it at your hoster: it holds nothing of the cell any more, and the cell holds no access to it.

Tip: changed your mind? **Keep this machine** stops the removal until its last step has begun. What moved stays where it went.

## A machine that is gone for good

Use this when a machine burned, your hoster deleted it, or it will not come back.

1. Wait until its card has said **not ready** for 30 minutes.
2. Press **Machine is gone** on its card.
3. Press **Yes, it is gone** to confirm.

Result: its apps start on the other machines. An app whose data lived only on that machine is restored from its newest completed backup, by itself. An app with a second copy of its data keeps it.

Warning: data that lived only on the dead machine and has no backup is lost: it starts empty. The change says what is gone. Backups are why this matters: Guide: Set where backups go.

## If it does not work

- The card shows a reason in place of the plan: it is the server, which can never be removed; it is not ready (declare it gone instead); an app's placement allows no other machine (Guide: Choose where an app runs); or the apps' memory or data do not fit on the others (add a machine). Fix that and look again.
- **Machine is gone** is missing: it appears only after 30 minutes not ready, and never for the server or a ready machine.
- Moving an app failed after you declared a machine gone: press **Declare gone again** to retry.

## Details

- The plan's time is a guess: 2 minutes plus the data at about 30 MiB a second. Its risks also name an app that loses its second copy or keeps only one machine it may run on.
- During a removal the cell stops putting work on the machine, moves its apps and the copies of their data, and then stops the cell's software on it.
- A restore after a machine is gone is a change named `moved-<app>-<time>`. Data on another machine stays as it is. To bring back data by hand, see Guide: Bring data back from a backup.
- A machine declared gone that comes back takes work again and leaves the gone list.
- Removing a machine is an admin's decision. Agents read the plan (`removalPlan`) but do not remove.
