---
title: "What runs only while there is room"
summary: "Malware scan, voice input and read aloud: when they run, and how to turn them on or off."
area: Machines and health
order: 6
icon: server
page: /machines
---

Your apps get the memory first. Three services of the cell run only where memory is left for them: **Malware scan** (files and mail), **Voice input** (the microphone in the ask box) and **Read aloud** (my answers, spoken). A new cell starts without them: the malware scan comes with the first mailbox or the first app that has its files checked, the other two once you pick them in the first setup, press **Turn on**, or install an app that needs them. On a small server some of them then wait. That is no fault, and everything else works.

## Turn them on or off

1. Open Machines and press **Runs while there is room**. Each of the three says whether it runs, waits or is off, and what you go without meanwhile.
2. A waiting one starts by itself once a machine has room with a fifth of its memory to spare: after you add a machine, or remove an app nobody needs.
3. To have it at once, press **Turn on anyway**, read what it means for your apps, and press **Turn it on anyway**. It shows only where a machine has the memory at all.
4. To do without it, press **Turn off** (or **Go without it** while it waits). **Turn on** brings it back.

Result: within a minute or two the row says how it is. What you chose stays, also after an update: only you change it. What you did not choose the cell decides: when the apps on a machine need the room, voice input and reading aloud stop and wait again.

## Good to know

- When memory is short, the malware scan goes before voice input, and voice input before reading aloud. On a server of 8 GB alone, none of the three may find room; from 16 GB on, all three run beside a handful of apps.
- The cell runs only what is used. Its mail server, its file storage for apps and its call server also start with the first app or person that needs them, and stop again when nobody does.
- Backups, restores and updates never wait for memory: the cell's own work fits also on a machine that is full.
- Agents and people's assistants read this with `listExtras`. An admin sets it (`setExtra`; the malware scan with `setMalwareScanner`).
