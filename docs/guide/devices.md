---
title: "See everyone's computers"
summary: "People add their own computer with one line; Devices then shows who has which one, and whether it is encrypted, up to date and has room left."
area: People and sign-in
order: 11
icon: desktop
page: /devices
---

Devices shows the computers people work on: whose each one is, and whether its disk is encrypted, its system is up to date and there is room left. An orange sign is something to do. Everything else is fine.

Computers with Linux can join today: Ubuntu, Debian, Fedora and their relatives. Macs, Windows computers, iPhones and Android phones cannot join yet.

Devices are switched off until an admin switches them on. Until then no computer joins, and what a computer sends is thrown away.

## Switch devices on

You need an admin role.

1. Open Devices, `https://console.{{domain}}/devices`, a tab of Team and access.
2. Press **Switch it on**. The picture shows what a computer then tells, and what stays on it.

Result: everyone who signs in to the cell can add their own computers. Nothing happens on any computer until its owner adds it.

## Add your computer

Do this on the computer itself, signed in to the console there. You need its own password: the one you use to install software.

1. Open Settings and press **Your computers**, or open `https://console.{{domain}}/devices`.
2. Press **Add your computer**, then **Get my line**.
3. Press **Copy**, paste the line into the computer's terminal and press Enter. It asks for the computer's own password.

Result: the page says that your computer is here, and about a minute later what it told. It belongs to you, because you were the one signed in.

The line works for one computer and for one hour. Keep it to yourself: a computer that uses it is listed as yours. For another computer, get another line.

## See how the computers are

1. Open Devices. The line on top says whether something is to do. Everyone in the company is on the page with their computer, those that need a hand first; an outline is somebody without one, and **Invite** opens a ready mail to them.
2. Press **Encrypted**, **Up to date** or **Room left** to see whose computer is not.
3. Click a computer. Its sheet says what is wrong and what to do about it, then encryption, updates and room, each with its sign. **Show for technicians** has the model, the serial number and the exact version.
4. Press **Write to** with the person's name: a mail opens with what to do on their computer, ready to send.

What the orange signs mean:

- The disk is not encrypted: whoever finds the computer can read its files. Linux encrypts the disk only while it is installed, so the person saves their files and installs it again with encryption switched on.
- No system update for more than 45 days: open the system's updates and install them.
- Updates wait for a restart: restart the computer.
- The disk is almost full: updates may not fit any more. Delete what is not needed.

A computer the cell has not heard from for 14 days is shown as quiet. That is not a fault: it may be in a drawer. Ask its person, and remove it when it is gone.

A grey sign means the computer could not tell. That is not a fault either.

## Remove a computer

You can remove your own computers. An admin can remove everyone's.

1. Click the computer and press **Remove this computer**. The sheet shows a line that also takes the reporting off the computer.
2. Run that line on the computer if you still have it, then press **Remove it**.

Result: it leaves the list, and what it told is deleted. If the line was not run, the computer keeps trying to report, and the cell refuses it. To bring it back, add it again.

## Switch devices off

1. Press **What a computer tells**, then **Switch devices off**, then **Switch off**.

Result: what computers send is thrown away, and none can join. The list stays as it is. Switched on again, the computers that joined report as before.

## What a computer tells, and what it does not

Once a minute, a computer tells exactly this:

- its name, maker, model and serial number
- its system and version
- whether the disk is encrypted
- when the system was last updated, and whether a restart waits
- how much room the disk has left

It tells nothing about files, websites, programs, keystrokes or where it is. The question is written on the computer when it joins, in `/etc/osquery/osquery.conf`, where its owner can read it. The cell cannot ask a different one later. The cell also keeps when the computer joined and when it last reported. It keeps only the latest answer, no history.

Admins, auditors and the cell's agents see every computer. Everyone else sees only their own, on the same page, with the same list of what it tells.

The program that answers is osquery, which is open source. The line downloads it from its makers' page on GitHub and checks that the file is the expected one.

## If it does not work

- "this code does not work any more": the line was used already, or is older than an hour. Get a new one.
- "your company has not switched devices on": ask an admin to do it.
- "osquery is already on this computer, set up by someone else": another service uses the same program there. Nothing was changed. Ask whoever set it up.
- "this computer cannot join yet": it is not a Linux with Debian, Ubuntu, Fedora or a relative of them.

## Good to know

- The cell cannot change anything on a computer: it cannot lock it, erase it, install anything on it or see its screen.
- When someone leaves the company, their computers stay on the list until you remove them, so you still see what has to come back.
- Your assistant and the cell's agents can answer "whose laptop is not encrypted?" with what you may see yourself (`listDevices`, `listMyDevices`).
