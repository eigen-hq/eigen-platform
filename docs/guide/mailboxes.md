> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Give people a mailbox

Give a person their own inbox on the cell, share an address such as contact@ among several people, connect their mail apps with a password per device, and know what happens when they leave.

A mailbox is a person's own inbox on the cell, at `username@cell.example.com`, or at your company's domain once you moved mail there ([Use your own mail domain](https://get.eigen-platform.com/docs/guide/mail-domain.md)). People read it in any mail app: Apple Mail, Outlook, Thunderbird, a phone's mail app.

Before you start: you need an admin role and the cell's own mail server ([Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md)). Once, also open inbound TCP ports 25, 465 and 993 in your provider's firewall and the server's own, and set the MX record `cell.example.com MX 10 mail.cell.example.com` for addresses at `@cell.example.com`; your company's own domain comes later ([Use your own mail domain](https://get.eigen-platform.com/docs/guide/mail-domain.md)). When somebody hosts the cell for you, they have opened the ports already. A cell behind NAT, without a public address of its own, has no mailboxes.

## Make a mailbox

1. Open Mail, `https://console.cell.example.com/mail`. Under **Mailboxes**, each person without a mailbox shows with **Add one**.
2. Press **Add one** for the person. Their mailbox opens. The very first one starts the cell's mail server, which takes up to two minutes; a note on the page says so, and the mailbox is made by itself then.
3. Enter where the password is used, for example `Phone`, and press **Create one**.
4. Press **Copy** and put the password into the device now: the console shows it only this once.
5. In the mail app, add an account by hand (IMAP):
   - Email and login: the person's full address. Password: the mail password.
   - Incoming (IMAP): `mail.cell.example.com`, port 993, SSL/TLS.
   - Outgoing (SMTP): `mail.cell.example.com`, port 465, SSL/TLS, password authentication.

Result: under **Mailboxes** a bar shows how much mail each mailbox holds. Press one to open it with its owner, the apps that open it and its mail passwords. Mail arrives once the MX record points at the server.

Tip: make one mail password per device, so a lost phone is one removal. Under **Mail passwords**, **End it** ends one, and that device is out at once.

The platform's own mail, such as warnings, goes to the mailbox too when the person has no other address. Who gave another one switches in Settings with **Use my mailbox** ([Tell the agents how you like it](https://get.eigen-platform.com/docs/guide/agents-and-you.md)).

## Mail in the cell's own apps

An app of the cell with a mail app inside, such as an office suite, can open each person's mailbox by itself: the person signs in to the app with their cell account, and their mailbox is there. Nobody makes or pastes a mail password for it.

- When you install such an app, the install lists **Reads and sends mail for the people who use it, in their own mailboxes on the cell**. It waits for an admin's approval, also when an agent installs it.
- The app opens only the mailbox of the person signed in, and the shared mailboxes they read, and only while they have a mailbox here and their account is active. People without a mailbox see none in the app. Some of these apps also run on a cell without a mail server of its own; there people connect a mail account they have elsewhere, in the app.
- Open a mailbox to see under **Apps that open it** which apps reach it. The app's own page shows the same: press **Mail** under **How it is set up** and look under **People's mail**.
- Lock a person, remove them or remove their mailbox, and the app loses the mailbox within about 6 minutes, when the person's sign-in token runs out. An app that asks in those minutes can restore a removed mailbox, empty; the platform takes it away again within a quarter of an hour.

## Share an address among several people

A shared mailbox is an address such as `contact@cell.example.com` that several people read and answer. Each signs in as themselves, in their own mail app and in the cell's apps: nobody shares a password, and taking one person away leaves the others as they are.

1. Under **Shared mailboxes**, press **New ›** (or **Create one**), type the address, such as `contact`, and what people call it, such as `Contact`, and press **Create**. If an account such as `contact` already has a mailbox, open that mailbox under **Mailboxes** instead and press **Share it**, then **Turn it into a shared mailbox**: every folder and mail stays, mail keeps arriving at all its addresses, and the mail passwords of that mailbox end. A large mailbox takes a while; the person keeps using it until its address changes hands.
2. Under **Who reads it**, pick a person and press **Add**. Tick **Answers too** if they answer as the shared address. Only people with a mailbox of their own here can be added.
3. The switch beside a person lets them answer as the shared address, or only read. **Take away** ends a person's access at once.

Result: within seconds the shared mailbox shows in the person's mail app under **Shared Folders**, then the shared address, with its own Inbox, Sent Items and the other folders. To answer as `contact@cell.example.com`, the person adds that address as a sender (an identity or alias in Apple Mail, Outlook or Thunderbird) to their own account; nothing else changes in the app. In the cell's apps with a mail app inside, it shows beside their own mailbox.

Warning: **Remove the shared mailbox** deletes every mail in it for good, and mail to it bounces.

- Lock or remove a person and they no longer read or send as any shared mailbox. Unlock them and they read it again. Resetting their second factor ends their mail passwords, so their mail apps are out of every mailbox until they get a new one.
- The account whose mailbox became shared, such as `contact`, keeps no mailbox and gets a new address of its own: the shared address is nobody's own, so a person cannot be given it either. If nobody signs in as the account, lock or remove it.

## Let an app answer a shared mailbox

Some apps read and answer mail by themselves, also at night: a help desk that answers `contact@cell.example.com`, or the books that take in invoices.

1. Under **Shared mailboxes**, open the address.
2. Under **Answers by itself**, press **Let it answer** beside the app. Only apps made for it show there.
3. The switch beside the app lets it answer as the shared address, or only read. **Take away** ends it at once.

Result: within seconds the app reads what arrives there. The mail stays in the mailbox, and the people who read it go on doing so in their own mail app.

Warning: everyone who may open the app sees this mail in it.

Tip: tell the agents "let the help desk answer contact@". They do it with `setSharedMailboxApp`.

No app for it yet? Eigen Service in the catalog writes the answers and shows where each fact in them comes from. You press send, until you let it answer a topic alone. Its first screen asks for the address and connects it, so you can skip the steps above.

## When someone leaves

- Lock the person: all their mail passwords end at once and no new one can be made; the mailbox and its mail stay; its bar turns grey and it says the person is locked. Unlock them and make new passwords.
- Remove the person: their passwords end, and the mailbox and its mail stay, its bar grey, until you remove the mailbox.
- Keep their mail for a successor: open the mailbox, press **Share it**, then **Turn it into a shared mailbox**, and add the successor under **Who reads it**.
- Remove the mailbox: open it, press **Remove it**, then **Remove**.

Warning: removing a mailbox deletes every mail in it for good, and mail to it bounces. Do it only when the mail is no longer needed, or after the person exported it.

## Good to know

- Mail to `postmaster@cell.example.com` and `abuse@cell.example.com` reaches the admins' mailboxes. The row **postmaster@ and abuse@** under **Mailboxes** says how many admins it reaches. When no admin has a mailbox, it says the mail reaches nobody and is refused: give an admin one.
- All mailboxes are backed up every night to the backup target; without one, mail is not backed up. A restore restores all of them, not one: under **Mail backup** pick the night and press **Restore**. The click starts it at once, and mail that came after that night is lost.

## If it does not work

- An app of the cell shows no mailbox: the person has no mailbox here, or **Mail** on the app's page says under **People's mail** why it reaches none. Make the mailbox, and the person signs in to the app again.

- "There is no room for the mail server yet": the first machine has too little memory left for it. The message says how much is missing and what makes room.
- Mail to a mailbox does not arrive: the MX record is not set, inbound port 25 is closed, or the mailbox does not exist. The sender's bounce says which.
- A mail app says "login failed": use the full address as login and a mail password from the mailbox, not the cell password. If the person was locked or the password removed, make a new one.
- Nobody in one place can connect, though it works elsewhere: a device there kept trying an old mail password, so the mail server refuses that address for an hour. It opens again by itself. Find the device and give it a new password. If the place is your office, add its address once so this never happens again ([How the cell protects itself](https://get.eigen-platform.com/docs/guide/protection.md)).
- "This mailbox has no room for another mail password": it holds five, the most there can be. End one that is no longer used.
- A mail app cannot connect at all: port 465 (sending) or 993 (reading) is closed in a firewall, or `mail.cell.example.com` does not point to the server. Test from another computer (Details).
- A mail app warns about the certificate: `mail.cell.example.com` does not point to the server yet (the cell gets its certificate once DNS answers), or the cell runs on self-signed certificates, which mail apps reject.
- Others find the person's mail in spam: see [Set up the cell's mail](https://get.eigen-platform.com/docs/guide/mail.md).
- Making a mailbox fails with a conflict: the person has one already, the username is an app's address, or a removed person with that username left a mailbox, which the new person cannot use. Remove that first.
- A person cannot get a mailbox: their username is reserved for the mail server, or not a plain address (Details).
- A shared mailbox does not show in a mail app: the person has no mailbox here or is locked, and their row under **Who reads it** says so; or the mail app lists only the folders it subscribed to: subscribe to the shared ones in its account settings.
- Mail as the shared address is refused with "Only the people allowed to send as": the switch beside the person under **Who reads it** is off. A person who sends as another person's address is refused too.
- A mailbox "did not become a shared one": it works as before and no mail is lost. Press **Turn it into a shared mailbox** again; what is copied already is not copied twice. When it "is not shared in full yet", wait a few minutes: the platform finishes it by itself.
- **New ›** fails with "belongs to": a person has that username. Turn their mailbox into the shared one instead, or pick another address.

## Details

- Check the ports from another computer, not the server: `nc -vz mail.cell.example.com 25` says succeeded or open (repeat for 465), and `openssl s_client -connect mail.cell.example.com:993 -quiet` shows the greeting. Addresses lists them under **From outside**, and **Check now** checks them again.
- **Mailboxes** says the exact server and ports. The server stays `mail.cell.example.com` also on your own mail domain.
- A username must be lowercase letters, digits, dots, underscores and hyphens. Reserved for the mail server: `postmaster`, `abuse`, `admin`, `administrator`, `hostmaster`, `webmaster`, `cell` and a few more.
- Mail apps never get the cell password: the cell's sign-in with its second factor would not work in them. A mailbox with **None yet** under **Mail passwords** has no mail app signed in by password.
- An app of the cell logs in to the mailbox with the person's own sign-in token (OAUTHBEARER), which carries the mail scope only for people with a mailbox. After the cell restarts, this login works again about a minute after sign-in does; mail passwords work at once.
- Resetting a person's second factor also ends their mail passwords. Passwords end within seconds, retried every 30 seconds while the mail server is busy; meanwhile `getMailRevoking` lists whose wait.
- Mail stays on the cell; nothing is forwarded outside, except that `abuse@` also reaches admins without a mailbox at their outside address (a strict receiver may file it as spam). `postmaster@` never leaves the cell: certificate authorities mail it to verify the domain.
- An app that sends mail has its own account, never listed among mailboxes, and never with a person's address ([Use your own mail domain](https://get.eigen-platform.com/docs/guide/mail-domain.md)).
- Mailboxes are copied every night at about 02:30 in the cell's time zone, from the night after the mail server started, and uploaded an hour later. When the zone changes, the copy moves within about 10 minutes. **Mail backup** on the Mail page shows the last upload or its error; the admins are warned after 26 hours without one.
- A shared mailbox is a group account on the mail server. Its people see it in the IMAP shared namespace, at `Shared Folders/<address>/INBOX`, with full rights on its folders; with a mail password and with the token of the cell's apps alike. They send as it on port 465 with their own login and the shared address as sender; the server refuses it for anyone else.
- Who reads and sends as each shared mailbox is kept in the cell and applied to the mail server at once and again every minute, so a change made on the mail server by hand does not last.
- Agents read the mail settings and records with `getMail` but do not change mailboxes. Scripts use `createMailbox`, `createMailPassword`, `removeMailPassword` and `removeMailbox`, and `listMailboxes` to read. For shared mailboxes: `createSharedMailbox`, `shareMailbox`, `setSharedMailboxPerson`, `removeSharedMailboxPerson` and `removeSharedMailbox`; `listMailboxes` lists them under `shared`.
