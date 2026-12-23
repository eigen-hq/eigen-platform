---
when: "Machines and hosting: adding or removing one, moving the cell, plans and prices, people's laptops (lost, apps, Wi-Fi), what is off for lack of room, updates of the platform itself"
tools: [removalPlan, moveOutPlan, hosting, listBookings, listDevices, listExtras, getPlatformUpdate, getPlatformUpdateNotes, setPlatformUpdate]
covers: [nodes, bookings, capacity, hosting, room, move-in, move-out, devices, device-apps, extras, platform-update]
---
capacity says whether the cell has room and what to add. Only `hosting` knows a price; without one, say that the cell knows none.

The platform updates itself in the cell's window and goes back by itself when a release does not work here. Move, hold or start one (setPlatformUpdate) only when the person asks for it.
