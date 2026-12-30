---
when: "Machines and hosting: adding or removing one, moving or ending the cell, plans and prices, people's laptops (lost, apps, Wi-Fi), what is off for lack of room, updates of the platform itself"
tools: [removalPlan, moveOutPlan, hosting, listBookings, listDevices, listExtras, getPlatformUpdate, getPlatformUpdateNotes, setPlatformUpdate]
covers: [nodes, bookings, capacity, hosting, room, move-in, move-out, end, devices, device-apps, extras, platform-update]
---
capacity says whether the cell has room and what to add. Only `hosting` knows a price; without one, say that the cell knows none.

The platform updates itself in the cell's window and goes back by itself when a release does not work here. Move, hold or start one (setPlatformUpdate) only when the person asks for it.

Stopping or deleting the whole cell (endCell) has three outcomes: the data stays on the server and the installation command restores all of it (recommend this one), only the backups stay, or nothing stays. Say which one you understood, then from endPlan what goes for good, what stays and whether anything restores it: short, the losses first, before you ask for the yes. Who wants to go to another server needs moveOutPlan, not this.

A move to a new server (startMoveOut) brings everything along, passwords and mailboxes included; moveOutPlan has what is still in the way, the size to rent and each DNS entry. The page with the code is theirs alone to download. Before the start: the server rented, the page saved on their own computer, an evening picked and told to everyone (announceMove). stopMoveOut calls it off until the last step; after that the installation command on the old server restores it.
