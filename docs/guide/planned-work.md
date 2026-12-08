---
title: "Plan work on a machine"
summary: "Tell the cell before you upgrade a machine or your hoster works on it, so it does not take the work for a breakdown."
area: Machines and health
order: 4
icon: clock
page: /machines
---

Before you upgrade a machine's system (such as Ubuntu 24.04 to 26.04), let your hoster do maintenance or swap a disk, tell the cell first, so it does not take your work for a breakdown.

Before you start: you need an admin role.

## Plan the work

1. Open Machines, `https://console.{{domain}}/machines`, and press **Plan work** on the machine's card.
2. Pick how long: 1, 2, 4 or 8 hours. The card shows until when.
3. Press **Start planned work**.

Result: the card says "Planned work until 14:00, set by" and your name, and its tag reads **planned work**. Overview names the planned work in its headline and lists what waits for it.

To change it, press **One hour more** to extend it or **End now** to end it.

## Try a system upgrade safely

1. Plan work on the machine for 2 hours.
2. Run the upgrade on the machine, such as `do-release-upgrade` on Ubuntu, and let it reboot.
3. Check the card: the tag goes back to ready, or press **End now** once it is.

## Good to know

- Until it ends, the cell neither restarts nor reboots the machine. What fails on it shows as planned work: no problem on Overview, no task for the ops agent, no mail.
- It ends by itself, at most 24 hours after you set it, so a forgotten one does not switch the cell's care off for good.
- The cell sees two kinds of planned work by itself. **updating**: a package update runs on the machine, such as an automatic security update or an upgrade you started. **restarting**: the machine shuts down or reboots.

## If it does not work

- The admins' mail says the planned work ran out: the machine was still not well when it ended. The cell counts the failure again after its usual grace and heals it as usual.

## Details

- What planned work holds: the machine not ready, its containers, and while it is away the cell's own services and storage that wait for it. An app on the machine that does not answer mails nobody either, and the cell runs no restore test. The small program on the machine that restarts the cell's software, and reboots the machine when it hangs, does nothing meanwhile.
- The usual grace for a machine that does not answer is 2 minutes.
- **updating** is seen by the lock the package manager holds. The cell never restarts or reboots the machine during it, as that could break the update; after 2 hours failures count again, and the admins hear of them. **restarting** is a shutdown or reboot you typed, or one an update scheduled within the next 30 minutes; the cell waits up to 10 minutes for the machine to come back.
- The public uptime check answers `planned` while planned work explains a failure (Guide: Get warnings by mail or chat).
- Scripts use `planMachine` and `endPlanned`; on the server, `cellctl planned <machine> 2h` and `cellctl planned <machine> end` do the same. Agents see planned work in `listNodes` and `cellHealth`, but do not set it: it silences the cell's care, so it stays with a person.
