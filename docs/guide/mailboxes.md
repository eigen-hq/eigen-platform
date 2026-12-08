---
title: "Mailboxes for your people"
summary: "Give people a mailbox on the cell, connect their mail apps with a password per device, and know what happens when they leave."
area: Mail
icon: mail
page: /organization
---

A mailbox is a person's own inbox on the cell's mail server. Each person gets the address `username@{{domain}}` (their username at the cell's mail domain, or at your company's own domain once you moved mail to it: Guide: Your own mail domain). People read and send mail in any mail app: Apple Mail, Outlook, Thunderbird, a phone's mail app. Mailboxes are in Organization, `https://console.{{domain}}/organization`, section **Mailboxes** (admins). They exist only on a cell with its own mail server, and need system mail set up on it first (Guide: System mail and mail health).

A cell behind NAT, without a public address of its own, has no own mail server and no mailboxes.

## What to set up once

The DNS records and the provider's port 25 and PTR are in Guide: System mail and mail health. For mailboxes, on top of them:

- Open inbound TCP 25, 465 and 993 in your provider's firewall and the server's own: 25 receives mail from other servers, 465 sends from mail apps, 993 reads mail in mail apps. The console cannot see your firewall from inside the cell.
- Set the MX record `{{domain}} MX 10 mail.{{domain}}` (or your own mail domain's MX), so other servers find your mail server.

Check the ports from another computer, not from the server: `nc -vz mail.{{domain}} 25` says succeeded or open (repeat it for 465), and `openssl s_client -connect mail.{{domain}}:993 -quiet` shows the server's greeting. The ports also show as "Services from outside" at the top of Organization, with mail programs listed as IMAP 993 and SMTP 465.

## Make a mailbox

1. Under **Mailboxes**, press **Add a mailbox** and choose the person. Only people without a mailbox are offered; the button is disabled when everyone has one. The address is the person's username at the mail domain, and a username must be a plain address: lowercase letters, digits, dots, underscores and hyphens.
2. Names the mail server needs itself cannot be a mailbox: `postmaster`, `abuse`, `admin`, `administrator`, `hostmaster`, `webmaster`, `cell` and a few more. A person with such a username cannot get a mailbox. This also stops anyone getting a certificate for the cell's domain through its mail.
3. Open the mailbox with **Open** and make a mail password for each device. Enter where it is used, for example `Phone`, and press **Make a password**. The console shows the password only this once, with a **Copy** button: copy it into the device now.
4. In the mail app, add an account by hand (IMAP): the person's full address as email and login, the mail password from step 3, incoming server (IMAP) `mail.{{domain}}` port 993 with SSL/TLS, outgoing server (SMTP) `mail.{{domain}}` port 465 with SSL/TLS and password authentication. The server's name stays `mail.{{domain}}` also when the addresses are on your own domain. The drawer shows the exact server and ports.

Mail reaches the mailbox once the MX record points at the server, even before a password exists; with none, "no mail app can read it". A mailbox shows its owner, how many mail apps it has (**No mail app yet** if none) and how much mail it holds.

Why a password per device: mail apps never get the person's cell password, because most mail apps speak only passwords and the cell's sign-in (with its second factor) would not work in them. Each device has its own mail password, so one lost phone is one removal. In the mailbox, **Mail apps** lists each password by its description and the date it was made, and **Remove** ends one: that device is out at once. The person can have as many as they need. An admin cannot read an existing mail password later: make a new one.

## Who gets which mail

- The mailbox of a person gets the mail sent to their address and keeps it on the cell. Nothing is forwarded to an outside address.
- Mail to `postmaster@{{domain}}` and `abuse@{{domain}}` reaches the admins. Other mail servers report delivery problems and spam there, and the rules of mail ask every domain to have them. They are lists that include each active admin's mailbox on the cell. `abuse@` also reaches an admin without a mailbox at their outside mail address (not one on the cell's own domain); `postmaster@` never leaves the cell, because certificate authorities mail it to verify the domain, and a click on that mail gets a certificate for the cell's domain. When no admin has a mailbox, the console says mail to `postmaster@` or `abuse@` "reaches nobody and is refused": give an admin a mailbox. Mail `abuse@` forwards keeps its sender, so a strict receiver may file it as spam.
- A company app that sends mail (an app that declares it needs mail) has an account of its own `<app>@<domain>` with its own password, never listed among mailboxes. Its address only sends: mail to it is refused at once with the words that it only sends an app's notifications. A person's address is never given to an app, and the other way round: an app that wants an address a person has waits and says so.

## When people change

- Lock a person: their mail passwords all end at once, the mailbox and its mail stay, and no new password can be made while they are locked. The console shows **Locked** next to the mailbox. Unlock them and make new passwords.
- Reset a person's second factor: all their mail passwords end at once, as a precaution.
- Remove a person: their passwords end, the mailbox and its mail stay, tagged **Person removed**, until you remove the mailbox. A new person added later with the same username gets no access to that mailbox and no mailbox of their own until you remove the old one.
- The platform revokes passwords within seconds, and retries every 30 seconds if the mail server is busy. While a revocation is pending, **System mail** says "The mail passwords of <names> are not revoked yet".
- Remove a mailbox: open it, press **Remove** under **Remove the mailbox** and confirm. It deletes the mailbox and every mail in it for good and mail to it bounces. Only an admin can do it, and an agent cannot. Remove it only when the mail is no longer needed, or after the person exported it.

## Backups

The mail server writes a copy of all mailboxes every night at about 02:30 in the cell's time zone and the cell uploads it to the backup target an hour later. When the time zone changes, the copy moves to the new night within about 10 minutes. The target keeps the copies for the retention you set (Guide: Backups: where they go, how long they stay). Backups, section **Mailboxes**, shows when mail was last backed up, how many copies there are and the error of a failed upload. The cell warns the admins when no upload worked for more than 26 hours. The first copy goes up the night after the mail server started. Mail that arrived after the last copy is lost if you restore it, and a restore replaces every mailbox, not one (Guide: Bring data back from a backup). Without a backup target the mail is not backed up.

## Ask the agents

An agent can look but not change mailboxes: it reads the settings and records (`getMail`) and tells you what is wrong, for example why a person's mail app cannot connect. Making a mailbox or a password, and removing one, are admin actions in the console (`createMailbox`, `createMailPassword`, `removeMailPassword`, `removeMailbox` for scripts, `listMailboxes` to read).

## When something goes wrong

- Mail sent to a mailbox does not arrive: the MX record is not set, or inbound port 25 is closed, or the mailbox does not exist. The sender's bounce says which.
- A mail app cannot connect or says "login failed": use the full address (not only the username) as login and a mail password from the mailbox, not the cell password. If the person was locked, their passwords ended: unlock and make a new one. If you removed that password, make a new one.
- A mail app cannot connect at all: inbound port 465 (sending) or 993 (reading) is closed in a firewall (your provider's or the server's own), or `mail.{{domain}}` does not point to the server. Test from another computer, as above.
- A mail app warns about the certificate: the cell has self-signed certificates (an installation without a mail address for Let's Encrypt), or `mail.{{domain}}` does not point to the server yet, so the cell has not got its certificate; it gets it once DNS answers. Mail clients on such a cell reject the certificate: fix the cell's certificates first.
- The person's mail lands in the spam folder of others: see Guide: System mail and mail health, "Mail health".
- Create a mailbox fails with a conflict: the person already has one, or the username matches an app's address, or an earlier removed person with that username left a mailbox: remove that first.
