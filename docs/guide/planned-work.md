> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Plan work on a machine

Tell the cell before you upgrade a machine or your hoster works on it, so it does not take the work for a breakdown.

Before you upgrade a machine's system (such as Ubuntu 24.04 to 26.04), let your hoster do maintenance or swap a disk, tell the cell first, so it does not take your work for a breakdown.

Before you start: you need an admin role.

## Plan the work

1. Open Machines, `https://console.cell.example.com/machines`, and tap the machine.
2. Press **Planned work** and pick how long: 1, 2, 4 or 8 hours.
3. Press **Start**.

Result: the machine says "Until 14:00, set by" and your name, and the picture marks it **planned work**. Start names the planned work in its headline and lists what waits for it.

To change it, press **One hour more** to extend it or **End now** to end it.

## Try a system upgrade safely

1. Plan work on the machine for 2 hours.
2. Run the upgrade on the machine, such as `do-release-upgrade` on Ubuntu, and let it reboot.
3. Check the machine: the mark goes away by itself, or press **End now** once it is.

## Keep the machine's own system up to date

The cell updates itself and the apps. The system of a machine, such as Ubuntu, updates itself, and the cell tells you when that does not work:

- "does not update its system by itself": run `sudo apt-get install -y unattended-upgrades && sudo dpkg-reconfigure -plow unattended-upgrades` on the machine and answer Yes. If the warning is still there an hour later, run `sudo systemctl enable --now apt-daily.timer apt-daily-upgrade.timer`; `apt-config dump APT::Periodic` shows what else holds the updates back.
- An update that works only after a restart gets it by itself, in the update window ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)). One machine restarts at a time, only while everything is well and no backup, change or restore runs. Its apps are away for a few minutes. To do it by hand instead, open Updates, press **Update window** and choose **By hand** under **Restarts of your machines**.
- "waits for a restart": an update has waited more than 14 days for its restart, because you do it by hand or no night was quiet. Until then the old version runs, with holes that are known by now. Restart the machine at a quiet hour, with the restart button at your hosting provider or with `sudo reboot` on the machine. The apps on it are away for a few minutes, and the cell sees that it is planned.
- "Nothing sets the clock": the machine's time drifts, and once it is half a minute off, the codes from people's phones no longer fit at the sign-in. Run `sudo apt-get install -y systemd-timesyncd && sudo timedatectl set-ntp true` on the machine. If the warning is still there an hour later, its time service gets no answer: let UDP port 123 out in the firewall of your hosting provider or office.

## Good to know

- Until it ends, the cell neither restarts nor reboots the machine. What fails on it shows as planned work: no problem on Overview, no task for the ops agent, no mail.
- It ends by itself, at most 24 hours after you set it, so a forgotten one does not switch the cell's care off for good.
- A machine that ran for most of a year without a restart renews the certificates its Kubernetes signs in with, early one morning between 5 and 6 by its own clock. The apps go on; the console may be away for a minute.
- The cell sees two kinds of planned work by itself. **updating**: a package update runs on the machine, such as an automatic security update or an upgrade you started. **restarting**: the machine shuts down or reboots.

## If it does not work

- The admins' mail says the planned work ran out: the machine was still not well when it ended. The cell counts the failure again after its usual grace and heals it as usual.

## Details

- What planned work holds: the machine not ready, its containers, and while it is away the cell's own services and storage that wait for it. An app on the machine that does not answer mails nobody either, and the cell runs no restore test. The small program on the machine that restarts the cell's software, and reboots the machine when it hangs, does nothing meanwhile.
- The usual grace for a machine that does not answer is 2 minutes.
- **updating** is seen by the lock the package manager holds. The cell never restarts or reboots the machine during it, as that could break the update; after 2 hours failures count again, and the admins hear of them. **restarting** is a shutdown or reboot you typed, or one an update scheduled within the next 30 minutes; the cell waits up to 10 minutes for the machine to come back.
- The public uptime check answers `planned` while planned work explains a failure ([Get warnings by mail or chat](https://get.eigen-platform.com/docs/guide/warnings.md)).
- Scripts use `planMachine` and `endPlanned`; on the server, `cellctl planned <machine> 2h` and `cellctl planned <machine> end` do the same. Agents see planned work in `listNodes` and `cellHealth`, and set it only when an admin asks for just that, since it silences the cell's care.
