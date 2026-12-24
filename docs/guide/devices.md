---
title: "Look after everyone's computers"
summary: "People add their computer by opening one file. Devices then shows whether each is safe, puts the company's apps and settings on it, and locks one that is lost or whose person left."
area: People and sign-in
order: 11
icon: desktop
page: /devices
---

Devices looks after the computers people work on. It shows whose each one is and whether it is safe, puts the company's apps on it, keeps it up to date, and locks it when it is lost or its person leaves.

Computers with Linux can join today: Ubuntu, Debian, Fedora and their relatives. Macs, Windows computers, iPhones and Android phones cannot join yet.

Devices are switched off until an admin switches them on. Until then no computer joins, and what a computer sends is thrown away.

## Someone lost their computer

Do this first, everything else can wait. You can do it for your own computer from any other one; an admin can do it for everyone's.

1. Open Devices, `https://console.{{domain}}/devices`. For your own computer press **Lost it?**; for someone else's click it and press **It is lost**.
2. Press **Lock it now**.

Result: its person is signed out everywhere at once, on the phone too, because nobody can tell which sign-in is on that computer. They sign in again on their other devices, and mail programs need a new password. A mail tells them why and what to do. The computer locks itself as soon as it is on and online: whoever is signed in is thrown out, nobody gets in any more, and its screen says that it was reported lost.

- If it turned up, click the computer and press **It turned up**. It unlocks within a minute of being on.
- Someone without a role does both on the start page, `https://start.{{domain}}/computer`: a slide on their computer's back locks it, sliding back unlocks it. The mail leads them there. A new password for a mail program comes from an admin.
- If it will not come back, an admin clicks it, presses **Erase it**, types its name and presses **Erase it for good**. Everything on it goes for good as soon as it is on and online, its person's own files too. Nothing brings them back. If the disk is encrypted, there is no hurry: nobody can read it without the password. If it is not, erase it at once and change the passwords that were saved on it, the office Wi-Fi's too.

A computer that never goes online again cannot lock or erase itself. The sign-ins on it are worthless all the same.

## Someone left: get their computer back

When you say goodbye to someone, their computer locks itself with their access: at that moment if it is on and online, else the next time it is (Guide: Remove a person, or bring them back). Nobody gets into it, and its screen asks to bring it back. It stays on Devices until it is here, so nothing is forgotten.

1. Once you have it, open Devices, `https://console.{{domain}}/devices`, and press **We have it back**, on top of the page or in the computer's sheet.
2. Switch the computer on. Within a minute it unlocks and leaves the list by itself.
3. To get at files on it you need its person's password for the computer. For its next person, install the system anew; they then add it as their own.

- If it will not come back, click it, press **Erase it**, type its name and press **Erase it for good**. Everything on it goes as soon as it is on and online. Nothing brings it back.
- If you installed it anew before it was on again, click it and press **Remove this computer**: it cannot tell any more that it is back.
- If the person comes back, bring back their account: their computer unlocks with it.
- A computer that is the person's own stays open if you say so in the goodbye, with the button that says it is theirs. It leaves the company's list instead.

## Switch devices on

You need an admin role.

1. Open Devices, a tab of Team and access.
2. Press **Switch it on**. The picture shows what a computer then tells, and what stays on it.

Result: everyone who signs in to the cell can add their own computers. Nothing happens on any computer until its owner adds it.

## Add your computer

Do this on the computer itself, signed in to the console there. You need its own password: the one you use to install software.

1. Open Settings and press **Your computers**, or open `https://console.{{domain}}/devices`.
2. Press **Add your computer**. Read what it does for you, what the company may do, and what nobody sees.
3. Check that the right system is chosen and press **Download**.
4. Open the file from Downloads and press Install. The computer asks for its own password.

Result: the page says that your computer is here. The company's apps come by themselves within minutes. It belongs to you, because you were the one signed in.

The file works for one computer and for one hour. Keep it to yourself: a computer that uses it is listed as yours. If you like the terminal better, press **Rather use a terminal** for a line that does the same.

## Put an app on everyone's computer

You need an admin role.

1. On Devices press **Add an app**.
2. Choose one of those most offices use, or type what it is called or what it should do.
3. Leave **Everyone**, or tap the groups whose people get it. Press **Put it on every computer**.

Result: computers that are on install it within minutes, the others as soon as they are. The tile says on how many it is. Click it to change who gets it, or press **Take it off again**: it goes from the computers the company put it on, files people made with it stay, and an app somebody installed themselves stays too.

The apps come from Flathub, the app store of Linux. The console asks it when you search; computers get the apps from it directly.

## What sets itself up

Under **Set up by itself**, an admin changes for all computers at once:

- **Updates**: the system and the company's apps update themselves each day while people go on working. On from the start. Some updates need a restart; the computer then says so.
- **The screen locks** after some minutes without anyone touching it, 10 from the start. This works on the desktops GNOME and KDE.
- **Office Wi-Fi**: press **Add it** and enter the name and password once. Every computer then knows it, and nobody types it again. The password stays in the cell and on the computers. A Wi-Fi where each person signs in with their own name is not supported. After you change the password on the router, press **Change** there and enter the new one: every computer gets it, except one that is lost or whose person has no account any more.

Computers follow within a minute of being on.

## When a computer is not safe

A computer is not safe when

- its disk is not encrypted: whoever finds it can read its files. Its person has 30 days to put it right.
- it had no update for 45 days: known holes are open. Its person has 14 days.
- it is lost: it is shut out at once.

Its person sees a notice on the screen and gets a mail that says what to do and by when, again three days before. After that, company apps and company mail do not open on this computer any more. Everything else on it works on, the sign-in and the console too. Once it is put right, the apps open again by themselves within a minute.

- For more time, or a computer that cannot be encrypted, an admin clicks it and presses **Let it in anyway**. **Put it under the rule again** ends that.
- If your company does not want this, an admin switches it off beside **When a computer is not safe**. A lost computer is locked all the same.

This stops a computer, not a person: they still sign in on their phone or another computer.

Linux encrypts the disk only while it is installed. To encrypt it later, save the files, install Linux again with encryption switched on, and copy the files back. The platform never does that by itself.

## See how the computers are

1. Open Devices. The line on top says whether something is to do. Everyone in the company is on the page with their computer, those that need a hand first; an outline is somebody without one, and **Invite** opens a ready mail to them.
2. Press **Encrypted**, **Up to date** or **Room left** to see whose computer is not.
3. Click a computer. Its sheet says what is wrong and what to do about it, which company apps it has, and what it could not do. **Show for technicians** has the model, the serial number and the exact version.
4. Press **Write to** with the person's name: a mail opens with what to do on their computer, ready to send.

A computer the cell has not heard from for 14 days is shown as quiet. That is not a fault: it may be in a drawer. Ask its person, and remove it when it is gone. A grey sign means the computer could not tell, which is not a fault either.

## Remove a computer

You can remove your own computers. An admin can remove everyone's. One that is reported lost, or whose person left, stays until it is back or erased.

1. Click the computer and press **Remove this computer**, then **Remove it**.
2. If you still have the computer, remove the program cell-device on it too, like any other program.

Result: it leaves the list, and what it told is deleted. The company's settings go from it, its apps stay. To bring it back, add it again.

## Switch devices off

1. Press **What a computer tells and does**, then **Switch devices off**, then **Switch off**. Before the first computer joined, **Switch devices off** stands right under the picture.

Result: what computers send is thrown away, none can join, and the company's settings go from every computer. Its apps stay, and a locked computer stays locked. Switched on again, everything is as before.

## What a computer tells, and what the company can do on it

Once a minute, a computer tells exactly this:

- its name, maker, model and serial number
- its system and version
- whether the disk is encrypted
- when the system was last updated, and whether a restart waits
- how much room the disk has left
- whether what the company set worked, such as its apps

It tells nothing about files, websites, messages, a person's own programs, keystrokes or where it is, and nobody sees its screen. The cell keeps only the latest answer, no history.

The company can do exactly this: install and remove its own apps, install updates, set when the screen locks, add the office Wi-Fi, close company apps on it, show a notice about that, lock it when it is lost or its person leaves, and erase it if it does not come back. For this the program runs with full rights on the computer. It is open source like the rest of the platform. Whoever runs the cell also decides which version of the program computers get, so a cell deserves the same trust as an IT department.

Admins, auditors and the cell's agents see every computer. Everyone else sees only their own, on the same page, with the same list.

## If it does not work

- The download leads back to Devices: the file is older than an hour or was used already. Press **Add your computer** again.
- "This kind of computer cannot join yet": it is not a Linux with Debian, Ubuntu, Fedora or a relative of them.
- An app says **Did not install**: click it to see on which computer and what the computer said. It tries again by itself. Often the disk is full.
- A lost computer still says that it locks once it is on: it was not online since. It locks the moment it is.

## Good to know

- Your assistant and the cell's agents can do all of this for you, with the rights you have: "my laptop was stolen", "put LibreOffice on everyone's computer", "whose laptop is not encrypted?" (`loseMyDevice`, `setDeviceApp`, `listDevices`), or "Jonas brought his laptop back" (`findDevice`). Before they erase a computer, they ask you.
